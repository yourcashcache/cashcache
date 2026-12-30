export interface User {
  id: string;
  username: string;
  role: string;
  totp_enabled: boolean;
  created_at: string;
}

export interface BackupInfo {
  name: string;
  size_bytes: number;
  created_at: string;
}

export interface BackupsResponse {
  engine: 'sqlite' | 'postgres';
  backups: BackupInfo[];
}

export interface TOTPSetupResponse {
  secret: string;
  otpauth_uri: string;
}

export interface AuthStatus {
  initialized: boolean;
  authenticated: boolean;
  user: User | null;
  trusted_header_mode: boolean;
  passkey_login_available?: boolean;
  lock_prefs?: AppLockPrefs;
  has_passkeys?: boolean;
  locked?: boolean;
}

export interface PasskeyInfo {
  id: string;
  label: string;
  alg: number;
  created_at: string;
  last_used_at?: string;
}

export interface AppLockPrefs {
  enabled: boolean;
  timeout_minutes: number;
  require_on_launch: boolean;
  privacy_blur_on_background: boolean;
}

export interface PasskeyStatusResponse {
  passkeys: PasskeyInfo[];
  lock_prefs: AppLockPrefs;
  default_lock_prefs?: AppLockPrefs;
  lock_prefs_scope?: 'device' | 'default';
  has_passkeys: boolean;
}

export interface Account {
  id: string;
  connection_id?: string;
  provider?: 'plaid' | 'simplefin' | 'manual';
  institution_name?: string;
  institution_domain?: string;
  icon_url?: string;
  brand_color?: string;
  name: string;
  custom_name?: string;
  mask?: string;
  type: 'depository' | 'credit' | 'loan' | 'investment' | 'asset' | 'liability';
  subtype: string;
  currency: string;
  current_balance_cents: number;
  effective_balance_cents?: number;
  ownership_pct?: number;
  property_address?: string;
  valuation_provider?: 'manual' | 'rentcast';
  valuation_low_cents?: number;
  valuation_high_cents?: number;
  last_valuation_at?: string;
  linked_liability_account_id?: string;
  available_balance_cents?: number;
  include_in_net_worth: boolean;
  include_in_budget: boolean;
  is_hidden: boolean;
  created_at: string;
  updated_at: string;
}

export interface Category {
  id: string;
  group_id: string;
  name: string;
  icon: string;
  color: string;
  rollover_enabled: boolean;
  rollover_allow_negative: boolean;
  rollover_cap_cents?: number;
  is_archived: boolean;
  sort_order: number;
}

export interface CategoryGroup {
  id: string;
  name: string;
  kind: 'income' | 'expense' | 'transfer';
  sort_order: number;
  categories: Category[];
}

export interface Transaction {
  id: string;
  account_id: string;
  account_name?: string;
  date: string;
  amount_cents: number;
  currency: string;
  merchant_name?: string;
  original_description: string;
  display_name: string;
  category_id?: string;
  category_name?: string;
  category_color?: string;
  recurring_rule_id?: string;
  status: 'pending' | 'posted' | 'removed';
  type: 'expense' | 'income' | 'transfer' | 'investment';
  notes?: string;
  is_excluded_from_budget: boolean;
  is_manual: boolean;
  created_at: string;
  updated_at: string;
  splits?: TransactionSplit[];
  tags?: Tag[];
}

export interface TransactionSplit {
  id?: string;
  transaction_id?: string;
  category_id?: string | null;
  category_name?: string;
  amount_cents: number;
  notes?: string;
}

export interface Tag {
  id: string;
  name: string;
  color: string;
}

export interface RecurringRule {
  id: string;
  account_id: string;
  account_name?: string;
  transfer_account_id?: string;
  transfer_account_name?: string;
  category_id?: string;
  category_name?: string;
  name: string;
  amount_cents: number;
  type: 'expense' | 'income' | 'transfer' | 'investment';
  frequency: 'daily' | 'weekly' | 'biweekly' | 'semimonthly' | 'monthly' | 'quarterly' | 'yearly';
  interval_count: number;
  day_of_month?: number;
  second_day_of_month?: number;
  start_date: string;
  end_date?: string;
  next_due_date: string;
  auto_post: boolean;
  is_active: boolean;
  notes?: string;
}

