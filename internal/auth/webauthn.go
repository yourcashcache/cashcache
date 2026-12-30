package auth

import (
	"bytes"
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// WebAuthnCOSEAlgES256 is ECDSA with SHA-256 on P-256 (used by Apple Face ID / Touch ID).
	WebAuthnCOSEAlgES256 = -7
	// WebAuthnCOSEAlgRS256 is RSASSA-PKCS1-v1_5 with SHA-256.
	WebAuthnCOSEAlgRS256 = -257

	webAuthnChallengeTTL = 5 * time.Minute
	webAuthnFlagUP       = 0x01
	webAuthnFlagUV       = 0x04
	webAuthnFlagAT       = 0x40
	cborMaxDepth         = 16
)

// PasskeyCredential represents a registered WebAuthn platform credential (public key only).
type PasskeyCredential struct {
	ID           string `json:"id"`
	UserID       string `json:"user_id"`
	CredentialID string `json:"credential_id"`
	PublicKey    string `json:"public_key"` // base64url SPKI DER
	Alg          int    `json:"alg"`
	Label        string `json:"label"`
	SignCount    uint32 `json:"sign_count"`
	CreatedAt    string `json:"created_at"`
	LastUsedAt   string `json:"last_used_at,omitempty"`
}

// PasskeySummary is the safe public projection returned to the client.
type PasskeySummary struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Alg        int    `json:"alg"`
	CreatedAt  string `json:"created_at"`
	LastUsedAt string `json:"last_used_at,omitempty"`
}

// Summary converts a stored credential into its public projection.
func (p PasskeyCredential) Summary() PasskeySummary {
	return PasskeySummary{
		ID:         p.ID,
		Label:      p.Label,
		Alg:        p.Alg,
		CreatedAt:  p.CreatedAt,
		LastUsedAt: p.LastUsedAt,
	}
}

// AppLockPrefs stores per-user PWA auto-lock and app-switcher privacy settings.
type AppLockPrefs struct {
	Enabled                 bool `json:"enabled"`
	TimeoutMinutes          int  `json:"timeout_minutes"` // 0 = immediate on background, 1, 5, 15, 30
	RequireOnLaunch         bool `json:"require_on_launch"`
	PrivacyBlurOnBackground bool `json:"privacy_blur_on_background"`
}

// DefaultAppLockPrefs returns conservative defaults for a new user.
func DefaultAppLockPrefs() AppLockPrefs {
	return AppLockPrefs{
		Enabled:                 false,
		TimeoutMinutes:          5,
		RequireOnLaunch:         true,
		PrivacyBlurOnBackground: true,
	}
}

// NormalizeAppLockPrefs ensures TimeoutMinutes is one of the allowed presets.
func NormalizeAppLockPrefs(p AppLockPrefs) AppLockPrefs {
	switch p.TimeoutMinutes {
	case 0, 1, 5, 15, 30:
	default:
		p.TimeoutMinutes = 5
	}
	return p
}

// WebAuthnChallenge tracks an outstanding single-use WebAuthn ceremony challenge.
type WebAuthnChallenge struct {
	Challenge string
	Purpose   string // "register" | "login" | "unlock"
	UserID    string
	RPID      string
	Origin    string
	ExpiresAt time.Time
}

// IssueWebAuthnChallenge creates and stores a fresh 32-byte random WebAuthn challenge.
func (s *Service) IssueWebAuthnChallenge(purpose, userID, rpID, origin string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate challenge: %w", err)
	}
	ch := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now().UTC()

	s.challengeMu.Lock()
	defer s.challengeMu.Unlock()
	if s.challenges == nil {
		s.challenges = make(map[string]WebAuthnChallenge)
	}
	for k, v := range s.challenges {
		if now.After(v.ExpiresAt) {
			delete(s.challenges, k)
		}
	}
	s.challenges[ch] = WebAuthnChallenge{
		Challenge: ch,
		Purpose:   purpose,
		UserID:    userID,
		RPID:      rpID,
		Origin:    origin,
		ExpiresAt: now.Add(webAuthnChallengeTTL),
	}
	return ch, nil
}

