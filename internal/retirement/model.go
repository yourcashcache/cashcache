package retirement

import "cashcache/internal/healthcare"

// MilestoneEvent represents a one-time windfall (+cents) or large expense (-cents)
// at a specific primary age, expressed in today's dollars.
type MilestoneEvent struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Age         int    `json:"age"`
	AmountCents int64  `json:"amount_cents"`
}

// ChildProfile models age-tiered living and optional college expenses from a child's birthday.
type ChildProfile struct {
	ID                         string `json:"id"`
	Name                       string `json:"name"`
	BirthDate                  string `json:"birth_date"` // YYYY-MM-DD
	AnnualExpenseOverrideCents int64  `json:"annual_expense_override_cents"`
	IncludeCollege             bool   `json:"include_college"`
	AnnualCollegeCents         int64  `json:"annual_college_cents"`
}

// MortgageSummary summarizes a tracked mortgage/loan account and its persisted terms.
type MortgageSummary struct {
	AccountID            string  `json:"account_id"`
	Name                 string  `json:"name"`
	BalanceCents         int64   `json:"balance_cents"`      // ownership-adjusted
	FullBalanceCents     int64   `json:"full_balance_cents"` // 100% loan balance
	OwnershipPct         float64 `json:"ownership_pct"`
	InterestRatePct      float64 `json:"interest_rate_pct"`
	MonthlyPICents       int64   `json:"monthly_pi_cents"`     // ownership-adjusted
	MonthlyPMICents      int64   `json:"monthly_pmi_cents"`    // ownership-adjusted
	MonthlyEscrowCents   int64   `json:"monthly_escrow_cents"` // ownership-adjusted (persists after payoff)
	ExtraMonthlyCents    int64   `json:"extra_monthly_cents"`  // ownership-adjusted
	RemainingMonths      int     `json:"remaining_months"`
	EffectivePayoffYears int     `json:"effective_payoff_years"`
	PayoffYear           int     `json:"payoff_year"`
	HasSavedTerms        bool    `json:"has_saved_terms"`
	OriginationDate      string  `json:"origination_date,omitempty"`
	MaturityDate         string  `json:"maturity_date,omitempty"`
}

// EarlyRetirementBridge evaluates whether taxable assets cover net withdrawals before age 59.5.
type EarlyRetirementBridge struct {
	Applicable                        bool     `json:"applicable"`
	BridgeYears                       float64  `json:"bridge_years"`
	BridgeNeedRealCents               int64    `json:"bridge_need_real_cents"`
	ProjectedTaxableAtRetireRealCents int64    `json:"projected_taxable_at_retire_real_cents"`
	CoveredByTaxable                  bool     `json:"covered_by_taxable"`
	GapRealCents                      int64    `json:"gap_real_cents"`
	Guidance                          []string `json:"guidance"`
}

// ChildrenExpenseSummary summarizes modeled child living and college costs in today's dollars.
type ChildrenExpenseSummary struct {
	ChildCount                     int   `json:"child_count"`
	CurrentAnnualCostRealCents     int64 `json:"current_annual_cost_real_cents"`
	PeakAnnualCostRealCents        int64 `json:"peak_annual_cost_real_cents"`
	TotalRemainingLivingRealCents  int64 `json:"total_remaining_living_real_cents"`
	TotalRemainingCollegeRealCents int64 `json:"total_remaining_college_real_cents"`
	EmptyNestAge                   int   `json:"empty_nest_age"`
}

