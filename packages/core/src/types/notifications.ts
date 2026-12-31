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
