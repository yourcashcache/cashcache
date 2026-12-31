package domain

import "math"

type Account struct {
	ID                       string  `json:"id"`
	ConnectionID             *string `json:"connection_id,omitempty"`
	Provider                 *string `json:"provider,omitempty"`
	InstitutionName          *string `json:"institution_name,omitempty"`
	InstitutionDomain        *string `json:"institution_domain,omitempty"`
	IconKey                  *string `json:"icon_key,omitempty"`
	IconURL                  *string `json:"icon_url,omitempty"`
	BrandColor               *string `json:"brand_color,omitempty"`
	ExternalID               *string `json:"external_id,omitempty"`
	Name                     string  `json:"name"`
	CustomName               *string `json:"custom_name,omitempty"`
	Mask                     *string `json:"mask,omitempty"`
	Type                     string  `json:"type"`
	Subtype                  string  `json:"subtype"`
	Currency                 string  `json:"currency"`
	CurrentBalanceCents      int64   `json:"current_balance_cents"`
	EffectiveBalanceCents    int64   `json:"effective_balance_cents"`
	OwnershipPct             float64 `json:"ownership_pct"`
	PropertyAddress          *string `json:"property_address,omitempty"`
	ValuationProvider        *string `json:"valuation_provider,omitempty"`
	ValuationLowCents        *int64  `json:"valuation_low_cents,omitempty"`
	ValuationHighCents       *int64  `json:"valuation_high_cents,omitempty"`
	LastValuationAt          *string `json:"last_valuation_at,omitempty"`
	LinkedLiabilityAccountID *string `json:"linked_liability_account_id,omitempty"`
	AvailableBalanceCents    *int64  `json:"available_balance_cents,omitempty"`
	IncludeInNetWorth        bool    `json:"include_in_net_worth"`
	IncludeInBudget          bool    `json:"include_in_budget"`
	IsHidden                 bool    `json:"is_hidden"`
	CreatedAt                string  `json:"created_at"`
	UpdatedAt                string  `json:"updated_at"`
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
	ID                    string  `json:"id"`
	GroupID               string  `json:"group_id"`
	Name                  string  `json:"name"`
	Icon                  string  `json:"icon"`
	Color                 string  `json:"color"`
	RolloverEnabled       bool    `json:"rollover_enabled"`
	RolloverAllowNegative bool    `json:"rollover_allow_negative"`
	RolloverCapCents      *int64  `json:"rollover_cap_cents,omitempty"`
	BudgetCadence         string  `json:"budget_cadence"` // monthly | quarterly | annual
	SinkingTargetCents    *int64  `json:"sinking_target_cents,omitempty"`
	SinkingTargetDate     *string `json:"sinking_target_date,omitempty"`
	IsArchived            bool    `json:"is_archived"`
	SortOrder             int     `json:"sort_order"`
}

type TransactionRewardEstimate struct {
	EstimatedCents   int64   `json:"estimated_cents"`
	EffectivePct     float64 `json:"effective_pct"`
	Rate             float64 `json:"rate"`
	Currency         string  `json:"currency"`
	BestCardName     string  `json:"best_card_name,omitempty"`
	BestEffectivePct float64 `json:"best_effective_pct,omitempty"`
	MissedCents      int64   `json:"missed_cents,omitempty"`
}

type Transaction struct {
	ID                   string                     `json:"id"`
	AccountID            string                     `json:"account_id"`
	AccountName          string                     `json:"account_name,omitempty"`
	ExternalID           *string                    `json:"external_id,omitempty"`
	PendingExternalID    *string                    `json:"pending_external_id,omitempty"`
	Date                 string                     `json:"date"`
	AuthorizedDate       *string                    `json:"authorized_date,omitempty"`
	AmountCents          int64                      `json:"amount_cents"`
	Currency             string                     `json:"currency"`
	MerchantName         *string                    `json:"merchant_name,omitempty"`
	OriginalDescription  string                     `json:"original_description"`
	DisplayName          string                     `json:"display_name"`
	CategoryID           *string                    `json:"category_id,omitempty"`
	CategoryName         *string                    `json:"category_name,omitempty"`
	CategoryColor        *string                    `json:"category_color,omitempty"`
	RecurringRuleID      *string                    `json:"recurring_rule_id,omitempty"`
	Status               string                     `json:"status"`
	Type                 string                     `json:"type"`
	TransferPairID       *string                    `json:"transfer_pair_id,omitempty"`
	Notes                *string                    `json:"notes,omitempty"`
	IsExcludedFromBudget bool                       `json:"is_excluded_from_budget"`
	IsManual             bool                       `json:"is_manual"`
	UserModifiedAt       *string                    `json:"user_modified_at,omitempty"`
	ReviewedAt           *string                    `json:"reviewed_at,omitempty"`
	RawJSON              *string                    `json:"-"`
	CreatedAt            string                     `json:"created_at"`
	UpdatedAt            string                     `json:"updated_at"`
	Splits               []TransactionSplit         `json:"splits,omitempty"`
	Tags                 []Tag                      `json:"tags,omitempty"`
	EstimatedReward      *TransactionRewardEstimate `json:"estimated_reward,omitempty"`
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
	AccountID      string
	CategoryID     string
	TagID          string
	Search         string
	StartDate      string
	EndDate        string
	Type           string
	Status         string
	SortBy         string
	UnreviewedOnly bool
	MinAmountCents *int64
	MaxAmountCents *int64
	Limit          int
	Offset         int
}