export interface ProjectedEvent {
  rule_id: string;
  rule_name: string;
  account_id: string;
  account_name: string;
  transfer_account_id?: string;
  transfer_account_name?: string;
  due_date: string;
  amount_cents: number;
  type: string;
  auto_post: boolean;
  status: string;
}

export interface DailyBalancePoint {
  date: string;
  balance_cents: number;
}

export interface AccountProjection {
  account_id: string;
  account_name: string;
  account_type: string;
  currency: string;
  current_balance_cents: number;
  projected_30d_cents: number;
  projected_60d_cents: number;
  projected_90d_cents: number;
  lowest_balance_cents: number;
  lowest_balance_date: string;
  points: DailyBalancePoint[];
}

export interface ProjectionSummary {
  start_date: string;
  days: number;
  current_net_worth_cents: number;
  projected_net_worth_cents: number;
  projected_30d_cash_cents: number;
  accounts: AccountProjection[];
  upcoming_events: ProjectedEvent[];
  net_worth_series: DailyBalancePoint[];
}

export interface DashboardAlert {
  severity: 'warning' | 'info';
  kind: 'low_balance' | 'duplicate' | 'price_hike';
  title: string;
  detail: string;
  action_tab?: string;
}

export interface MissingInfoItem {
  id: string;
  severity: 'high' | 'medium' | 'low' | string;
  title: string;
  detail: string;
  impacts: string;
  action_label: string;
  action_kind:
    | 'tax_profile'
    | 'investments_holdings'
    | 'investments_targets'
    | 'investments_fees'
    | 'goals_retirement'
    | 'accounts'
    | 'settings'
    | string;
  count?: number;
}

export interface DashboardSummary {
  month: string;
  total_assets_cents: number;
  total_liabilities_cents: number;
  net_worth_cents: number;
  projected_30d_cash_cents: number;
  monthly_income_cents: number;
  monthly_expense_cents: number;
  monthly_net_cents: number;
  account_count: number;
  uncategorized_count: number;
  unhealthy_connections: number;
  accounts: Account[];
  recent_transactions: Transaction[];
  upcoming_recurring: ProjectedEvent[];
  alerts?: DashboardAlert[];
  missing_info?: MissingInfoItem[];
}

export interface CSVImportResult {
  total_rows: number;
  imported_rows: number;
  skipped_rows: number;
  error_rows: number;
}

export interface OFXImportResult {
  total_rows: number;
  imported_rows: number;
  skipped_rows: number;
  error_rows: number;
  balance_updated: boolean;
  ledger_balance_cents?: number;
  ledger_balance_date?: string;
}

export interface ProviderConnection {
  id: string;
  provider: 'plaid' | 'simplefin' | 'manual';
  institution_name: string;
  institution_id?: string;
  institution_domain?: string;
  icon_url?: string;
  brand_color?: string;
  status: 'healthy' | 'needs_reauth' | 'error';
  sync_enabled: boolean;
  last_error?: string;
  last_synced_at?: string;
  created_at: string;
  account_count: number;
}

export interface SyncRun {
  id: string;
  connection_id: string;
  started_at: string;
  finished_at?: string;
  status: 'running' | 'success' | 'error';
  added_count: number;
  updated_count: number;
  removed_count: number;
  error_message?: string;
}

export interface ConnectionsResponse {
  connections: ProviderConnection[];
  plaid_configured: boolean;
  plaid_env: string;
  plaid_redirect_uri: string;
}

export interface BudgetCategoryView {
  category: Category;
  budgeted_cents: number;
  inherited_budget: boolean;
  rollover_in_cents: number;
  rollover_override_cents?: number | null;
  spent_cents: number;
  available_cents: number;
  progress_pct: number;
}

export interface BudgetGroupView {
  id: string;
  name: string;
  kind: 'income' | 'expense' | 'transfer';
  budgeted_cents: number;
  rollover_in_cents: number;
  spent_cents: number;
  available_cents: number;
  categories: BudgetCategoryView[];
}

export interface MonthlyBudgetSummary {
  month: string;
  planned_income_cents: number;
  actual_income_cents: number;
  total_budgeted_cents: number;
  total_rollover_in_cents: number;
  total_spent_cents: number;
  total_available_cents: number;
  uncategorized_spent_cents: number;
  groups: BudgetGroupView[];
}

export interface RuleCondition {
  field: 'description' | 'merchant' | 'account_id' | 'amount_cents' | 'type';
  op: 'contains' | 'equals' | 'starts_with' | 'regex' | 'gt' | 'lt' | 'gte' | 'lte';
  value: string;
}

