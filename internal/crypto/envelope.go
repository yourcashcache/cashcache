package crypto

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// EnvelopePrefix marks ciphertexts encrypted with a per-user DEK and HKDF-derived purpose subkey.
	EnvelopePrefix = "env1:"

	// PurposeTOTP binds derived keys and AAD to user TOTP secrets.
	PurposeTOTP = "totp"
	// PurposeProviderCredentials binds derived keys and AAD to bank provider credentials.
	PurposeProviderCredentials = "provider-credentials"

	dekSize = 32
)

// GenerateDEK returns a fresh random 32-byte Data Encryption Key.
func GenerateDEK() ([]byte, error) {
	dek := make([]byte, dekSize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("generate user DEK: %w", err)
	}
	return dek, nil
}

func userDEKAAD(userID string) []byte {
	return []byte("user-dek:v1:" + userID)
}

func envelopeAAD(purpose, userID, recordID string) []byte {
	return []byte(EnvelopePrefix + purpose + ":" + userID + ":" + recordID)
}

// WrapUserDEK encrypts a user's 32-byte DEK with the master KEK bound to userID via AAD.
func WrapUserDEK(master *Cipher, userID string, dek []byte) (string, error) {
	if master == nil {
		return "", errors.New("master cipher is required")
	}
	if strings.TrimSpace(userID) == "" {
		return "", errors.New("userID is required")
	}
	if len(dek) != dekSize {
		return "", fmt.Errorf("invalid DEK length %d: expected %d bytes", len(dek), dekSize)
	}
	return master.EncryptBytesWithAAD(dek, userDEKAAD(userID))
}

// UnwrapUserDEK decrypts a user's wrapped DEK using the master KEK and verifies its userID AAD binding.
func UnwrapUserDEK(master *Cipher, userID, wrappedDEK string) ([]byte, error) {
	if master == nil {
		return nil, errors.New("master cipher is required")
	}
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("userID is required")
	}
	if strings.TrimSpace(wrappedDEK) == "" {
		return nil, errors.New("wrapped DEK is required")
	}
	dek, err := master.DecryptBytesWithAAD(wrappedDEK, userDEKAAD(userID))
	if err != nil {
		return nil, fmt.Errorf("unwrap user DEK: %w", err)
	}
	if len(dek) != dekSize {
		clear(dek)
		return nil, fmt.Errorf("unwrapped DEK has invalid length %d: expected %d", len(dek), dekSize)
	}
	return dek, nil
}

// RewrapUserDEK unwraps a user's DEK with oldMaster and re-wraps it with newMaster
// to rotate the master KEK without re-encrypting user records.
func RewrapUserDEK(oldMaster, newMaster *Cipher, userID, wrappedDEK string) (string, error) {
	dek, err := UnwrapUserDEK(oldMaster, userID, wrappedDEK)
	if err != nil {
		return "", err
	}
	defer clear(dek)
	return WrapUserDEK(newMaster, userID, dek)
}

// DerivePurposeCipher derives a purpose-specific 32-byte AES-256-GCM cipher from a user's DEK using HKDF-SHA256.
func DerivePurposeCipher(dek []byte, purpose string) (*Cipher, error) {
	if len(dek) != dekSize {
		return nil, fmt.Errorf("invalid DEK length %d: expected %d bytes", len(dek), dekSize)
	}
	if strings.TrimSpace(purpose) == "" {
		return nil, errors.New("purpose is required")
	}
	subkey, err := hkdf.Key(sha256.New, dek, nil, "money-envelope:v1:"+purpose, dekSize)
	if err != nil {
		return nil, fmt.Errorf("derive purpose key: %w", err)
	}
	defer clear(subkey)
	return NewCipher(subkey)
}

func validateEnvelopeFields(purpose, userID, recordID string) error {
	if strings.ContainsRune(purpose, ':') || strings.ContainsRune(userID, ':') || strings.ContainsRune(recordID, ':') {
		return errors.New("envelope AAD fields must not contain ':'")
	}
	return nil
}

// EncryptForUser encrypts plaintext under a purpose-specific subkey derived from the user's DEK,
// binding ciphertext to purpose, userID, and recordID via AES-GCM AAD.
func EncryptForUser(master *Cipher, userID, wrappedDEK, purpose, recordID, plaintext string) (string, error) {
	if err := validateEnvelopeFields(purpose, userID, recordID); err != nil {
		return "", err
	}
	dek, err := UnwrapUserDEK(master, userID, wrappedDEK)
	if err != nil {
		return "", err
	}
	defer clear(dek)

	c, err := DerivePurposeCipher(dek, purpose)
	if err != nil {
		return "", err
	}
	sealed, err := c.EncryptWithAAD(plaintext, envelopeAAD(purpose, userID, recordID))
	if err != nil {
		return "", err
	}
	return EnvelopePrefix + sealed, nil
}

// DecryptForUser decrypts an env1:-prefixed ciphertext using the user's DEK and purpose subkey.
// Non-prefixed legacy ciphertexts fall back to decrypting directly with master.
func DecryptForUser(master *Cipher, userID, wrappedDEK, purpose, recordID, encoded string) (string, error) {
	if master == nil {
		return "", errors.New("master cipher is required")
	}
	if !strings.HasPrefix(encoded, EnvelopePrefix) {
		return master.Decrypt(encoded)
	}
	if err := validateEnvelopeFields(purpose, userID, recordID); err != nil {
		return "", err
	}
	dek, err := UnwrapUserDEK(master, userID, wrappedDEK)
	if err != nil {
		return "", err
	}
	defer clear(dek)

	c, err := DerivePurposeCipher(dek, purpose)
	if err != nil {
		return "", err
	}
	payload := strings.TrimPrefix(encoded, EnvelopePrefix)
	return c.DecryptWithAAD(payload, envelopeAAD(purpose, userID, recordID))
}
