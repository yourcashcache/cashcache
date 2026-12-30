package domain

import (
	"fmt"
	"math"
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

// IsValidCategoryKind reports whether k is supported.
var ValidAssetClasses = []string{
	"us_equity",
	"intl_equity",
	"fixed_income",
	"cash",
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

type User struct {
	ID                  string  `json:"id"`
	Username            string  `json:"username"`
	PasswordHash        string  `json:"-"`
	TOTPSecretEncrypted *string `json:"-"`
	TOTPEnabled         bool    `json:"totp_enabled"`
	LastTOTPStep        int64   `json:"-"`
	EncryptedDEK        *string `json:"-"`
	DEKVersion          int     `json:"-"`
	Role                string  `json:"role"`
	CreatedAt           string  `json:"created_at"`
}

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

type BackupInfo struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

type Session struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	TokenHash  string  `json:"-"`
	ExpiresAt  string  `json:"expires_at"`
	LastSeenAt *string `json:"last_seen_at,omitempty"`
	LockedAt   *string `json:"locked_at,omitempty"`
	AuthAt     *string `json:"auth_at,omitempty"`
	CreatedAt  string  `json:"created_at"`
}

type Account struct {
	ID                    string  `json:"id"`
	ConnectionID          *string `json:"connection_id,omitempty"`
	Provider              *string `json:"provider,omitempty"`
	InstitutionName       *string `json:"institution_name,omitempty"`
	InstitutionDomain     *string `json:"institution_domain,omitempty"`
	IconKey               *string `json:"icon_key,omitempty"`
	IconURL               *string `json:"icon_url,omitempty"`
	BrandColor            *string `json:"brand_color,omitempty"`
	ExternalID            *string `json:"external_id,omitempty"`
	Name                  string  `json:"name"`
	CustomName            *string `json:"custom_name,omitempty"`
	Mask                  *string `json:"mask,omitempty"`
	Type                  string  `json:"type"`
	Subtype               string  `json:"subtype"`
	Currency              string  `json:"currency"`
	CurrentBalanceCents   int64   `json:"current_balance_cents"`
	EffectiveBalanceCents int64   `json:"effective_balance_cents"`
	OwnershipPct          float64 `json:"ownership_pct"`
	PropertyAddress       *string `json:"property_address,omitempty"`
	ValuationProvider     *string `json:"valuation_provider,omitempty"`
	ValuationLowCents        *int64  `json:"valuation_low_cents,omitempty"`
	ValuationHighCents       *int64  `json:"valuation_high_cents,omitempty"`
	LastValuationAt          *string `json:"last_valuation_at,omitempty"`
	LinkedLiabilityAccountID *string `json:"linked_liability_account_id,omitempty"`
	AvailableBalanceCents    *int64  `json:"available_balance_cents,omitempty"`
	IncludeInNetWorth     bool    `json:"include_in_net_worth"`
	IncludeInBudget       bool    `json:"include_in_budget"`
	IsHidden              bool    `json:"is_hidden"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
}

// NormalizedOwnershipPct returns ownership_pct clamped to (0, 100], defaulting to 100.
func (a Account) NormalizedOwnershipPct() float64 {
	if a.OwnershipPct <= 0 || a.OwnershipPct > 100 {
		return 100
	}
	return a.OwnershipPct
}

// ApplyOwnership scales a full (100%) balance in cents by the account's ownership percentage.
func (a Account) ApplyOwnership(fullCents int64) int64 {
	pct := a.NormalizedOwnershipPct()
	if pct >= 100 {
		return fullCents
	}
	return int64(math.Round(float64(fullCents) * pct / 100.0))
}

type BalanceSnapshot struct {
	ID           string `json:"id"`
	AccountID    string `json:"account_id"`
	SnapshotDate string `json:"snapshot_date"`
	BalanceCents int64  `json:"balance_cents"`
	Source       string `json:"source"`
	CreatedAt    string `json:"created_at"`
}

type CategoryGroup struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	SortOrder  int        `json:"sort_order"`
	Categories []Category `json:"categories"`
}

type Category struct {
	ID                    string `json:"id"`
	GroupID               string `json:"group_id"`
	Name                  string `json:"name"`
	Icon                  string `json:"icon"`
	Color                 string `json:"color"`
	RolloverEnabled       bool   `json:"rollover_enabled"`
	RolloverAllowNegative bool   `json:"rollover_allow_negative"`
	RolloverCapCents      *int64 `json:"rollover_cap_cents,omitempty"`
	IsArchived            bool   `json:"is_archived"`
	SortOrder             int    `json:"sort_order"`
}

type Transaction struct {
	ID                   string  `json:"id"`
	AccountID            string  `json:"account_id"`
	AccountName          string  `json:"account_name,omitempty"`
	ExternalID           *string `json:"external_id,omitempty"`
	PendingExternalID    *string `json:"pending_external_id,omitempty"`
	Date                 string  `json:"date"`
	AuthorizedDate       *string `json:"authorized_date,omitempty"`
	AmountCents          int64   `json:"amount_cents"`
	Currency             string  `json:"currency"`
	MerchantName         *string `json:"merchant_name,omitempty"`
	OriginalDescription  string  `json:"original_description"`
	DisplayName          string  `json:"display_name"`
	CategoryID           *string `json:"category_id,omitempty"`
	CategoryName         *string `json:"category_name,omitempty"`
	CategoryColor        *string `json:"category_color,omitempty"`
	RecurringRuleID      *string `json:"recurring_rule_id,omitempty"`
	Status               string  `json:"status"`
	Type                 string  `json:"type"`
	TransferPairID       *string `json:"transfer_pair_id,omitempty"`
	Notes                *string `json:"notes,omitempty"`
	IsExcludedFromBudget bool    `json:"is_excluded_from_budget"`
	IsManual             bool    `json:"is_manual"`
	UserModifiedAt       *string `json:"user_modified_at,omitempty"`
	RawJSON              *string            `json:"-"`
	CreatedAt            string             `json:"created_at"`
	UpdatedAt            string             `json:"updated_at"`
	Splits               []TransactionSplit `json:"splits,omitempty"`
	Tags                 []Tag              `json:"tags,omitempty"`
}

type TransactionSplit struct {
	ID            string  `json:"id"`
	TransactionID string  `json:"transaction_id"`
	CategoryID    *string `json:"category_id,omitempty"`
	CategoryName  *string `json:"category_name,omitempty"`
	AmountCents   int64   `json:"amount_cents"`
	Notes         *string `json:"notes,omitempty"`
}

type Tag struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type TransactionFilter struct {
	AccountID  string
	CategoryID string
	TagID      string
	Search     string
	StartDate  string
	EndDate    string
	Type       string
	Status         string
	SortBy         string
	MinAmountCents *int64
	MaxAmountCents *int64
	Limit          int
	Offset         int
}

type MonthlyCashFlowPoint struct {
	Month          string  `json:"month"`
	IncomeCents    int64   `json:"income_cents"`
	ExpenseCents   int64   `json:"expense_cents"`
	NetCents       int64   `json:"net_cents"`
	SavingsRatePct float64 `json:"savings_rate_pct"`
}

type CategorySpendSummary struct {
	CategoryID      string  `json:"category_id"`
	CategoryName    string  `json:"category_name"`
	CategoryColor   string  `json:"category_color"`
	AmountCents     int64   `json:"amount_cents"`
	AvgMonthlyCents int64   `json:"avg_monthly_cents"`
	Pct             float64 `json:"pct"`
}

type MerchantSpendSummary struct {
	Merchant    string `json:"merchant"`
	Count       int    `json:"count"`
	AmountCents int64  `json:"amount_cents"`
}

type CashFlowReport struct {
	Months             int                    `json:"months"`
	PeriodStart        string                 `json:"period_start"`
	PeriodEnd          string                 `json:"period_end"`
	TotalIncomeCents   int64                  `json:"total_income_cents"`
	TotalExpenseCents  int64                  `json:"total_expense_cents"`
	TotalNetCents      int64                  `json:"total_net_cents"`
	AvgSavingsRatePct  float64                `json:"avg_savings_rate_pct"`
	MonthlySeries      []MonthlyCashFlowPoint `json:"monthly_series"`
	SpendingByCategory []CategorySpendSummary `json:"spending_by_category"`
	TopMerchants       []MerchantSpendSummary `json:"top_merchants"`
}

type SankeyNode struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // income | hub | group | category | savings | deficit
	Color string `json:"color,omitempty"`
}

type SankeyLink struct {
	Source     string `json:"source"`
	Target     string `json:"target"`
	ValueCents int64  `json:"value_cents"`
}

type SankeyFlow struct {
	Nodes []SankeyNode `json:"nodes"`
	Links []SankeyLink `json:"links"`
}

type CategoryMover struct {
	CategoryID    string  `json:"category_id"`
	CategoryName  string  `json:"category_name"`
	CategoryColor string  `json:"category_color"`
	CurrentCents  int64   `json:"current_cents"`
	PreviousCents int64   `json:"previous_cents"`
	DeltaCents    int64   `json:"delta_cents"`
	DeltaPct      float64 `json:"delta_pct"`
}

type PeriodComparison struct {
	PreviousStart        string          `json:"previous_start"`
	PreviousEnd          string          `json:"previous_end"`
	CurrentIncomeCents   int64           `json:"current_income_cents"`
	PreviousIncomeCents  int64           `json:"previous_income_cents"`
	IncomeDeltaCents     int64           `json:"income_delta_cents"`
	IncomeDeltaPct       float64         `json:"income_delta_pct"`
	CurrentExpenseCents  int64           `json:"current_expense_cents"`
	PreviousExpenseCents int64           `json:"previous_expense_cents"`
	ExpenseDeltaCents    int64           `json:"expense_delta_cents"`
	ExpenseDeltaPct      float64         `json:"expense_delta_pct"`
	CurrentNetCents      int64           `json:"current_net_cents"`
	PreviousNetCents     int64           `json:"previous_net_cents"`
	NetDeltaCents        int64           `json:"net_delta_cents"`
	CategoryMovers       []CategoryMover `json:"category_movers"`
}

type CategoryTrendSeries struct {
	CategoryID    string  `json:"category_id"`
	CategoryName  string  `json:"category_name"`
	CategoryColor string  `json:"category_color"`
	ValuesCents   []int64 `json:"values_cents"`
	TotalCents    int64   `json:"total_cents"`
}

type SubscriptionItem struct {
	RuleID            string `json:"rule_id"`
	Name              string `json:"name"`
	AccountName       string `json:"account_name"`
	Frequency         string `json:"frequency"`
	AmountCents       int64  `json:"amount_cents"`
	MonthlyEquivCents int64  `json:"monthly_equiv_cents"`
	AnnualizedCents   int64  `json:"annualized_cents"`
	NextDueDate       string `json:"next_due_date"`
}

type SpendingMixSummary struct {
	FixedCents               int64              `json:"fixed_cents"`
	DiscretionaryCents       int64              `json:"discretionary_cents"`
	FixedPct                 float64            `json:"fixed_pct"`
	DiscretionaryPct         float64            `json:"discretionary_pct"`
	MonthlyRecurringCents    int64              `json:"monthly_recurring_cents"`
	AnnualizedRecurringCents int64              `json:"annualized_recurring_cents"`
	Subscriptions            []SubscriptionItem `json:"subscriptions"`
}

type BudgetForecastRow struct {
	CategoryID             string `json:"category_id"`
	CategoryName           string `json:"category_name"`
	CategoryColor          string `json:"category_color"`
	BudgetedCents          int64  `json:"budgeted_cents"`
	SpentCents             int64  `json:"spent_cents"`
	UpcomingRecurringCents int64  `json:"upcoming_recurring_cents"`
	ProjectedCents         int64  `json:"projected_cents"`
	VarianceCents          int64  `json:"variance_cents"`
	Status                 string `json:"status"` // on_track | at_risk | over
}

type BudgetForecastSummary struct {
	Month               string              `json:"month"`
	DaysElapsed         int                 `json:"days_elapsed"`
	DaysInMonth         int                 `json:"days_in_month"`
	TotalBudgetedCents  int64               `json:"total_budgeted_cents"`
	TotalSpentCents     int64               `json:"total_spent_cents"`
	TotalProjectedCents int64               `json:"total_projected_cents"`
	TotalVarianceCents  int64               `json:"total_variance_cents"`
	Categories          []BudgetForecastRow `json:"categories"`
}

type FinancialHealthSummary struct {
	LiquidCashCents        int64    `json:"liquid_cash_cents"`
	InvestableAssetsCents  int64    `json:"investable_assets_cents"`
	TotalAssetsCents       int64    `json:"total_assets_cents"`
	TotalLiabilitiesCents  int64    `json:"total_liabilities_cents"`
	NetWorthCents          int64    `json:"net_worth_cents"`
	AvgMonthlyIncomeCents  int64    `json:"avg_monthly_income_cents"`
	AvgMonthlyExpenseCents int64    `json:"avg_monthly_expense_cents"`
	AvgMonthlySavingsCents int64    `json:"avg_monthly_savings_cents"`
	SavingsRatePct         float64  `json:"savings_rate_pct"`
	EmergencyRunwayMonths  float64  `json:"emergency_runway_months"`
	DebtToAssetPct         float64  `json:"debt_to_asset_pct"`
	HousingRatioPct        float64  `json:"housing_ratio_pct"`
	FIRETargetCents        int64    `json:"fire_target_cents"`
	FIREProgressPct        float64  `json:"fire_progress_pct"`
	EstimatedYearsToFIRE   *float64 `json:"estimated_years_to_fire,omitempty"`
}

type DailySpendPoint struct {
	Date        string `json:"date"`
	AmountCents int64  `json:"amount_cents"`
	Count       int    `json:"count"`
}

type WeekdaySpendPoint struct {
	Weekday    int    `json:"weekday"`
	Label      string `json:"label"`
	AvgCents   int64  `json:"avg_cents"`
	TotalCents int64  `json:"total_cents"`
	Count      int    `json:"count"`
}

type SpendOutlier struct {
	TransactionID    string  `json:"transaction_id"`
	Date             string  `json:"date"`
	DisplayName      string  `json:"display_name"`
	AccountName      string  `json:"account_name"`
	CategoryName     string  `json:"category_name"`
	AmountCents      int64   `json:"amount_cents"`
	BaselineAvgCents int64   `json:"baseline_avg_cents"`
	Ratio            float64 `json:"ratio"`
}

type TagRollupRow struct {
	TagID        string `json:"tag_id"`
	TagName      string `json:"tag_name"`
	TagColor     string `json:"tag_color"`
	TxCount      int    `json:"tx_count"`
	IncomeCents  int64  `json:"income_cents"`
	ExpenseCents int64  `json:"expense_cents"`
	NetCents     int64  `json:"net_cents"`
}

type ReportsAnalytics struct {
	Months           int                    `json:"months"`
	PeriodStart      string                 `json:"period_start"`
	PeriodEnd        string                 `json:"period_end"`
	MonthOrder       []string               `json:"month_order"`
	Sankey           SankeyFlow             `json:"sankey"`
	PeriodComparison PeriodComparison       `json:"period_comparison"`
	CategoryTrends   []CategoryTrendSeries  `json:"category_trends"`
	SpendingMix      SpendingMixSummary     `json:"spending_mix"`
	BudgetForecast   BudgetForecastSummary  `json:"budget_forecast"`
	FinancialHealth  FinancialHealthSummary `json:"financial_health"`
	DailySpending    []DailySpendPoint      `json:"daily_spending"`
	WeekdayAverages  []WeekdaySpendPoint    `json:"weekday_averages"`
	Outliers         []SpendOutlier         `json:"outliers"`
	TagRollup        []TagRollupRow         `json:"tag_rollup"`
	CashFlow         *CashFlowReport        `json:"cash_flow,omitempty"`
}

type MissingInfoItem struct {
	ID          string `json:"id"`
	Severity    string `json:"severity"` // high | medium | low
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	Impacts     string `json:"impacts"`
	ActionLabel string `json:"action_label"`
	ActionKind  string `json:"action_kind"` // tax_profile | investments_holdings | investments_targets | investments_fees | goals_retirement | accounts | settings
	Count       int    `json:"count,omitempty"`
}

type DashboardAlert struct {
	Severity  string `json:"severity"` // warning | info
	Kind      string `json:"kind"`     // low_balance | duplicate | price_hike
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	ActionTab string `json:"action_tab,omitempty"`
}

type DashboardSummary struct {
	Month                  string            `json:"month"`
	TotalAssetsCents       int64             `json:"total_assets_cents"`
	TotalLiabilitiesCents  int64             `json:"total_liabilities_cents"`
	NetWorthCents          int64             `json:"net_worth_cents"`
	Projected30dCashCents  int64             `json:"projected_30d_cash_cents"`
	MonthlyIncomeCents     int64             `json:"monthly_income_cents"`
	MonthlyExpenseCents    int64             `json:"monthly_expense_cents"`
	MonthlyNetCents        int64             `json:"monthly_net_cents"`
	AccountCount           int               `json:"account_count"`
	UncategorizedCount     int               `json:"uncategorized_count"`
	UnhealthyConnections   int               `json:"unhealthy_connections"`
	Accounts               []Account         `json:"accounts"`
	RecentTransactions     []Transaction     `json:"recent_transactions"`
	UpcomingRecurringItems []ProjectedEvent  `json:"upcoming_recurring"`
	Alerts                 []DashboardAlert  `json:"alerts"`
	MissingInfo            []MissingInfoItem `json:"missing_info,omitempty"`
}

type CSVImportResult struct {
	TotalRows    int `json:"total_rows"`
	ImportedRows int `json:"imported_rows"`
	SkippedRows  int `json:"skipped_rows"`
	ErrorRows    int `json:"error_rows"`
}

type OFXImportResult struct {
	TotalRows          int    `json:"total_rows"`
	ImportedRows       int    `json:"imported_rows"`
	SkippedRows        int    `json:"skipped_rows"`
	ErrorRows          int    `json:"error_rows"`
	BalanceUpdated     bool   `json:"balance_updated"`
	LedgerBalanceCents *int64 `json:"ledger_balance_cents,omitempty"`
	LedgerBalanceDate  string `json:"ledger_balance_date,omitempty"`
}

type RecurringRule struct {
	ID                        string  `json:"id"`
	AccountID                 string  `json:"account_id"`
	AccountName               string  `json:"account_name,omitempty"`
	TransferAccountID         *string `json:"transfer_account_id,omitempty"`
	TransferAccountName       *string `json:"transfer_account_name,omitempty"`
	CategoryID                *string `json:"category_id,omitempty"`
	CategoryName              *string `json:"category_name,omitempty"`
	Name                      string  `json:"name"`
	AmountCents               int64   `json:"amount_cents"`
	Type                      string  `json:"type"`
	Frequency                 string  `json:"frequency"`
	IntervalCount             int     `json:"interval_count"`
	DayOfMonth                *int    `json:"day_of_month,omitempty"`
	SecondDayOfMonth          *int    `json:"second_day_of_month,omitempty"`
	StartDate                 string  `json:"start_date"`
	EndDate                   *string `json:"end_date,omitempty"`
	NextDueDate               string  `json:"next_due_date"`
	AutoPost                  bool    `json:"auto_post"`
	MatchMerchantPattern      *string `json:"match_merchant_pattern,omitempty"`
	MatchAmountToleranceCents int64   `json:"match_amount_tolerance_cents"`
	IsActive                  bool    `json:"is_active"`
	Notes                     *string `json:"notes,omitempty"`
	CreatedAt                 string  `json:"created_at"`
	UpdatedAt                 string  `json:"updated_at"`
}

type RecurringOccurrence struct {
	ID                  string  `json:"id"`
	RuleID              string  `json:"rule_id"`
	DueDate             string  `json:"due_date"`
	ExpectedAmountCents int64   `json:"expected_amount_cents"`
	Status              string  `json:"status"`
	TransactionID       *string `json:"transaction_id,omitempty"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
}

type ProjectedEvent struct {
	RuleID              string  `json:"rule_id"`
	RuleName            string  `json:"rule_name"`
	AccountID           string  `json:"account_id"`
	AccountName         string  `json:"account_name"`
	TransferAccountID   *string `json:"transfer_account_id,omitempty"`
	TransferAccountName *string `json:"transfer_account_name,omitempty"`
	DueDate             string  `json:"due_date"`
	AmountCents         int64   `json:"amount_cents"`
	Type                string  `json:"type"`
	AutoPost            bool    `json:"auto_post"`
	Status              string  `json:"status"`
}

type DailyBalancePoint struct {
	Date         string `json:"date"`
	BalanceCents int64  `json:"balance_cents"`
}

type AccountProjection struct {
	AccountID          string              `json:"account_id"`
	AccountName        string              `json:"account_name"`
	AccountType        string              `json:"account_type"`
	Currency           string              `json:"currency"`
	CurrentBalance     int64               `json:"current_balance_cents"`
	Projected30dCents  int64               `json:"projected_30d_cents"`
	Projected60dCents  int64               `json:"projected_60d_cents"`
	Projected90dCents  int64               `json:"projected_90d_cents"`
	LowestBalanceCents int64               `json:"lowest_balance_cents"`
	LowestBalanceDate  string              `json:"lowest_balance_date"`
	Points             []DailyBalancePoint `json:"points"`
}

type ProjectionSummary struct {
	StartDate           string              `json:"start_date"`
	Days                int                 `json:"days"`
	CurrentNetWorth     int64               `json:"current_net_worth_cents"`
	ProjectedNetWorth   int64               `json:"projected_net_worth_cents"`
	Projected30dCash    int64               `json:"projected_30d_cash_cents"`
	AccountProjections  []AccountProjection `json:"accounts"`
	UpcomingEvents      []ProjectedEvent    `json:"upcoming_events"`
	NetWorthDailySeries []DailyBalancePoint `json:"net_worth_series"`
}

type ProviderConnection struct {
	ID                   string  `json:"id"`
	OwnerUserID          *string `json:"owner_user_id,omitempty"`
	Provider             string  `json:"provider"`
	InstitutionName      string  `json:"institution_name"`
	InstitutionID        *string `json:"institution_id,omitempty"`
	InstitutionDomain    *string `json:"institution_domain,omitempty"`
	IconKey              *string `json:"icon_key,omitempty"`
	IconURL              *string `json:"icon_url,omitempty"`
	BrandColor           *string `json:"brand_color,omitempty"`
	EncryptedCredentials string  `json:"-"`
	Status               string  `json:"status"`
	SyncEnabled          bool    `json:"sync_enabled"`
	LastError            *string `json:"last_error,omitempty"`
	SyncCursor           *string `json:"-"`
	LastSyncedAt         *string `json:"last_synced_at,omitempty"`
	CreatedAt            string  `json:"created_at"`
	AccountCount         int     `json:"account_count"`
}

type SyncRun struct {
	ID           string  `json:"id"`
	ConnectionID string  `json:"connection_id"`
	StartedAt    string  `json:"started_at"`
	FinishedAt   *string `json:"finished_at,omitempty"`
	Status       string  `json:"status"`
	AddedCount   int     `json:"added_count"`
	UpdatedCount int     `json:"updated_count"`
	RemovedCount int     `json:"removed_count"`
	ErrorMessage *string `json:"error_message,omitempty"`
}

type BudgetPeriod struct {
	ID                    string  `json:"id"`
	CategoryID            string  `json:"category_id"`
	Month                 string  `json:"month"`
	BudgetedCents         int64   `json:"budgeted_cents"`
	RolloverOverrideCents *int64  `json:"rollover_override_cents,omitempty"`
	Notes                 *string `json:"notes,omitempty"`
}

type BudgetCategoryView struct {
	Category              Category `json:"category"`
	BudgetedCents         int64    `json:"budgeted_cents"`
	InheritedBudget       bool     `json:"inherited_budget"`
	RolloverInCents       int64    `json:"rollover_in_cents"`
	RolloverOverrideCents *int64   `json:"rollover_override_cents,omitempty"`
	SpentCents            int64    `json:"spent_cents"`
	AvailableCents        int64    `json:"available_cents"`
	ProgressPct           float64  `json:"progress_pct"`
}

type BudgetGroupView struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	Kind            string               `json:"kind"`
	BudgetedCents   int64                `json:"budgeted_cents"`
	RolloverInCents int64                `json:"rollover_in_cents"`
	SpentCents      int64                `json:"spent_cents"`
	AvailableCents  int64                `json:"available_cents"`
	Categories      []BudgetCategoryView `json:"categories"`
}

