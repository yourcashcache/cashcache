package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"money/internal/domain"
	"money/internal/providers"
	"money/internal/store"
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

// UpsertSyncedAccount creates or updates an account linked to connectionID and records today's balance snapshot.
// Never overwrites user customizations (custom_name, include_in_net_worth, include_in_budget, is_hidden).
func (s *Store) UpsertSyncedAccount(ctx context.Context, connectionID string, pa providers.ProviderAccount) (string, bool, error) {
	now := domain.NowUTC()
	snapDate := pa.BalanceDate
	if snapDate == "" {
		snapDate = domain.TodayISO()
	}
	curr := strings.ToUpper(pa.Currency)
	if curr == "" {
		curr = "USD"
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return "", false, fmt.Errorf("begin upsert synced account tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingID string
	err = s.txQueryRow(ctx, tx,
		`SELECT id FROM accounts WHERE connection_id = ? AND external_id = ?`,
		connectionID, pa.ExternalID,
	).Scan(&existingID)

	created := false
	accID := existingID
	if errors.Is(err, sql.ErrNoRows) {
		// Check for a previously disconnected account matching (type, subtype, name[, mask]) to avoid duplicates on re-link.
		var orphanID string
		var oErr error
		if pa.Mask != nil && strings.TrimSpace(*pa.Mask) != "" {
			oErr = s.txQueryRow(ctx, tx, `
				SELECT id FROM accounts
				WHERE connection_id IS NULL AND type = ? AND subtype = ? AND LOWER(name) = LOWER(?) AND mask = ?
				LIMIT 1`,
				pa.Type, pa.Subtype, pa.Name, strings.TrimSpace(*pa.Mask),
			).Scan(&orphanID)
		} else {
			oErr = s.txQueryRow(ctx, tx, `
				SELECT id FROM accounts
				WHERE connection_id IS NULL AND type = ? AND subtype = ? AND LOWER(name) = LOWER(?)
				LIMIT 1`,
				pa.Type, pa.Subtype, pa.Name,
			).Scan(&orphanID)
		}
		if oErr == nil && orphanID != "" {
			accID = orphanID
			_, err = s.txExec(ctx, tx, `
				UPDATE accounts
				SET connection_id = ?, external_id = ?, name = ?, mask = COALESCE(?, mask),
				    institution_name = COALESCE(NULLIF(?, ''), institution_name),
				    institution_domain = COALESCE(NULLIF(?, ''), institution_domain),
				    current_balance_cents = ?, available_balance_cents = ?,
				    currency = ?, updated_at = ?
				WHERE id = ?`,
				connectionID, pa.ExternalID, pa.Name, pa.Mask, pa.InstitutionName, pa.InstitutionDomain,
				pa.CurrentBalanceCents, pa.AvailableBalanceCents, curr, now, accID,
			)
			if err != nil {
				return "", false, fmt.Errorf("reattach synced account: %w", err)
			}
		} else {
			created = true
			accID = domain.NewID()
			incBudget := pa.Type == "depository" || pa.Type == "credit"
			var instNamePtr, instDomPtr *string
			if v := strings.TrimSpace(pa.InstitutionName); v != "" {
				instNamePtr = &v
			}
			if v := strings.TrimSpace(pa.InstitutionDomain); v != "" {
				instDomPtr = &v
			}
			_, err = s.txExec(ctx, tx, `
				INSERT INTO accounts (
					id, connection_id, external_id, name, mask, type, subtype, currency,
					institution_name, institution_domain,
					current_balance_cents, available_balance_cents,
					include_in_net_worth, include_in_budget, is_hidden, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				accID, connectionID, pa.ExternalID, pa.Name, pa.Mask, pa.Type, pa.Subtype, curr,
				instNamePtr, instDomPtr,
				pa.CurrentBalanceCents, pa.AvailableBalanceCents, s.boolArg(true), s.boolArg(incBudget), s.boolArg(false), now, now,
			)
			if err != nil {
				return "", false, fmt.Errorf("insert synced account: %w", err)
			}
		}
	} else if err != nil {
		return "", false, fmt.Errorf("lookup synced account: %w", err)
	} else {
		_, err = s.txExec(ctx, tx, `
			UPDATE accounts
			SET name = ?, mask = COALESCE(?, mask),
			    institution_name = COALESCE(NULLIF(?, ''), institution_name),
			    institution_domain = COALESCE(NULLIF(?, ''), institution_domain),
			    current_balance_cents = ?, available_balance_cents = ?,
			    currency = ?, updated_at = ?
			WHERE id = ?`,
			pa.Name, pa.Mask, pa.InstitutionName, pa.InstitutionDomain,
			pa.CurrentBalanceCents, pa.AvailableBalanceCents, curr, now, accID,
		)
		if err != nil {
			return "", false, fmt.Errorf("update synced account: %w", err)
		}
	}

	_, err = s.txExec(ctx, tx, `
		INSERT INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
		VALUES (?, ?, ?, ?, 'sync', ?)
		ON CONFLICT(account_id, snapshot_date) DO UPDATE SET
			balance_cents = excluded.balance_cents,
			source = 'sync'`,
		domain.NewID(), accID, snapDate, pa.CurrentBalanceCents, now,
	)
	if err != nil {
		return "", false, fmt.Errorf("upsert synced balance snapshot: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return accID, created, nil
}

// UpsertSyncedTransaction reconciles an incoming provider transaction non-destructively,
// promoting matching pending transactions to posted while preserving user edits.
func (s *Store) UpsertSyncedTransaction(ctx context.Context, accountID string, pt providers.ProviderTransaction) (string, string, error) {
	now := domain.NowUTC()
	status := "posted"
	if pt.Pending {
		status = "pending"
	}
	curr := strings.ToUpper(pt.Currency)
	if curr == "" {
		curr = "USD"
	}
	display := pt.OriginalDescription
	if pt.MerchantName != nil && strings.TrimSpace(*pt.MerchantName) != "" {
		display = strings.TrimSpace(*pt.MerchantName)
	}
	txnType := "expense"
	if pt.CategoryHint == "Credit Card Payment" || pt.CategoryHint == "Account Transfer" {
		txnType = "transfer"
	} else if pt.AmountCents > 0 {
		txnType = "income"
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return "", "", fmt.Errorf("begin upsert synced txn tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Check 1: existing transaction with same (account_id, external_id)
	var existingID, existingStatus, existingDesc string
	var existingAmt int64
	var userMod sql.NullString
	err = s.txQueryRow(ctx, tx, `
		SELECT id, status, amount_cents, original_description, user_modified_at
		FROM transactions
		WHERE account_id = ? AND external_id = ?`,
		accountID, pt.ExternalID,
	).Scan(&existingID, &existingStatus, &existingAmt, &existingDesc, &userMod)

	if err == nil {
		if existingStatus == status && existingAmt == pt.AmountCents && existingDesc == pt.OriginalDescription {
			if !userMod.Valid && pt.DefaultCategoryID != nil {
				if txnType == "transfer" {
					_, _ = s.txExec(ctx, tx, `UPDATE transactions SET category_id = ?, type = 'transfer' WHERE id = ? AND category_id IS NULL`, pt.DefaultCategoryID, existingID)
				} else {
					_, _ = s.txExec(ctx, tx, `UPDATE transactions SET category_id = ? WHERE id = ? AND category_id IS NULL`, pt.DefaultCategoryID, existingID)
				}
			}
			return "unchanged", existingID, tx.Commit()
		}
		if userMod.Valid {
			_, err = s.txExec(ctx, tx, `
				UPDATE transactions
				SET date = ?, authorized_date = COALESCE(?, authorized_date),
				    amount_cents = ?, merchant_name = COALESCE(?, merchant_name),
				    original_description = ?, status = ?, raw_json = ?, updated_at = ?
				WHERE id = ?`,
				pt.Date, pt.AuthorizedDate, pt.AmountCents, pt.MerchantName,
				pt.OriginalDescription, status, pt.RawJSON, now, existingID,
			)
		} else {
			_, err = s.txExec(ctx, tx, `
				UPDATE transactions
				SET date = ?, authorized_date = COALESCE(?, authorized_date),
				    amount_cents = ?, merchant_name = COALESCE(?, merchant_name),
				    original_description = ?, display_name = ?, status = ?,
				    category_id = COALESCE(category_id, ?),
				    raw_json = ?, updated_at = ?
				WHERE id = ?`,
				pt.Date, pt.AuthorizedDate, pt.AmountCents, pt.MerchantName,
				pt.OriginalDescription, display, status, pt.DefaultCategoryID, pt.RawJSON, now, existingID,
			)
		}
		if err != nil {
			return "", "", fmt.Errorf("update synced txn: %w", err)
		}
		return "updated", existingID, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("lookup synced txn: %w", err)
	}

	// Check 2a: Plaid explicit pending_transaction_id promotion
	if pt.PendingExternalID != "" {
		var pendingID string
		err = s.txQueryRow(ctx, tx, `
			SELECT id FROM transactions WHERE account_id = ? AND external_id = ?`,
			accountID, pt.PendingExternalID,
		).Scan(&pendingID)
		if err == nil {
			if err := s.promotePendingRow(ctx, tx, pendingID, pt, display, status, now); err != nil {
				return "", "", err
			}
			return "updated", pendingID, tx.Commit()
		}
	}

	// Check 2b: Fuzzy pending -> posted promotion (SimpleFIN / providers without pending_transaction_id)
	if !pt.Pending {
		if parsedDate, pErr := time.Parse("2006-01-02", pt.Date); pErr == nil {
			minDate := parsedDate.AddDate(0, 0, -5).Format("2006-01-02")
			maxDate := parsedDate.AddDate(0, 0, 5).Format("2006-01-02")
			var pendingID string
			err = s.txQueryRow(ctx, tx, `
				SELECT id FROM transactions
				WHERE account_id = ? AND status = 'pending' AND amount_cents = ?
				  AND date >= ? AND date <= ?
				ORDER BY ` + s.dateDiffExpr("date") + ` ASC
				LIMIT 1`,
				accountID, pt.AmountCents, minDate, maxDate, pt.Date,
			).Scan(&pendingID)
			if err == nil {
				if err := s.promotePendingRow(ctx, tx, pendingID, pt, display, status, now); err != nil {
					return "", "", err
				}
				return "updated", pendingID, tx.Commit()
			}
		}
	}

	// Check 3: Insert new synced transaction
	newID := domain.NewID()
	var pendingExtPtr *string
	if pt.PendingExternalID != "" {
		p := pt.PendingExternalID
		pendingExtPtr = &p
	}
	_, err = s.txExec(ctx, tx, `
		INSERT INTO transactions (
			id, account_id, external_id, pending_external_id, date, authorized_date,
			amount_cents, currency, merchant_name, original_description, display_name,
			category_id, status, type, is_excluded_from_budget, is_manual, raw_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newID, accountID, pt.ExternalID, pendingExtPtr, pt.Date, pt.AuthorizedDate,
		pt.AmountCents, curr, pt.MerchantName, pt.OriginalDescription, display,
		pt.DefaultCategoryID, status, txnType, s.boolArg(false), s.boolArg(false), pt.RawJSON, now, now,
	)
	if err != nil {
		return "", "", fmt.Errorf("insert synced txn: %w", err)
	}
	return "added", newID, tx.Commit()
}

func (s *Store) promotePendingRow(ctx context.Context, tx *sql.Tx, rowID string, pt providers.ProviderTransaction, display, status, now string) error {
	var pendingExtPtr *string
	if pt.PendingExternalID != "" {
		p := pt.PendingExternalID
		pendingExtPtr = &p
	}
	// Preserves category_id, notes, is_excluded_from_budget, and user display_name if user_modified_at is set.
	_, err := s.txExec(ctx, tx, `
		UPDATE transactions
		SET external_id = ?,
		    pending_external_id = COALESCE(?, pending_external_id),
		    date = ?,
		    authorized_date = COALESCE(?, authorized_date),
		    amount_cents = ?,
		    merchant_name = COALESCE(?, merchant_name),
		    original_description = ?,
		    display_name = CASE WHEN user_modified_at IS NULL THEN ? ELSE display_name END,
		    status = ?,
		    raw_json = ?,
		    updated_at = ?
		WHERE id = ?`,
		pt.ExternalID, pendingExtPtr, pt.Date, pt.AuthorizedDate,
		pt.AmountCents, pt.MerchantName, pt.OriginalDescription, display,
		status, pt.RawJSON, now, rowID,
	)
	if err != nil {
		return fmt.Errorf("promote pending txn: %w", err)
	}
	return nil
}

func (s *Store) MarkTransactionRemoved(ctx context.Context, accountID, externalID string) (bool, error) {
	now := domain.NowUTC()
	var res sql.Result
	var err error
	if accountID != "" {
		res, err = s.execWrite(ctx, `
			UPDATE transactions SET status = 'removed', updated_at = ?
			WHERE account_id = ? AND external_id = ? AND status != 'removed'`,
			now, accountID, externalID,
		)
	} else {
		res, err = s.execWrite(ctx, `
			UPDATE transactions SET status = 'removed', updated_at = ?
			WHERE external_id = ? AND status != 'removed'`,
			now, externalID,
		)
	}
	if err != nil {
		return false, fmt.Errorf("mark txn removed: %w", err)
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

func (s *Store) UpsertSecurity(ctx context.Context, ps providers.ProviderSecurity) (string, error) {
	curr := strings.ToUpper(ps.Currency)
	if curr == "" {
		curr = "USD"
	}
	secType := ps.SecurityType
	if secType == "" {
		secType = "other"
	}

	var existingID string
	var err error = sql.ErrNoRows
	if ps.CUSIP != nil && *ps.CUSIP != "" {
		err = s.queryRowRead(ctx, `SELECT id FROM securities WHERE cusip = ? LIMIT 1`, *ps.CUSIP).Scan(&existingID)
	}
	if errors.Is(err, sql.ErrNoRows) && ps.ISIN != nil && *ps.ISIN != "" {
		err = s.queryRowRead(ctx, `SELECT id FROM securities WHERE isin = ? LIMIT 1`, *ps.ISIN).Scan(&existingID)
	}
	if errors.Is(err, sql.ErrNoRows) && ps.Ticker != nil && *ps.Ticker != "" {
		err = s.queryRowRead(ctx, `SELECT id FROM securities WHERE UPPER(ticker) = UPPER(?) LIMIT 1`, *ps.Ticker).Scan(&existingID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = s.queryRowRead(ctx, `SELECT id FROM securities WHERE name = ? LIMIT 1`, ps.Name).Scan(&existingID)
	}

	assetClass := "unclassified"
	if domain.IsValidAssetClass(ps.AssetClassHint) {
		assetClass = ps.AssetClassHint
	}

	if err == nil {
		if assetClass != "unclassified" {
			_, uErr := s.execWrite(ctx, `
				UPDATE securities
				SET latest_price_micros = COALESCE(?, latest_price_micros),
				    price_as_of = COALESCE(?, price_as_of),
				    asset_class = CASE WHEN asset_class = 'unclassified' THEN ? ELSE asset_class END
				WHERE id = ?`,
				ps.LatestPriceMicros, ps.PriceAsOf, assetClass, existingID,
			)
			return existingID, uErr
		}
		_, uErr := s.execWrite(ctx, `
			UPDATE securities
			SET latest_price_micros = COALESCE(?, latest_price_micros),
			    price_as_of = COALESCE(?, price_as_of)
			WHERE id = ?`,
			ps.LatestPriceMicros, ps.PriceAsOf, existingID,
		)
		return existingID, uErr
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("lookup security: %w", err)
	}

	id := domain.NewID()
	_, err = s.execWrite(ctx, `
		INSERT INTO securities (
			id, ticker, name, cusip, isin, security_type, asset_class, currency, latest_price_micros, price_as_of
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, ps.Ticker, ps.Name, ps.CUSIP, ps.ISIN, secType, assetClass, curr, ps.LatestPriceMicros, ps.PriceAsOf,
	)
	if err != nil {
		return "", fmt.Errorf("insert security: %w", err)
	}
	return id, nil
}

func (s *Store) UpsertHoldingSnapshot(ctx context.Context, accountID, securityID, snapshotDate string, ph providers.ProviderHolding) error {
	if snapshotDate == "" {
		snapshotDate = domain.TodayISO()
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO holdings_snapshots (
			id, account_id, security_id, snapshot_date, quantity_micros, price_micros, market_value_cents, cost_basis_cents, source
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'provider')
		ON CONFLICT(account_id, security_id, snapshot_date) DO UPDATE SET
			quantity_micros = excluded.quantity_micros,
			price_micros = excluded.price_micros,
			market_value_cents = excluded.market_value_cents,
			cost_basis_cents = COALESCE(excluded.cost_basis_cents, holdings_snapshots.cost_basis_cents)`,
		domain.NewID(), accountID, securityID, snapshotDate,
		ph.QuantityMicros, ph.PriceMicros, ph.MarketValueCents, ph.CostBasisCents,
	)
	if err != nil {
		return fmt.Errorf("upsert holding snapshot: %w", err)
	}
	return nil
}

func (s *Store) UpsertInvestmentTransaction(ctx context.Context, accountID string, securityID *string, pit providers.ProviderInvestmentTxn) error {
	curr := strings.ToUpper(pit.Currency)
	if curr == "" {
		curr = "USD"
	}
	_, err := s.execWrite(ctx, s.insertIgnoreSuffix(`
		INSERT OR IGNORE INTO investment_transactions (
			id, account_id, security_id, external_id, date, subtype,
			quantity_micros, price_micros, fees_cents, amount_cents, currency,
			description, raw_json, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		domain.NewID(), accountID, securityID, pit.ExternalID, pit.Date, pit.Subtype,
		pit.QuantityMicros, pit.PriceMicros, pit.FeesCents, pit.AmountCents, curr,
		pit.Description, pit.RawJSON, domain.NowUTC(),
	)
	if err != nil {
		return fmt.Errorf("upsert investment txn: %w", err)
	}
	return nil
}

// LinkTransfers finds opposite-sign transactions of equal amount across distinct owned accounts
// within ±3 days and links them as transfers so they don't distort spending/income metrics.
func (s *Store) LinkTransfers(ctx context.Context) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -45).Format("2006-01-02")
	rows, err := s.queryRead(ctx, `
		SELECT id, account_id, date, amount_cents
		FROM transactions
		WHERE status != 'removed'
		  AND transfer_pair_id IS NULL
		  AND user_modified_at IS NULL
		  AND amount_cents != 0
		  AND date >= ?
		ORDER BY date ASC, id ASC`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("query transfer candidates: %w", err)
	}
	defer rows.Close()

	type cand struct {
		id      string
		accID   string
		date    time.Time
		amount  int64
		matched bool
	}
	cands := make([]cand, 0)
	for rows.Next() {
		var c cand
		var dateStr string
		if err := rows.Scan(&c.id, &c.accID, &dateStr, &c.amount); err != nil {
			return 0, err
		}
		d, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			continue
		}
		c.date = d
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	now := domain.NowUTC()
	pairs := 0
	for i := range cands {
		if cands[i].matched {
			continue
		}
		for j := i + 1; j < len(cands); j++ {
			if cands[j].matched {
				continue
			}
			if cands[i].accID == cands[j].accID {
				continue
			}
			if cands[i].amount != -cands[j].amount {
				continue
			}
			diffDays := cands[j].date.Sub(cands[i].date).Hours() / 24
			if diffDays < 0 {
				diffDays = -diffDays
			}
			if diffDays > 3 {
				continue
			}
			cands[i].matched = true
			cands[j].matched = true
			_, err1 := s.execWrite(ctx,
				`UPDATE transactions SET transfer_pair_id = ?, type = 'transfer', updated_at = ? WHERE id = ?`,
				cands[j].id, now, cands[i].id,
			)
			_, err2 := s.execWrite(ctx,
				`UPDATE transactions SET transfer_pair_id = ?, type = 'transfer', updated_at = ? WHERE id = ?`,
				cands[i].id, now, cands[j].id,
			)
			if err1 == nil && err2 == nil {
				pairs++
			}
			break
		}
	}
	return pairs, nil
}

// ReconcileRecurringMatches matches newly synced transactions against active non-auto-post recurring rules.
func (s *Store) ReconcileRecurringMatches(ctx context.Context, today string, nextDateFn func(domain.RecurringRule, string) (string, error)) (int, error) {
	todayTime, err := time.Parse("2006-01-02", today)
	if err != nil {
		todayTime = time.Now().UTC()
	}
	minDue := todayTime.AddDate(0, 0, -14).Format("2006-01-02")
	maxDue := todayTime.AddDate(0, 0, 7).Format("2006-01-02")

	rules, err := s.ListRecurringRules(ctx)
	if err != nil {
		return 0, err
	}

	matched := 0
	for _, rule := range rules {
		if !rule.IsActive || rule.AutoPost {
			continue
		}
		if rule.NextDueDate < minDue || rule.NextDueDate > maxDue {
			continue
		}
		dueTime, err := time.Parse("2006-01-02", rule.NextDueDate)
		if err != nil {
			continue
		}
		windowStart := dueTime.AddDate(0, 0, -5).Format("2006-01-02")
		windowEnd := dueTime.AddDate(0, 0, 5).Format("2006-01-02")
		tol := rule.MatchAmountToleranceCents
		if tol < 0 {
			tol = -tol
		}
		pattern := strings.ToLower(strings.TrimSpace(rule.Name))
		if rule.MatchMerchantPattern != nil && strings.TrimSpace(*rule.MatchMerchantPattern) != "" {
			pattern = strings.ToLower(strings.TrimSpace(*rule.MatchMerchantPattern))
		}

		rows, err := s.queryRead(ctx, `
			SELECT id, amount_cents, original_description, COALESCE(merchant_name, ''), display_name
			FROM transactions
			WHERE account_id = ?
			  AND status = 'posted'
			  AND recurring_rule_id IS NULL
			  AND date >= ? AND date <= ?
			ORDER BY ` + s.dateDiffExpr("date") + ` ASC`,
			rule.AccountID, windowStart, windowEnd, rule.NextDueDate,
		)
		if err != nil {
			continue
		}
		var matchTxnID string
		for rows.Next() {
			var tid, origDesc, merch, disp string
			var amt int64
			if err := rows.Scan(&tid, &amt, &origDesc, &merch, &disp); err != nil {
				continue
			}
			diff := amt - rule.AmountCents
			if diff < 0 {
				diff = -diff
			}
			if diff > tol {
				continue
			}
			hay := strings.ToLower(origDesc + " " + merch + " " + disp)
			if pattern == "" || strings.Contains(hay, pattern) {
				matchTxnID = tid
				break
			}
		}
		rows.Close()

		if matchTxnID == "" {
			continue
		}

		now := domain.NowUTC()
		if _, err := s.execWrite(ctx,
			`UPDATE transactions SET recurring_rule_id = ?, updated_at = ? WHERE id = ?`,
			rule.ID, now, matchTxnID,
		); err != nil {
			continue
		}
		occ := &domain.RecurringOccurrence{
			RuleID:              rule.ID,
			DueDate:             rule.NextDueDate,
			ExpectedAmountCents: rule.AmountCents,
			Status:              "matched",
			TransactionID:       &matchTxnID,
		}
		if err := s.UpsertRecurringOccurrence(ctx, occ); err != nil {
			continue
		}
		if nextDateFn != nil {
			if nextDue, err := nextDateFn(rule, rule.NextDueDate); err == nil && nextDue != "" {
				rule.NextDueDate = nextDue
				_ = s.UpdateRecurringRule(ctx, &rule)
			}
		}
		matched++
	}
	return matched, nil
}
