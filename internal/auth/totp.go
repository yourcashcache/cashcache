package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const totpPeriodSeconds = 30

// GenerateTOTPSecret generates a random 20-byte Base32 secret and otpauth:// URI for authenticator apps.
func GenerateTOTPSecret(username string) (secretB32, otpauthURI string, err error) {
	raw := make([]byte, 20)
	defer clear(raw)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate totp secret: %w", err)
	}
	secretB32 = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	label := url.PathEscape("CashCache:" + username)
	otpauthURI = fmt.Sprintf(
		"otpauth://totp/%s?secret=%s&issuer=CashCache&algorithm=SHA1&digits=6&period=30",
		label,
		url.QueryEscape(secretB32),
	)
	return secretB32, otpauthURI, nil
}

// ComputeTOTP computes the 6-digit RFC 6238 TOTP code for the given counter step.
func ComputeTOTP(secretB32 string, counter uint64) (string, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secretB32), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(clean, "="))
	if err != nil {
		return "", fmt.Errorf("decode totp secret: %w", err)
	}
	defer clear(key)
	if len(key) < 20 {
		return "", fmt.Errorf("totp secret too short: got %d bytes, need at least 20", len(key))
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]&0xff) << 16) |
		(uint32(sum[offset+2]&0xff) << 8) |
		uint32(sum[offset+3]&0xff)
	otp := binCode % 1_000_000
	return fmt.Sprintf("%06d", otp), nil
}

// VerifyTOTPStep validates a 6-digit code allowing ±1 30-second step for clock skew
// and returns the matched counter step for RFC 6238 replay protection.
func VerifyTOTPStep(secretB32, code string, now time.Time) (int64, bool) {
	code = strings.TrimSpace(strings.ReplaceAll(code, " ", ""))
	if len(code) != 6 {
		return 0, false
	}
	step := uint64(now.UTC().Unix() / totpPeriodSeconds)
	for delta := int64(-1); delta <= 1; delta++ {
		if delta < 0 && step == 0 {
			continue
		}
		target := uint64(int64(step) + delta)
		candidate, err := ComputeTOTP(secretB32, target)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(code)) == 1 {
			return int64(target), true
		}
	}
	return 0, false
}

// VerifyTOTP validates a 6-digit code allowing ±1 30-second step for clock skew.
func VerifyTOTP(secretB32, code string, now time.Time) bool {
	_, ok := VerifyTOTPStep(secretB32, code, now)
	return ok
}