type MerchantAlias struct {
	ID            string  `json:"id"`
	Pattern       string  `json:"pattern"`
	CanonicalName string  `json:"canonical_name"`
	CategoryID    *string `json:"category_id,omitempty"`
	CreatedAt     string  `json:"created_at"`
}

type MerchantSummary struct {
	CanonicalName        string  `json:"canonical_name"`
	VisitCount           int     `json:"visit_count"`
	TotalSpentCents      int64   `json:"total_spent_cents"`
	AvgTicketCents       int64   `json:"avg_ticket_cents"`
	LastDate             string  `json:"last_date"`
	DominantCategoryID   *string `json:"dominant_category_id,omitempty"`
	DominantCategoryName *string `json:"dominant_category_name,omitempty"`
	IsRecurring          bool    `json:"is_recurring"`
	HasAlias             bool    `json:"has_alias"`
}

type MerchantInsights struct {
	CanonicalName        string               `json:"canonical_name"`
	RawVariants          []string             `json:"raw_variants"`
	TotalSpentCents      int64                `json:"total_spent_cents"`
	YTDSpentCents        int64                `json:"ytd_spent_cents"`
	PriorYearSpentCents  int64                `json:"prior_year_spent_cents"`
	YoYDeltaPct          *float64             `json:"yoy_delta_pct,omitempty"`
	VisitCount           int                  `json:"visit_count"`
	AvgTicketCents       int64                `json:"avg_ticket_cents"`
	IsRecurring          bool                 `json:"is_recurring"`
	DominantCategoryID   *string              `json:"dominant_category_id,omitempty"`
	DominantCategoryName *string              `json:"dominant_category_name,omitempty"`
	MonthlyTrend         []MonthlyAmountPoint `json:"monthly_trend"`
	RecentTransactions   []Transaction        `json:"recent_transactions"`
	Alias                *MerchantAlias       `json:"alias,omitempty"`
}

type TransferSuggestion struct {
	TransactionID1 string `json:"transaction_id_1"`
	TransactionID2 string `json:"transaction_id_2"`
	AccountName1   string `json:"account_name_1"`
	AccountName2   string `json:"account_name_2"`
	Description1   string `json:"description_1"`
	Description2   string `json:"description_2"`
	Date1          string `json:"date_1"`
	Date2          string `json:"date_2"`
	AmountCents    int64  `json:"amount_cents"`
	DaysApart      int    `json:"days_apart"`
	Confidence     string `json:"confidence"` // high | medium
	Reason         string `json:"reason"`
}

type ReviewQueueItem struct {
	Transaction Transaction `json:"transaction"`
	Reasons     []string    `json:"reasons"`
	Priority    int         `json:"priority"` // higher = more urgent
}

type ReviewQueueCounts struct {
	Total               int `json:"total"`
	Unreviewed          int `json:"unreviewed"`
	Uncategorized       int `json:"uncategorized"`
	LargeCharges        int `json:"large_charges"`
	PossibleDuplicates  int `json:"possible_duplicates"`
	TransferSuggestions int `json:"transfer_suggestions"`
	NewMerchants        int `json:"new_merchants"`
}

type ReviewQueueResponse struct {
	Items               []ReviewQueueItem    `json:"items"`
	Counts              ReviewQueueCounts    `json:"counts"`
	TransferSuggestions []TransferSuggestion `json:"transfer_suggestions"`
}

type DocumentMeta struct {
	ID          string `json:"id"`
	OwnerUserID string `json:"owner_user_id"`
	EntityType  string `json:"entity_type"` // transaction | account | mortgage | general
	EntityID    string `json:"entity_id"`
	Filename    string `json:"filename"`
	MimeType    string `json:"mime_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256Hex   string `json:"sha256_hex"`
	StorageKey  string `json:"-"`
	Notes       string `json:"notes,omitempty"`
	CreatedAt   string `json:"created_at"`
}
