package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"money/internal/domain"
	"money/internal/store"
)

func (s *Store) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.queryRead(ctx, `
		SELECT a.id, a.connection_id, c.provider,
		       COALESCE(NULLIF(a.institution_name, ''), c.institution_name),
		       COALESCE(NULLIF(a.institution_domain, ''), c.institution_domain),
		       COALESCE(NULLIF(a.icon_key, ''), c.icon_key),
		       COALESCE(NULLIF(a.brand_color, ''), c.brand_color),
		       a.external_id, a.name, a.custom_name, a.mask, a.type, a.subtype,
		       a.currency, a.current_balance_cents, a.ownership_pct, a.property_address,
		       a.valuation_provider, a.valuation_low_cents, a.valuation_high_cents, a.last_valuation_at,
		       a.linked_liability_account_id, a.available_balance_cents, a.include_in_net_worth, a.include_in_budget, a.is_hidden,
		       a.created_at, a.updated_at
		FROM accounts a
		LEFT JOIN provider_connections c ON c.id = a.connection_id
		ORDER BY a.type ASC, a.name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]domain.Account, 0)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		accounts = append(accounts, *a)
	}
	return accounts, rows.Err()
}

func (s *Store) GetAccount(ctx context.Context, id string) (*domain.Account, error) {
	row := s.queryRowRead(ctx, `
		SELECT a.id, a.connection_id, c.provider,
		       COALESCE(NULLIF(a.institution_name, ''), c.institution_name),
		       COALESCE(NULLIF(a.institution_domain, ''), c.institution_domain),
		       COALESCE(NULLIF(a.icon_key, ''), c.icon_key),
		       COALESCE(NULLIF(a.brand_color, ''), c.brand_color),
		       a.external_id, a.name, a.custom_name, a.mask, a.type, a.subtype,
		       a.currency, a.current_balance_cents, a.ownership_pct, a.property_address,
		       a.valuation_provider, a.valuation_low_cents, a.valuation_high_cents, a.last_valuation_at,
		       a.linked_liability_account_id, a.available_balance_cents, a.include_in_net_worth, a.include_in_budget, a.is_hidden,
		       a.created_at, a.updated_at
		FROM accounts a
		LEFT JOIN provider_connections c ON c.id = a.connection_id
		WHERE a.id = ?`, id)
	a, err := scanAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	return a, nil
}

func (s *Store) CreateAccount(ctx context.Context, acc *domain.Account) error {
	now := domain.NowUTC()
	if acc.ID == "" {
		acc.ID = domain.NewID()
	}
	if acc.Currency == "" {
		acc.Currency = "USD"
	}
	if acc.Subtype == "" {
		acc.Subtype = "other"
	}
	if acc.CreatedAt == "" {
		acc.CreatedAt = now
	}
	acc.UpdatedAt = now

	acc.OwnershipPct = acc.NormalizedOwnershipPct()
	acc.EffectiveBalanceCents = acc.ApplyOwnership(acc.CurrentBalanceCents)

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create account tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = s.txExec(ctx, tx, `
		INSERT INTO accounts (
			id, connection_id, institution_name, institution_domain, icon_key, brand_color, external_id, name, custom_name, mask, type, subtype,
			currency, current_balance_cents, ownership_pct, property_address,
			valuation_provider, valuation_low_cents, valuation_high_cents, last_valuation_at,
			linked_liability_account_id, available_balance_cents, include_in_net_worth, include_in_budget, is_hidden,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		acc.ID, acc.ConnectionID, acc.InstitutionName, acc.InstitutionDomain, acc.IconKey, acc.BrandColor, acc.ExternalID, acc.Name, acc.CustomName, acc.Mask,
		acc.Type, acc.Subtype, acc.Currency, acc.CurrentBalanceCents, acc.OwnershipPct, acc.PropertyAddress,
		acc.ValuationProvider, acc.ValuationLowCents, acc.ValuationHighCents, acc.LastValuationAt,
		acc.LinkedLiabilityAccountID, acc.AvailableBalanceCents, s.boolArg(acc.IncludeInNetWorth), s.boolArg(acc.IncludeInBudget), s.boolArg(acc.IsHidden),
		acc.CreatedAt, acc.UpdatedAt,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return store.ErrConflict
		}
		return fmt.Errorf("insert account: %w", err)
	}

	_, err = s.txExec(ctx, tx, `
		INSERT INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
		VALUES (?, ?, ?, ?, 'manual', ?)
		ON CONFLICT(account_id, snapshot_date) DO UPDATE SET
			balance_cents = excluded.balance_cents,
			source = excluded.source`,
		domain.NewID(), acc.ID, domain.TodayISO(), acc.CurrentBalanceCents, now,
	)
	if err != nil {
		return fmt.Errorf("insert initial balance snapshot: %w", err)
	}

	return tx.Commit()
}

