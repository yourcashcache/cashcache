package retirement

// Profile stores user-configured retirement planning, market return, and tax assumptions.
type Profile struct {
	// Demographics
	CurrentAge        int `json:"current_age"`
	RetirementAge     int `json:"retirement_age"`
	LifeExpectancyAge int `json:"life_expectancy_age"`

	// Tax & filing
	TaxYear                   int     `json:"tax_year"`
	FilingStatus              string  `json:"filing_status"` // single | mfj | hoh | mfs
	AnnualGrossIncomeCents    int64   `json:"annual_gross_income_cents"`
	StateTaxRatePct           float64 `json:"state_tax_rate_pct"`
	RetirementEffectiveTaxPct float64 `json:"retirement_effective_tax_pct"` // 0 = auto-estimate
	HSAEligible               bool    `json:"hsa_eligible"`
	HSACoverage               string  `json:"hsa_coverage"` // self | family
	HasMegaBackdoor           bool    `json:"has_mega_backdoor"`

	// Annual contributions (today's dollars, grow at ContribGrowthPct while working)
	AnnualPreTaxContribCents  int64   `json:"annual_pretax_contrib_cents"`
	AnnualEmployerMatchCents  int64   `json:"annual_employer_match_cents"`
	AnnualRothContribCents    int64   `json:"annual_roth_contrib_cents"`
	AnnualHSAContribCents     int64   `json:"annual_hsa_contrib_cents"`
	AnnualTaxableContribCents int64   `json:"annual_taxable_contrib_cents"`
	ContribGrowthPct          float64 `json:"contrib_growth_pct"`

	// Retirement spending & guaranteed income (today's dollars)
	AnnualRetirementSpendCents         int64   `json:"annual_retirement_spend_cents"`
	DropMortgageAtPayoff               bool    `json:"drop_mortgage_at_payoff"`
	SafeWithdrawalRatePct              float64 `json:"safe_withdrawal_rate_pct"`
	SocialSecurityMonthlyCents         int64   `json:"social_security_monthly_cents"`
	SocialSecurityStartAge             int     `json:"social_security_start_age"`
	OtherRetirementIncomeMonthlyCents  int64   `json:"other_retirement_income_monthly_cents"`
	IncludeCashInPortfolio             bool    `json:"include_cash_in_portfolio"`

	// Market return assumptions (nominal %)
	UseHoldingsBlendedReturn bool    `json:"use_holdings_blended_return"`
	CustomReturnPct          float64 `json:"custom_return_pct"`
	CustomVolatilityPct      float64 `json:"custom_volatility_pct"`
	InflationPct             float64 `json:"inflation_pct"`
	USEquityReturnPct        float64 `json:"us_equity_return_pct"`
	IntlEquityReturnPct      float64 `json:"intl_equity_return_pct"`
	FixedIncomeReturnPct     float64 `json:"fixed_income_return_pct"`
	CashReturnPct            float64 `json:"cash_return_pct"`
	AlternativesReturnPct    float64 `json:"alternatives_return_pct"`

	// Display & metadata
	DisplayDollars string `json:"display_dollars"` // real | nominal
	UpdatedAt      string `json:"updated_at,omitempty"`
}

// AssetClassShare captures a user's live holding allocation for an asset class.
type AssetClassShare struct {
	Key               string  `json:"key"`
	Label             string  `json:"label"`
	ValueCents        int64   `json:"value_cents"`
	WeightPct         float64 `json:"weight_pct"`
	ExpectedReturnPct float64 `json:"expected_return_pct"`
	VolatilityPct     float64 `json:"volatility_pct"`
}