type MonthlyBudgetSummary struct {
	Month                   string            `json:"month"`
	PlannedIncomeCents      int64             `json:"planned_income_cents"`
	ActualIncomeCents       int64             `json:"actual_income_cents"`
	TotalBudgetedCents      int64             `json:"total_budgeted_cents"`
	TotalRolloverInCents    int64             `json:"total_rollover_in_cents"`
	TotalSpentCents         int64             `json:"total_spent_cents"`
	TotalAvailableCents     int64             `json:"total_available_cents"`
	UncategorizedSpentCents int64             `json:"uncategorized_spent_cents"`
	Groups                  []BudgetGroupView `json:"groups"`
}

type RuleCondition struct {
	Field string `json:"field"` // description, merchant, account_id, amount_cents, type
	Op    string `json:"op"`    // contains, equals, starts_with, regex, gt, lt, gte, lte
	Value string `json:"value"`
}

type RuleConditions struct {
	MatchMode string          `json:"match_mode"` // all (default) | any
	Criteria  []RuleCondition `json:"criteria"`
}

type RuleActions struct {
	SetDisplayName        *string  `json:"set_display_name,omitempty"`
	SetCategoryID         *string  `json:"set_category_id,omitempty"`
	SetType               *string  `json:"set_type,omitempty"`
	AddTagIDs             []string `json:"add_tag_ids,omitempty"`
	SetExcludedFromBudget *bool    `json:"set_excluded_from_budget,omitempty"`
}

