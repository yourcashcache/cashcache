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
  budget_cadence?: 'monthly' | 'quarterly' | 'annual';
  sinking_target_cents?: number | null;
  sinking_target_date?: string | null;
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

export interface TransactionRewardEstimate {
  estimated_cents: number;
  effective_pct: number;
  rate: number;
  currency: string;
  best_card_name?: string;
  best_effective_pct?: number;
  missed_cents?: number;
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
  transfer_pair_id?: string | null;
  reviewed_at?: string | null;
  notes?: string;
  is_excluded_from_budget: boolean;
  is_manual: boolean;
  created_at: string;
  updated_at: string;
  splits?: TransactionSplit[];
  tags?: Tag[];
  estimated_reward?: TransactionRewardEstimate;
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
  match_merchant_pattern?: string | null;
  match_amount_tolerance_cents?: number;
  is_active: boolean;
  notes?: string;
  latest_actual_amount_cents?: number | null;
  latest_actual_date?: string | null;
  latest_actual_transaction_id?: string | null;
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
  rule_id?: string;
  suggested_amount_cents?: number;
  transaction_date?: string;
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
  suggested_monthly_cents?: number;
  sinking_progress_pct?: number;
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

export interface MerchantAlias {
  id: string;
  pattern: string;
  canonical_name: string;
  category_id?: string | null;
  created_at: string;
}

export interface MerchantSummary {
  canonical_name: string;
  visit_count: number;
  total_spent_cents: number;
  avg_ticket_cents: number;
  last_date: string;
  dominant_category_id?: string | null;
  dominant_category_name?: string | null;
  is_recurring: boolean;
  has_alias: boolean;
}

export interface MerchantInsights {
  canonical_name: string;
  raw_variants: string[];
  total_spent_cents: number;
  ytd_spent_cents: number;
  prior_year_spent_cents: number;
  yoy_delta_pct?: number | null;
  visit_count: number;
  avg_ticket_cents: number;
  is_recurring: boolean;
  dominant_category_id?: string | null;
  dominant_category_name?: string | null;
  monthly_trend: Array<{ month: string; amount_cents: number }>;
  recent_transactions: Transaction[];
  alias?: MerchantAlias | null;
}

export interface TransferSuggestion {
  transaction_id_1: string;
  transaction_id_2: string;
  account_name_1: string;
  account_name_2: string;
  description_1: string;
  description_2: string;
  date_1: string;
  date_2: string;
  amount_cents: number;
  days_apart: number;
  confidence: 'high' | 'medium';
  reason: string;
}

export interface ReviewQueueItem {
  transaction: Transaction;
  reasons: string[];
  priority: number;
}

export interface ReviewQueueCounts {
  total: number;
  unreviewed: number;
  uncategorized: number;
  large_charges: number;
  possible_duplicates: number;
  transfer_suggestions: number;
  new_merchants: number;
}

export interface ReviewQueueResponse {
  items: ReviewQueueItem[];
  counts: ReviewQueueCounts;
  transfer_suggestions: TransferSuggestion[];
}

export interface ConnectionHealthItem {
  connection_id: string;
  institution_name: string;
  provider: string;
  status: string;
  sync_enabled: boolean;
  last_error?: string | null;
  last_synced_at?: string | null;
  stale_hours?: number;
  account_count: number;
  needs_attention: boolean;
}

export interface AccountReconciliationItem {
  account_id: string;
  account_name: string;
  account_type: string;
  institution_name?: string;
  provider?: string;
  connection_id?: string;
  connection_status?: string;
  last_synced_at?: string | null;
  stale_hours?: number;
  reported_balance_cents: number;
  ledger_sum_cents: number;
  drift_cents: number;
  posted_count: number;
  pending_count: number;
  needs_attention: boolean;
}

export interface AccountReconciliationResponse {
  accounts: AccountReconciliationItem[];
  connections?: ConnectionHealthItem[];
  stale_connection_count: number;
  total_abs_drift_cents: number;
}

export interface DocumentMeta {
  id: string;
  owner_user_id: string;
  entity_type: 'transaction' | 'account' | 'mortgage' | 'general';
  entity_id: string;
  filename: string;
  mime_type: string;
  size_bytes: number;
  sha256_hex: string;
  notes?: string;
  created_at: string;
}

export interface CFOBriefing {
  month: string;
  prior_month: string;
  net_worth_cents: number;
  income_cents: number;
  expense_cents: number;
  prior_income_cents: number;
  prior_expense_cents: number;
  savings_rate_pct: number;
  uncategorized_count: number;
  unhealthy_connections: number;
  tlh_candidate_count: number;
  tlh_loss_cents: number;
  taxable_cash_cents: number;
  retirement_success_pct: number;
  highlights: string[];
}

export interface OnboardingStatus {
  account_count: number;
  completed: boolean;
  has_demo_data: boolean;
}

export type DashboardWidgetID =
  | 'kpis'
  | 'cashflow'
  | 'upcoming_recurring'
  | 'accounts'
  | 'recent_transactions'
  | 'cfo_briefing'
  | 'attention';

export type DashboardWidgetWidth = 'auto' | 'half' | 'full';

export interface DashboardWidgetPref {
  id: DashboardWidgetID;
  visible: boolean;
  width?: DashboardWidgetWidth;
}

export interface DashboardLayout {
  widgets: DashboardWidgetPref[];
}

export const DEFAULT_DASHBOARD_WIDGETS: DashboardWidgetPref[] = [
  { id: 'kpis', visible: true, width: 'auto' },
  { id: 'cashflow', visible: true, width: 'auto' },
  { id: 'upcoming_recurring', visible: true, width: 'auto' },
  { id: 'accounts', visible: true, width: 'auto' },
  { id: 'recent_transactions', visible: true, width: 'auto' },
  { id: 'cfo_briefing', visible: true, width: 'auto' },
  { id: 'attention', visible: true, width: 'auto' }
];

export const DASHBOARD_WIDGET_LABELS: Record<DashboardWidgetID, string> = {
  kpis: 'Net Worth & KPIs',
  cashflow: 'Monthly Cash Flow & Budget Pace',
  upcoming_recurring: 'Upcoming Recurring (30d)',
  accounts: 'Accounts',
  recent_transactions: 'Recent Transactions',
  cfo_briefing: 'Monthly CFO Briefing',
  attention: 'Alerts & Profile Setup'
};

export function normalizeDashboardLayout(layout?: DashboardLayout | null): DashboardWidgetPref[] {
  const allowed = new Set<DashboardWidgetID>(DEFAULT_DASHBOARD_WIDGETS.map((w) => w.id));
  const seen = new Set<DashboardWidgetID>();
  const out: DashboardWidgetPref[] = [];
  for (const w of layout?.widgets ?? []) {
    if (!allowed.has(w.id) || seen.has(w.id)) continue;
    seen.add(w.id);
    const width: DashboardWidgetWidth =
      w.width === 'half' || w.width === 'full' ? w.width : 'auto';
    out.push({ id: w.id, visible: w.visible !== false, width });
  }
  for (const def of DEFAULT_DASHBOARD_WIDGETS) {
    if (!seen.has(def.id)) {
      out.push({ ...def });
    }
  }
  return out;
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
  account_type?: string;
  suggested_name: string;
  match_pattern?: string;
  category_id?: string | null;
  category_name?: string | null;
  average_amount_cents: number;
  type: RecurringRule['type'];
  frequency: RecurringRule['frequency'];
  last_date: string;
  next_expected_date: string;
  occurrences: number;
  confidence: 'high' | 'medium';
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