export interface RuleConditions {
  match_mode: 'all' | 'any';
  criteria: RuleCondition[];
}

export interface RuleActions {
  set_display_name?: string | null;
  set_category_id?: string | null;
  set_type?: string | null;
  add_tag_ids?: string[];
  set_excluded_from_budget?: boolean | null;
}

export interface Rule {
  id: string;
  name: string;
  priority: number;
  conditions: RuleConditions;
  actions: RuleActions;
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface RuleApplyMatch {
  transaction_id: string;
  date: string;
  display_name: string;
  amount_cents: number;
  actions: RuleActions;
}

export interface RuleApplyResult {
  dry_run: boolean;
  scanned_count: number;
  matched_count: number;
  applied_count: number;
  matches: RuleApplyMatch[];
}

export interface RecurringSuggestion {
  account_id: string;
  account_name: string;
  suggested_name: string;
  average_amount_cents: number;
  type: 'expense' | 'income';
  frequency: 'weekly' | 'biweekly' | 'monthly' | 'quarterly';
  last_date: string;
  next_expected_date: string;
  occurrences: number;
  confidence: 'high' | 'medium';
}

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
  est_tax_savings_24_cents: number;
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
  history_range?: string;
  holdings: HoldingView[];
  allocation_by_asset_class: AllocationSlice[];
  allocation_by_security_type: AllocationSlice[];
  allocation_by_tax_bucket: AllocationSlice[];
  allocation_targets?: Record<string, number>;
  portfolio_history?: DailyBalancePoint[];
  account_summaries?: InvestmentAccountSummary[];
  monthly_dividends: MonthlyAmountPoint[];
  recent_activity: InvestmentTransactionView[];
  analytics?: InvestmentAnalytics;
}

export interface Goal {
  id: string;
  name: string;
  target_cents: number;
  current_cents: number;
  effective_cents: number;
  remaining_cents: number;
  progress_pct: number;
  monthly_needed_cents?: number;
  target_date?: string;
  account_id?: string;
  account_name?: string;
  category_id?: string;
  notes?: string;
  created_at: string;
  updated_at: string;
}

export interface NetWorthPoint {
  date: string;
  cash_cents: number;
  investments_cents: number;
  other_assets_cents: number;
  liabilities_cents: number;
  net_worth_cents: number;
}

export interface NetWorthHistory {
  range: string;
  start_date: string;
  end_date: string;
  current_net_worth_cents: number;
  change_cents: number;
  change_pct: number;
  cash_cents: number;
  investments_cents: number;
  other_assets_cents: number;
  liabilities_cents: number;
  series: NetWorthPoint[];
  accounts: Account[];
}

export interface MonthlyCashFlowPoint {
  month: string;
  income_cents: number;
  expense_cents: number;
  net_cents: number;
  savings_rate_pct: number;
}

export interface CategorySpendSummary {
  category_id: string;
  category_name: string;
  category_color: string;
  amount_cents: number;
  avg_monthly_cents: number;
  pct: number;
}

export interface MerchantSpendSummary {
  merchant: string;
  count: number;
  amount_cents: number;
}

export interface CashFlowReport {
  months: number;
  period_start: string;
  period_end: string;
  total_income_cents: number;
  total_expense_cents: number;
  total_net_cents: number;
  avg_savings_rate_pct: number;
  monthly_series: MonthlyCashFlowPoint[];
  spending_by_category: CategorySpendSummary[];
  top_merchants: MerchantSpendSummary[];
}

export interface SankeyNode {
  name: string;
  kind: string;
  color?: string;
}

export interface SankeyLink {
  source: string;
  target: string;
  value_cents: number;
}

export interface SankeyFlow {
  nodes: SankeyNode[];
  links: SankeyLink[];
}

export interface CategoryMover {
  category_id: string;
  category_name: string;
  category_color: string;
  current_cents: number;
  previous_cents: number;
  delta_cents: number;
  delta_pct: number;
}

export interface PeriodComparison {
  previous_start: string;
  previous_end: string;
  current_income_cents: number;
  previous_income_cents: number;
  income_delta_cents: number;
  income_delta_pct: number;
  current_expense_cents: number;
  previous_expense_cents: number;
  expense_delta_cents: number;
  expense_delta_pct: number;
  current_net_cents: number;
  previous_net_cents: number;
  net_delta_cents: number;
  category_movers: CategoryMover[];
}