type Rule struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Priority   int            `json:"priority"`
	Conditions RuleConditions `json:"conditions"`
	Actions    RuleActions    `json:"actions"`
	IsEnabled  bool           `json:"is_enabled"`
	CreatedAt  string         `json:"created_at"`
	UpdatedAt  string         `json:"updated_at"`
}

type RuleApplyMatch struct {
	TransactionID string      `json:"transaction_id"`
	Date          string      `json:"date"`
	DisplayName   string      `json:"display_name"`
	AmountCents   int64       `json:"amount_cents"`
	Actions       RuleActions `json:"actions"`
}

type RuleApplyResult struct {
	DryRun       bool             `json:"dry_run"`
	ScannedCount int              `json:"scanned_count"`
	MatchedCount int              `json:"matched_count"`
	AppliedCount int              `json:"applied_count"`
	Matches      []RuleApplyMatch `json:"matches"`
}

type RecurringSuggestion struct {
	AccountID          string `json:"account_id"`
	AccountName        string `json:"account_name"`
	SuggestedName      string `json:"suggested_name"`
	AverageAmountCents int64  `json:"average_amount_cents"`
	Type               string `json:"type"`
	Frequency          string `json:"frequency"`
	LastDate           string `json:"last_date"`
	NextExpectedDate   string `json:"next_expected_date"`
	Occurrences        int    `json:"occurrences"`
	Confidence         string `json:"confidence"` // high | medium
}

