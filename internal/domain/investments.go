package domain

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
	AccountID           string   `json:"account_id"`
	AccountName         string   `json:"account_name"`
	TaxBucket           string   `json:"tax_bucket"`
	SecurityID          string   `json:"security_id"`
	Ticker              string   `json:"ticker,omitempty"`
	SecurityName        string   `json:"security_name"`
	Taxable             bool     `json:"taxable"`
	MarketValueCents    int64    `json:"market_value_cents"`
	CostBasisCents      int64    `json:"cost_basis_cents"`
	UnrealizedLossCents int64    `json:"unrealized_loss_cents"`
	LossPct             float64  `json:"loss_pct"`
	EffectiveTaxRatePct float64  `json:"effective_tax_rate_pct"`
	EstTaxSavingsCents  int64    `json:"est_tax_savings_cents"`
	HoldingPeriod       string   `json:"holding_period"` // short_term | long_term | mixed | unknown
	WashSaleRisk        bool     `json:"wash_sale_risk"`
	WashSaleInIRA       bool     `json:"wash_sale_in_ira"`
	WashSaleDetails     string   `json:"wash_sale_details,omitempty"`
	WashSaleClearDate   string   `json:"wash_sale_clear_date,omitempty"`
	ReplacementTickers  []string `json:"replacement_tickers,omitempty"`
	Guidance            []string `json:"guidance,omitempty"`
}

type CharitableLotCandidate struct {
	AccountID               string  `json:"account_id"`
	AccountName             string  `json:"account_name"`
	SecurityID              string  `json:"security_id"`
	Ticker                  string  `json:"ticker,omitempty"`
	SecurityName            string  `json:"security_name"`
	MarketValueCents        int64   `json:"market_value_cents"`
	CostBasisCents          int64   `json:"cost_basis_cents"`
	UnrealizedGainCents     int64   `json:"unrealized_gain_cents"`
	GainPct                 float64 `json:"gain_pct"`
	CapGainsTaxAvoidedCents int64   `json:"cap_gains_tax_avoided_cents"`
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
	CurrentLabel                string  `json:"current_label"`
	CurrentYieldPct             float64 `json:"current_yield_pct"`
	CurrentYieldSource          string  `json:"current_yield_source"` // actual_12m | estimated
	CurrentGrossAnnualCents     int64   `json:"current_gross_annual_cents"`
	CurrentFedTaxCents          int64   `json:"current_fed_tax_cents"`
	CurrentStateTaxCents        int64   `json:"current_state_tax_cents"`
	CurrentNetAnnualCents       int64   `json:"current_net_annual_cents"`
	RecommendedLabel            string  `json:"recommended_label"`
	RecommendedYieldPct         float64 `json:"recommended_yield_pct"`
	RecommendedGrossAnnualCents int64   `json:"recommended_gross_annual_cents"`
	RecommendedFedTaxCents      int64   `json:"recommended_fed_tax_cents"`
	RecommendedStateTaxCents    int64   `json:"recommended_state_tax_cents"`
	RecommendedNetAnnualCents   int64   `json:"recommended_net_annual_cents"`
	StateTaxSavingsCents        int64   `json:"state_tax_savings_cents"`
	AnnualTaxSavingsCents       int64   `json:"annual_tax_savings_cents"`
	AnnualExtraNetCents         int64   `json:"annual_extra_net_cents"`
	PrincipalCents              int64   `json:"principal_cents"`
}

