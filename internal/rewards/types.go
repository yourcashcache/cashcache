package rewards

import "cashcache/internal/domain"

// RewardRule describes a single earn-rate rule for a credit card.
// If MerchantContains is non-empty, the transaction merchant/description must match at least one substring.
// If ExcludeMerchants matches the merchant/description, the rule is skipped.
// Otherwise Category (case-insensitive) must match the transaction category name (or be empty for merchant-only rules).
type RewardRule struct {
	Category         string   `json:"category"`
	MerchantContains []string `json:"merchant_contains,omitempty"`
	ExcludeMerchants []string `json:"exclude_merchants,omitempty"`
	Rate             float64  `json:"rate"`
	CapCents         int64    `json:"cap_cents,omitempty"`
	CapPeriod        string   `json:"cap_period,omitempty"` // "", "monthly", "quarterly", "annual"
	Note             string   `json:"note,omitempty"`
}

// CatalogCard is a structured credit card definition in the rewards catalog.
type CatalogCard struct {
	ID                    string       `json:"id"`
	Issuer                string       `json:"issuer"`
	Name                  string       `json:"name"`
	Aliases               []string     `json:"aliases,omitempty"`
	Currency              string       `json:"currency"` // "cashback", "points", "miles"
	DefaultPointValueCents float64     `json:"default_point_value_cents"`
	AnnualFeeCents        int64        `json:"annual_fee_cents"`
	BaseRate              float64      `json:"base_rate"`
	Rules                 []RewardRule `json:"rules,omitempty"`
}

// CatalogFile represents the bundled or user-refreshed credit card rewards catalog.
type CatalogFile struct {
	Version   string        `json:"version"`
	UpdatedAt string        `json:"updated_at"`
	Source    string        `json:"source,omitempty"`     // "builtin", "url", "import"
	SourceURL string        `json:"source_url,omitempty"`
	Cards     []CatalogCard `json:"cards"`
}

// CardProfile represents the resolved or user-customized reward configuration for one credit card account.
type CardProfile struct {
	AccountID       string       `json:"account_id"`
	CatalogID       string       `json:"catalog_id,omitempty"`
	CardName        string       `json:"card_name"`
	Issuer          string       `json:"issuer,omitempty"`
	Currency        string       `json:"currency"` // "cashback", "points", "miles"
	PointValueCents float64      `json:"point_value_cents"`
	AnnualFeeCents  int64        `json:"annual_fee_cents"`
	BaseRate        float64      `json:"base_rate"`
	Rules           []RewardRule `json:"rules,omitempty"`
	Excluded        bool         `json:"excluded,omitempty"`
	Customized      bool         `json:"customized,omitempty"`
	AutoMatched     bool         `json:"auto_matched,omitempty"`
}

// Settings holds per-user opt-in state for the Credit Card Rewards Optimizer.
type Settings struct {
	Enabled bool `json:"enabled"`
}

// EvalInput supplies data to the reward evaluation engine.
type EvalInput struct {
	Accounts     []domain.Account
	Transactions []domain.Transaction
	Catalog      CatalogFile
	Profiles     map[string]CardProfile
	Range        string
	PeriodStart  string // YYYY-MM-DD
	PeriodEnd    string // YYYY-MM-DD
	PeriodDays   int
}

// SummaryStats aggregates portfolio-wide credit card reward metrics.
type SummaryStats struct {
	TotalSpendCents            int64   `json:"total_spend_cents"`
	EstimatedRewardsCents      int64   `json:"estimated_rewards_cents"`
	OptimalRewardsCents        int64   `json:"optimal_rewards_cents"`
	MissedRewardsCents         int64   `json:"missed_rewards_cents"`
	AvgEffectiveReturnPct      float64 `json:"avg_effective_return_pct"`
	ActualCashbackInflowsCents int64   `json:"actual_cashback_inflows_cents"`
	ActiveCardCount            int     `json:"active_card_count"`
	TotalAnnualFeesCents       int64   `json:"total_annual_fees_cents"`
}