export interface CategoryTrendSeries {
  category_id: string;
  category_name: string;
  category_color: string;
  values_cents: number[];
  total_cents: number;
}

export interface SubscriptionItem {
  rule_id: string;
  name: string;
  account_name: string;
  frequency: string;
  amount_cents: number;
  monthly_equiv_cents: number;
  annualized_cents: number;
  next_due_date: string;
}

export interface SpendingMixSummary {
  fixed_cents: number;
  discretionary_cents: number;
  fixed_pct: number;
  discretionary_pct: number;
  monthly_recurring_cents: number;
  annualized_recurring_cents: number;
  subscriptions: SubscriptionItem[];
}

export interface BudgetForecastRow {
  category_id: string;
  category_name: string;
  category_color: string;
  budgeted_cents: number;
  spent_cents: number;
  upcoming_recurring_cents: number;
  projected_cents: number;
  variance_cents: number;
  status: 'on_track' | 'at_risk' | 'over' | string;
}

export interface BudgetForecastSummary {
  month: string;
  days_elapsed: number;
  days_in_month: number;
  total_budgeted_cents: number;
  total_spent_cents: number;
  total_projected_cents: number;
  total_variance_cents: number;
  categories: BudgetForecastRow[];
}

export interface FinancialHealthSummary {
  liquid_cash_cents: number;
  investable_assets_cents: number;
  total_assets_cents: number;
  total_liabilities_cents: number;
  net_worth_cents: number;
  avg_monthly_income_cents: number;
  avg_monthly_expense_cents: number;
  avg_monthly_savings_cents: number;
  savings_rate_pct: number;
  emergency_runway_months: number;
  debt_to_asset_pct: number;
  housing_ratio_pct: number;
  fire_target_cents: number;
  fire_progress_pct: number;
  estimated_years_to_fire?: number;
}

export interface DailySpendPoint {
  date: string;
  amount_cents: number;
  count: number;
}

export interface WeekdaySpendPoint {
  weekday: number;
  label: string;
  avg_cents: number;
  total_cents: number;
  count: number;
}

export interface SpendOutlier {
  transaction_id: string;
  date: string;
  display_name: string;
  account_name: string;
  category_name: string;
  amount_cents: number;
  baseline_avg_cents: number;
  ratio: number;
}

export interface TagRollupRow {
  tag_id: string;
  tag_name: string;
  tag_color: string;
  tx_count: number;
  income_cents: number;
  expense_cents: number;
  net_cents: number;
}

export interface ReportsAnalytics {
  months: number;
  period_start: string;
  period_end: string;
  month_order: string[];
  sankey: SankeyFlow;
  period_comparison: PeriodComparison;
  category_trends: CategoryTrendSeries[];
  spending_mix: SpendingMixSummary;
  budget_forecast: BudgetForecastSummary;
  financial_health: FinancialHealthSummary;
  daily_spending: DailySpendPoint[];
  weekday_averages: WeekdaySpendPoint[];
  outliers: SpendOutlier[];
  tag_rollup: TagRollupRow[];
  cash_flow?: CashFlowReport;
}

export interface NotificationPrefs {
  enabled: boolean;
  privacy_mode: boolean;
  large_transaction_enabled: boolean;
  large_transaction_cents: number;
  large_transaction_direction: 'outflows' | 'both';
  low_balance_enabled: boolean;
  low_balance_cents: number;
  low_balance_days: number;
  upcoming_bills_enabled: boolean;
  upcoming_bills_days: number;
  sync_errors_enabled: boolean;
  duplicates_enabled: boolean;
  price_hikes_enabled: boolean;
  uncategorized_enabled: boolean;
  uncategorized_min_count: number;
  quiet_hours_enabled: boolean;
  quiet_start_hour: number;
  quiet_end_hour: number;
  timezone: string;
}

export interface PushSubscriptionInfo {
  id: string;
  user_id: string;
  endpoint: string;
  device_label: string;
  privacy_mode?: boolean | null;
  created_at: string;
  last_used_at?: string;
}

export interface NotificationStatusResponse {
  vapid_public_key: string;
  prefs: NotificationPrefs;
  subscriptions: PushSubscriptionInfo[];
}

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
}

export interface RetirementPlanResponse {
  profile: RetirementProfile;
  saved: boolean;
  snapshot: RetirementSnapshot;
  plan: RetirementPlanResult;
}
