package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// NewID generates a time-sortable UUIDv7 string suitable for both SQLite and PostgreSQL.
func NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

// NowUTC returns the current UTC timestamp formatted as RFC3339.
func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// TodayISO returns today's UTC date formatted as YYYY-MM-DD.
func TodayISO() string {
	return time.Now().UTC().Format("2006-01-02")
}

// ValidAssetClasses enumerates supported investment asset classes.
var ValidAssetClasses = []string{
	"us_equity",
	"intl_equity",
	"fixed_income",
	"cash",
	"crypto",
	"alternatives",
	"unclassified",
}

// ValidSecurityTypes enumerates supported investment security types.
var ValidSecurityTypes = []string{
	"equity",
	"etf",
	"mutual_fund",
	"bond",
	"cash",
	"crypto",
	"commodity",
	"other",
}

// IsValidAssetClass reports whether s is a supported asset class.
func IsValidAssetClass(s string) bool {
	return slices.Contains(ValidAssetClasses, s)
}

// IsValidSecurityType reports whether s is a supported security type.
func IsValidSecurityType(s string) bool {
	return slices.Contains(ValidSecurityTypes, s)
}

// ValidAccountTypes enumerates supported account categories.
var ValidAccountTypes = []string{
	"depository",
	"credit",
	"loan",
	"investment",
	"asset",
	"liability",
}

// ValidTransactionTypes enumerates supported transaction classifications.
var ValidTransactionTypes = []string{
	"expense",
	"income",
	"transfer",
	"investment",
}

// ValidCategoryKinds enumerates supported category group kinds.
var ValidCategoryKinds = []string{
	"income",
	"expense",
	"transfer",
}

// ValidRecurringFrequencies enumerates supported recurring schedule cadences.
var ValidRecurringFrequencies = []string{
	"daily",
	"weekly",
	"biweekly",
	"semimonthly",
	"monthly",
	"quarterly",
	"yearly",
}

// IsValidRecurringFrequency reports whether f is a supported recurring frequency.
func IsValidRecurringFrequency(f string) bool {
	return slices.Contains(ValidRecurringFrequencies, f)
}

// IsValidAccountType reports whether t is a supported account type.
func IsValidAccountType(t string) bool {
	return slices.Contains(ValidAccountTypes, t)
}

// IsValidTransactionType reports whether t is a supported transaction type.
func IsValidTransactionType(t string) bool {
	return slices.Contains(ValidTransactionTypes, t)
}

// IsLiabilityAccountType reports whether the account type represents a liability.
func IsLiabilityAccountType(t string) bool {
	return t == "credit" || t == "loan" || t == "liability"
}

// IsHoldingsAssetSubtype reports whether an asset account subtype can hold tracked positions.
func IsHoldingsAssetSubtype(subtype string) bool {
	switch strings.ToLower(strings.TrimSpace(subtype)) {
	case "crypto", "crypto_wallet", "crypto_exchange", "precious_metals", "metals", "private_equity":
		return true
	default:
		return false
	}
}

// IsHoldingsAccount reports whether an account can hold investment, crypto, metal, or private-equity positions.
func IsHoldingsAccount(a Account) bool {
	return a.Type == "investment" || (a.Type == "asset" && IsHoldingsAssetSubtype(a.Subtype))
}

// IsCryptoAccount reports whether an account is dedicated to crypto holdings.
func IsCryptoAccount(a Account) bool {
	switch strings.ToLower(strings.TrimSpace(a.Subtype)) {
	case "crypto", "crypto_wallet", "crypto_exchange":
		return true
	default:
		return false
	}
}

// ValidateDateISO validates a YYYY-MM-DD date string within a safe year range [1900, 2100].
func ValidateDateISO(d string) error {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(d))
	if err != nil {
		return fmt.Errorf("invalid date %q: expected YYYY-MM-DD", d)
	}
	if t.Year() < 1900 || t.Year() > 2100 {
		return fmt.Errorf("invalid date %q: year must be between 1900 and 2100", d)
	}
	return nil
}

// ValidateHexColor reports whether c is a strict 6-digit hex color (#RRGGBB).
func ValidateHexColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		ch := c[i]
		isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

// ValidateMonthISO validates a YYYY-MM month string.
func ValidateMonthISO(m string) error {
	if _, err := time.Parse("2006-01", strings.TrimSpace(m)); err != nil {
		return fmt.Errorf("invalid month %q: expected YYYY-MM", m)
	}
	return nil
}
