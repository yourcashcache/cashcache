package auth

import (
	"testing"
	"time"
)

func TestTOTPRoundTripAndSkew(t *testing.T) {
	secret, uri, err := GenerateTOTPSecret("adam")
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	if secret == "" || uri == "" {
		t.Fatal("expected non-empty secret and URI")
	}

	now := time.Unix(1798400000, 0).UTC()
	step := uint64(now.Unix() / 30)
	curCode, err := ComputeTOTP(secret, step)
	if err != nil {
		t.Fatalf("ComputeTOTP: %v", err)
	}
	if !VerifyTOTP(secret, curCode, now) {
		t.Fatal("expected current code to verify")
	}

	// ±1 step accepted
	prevCode, _ := ComputeTOTP(secret, step-1)
	nextCode, _ := ComputeTOTP(secret, step+1)
	if !VerifyTOTP(secret, prevCode, now) || !VerifyTOTP(secret, nextCode, now) {
		t.Fatal("expected ±1 skew window codes to verify")
	}

	// ±2 step rejected
	oldCode, _ := ComputeTOTP(secret, step-2)
	if VerifyTOTP(secret, oldCode, now) {
		t.Fatal("expected code outside skew window to fail")
	}
	if VerifyTOTP(secret, "bad", now) {
		t.Fatal("expected malformed code to fail")
	}
}