type TaxLocationInsight struct {
	Severity   string                    `json:"severity"`           // info | warning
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
	HasTargets              bool                    `json:"has_targets"`
	TotalDriftCents         int64                   `json:"total_drift_cents"`
	TaxAdvantagedCoveredPct float64                 `json:"tax_advantaged_covered_pct"`
	Steps                   []TaxAwareRebalanceStep `json:"steps"`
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
	SecurityID            string                      `json:"security_id"`
	Ticker                string                      `json:"ticker,omitempty"`
	SecurityName          string                      `json:"security_name"`
	SecurityType          string                      `json:"security_type"`
	AssetClass            string                      `json:"asset_class"`
	Range                 string                      `json:"range"`
	ExpenseRatioPct       *float64                    `json:"expense_ratio_pct,omitempty"`
	ExpenseRatioSource    string                      `json:"expense_ratio_source,omitempty"`
	AnnualFeeCents        int64                       `json:"annual_fee_cents"`
	QuantityMicros        int64                       `json:"quantity_micros"`
	PriceMicros           int64                       `json:"price_micros"`
	AvgCostPerShareMicros int64                       `json:"avg_cost_per_share_micros"`
	MarketValueCents      int64                       `json:"market_value_cents"`
	CostBasisCents        *int64                      `json:"cost_basis_cents,omitempty"`
	UnrealizedGainCents   *int64                      `json:"unrealized_gain_cents,omitempty"`
	UnrealizedGainPct     *float64                    `json:"unrealized_gain_pct,omitempty"`
	PortfolioWeightPct    float64                     `json:"portfolio_weight_pct"`
	AllTimeDividendsCents int64                       `json:"all_time_dividends_cents"`
	AllTimeFeesCents      int64                       `json:"all_time_fees_cents"`
	TotalReturnCents      *int64                      `json:"total_return_cents,omitempty"`
	Trailing12MDivCents   int64                       `json:"trailing_12m_div_cents"`
	TrailingYieldPct      float64                     `json:"trailing_yield_pct"`
	YieldOnCostPct        float64                     `json:"yield_on_cost_pct"`
	PaymentCadence        string                      `json:"payment_cadence,omitempty"`
	NextEstPayDate        string                      `json:"next_est_pay_date,omitempty"`
	PeriodStartValueCents int64                       `json:"period_start_value_cents"`
	PeriodChangeCents     int64                       `json:"period_change_cents"`
	PeriodChangePct       float64                     `json:"period_change_pct"`
	WashSaleRisk          bool                        `json:"wash_sale_risk"`
	WashSaleInIRA         bool                        `json:"wash_sale_in_ira"`
	WashSaleDetails       string                      `json:"wash_sale_details,omitempty"`
	WashSaleClearDate     string                      `json:"wash_sale_clear_date,omitempty"`
	AccountBreakdown      []HoldingView               `json:"account_breakdown"`
	Snapshots             []HoldingSnapshotPoint      `json:"snapshots"`
	Activity              []InvestmentTransactionView `json:"activity"`
	PeriodSummary         InvestmentActivitySummary   `json:"period_summary"`
	PriceHistory          []MarketPricePoint          `json:"price_history,omitempty"`
}

type MarketPricePoint struct {
	Symbol         string `json:"symbol"`
	Date           string `json:"date"`
	CloseMicros    int64  `json:"close_micros"`
	AdjCloseMicros *int64 `json:"adj_close_micros,omitempty"`
	Currency       string `json:"currency"`
	Source         string `json:"source"`
	FetchedAt      string `json:"fetched_at"`
}

type QuoteLookupResult struct {
	Symbol              string  `json:"symbol"`
	Name                string  `json:"name"`
	SecurityType        string  `json:"security_type"`
	AssetClass          string  `json:"asset_class"`
	Currency            string  `json:"currency"`
	PriceMicros         int64   `json:"price_micros"`
	PreviousCloseMicros int64   `json:"previous_close_micros,omitempty"`
	DayChangePct        float64 `json:"day_change_pct,omitempty"`
	PriceDate           string  `json:"price_date"`
	Source              string  `json:"source"`
}

type QuoteRefreshResult struct {
	Enabled          bool     `json:"enabled"`
	RefreshedSymbols int      `json:"refreshed_symbols"`
	UpdatedHoldings  int      `json:"updated_holdings"`
	UpdatedAccounts  int      `json:"updated_accounts"`
	FailedSymbols    []string `json:"failed_symbols,omitempty"`
	FetchedAt        string   `json:"fetched_at"`
	SkippedCooldown  bool     `json:"skipped_cooldown,omitempty"`
}