type HoldingView struct {
	ID                  string   `json:"id"`
	AccountID           string   `json:"account_id"`
	AccountName         string   `json:"account_name"`
	AccountSubtype      string   `json:"account_subtype"`
	SecurityID          string   `json:"security_id"`
	Ticker              *string  `json:"ticker,omitempty"`
	SecurityName        string   `json:"security_name"`
	SecurityType        string   `json:"security_type"`
	AssetClass          string   `json:"asset_class"`
	SnapshotDate        string   `json:"snapshot_date"`
	QuantityMicros      int64    `json:"quantity_micros"`
	PriceMicros         int64    `json:"price_micros"`
	MarketValueCents    int64    `json:"market_value_cents"`
	CostBasisCents      *int64   `json:"cost_basis_cents,omitempty"`
	CostBasisSource     string   `json:"cost_basis_source,omitempty"`
	UnrealizedGainCents *int64   `json:"unrealized_gain_cents,omitempty"`
	UnrealizedGainPct   *float64 `json:"unrealized_gain_pct,omitempty"`
	WeightPct           float64  `json:"weight_pct"`
	ExpenseRatioPct     *float64 `json:"expense_ratio_pct,omitempty"`
	ExpenseRatioSource  string   `json:"expense_ratio_source,omitempty"`
	AnnualFeeCents      int64    `json:"annual_fee_cents,omitempty"`
	Source              string   `json:"source"`
}

