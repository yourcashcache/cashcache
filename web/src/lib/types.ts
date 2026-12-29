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
  unrealized_gain_cents?: number | null;
  unrealized_gain_pct?: number | null;
  weight_pct: number;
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

export interface PortfolioSummary {
  total_holdings_value_cents: number;
  total_investment_accounts_cents: number;
  total_cost_basis_cents: number;
  total_unrealized_gain_cents: number;
  holdings: HoldingView[];
  allocation_by_asset_class: AllocationSlice[];
  allocation_by_security_type: AllocationSlice[];
  allocation_by_tax_bucket: AllocationSlice[];
  allocation_targets?: Record<string, number>;
  portfolio_history?: DailyBalancePoint[];
  account_summaries?: InvestmentAccountSummary[];
  monthly_dividends: MonthlyAmountPoint[];
  recent_activity: InvestmentTransactionView[];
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
  remaining_months: number;
  original_term_months: number;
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