func (s *Store) UpdateAccount(ctx context.Context, acc *domain.Account) error {
	acc.UpdatedAt = domain.NowUTC()
	acc.OwnershipPct = acc.NormalizedOwnershipPct()
	acc.EffectiveBalanceCents = acc.ApplyOwnership(acc.CurrentBalanceCents)
	res, err := s.execWrite(ctx, `
		UPDATE accounts SET
			name = ?, custom_name = ?, mask = ?, type = ?, subtype = ?, currency = ?,
			institution_name = ?, institution_domain = ?, icon_key = ?, brand_color = ?,
			ownership_pct = ?, property_address = ?, valuation_provider = ?, linked_liability_account_id = ?,
			include_in_net_worth = ?, include_in_budget = ?, is_hidden = ?, updated_at = ?
		WHERE id = ?`,
		acc.Name, acc.CustomName, acc.Mask, acc.Type, acc.Subtype, acc.Currency,
		acc.InstitutionName, acc.InstitutionDomain, acc.IconKey, acc.BrandColor,
		acc.OwnershipPct, acc.PropertyAddress, acc.ValuationProvider, acc.LinkedLiabilityAccountID,
		s.boolArg(acc.IncludeInNetWorth), s.boolArg(acc.IncludeInBudget), s.boolArg(acc.IsHidden),
		acc.UpdatedAt, acc.ID,
	)
	if err != nil {
		return fmt.Errorf("update account: %w", err)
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

func (s *Store) DeleteAccount(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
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

func (s *Store) RecordBalanceSnapshot(ctx context.Context, accountID, snapshotDate string, balanceCents int64, source string) (*domain.BalanceSnapshot, error) {
	if snapshotDate == "" {
		snapshotDate = domain.TodayISO()
	}
	if source == "" {
		source = "manual"
	}
	now := domain.NowUTC()

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin balance snapshot tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := s.txExec(ctx, tx, `
		UPDATE accounts SET current_balance_cents = ?, updated_at = ? WHERE id = ?`,
		balanceCents, now, accountID,
	)
	if err != nil {
		return nil, fmt.Errorf("update account balance: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, store.ErrNotFound
	}

	snapID := domain.NewID()
	_, err = s.txExec(ctx, tx, `
		INSERT INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, snapshot_date) DO UPDATE SET
			balance_cents = excluded.balance_cents,
			source = excluded.source`,
		snapID, accountID, snapshotDate, balanceCents, source, now,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert balance snapshot: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &domain.BalanceSnapshot{
		ID:           snapID,
		AccountID:    accountID,
		SnapshotDate: snapshotDate,
		BalanceCents: balanceCents,
		Source:       source,
		CreatedAt:    now,
	}, nil
}

type unusedStub struct{}

var _ = unusedStub{}

func (s *Store) RecordPropertyValuation(ctx context.Context, accountID, snapshotDate string, valueCents int64, lowCents, highCents *int64, provider, evaluatedAt string) (*domain.Account, error) {
	if snapshotDate == "" {
		snapshotDate = domain.TodayISO()
	}
	if evaluatedAt == "" {
		evaluatedAt = domain.NowUTC()
	}
	now := domain.NowUTC()

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin property valuation tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := s.txExec(ctx, tx, `
		UPDATE accounts
		SET current_balance_cents = ?,
		    valuation_low_cents = ?,
		    valuation_high_cents = ?,
		    valuation_provider = ?,
		    last_valuation_at = ?,
		    updated_at = ?
		WHERE id = ?`,
		valueCents, lowCents, highCents, provider, evaluatedAt, now, accountID,
	)
	if err != nil {
		return nil, fmt.Errorf("update account valuation: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, store.ErrNotFound
	}

	_, err = s.txExec(ctx, tx, `
		INSERT INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
		VALUES (?, ?, ?, ?, 'sync', ?)
		ON CONFLICT(account_id, snapshot_date) DO UPDATE SET
			balance_cents = excluded.balance_cents,
			source = 'sync'`,
		domain.NewID(), accountID, snapshotDate, valueCents, now,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert property valuation snapshot: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetAccount(ctx, accountID)
}

func scanAccount(row scanner) (*domain.Account, error) {
	var a domain.Account
	var lastVal scanNullTime
	var incNW, incBudget, isHidden scanBool
	var createdAt, updatedAt scanTime
	err := row.Scan(
		&a.ID, &a.ConnectionID, &a.Provider, &a.InstitutionName, &a.InstitutionDomain, &a.IconKey, &a.BrandColor, &a.ExternalID, &a.Name, &a.CustomName, &a.Mask,
		&a.Type, &a.Subtype, &a.Currency, &a.CurrentBalanceCents, &a.OwnershipPct, &a.PropertyAddress,
		&a.ValuationProvider, &a.ValuationLowCents, &a.ValuationHighCents, &lastVal,
		&a.LinkedLiabilityAccountID, &a.AvailableBalanceCents, &incNW, &incBudget, &isHidden, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	if a.IconKey != nil && *a.IconKey != "" {
		u := "/api/v1/icons/" + *a.IconKey
		a.IconURL = &u
	}
	a.OwnershipPct = a.NormalizedOwnershipPct()
	a.EffectiveBalanceCents = a.ApplyOwnership(a.CurrentBalanceCents)
	a.LastValuationAt = lastVal.Val
	a.IncludeInNetWorth = incNW.Val
	a.IncludeInBudget = incBudget.Val
	a.IsHidden = isHidden.Val
	a.CreatedAt = createdAt.Val
	a.UpdatedAt = updatedAt.Val
	return &a, nil
}