type AllocationSlice struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	ValueCents int64   `json:"value_cents"`
	Pct        float64 `json:"pct"`
}

type MonthlyAmountPoint struct {
	Month       string `json:"month"`
	AmountCents int64  `json:"amount_cents"`
}

type InvestmentTransactionView struct {
	ID             string  `json:"id"`
	AccountID      string  `json:"account_id"`
	AccountName    string  `json:"account_name"`
	SecurityID     *string `json:"security_id,omitempty"`
	Ticker         *string `json:"ticker,omitempty"`
	SecurityName   *string `json:"security_name,omitempty"`
	Date           string  `json:"date"`
	Subtype        string  `json:"subtype"`
	QuantityMicros int64   `json:"quantity_micros"`
	PriceMicros    int64   `json:"price_micros"`
	FeesCents      int64   `json:"fees_cents"`
	AmountCents    int64   `json:"amount_cents"`
	Currency       string  `json:"currency"`
	Description    string  `json:"description"`
}

type InvestmentAccountSummary struct {
	AccountID           string `json:"account_id"`
	AccountName         string `json:"account_name"`
	AccountSubtype      string `json:"account_subtype"`
	TaxBucket           string `json:"tax_bucket"`
	BalanceCents        int64  `json:"balance_cents"`
	HoldingsValueCents  int64  `json:"holdings_value_cents"`
	CostBasisCents      int64  `json:"cost_basis_cents"`
	UnrealizedGainCents int64  `json:"unrealized_gain_cents"`
}

type AggregatedPosition struct {
	Key                       string   `json:"key"`
	PrimarySecurityID         string   `json:"primary_security_id,omitempty"`
	Ticker                    string   `json:"ticker,omitempty"`
	SecurityName              string   `json:"security_name"`
	AssetClass                string   `json:"asset_class"`
	SecurityType              string   `json:"security_type"`
	AccountCount              int      `json:"account_count"`
	QuantityMicros            int64    `json:"quantity_micros"`
	MarketValueCents          int64    `json:"market_value_cents"`
	CostBasisCents            *int64   `json:"cost_basis_cents,omitempty"`
	UnrealizedGainCents       *int64   `json:"unrealized_gain_cents,omitempty"`
	UnrealizedGainPct         *float64 `json:"unrealized_gain_pct,omitempty"`
	WeightPct                 float64  `json:"weight_pct"`
	Trailing12MDividendsCents int64    `json:"trailing_12m_dividends_cents"`
	TrailingYieldPct          float64  `json:"trailing_yield_pct"`
	YieldOnCostPct            float64  `json:"yield_on_cost_pct"`
	ExpenseRatioPct           *float64 `json:"expense_ratio_pct,omitempty"`
	AnnualFeeCents            int64    `json:"annual_fee_cents,omitempty"`
}

type ConcentrationMetrics struct {
	TopHoldingLabel      string   `json:"top_holding_label"`
	TopHoldingPct        float64  `json:"top_holding_pct"`
	Top3WeightPct        float64  `json:"top3_weight_pct"`
	Top5WeightPct        float64  `json:"top5_weight_pct"`
	SingleStockWeightPct float64  `json:"single_stock_weight_pct"`
	CashDragCents        int64    `json:"cash_drag_cents"`
	CashDragPct          float64  `json:"cash_drag_pct"`
	UnclassifiedCents    int64    `json:"unclassified_cents"`
	UnclassifiedPct      float64  `json:"unclassified_pct"`
	Alerts               []string `json:"alerts"`
}

type TaxLossCandidate struct {
	AccountID            string   `json:"account_id"`
	AccountName          string   `json:"account_name"`
	TaxBucket            string   `json:"tax_bucket"`
	SecurityID           string   `json:"security_id"`
	Ticker               string   `json:"ticker,omitempty"`
	SecurityName         string   `json:"security_name"`
	Taxable              bool     `json:"taxable"`
	MarketValueCents     int64    `json:"market_value_cents"`
	CostBasisCents       int64    `json:"cost_basis_cents"`
	UnrealizedLossCents  int64    `json:"unrealized_loss_cents"`
	LossPct              float64  `json:"loss_pct"`
	EstTaxSavings24Cents int64    `json:"est_tax_savings_24_cents"`
	EffectiveTaxRatePct  float64  `json:"effective_tax_rate_pct"`
	EstTaxSavingsCents   int64    `json:"est_tax_savings_cents"`
	HoldingPeriod        string   `json:"holding_period"` // short_term | long_term | mixed | unknown
	WashSaleRisk         bool     `json:"wash_sale_risk"`
	WashSaleInIRA        bool     `json:"wash_sale_in_ira"`
	WashSaleDetails      string   `json:"wash_sale_details,omitempty"`
	WashSaleClearDate    string   `json:"wash_sale_clear_date,omitempty"`
	ReplacementTickers   []string `json:"replacement_tickers,omitempty"`
	Guidance             []string `json:"guidance,omitempty"`
}

