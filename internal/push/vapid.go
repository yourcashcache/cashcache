package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/store"
)

const (
	vapidSettingKey     = "vapid_keys"
	defaultVAPIDSubject = "mailto:notifications@example.com"
)

// VAPIDKeys holds the server's ECDSA P-256 VAPID identity used to authenticate Web Push requests.
type VAPIDKeys struct {
	PrivateKey   *ecdsa.PrivateKey
	PublicKeyB64 string
	Subject      string
}

type storedVAPIDEnvelope struct {
	Ciphertext string `json:"ciphertext"`
}

type storedVAPIDPair struct {
	Priv string `json:"priv"`
	Pub  string `json:"pub"`
}

// normalizeSubject ensures VAPID sub claim is either a mailto: or https:// URI with a valid non-.local domain as required by RFC 8292 & Apple APNs.
func normalizeSubject(subject string) string {
	s := strings.TrimSpace(subject)
	if strings.HasPrefix(s, "mailto:") {
		addr := strings.TrimPrefix(s, "mailto:")
		if at := strings.IndexByte(addr, '@'); at > 0 {
			host := strings.ToLower(strings.TrimSpace(addr[at+1:]))
			if host != "" && strings.Contains(host, ".") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost") {
				return s
			}
		}
		return defaultVAPIDSubject
	}
	if strings.HasPrefix(s, "https://") {
		if u, err := url.Parse(s); err == nil && u.Scheme == "https" && u.Host != "" {
			host := strings.ToLower(u.Hostname())
			if host != "" && strings.Contains(host, ".") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost") {
				return s
			}
		}
		return defaultVAPIDSubject
	}
	return defaultVAPIDSubject
}

// LoadOrCreateVAPIDKeys loads the encrypted VAPID keypair from app_settings, or generates and persists a new one.
func LoadOrCreateVAPIDKeys(ctx context.Context, st store.Store, cipher *crypto.Cipher, subject string) (*VAPIDKeys, error) {
	if cipher == nil {
		return nil, errors.New("encryption cipher is required for VAPID key storage")
	}
	subj := normalizeSubject(subject)

	raw, err := st.GetAppSetting(ctx, vapidSettingKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		return parseStoredVAPID(cipher, raw, subj)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("read VAPID keys setting: %w", err)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate VAPID ECDSA key: %w", err)
	}
	ecdhPriv, err := priv.ECDH()
	if err != nil {
		return nil, fmt.Errorf("convert VAPID key to ECDH: %w", err)
	}
	privBytes := ecdhPriv.Bytes()
	defer clear(privBytes)
	pubBytes := ecdhPriv.PublicKey().Bytes()
	pubB64 := base64.RawURLEncoding.EncodeToString(pubBytes)

	pairJSON, err := json.Marshal(storedVAPIDPair{
		Priv: base64.RawURLEncoding.EncodeToString(privBytes),
		Pub:  pubB64,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal VAPID pair: %w", err)
	}
	defer clear(pairJSON)

	ciphertext, err := cipher.EncryptSystem("vapid", vapidSettingKey, string(pairJSON))
	if err != nil {
		return nil, fmt.Errorf("encrypt VAPID keys: %w", err)
	}
	envJSON, err := json.Marshal(storedVAPIDEnvelope{Ciphertext: ciphertext})
	if err != nil {
		return nil, fmt.Errorf("marshal VAPID envelope: %w", err)
	}
	inserted, err := st.SetAppSettingIfAbsent(ctx, vapidSettingKey, string(envJSON))
	if err != nil {
		return nil, fmt.Errorf("persist VAPID keys: %w", err)
	}
	if !inserted {
		// Another instance initialized VAPID keys concurrently; load the winning record.
		winner, rErr := st.GetAppSetting(ctx, vapidSettingKey)
		if rErr != nil {
			return nil, fmt.Errorf("reload winning VAPID keys: %w", rErr)
		}
		return parseStoredVAPID(cipher, winner, subj)
	}

	return &VAPIDKeys{
		PrivateKey:   priv,
		PublicKeyB64: pubB64,
		Subject:      subj,
	}, nil
}

func parseStoredVAPID(cipher *crypto.Cipher, raw, subj string) (*VAPIDKeys, error) {
	var env storedVAPIDEnvelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil || env.Ciphertext == "" {
		return nil, errors.New("corrupt stored VAPID envelope")
	}
	plain, err := cipher.DecryptSystem("vapid", vapidSettingKey, env.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("decrypt VAPID keys: %w", err)
	}
	var pair storedVAPIDPair
	if err := json.Unmarshal([]byte(plain), &pair); err != nil {
		return nil, errors.New("corrupt decrypted VAPID key pair")
	}
	privBytes, err := DecodeBase64Flexible(pair.Priv)
	if err != nil || len(privBytes) != 32 {
		return nil, errors.New("invalid stored VAPID private key bytes")
	}
	defer clear(privBytes)
	ecdhPriv, err := ecdh.P256().NewPrivateKey(privBytes)
	if err != nil {
		return nil, fmt.Errorf("parse stored VAPID private key: %w", err)
	}
	pubBytes := ecdhPriv.PublicKey().Bytes()
	if len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return nil, errors.New("invalid reconstructed VAPID public key")
	}
	priv := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(pubBytes[1:33]),
			Y:     new(big.Int).SetBytes(pubBytes[33:65]),
		},
		D: new(big.Int).SetBytes(privBytes),
	}
	return &VAPIDKeys{
		PrivateKey:   priv,
		PublicKeyB64: base64.RawURLEncoding.EncodeToString(pubBytes),
		Subject:      subj,
	}, nil
}

