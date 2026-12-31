import type { DailyBalancePoint, MissingInfoItem } from './ledger';

export interface HoldingView {
  id: string;
  account_id: string;
  account_name: string;
  account_subtype: string;
  security_id: string;
  ticker?: string;
  security_name: string;
  security_type: string;
  asset_class: string;
  snapshot_date: string;
  quantity_micros: number;
  price_micros: number;
  market_value_cents: number;
  cost_basis_cents?: number | null;
  cost_basis_source?: 'plaid' | 'manual' | 'manual_override' | 'cash_par' | 'missing' | string;
  unrealized_gain_cents?: number | null;
  unrealized_gain_pct?: number | null;
  weight_pct: number;
  expense_ratio_pct?: number | null;
  expense_ratio_source?: string;
  annual_fee_cents?: number;
  source: string;
}

export interface AllocationSlice {
  key: string;
  label: string;
  value_cents: number;
  pct: number;
}

export interface MonthlyAmountPoint {
  month: string;
  amount_cents: number;
}

export interface InvestmentTransactionView {
  id: string;
  account_id: string;
  account_name: string;
  security_id?: string | null;
  ticker?: string | null;
  security_name?: string | null;
  date: string;
  subtype: string;
  quantity_micros: number;
  price_micros: number;
  fees_cents: number;
  amount_cents: number;
  currency: string;
  description: string;
}

export interface InvestmentAccountSummary {
  account_id: string;
  account_name: string;
  account_subtype: string;
  tax_bucket: string;
  balance_cents: number;
  holdings_value_cents: number;
  cost_basis_cents: number;
  unrealized_gain_cents: number;
}

export interface AggregatedPosition {
  key: string;
  primary_security_id?: string;
  ticker?: string;
  security_name: string;
  asset_class: string;
  security_type: string;
  account_count: number;
  quantity_micros: number;
  market_value_cents: number;
  cost_basis_cents?: number | null;
  unrealized_gain_cents?: number | null;
  unrealized_gain_pct?: number | null;
  weight_pct: number;
  trailing_12m_dividends_cents: number;
  trailing_yield_pct: number;
  yield_on_cost_pct: number;
  expense_ratio_pct?: number | null;
  annual_fee_cents?: number;
}

export interface ConcentrationMetrics {
  top_holding_label: string;
  top_holding_pct: number;
  top3_weight_pct: number;
  top5_weight_pct: number;
  single_stock_weight_pct: number;
  cash_drag_cents: number;
  cash_drag_pct: number;
  unclassified_cents: number;
  unclassified_pct: number;
  alerts: string[];
}

export interface TaxLossCandidate {
  account_id: string;
  account_name: string;
  tax_bucket: string;
  security_id: string;
  ticker?: string;
  security_name: string;
  taxable: boolean;
  market_value_cents: number;
  cost_basis_cents: number;
  unrealized_loss_cents: number;
  loss_pct: number;
  effective_tax_rate_pct: number;
  est_tax_savings_cents: number;
  holding_period: 'short_term' | 'long_term' | 'mixed' | 'unknown' | string;
  wash_sale_risk: boolean;
  wash_sale_in_ira: boolean;
  wash_sale_details?: string;
  wash_sale_clear_date?: string;
  replacement_tickers?: string[];
  guidance?: string[];
}

export interface CharitableLotCandidate {
  account_id: string;
  account_name: string;
  security_id: string;
  ticker?: string;
  security_name: string;
  market_value_cents: number;
  cost_basis_cents: number;
  unrealized_gain_cents: number;
  gain_pct: number;
  cap_gains_tax_avoided_cents: number;
}

export interface TaxHarvestingSummary {
  total_harvestable_loss_cents: number;
  ytd_realized_gains_est_cents: number;
  ordinary_income_offset_cents: number;
  carryforward_loss_cents: number;
  estimated_total_tax_savings_cents: number;
  effective_ordinary_rate_pct: number;
  effective_ltcg_rate_pct: number;
  tax_gain_harvesting_note?: string;
  charitable_candidates: CharitableLotCandidate[];
}

