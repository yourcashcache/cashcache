export interface RetirementMilestoneEvent {
  id: string;
  label: string;
  age: number;
  amount_cents: number;
}

export interface RetirementChildProfile {
  id: string;
  name: string;
  birth_date: string;
  annual_expense_override_cents: number;
  include_college: boolean;
  annual_college_cents: number;
}

export interface RetirementMortgageSummary {
  account_id: string;
  name: string;
  balance_cents: number;
  full_balance_cents: number;
  ownership_pct: number;
  interest_rate_pct: number;
  monthly_pi_cents: number;
  monthly_pmi_cents: number;
  monthly_escrow_cents: number;
  extra_monthly_cents: number;
  remaining_months: number;
  effective_payoff_years: number;
  payoff_year: number;
  has_saved_terms: boolean;
  origination_date?: string;
  maturity_date?: string;
}

export interface RetirementEarlyBridge {
  applicable: boolean;
  bridge_years: number;
  bridge_need_real_cents: number;
  projected_taxable_at_retire_real_cents: number;
  covered_by_taxable: boolean;
  gap_real_cents: number;
  guidance: string[];
}

export interface RetirementChildrenSummary {
  child_count: number;
  current_annual_cost_real_cents: number;
  peak_annual_cost_real_cents: number;
  total_remaining_living_real_cents: number;
  total_remaining_college_real_cents: number;
  empty_nest_age: number;
}

export interface RetirementProfile {
  birth_date?: string;
  current_age: number;
  retirement_age: number;
  life_expectancy_age: number;
  has_partner: boolean;
  partner_birth_date?: string;
  partner_current_age: number;
  partner_retirement_age: number;
  partner_working: boolean;
  partner_social_security_monthly_cents: number;
  partner_social_security_start_age: number;
  tax_year: number;
  filing_status: 'single' | 'mfj' | 'hoh' | 'mfs';
  annual_gross_income_cents: number;
  state_tax_rate_pct: number;
  retirement_state_tax_rate_pct?: number | null;
  retirement_effective_tax_pct: number;
  hsa_eligible: boolean;
  hsa_coverage: 'self' | 'family';
  has_mega_backdoor: boolean;
  annual_pretax_contrib_cents: number;
  annual_employer_match_cents: number;
  annual_roth_contrib_cents: number;
  annual_hsa_contrib_cents: number;
  annual_taxable_contrib_cents: number;
  contrib_growth_pct: number;
  annual_retirement_spend_cents: number;
  pre_medicare_healthcare_monthly_cents: number;
  pre_medicare_healthcare_mode?: 'manual' | 'auto';
  pre_medicare_metal_tier?: 'bronze' | 'silver' | 'gold';
  pre_medicare_include_oop?: boolean;
  pre_medicare_oop_annual_cents?: number;
  pre_medicare_excess_inflation_pct?: number;
  pre_medicare_zip_code?: string;
  pre_medicare_employer_coverage_until_partner_retires?: boolean;
  drop_mortgage_at_payoff: boolean;
  redirect_paid_off_mortgage_to_savings: boolean;
  safe_withdrawal_rate_pct: number;
  social_security_monthly_cents: number;
  social_security_start_age: number;
  social_security_haircut_pct: number;
  other_retirement_income_monthly_cents: number;
  include_cash_in_portfolio: boolean;
  use_holdings_blended_return: boolean;
  custom_return_pct: number;
  custom_volatility_pct: number;
  inflation_pct: number;
  us_equity_return_pct: number;
  intl_equity_return_pct: number;
  fixed_income_return_pct: number;
  cash_return_pct: number;
  alternatives_return_pct: number;
  enable_glide_path: boolean;
  glide_start_years_before: number;
  retirement_target_return_pct: number;
  retirement_target_vol_pct: number;
  milestones?: RetirementMilestoneEvent[];
  children?: RetirementChildProfile[];
  adjust_savings_for_child_changes: boolean;
  display_dollars: 'real' | 'nominal';
  updated_at?: string;
}

export interface RetirementAssetClassShare {
  key: string;
  label: string;
  value_cents: number;
  weight_pct: number;
  expected_return_pct: number;
  volatility_pct: number;
}

