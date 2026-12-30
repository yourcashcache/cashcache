package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/providers"
)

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
				ORDER BY `+s.dateDiffExpr("date")+` ASC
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