// Snapshot holds live financial balances, holdings mix, cash flow, and mortgage info
// extracted from the user's accounts and transactions.
type Snapshot struct {
	// Ownership-adjusted bucket balances
	TaxableInvestmentCents int64 `json:"taxable_investment_cents"`
	TaxDeferredCents       int64 `json:"tax_deferred_cents"`
	RothCents              int64 `json:"roth_cents"`
	HSACents               int64 `json:"hsa_cents"`
	CashCents              int64 `json:"cash_cents"`
	InvestableTotalCents   int64 `json:"investable_total_cents"`
	TraditionalIRACents    int64 `json:"traditional_ira_cents"`
	HomeEquityCents        int64 `json:"home_equity_cents"`

	// Account presence flags
	Has401kAccount           bool `json:"has_401k_account"`
	HasHSAAccount            bool `json:"has_hsa_account"`
	HasRothIRAAccount        bool `json:"has_roth_ira_account"`
	HasTraditionalIRAAccount bool `json:"has_traditional_ira_account"`
	HasTaxableBrokerage      bool `json:"has_taxable_brokerage"`

	// Holdings location & basis details
	AssetClasses                 []AssetClassShare `json:"asset_classes"`
	UsingDefaultAllocation       bool              `json:"using_default_allocation"`
	TaxableCostBasisCents        int64             `json:"taxable_cost_basis_cents"`
	TaxableTrackedMVCents        int64             `json:"taxable_tracked_mv_cents"`
	TaxableFixedIncomeCents      int64             `json:"taxable_fixed_income_cents"`
	TaxableCashSweepCents        int64             `json:"taxable_cash_sweep_cents"`
	TaxableIntlEquityCents       int64             `json:"taxable_intl_equity_cents"`
	TaxableUSEquityCents         int64             `json:"taxable_us_equity_cents"`
	RothFixedIncomeCents         int64             `json:"roth_fixed_income_cents"`
	RothEquityCents              int64             `json:"roth_equity_cents"`
	TaxDeferredFixedIncomeCents  int64             `json:"tax_deferred_fixed_income_cents"`
	TaxDeferredEquityCents       int64             `json:"tax_deferred_equity_cents"`
	TaxableUnrealizedGainCents   int64             `json:"taxable_unrealized_gain_cents"`
	TaxableUnrealizedLossCents   int64             `json:"taxable_unrealized_loss_cents"`
	TaxLossCandidateCount        int               `json:"tax_loss_candidate_count"`
	Trailing12MTaxableDividendsCents int64         `json:"trailing_12m_taxable_dividends_cents"`

	// Cash flow & mortgage context
	ActiveHistoryMonths    int     `json:"active_history_months"`
	AnnualizedIncomeCents  int64   `json:"annualized_income_cents"`
	AnnualizedExpenseCents int64   `json:"annualized_expense_cents"`
	AnnualizedSavingsCents int64   `json:"annualized_savings_cents"`
	SavingsRatePct         float64 `json:"savings_rate_pct"`
	MortgageMonthlyPICents int64   `json:"mortgage_monthly_pi_cents"`
	MortgagePayoffYears    int     `json:"mortgage_payoff_years"`
	MortgageAccountName    string  `json:"mortgage_account_name,omitempty"`
}

// ProjectionYear describes balances, cash flows, and Monte Carlo percentiles for one year.
type ProjectionYear struct {
	YearIndex    int     `json:"year_index"`
	CalendarYear int     `json:"calendar_year"`
	Age          int     `json:"age"`
	Retired      bool    `json:"retired"`
	Deflator     float64 `json:"deflator"`

	// Deterministic nominal end-of-year balances
	TaxableCents      int64 `json:"taxable_cents"`
	TaxDeferredCents  int64 `json:"tax_deferred_cents"`
	RothCents         int64 `json:"roth_cents"`
	HSACents          int64 `json:"hsa_cents"`
	TotalNominalCents int64 `json:"total_nominal_cents"`
	TotalRealCents    int64 `json:"total_real_cents"`

	// Deterministic nominal annual cash flows
	ContributionCents        int64 `json:"contribution_cents"`
	TargetSpendCents         int64 `json:"target_spend_cents"`
	SocialSecurityCents      int64 `json:"social_security_cents"`
	OtherIncomeCents         int64 `json:"other_income_cents"`
	RMDCents                 int64 `json:"rmd_cents"`
	PortfolioWithdrawalCents int64 `json:"portfolio_withdrawal_cents"`
	EstimatedTaxCents        int64 `json:"estimated_tax_cents"`
	ShortfallCents           int64 `json:"shortfall_cents"`

	// Monte Carlo nominal percentiles at this year
	MC10Cents int64 `json:"mc_p10_cents"`
	MC25Cents int64 `json:"mc_p25_cents"`
	MC50Cents int64 `json:"mc_p50_cents"`
	MC75Cents int64 `json:"mc_p75_cents"`
	MC90Cents int64 `json:"mc_p90_cents"`
}