type CharitableLotCandidate struct {
	AccountID            string  `json:"account_id"`
	AccountName          string  `json:"account_name"`
	SecurityID           string  `json:"security_id"`
	Ticker               string  `json:"ticker,omitempty"`
	SecurityName         string  `json:"security_name"`
	MarketValueCents     int64   `json:"market_value_cents"`
	CostBasisCents       int64   `json:"cost_basis_cents"`
	UnrealizedGainCents  int64   `json:"unrealized_gain_cents"`
	GainPct              float64 `json:"gain_pct"`
	CapGainsTaxAvoidedCents int64 `json:"cap_gains_tax_avoided_cents"`
}

type TaxHarvestingSummary struct {
	TotalHarvestableLossCents     int64                    `json:"total_harvestable_loss_cents"`
	YTDRealizedGainsEstCents      int64                    `json:"ytd_realized_gains_est_cents"`
	OrdinaryIncomeOffsetCents     int64                    `json:"ordinary_income_offset_cents"`
	CarryforwardLossCents         int64                    `json:"carryforward_loss_cents"`
	EstimatedTotalTaxSavingsCents int64                    `json:"estimated_total_tax_savings_cents"`
	EffectiveOrdinaryRatePct      float64                  `json:"effective_ordinary_rate_pct"`
	EffectiveLTCGRatePct          float64                  `json:"effective_ltcg_rate_pct"`
	TaxGainHarvestingNote         string                   `json:"tax_gain_harvesting_note,omitempty"`
	CharitableCandidates          []CharitableLotCandidate `json:"charitable_candidates"`
}

type HoldingIncomeSummary struct {
	Key              string  `json:"key"`
	Ticker           string  `json:"ticker,omitempty"`
	SecurityName     string  `json:"security_name"`
	AccountName      string  `json:"account_name"`
	Trailing12MCents int64   `json:"trailing_12m_cents"`
	PaymentCount     int     `json:"payment_count"`
	MarketValueCents int64   `json:"market_value_cents"`
	TrailingYieldPct float64 `json:"trailing_yield_pct"`
	YieldOnCostPct   float64 `json:"yield_on_cost_pct"`
	LastPaidDate     string  `json:"last_paid_date"`
}

type RecommendationComparison struct {
	CurrentLabel               string  `json:"current_label"`
	CurrentYieldPct            float64 `json:"current_yield_pct"`
	CurrentYieldSource         string  `json:"current_yield_source"` // actual_12m | estimated
	CurrentGrossAnnualCents    int64   `json:"current_gross_annual_cents"`
	CurrentFedTaxCents         int64   `json:"current_fed_tax_cents"`
	CurrentStateTaxCents       int64   `json:"current_state_tax_cents"`
	CurrentNetAnnualCents      int64   `json:"current_net_annual_cents"`
	RecommendedLabel           string  `json:"recommended_label"`
	RecommendedYieldPct        float64 `json:"recommended_yield_pct"`
	RecommendedGrossAnnualCents int64  `json:"recommended_gross_annual_cents"`
	RecommendedFedTaxCents     int64   `json:"recommended_fed_tax_cents"`
	RecommendedStateTaxCents   int64   `json:"recommended_state_tax_cents"`
	RecommendedNetAnnualCents  int64   `json:"recommended_net_annual_cents"`
	StateTaxSavingsCents       int64   `json:"state_tax_savings_cents"`
	AnnualTaxSavingsCents      int64   `json:"annual_tax_savings_cents"`
	AnnualExtraNetCents        int64   `json:"annual_extra_net_cents"`
	PrincipalCents             int64   `json:"principal_cents"`
}

type TaxLocationInsight struct {
	Severity   string                    `json:"severity"` // info | warning
	Category   string                    `json:"category,omitempty"` // cash_sweep | taxable_bonds | roth_equity | other
	Title      string                    `json:"title"`
	Detail     string                    `json:"detail"`
	Comparison *RecommendationComparison `json:"comparison,omitempty"`
}

type TaxAwareRebalanceStep struct {
	Priority        int    `json:"priority"`
	Bucket          string `json:"bucket"`
	Action          string `json:"action"` // trim | buy | contribute
	AssetClass      string `json:"asset_class"`
	AssetClassLabel string `json:"asset_class_label"`
	AmountCents     int64  `json:"amount_cents"`
	Rationale       string `json:"rationale"`
}

type TaxAwareRebalancePlan struct {
	HasTargets             bool                    `json:"has_targets"`
	TotalDriftCents        int64                   `json:"total_drift_cents"`
	TaxAdvantagedCoveredPct float64                `json:"tax_advantaged_covered_pct"`
	Steps                  []TaxAwareRebalanceStep `json:"steps"`
}

type YTDTaxSummary struct {
	TaxYear                  int    `json:"tax_year"`
	TaxableQualifiedDivCents int64  `json:"taxable_qualified_div_cents"`
	TaxableOrdinaryDivCents  int64  `json:"taxable_ordinary_div_cents"`
	TaxableInterestCents     int64  `json:"taxable_interest_cents"`
	TaxableCapGainsDistCents int64  `json:"taxable_cap_gains_dist_cents"`
	TaxableSellProceedsCents int64  `json:"taxable_sell_proceeds_cents"`
	EstimatedFederalTaxCents int64  `json:"estimated_federal_tax_cents"`
	EstimatedStateTaxCents   int64  `json:"estimated_state_tax_cents"`
	EstimatedTotalTaxCents   int64  `json:"estimated_total_tax_cents"`
	Note                     string `json:"note"`
}

type HoldingFeeItem struct {
	SecurityID                  string   `json:"security_id"`
	Ticker                      string   `json:"ticker,omitempty"`
	SecurityName                string   `json:"security_name"`
	MarketValueCents            int64    `json:"market_value_cents"`
	ExpenseRatioPct             float64  `json:"expense_ratio_pct"`
	Source                      string   `json:"source"` // override | builtin | equity_zero | cash_zero | unknown
	AnnualFeeCents              int64    `json:"annual_fee_cents"`
	HighFeeFlag                 bool     `json:"high_fee_flag"`
	UnknownER                   bool     `json:"unknown_er,omitempty"`
	LowerCostAlternatives       []string `json:"lower_cost_alternatives,omitempty"`
	PotentialAnnualSavingsCents int64    `json:"potential_annual_savings_cents"`
}

