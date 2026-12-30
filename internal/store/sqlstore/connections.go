package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Store) ListConnections(ctx context.Context) ([]domain.ProviderConnection, error) {
	rows, err := s.queryRead(ctx, `
		SELECT c.id, c.owner_user_id, c.provider, c.institution_name,
		       c.institution_id, c.institution_domain, c.icon_key, c.brand_color,
		       c.encrypted_credentials,
		       c.status, c.sync_enabled, c.last_error, c.sync_cursor, c.last_synced_at, c.created_at,
		       COUNT(a.id) AS account_count
		FROM provider_connections c
		LEFT JOIN accounts a ON a.connection_id = c.id
		GROUP BY c.id
		ORDER BY c.created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list connections: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ProviderConnection, 0)
	for rows.Next() {
		var c domain.ProviderConnection
		var syncEnabled scanBool
		var lastSynced scanNullTime
		var createdAt scanTime
		if err := rows.Scan(
			&c.ID, &c.OwnerUserID, &c.Provider, &c.InstitutionName,
			&c.InstitutionID, &c.InstitutionDomain, &c.IconKey, &c.BrandColor,
			&c.EncryptedCredentials,
			&c.Status, &syncEnabled, &c.LastError, &c.SyncCursor, &lastSynced, &createdAt, &c.AccountCount,
		); err != nil {
			return nil, fmt.Errorf("scan connection: %w", err)
		}
		if c.IconKey != nil && *c.IconKey != "" {
			u := "/api/v1/icons/" + *c.IconKey
			c.IconURL = &u
		}
		c.SyncEnabled = syncEnabled.Val
		c.LastSyncedAt = lastSynced.Val
		c.CreatedAt = createdAt.Val
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetConnection(ctx context.Context, id string) (*domain.ProviderConnection, error) {
	var c domain.ProviderConnection
	var syncEnabled scanBool
	var lastSynced scanNullTime
	var createdAt scanTime
	err := s.queryRowRead(ctx, `
		SELECT c.id, c.owner_user_id, c.provider, c.institution_name,
		       c.institution_id, c.institution_domain, c.icon_key, c.brand_color,
		       c.encrypted_credentials,
		       c.status, c.sync_enabled, c.last_error, c.sync_cursor, c.last_synced_at, c.created_at,
		       (SELECT COUNT(*) FROM accounts a WHERE a.connection_id = c.id)
		FROM provider_connections c
		WHERE c.id = ?`, id).Scan(
		&c.ID, &c.OwnerUserID, &c.Provider, &c.InstitutionName,
		&c.InstitutionID, &c.InstitutionDomain, &c.IconKey, &c.BrandColor,
		&c.EncryptedCredentials,
		&c.Status, &syncEnabled, &c.LastError, &c.SyncCursor, &lastSynced, &createdAt, &c.AccountCount,
	)
	if c.IconKey != nil && *c.IconKey != "" {
		u := "/api/v1/icons/" + *c.IconKey
		c.IconURL = &u
	}
	c.SyncEnabled = syncEnabled.Val
	c.LastSyncedAt = lastSynced.Val
	c.CreatedAt = createdAt.Val
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get connection: %w", err)
	}
	return &c, nil
}

func (s *Store) CreateConnection(ctx context.Context, conn *domain.ProviderConnection) error {
	if conn.ID == "" {
		conn.ID = domain.NewID()
	}
	if conn.Status == "" {
		conn.Status = "healthy"
	}
	if conn.CreatedAt == "" {
		conn.CreatedAt = domain.NowUTC()
	}
	conn.SyncEnabled = true
	_, err := s.execWrite(ctx, `
		INSERT INTO provider_connections (
			id, owner_user_id, provider, institution_name, encrypted_credentials, status, last_error, sync_cursor, last_synced_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		conn.ID, conn.OwnerUserID, conn.Provider, conn.InstitutionName, conn.EncryptedCredentials,
		conn.Status, conn.LastError, conn.SyncCursor, conn.LastSyncedAt, conn.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create connection: %w", err)
	}
	return nil
}

func (s *Store) UpdateConnectionStatus(ctx context.Context, id, status string, lastError, cursor, lastSyncedAt *string) error {
	res, err := s.execWrite(ctx, `
		UPDATE provider_connections
		SET status = ?,
		    last_error = ?,
		    sync_cursor = COALESCE(?, sync_cursor),
		    last_synced_at = COALESCE(?, last_synced_at)
		WHERE id = ?`,
		status, lastError, cursor, lastSyncedAt, id,
	)
	if err != nil {
		return fmt.Errorf("update connection status: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) SetConnectionSyncEnabled(ctx context.Context, id string, enabled bool) error {
	res, err := s.execWrite(ctx, `UPDATE provider_connections SET sync_enabled = ? WHERE id = ?`, s.boolArg(enabled), id)
	if err != nil {
		return fmt.Errorf("set connection sync enabled: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

// PurgeConnectionData deletes all accounts and cascading history belonging to a connection
// while keeping the connection and its encrypted credentials intact. Optionally clears sync_cursor
// so a future resync replays full available history.
func (s *Store) PurgeConnectionData(ctx context.Context, id string, clearCursor bool) (int, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin purge connection data tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingID string
	err = s.txQueryRow(ctx, tx, `SELECT id FROM provider_connections WHERE id = ?`, id).Scan(&existingID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lookup connection: %w", err)
	}

	if _, err := s.txExec(ctx, tx, `
		UPDATE transactions
		SET transfer_pair_id = NULL
		WHERE transfer_pair_id IN (
			SELECT id FROM transactions
			WHERE account_id IN (SELECT id FROM accounts WHERE connection_id = ?)
		)`, id); err != nil {
		return 0, fmt.Errorf("clear transfer links: %w", err)
	}

	res, err := s.txExec(ctx, tx, `DELETE FROM accounts WHERE connection_id = ?`, id)
	if err != nil {
		return 0, fmt.Errorf("delete linked accounts: %w", err)
	}
	deletedAccounts, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("rows affected for purged accounts: %w", err)
	}

	if clearCursor {
		if _, err := s.txExec(ctx, tx, `UPDATE provider_connections SET sync_cursor = NULL WHERE id = ?`, id); err != nil {
			return 0, fmt.Errorf("clear sync cursor: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit purge connection data tx: %w", err)
	}
	return int(deletedAccounts), nil
}

func (s *Store) DeleteConnection(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM provider_connections WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete connection: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

// DeleteConnectionWithData deletes a connection along with all linked accounts and their
// cascading history (transactions, splits, tags, balance snapshots, holdings, investment
// transactions, recurring rules, occurrences, and sync runs) in a single transaction.
// Any transfer_pair_id links on surviving accounts pointing to deleted transactions are cleared.
func (s *Store) DeleteConnectionWithData(ctx context.Context, id string) (int, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin delete connection with data tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingID string
	err = s.txQueryRow(ctx, tx, `SELECT id FROM provider_connections WHERE id = ?`, id).Scan(&existingID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lookup connection: %w", err)
	}

	if _, err := s.txExec(ctx, tx, `
		UPDATE transactions
		SET transfer_pair_id = NULL
		WHERE transfer_pair_id IN (
			SELECT id FROM transactions
			WHERE account_id IN (SELECT id FROM accounts WHERE connection_id = ?)
		)`, id); err != nil {
		return 0, fmt.Errorf("clear transfer links: %w", err)
	}

	res, err := s.txExec(ctx, tx, `DELETE FROM accounts WHERE connection_id = ?`, id)
	if err != nil {
		return 0, fmt.Errorf("delete linked accounts: %w", err)
	}
	deletedAccounts, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("rows affected for deleted accounts: %w", err)
	}

	if _, err := s.txExec(ctx, tx, `DELETE FROM provider_connections WHERE id = ?`, id); err != nil {
		return 0, fmt.Errorf("delete connection: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit delete connection with data tx: %w", err)
	}
	return int(deletedAccounts), nil
}

func (s *Store) CreateSyncRun(ctx context.Context, run *domain.SyncRun) error {
	if run.ID == "" {
		run.ID = domain.NewID()
	}
	if run.StartedAt == "" {
		run.StartedAt = domain.NowUTC()
	}
	if run.Status == "" {
		run.Status = "running"
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO sync_runs (
			id, connection_id, started_at, finished_at, status, added_count, updated_count, removed_count, error_message
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.ConnectionID, run.StartedAt, run.FinishedAt, run.Status,
		run.AddedCount, run.UpdatedCount, run.RemovedCount, run.ErrorMessage,
	)
	if err != nil {
		return fmt.Errorf("create sync run: %w", err)
	}
	return nil
}

func (s *Store) CompleteSyncRun(ctx context.Context, run *domain.SyncRun) error {
	now := domain.NowUTC()
	if run.FinishedAt == nil {
		run.FinishedAt = &now
	}
	_, err := s.execWrite(ctx, `
		UPDATE sync_runs
		SET finished_at = ?, status = ?, added_count = ?, updated_count = ?, removed_count = ?, error_message = ?
		WHERE id = ?`,
		run.FinishedAt, run.Status, run.AddedCount, run.UpdatedCount, run.RemovedCount, run.ErrorMessage, run.ID,
	)
	if err != nil {
		return fmt.Errorf("complete sync run: %w", err)
	}
	return nil
}

func (s *Store) ListSyncRuns(ctx context.Context, connectionID string, limit int) ([]domain.SyncRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.queryRead(ctx, `
		SELECT id, connection_id, started_at, finished_at, status, added_count, updated_count, removed_count, error_message
		FROM sync_runs
		WHERE connection_id = ?
		ORDER BY started_at DESC
		LIMIT ?`, connectionID, limit)
	if err != nil {
		return nil, fmt.Errorf("list sync runs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SyncRun, 0)
	for rows.Next() {
		var r domain.SyncRun
		var startedAt scanTime
		var finishedAt scanNullTime
		if err := rows.Scan(
			&r.ID, &r.ConnectionID, &startedAt, &finishedAt, &r.Status,
			&r.AddedCount, &r.UpdatedCount, &r.RemovedCount, &r.ErrorMessage,
		); err != nil {
			return nil, fmt.Errorf("scan sync run: %w", err)
		}
		r.StartedAt = startedAt.Val
		r.FinishedAt = finishedAt.Val
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CountUnhealthyConnections(ctx context.Context) (int, error) {
	var count int
	if err := s.queryRowRead(ctx, `SELECT COUNT(*) FROM provider_connections WHERE sync_enabled = ? AND status != 'healthy'`, s.boolArg(true)).Scan(&count); err != nil {
		return 0, fmt.Errorf("count unhealthy connections: %w", err)
	}
	return count, nil
}
