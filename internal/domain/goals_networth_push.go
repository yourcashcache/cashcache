package domain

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