export interface HoldingIncomeSummary {
  key: string;
  ticker?: string;
  security_name: string;
  account_name: string;
  trailing_12m_cents: number;
  payment_count: number;
  market_value_cents: number;
  trailing_yield_pct: number;
  yield_on_cost_pct: number;
  last_paid_date: string;
}

export interface RecommendationComparison {
  current_label: string;
  current_yield_pct: number;
  current_yield_source: 'actual_12m' | 'estimated' | string;
  current_gross_annual_cents: number;
  current_fed_tax_cents: number;
  current_state_tax_cents: number;
  current_net_annual_cents: number;
  recommended_label: string;
  recommended_yield_pct: number;
  recommended_gross_annual_cents: number;
  recommended_fed_tax_cents: number;
  recommended_state_tax_cents: number;
  recommended_net_annual_cents: number;
  state_tax_savings_cents: number;
  annual_tax_savings_cents: number;
  annual_extra_net_cents: number;
  principal_cents: number;
}

export interface TaxLocationInsight {
  severity: 'info' | 'warning' | string;
  category?: 'cash_sweep' | 'taxable_bonds' | 'roth_equity' | 'other' | string;
  title: string;
  detail: string;
  comparison?: RecommendationComparison;
}

export interface TaxAwareRebalanceStep {
  priority: number;
  bucket: string;
  action: 'trim' | 'buy' | 'contribute' | string;
  asset_class: string;
  asset_class_label: string;
  amount_cents: number;
  rationale: string;
}

export interface TaxAwareRebalancePlan {
  has_targets: boolean;
  total_drift_cents: number;
  tax_advantaged_covered_pct: number;
  steps: TaxAwareRebalanceStep[];
}

export interface YTDTaxSummary {
  tax_year: number;
  taxable_qualified_div_cents: number;
  taxable_ordinary_div_cents: number;
  taxable_interest_cents: number;
  taxable_cap_gains_dist_cents: number;
  taxable_sell_proceeds_cents: number;
  estimated_federal_tax_cents: number;
  estimated_state_tax_cents: number;
  estimated_total_tax_cents: number;
  note: string;
}

export interface HoldingFeeItem {
  security_id: string;
  ticker?: string;
  security_name: string;
  market_value_cents: number;
  expense_ratio_pct: number;
  source: string;
  annual_fee_cents: number;
  high_fee_flag: boolean;
  unknown_er?: boolean;
  lower_cost_alternatives?: string[];
  potential_annual_savings_cents: number;
}

export interface FeeAnalysis {
  weighted_expense_ratio_pct: number;
  total_annual_fee_cents: number;
  ten_year_fee_drag_cents: number;
  high_fee_count: number;
  unknown_er_count?: number;
  holdings: HoldingFeeItem[];
}

export interface DividendForecastMonth {
  month: string;
  projected_cents: number;
  top_payers?: string[];
}

export interface DividendForecast {
  projected_annual_cents: number;
  months: DividendForecastMonth[];
}

export interface TaxProfileSummary {
  state_code: string;
  state_name: string;
  state_configured: boolean;
  filing_status: string;
  federal_marginal_pct: number;
  effective_state_rate_pct: number;
  long_term_cap_gains_pct: number;
  combined_ordinary_pct: number;
  has_state_income_tax: boolean;
  saved: boolean;
}

export interface StateTaxInfo {
  code: string;
  name: string;
  top_income_rate_pct: number;
  has_income_tax: boolean;
  exempts_us_treasuries: boolean;
  notes?: string;
}

export interface TaxProfile {
  state_code: string;
  filing_status: 'single' | 'mfj' | 'hoh' | 'mfs' | string;
  federal_marginal_pct: number;
  long_term_cap_gains_pct: number;
  state_tax_rate_override_pct?: number | null;
  treasury_yield_benchmark_pct: number;
  updated_at?: string;
}

