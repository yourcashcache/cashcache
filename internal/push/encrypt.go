package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/hkdf"
)

const (
	recordSize      uint32 = 4096
	maxPlaintextLen        = 3900
)

// DecodeBase64Flexible decodes URL or standard base64 with or without padding.
func DecodeBase64Flexible(s string) ([]byte, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, errors.New("empty base64 string")
	}
	for _, enc := range []*base64.Encoding{
		base64.RawURLEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.StdEncoding,
	} {
		if b, err := enc.DecodeString(trimmed); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("invalid base64 encoding")
}

// EncryptPayload encrypts plaintext using RFC 8291 Web Push content encoding (aes128gcm).
func EncryptPayload(uaPublic, authSecret, plaintext []byte) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ephemeral ECDH key: %w", err)
	}
	return encryptPayloadWithParams(uaPublic, authSecret, plaintext, salt, asPriv)
}

func encryptPayloadWithParams(uaPublic, authSecret, plaintext, salt []byte, asPriv *ecdh.PrivateKey) ([]byte, error) {
	if len(uaPublic) != 65 || uaPublic[0] != 0x04 {
		return nil, errors.New("invalid receiver p256dh public key")
	}
	if len(authSecret) != 16 {
		return nil, errors.New("invalid receiver auth secret length")
	}
	if len(salt) != 16 {
		return nil, errors.New("invalid salt length")
	}
	if len(plaintext) > maxPlaintextLen {
		return nil, fmt.Errorf("push payload too large (%d bytes, max %d)", len(plaintext), maxPlaintextLen)
	}

	uaKey, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, fmt.Errorf("parse receiver p256dh key: %w", err)
	}
	ecdhSecret, err := asPriv.ECDH(uaKey)
	if err != nil {
		return nil, fmt.Errorf("compute ECDH shared secret: %w", err)
	}
	defer clear(ecdhSecret)

	asPublic := asPriv.PublicKey().Bytes()

	// key_info = "WebPush: info" || 0x00 || ua_public || as_public
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPublic)+len(asPublic))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPublic...)
	keyInfo = append(keyInfo, asPublic...)

	ikm := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ecdhSecret, authSecret, keyInfo), ikm); err != nil {
		return nil, fmt.Errorf("derive IKM: %w", err)
	}
	defer clear(ikm)

	cek := make([]byte, 16)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: aes128gcm\x00")), cek); err != nil {
		return nil, fmt.Errorf("derive CEK: %w", err)
	}
	defer clear(cek)

	nonce := make([]byte, 12)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: nonce\x00")), nonce); err != nil {
		return nil, fmt.Errorf("derive nonce: %w", err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("init AES-128 cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init AES-GCM: %w", err)
	}

	// RFC 8188 single-record final delimiter 0x02 with no trailing zero padding.
	padded := make([]byte, len(plaintext)+1)
	copy(padded, plaintext)
	padded[len(plaintext)] = 0x02

	ciphertext := aead.Seal(nil, nonce, padded, nil)

	// 86-byte aes128gcm header: salt(16) || rs(4 BE) || idlen(1) || as_public(65)
	out := make([]byte, 86+len(ciphertext))
	copy(out[0:16], salt)
	binary.BigEndian.PutUint32(out[16:20], recordSize)
	out[20] = byte(len(asPublic))
	copy(out[21:86], asPublic)
	copy(out[86:], ciphertext)
	return out, nil
}

// decryptPayload is used by tests to verify end-to-end RFC 8291 aes128gcm round-trip decryption.
func decryptPayload(uaPriv *ecdh.PrivateKey, authSecret, body []byte) ([]byte, error) {
	if len(body) < 86+16 {
		return nil, errors.New("ciphertext too short")
	}
	salt := body[0:16]
	idLen := int(body[20])
	if idLen != 65 || len(body) < 21+idLen+16 {
		return nil, errors.New("invalid aes128gcm header")
	}
	asPublic := body[21 : 21+idLen]
	ciphertext := body[21+idLen:]

	asKey, err := ecdh.P256().NewPublicKey(asPublic)
	if err != nil {
		return nil, err
	}
	ecdhSecret, err := uaPriv.ECDH(asKey)
	if err != nil {
		return nil, err
	}
	uaPublic := uaPriv.PublicKey().Bytes()

	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPublic)+len(asPublic))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPublic...)
	keyInfo = append(keyInfo, asPublic...)

	ikm := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ecdhSecret, authSecret, keyInfo), ikm); err != nil {
		return nil, err
	}
	cek := make([]byte, 16)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: aes128gcm\x00")), cek); err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: nonce\x00")), nonce); err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	padded, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}
	// Strip trailing zero padding and verify 0x02 final-record delimiter.
	end := len(padded)
	for end > 0 && padded[end-1] == 0 {
		end--
	}
	if end == 0 || padded[end-1] != 0x02 {
		return nil, errors.New("missing RFC 8188 final record delimiter")
	}
	return padded[:end-1], nil
}

// SendRaw encrypts payload, signs VAPID auth header, and posts to the push service endpoint.
// On non-2xx responses, respBody contains up to 512 bytes of diagnostic text returned by the push service.
func SendRaw(
	ctx context.Context,
	httpClient *http.Client,
	keys *VAPIDKeys,
	endpoint string,
	p256dh []byte,
	auth []byte,
	payload []byte,
	ttlSeconds int,
	urgency string,
	now time.Time,
) (statusCode int, respBody string, err error) {
	return sendRawWithOptions(ctx, httpClient, keys, endpoint, p256dh, auth, payload, ttlSeconds, urgency, now, false)
}

func sendRawWithOptions(
	ctx context.Context,
	httpClient *http.Client,
	keys *VAPIDKeys,
	endpoint string,
	p256dh []byte,
	auth []byte,
	payload []byte,
	ttlSeconds int,
	urgency string,
	now time.Time,
	allowHTTP bool,
) (statusCode int, respBody string, err error) {
	if ttlSeconds <= 0 {
		ttlSeconds = 86400
	}
	if urgency != "high" && urgency != "low" && urgency != "very-low" {
		urgency = "normal"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}

	encrypted, err := EncryptPayload(p256dh, auth, payload)
	if err != nil {
		return 0, "", err
	}
	authHeader, err := signVAPIDHeader(keys, endpoint, now, allowHTTP)
	if err != nil {
		return 0, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encrypted))
	if err != nil {
		return 0, "", errors.New("failed building push request")
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(ttlSeconds))
	req.Header.Set("Urgency", urgency)

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, "", errors.New("push service request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, "", nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return resp.StatusCode, strings.TrimSpace(string(raw)), nil
}