type BenchmarkOption struct {
	Symbol string `json:"symbol"`
	Label  string `json:"label"`
}

type BenchmarkSeriesPoint struct {
	Date               string  `json:"date"`
	PortfolioReturnPct float64 `json:"portfolio_return_pct"`
	BenchmarkReturnPct float64 `json:"benchmark_return_pct"`
	PortfolioGrowth10k float64 `json:"portfolio_growth_10k"`
	BenchmarkGrowth10k float64 `json:"benchmark_growth_10k"`
}

type BenchmarkHoldingMover struct {
	Ticker          string  `json:"ticker"`
	SecurityName    string  `json:"security_name"`
	WeightPct       float64 `json:"weight_pct"`
	PeriodReturnPct float64 `json:"period_return_pct"`
	PriceDate       string  `json:"price_date"`
}

type PortfolioBenchmarkResponse struct {
	BenchmarkSymbol         string                  `json:"benchmark_symbol"`
	BenchmarkLabel          string                  `json:"benchmark_label"`
	Range                   string                  `json:"range"`
	StartDate               string                  `json:"start_date"`
	EndDate                 string                  `json:"end_date"`
	HasData                 bool                    `json:"has_data"`
	PortfolioReturnPct      float64                 `json:"portfolio_return_pct"`
	BenchmarkReturnPct      float64                 `json:"benchmark_return_pct"`
	AlphaPct                float64                 `json:"alpha_pct"`
	PortfolioMaxDrawdownPct float64                 `json:"portfolio_max_drawdown_pct"`
	BenchmarkMaxDrawdownPct float64                 `json:"benchmark_max_drawdown_pct"`
	PortfolioVolatilityPct  float64                 `json:"portfolio_volatility_pct"`
	BenchmarkVolatilityPct  float64                 `json:"benchmark_volatility_pct"`
	PricedCoveragePct       float64                 `json:"priced_coverage_pct"`
	PricedHoldingCount      int                     `json:"priced_holding_count"`
	UnpricedHoldingCount    int                     `json:"unpriced_holding_count"`
	LastFetchedAt           string                  `json:"last_fetched_at,omitempty"`
	Stale                   bool                    `json:"stale"`
	Warning                 string                  `json:"warning,omitempty"`
	AvailableBenchmarks     []BenchmarkOption       `json:"available_benchmarks"`
	Series                  []BenchmarkSeriesPoint  `json:"series"`
	HoldingsPerformance     []BenchmarkHoldingMover `json:"holdings_performance"`
}

type PortfolioSummary struct {
	TotalHoldingsValueCents      int64                      `json:"total_holdings_value_cents"`
	TotalInvestmentAccountsCents int64                      `json:"total_investment_accounts_cents"`
	TotalCostBasisCents          int64                      `json:"total_cost_basis_cents"`
	TotalUnrealizedGainCents     int64                      `json:"total_unrealized_gain_cents"`
	PortfolioXIRRPct             *float64                   `json:"portfolio_xirr_pct,omitempty"`
	HistoryRange                 string                     `json:"history_range,omitempty"`
	Holdings                     []HoldingView              `json:"holdings"`
	AllocationByAssetClass       []AllocationSlice          `json:"allocation_by_asset_class"`
	AllocationBySecurityType     []AllocationSlice          `json:"allocation_by_security_type"`
	AllocationByTaxBucket        []AllocationSlice          `json:"allocation_by_tax_bucket"`
	AllocationTargets            map[string]float64         `json:"allocation_targets"`
	PortfolioHistory             []DailyBalancePoint        `json:"portfolio_history"`
	AccountSummaries             []InvestmentAccountSummary `json:"account_summaries"`
	MonthlyDividends             []MonthlyAmountPoint       `json:"monthly_dividends"`
	Analytics                    *InvestmentAnalytics       `json:"analytics,omitempty"`
}