// ConsumeWebAuthnChallenge looks up, validates, and deletes a single-use challenge.
func (s *Service) ConsumeWebAuthnChallenge(challenge, purpose, userID string) (WebAuthnChallenge, error) {
	if challenge == "" {
		return WebAuthnChallenge{}, errors.New("missing challenge")
	}
	now := time.Now().UTC()

	s.challengeMu.Lock()
	defer s.challengeMu.Unlock()
	entry, ok := s.challenges[challenge]
	if !ok {
		return WebAuthnChallenge{}, errors.New("invalid or expired challenge")
	}
	delete(s.challenges, challenge)

	if now.After(entry.ExpiresAt) {
		return WebAuthnChallenge{}, errors.New("challenge expired")
	}
	if entry.Purpose != purpose {
		return WebAuthnChallenge{}, errors.New("challenge purpose mismatch")
	}
	if purpose != "login" && entry.UserID != userID {
		return WebAuthnChallenge{}, errors.New("challenge user mismatch")
	}
	return entry, nil
}

// ResolveWebAuthnOrigin derives and validates the RP ID and Origin for a WebAuthn ceremony.
func ResolveWebAuthnOrigin(r *http.Request) (rpID, origin string, err error) {
	reqHost := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if reqHost == "" {
		reqHost = strings.TrimSpace(r.Host)
	} else if idx := strings.IndexByte(reqHost, ','); idx >= 0 {
		reqHost = strings.TrimSpace(reqHost[:idx])
	}
	if reqHost == "" {
		return "", "", errors.New("missing request host")
	}
	reqHostname := splitHostname(reqHost)
	if reqHostname == "" {
		return "", "", errors.New("invalid request host")
	}

	rawOrigin := strings.TrimSpace(r.Header.Get("Origin"))
	if rawOrigin == "" {
		scheme := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
		if idx := strings.IndexByte(scheme, ','); idx >= 0 {
			scheme = strings.TrimSpace(scheme[:idx])
		}
		if scheme == "" {
			if r.TLS != nil {
				scheme = "https"
			} else {
				scheme = "http"
			}
		}
		rawOrigin = scheme + "://" + reqHost
	}

	u, err := url.Parse(rawOrigin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", errors.New("invalid origin")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", "", errors.New("unsupported origin scheme")
	}
	originHostname := strings.ToLower(u.Hostname())
	if originHostname == "" || !strings.EqualFold(originHostname, reqHostname) {
		return "", "", errors.New("origin host does not match request host")
	}
	return originHostname, scheme + "://" + strings.ToLower(u.Host), nil
}

func splitHostname(hostport string) string {
	h, _, err := net.SplitHostPort(hostport)
	if err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(strings.Trim(hostport, "[]"))
}

type clientDataJSONPayload struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	if s == "" {
		return nil, errors.New("empty base64url value")
	}
	return base64.RawURLEncoding.DecodeString(s)
}

// ExtractWebAuthnChallenge parses clientDataJSON and returns its challenge string.
func ExtractWebAuthnChallenge(clientDataJSONB64 string) (string, error) {
	raw, err := decodeBase64URL(clientDataJSONB64)
	if err != nil {
		return "", fmt.Errorf("decode clientDataJSON: %w", err)
	}
	var cd clientDataJSONPayload
	if err := json.Unmarshal(raw, &cd); err != nil {
		return "", fmt.Errorf("parse clientDataJSON: %w", err)
	}
	if cd.Challenge == "" {
		return "", errors.New("missing challenge in clientDataJSON")
	}
	return cd.Challenge, nil
}

func verifyClientData(clientDataJSONB64, expectedType, expectedChallenge, expectedOrigin string) ([]byte, error) {
	raw, err := decodeBase64URL(clientDataJSONB64)
	if err != nil {
		return nil, fmt.Errorf("decode clientDataJSON: %w", err)
	}
	var cd clientDataJSONPayload
	if err := json.Unmarshal(raw, &cd); err != nil {
		return nil, fmt.Errorf("parse clientDataJSON: %w", err)
	}
	if cd.Type != expectedType {
		return nil, fmt.Errorf("unexpected clientData type %q", cd.Type)
	}
	if subtle.ConstantTimeCompare([]byte(cd.Challenge), []byte(expectedChallenge)) != 1 {
		return nil, errors.New("challenge mismatch")
	}
	if !strings.EqualFold(strings.TrimRight(cd.Origin, "/"), strings.TrimRight(expectedOrigin, "/")) {
		return nil, fmt.Errorf("origin mismatch: got %q", cd.Origin)
	}
	if cd.CrossOrigin {
		return nil, errors.New("cross-origin WebAuthn request rejected")
	}
	return raw, nil
}