// MonteCarloSummary aggregates simulation outcomes across all randomized paths.
type MonteCarloSummary struct {
	Simulations                 int     `json:"simulations"`
	SuccessRatePct              float64 `json:"success_rate_pct"`
	DepletionRiskAge            int     `json:"depletion_risk_age"`
	MedianAtRetirementRealCents int64   `json:"median_at_retirement_real_cents"`
	P10AtRetirementRealCents    int64   `json:"p10_at_retirement_real_cents"`
	P90AtRetirementRealCents    int64   `json:"p90_at_retirement_real_cents"`
	MedianEndingRealCents       int64   `json:"median_ending_real_cents"`
	P10EndingRealCents          int64   `json:"p10_ending_real_cents"`
}

// SensitivityScenario quantifies the effect of a single what-if assumption tweak.
type SensitivityScenario struct {
	Key                          string  `json:"key"`
	Label                        string  `json:"label"`
	Description                  string  `json:"description"`
	SuccessRatePct               float64 `json:"success_rate_pct"`
	SuccessDeltaPct              float64 `json:"success_delta_pct"`
	RetireBalanceRealCents       int64   `json:"retire_balance_real_cents"`
	RetireBalanceDeltaRealCents  int64   `json:"retire_balance_delta_real_cents"`
}

// ContributionStep represents one rung in the tax-advantaged contribution waterfall.
type ContributionStep struct {
	Order                    int    `json:"order"`
	Key                      string `json:"key"`
	Title                    string `json:"title"`
	Status                   string `json:"status"` // complete | partial | opportunity | caution | not_applicable
	AnnualLimitCents         int64  `json:"annual_limit_cents"`
	PlannedCents             int64  `json:"planned_cents"`
	RemainingRoomCents       int64  `json:"remaining_room_cents"`
	EstAnnualTaxSavingsCents int64  `json:"est_annual_tax_savings_cents"`
	Badge                    string `json:"badge"`
	Detail                   string `json:"detail"`
	Warning                  string `json:"warning,omitempty"`
}