type FeeAnalysis struct {
	WeightedExpenseRatioPct float64          `json:"weighted_expense_ratio_pct"`
	TotalAnnualFeeCents     int64            `json:"total_annual_fee_cents"`
	TenYearFeeDragCents     int64            `json:"ten_year_fee_drag_cents"`
	HighFeeCount            int              `json:"high_fee_count"`
	UnknownERCount          int              `json:"unknown_er_count"`
	Holdings                []HoldingFeeItem `json:"holdings"`
}

type DividendForecastMonth struct {
	Month          string   `json:"month"`
	ProjectedCents int64    `json:"projected_cents"`
	TopPayers      []string `json:"top_payers,omitempty"`
}

type DividendForecast struct {
	ProjectedAnnualCents int64                   `json:"projected_annual_cents"`
	Months               []DividendForecastMonth `json:"months"`
}

type TaxProfileSummary struct {
	StateCode             string  `json:"state_code"`
	StateName             string  `json:"state_name"`
	StateConfigured       bool    `json:"state_configured"`
	FilingStatus          string  `json:"filing_status"`
	FederalMarginalPct    float64 `json:"federal_marginal_pct"`
	EffectiveStateRatePct float64 `json:"effective_state_rate_pct"`
	LongTermCapGainsPct   float64 `json:"long_term_cap_gains_pct"`
	CombinedOrdinaryPct   float64 `json:"combined_ordinary_pct"`
	HasStateIncomeTax     bool    `json:"has_state_income_tax"`
	Saved                 bool    `json:"saved"`
}

type InvestmentAnalytics struct {
	TotalTrackedMarketValueCents int64                  `json:"total_tracked_market_value_cents"`
	CostBasisCoveragePct         float64                `json:"cost_basis_coverage_pct"`
	MissingCostBasisCount        int                    `json:"missing_cost_basis_count"`
	TotalUnrealizedGainPct       float64                `json:"total_unrealized_gain_pct"`
	Trailing12MDividendsCents    int64                  `json:"trailing_12m_dividends_cents"`
	Trailing12MCapGainsDistCents int64                  `json:"trailing_12m_cap_gains_dist_cents"`
	ProjectedAnnualIncomeCents   int64                  `json:"projected_annual_income_cents"`
	TrailingPortfolioYieldPct    float64                `json:"trailing_portfolio_yield_pct"`
	PortfolioYieldOnCostPct      float64                `json:"portfolio_yield_on_cost_pct"`
	Trailing12MBuysCents         int64                  `json:"trailing_12m_buys_cents"`
	Trailing12MSellsCents        int64                  `json:"trailing_12m_sells_cents"`
	Trailing12MFeesCents         int64                  `json:"trailing_12m_fees_cents"`
	Trailing12MNetFlowsCents     int64                  `json:"trailing_12m_net_flows_cents"`
	Trailing12MRSUSharesMicros   int64                  `json:"trailing_12m_rsu_shares_micros"`
	PositionsByTicker            []AggregatedPosition   `json:"positions_by_ticker"`
	Concentration                ConcentrationMetrics   `json:"concentration"`
	TaxLossCandidates            []TaxLossCandidate     `json:"tax_loss_candidates"`
	DividendsByHolding           []HoldingIncomeSummary `json:"dividends_by_holding"`
	TaxLocationInsights          []TaxLocationInsight   `json:"tax_location_insights"`
	TaxProfile                   *TaxProfileSummary     `json:"tax_profile,omitempty"`
	TaxHarvesting                *TaxHarvestingSummary  `json:"tax_harvesting,omitempty"`
	TaxAwareRebalance            *TaxAwareRebalancePlan `json:"tax_aware_rebalance,omitempty"`
	YTDTax                       *YTDTaxSummary         `json:"ytd_tax,omitempty"`
	FeeAnalysis                  *FeeAnalysis           `json:"fee_analysis,omitempty"`
	DividendForecast             *DividendForecast      `json:"dividend_forecast,omitempty"`
	MissingInfo                  []MissingInfoItem      `json:"missing_info,omitempty"`
}

type HoldingSnapshotPoint struct {
	Date                string `json:"date"`
	QuantityMicros      int64  `json:"quantity_micros"`
	PriceMicros         int64  `json:"price_micros"`
	MarketValueCents    int64  `json:"market_value_cents"`
	CostBasisCents      *int64 `json:"cost_basis_cents,omitempty"`
	UnrealizedGainCents *int64 `json:"unrealized_gain_cents,omitempty"`
}

type InvestmentTxnFilter struct {
	StartDate  string
	EndDate    string
	AccountID  string
	SecurityID string
	Ticker     string
	Subtype    string
	Limit      int
}

type InvestmentActivitySummary struct {
	BuysCents      int64 `json:"buys_cents"`
	SellsCents     int64 `json:"sells_cents"`
	DividendsCents int64 `json:"dividends_cents"`
	InterestCents  int64 `json:"interest_cents"`
	FeesCents      int64 `json:"fees_cents"`
	NetFlowsCents  int64 `json:"net_flows_cents"`
	Count          int   `json:"count"`
}

type HoldingDetail struct {
	SecurityID           string                      `json:"security_id"`
	Ticker               string                      `json:"ticker,omitempty"`
	SecurityName         string                      `json:"security_name"`
	SecurityType         string                      `json:"security_type"`
	AssetClass           string                      `json:"asset_class"`
	Range                string                      `json:"range"`
	ExpenseRatioPct      *float64                    `json:"expense_ratio_pct,omitempty"`
	ExpenseRatioSource   string                      `json:"expense_ratio_source,omitempty"`
	AnnualFeeCents       int64                       `json:"annual_fee_cents"`
	QuantityMicros       int64                       `json:"quantity_micros"`
	PriceMicros          int64                       `json:"price_micros"`
	AvgCostPerShareMicros int64                      `json:"avg_cost_per_share_micros"`
	MarketValueCents     int64                       `json:"market_value_cents"`
	CostBasisCents       *int64                      `json:"cost_basis_cents,omitempty"`
	UnrealizedGainCents  *int64                      `json:"unrealized_gain_cents,omitempty"`
	UnrealizedGainPct    *float64                    `json:"unrealized_gain_pct,omitempty"`
	PortfolioWeightPct   float64                     `json:"portfolio_weight_pct"`
	AllTimeDividendsCents int64                      `json:"all_time_dividends_cents"`
	AllTimeFeesCents     int64                       `json:"all_time_fees_cents"`
	TotalReturnCents     *int64                      `json:"total_return_cents,omitempty"`
	Trailing12MDivCents  int64                       `json:"trailing_12m_div_cents"`
	TrailingYieldPct     float64                     `json:"trailing_yield_pct"`
	YieldOnCostPct       float64                     `json:"yield_on_cost_pct"`
	PaymentCadence       string                      `json:"payment_cadence,omitempty"`
	NextEstPayDate       string                      `json:"next_est_pay_date,omitempty"`
	PeriodStartValueCents int64                      `json:"period_start_value_cents"`
	PeriodChangeCents    int64                       `json:"period_change_cents"`
	PeriodChangePct      float64                     `json:"period_change_pct"`
	WashSaleRisk         bool                        `json:"wash_sale_risk"`
	WashSaleInIRA        bool                        `json:"wash_sale_in_ira"`
	WashSaleDetails      string                      `json:"wash_sale_details,omitempty"`
	WashSaleClearDate    string                      `json:"wash_sale_clear_date,omitempty"`
	AccountBreakdown     []HoldingView               `json:"account_breakdown"`
	Snapshots            []HoldingSnapshotPoint      `json:"snapshots"`
	Activity             []InvestmentTransactionView `json:"activity"`
	PeriodSummary        InvestmentActivitySummary   `json:"period_summary"`
}