// VerifyWebAuthnRegistration validates a WebAuthn attestation response and extracts the credential ID and SPKI public key.
func VerifyWebAuthnRegistration(
	clientDataJSONB64, attestationObjectB64, rawIDB64,
	expectedChallenge, expectedRPID, expectedOrigin string,
) (credIDB64, pubKeySPKIB64 string, alg int, signCount uint32, err error) {
	if _, err = verifyClientData(clientDataJSONB64, "webauthn.create", expectedChallenge, expectedOrigin); err != nil {
		return "", "", 0, 0, err
	}

	attBytes, err := decodeBase64URL(attestationObjectB64)
	if err != nil {
		return "", "", 0, 0, fmt.Errorf("decode attestationObject: %w", err)
	}
	val, _, err := decodeCBORPrefix(attBytes, 0)
	if err != nil {
		return "", "", 0, 0, fmt.Errorf("decode attestationObject CBOR: %w", err)
	}
	attMap, ok := val.(map[any]any)
	if !ok {
		return "", "", 0, 0, errors.New("attestationObject must be a CBOR map")
	}
	authData, ok := attMap["authData"].([]byte)
	if !ok {
		return "", "", 0, 0, errors.New("attestationObject missing authData")
	}
	if len(authData) < 55 {
		return "", "", 0, 0, errors.New("authData too short for attested credential data")
	}

	rpHash := sha256.Sum256([]byte(expectedRPID))
	if subtle.ConstantTimeCompare(authData[:32], rpHash[:]) != 1 {
		return "", "", 0, 0, errors.New("rpIdHash mismatch")
	}
	flags := authData[32]
	if flags&webAuthnFlagUP == 0 {
		return "", "", 0, 0, errors.New("user presence flag not set")
	}
	if flags&webAuthnFlagUV == 0 {
		return "", "", 0, 0, errors.New("user verification flag not set")
	}
	if flags&webAuthnFlagAT == 0 {
		return "", "", 0, 0, errors.New("attested credential data flag not set")
	}

	signCount = binary.BigEndian.Uint32(authData[33:37])
	credIDLen := int(binary.BigEndian.Uint16(authData[53:55]))
	if credIDLen <= 0 || 55+credIDLen >= len(authData) {
		return "", "", 0, 0, errors.New("invalid credentialId length")
	}
	credID := authData[55 : 55+credIDLen]
	credIDB64 = base64.RawURLEncoding.EncodeToString(credID)
	if rawIDB64 != "" {
		rawID, err := decodeBase64URL(rawIDB64)
		if err != nil || !bytes.Equal(rawID, credID) {
			return "", "", 0, 0, errors.New("rawId does not match attested credentialId")
		}
	}

	// Decode COSE public key using prefix decoding so trailing extension bytes (ED flag) are ignored cleanly.
	coseVal, _, err := decodeCBORPrefix(authData[55+credIDLen:], 0)
	if err != nil {
		return "", "", 0, 0, fmt.Errorf("decode COSE public key: %w", err)
	}
	coseMap, ok := coseVal.(map[any]any)
	if !ok {
		return "", "", 0, 0, errors.New("COSE public key must be a CBOR map")
	}
	pub, alg, err := parseCOSEPublicKey(coseMap)
	if err != nil {
		return "", "", 0, 0, err
	}
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", "", 0, 0, fmt.Errorf("marshal public key: %w", err)
	}
	return credIDB64, base64.RawURLEncoding.EncodeToString(spki), alg, signCount, nil
}

