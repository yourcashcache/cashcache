package providers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Provider abstracts financial data aggregators (SimpleFIN, Plaid).
type Provider interface {
	Type() string
	Sync(ctx context.Context, creds string, cursor string) (*SyncBatch, error)
}

// ProviderInstitution describes institution branding metadata returned by a provider (e.g. Plaid).
type ProviderInstitution struct {
	ID           string
	Name         string
	Domain       string
	PrimaryColor string
	LogoPNG      string // base64-encoded PNG image
}

// ProviderAccount is a normalized account returned by a provider sync.
type ProviderAccount struct {
	ExternalID            string
	Name                  string
	Mask                  *string
	Type                  string // depository, credit, loan, investment, asset, liability
	Subtype               string
	Currency              string
	CurrentBalanceCents   int64
	AvailableBalanceCents *int64
	BalanceDate           string // YYYY-MM-DD (optional)
	InstitutionName       string
	InstitutionDomain     string
}

// ProviderTransaction is a normalized transaction returned by a provider sync.
// Convention: negative = outflow/expense, positive = inflow/income.
type ProviderTransaction struct {
	AccountExternalID   string
	ExternalID          string
	PendingExternalID   string
	Date                string // YYYY-MM-DD
	AuthorizedDate      *string
	AmountCents         int64
	Currency            string
	MerchantName        *string
	OriginalDescription string
	CategoryHint        string  // Provider category hint mapped to seeded category name (e.g. "Groceries")
	DefaultCategoryID   *string // Resolved local category ID applied only when unmodified/uncategorized
	Pending             bool
	RawJSON             *string
}

// ProviderSecurity is a normalized investment security.
type ProviderSecurity struct {
	Ticker            *string
	Name              string
	CUSIP             *string
	ISIN              *string
	SecurityType      string // equity, etf, mutual_fund, bond, cash, crypto, other
	AssetClassHint    string // us_equity, intl_equity, fixed_income, cash, alternatives, unclassified
	Currency          string
	LatestPriceMicros *int64
	PriceAsOf         *string
}

// ProviderHolding is a normalized brokerage holding snapshot.
type ProviderHolding struct {
	AccountExternalID string
	SecurityKey       string // matches a key in SyncBatch.Securities (or ticker/cusip/isin/external id)
	QuantityMicros    int64
	PriceMicros       int64
	MarketValueCents  int64
	CostBasisCents    *int64
}

// ProviderInvestmentTxn is a normalized investment activity event.
type ProviderInvestmentTxn struct {
	AccountExternalID string
	SecurityKey       string
	ExternalID        string
	Date              string
	Subtype           string // buy, sell, dividend, interest, fee, tax, transfer, split, other
	QuantityMicros    int64
	PriceMicros       int64
	FeesCents         int64
	AmountCents       int64
	Currency          string
	Description       string
	RawJSON           *string
}

// SyncBatch is the normalized result of a single provider Sync call.
type SyncBatch struct {
	Institution        *ProviderInstitution
	Accounts           []ProviderAccount
	Transactions       []ProviderTransaction
	RemovedExternalIDs []string
	Securities         map[string]ProviderSecurity
	Holdings           []ProviderHolding
	InvestmentTxns     []ProviderInvestmentTxn
	NextCursor         string
	Warnings           []string
	NeedsReauth        bool
}

// ParseDecimalToCents parses a decimal currency string (e.g. "-123.45", "42.5", "1000")
// into exact int64 minor units (cents) with half-up rounding, avoiding float64 drift.
func ParseDecimalToCents(raw string) (int64, error) {
	return parseScaledDecimal(raw, 2)
}

// ParseDecimalToMicros parses a decimal quantity or price string into exact int64 micro-units (x10^6).
func ParseDecimalToMicros(raw string) (int64, error) {
	return parseScaledDecimal(raw, 6)
}

func parseScaledDecimal(raw string, decimals int) (int64, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, fmt.Errorf("empty decimal value")
	}

	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("invalid decimal value %q", raw)
	}

	intPart, fracPart, _ := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer part in %q: %w", raw, err)
	}

	scale := int64(1)
	for i := 0; i < decimals; i++ {
		scale *= 10
	}

	var frac int64
	if fracPart != "" {
		roundUp := false
		if len(fracPart) > decimals {
			if fracPart[decimals] >= '5' && fracPart[decimals] <= '9' {
				roundUp = true
			}
			fracPart = fracPart[:decimals]
		} else {
			fracPart = fracPart + strings.Repeat("0", decimals-len(fracPart))
		}
		frac, err = strconv.ParseInt(fracPart, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid fractional part in %q: %w", raw, err)
		}
		if roundUp {
			frac++
		}
	}

	total := whole*scale + frac
	if neg {
		total = -total
	}
	return total, nil
}
