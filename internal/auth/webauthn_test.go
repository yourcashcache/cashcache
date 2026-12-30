package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"cashcache/internal/domain"
)

func testCBORHead(major byte, n uint64) []byte {
	prefix := major << 5
	switch {
	case n < 24:
		return []byte{prefix | byte(n)}
	case n <= 0xff:
		return []byte{prefix | 24, byte(n)}
	case n <= 0xffff:
		b := []byte{prefix | 25, 0, 0}
		binary.BigEndian.PutUint16(b[1:], uint16(n))
		return b
	default:
		b := []byte{prefix | 26, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(b[1:], uint32(n))
		return b
	}
}

func testCBORInt(v int64) []byte {
	if v >= 0 {
		return testCBORHead(0, uint64(v))
	}
	return testCBORHead(1, uint64(-1-v))
}

func testCBORBytes(b []byte) []byte {
	out := testCBORHead(2, uint64(len(b)))
	return append(out, b...)
}

func testCBORText(s string) []byte {
	out := testCBORHead(3, uint64(len(s)))
	return append(out, s...)
}

func buildTestAttestation(t *testing.T, rpID string, credID []byte, priv *ecdsa.PrivateKey, signCount uint32, flags byte, trailingExt []byte) string {
	t.Helper()
	x := make([]byte, 32)
	y := make([]byte, 32)
	priv.X.FillBytes(x)
	priv.Y.FillBytes(y)

	// COSE EC2 P-256 ES256 map (5 entries)
	var cose []byte
	cose = append(cose, testCBORHead(5, 5)...)
	cose = append(cose, testCBORInt(1)...)
	cose = append(cose, testCBORInt(2)...)
	cose = append(cose, testCBORInt(3)...)
	cose = append(cose, testCBORInt(-7)...)
	cose = append(cose, testCBORInt(-1)...)
	cose = append(cose, testCBORInt(1)...)
	cose = append(cose, testCBORInt(-2)...)
	cose = append(cose, testCBORBytes(x)...)
	cose = append(cose, testCBORInt(-3)...)
	cose = append(cose, testCBORBytes(y)...)

	var authData []byte
	rpHash := sha256.Sum256([]byte(rpID))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, flags)
	sc := make([]byte, 4)
	binary.BigEndian.PutUint32(sc, signCount)
	authData = append(authData, sc...)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	lenBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBuf, uint16(len(credID)))
	authData = append(authData, lenBuf...)
	authData = append(authData, credID...)
	authData = append(authData, cose...)
	authData = append(authData, trailingExt...)

	var att []byte
	att = append(att, testCBORHead(5, 3)...)
	att = append(att, testCBORText("fmt")...)
	att = append(att, testCBORText("none")...)
	att = append(att, testCBORText("attStmt")...)
	att = append(att, testCBORHead(5, 0)...)
	att = append(att, testCBORText("authData")...)
	att = append(att, testCBORBytes(authData)...)
	return base64.RawURLEncoding.EncodeToString(att)
}