// ReencryptVAPIDSetting decrypts the stored vapid_keys setting under oldCipher and re-encrypts it under newCipher using EncryptSystem.
func ReencryptVAPIDSetting(oldCipher, newCipher *crypto.Cipher, raw string) (string, error) {
	var env storedVAPIDEnvelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil || env.Ciphertext == "" {
		return "", errors.New("corrupt stored VAPID envelope")
	}
	plain, err := oldCipher.DecryptSystem("vapid", vapidSettingKey, env.Ciphertext)
	if err != nil {
		return "", fmt.Errorf("decrypt VAPID keys: %w", err)
	}
	plainBytes := []byte(plain)
	defer clear(plainBytes)
	ciphertext, err := newCipher.EncryptSystem("vapid", vapidSettingKey, plain)
	if err != nil {
		return "", fmt.Errorf("re-encrypt VAPID keys: %w", err)
	}
	out, err := json.Marshal(storedVAPIDEnvelope{Ciphertext: ciphertext})
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// SignVAPIDHeader produces an RFC 8292 Authorization header ("vapid t=<JWT>, k=<pub>") for an HTTPS endpoint.
func SignVAPIDHeader(keys *VAPIDKeys, endpoint string, now time.Time) (string, error) {
	return signVAPIDHeader(keys, endpoint, now, false)
}

func signVAPIDHeader(keys *VAPIDKeys, endpoint string, now time.Time, allowHTTP bool) (string, error) {
	if keys == nil || keys.PrivateKey == nil {
		return "", errors.New("VAPID keys not initialized")
	}
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(allowHTTP && u.Scheme == "http")) {
		return "", errors.New("invalid push endpoint URL")
	}
	aud := u.Scheme + "://" + u.Host

	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsJSON, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{
		Aud: aud,
		Exp: now.UTC().Add(12 * time.Hour).Unix(),
		Sub: normalizeSubject(keys.Subject),
	})
	if err != nil {
		return "", fmt.Errorf("marshal VAPID claims: %w", err)
	}

	unsigned := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, keys.PrivateKey, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign VAPID JWT: %w", err)
	}

	// RFC 7518 / RFC 8292 ES256 requires raw 64-byte IEEE P1363 R||S, NOT ASN.1 DER.
	sig := make([]byte, 64)
	r.FillBytes(sig[0:32])
	s.FillBytes(sig[32:64])

	jwt := unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)
	return "vapid t=" + jwt + ", k=" + keys.PublicKeyB64, nil
}