// CardSummary summarizes one credit card account's profile and estimated ROI.
type CardSummary struct {
	AccountID              string      `json:"account_id"`
	AccountName            string      `json:"account_name"`
	InstitutionName        string      `json:"institution_name,omitempty"`
	Mask                   string      `json:"mask,omitempty"`
	Profile                CardProfile `json:"profile"`
	MatchConfidence        float64     `json:"match_confidence"`
	SpendCents             int64       `json:"spend_cents"`
	EstimatedRewardsCents  int64       `json:"estimated_rewards_cents"`
	EffectiveReturnPct     float64     `json:"effective_return_pct"`
	AnnualizedRewardsCents int64       `json:"annualized_rewards_cents"`
	NetAnnualValueCents    int64       `json:"net_annual_value_cents"`
}

// CapProgressItem tracks progress against a capped bonus category or merchant rule.
type CapProgressItem struct {
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	CardName    string  `json:"card_name"`
	Label       string  `json:"label"`
	CapPeriod   string  `json:"cap_period"`
	PeriodKey   string  `json:"period_key"`
	SpentCents  int64   `json:"spent_cents"`
	CapCents    int64   `json:"cap_cents"`
	UsedPct     float64 `json:"used_pct"`
	Rate        float64 `json:"rate"`
	EffectivePct float64 `json:"effective_pct"`
	Note        string  `json:"note,omitempty"`
}

// CategoryBestCard identifies which active card earns the highest effective return for a category.
type CategoryBestCard struct {
	Category     string  `json:"category"`
	AccountID    string  `json:"account_id"`
	AccountName  string  `json:"account_name"`
	CardName     string  `json:"card_name"`
	Rate         float64 `json:"rate"`
	Currency     string  `json:"currency"`
	EffectivePct float64 `json:"effective_pct"`
	Note         string  `json:"note,omitempty"`
}

// MissedCategoryItem aggregates missed reward value per spending category.
type MissedCategoryItem struct {
	Category              string `json:"category"`
	SpendCents            int64  `json:"spend_cents"`
	ActualRewardsCents    int64  `json:"actual_rewards_cents"`
	OptimalRewardsCents   int64  `json:"optimal_rewards_cents"`
	MissedCents           int64  `json:"missed_cents"`
	BestCardName          string `json:"best_card_name"`
	BestAccountID         string `json:"best_account_id"`
}

// MissedTxnItem highlights an individual purchase that would have earned more on another active card.
type MissedTxnItem struct {
	TransactionID       string  `json:"transaction_id"`
	Date                string  `json:"date"`
	Merchant            string  `json:"merchant"`
	Category            string  `json:"category"`
	AmountCents         int64   `json:"amount_cents"`
	UsedAccountID       string  `json:"used_account_id"`
	UsedCardName        string  `json:"used_card_name"`
	UsedEffectivePct    float64 `json:"used_effective_pct"`
	ActualRewardsCents  int64   `json:"actual_rewards_cents"`
	BestAccountID       string  `json:"best_account_id"`
	BestCardName        string  `json:"best_card_name"`
	BestEffectivePct    float64 `json:"best_effective_pct"`
	BestRewardsCents    int64   `json:"best_rewards_cents"`
	MissedCents         int64   `json:"missed_cents"`
}

// RewardsReport is the full API payload returned by GET /api/v1/card-rewards/report.
type RewardsReport struct {
	Enabled               bool                 `json:"enabled"`
	Range                 string               `json:"range"`
	PeriodStart           string               `json:"period_start,omitempty"`
	PeriodEnd             string               `json:"period_end,omitempty"`
	CatalogVersion        string               `json:"catalog_version,omitempty"`
	CatalogSource         string               `json:"catalog_source,omitempty"`
	Summary               SummaryStats         `json:"summary"`
	Cards                 []CardSummary        `json:"cards"`
	CapProgress           []CapProgressItem    `json:"cap_progress"`
	BestCardByCategory    []CategoryBestCard   `json:"best_card_by_category"`
	MissedByCategory      []MissedCategoryItem `json:"missed_by_category"`
	TopMissedTransactions []MissedTxnItem      `json:"top_missed_transactions"`
}