// TaxInsightItem highlights a specific asset-location or tax-efficiency finding.
type TaxInsightItem struct {
	Severity    string `json:"severity"` // high | medium | positive | info
	Category    string `json:"category"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	ImpactCents int64  `json:"impact_cents"`
}

// AssetLocationReport summarizes annual taxable drag and relocation opportunities.
type AssetLocationReport struct {
	EstimatedAnnualTaxDragCents       int64            `json:"estimated_annual_tax_drag_cents"`
	EstimatedOptimizableSavingsCents  int64            `json:"estimated_optimizable_savings_cents"`
	Items                             []TaxInsightItem `json:"items"`
}

// WithdrawalStrategy describes retirement tax-bucket mix, RMD projections, and drawdown order.
type WithdrawalStrategy struct {
	TaxableShareAtRetirePct           float64  `json:"taxable_share_at_retire_pct"`
	TaxDeferredShareAtRetirePct       float64  `json:"tax_deferred_share_at_retire_pct"`
	RothHSAShareAtRetirePct           float64  `json:"roth_hsa_share_at_retire_pct"`
	RMDStartAge                       int      `json:"rmd_start_age"`
	ProjectedFirstRMDRealCents        int64    `json:"projected_first_rmd_real_cents"`
	ProjectedFirstRMDNominalCents     int64    `json:"projected_first_rmd_nominal_cents"`
	ProjectedPeakRMDRealCents         int64    `json:"projected_peak_rmd_real_cents"`
	RMDRiskLevel                      string   `json:"rmd_risk_level"` // low | moderate | high
	RothConversionWindowYears         int      `json:"roth_conversion_window_years"`
	SuggestedAnnualConversionRealCents int64   `json:"suggested_annual_conversion_real_cents"`
	PreTaxHeavyWarning                bool     `json:"pretax_heavy_warning"`
	SequencingSteps                   []string `json:"sequencing_steps"`
}

// TaxGuidance aggregates bracket analysis, contribution waterfall, asset location, and drawdown strategy.
type TaxGuidance struct {
	TaxYear                        int                `json:"tax_year"`
	FilingStatus                   string             `json:"filing_status"`
	EstimatedFederalMarginalPct    float64            `json:"estimated_federal_marginal_pct"`
	EstimatedStatePct              float64            `json:"estimated_state_pct"`
	CombinedMarginalPct            float64            `json:"combined_marginal_pct"`
	EstimatedEffectiveFedPct       float64            `json:"estimated_effective_fed_pct"`
	EstimatedLTCGRatePct           float64            `json:"estimated_ltcg_rate_pct"`
	NIITApplies                    bool               `json:"niit_applies"`
	ProjectedRetirementMarginalPct float64            `json:"projected_retirement_marginal_pct"`
	ProjectedRetirementEffectivePct float64           `json:"projected_retirement_effective_pct"`
	PreTaxVsRothVerdict            string             `json:"pretax_vs_roth_verdict"` // pretax | roth | split
	PreTaxVsRothSummary            string             `json:"pretax_vs_roth_summary"`
	ProRataWarning                 string             `json:"pro_rata_warning,omitempty"`
	ContributionWaterfall          []ContributionStep `json:"contribution_waterfall"`
	AssetLocation                  AssetLocationReport `json:"asset_location"`
	Withdrawal                     WithdrawalStrategy `json:"withdrawal"`
}

// PlanResult contains the complete deterministic projection, Monte Carlo outcomes,
// sensitivity comparisons, and tax-advantage guidance.
type PlanResult struct {
	// Return summary
	BlendedNominalReturnPct float64 `json:"blended_nominal_return_pct"`
	BlendedRealReturnPct    float64 `json:"blended_real_return_pct"`
	BlendedVolatilityPct    float64 `json:"blended_volatility_pct"`
	TaxDragPct              float64 `json:"tax_drag_pct"`
	StartingPortfolioCents  int64   `json:"starting_portfolio_cents"`

	// Retirement targets & milestones
	RequiredNestEggRealCents       int64   `json:"required_nest_egg_real_cents"`
	RequiredNestEggNominalCents    int64   `json:"required_nest_egg_nominal_cents"`
	BaseSWRTargetRealCents         int64   `json:"base_swr_target_real_cents"`
	PreSSBridgeRealCents           int64   `json:"pre_ss_bridge_real_cents"`
	ProjectedAtRetireRealCents     int64   `json:"projected_at_retire_real_cents"`
	ProjectedAtRetireNominalCents  int64   `json:"projected_at_retire_nominal_cents"`
	FundedPct                      float64 `json:"funded_pct"`
	SurplusShortfallRealCents      int64   `json:"surplus_shortfall_real_cents"`
	CoastFINumberRealCents         int64   `json:"coast_fi_number_real_cents"`
	CoastFIReached                 bool    `json:"coast_fi_reached"`
	EstimatedFIAge                 *int    `json:"estimated_fi_age"`
	RetireAnnualSpendRealCents     int64   `json:"retire_annual_spend_real_cents"`
	RetireAnnualGapRealCents       int64   `json:"retire_annual_gap_real_cents"`

	// Detailed outputs
	Years         []ProjectionYear      `json:"years"`
	MonteCarlo    MonteCarloSummary     `json:"monte_carlo"`
	Sensitivities []SensitivityScenario `json:"sensitivities"`
	TaxGuidance   TaxGuidance           `json:"tax_guidance"`
}