export interface ResolvedTaxRates {
  state_code: string;
  state_name: string;
  state_configured: boolean;
  effective_state_rate_pct: number;
  state_rate_is_override: boolean;
  has_state_income_tax: boolean;
  exempts_us_treasuries: boolean;
  federal_marginal_pct: number;
  long_term_cap_gains_pct: number;
  combined_ordinary_pct: number;
  combined_ltcg_pct: number;
  state_notes?: string;
}

export interface TaxProfileResponse {
  profile: TaxProfile;
  saved: boolean;
  resolved: ResolvedTaxRates;
  states: StateTaxInfo[];
}

export interface HoldingSnapshotPoint {
  date: string;
  quantity_micros: number;
  price_micros: number;
  market_value_cents: number;
  cost_basis_cents?: number | null;
  unrealized_gain_cents?: number | null;
}

export interface InvestmentActivitySummary {
  buys_cents: number;
  sells_cents: number;
  dividends_cents: number;
  interest_cents: number;
  fees_cents: number;
  net_flows_cents: number;
  count: number;
}

export interface HoldingDetail {
  security_id: string;
  ticker?: string;
  security_name: string;
  security_type: string;
  asset_class: string;
  range: string;
  expense_ratio_pct?: number | null;
  expense_ratio_source?: string;
  annual_fee_cents: number;
  quantity_micros: number;
  price_micros: number;
  avg_cost_per_share_micros: number;
  market_value_cents: number;
  cost_basis_cents?: number | null;
  unrealized_gain_cents?: number | null;
  unrealized_gain_pct?: number | null;
  portfolio_weight_pct: number;
  all_time_dividends_cents: number;
  all_time_fees_cents: number;
  total_return_cents?: number | null;
  trailing_12m_div_cents: number;
  trailing_yield_pct: number;
  yield_on_cost_pct: number;
  payment_cadence?: string;
  next_est_pay_date?: string;
  period_start_value_cents: number;
  period_change_cents: number;
  period_change_pct: number;
  wash_sale_risk: boolean;
  wash_sale_in_ira: boolean;
  wash_sale_details?: string;
  wash_sale_clear_date?: string;
  account_breakdown: HoldingView[];
  snapshots: HoldingSnapshotPoint[];
  activity: InvestmentTransactionView[];
  period_summary: InvestmentActivitySummary;
  price_history?: MarketPricePoint[];
}

export interface MarketPricePoint {
  symbol: string;
  date: string;
  close_micros: number;
  adj_close_micros?: number | null;
  currency: string;
  source: string;
  fetched_at: string;
}

export interface QuoteLookupResult {
  symbol: string;
  name: string;
  security_type: string;
  asset_class: string;
  currency: string;
  price_micros: number;
  previous_close_micros?: number;
  day_change_pct?: number;
  price_date: string;
  source: string;
}

export interface QuoteRefreshResult {
  enabled: boolean;
  refreshed_symbols: number;
  updated_holdings: number;
  updated_accounts: number;
  failed_symbols?: string[];
  fetched_at: string;
  skipped_cooldown?: boolean;
}

export interface BenchmarkOption {
  symbol: string;
  label: string;
}

export interface BenchmarkSeriesPoint {
  date: string;
  portfolio_return_pct: number;
  benchmark_return_pct: number;
  portfolio_growth_10k: number;
  benchmark_growth_10k: number;
}

export interface BenchmarkHoldingMover {
  ticker: string;
  security_name: string;
  weight_pct: number;
  period_return_pct: number;
  price_date: string;
}

