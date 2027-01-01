package domain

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
	LatestActualAmountCents   *int64  `json:"latest_actual_amount_cents,omitempty"`
	LatestActualDate          *string `json:"latest_actual_date,omitempty"`
	LatestActualTransactionID *string `json:"latest_actual_transaction_id,omitempty"`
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
	SuggestedMonthlyCents int64    `json:"suggested_monthly_cents,omitempty"`
	SinkingProgressPct    float64  `json:"sinking_progress_pct,omitempty"`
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
	AccountID          string  `json:"account_id"`
	AccountName        string  `json:"account_name"`
	AccountType        string  `json:"account_type,omitempty"`
	SuggestedName      string  `json:"suggested_name"`
	MatchPattern       string  `json:"match_pattern,omitempty"`
	CategoryID         *string `json:"category_id,omitempty"`
	CategoryName       *string `json:"category_name,omitempty"`
	AverageAmountCents int64   `json:"average_amount_cents"`
	Type               string  `json:"type"`
	Frequency          string  `json:"frequency"`
	LastDate           string  `json:"last_date"`
	NextExpectedDate   string  `json:"next_expected_date"`
	Occurrences        int     `json:"occurrences"`
	Confidence         string  `json:"confidence"` // high | medium
}