func buildTestClientData(t *testing.T, typ, challenge, origin string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"type":      typ,
		"challenge": challenge,
		"origin":    origin,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func buildTestAssertion(t *testing.T, rpID, challenge, origin string, priv *ecdsa.PrivateKey, flags byte, signCount uint32) (cdB64, adB64, sigB64 string) {
	t.Helper()
	cdRaw, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": challenge,
		"origin":    origin,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}
	var authData []byte
	rpHash := sha256.Sum256([]byte(rpID))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, flags)
	sc := make([]byte, 4)
	binary.BigEndian.PutUint32(sc, signCount)
	authData = append(authData, sc...)

	cdHash := sha256.Sum256(cdRaw)
	signed := append(append([]byte{}, authData...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatalf("SignASN1: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(cdRaw),
		base64.RawURLEncoding.EncodeToString(authData),
		base64.RawURLEncoding.EncodeToString(sig)
}

func TestWebAuthnRegistrationAndAssertion(t *testing.T) {
	svc := NewService(nil, true, "")
	rpID := "cashcache.example.com"
	origin := "https://cashcache.example.com"

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	credID := []byte("test-credential-id-0123")
	rawIDB64 := base64.RawURLEncoding.EncodeToString(credID)

	// Registration with trailing extension CBOR bytes (ED flag 0x80)
	regCh, err := svc.IssueWebAuthnChallenge("register", "user-1", rpID, origin)
	if err != nil {
		t.Fatalf("IssueWebAuthnChallenge: %v", err)
	}
	ext := append(testCBORHead(5, 1), testCBORText("credProps")...)
	ext = append(ext, testCBORHead(5, 1)...)
	ext = append(ext, testCBORText("rk")...)
	ext = append(ext, 0xf5) // CBOR true

	attB64 := buildTestAttestation(t, rpID, credID, priv, 0, webAuthnFlagUP|webAuthnFlagUV|webAuthnFlagAT|0x80, ext)
	cdRegB64 := buildTestClientData(t, "webauthn.create", regCh, origin)

	gotCredID, spkiB64, alg, sc, err := VerifyWebAuthnRegistration(cdRegB64, attB64, rawIDB64, regCh, rpID, origin)
	if err != nil {
		t.Fatalf("VerifyWebAuthnRegistration: %v", err)
	}
	if gotCredID != rawIDB64 || alg != WebAuthnCOSEAlgES256 || sc != 0 || spkiB64 == "" {
		t.Fatalf("unexpected registration result: credID=%q alg=%d sc=%d spkiLen=%d", gotCredID, alg, sc, len(spkiB64))
	}

	// Consume challenge once and ensure replay fails
	if _, err := svc.ConsumeWebAuthnChallenge(regCh, "register", "user-1"); err != nil {
		t.Fatalf("ConsumeWebAuthnChallenge: %v", err)
	}
	if _, err := svc.ConsumeWebAuthnChallenge(regCh, "register", "user-1"); err == nil {
		t.Fatal("expected replayed challenge to fail")
	}

	cred := domain.PasskeyCredential{
		ID:           "pk-1",
		UserID:       "user-1",
		CredentialID: gotCredID,
		PublicKey:    spkiB64,
		Alg:          alg,
		SignCount:    0,
	}

	// Assertion with signCount = 0 (Apple iCloud Keychain synced passkey)
	ch1, _ := svc.IssueWebAuthnChallenge("unlock", "user-1", rpID, origin)
	cd1, ad1, sig1 := buildTestAssertion(t, rpID, ch1, origin, priv, webAuthnFlagUP|webAuthnFlagUV, 0)
	newSC, err := VerifyWebAuthnAssertion(cd1, ad1, sig1, ch1, rpID, origin, cred)
	if err != nil || newSC != 0 {
		t.Fatalf("expected iCloud signCount=0 assertion to succeed, got sc=%d err=%v", newSC, err)
	}

	// Assertion with incrementing signCount and rollback check
	cred.SignCount = 5
	cd2, ad2, sig2 := buildTestAssertion(t, rpID, ch1, origin, priv, webAuthnFlagUP|webAuthnFlagUV, 6)
	newSC, err = VerifyWebAuthnAssertion(cd2, ad2, sig2, ch1, rpID, origin, cred)
	if err != nil || newSC != 6 {
		t.Fatalf("expected incrementing signCount=6 assertion to succeed, got sc=%d err=%v", newSC, err)
	}
	cdRollback, adRollback, sigRollback := buildTestAssertion(t, rpID, ch1, origin, priv, webAuthnFlagUP|webAuthnFlagUV, 4)
	if _, err := VerifyWebAuthnAssertion(cdRollback, adRollback, sigRollback, ch1, rpID, origin, cred); err == nil {
		t.Fatal("expected signCount rollback to fail")
	}
	// Reset-to-zero downgrade (stored=5, new=0) must fail clone detection.
	cdZero, adZero, sigZero := buildTestAssertion(t, rpID, ch1, origin, priv, webAuthnFlagUP|webAuthnFlagUV, 0)
	if _, err := VerifyWebAuthnAssertion(cdZero, adZero, sigZero, ch1, rpID, origin, cred); err == nil {
		t.Fatal("expected signCount reset-to-zero to fail when stored signCount > 0")
	}

	// Reject missing UV flag
	cdNoUV, adNoUV, sigNoUV := buildTestAssertion(t, rpID, ch1, origin, priv, webAuthnFlagUP, 7)
	if _, err := VerifyWebAuthnAssertion(cdNoUV, adNoUV, sigNoUV, ch1, rpID, origin, cred); err == nil {
		t.Fatal("expected missing UV flag to fail")
	}

	// Reject wrong origin
	cdOrigin, adOrigin, sigOrigin := buildTestAssertion(t, rpID, ch1, "https://evil.example", priv, webAuthnFlagUP|webAuthnFlagUV, 7)
	if _, err := VerifyWebAuthnAssertion(cdOrigin, adOrigin, sigOrigin, ch1, rpID, origin, cred); err == nil {
		t.Fatal("expected wrong origin to fail")
	}

	// Reject wrong RP ID hash
	cdRP, adRP, sigRP := buildTestAssertion(t, "other.example", ch1, origin, priv, webAuthnFlagUP|webAuthnFlagUV, 7)
	if _, err := VerifyWebAuthnAssertion(cdRP, adRP, sigRP, ch1, rpID, origin, cred); err == nil {
		t.Fatal("expected wrong RP ID hash to fail")
	}

	// Reject tampered signature
	tamperedSig := []byte(sig2)
	if tamperedSig[0] == 'A' {
		tamperedSig[0] = 'B'
	} else {
		tamperedSig[0] = 'A'
	}
	if _, err := VerifyWebAuthnAssertion(cd2, ad2, string(tamperedSig), ch1, rpID, origin, cred); err == nil {
		t.Fatal("expected tampered signature to fail")
	}
}

func TestResolveWebAuthnOrigin(t *testing.T) {
	req := httptest.NewRequest("POST", "http://internal/api/v1/auth/passkey/register/begin", nil)
	req.Host = "cashcache.example.com"
	req.Header.Set("Origin", "https://cashcache.example.com")
	req.Header.Set("X-Forwarded-Proto", "https")

	rpID, origin, err := ResolveWebAuthnOrigin(req)
	if err != nil {
		t.Fatalf("ResolveWebAuthnOrigin: %v", err)
	}
	if rpID != "cashcache.example.com" || origin != "https://cashcache.example.com" {
		t.Fatalf("unexpected rpID=%q origin=%q", rpID, origin)
	}

	evil := httptest.NewRequest("POST", "http://cashcache.example.com/api/v1/auth/passkey/login/begin", nil)
	evil.Host = "cashcache.example.com"
	evil.Header.Set("Origin", "https://evil.example")
	if _, _, err := ResolveWebAuthnOrigin(evil); err == nil {
		t.Fatal("expected mismatched origin host to fail")
	}

	// Cross-port origin must be rejected.
	portMismatch := httptest.NewRequest("POST", "https://cashcache.example.com/api/v1/auth/passkey/login/begin", nil)
	portMismatch.Host = "cashcache.example.com"
	portMismatch.Header.Set("Origin", "https://cashcache.example.com:9999")
	if _, _, err := ResolveWebAuthnOrigin(portMismatch); err == nil {
		t.Fatal("expected cross-port origin to fail")
	}

	// Non-loopback HTTP origin must be rejected even outside production mode.
	httpNonLocal := httptest.NewRequest("POST", "http://cashcache.example.com/api/v1/auth/passkey/login/begin", nil)
	httpNonLocal.Host = "cashcache.example.com"
	httpNonLocal.Header.Set("Origin", "http://cashcache.example.com")
	if _, _, err := ResolveWebAuthnOrigin(httpNonLocal); err == nil {
		t.Fatal("expected non-loopback HTTP origin to fail")
	}
}