export interface TaxLot {
  id: string;
  account_id: string;
  security_id: string;
  ticker?: string;
  security_name?: string;
  account_name?: string;
  acquired_date: string;
  quantity_micros: number;
  remaining_micros: number;
  cost_basis_cents: number;
  source: string;
  notes?: string;
  holding_period?: 'short_term' | 'long_term' | 'unknown';
  unrealized_cents?: number;
  created_at?: string;
  updated_at?: string;
}

export interface LotSalePreview {
  allocations: Array<{
    lot_id: string;
    acquired_date: string;
    sold_quantity_micros: number;
    basis_allocated_cents: number;
    proceeds_cents: number;
    gain_loss_cents: number;
    term: 'short_term' | 'long_term';
  }>;
  short_term_cents: number;
  long_term_cents: number;
  wash_sale_risk: boolean;
  wash_sale_date?: string;
  wash_sale_account?: string;
}

export interface BrokerageCSVImportResult {
  broker_detected: string;
  parsed_count: number;
  imported_txns: number;
  created_lots: number;
}

export interface PortfolioBenchmarkResponse {
  benchmark_symbol: string;
  benchmark_label: string;
  range: string;
  start_date: string;
  end_date: string;
  has_data: boolean;
  portfolio_return_pct: number;
  benchmark_return_pct: number;
  alpha_pct: number;
  portfolio_max_drawdown_pct: number;
  benchmark_max_drawdown_pct: number;
  portfolio_volatility_pct: number;
  benchmark_volatility_pct: number;
  priced_coverage_pct: number;
  priced_holding_count: number;
  unpriced_holding_count: number;
  last_fetched_at?: string;
  stale: boolean;
  warning?: string;
  available_benchmarks: BenchmarkOption[];
  series: BenchmarkSeriesPoint[];
  holdings_performance: BenchmarkHoldingMover[];
}

export interface InvestmentActivityResponse {
  transactions: InvestmentTransactionView[];
  summary: InvestmentActivitySummary;
  start_date: string;
  end_date: string;
}

export interface InvestmentAnalytics {
  total_tracked_market_value_cents: number;
  cost_basis_coverage_pct: number;
  missing_cost_basis_count: number;
  total_unrealized_gain_pct: number;
  trailing_12m_dividends_cents: number;
  trailing_12m_cap_gains_dist_cents: number;
  projected_annual_income_cents: number;
  trailing_portfolio_yield_pct: number;
  portfolio_yield_on_cost_pct: number;
  trailing_12m_buys_cents: number;
  trailing_12m_sells_cents: number;
  trailing_12m_fees_cents: number;
  trailing_12m_net_flows_cents: number;
  trailing_12m_rsu_shares_micros: number;
  positions_by_ticker: AggregatedPosition[];
  concentration: ConcentrationMetrics;
  tax_loss_candidates: TaxLossCandidate[];
  dividends_by_holding: HoldingIncomeSummary[];
  tax_location_insights: TaxLocationInsight[];
  tax_profile?: TaxProfileSummary;
  tax_harvesting?: TaxHarvestingSummary;
  tax_aware_rebalance?: TaxAwareRebalancePlan;
  ytd_tax?: YTDTaxSummary;
  fee_analysis?: FeeAnalysis;
  dividend_forecast?: DividendForecast;
  missing_info?: MissingInfoItem[];
}

export interface PortfolioSummary {
  total_holdings_value_cents: number;
  total_investment_accounts_cents: number;
  total_cost_basis_cents: number;
  total_unrealized_gain_cents: number;
  portfolio_xirr_pct?: number | null;
  history_range?: string;
  holdings: HoldingView[];
  allocation_by_asset_class: AllocationSlice[];
  allocation_by_security_type: AllocationSlice[];
  allocation_by_tax_bucket: AllocationSlice[];
  allocation_targets?: Record<string, number>;
  portfolio_history?: DailyBalancePoint[];
  account_summaries?: InvestmentAccountSummary[];
  monthly_dividends: MonthlyAmountPoint[];
  analytics?: InvestmentAnalytics;
}