func parseCOSEPublicKey(m map[any]any) (crypto.PublicKey, int, error) {
	kty, ok := coseInt(m, 1)
	if !ok {
		return nil, 0, errors.New("COSE key missing kty")
	}
	algVal, ok := coseInt(m, 3)
	if !ok {
		return nil, 0, errors.New("COSE key missing alg")
	}

	switch {
	case kty == 2 && algVal == WebAuthnCOSEAlgES256:
		crv, ok := coseInt(m, -1)
		if !ok || crv != 1 {
			return nil, 0, errors.New("unsupported EC curve (expected P-256)")
		}
		x, okX := m[int64(-2)].([]byte)
		y, okY := m[int64(-3)].([]byte)
		if !okX || !okY || len(x) != 32 || len(y) != 32 {
			return nil, 0, errors.New("invalid P-256 coordinates in COSE key")
		}
		uncompressed := make([]byte, 65)
		uncompressed[0] = 0x04
		copy(uncompressed[1:33], x)
		copy(uncompressed[33:65], y)
		if _, err := ecdh.P256().NewPublicKey(uncompressed); err != nil {
			return nil, 0, fmt.Errorf("invalid P-256 public key point: %w", err)
		}
		return &ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(x),
			Y:     new(big.Int).SetBytes(y),
		}, WebAuthnCOSEAlgES256, nil

	case kty == 3 && algVal == WebAuthnCOSEAlgRS256:
		nBytes, okN := m[int64(-1)].([]byte)
		eBytes, okE := m[int64(-2)].([]byte)
		if !okN || !okE || len(nBytes) < 256 || len(eBytes) == 0 || len(eBytes) > 8 {
			return nil, 0, errors.New("invalid RSA parameters in COSE key")
		}
		e := int(new(big.Int).SetBytes(eBytes).Int64())
		if e <= 1 {
			return nil, 0, errors.New("invalid RSA public exponent")
		}
		return &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: e,
		}, WebAuthnCOSEAlgRS256, nil

	default:
		return nil, 0, fmt.Errorf("unsupported COSE key type %d / alg %d", kty, algVal)
	}
}

func coseInt(m map[any]any, key int64) (int64, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case int64:
		return n, true
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

// VerifyWebAuthnAssertion verifies a WebAuthn assertion (Face ID / Touch ID unlock or login).
func VerifyWebAuthnAssertion(
	clientDataJSONB64, authenticatorDataB64, signatureB64,
	expectedChallenge, expectedRPID, expectedOrigin string,
	cred PasskeyCredential,
) (uint32, error) {
	clientDataRaw, err := verifyClientData(clientDataJSONB64, "webauthn.get", expectedChallenge, expectedOrigin)
	if err != nil {
		return 0, err
	}

	authData, err := decodeBase64URL(authenticatorDataB64)
	if err != nil {
		return 0, fmt.Errorf("decode authenticatorData: %w", err)
	}
	if len(authData) < 37 {
		return 0, errors.New("authenticatorData too short")
	}
	rpHash := sha256.Sum256([]byte(expectedRPID))
	if subtle.ConstantTimeCompare(authData[:32], rpHash[:]) != 1 {
		return 0, errors.New("rpIdHash mismatch")
	}
	flags := authData[32]
	if flags&webAuthnFlagUP == 0 {
		return 0, errors.New("user presence flag not set")
	}
	if flags&webAuthnFlagUV == 0 {
		return 0, errors.New("user verification required")
	}

	newSignCount := binary.BigEndian.Uint32(authData[33:37])
	// Apple iCloud Keychain synced passkeys always report signCount == 0; only enforce monotonicity when both are > 0.
	if cred.SignCount > 0 && newSignCount > 0 && newSignCount <= cred.SignCount {
		return 0, errors.New("authenticator signCount did not advance")
	}

	sig, err := decodeBase64URL(signatureB64)
	if err != nil {
		return 0, fmt.Errorf("decode signature: %w", err)
	}
	spki, err := decodeBase64URL(cred.PublicKey)
	if err != nil {
		return 0, fmt.Errorf("decode stored public key: %w", err)
	}
	pub, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return 0, fmt.Errorf("parse stored public key: %w", err)
	}

	cdHash := sha256.Sum256(clientDataRaw)
	signed := make([]byte, len(authData)+len(cdHash))
	copy(signed, authData)
	copy(signed[len(authData):], cdHash[:])
	digest := sha256.Sum256(signed)

	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(k, digest[:], sig) {
			return 0, errors.New("invalid ECDSA signature")
		}
	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(k, crypto.SHA256, digest[:], sig); err != nil {
			return 0, errors.New("invalid RSA signature")
		}
	default:
		return 0, errors.New("unsupported stored public key type")
	}
	return newSignCount, nil
}