export interface RetirementSnapshot {
  taxable_investment_cents: number;
  tax_deferred_cents: number;
  roth_cents: number;
  hsa_cents: number;
  cash_cents: number;
  investable_total_cents: number;
  traditional_ira_cents: number;
  home_equity_cents: number;
  has_401k_account: boolean;
  has_hsa_account: boolean;
  has_roth_ira_account: boolean;
  has_traditional_ira_account: boolean;
  has_taxable_brokerage: boolean;
  asset_classes: RetirementAssetClassShare[];
  using_default_allocation: boolean;
  taxable_cost_basis_cents: number;
  taxable_tracked_mv_cents: number;
  taxable_fixed_income_cents: number;
  taxable_cash_sweep_cents: number;
  taxable_intl_equity_cents: number;
  taxable_us_equity_cents: number;
  roth_fixed_income_cents: number;
  roth_equity_cents: number;
  tax_deferred_fixed_income_cents: number;
  tax_deferred_equity_cents: number;
  taxable_unrealized_gain_cents: number;
  taxable_unrealized_loss_cents: number;
  tax_loss_candidate_count: number;
  trailing_12m_taxable_dividends_cents: number;
  active_history_months: number;
  annualized_income_cents: number;
  annualized_expense_cents: number;
  annualized_savings_cents: number;
  savings_rate_pct: number;
  mortgage_monthly_pi_cents: number;
  mortgage_payoff_years: number;
  mortgage_account_name?: string;
  mortgages?: RetirementMortgageSummary[];
  state_code?: string;
  state_name?: string;
  healthcare_quote?: HealthcareMarketQuote;
  cms_marketplace_active?: boolean;
}

export interface HealthcareMarketQuote {
  source: 'cms_live' | 'state_2026' | 'national_2026';
  state_code?: string;
  state_name?: string;
  county_name?: string;
  county_fips?: string;
  zip_code?: string;
  plan_year: number;
  age40_silver_monthly_cents: number;
  age40_bronze_monthly_cents: number;
  age40_gold_monthly_cents: number;
  typical_silver_deductible_cents?: number;
  typical_silver_moop_cents?: number;
  fetched_at?: string;
  note?: string;
}

export interface PreMedicareHealthcareSummary {
  applicable: boolean;
  mode: 'auto' | 'manual';
  source: 'cms_live' | 'state_2026' | 'national_2026';
  location_label: string;
  metal_tier: 'bronze' | 'silver' | 'gold';
  bridge_years: number;
  first_year_age: number;
  first_year_household_size: number;
  first_year_monthly_premium_real_cents: number;
  first_year_monthly_oop_real_cents: number;
  first_year_total_monthly_real_cents: number;
  peak_monthly_real_cents: number;
  total_bridge_cost_real_cents: number;
  fpl_400_threshold_real_cents: number;
  projected_pre65_magi_real_cents: number;
  estimated_fpl_pct: number;
  over_fpl_cliff: boolean;
  estimated_monthly_aptc_real_cents: number;
  estimated_net_monthly_after_aptc_real_cents: number;
  max_annual_subsidy_at_cliff_real_cents: number;
  note?: string;
  guidance?: string[];
}

export interface CMSIntegrationStatus {
  configured: boolean;
  source: 'ui' | 'env' | 'none';
  masked_hint?: string;
  updated_at?: string;
}

export interface ExternalServicesPrefs {
  market_quotes_enabled: boolean;
  expense_ratios_enabled: boolean;
  mortgage_rates_enabled: boolean;
  institution_icons_enabled: boolean;
}

export interface ExternalServicesStatus extends ExternalServicesPrefs {
  market_data_env_enabled: boolean;
}

export interface HealthcareQuoteResponse {
  quote: HealthcareMarketQuote;
  cms_api_configured: boolean;
}

export interface RetirementProjectionYear {
  year_index: number;
  calendar_year: number;
  age: number;
  retired: boolean;
  deflator: number;
  taxable_cents: number;
  tax_deferred_cents: number;
  roth_cents: number;
  hsa_cents: number;
  total_nominal_cents: number;
  total_real_cents: number;
  contribution_cents: number;
  target_spend_cents: number;
  healthcare_cents: number;
  child_expense_cents: number;
  milestone_net_cents: number;
  mortgage_payment_cents: number;
  social_security_cents: number;
  partner_social_security_cents: number;
  other_income_cents: number;
  rmd_cents: number;
  portfolio_withdrawal_cents: number;
  estimated_tax_cents: number;
  shortfall_cents: number;
  mc_p10_cents: number;
  mc_p25_cents: number;
  mc_p50_cents: number;
  mc_p75_cents: number;
  mc_p90_cents: number;
}

export interface RetirementMonteCarlo {
  simulations: number;
  success_rate_pct: number;
  depletion_risk_age: number;
  median_at_retirement_real_cents: number;
  p10_at_retirement_real_cents: number;
  p90_at_retirement_real_cents: number;
  median_ending_real_cents: number;
  p10_ending_real_cents: number;
}

export interface RetirementSensitivity {
  key: string;
  label: string;
  description: string;
  success_rate_pct: number;
  success_delta_pct: number;
  retire_balance_real_cents: number;
  retire_balance_delta_real_cents: number;
}

export interface RetirementContributionStep {
  order: number;
  key: string;
  title: string;
  status: 'complete' | 'partial' | 'opportunity' | 'caution' | 'not_applicable';
  annual_limit_cents: number;
  planned_cents: number;
  remaining_room_cents: number;
  est_annual_tax_savings_cents: number;
  badge: string;
  detail: string;
  warning?: string;
}

