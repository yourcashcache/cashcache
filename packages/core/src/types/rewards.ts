export interface CardRewardRule {
  category: string;
  merchant_contains?: string[];
  exclude_merchants?: string[];
  rate: number;
  cap_cents?: number;
  cap_period?: '' | 'monthly' | 'quarterly' | 'annual';
  note?: string;
}

export interface CatalogCard {
  id: string;
  issuer: string;
  name: string;
  aliases?: string[];
  currency: 'cashback' | 'points' | 'miles';
  default_point_value_cents: number;
  annual_fee_cents: number;
  base_rate: number;
  rules?: CardRewardRule[];
}

export interface CardRewardsCatalog {
  version: string;
  updated_at: string;
  source?: 'builtin' | 'url' | 'import' | string;
  source_url?: string;
  cards: CatalogCard[];
}

export interface CardRewardsSettings {
  enabled: boolean;
  catalog_source: string;
  catalog_version: string;
  catalog_updated_at?: string;
  catalog_url?: string;
  card_count: number;
  auto_sync_enabled?: boolean;
  auto_sync_interval_days?: number;
  auto_sync_url?: string;
  last_auto_sync_at?: string;
  last_auto_sync_error?: string;
}

export interface CardProfile {
  account_id: string;
  catalog_id?: string;
  card_name: string;
  issuer?: string;
  currency: 'cashback' | 'points' | 'miles';
  point_value_cents: number;
  annual_fee_cents: number;
  base_rate: number;
  rules?: CardRewardRule[];
  excluded?: boolean;
  customized?: boolean;
  auto_matched?: boolean;
}

export interface CardRewardsSummaryStats {
  total_spend_cents: number;
  estimated_rewards_cents: number;
  optimal_rewards_cents: number;
  missed_rewards_cents: number;
  avg_effective_return_pct: number;
  actual_cashback_inflows_cents: number;
  active_card_count: number;
  total_annual_fees_cents: number;
}

export interface CardSummary {
  account_id: string;
  account_name: string;
  institution_name?: string;
  mask?: string;
  profile: CardProfile;
  match_confidence: number;
  spend_cents: number;
  estimated_rewards_cents: number;
  effective_return_pct: number;
  annualized_rewards_cents: number;
  net_annual_value_cents: number;
}

export interface CapProgressItem {
  account_id: string;
  account_name: string;
  card_name: string;
  label: string;
  cap_period: string;
  period_key: string;
  spent_cents: number;
  cap_cents: number;
  used_pct: number;
  rate: number;
  effective_pct: number;
  note?: string;
}

export interface CategoryBestCard {
  category: string;
  account_id: string;
  account_name: string;
  card_name: string;
  rate: number;
  currency: string;
  effective_pct: number;
  note?: string;
}

export interface MissedCategoryItem {
  category: string;
  spend_cents: number;
  actual_rewards_cents: number;
  optimal_rewards_cents: number;
  missed_cents: number;
  best_card_name: string;
  best_account_id: string;
}

export interface MissedTxnItem {
  transaction_id: string;
  date: string;
  merchant: string;
  category: string;
  amount_cents: number;
  used_account_id: string;
  used_card_name: string;
  used_effective_pct: number;
  actual_rewards_cents: number;
  best_account_id: string;
  best_card_name: string;
  best_effective_pct: number;
  best_rewards_cents: number;
  missed_cents: number;
}

export interface RewardsReport {
  enabled: boolean;
  range: '90d' | 'ytd' | '12m' | string;
  period_start?: string;
  period_end?: string;
  catalog_version?: string;
  catalog_source?: string;
  summary: CardRewardsSummaryStats;
  cards: CardSummary[];
  cap_progress: CapProgressItem[];
  best_card_by_category: CategoryBestCard[];
  missed_by_category: MissedCategoryItem[];
  top_missed_transactions: MissedTxnItem[];
}