// Profile stores user-configured retirement planning, household, market return, and tax assumptions.
type Profile struct {
	// Demographics & birthdays
	BirthDate         string `json:"birth_date,omitempty"` // YYYY-MM-DD; overrides CurrentAge when set
	CurrentAge        int    `json:"current_age"`
	RetirementAge     int    `json:"retirement_age"`
	LifeExpectancyAge int    `json:"life_expectancy_age"`

	// Partner / Spouse mode (especially for MFJ)
	HasPartner                        bool   `json:"has_partner"`
	PartnerBirthDate                  string `json:"partner_birth_date,omitempty"`
	PartnerCurrentAge                 int    `json:"partner_current_age"`
	PartnerRetirementAge              int    `json:"partner_retirement_age"`
	PartnerWorking                    bool   `json:"partner_working"`
	PartnerSocialSecurityMonthlyCents int64  `json:"partner_social_security_monthly_cents"`
	PartnerSocialSecurityStartAge     int    `json:"partner_social_security_start_age"`

	// Tax & filing
	TaxYear                   int      `json:"tax_year"`
	FilingStatus              string   `json:"filing_status"` // single | mfj | hoh | mfs
	AnnualGrossIncomeCents    int64    `json:"annual_gross_income_cents"`
	StateTaxRatePct           float64  `json:"state_tax_rate_pct"`
	RetirementStateTaxRatePct *float64 `json:"retirement_state_tax_rate_pct,omitempty"` // nil = same as working
	RetirementEffectiveTaxPct float64  `json:"retirement_effective_tax_pct"`            // 0 = auto-estimate
	HSAEligible               bool     `json:"hsa_eligible"`
	HSACoverage               string   `json:"hsa_coverage"` // self | family
	HasMegaBackdoor           bool     `json:"has_mega_backdoor"`

	// Annual contributions (today's dollars, grow at ContribGrowthPct while working)
	AnnualPreTaxContribCents  int64   `json:"annual_pretax_contrib_cents"`
	AnnualEmployerMatchCents  int64   `json:"annual_employer_match_cents"`
	AnnualRothContribCents    int64   `json:"annual_roth_contrib_cents"`
	AnnualHSAContribCents     int64   `json:"annual_hsa_contrib_cents"`
	AnnualTaxableContribCents int64   `json:"annual_taxable_contrib_cents"`
	ContribGrowthPct          float64 `json:"contrib_growth_pct"`

	// Retirement spending, healthcare, mortgages & guaranteed income (today's dollars)
	AnnualRetirementSpendCents                     int64   `json:"annual_retirement_spend_cents"`
	PreMedicareHealthcareMonthlyCents              int64   `json:"pre_medicare_healthcare_monthly_cents"`
	PreMedicareHealthcareMode                      string  `json:"pre_medicare_healthcare_mode,omitempty"` // "" | "manual" | "auto"
	PreMedicareMetalTier                           string  `json:"pre_medicare_metal_tier,omitempty"`      // "" | "bronze" | "silver" | "gold"
	PreMedicareIncludeOOP                          *bool   `json:"pre_medicare_include_oop,omitempty"`     // nil/true = include OOP allowance in auto mode
	PreMedicareOOPAnnualCents                      int64   `json:"pre_medicare_oop_annual_cents"`          // 0 = tier/household default
	PreMedicareExcessInflationPct                  float64 `json:"pre_medicare_excess_inflation_pct"`      // % above general CPI
	PreMedicareZipCode                             string  `json:"pre_medicare_zip_code,omitempty"`
	PreMedicareEmployerCoverageUntilPartnerRetires bool    `json:"pre_medicare_employer_coverage_until_partner_retires"`
	DropMortgageAtPayoff                           bool    `json:"drop_mortgage_at_payoff"`
	RedirectPaidOffMortgageToSavings               bool    `json:"redirect_paid_off_mortgage_to_savings"`
	SafeWithdrawalRatePct                          float64 `json:"safe_withdrawal_rate_pct"`
	SocialSecurityMonthlyCents                     int64   `json:"social_security_monthly_cents"`
	SocialSecurityStartAge                         int     `json:"social_security_start_age"`
	SocialSecurityHaircutPct                       float64 `json:"social_security_haircut_pct"`
	OtherRetirementIncomeMonthlyCents              int64   `json:"other_retirement_income_monthly_cents"`
	IncludeCashInPortfolio                         bool    `json:"include_cash_in_portfolio"`

	// Market return assumptions & optional retirement glide path (nominal %)
	UseHoldingsBlendedReturn  bool    `json:"use_holdings_blended_return"`
	CustomReturnPct           float64 `json:"custom_return_pct"`
	CustomVolatilityPct       float64 `json:"custom_volatility_pct"`
	InflationPct              float64 `json:"inflation_pct"`
	USEquityReturnPct         float64 `json:"us_equity_return_pct"`
	IntlEquityReturnPct       float64 `json:"intl_equity_return_pct"`
	FixedIncomeReturnPct      float64 `json:"fixed_income_return_pct"`
	CashReturnPct             float64 `json:"cash_return_pct"`
	AlternativesReturnPct     float64 `json:"alternatives_return_pct"`
	EnableGlidePath           bool    `json:"enable_glide_path"`
	GlideStartYearsBefore     int     `json:"glide_start_years_before"`
	RetirementTargetReturnPct float64 `json:"retirement_target_return_pct"`
	RetirementTargetVolPct    float64 `json:"retirement_target_vol_pct"`

	// Milestones & children
	Milestones                   []MilestoneEvent `json:"milestones,omitempty"`
	Children                     []ChildProfile   `json:"children,omitempty"`
	AdjustSavingsForChildChanges bool             `json:"adjust_savings_for_child_changes"`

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
	AssetClasses                     []AssetClassShare `json:"asset_classes"`
	UsingDefaultAllocation           bool              `json:"using_default_allocation"`
	TaxableCostBasisCents            int64             `json:"taxable_cost_basis_cents"`
	TaxableTrackedMVCents            int64             `json:"taxable_tracked_mv_cents"`
	TaxableFixedIncomeCents          int64             `json:"taxable_fixed_income_cents"`
	TaxableCashSweepCents            int64             `json:"taxable_cash_sweep_cents"`
	TaxableIntlEquityCents           int64             `json:"taxable_intl_equity_cents"`
	TaxableUSEquityCents             int64             `json:"taxable_us_equity_cents"`
	RothFixedIncomeCents             int64             `json:"roth_fixed_income_cents"`
	RothEquityCents                  int64             `json:"roth_equity_cents"`
	TaxDeferredFixedIncomeCents      int64             `json:"tax_deferred_fixed_income_cents"`
	TaxDeferredEquityCents           int64             `json:"tax_deferred_equity_cents"`
	TaxableUnrealizedGainCents       int64             `json:"taxable_unrealized_gain_cents"`
	TaxableUnrealizedLossCents       int64             `json:"taxable_unrealized_loss_cents"`
	TaxLossCandidateCount            int               `json:"tax_loss_candidate_count"`
	Trailing12MTaxableDividendsCents int64             `json:"trailing_12m_taxable_dividends_cents"`

	// Cash flow & mortgage context
	ActiveHistoryMonths    int               `json:"active_history_months"`
	AnnualizedIncomeCents  int64             `json:"annualized_income_cents"`
	AnnualizedExpenseCents int64             `json:"annualized_expense_cents"`
	AnnualizedSavingsCents int64             `json:"annualized_savings_cents"`
	SavingsRatePct         float64           `json:"savings_rate_pct"`
	MortgageMonthlyPICents int64             `json:"mortgage_monthly_pi_cents"`
	MortgagePayoffYears    int               `json:"mortgage_payoff_years"`
	MortgageAccountName    string            `json:"mortgage_account_name,omitempty"`
	Mortgages              []MortgageSummary `json:"mortgages,omitempty"`

	// Healthcare / ACA market context
	StateCode            string                  `json:"state_code,omitempty"`
	StateName            string                  `json:"state_name,omitempty"`
	HealthcareQuote      *healthcare.MarketQuote `json:"healthcare_quote,omitempty"`
	CMSMarketplaceActive bool                    `json:"cms_marketplace_active"`
}

