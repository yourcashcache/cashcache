package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
)

const (
	redactedText = "[REDACTED]"
	// SystemPrefix marks system secrets encrypted with a dedicated HKDF-derived subkey and explicit AAD.
	SystemPrefix = "sys1:"
)

// Cipher encrypts and decrypts secrets at rest using AES-256-GCM.
// aead is the master KEK cipher; sysAEAD is a domain-separated HKDF subkey for system-level secrets.
type Cipher struct {
	aead    cipher.AEAD
	sysAEAD cipher.AEAD
}

// NewCipher builds an AES-256-GCM cipher from a 32-byte key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("invalid key length %d: expected 32 bytes", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm aead: %w", err)
	}
	sysKey, err := hkdf.Key(sha256.New, key, nil, "money-system-secrets:v1", 32)
	if err != nil {
		return nil, fmt.Errorf("derive system key: %w", err)
	}
	defer clear(sysKey)
	sysBlock, err := aes.NewCipher(sysKey)
	if err != nil {
		return nil, fmt.Errorf("create system aes cipher: %w", err)
	}
	sysAEAD, err := cipher.NewGCM(sysBlock)
	if err != nil {
		return nil, fmt.Errorf("create system gcm aead: %w", err)
	}
	return &Cipher{aead: aead, sysAEAD: sysAEAD}, nil
}

func systemAAD(purpose, recordID string) []byte {
	return []byte(SystemPrefix + strconv.Itoa(len(purpose)) + ":" + purpose + ":" + strconv.Itoa(len(recordID)) + ":" + recordID)
}

// EncryptSystem encrypts a non-user system secret using the HKDF-derived system subkey bound to purpose and recordID via AAD.
func (c *Cipher) EncryptSystem(purpose, recordID, plaintext string) (string, error) {
	if c == nil || c.sysAEAD == nil {
		return "", errors.New("system cipher is required")
	}
	if strings.TrimSpace(purpose) == "" {
		return "", errors.New("purpose is required")
	}
	nonce := make([]byte, c.sysAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := c.sysAEAD.Seal(nonce, nonce, []byte(plaintext), systemAAD(purpose, recordID))
	return SystemPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptSystem decrypts a sys1:-prefixed ciphertext using the HKDF-derived system subkey and AAD.
// Unprefixed legacy ciphertexts fall back to decrypting directly with the master cipher.
func (c *Cipher) DecryptSystem(purpose, recordID, encoded string) (string, error) {
	if c == nil || c.sysAEAD == nil {
		return "", errors.New("system cipher is required")
	}
	if !strings.HasPrefix(encoded, SystemPrefix) {
		return c.Decrypt(encoded)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, SystemPrefix))
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	nonceSize := c.sysAEAD.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := c.sysAEAD.Open(nil, nonce, ciphertext, systemAAD(purpose, recordID))
	if err != nil {
		return "", fmt.Errorf("decrypt system ciphertext: %w", err)
	}
	return string(plaintext), nil
}

// Encrypt encrypts plaintext with a fresh random nonce and returns base64(nonce || ciphertext).
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	return c.EncryptWithAAD(plaintext, nil)
}

// Decrypt decodes base64(nonce || ciphertext) and authenticates/decrypts it.
func (c *Cipher) Decrypt(encoded string) (string, error) {
	return c.DecryptWithAAD(encoded, nil)
}

// EncryptWithAAD encrypts plaintext with associated authenticated data and returns base64(nonce || ciphertext).
func (c *Cipher) EncryptWithAAD(plaintext string, aad []byte) (string, error) {
	return c.EncryptBytesWithAAD([]byte(plaintext), aad)
}

// DecryptWithAAD decodes base64(nonce || ciphertext) and authenticates/decrypts it with aad.
func (c *Cipher) DecryptWithAAD(encoded string, aad []byte) (string, error) {
	plaintext, err := c.DecryptBytesWithAAD(encoded, aad)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// EncryptBytesWithAAD encrypts raw bytes with associated authenticated data and returns base64(nonce || ciphertext).
func (c *Cipher) EncryptBytesWithAAD(plaintext, aad []byte) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, plaintext, aad)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptBytesWithAAD decodes base64(nonce || ciphertext) and authenticates/decrypts raw bytes with aad.
func (c *Cipher) DecryptBytesWithAAD(encoded string, aad []byte) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode ciphertext: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(data) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := c.aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("decrypt ciphertext: %w", err)
	}
	return plaintext, nil
}

// RedactedString wraps sensitive credentials (e.g., SimpleFIN URLs or Plaid tokens)
// so they can never accidentally leak into logs, fmt output, or JSON responses.
type RedactedString string

// Reveal returns the underlying secret value intentionally.
func (r RedactedString) Reveal() string { return string(r) }

// String always returns "[REDACTED]".
func (r RedactedString) String() string { return redactedText }

// GoString always returns "[REDACTED]".
func (r RedactedString) GoString() string { return redactedText }

// LogValue satisfies slog.LogValuer and always emits "[REDACTED]".
func (r RedactedString) LogValue() slog.Value { return slog.StringValue(redactedText) }

// MarshalJSON always encodes as "[REDACTED]".
func (r RedactedString) MarshalJSON() ([]byte, error) { return json.Marshal(redactedText) }
