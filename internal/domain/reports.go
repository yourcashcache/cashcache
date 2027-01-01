package domain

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
	Severity             string `json:"severity"` // warning | info
	Kind                 string `json:"kind"`     // low_balance | duplicate | price_hike
	Title                string `json:"title"`
	Detail               string `json:"detail"`
	ActionTab            string `json:"action_tab,omitempty"`
	RuleID               string `json:"rule_id,omitempty"`
	SuggestedAmountCents *int64 `json:"suggested_amount_cents,omitempty"`
	TransactionDate      string `json:"transaction_date,omitempty"`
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