export interface RetirementTaxInsight {
  severity: 'high' | 'medium' | 'positive' | 'info';
  category: string;
  title: string;
  detail: string;
  impact_cents: number;
}

export interface RetirementAssetLocation {
  estimated_annual_tax_drag_cents: number;
  estimated_optimizable_savings_cents: number;
  items: RetirementTaxInsight[];
}

export interface RetirementWithdrawalStrategy {
  taxable_share_at_retire_pct: number;
  tax_deferred_share_at_retire_pct: number;
  roth_hsa_share_at_retire_pct: number;
  rmd_start_age: number;
  projected_first_rmd_real_cents: number;
  projected_first_rmd_nominal_cents: number;
  projected_peak_rmd_real_cents: number;
  rmd_risk_level: 'low' | 'moderate' | 'high';
  roth_conversion_window_years: number;
  suggested_annual_conversion_real_cents: number;
  pretax_heavy_warning: boolean;
  sequencing_steps: string[];
}

export interface RetirementTaxGuidance {
  tax_year: number;
  filing_status: string;
  partner_included: boolean;
  child_tax_credit_cents: number;
  estimated_federal_marginal_pct: number;
  estimated_state_pct: number;
  combined_marginal_pct: number;
  estimated_effective_fed_pct: number;
  estimated_ltcg_rate_pct: number;
  niit_applies: boolean;
  projected_retirement_marginal_pct: number;
  projected_retirement_effective_pct: number;
  pretax_vs_roth_verdict: 'pretax' | 'roth' | 'split';
  pretax_vs_roth_summary: string;
  pro_rata_warning?: string;
  contribution_waterfall: RetirementContributionStep[];
  asset_location: RetirementAssetLocation;
  withdrawal: RetirementWithdrawalStrategy;
}

export interface RetirementPlanResult {
  effective_current_age: number;
  birth_year: number;
  full_retirement_age_label: string;
  estimated_ss_monthly_cents: number;
  partner_estimated_ss_monthly_cents: number;
  blended_nominal_return_pct: number;
  blended_real_return_pct: number;
  blended_volatility_pct: number;
  tax_drag_pct: number;
  starting_portfolio_cents: number;
  required_nest_egg_real_cents: number;
  required_nest_egg_nominal_cents: number;
  base_swr_target_real_cents: number;
  pre_ss_bridge_real_cents: number;
  projected_at_retire_real_cents: number;
  projected_at_retire_nominal_cents: number;
  funded_pct: number;
  surplus_shortfall_real_cents: number;
  coast_fi_number_real_cents: number;
  coast_fi_reached: boolean;
  estimated_fi_age: number | null;
  retire_annual_spend_real_cents: number;
  retire_annual_gap_real_cents: number;
  years: RetirementProjectionYear[];
  monte_carlo: RetirementMonteCarlo;
  sensitivities: RetirementSensitivity[];
  tax_guidance: RetirementTaxGuidance;
  early_retirement_bridge?: RetirementEarlyBridge;
  children_summary?: RetirementChildrenSummary;
  pre_medicare_healthcare?: PreMedicareHealthcareSummary;
  historical_backtest?: HistoricalBacktestSummary;
  roth_optimizer?: RothOptimizerSummary;
}

export interface HistoricalCohortResult {
  start_year: number;
  label: string;
  survived: boolean;
  ending_real_cents: number;
  min_balance_real_cents: number;
  depletion_age: number;
}

export interface HistoricalBacktestSummary {
  cohorts_tested: number;
  success_rate_pct: number;
  worst_start_year: number;
  worst_ending_real_cents: number;
  median_ending_real_cents: number;
  stock_weight_used_pct: number;
  named_cohorts: HistoricalCohortResult[];
}

export interface RothConversionStrategy {
  key: string;
  label: string;
  description: string;
  window_years: number;
  annual_conversion_real_cents: number;
  total_converted_real_cents: number;
  est_conversion_tax_real_cents: number;
  projected_first_rmd_real_cents: number;
  est_lifetime_tax_real_cents: number;
  est_tax_savings_vs_baseline_cents: number;
  crosses_aca_400_fpl: boolean;
  crosses_irmaa: boolean;
  recommended: boolean;
}

export interface RothOptimizerSummary {
  applicable: boolean;
  window_years: number;
  aca_400_limit_cents: number;
  irmaa_threshold_cents: number;
  recommended_key: string;
  recommended_reason: string;
  strategies: RothConversionStrategy[];
}

export interface SavedRetirementScenario {
  id: string;
  name: string;
  profile: RetirementProfile;
  updated_at: string;
}

export interface RetirementPlanResponse {
  profile: RetirementProfile;
  saved: boolean;
  snapshot: RetirementSnapshot;
  plan: RetirementPlanResult;
}