type PortfolioSummary struct {
	TotalHoldingsValueCents      int64                       `json:"total_holdings_value_cents"`
	TotalInvestmentAccountsCents int64                       `json:"total_investment_accounts_cents"`
	TotalCostBasisCents          int64                       `json:"total_cost_basis_cents"`
	TotalUnrealizedGainCents     int64                       `json:"total_unrealized_gain_cents"`
	HistoryRange                 string                      `json:"history_range,omitempty"`
	Holdings                     []HoldingView               `json:"holdings"`
	AllocationByAssetClass       []AllocationSlice           `json:"allocation_by_asset_class"`
	AllocationBySecurityType     []AllocationSlice           `json:"allocation_by_security_type"`
	AllocationByTaxBucket        []AllocationSlice           `json:"allocation_by_tax_bucket"`
	AllocationTargets            map[string]float64          `json:"allocation_targets"`
	PortfolioHistory             []DailyBalancePoint         `json:"portfolio_history"`
	AccountSummaries             []InvestmentAccountSummary  `json:"account_summaries"`
	MonthlyDividends             []MonthlyAmountPoint        `json:"monthly_dividends"`
	RecentActivity               []InvestmentTransactionView `json:"recent_activity"`
	Analytics                    *InvestmentAnalytics        `json:"analytics,omitempty"`
}

type Goal struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	TargetCents        int64   `json:"target_cents"`
	CurrentCents       int64   `json:"current_cents"`
	EffectiveCents     int64   `json:"effective_cents"`
	RemainingCents     int64   `json:"remaining_cents"`
	ProgressPct        float64 `json:"progress_pct"`
	MonthlyNeededCents *int64  `json:"monthly_needed_cents,omitempty"`
	TargetDate         *string `json:"target_date,omitempty"`
	AccountID          *string `json:"account_id,omitempty"`
	AccountName        *string `json:"account_name,omitempty"`
	CategoryID         *string `json:"category_id,omitempty"`
	Notes              *string `json:"notes,omitempty"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}

type NetWorthPoint struct {
	Date             string `json:"date"`
	CashCents        int64  `json:"cash_cents"`
	InvestmentsCents int64  `json:"investments_cents"`
	OtherAssetsCents int64  `json:"other_assets_cents"`
	LiabilitiesCents int64  `json:"liabilities_cents"`
	NetWorthCents    int64  `json:"net_worth_cents"`
}

type NetWorthHistory struct {
	Range                string          `json:"range"`
	StartDate            string          `json:"start_date"`
	EndDate              string          `json:"end_date"`
	CurrentNetWorthCents int64           `json:"current_net_worth_cents"`
	ChangeCents          int64           `json:"change_cents"`
	ChangePct            float64         `json:"change_pct"`
	CashCents            int64           `json:"cash_cents"`
	InvestmentsCents     int64           `json:"investments_cents"`
	OtherAssetsCents     int64           `json:"other_assets_cents"`
	LiabilitiesCents     int64           `json:"liabilities_cents"`
	Series               []NetWorthPoint `json:"series"`
	Accounts             []Account       `json:"accounts"`
}

type PushSubscription struct {
	ID              string  `json:"id"`
	UserID          string  `json:"user_id"`
	Endpoint        string  `json:"endpoint"`
	P256DHEncrypted string  `json:"-"`
	AuthEncrypted   string  `json:"-"`
	DeviceLabel     string  `json:"device_label"`
	PrivacyMode     *bool   `json:"privacy_mode"`
	CreatedAt       string  `json:"created_at"`
	LastUsedAt      *string `json:"last_used_at,omitempty"`
}

type NotificationPrefs struct {
	Enabled                   bool   `json:"enabled"`
	PrivacyMode               bool   `json:"privacy_mode"`
	LargeTransactionEnabled   bool   `json:"large_transaction_enabled"`
	LargeTransactionCents     int64  `json:"large_transaction_cents"`
	LargeTransactionDirection string `json:"large_transaction_direction"` // outflows | both
	LowBalanceEnabled         bool   `json:"low_balance_enabled"`
	LowBalanceCents           int64  `json:"low_balance_cents"`
	LowBalanceDays            int    `json:"low_balance_days"`
	UpcomingBillsEnabled      bool   `json:"upcoming_bills_enabled"`
	UpcomingBillsDays         int    `json:"upcoming_bills_days"`
	SyncErrorsEnabled         bool   `json:"sync_errors_enabled"`
	DuplicatesEnabled         bool   `json:"duplicates_enabled"`
	PriceHikesEnabled         bool   `json:"price_hikes_enabled"`
	UncategorizedEnabled      bool   `json:"uncategorized_enabled"`
	UncategorizedMinCount     int    `json:"uncategorized_min_count"`
	QuietHoursEnabled         bool   `json:"quiet_hours_enabled"`
	QuietStartHour            int    `json:"quiet_start_hour"`
	QuietEndHour              int    `json:"quiet_end_hour"`
	Timezone                  string `json:"timezone"`
}

type InstitutionIcon struct {
	CacheKey    string  `json:"cache_key"`
	DisplayName string  `json:"display_name"`
	Domain      *string `json:"domain,omitempty"`
	ContentType string  `json:"content_type"`
	DataBase64  string  `json:"-"`
	BrandColor  *string `json:"brand_color,omitempty"`
	Source      string  `json:"source"`
	FetchedAt   string  `json:"fetched_at"`
	UpdatedAt   string  `json:"updated_at"`
}
