-- +goose Up
-- PostgreSQL mirror schema (used starting in Phase 5 when DATABASE_URL=postgres://...)

CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    totp_secret_encrypted TEXT,
    role TEXT NOT NULL DEFAULT 'owner',
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_sessions_token_hash ON sessions(token_hash);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE app_settings (
    key TEXT PRIMARY KEY,
    value_json JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE provider_connections (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL CHECK (provider IN ('plaid', 'simplefin', 'manual')),
    institution_name TEXT NOT NULL,
    encrypted_credentials TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'healthy' CHECK (status IN ('healthy', 'needs_reauth', 'error')),
    last_error TEXT,
    sync_cursor TEXT,
    last_synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE sync_runs (
    id TEXT PRIMARY KEY,
    connection_id TEXT NOT NULL REFERENCES provider_connections(id) ON DELETE CASCADE,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    status TEXT NOT NULL CHECK (status IN ('running', 'success', 'error')),
    added_count INTEGER NOT NULL DEFAULT 0,
    updated_count INTEGER NOT NULL DEFAULT 0,
    removed_count INTEGER NOT NULL DEFAULT 0,
    error_message TEXT
);
CREATE INDEX idx_sync_runs_connection_started ON sync_runs(connection_id, started_at DESC);

CREATE TABLE accounts (
    id TEXT PRIMARY KEY,
    connection_id TEXT REFERENCES provider_connections(id) ON DELETE SET NULL,
    external_id TEXT,
    name TEXT NOT NULL,
    custom_name TEXT,
    mask TEXT,
    type TEXT NOT NULL CHECK (type IN ('depository', 'credit', 'loan', 'investment', 'asset', 'liability')),
    subtype TEXT NOT NULL DEFAULT 'other',
    currency TEXT NOT NULL DEFAULT 'USD',
    current_balance_cents BIGINT NOT NULL DEFAULT 0,
    available_balance_cents BIGINT,
    include_in_net_worth BOOLEAN NOT NULL DEFAULT TRUE,
    include_in_budget BOOLEAN NOT NULL DEFAULT TRUE,
    is_hidden BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE(connection_id, external_id)
);

CREATE TABLE balance_snapshots (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    snapshot_date TEXT NOT NULL,
    balance_cents BIGINT NOT NULL,
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('sync', 'manual', 'backfill')),
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE(account_id, snapshot_date)
);
CREATE INDEX idx_balance_snapshots_account_date ON balance_snapshots(account_id, snapshot_date DESC);

CREATE TABLE category_groups (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    kind TEXT NOT NULL CHECK (kind IN ('income', 'expense', 'transfer')),
    sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE categories (
    id TEXT PRIMARY KEY,
    group_id TEXT NOT NULL REFERENCES category_groups(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    icon TEXT NOT NULL DEFAULT 'tag',
    color TEXT NOT NULL DEFAULT '#64748b',
    rollover_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    rollover_allow_negative BOOLEAN NOT NULL DEFAULT TRUE,
    rollover_cap_cents BIGINT,
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    UNIQUE(group_id, name)
);

CREATE TABLE budget_periods (
    id TEXT PRIMARY KEY,
    category_id TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    month TEXT NOT NULL,
    budgeted_cents BIGINT NOT NULL DEFAULT 0,
    rollover_override_cents BIGINT,
    notes TEXT,
    UNIQUE(category_id, month)
);
CREATE INDEX idx_budget_periods_month ON budget_periods(month);

CREATE TABLE recurring_rules (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    transfer_account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    type TEXT NOT NULL DEFAULT 'expense' CHECK (type IN ('expense', 'income', 'transfer', 'investment')),
    frequency TEXT NOT NULL CHECK (frequency IN ('daily', 'weekly', 'biweekly', 'semimonthly', 'monthly', 'quarterly', 'yearly')),
    interval_count INTEGER NOT NULL DEFAULT 1,
    day_of_month INTEGER,
    second_day_of_month INTEGER,
    start_date TEXT NOT NULL,
    end_date TEXT,
    next_due_date TEXT NOT NULL,
    auto_post BOOLEAN NOT NULL DEFAULT FALSE,
    match_merchant_pattern TEXT,
    match_amount_tolerance_cents BIGINT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_recurring_rules_account ON recurring_rules(account_id);
CREATE INDEX idx_recurring_rules_next_due ON recurring_rules(next_due_date);

CREATE TABLE transactions (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    external_id TEXT,
    pending_external_id TEXT,
    date TEXT NOT NULL,
    authorized_date TEXT,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'USD',
    merchant_name TEXT,
    original_description TEXT NOT NULL,
    display_name TEXT NOT NULL,
    category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
    recurring_rule_id TEXT REFERENCES recurring_rules(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'posted' CHECK (status IN ('pending', 'posted', 'removed')),
    type TEXT NOT NULL DEFAULT 'expense' CHECK (type IN ('expense', 'income', 'transfer', 'investment')),
    transfer_pair_id TEXT,
    notes TEXT,
    is_excluded_from_budget BOOLEAN NOT NULL DEFAULT FALSE,
    is_manual BOOLEAN NOT NULL DEFAULT TRUE,
    user_modified_at TIMESTAMPTZ,
    raw_json TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE(account_id, external_id)
);
CREATE INDEX idx_transactions_account_date ON transactions(account_id, date DESC);
CREATE INDEX idx_transactions_date ON transactions(date DESC);
CREATE INDEX idx_transactions_category ON transactions(category_id);
CREATE INDEX idx_transactions_external_id ON transactions(external_id);

CREATE TABLE recurring_occurrences (
    id TEXT PRIMARY KEY,
    rule_id TEXT NOT NULL REFERENCES recurring_rules(id) ON DELETE CASCADE,
    due_date TEXT NOT NULL,
    expected_amount_cents BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'upcoming' CHECK (status IN ('upcoming', 'posted', 'matched', 'skipped')),
    transaction_id TEXT REFERENCES transactions(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE(rule_id, due_date)
);
CREATE INDEX idx_recurring_occurrences_due_date ON recurring_occurrences(due_date);

CREATE TABLE transaction_splits (
    id TEXT PRIMARY KEY,
    transaction_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
    amount_cents BIGINT NOT NULL,
    notes TEXT
);
CREATE INDEX idx_transaction_splits_txn ON transaction_splits(transaction_id);

CREATE TABLE tags (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    color TEXT NOT NULL DEFAULT '#64748b'
);

CREATE TABLE transaction_tags (
    transaction_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    tag_id TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (transaction_id, tag_id)
);

CREATE TABLE rules (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 100,
    conditions_json JSONB NOT NULL,
    actions_json JSONB NOT NULL,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE securities (
    id TEXT PRIMARY KEY,
    ticker TEXT,
    name TEXT NOT NULL,
    cusip TEXT,
    isin TEXT,
    security_type TEXT NOT NULL DEFAULT 'other' CHECK (security_type IN ('equity', 'etf', 'mutual_fund', 'bond', 'cash', 'crypto', 'other')),
    asset_class TEXT NOT NULL DEFAULT 'unclassified' CHECK (asset_class IN ('us_equity', 'intl_equity', 'fixed_income', 'cash', 'alternatives', 'unclassified')),
    currency TEXT NOT NULL DEFAULT 'USD',
    latest_price_micros BIGINT,
    price_as_of TEXT
);

CREATE TABLE holdings_snapshots (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    security_id TEXT NOT NULL REFERENCES securities(id) ON DELETE CASCADE,
    snapshot_date TEXT NOT NULL,
    quantity_micros BIGINT NOT NULL,
    price_micros BIGINT NOT NULL,
    market_value_cents BIGINT NOT NULL,
    cost_basis_cents BIGINT,
    source TEXT NOT NULL DEFAULT 'provider' CHECK (source IN ('provider', 'manual')),
    UNIQUE(account_id, security_id, snapshot_date)
);
CREATE INDEX idx_holdings_snapshots_account_date ON holdings_snapshots(account_id, snapshot_date DESC);

CREATE TABLE investment_transactions (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    security_id TEXT REFERENCES securities(id) ON DELETE SET NULL,
    external_id TEXT,
    date TEXT NOT NULL,
    subtype TEXT NOT NULL CHECK (subtype IN ('buy', 'sell', 'dividend', 'interest', 'fee', 'tax', 'transfer', 'split', 'other')),
    quantity_micros BIGINT NOT NULL DEFAULT 0,
    price_micros BIGINT NOT NULL DEFAULT 0,
    fees_cents BIGINT NOT NULL DEFAULT 0,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'USD',
    description TEXT NOT NULL,
    raw_json TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE(account_id, external_id)
);
CREATE INDEX idx_investment_txns_account_date ON investment_transactions(account_id, date DESC);

-- +goose Down
DROP TABLE IF EXISTS investment_transactions;
DROP TABLE IF EXISTS holdings_snapshots;
DROP TABLE IF EXISTS securities;
DROP TABLE IF EXISTS rules;
DROP TABLE IF EXISTS transaction_tags;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS transaction_splits;
DROP TABLE IF EXISTS recurring_occurrences;
DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS recurring_rules;
DROP TABLE IF EXISTS budget_periods;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS category_groups;
DROP TABLE IF EXISTS balance_snapshots;
DROP TABLE IF EXISTS accounts;
DROP TABLE IF EXISTS sync_runs;
DROP TABLE IF EXISTS provider_connections;
DROP TABLE IF EXISTS app_settings;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
