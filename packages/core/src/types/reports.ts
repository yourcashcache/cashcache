import type { Account } from './ledger';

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
