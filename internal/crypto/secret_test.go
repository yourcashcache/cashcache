package crypto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestCipherRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	c, err := NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}

	secret := "https://user:pass@beta-bridge.simplefin.org/simplefin"
	enc1, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt 1: %v", err)
	}
	enc2, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt 2: %v", err)
	}
	if enc1 == enc2 {
		t.Fatal("expected distinct ciphertexts due to random nonces")
	}

	got, err := c.Decrypt(enc1)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != secret {
		t.Fatalf("got %q, want %q", got, secret)
	}
}

func TestCipherWrongKeyAndTamper(t *testing.T) {
	keyA := bytes.Repeat([]byte{0xAA}, 32)
	keyB := bytes.Repeat([]byte{0xBB}, 32)
	cA, _ := NewCipher(keyA)
	cB, _ := NewCipher(keyB)

	enc, err := cA.Encrypt("plaid-access-token")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := cB.Decrypt(enc); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}

	tampered := enc[:len(enc)-2] + "AA"
	if tampered == enc {
		tampered = enc[:len(enc)-2] + "BB"
	}
	if _, err := cA.Decrypt(tampered); err == nil {
		t.Fatal("expected decryption failure with tampered ciphertext")
	}

	if _, err := NewCipher([]byte("short")); err == nil {
		t.Fatal("expected error for invalid key length")
	}
}

func TestRedactedString(t *testing.T) {
	secret := RedactedString("super-secret-token")

	if got := fmt.Sprintf("%s", secret); got != "[REDACTED]" { //nolint:staticcheck // intentionally verifies fmt.Stringer redaction
		t.Fatalf("fmt %%s got %q", got)
	}
	if got := fmt.Sprintf("%#v", secret); got != "[REDACTED]" {
		t.Fatalf("fmt %%#v got %q", got)
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.Info("testing", "cred", secret)
	if strings.Contains(buf.String(), "super-secret-token") {
		t.Fatalf("secret leaked in slog output: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in slog output: %s", buf.String())
	}

	b, err := json.Marshal(map[string]any{"cred": secret})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if strings.Contains(string(b), "super-secret-token") {
		t.Fatalf("secret leaked in json output: %s", string(b))
	}

	if got := secret.Reveal(); got != "super-secret-token" {
		t.Fatalf("Reveal got %q", got)
	}
}

func TestEnvelopeEncryptionRoundTripAndIsolation(t *testing.T) {
	master, err := NewCipher(bytes.Repeat([]byte{0x10}, 32))
	if err != nil {
		t.Fatalf("NewCipher master: %v", err)
	}
	newMaster, err := NewCipher(bytes.Repeat([]byte{0x20}, 32))
	if err != nil {
		t.Fatalf("NewCipher newMaster: %v", err)
	}

	dekAlice, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK alice: %v", err)
	}
	dekBob, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK bob: %v", err)
	}
	if bytes.Equal(dekAlice, dekBob) {
		t.Fatal("expected distinct DEKs per user")
	}

	wrappedAlice, err := WrapUserDEK(master, "user-alice", dekAlice)
	if err != nil {
		t.Fatalf("WrapUserDEK alice: %v", err)
	}
	wrappedBob, err := WrapUserDEK(master, "user-bob", dekBob)
	if err != nil {
		t.Fatalf("WrapUserDEK bob: %v", err)
	}

	// Wrong userID AAD fails unwrap.
	if _, err := UnwrapUserDEK(master, "user-bob", wrappedAlice); err == nil {
		t.Fatal("expected unwrap failure when userID AAD does not match")
	}

	secret := "JBSWY3DPEHPK3PXP"
	enc, err := EncryptForUser(master, "user-alice", wrappedAlice, PurposeTOTP, "user-alice", secret)
	if err != nil {
		t.Fatalf("EncryptForUser: %v", err)
	}
	if !strings.HasPrefix(enc, EnvelopePrefix) {
		t.Fatalf("expected prefix %q, got %q", EnvelopePrefix, enc)
	}

	// Round-trip succeeds.
	got, err := DecryptForUser(master, "user-alice", wrappedAlice, PurposeTOTP, "user-alice", enc)
	if err != nil {
		t.Fatalf("DecryptForUser: %v", err)
	}
	if got != secret {
		t.Fatalf("got %q, want %q", got, secret)
	}

	// Wrong purpose fails.
	if _, err := DecryptForUser(master, "user-alice", wrappedAlice, PurposeProviderCredentials, "user-alice", enc); err == nil {
		t.Fatal("expected decrypt failure with wrong purpose")
	}
	// Wrong recordID fails.
	if _, err := DecryptForUser(master, "user-alice", wrappedAlice, PurposeTOTP, "other-record", enc); err == nil {
		t.Fatal("expected decrypt failure with wrong recordID")
	}
	// Cross-user decryption fails.
	if _, err := DecryptForUser(master, "user-bob", wrappedBob, PurposeTOTP, "user-bob", enc); err == nil {
		t.Fatal("expected decrypt failure across users")
	}
	// Cross-user decryption with Alice's recordID still fails because Bob's DEK differs.
	if _, err := DecryptForUser(master, "user-bob", wrappedBob, PurposeTOTP, "user-alice", enc); err == nil {
		t.Fatal("expected decrypt failure with Bob's DEK")
	}

	// Legacy non-prefixed ciphertext falls back to master.Decrypt.
	legacy, err := master.Encrypt("legacy-secret")
	if err != nil {
		t.Fatalf("legacy Encrypt: %v", err)
	}
	gotLegacy, err := DecryptForUser(master, "user-alice", "", PurposeTOTP, "user-alice", legacy)
	if err != nil || gotLegacy != "legacy-secret" {
		t.Fatalf("legacy fallback failed: got=%q err=%v", gotLegacy, err)
	}

	// RewrapUserDEK rotates master KEK without re-encrypting user ciphertext.
	rewrappedAlice, err := RewrapUserDEK(master, newMaster, "user-alice", wrappedAlice)
	if err != nil {
		t.Fatalf("RewrapUserDEK: %v", err)
	}
	gotAfterRotate, err := DecryptForUser(newMaster, "user-alice", rewrappedAlice, PurposeTOTP, "user-alice", enc)
	if err != nil || gotAfterRotate != secret {
		t.Fatalf("decrypt after KEK rotation failed: got=%q err=%v", gotAfterRotate, err)
	}
	if _, err := DecryptForUser(master, "user-alice", rewrappedAlice, PurposeTOTP, "user-alice", enc); err == nil {
		t.Fatal("expected old master key to fail decrypting rewrapped DEK")
	}
}