// decodeCBORPrefix decodes one definite-length RFC 8949 CBOR data item from the start of data.
func decodeCBORPrefix(data []byte, depth int) (any, int, error) {
	if depth > cborMaxDepth {
		return nil, 0, errors.New("CBOR nesting too deep")
	}
	if len(data) == 0 {
		return nil, 0, errors.New("unexpected end of CBOR data")
	}
	initial := data[0]
	major := initial >> 5
	ai := initial & 0x1f

	if major == 7 {
		switch ai {
		case 20:
			return false, 1, nil
		case 21:
			return true, 1, nil
		case 22, 23:
			return nil, 1, nil
		case 24:
			if len(data) < 2 {
				return nil, 0, errors.New("truncated CBOR simple value")
			}
			return data[1], 2, nil
		case 25:
			if len(data) < 3 {
				return nil, 0, errors.New("truncated CBOR float16")
			}
			return nil, 3, nil
		case 26:
			if len(data) < 5 {
				return nil, 0, errors.New("truncated CBOR float32")
			}
			return nil, 5, nil
		case 27:
			if len(data) < 9 {
				return nil, 0, errors.New("truncated CBOR float64")
			}
			return nil, 9, nil
		default:
			if ai < 20 {
				return ai, 1, nil
			}
			return nil, 0, fmt.Errorf("unsupported CBOR simple value %d", ai)
		}
	}

	u, n, err := readCBORArg(data[1:], ai)
	if err != nil {
		return nil, 0, err
	}
	pos := 1 + n

	switch major {
	case 0:
		if u <= math.MaxInt64 {
			return int64(u), pos, nil
		}
		return u, pos, nil
	case 1:
		if u > math.MaxInt64 {
			return nil, 0, errors.New("CBOR negative integer overflow")
		}
		return -1 - int64(u), pos, nil
	case 2:
		if u > uint64(len(data)-pos) {
			return nil, 0, errors.New("truncated CBOR byte string")
		}
		end := pos + int(u)
		out := make([]byte, int(u))
		copy(out, data[pos:end])
		return out, end, nil
	case 3:
		if u > uint64(len(data)-pos) {
			return nil, 0, errors.New("truncated CBOR text string")
		}
		end := pos + int(u)
		return string(data[pos:end]), end, nil
	case 4:
		if u > uint64(len(data)-pos) {
			return nil, 0, errors.New("CBOR array length exceeds input")
		}
		arr := make([]any, 0, int(u))
		for range int(u) {
			elem, consumed, err := decodeCBORPrefix(data[pos:], depth+1)
			if err != nil {
				return nil, 0, err
			}
			arr = append(arr, elem)
			pos += consumed
		}
		return arr, pos, nil
	case 5:
		if u > uint64(len(data)-pos)/2 {
			return nil, 0, errors.New("CBOR map length exceeds input")
		}
		m := make(map[any]any, int(u))
		for range int(u) {
			k, kConsumed, err := decodeCBORPrefix(data[pos:], depth+1)
			if err != nil {
				return nil, 0, err
			}
			pos += kConsumed
			v, vConsumed, err := decodeCBORPrefix(data[pos:], depth+1)
			if err != nil {
				return nil, 0, err
			}
			pos += vConsumed
			switch kt := k.(type) {
			case string, int64, uint64:
				m[kt] = v
			}
		}
		return m, pos, nil
	case 6:
		return decodeCBORPrefix(data[pos:], depth+1)
	default:
		return nil, 0, fmt.Errorf("unsupported CBOR major type %d", major)
	}
}

func readCBORArg(data []byte, ai byte) (uint64, int, error) {
	switch {
	case ai < 24:
		return uint64(ai), 0, nil
	case ai == 24:
		if len(data) < 1 {
			return 0, 0, errors.New("truncated CBOR 1-byte arg")
		}
		return uint64(data[0]), 1, nil
	case ai == 25:
		if len(data) < 2 {
			return 0, 0, errors.New("truncated CBOR 2-byte arg")
		}
		return uint64(binary.BigEndian.Uint16(data[:2])), 2, nil
	case ai == 26:
		if len(data) < 4 {
			return 0, 0, errors.New("truncated CBOR 4-byte arg")
		}
		return uint64(binary.BigEndian.Uint32(data[:4])), 4, nil
	case ai == 27:
		if len(data) < 8 {
			return 0, 0, errors.New("truncated CBOR 8-byte arg")
		}
		return binary.BigEndian.Uint64(data[:8]), 8, nil
	default:
		return 0, 0, errors.New("indefinite-length CBOR is not supported")
	}
}
