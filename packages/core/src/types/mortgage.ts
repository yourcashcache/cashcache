export interface RateSeriesPoint {
  date: string;
  rate: number;
}

export interface BenchmarkRate {
  series_id: string;
  label: string;
  current_pct: number;
  previous_pct: number;
  change_1w_pct: number;
  low_52w_pct: number;
  high_52w_pct: number;
  observation_date: string;
  history: RateSeriesPoint[];
}

export interface MortgageMarketRates {
  source: string;
  fetched_at: string;
  rate_30y: BenchmarkRate;
  rate_15y: BenchmarkRate;
  treasury_10y: BenchmarkRate;
  mortgage_spread_10y: number;
  market_condition: 'favorable' | 'normal' | 'elevated' | string;
  market_summary: string;
  stale: boolean;
  warning?: string;
}

export interface MortgageProfile {
  account_id: string;
  interest_rate_pct: number;
  monthly_pi_cents: number;
  monthly_escrow_cents?: number;
  remaining_months: number;
  original_term_months: number;
  origination_date?: string;
  maturity_date?: string;
  loan_type?: 'fixed' | 'arm' | '';
  lender_name?: string;
  monthly_pmi_cents: number;
  extra_monthly_cents: number;
  closing_cost_pct: number;
  closing_cost_cents: number;
  stay_years: number;
  expected_invest_return_pct: number;
  marginal_tax_rate_pct: number;
  custom_refi_30_pct: number;
  custom_refi_15_pct: number;
  updated_at?: string;
}

export interface RefiScenario {
  label: string;
  term_months: number;
  new_rate_pct: number;
  is_custom_rate: boolean;
  rate_spread_pct: number;
  new_monthly_pi_cents: number;
  new_monthly_pmi_cents: number;
  monthly_savings_cents: number;
  closing_costs_cents: number;
  removes_pmi: boolean;
  cash_flow_breakeven_months: number;
  interest_breakeven_months: number;
  stay_horizon_net_savings_cents: number;
  lifetime_interest_delta_cents: number;
  total_interest_cents: number;
  ending_balance_at_stay_cents: number;
}

export interface MortgagePayoffVsInvest {
  extra_monthly_cents: number;
  base_months: number;
  base_total_interest_cents: number;
  accel_months: number;
  accel_total_interest_cents: number;
  months_saved: number;
  interest_saved_cents: number;
  effective_mortgage_apr_pct: number;
  expected_invest_return_pct: number;
  horizon_months: number;
  extra_principal_interest_saved_horizon_cents: number;
  invest_projected_gain_horizon_cents: number;
  net_advantage_invest_horizon_cents: number;
  extra_principal_interest_saved_full_cents: number;
  invest_projected_gain_full_cents: number;
  verdict: 'invest' | 'paydown' | 'balanced' | string;
  summary: string;
}

export interface MortgageEvaluation {
  balance_cents: number;
  property_value_cents: number;
  equity_cents: number;
  ltv_pct: number;
  principal_to_80_ltv_cents: number;
  pmi_removal_eligible: boolean;
  current_rate_pct: number;
  current_monthly_pi_cents: number;
  current_monthly_pmi_cents: number;
  current_remaining_months: number;
  current_total_interest_cents: number;
  current_ending_balance_at_stay_cents: number;
  stay_years: number;
  target_refi_30_rate_pct: number;
  verdict: 'refinance' | 'watch' | 'hold' | string;
  verdict_title: string;
  verdict_summary: string;
  recommended_option: string;
  refi_30y?: RefiScenario;
  refi_15y?: RefiScenario;
  payoff_vs_invest: MortgagePayoffVsInvest;
  market?: MortgageMarketRates;
  error?: string;
  loan_ownership_pct: number;
  property_ownership_pct: number;
  linked_property_name?: string;
  linked_mortgage_name?: string;
}