// PreMedicareHealthcareSummary summarizes estimated ACA Marketplace coverage costs
// and 2026 400% FPL subsidy cliff analysis across the pre-65 retirement bridge.
type PreMedicareHealthcareSummary struct {
	Applicable                            bool     `json:"applicable"`
	Mode                                  string   `json:"mode"`   // "auto" | "manual"
	Source                                string   `json:"source"` // "cms_live" | "state_2026" | "national_2026"
	LocationLabel                         string   `json:"location_label"`
	MetalTier                             string   `json:"metal_tier"`
	BridgeYears                           int      `json:"bridge_years"`
	FirstYearAge                          int      `json:"first_year_age"`
	FirstYearHouseholdSize                int      `json:"first_year_household_size"`
	FirstYearMonthlyPremiumRealCents      int64    `json:"first_year_monthly_premium_real_cents"`
	FirstYearMonthlyOOPRealCents          int64    `json:"first_year_monthly_oop_real_cents"`
	FirstYearTotalMonthlyRealCents        int64    `json:"first_year_total_monthly_real_cents"`
	PeakMonthlyRealCents                  int64    `json:"peak_monthly_real_cents"`
	TotalBridgeCostRealCents              int64    `json:"total_bridge_cost_real_cents"`
	FPL400ThresholdRealCents              int64    `json:"fpl_400_threshold_real_cents"`
	ProjectedPre65MAGIRealCents           int64    `json:"projected_pre65_magi_real_cents"`
	EstimatedFPLPct                       float64  `json:"estimated_fpl_pct"`
	OverFPLCliff                          bool     `json:"over_fpl_cliff"`
	EstimatedMonthlyAPTCRealCents         int64    `json:"estimated_monthly_aptc_real_cents"`
	EstimatedNetMonthlyAfterAPTCRealCents int64    `json:"estimated_net_monthly_after_aptc_real_cents"`
	MaxAnnualSubsidyAtCliffRealCents      int64    `json:"max_annual_subsidy_at_cliff_real_cents"`
	Note                                  string   `json:"note,omitempty"`
	Guidance                              []string `json:"guidance,omitempty"`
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
	ContributionCents          int64 `json:"contribution_cents"`
	TargetSpendCents           int64 `json:"target_spend_cents"`
	HealthcareCents            int64 `json:"healthcare_cents"`
	ChildExpenseCents          int64 `json:"child_expense_cents"`
	MilestoneNetCents          int64 `json:"milestone_net_cents"`
	MortgagePaymentCents       int64 `json:"mortgage_payment_cents"`
	SocialSecurityCents        int64 `json:"social_security_cents"`
	PartnerSocialSecurityCents int64 `json:"partner_social_security_cents"`
	OtherIncomeCents           int64 `json:"other_income_cents"`
	RMDCents                   int64 `json:"rmd_cents"`
	PortfolioWithdrawalCents   int64 `json:"portfolio_withdrawal_cents"`
	EstimatedTaxCents          int64 `json:"estimated_tax_cents"`
	ShortfallCents             int64 `json:"shortfall_cents"`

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
	Key                         string  `json:"key"`
	Label                       string  `json:"label"`
	Description                 string  `json:"description"`
	SuccessRatePct              float64 `json:"success_rate_pct"`
	SuccessDeltaPct             float64 `json:"success_delta_pct"`
	RetireBalanceRealCents      int64   `json:"retire_balance_real_cents"`
	RetireBalanceDeltaRealCents int64   `json:"retire_balance_delta_real_cents"`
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

// TaxInsightItem highlights a specific asset-location, debt, or tax-efficiency finding.
type TaxInsightItem struct {
	Severity    string `json:"severity"` // high | medium | positive | info
	Category    string `json:"category"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	ImpactCents int64  `json:"impact_cents"`
}

// AssetLocationReport summarizes annual taxable drag and relocation opportunities.
type AssetLocationReport struct {
	EstimatedAnnualTaxDragCents      int64            `json:"estimated_annual_tax_drag_cents"`
	EstimatedOptimizableSavingsCents int64            `json:"estimated_optimizable_savings_cents"`
	Items                            []TaxInsightItem `json:"items"`
}

// WithdrawalStrategy describes retirement tax-bucket mix, RMD projections, and drawdown order.
type WithdrawalStrategy struct {
	TaxableShareAtRetirePct            float64  `json:"taxable_share_at_retire_pct"`
	TaxDeferredShareAtRetirePct        float64  `json:"tax_deferred_share_at_retire_pct"`
	RothHSAShareAtRetirePct            float64  `json:"roth_hsa_share_at_retire_pct"`
	RMDStartAge                        int      `json:"rmd_start_age"`
	ProjectedFirstRMDRealCents         int64    `json:"projected_first_rmd_real_cents"`
	ProjectedFirstRMDNominalCents      int64    `json:"projected_first_rmd_nominal_cents"`
	ProjectedPeakRMDRealCents          int64    `json:"projected_peak_rmd_real_cents"`
	RMDRiskLevel                       string   `json:"rmd_risk_level"` // low | moderate | high
	RothConversionWindowYears          int      `json:"roth_conversion_window_years"`
	SuggestedAnnualConversionRealCents int64    `json:"suggested_annual_conversion_real_cents"`
	PreTaxHeavyWarning                 bool     `json:"pretax_heavy_warning"`
	SequencingSteps                    []string `json:"sequencing_steps"`
}

// TaxGuidance aggregates bracket analysis, contribution waterfall, asset location, and drawdown strategy.
type TaxGuidance struct {
	TaxYear                         int                 `json:"tax_year"`
	FilingStatus                    string              `json:"filing_status"`
	PartnerIncluded                 bool                `json:"partner_included"`
	ChildTaxCreditCents             int64               `json:"child_tax_credit_cents"`
	EstimatedFederalMarginalPct     float64             `json:"estimated_federal_marginal_pct"`
	EstimatedStatePct               float64             `json:"estimated_state_pct"`
	CombinedMarginalPct             float64             `json:"combined_marginal_pct"`
	EstimatedEffectiveFedPct        float64             `json:"estimated_effective_fed_pct"`
	EstimatedLTCGRatePct            float64             `json:"estimated_ltcg_rate_pct"`
	NIITApplies                     bool                `json:"niit_applies"`
	ProjectedRetirementMarginalPct  float64             `json:"projected_retirement_marginal_pct"`
	ProjectedRetirementEffectivePct float64             `json:"projected_retirement_effective_pct"`
	PreTaxVsRothVerdict             string              `json:"pretax_vs_roth_verdict"` // pretax | roth | split
	PreTaxVsRothSummary             string              `json:"pretax_vs_roth_summary"`
	ProRataWarning                  string              `json:"pro_rata_warning,omitempty"`
	ContributionWaterfall           []ContributionStep  `json:"contribution_waterfall"`
	AssetLocation                   AssetLocationReport `json:"asset_location"`
	Withdrawal                      WithdrawalStrategy  `json:"withdrawal"`
}

// PlanResult contains the complete deterministic projection, Monte Carlo outcomes,
// sensitivity comparisons, and tax-advantage guidance.
type PlanResult struct {
	// Birthday-derived metadata & SS estimates
	EffectiveCurrentAge            int    `json:"effective_current_age"`
	BirthYear                      int    `json:"birth_year"`
	FullRetirementAgeLabel         string `json:"full_retirement_age_label"`
	EstimatedSSMonthlyCents        int64  `json:"estimated_ss_monthly_cents"`
	PartnerEstimatedSSMonthlyCents int64  `json:"partner_estimated_ss_monthly_cents"`

	// Return summary
	BlendedNominalReturnPct float64 `json:"blended_nominal_return_pct"`
	BlendedRealReturnPct    float64 `json:"blended_real_return_pct"`
	BlendedVolatilityPct    float64 `json:"blended_volatility_pct"`
	TaxDragPct              float64 `json:"tax_drag_pct"`
	StartingPortfolioCents  int64   `json:"starting_portfolio_cents"`

	// Retirement targets & milestones
	RequiredNestEggRealCents      int64   `json:"required_nest_egg_real_cents"`
	RequiredNestEggNominalCents   int64   `json:"required_nest_egg_nominal_cents"`
	BaseSWRTargetRealCents        int64   `json:"base_swr_target_real_cents"`
	PreSSBridgeRealCents          int64   `json:"pre_ss_bridge_real_cents"`
	ProjectedAtRetireRealCents    int64   `json:"projected_at_retire_real_cents"`
	ProjectedAtRetireNominalCents int64   `json:"projected_at_retire_nominal_cents"`
	FundedPct                     float64 `json:"funded_pct"`
	SurplusShortfallRealCents     int64   `json:"surplus_shortfall_real_cents"`
	CoastFINumberRealCents        int64   `json:"coast_fi_number_real_cents"`
	CoastFIReached                bool    `json:"coast_fi_reached"`
	EstimatedFIAge                *int    `json:"estimated_fi_age"`
	RetireAnnualSpendRealCents    int64   `json:"retire_annual_spend_real_cents"`
	RetireAnnualGapRealCents      int64   `json:"retire_annual_gap_real_cents"`

	// Detailed outputs
	Years                 []ProjectionYear              `json:"years"`
	MonteCarlo            MonteCarloSummary             `json:"monte_carlo"`
	Sensitivities         []SensitivityScenario         `json:"sensitivities"`
	TaxGuidance           TaxGuidance                   `json:"tax_guidance"`
	EarlyRetirementBridge *EarlyRetirementBridge        `json:"early_retirement_bridge,omitempty"`
	ChildrenSummary       *ChildrenExpenseSummary       `json:"children_summary,omitempty"`
	PreMedicareHealthcare *PreMedicareHealthcareSummary `json:"pre_medicare_healthcare,omitempty"`
	HistoricalBacktest    *HistoricalBacktestSummary    `json:"historical_backtest,omitempty"`
	RothOptimizer         *RothOptimizerSummary         `json:"roth_optimizer,omitempty"`
}

// SavedScenario stores a named retirement profile for side-by-side comparison.
type SavedScenario struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Profile   Profile `json:"profile"`
	UpdatedAt string  `json:"updated_at"`
}
