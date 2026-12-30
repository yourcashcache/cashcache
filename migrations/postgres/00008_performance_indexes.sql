-- +goose Up
CREATE INDEX IF NOT EXISTS idx_transactions_status_date ON transactions(status, date DESC, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_account_status_date ON transactions(account_id, status, date DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_uncategorized ON transactions(date DESC) WHERE status != 'removed' AND category_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_transactions_pending_ext ON transactions(pending_external_id) WHERE pending_external_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_transactions_recurring_rule ON transactions(recurring_rule_id) WHERE recurring_rule_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_transaction_tags_tag_txn ON transaction_tags(tag_id, transaction_id);
CREATE INDEX IF NOT EXISTS idx_transaction_splits_category ON transaction_splits(category_id) WHERE category_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_investment_txns_date ON investment_transactions(date DESC, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_investment_txns_subtype_date ON investment_transactions(subtype, date DESC);
CREATE INDEX IF NOT EXISTS idx_accounts_connection_id ON accounts(connection_id) WHERE connection_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_accounts_type_name ON accounts(type, name);
CREATE INDEX IF NOT EXISTS idx_categories_group_sort ON categories(group_id, sort_order, name);
CREATE INDEX IF NOT EXISTS idx_securities_ticker ON securities(ticker) WHERE ticker IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_securities_name ON securities(name);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
ANALYZE;

-- +goose Down
DROP INDEX IF EXISTS idx_sessions_user_id;
DROP INDEX IF EXISTS idx_securities_name;
DROP INDEX IF EXISTS idx_securities_ticker;
DROP INDEX IF EXISTS idx_categories_group_sort;
DROP INDEX IF EXISTS idx_accounts_type_name;
DROP INDEX IF EXISTS idx_accounts_connection_id;
DROP INDEX IF EXISTS idx_investment_txns_subtype_date;
DROP INDEX IF EXISTS idx_investment_txns_date;
DROP INDEX IF EXISTS idx_transaction_splits_category;
DROP INDEX IF EXISTS idx_transaction_tags_tag_txn;
DROP INDEX IF EXISTS idx_transactions_recurring_rule;
DROP INDEX IF EXISTS idx_transactions_pending_ext;
DROP INDEX IF EXISTS idx_transactions_uncategorized;
DROP INDEX IF EXISTS idx_transactions_account_status_date;
DROP INDEX IF EXISTS idx_transactions_status_date;
