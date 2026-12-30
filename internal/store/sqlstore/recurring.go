package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const recurringRuleSelect = `
	SELECT r.id, r.account_id, a.name, r.transfer_account_id, ta.name,
	       r.category_id, c.name, r.name, r.amount_cents, r.type, r.frequency,
	       r.interval_count, r.day_of_month, r.second_day_of_month,
	       r.start_date, r.end_date, r.next_due_date, r.auto_post,
	       r.match_merchant_pattern, r.match_amount_tolerance_cents,
	       r.is_active, r.notes, r.created_at, r.updated_at
	FROM recurring_rules r
	JOIN accounts a ON a.id = r.account_id
	LEFT JOIN accounts ta ON ta.id = r.transfer_account_id
	LEFT JOIN categories c ON c.id = r.category_id`

func (s *Store) ListRecurringRules(ctx context.Context) ([]domain.RecurringRule, error) {
	rows, err := s.queryRead(ctx, recurringRuleSelect+` ORDER BY r.is_active DESC, r.next_due_date ASC, r.name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list recurring rules: %w", err)
	}
	defer rows.Close()

	rules := make([]domain.RecurringRule, 0)
	for rows.Next() {
		r, err := scanRecurringRule(rows)
		if err != nil {
			return nil, fmt.Errorf("scan recurring rule: %w", err)
		}
		rules = append(rules, *r)
	}
	return rules, rows.Err()
}

func (s *Store) GetRecurringRule(ctx context.Context, id string) (*domain.RecurringRule, error) {
	row := s.queryRowRead(ctx, recurringRuleSelect+` WHERE r.id = ?`, id)
	r, err := scanRecurringRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get recurring rule: %w", err)
	}
	return r, nil
}

func (s *Store) CreateRecurringRule(ctx context.Context, rule *domain.RecurringRule) error {
	now := domain.NowUTC()
	if rule.ID == "" {
		rule.ID = domain.NewID()
	}
	if rule.IntervalCount <= 0 {
		rule.IntervalCount = 1
	}
	if rule.NextDueDate == "" {
		rule.NextDueDate = rule.StartDate
	}
	if rule.Type == "" {
		if rule.TransferAccountID != nil && *rule.TransferAccountID != "" {
			rule.Type = "transfer"
		} else if rule.AmountCents > 0 {
			rule.Type = "income"
		} else {
			rule.Type = "expense"
		}
	}
	rule.CreatedAt = now
	rule.UpdatedAt = now

	_, err := s.execWrite(ctx, `
		INSERT INTO recurring_rules (
			id, account_id, transfer_account_id, category_id, name, amount_cents, type,
			frequency, interval_count, day_of_month, second_day_of_month,
			start_date, end_date, next_due_date, auto_post,
			match_merchant_pattern, match_amount_tolerance_cents, is_active, notes,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rule.ID, rule.AccountID, rule.TransferAccountID, rule.CategoryID, rule.Name,
		rule.AmountCents, rule.Type, rule.Frequency, rule.IntervalCount,
		rule.DayOfMonth, rule.SecondDayOfMonth, rule.StartDate, rule.EndDate,
		rule.NextDueDate, s.boolArg(rule.AutoPost), rule.MatchMerchantPattern,
		rule.MatchAmountToleranceCents, s.boolArg(rule.IsActive), rule.Notes,
		rule.CreatedAt, rule.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create recurring rule: %w", err)
	}
	return nil
}

func (s *Store) UpdateRecurringRule(ctx context.Context, rule *domain.RecurringRule) error {
	rule.UpdatedAt = domain.NowUTC()
	if rule.IntervalCount <= 0 {
		rule.IntervalCount = 1
	}
	res, err := s.execWrite(ctx, `
		UPDATE recurring_rules SET
			account_id = ?, transfer_account_id = ?, category_id = ?, name = ?,
			amount_cents = ?, type = ?, frequency = ?, interval_count = ?,
			day_of_month = ?, second_day_of_month = ?, start_date = ?, end_date = ?,
			next_due_date = ?, auto_post = ?, match_merchant_pattern = ?,
			match_amount_tolerance_cents = ?, is_active = ?, notes = ?, updated_at = ?
		WHERE id = ?`,
		rule.AccountID, rule.TransferAccountID, rule.CategoryID, rule.Name,
		rule.AmountCents, rule.Type, rule.Frequency, rule.IntervalCount,
		rule.DayOfMonth, rule.SecondDayOfMonth, rule.StartDate, rule.EndDate,
		rule.NextDueDate, s.boolArg(rule.AutoPost), rule.MatchMerchantPattern,
		rule.MatchAmountToleranceCents, s.boolArg(rule.IsActive), rule.Notes,
		rule.UpdatedAt, rule.ID,
	)
	if err != nil {
		return fmt.Errorf("update recurring rule: %w", err)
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

func (s *Store) DeleteRecurringRule(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM recurring_rules WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete recurring rule: %w", err)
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

func (s *Store) ListRecurringOccurrences(ctx context.Context, fromDate, toDate string) ([]domain.RecurringOccurrence, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, rule_id, due_date, expected_amount_cents, status, transaction_id, created_at, updated_at
		FROM recurring_occurrences
		WHERE due_date >= ? AND due_date <= ?
		ORDER BY due_date ASC`, fromDate, toDate)
	if err != nil {
		return nil, fmt.Errorf("list recurring occurrences: %w", err)
	}
	defer rows.Close()

	out := make([]domain.RecurringOccurrence, 0)
	for rows.Next() {
		var o domain.RecurringOccurrence
		if err := rows.Scan(
			&o.ID, &o.RuleID, &o.DueDate, &o.ExpectedAmountCents,
			&o.Status, &o.TransactionID, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan recurring occurrence: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) UpsertRecurringOccurrence(ctx context.Context, occ *domain.RecurringOccurrence) error {
	now := domain.NowUTC()
	if occ.ID == "" {
		occ.ID = domain.NewID()
	}
	if occ.CreatedAt == "" {
		occ.CreatedAt = now
	}
	occ.UpdatedAt = now
	_, err := s.execWrite(ctx, `
		INSERT INTO recurring_occurrences (
			id, rule_id, due_date, expected_amount_cents, status, transaction_id, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(rule_id, due_date) DO UPDATE SET
			expected_amount_cents = excluded.expected_amount_cents,
			status = excluded.status,
			transaction_id = excluded.transaction_id,
			updated_at = excluded.updated_at`,
		occ.ID, occ.RuleID, occ.DueDate, occ.ExpectedAmountCents,
		occ.Status, occ.TransactionID, occ.CreatedAt, occ.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert recurring occurrence: %w", err)
	}
	return nil
}

// PostRecurringOccurrence atomically posts a recurring rule occurrence, updates manual account
// balance(s) and daily balance snapshots, records the occurrence as posted, and advances next_due_date.
func (s *Store) PostRecurringOccurrence(ctx context.Context, rule *domain.RecurringRule, dueDate string, nextDueDate string) (*domain.Transaction, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin post recurring tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Idempotency guard: if already posted/matched/skipped, skip creating duplicates.
	var existingStatus string
	err = s.txQueryRow(ctx, tx, `
		SELECT status FROM recurring_occurrences WHERE rule_id = ? AND due_date = ?`,
		rule.ID, dueDate,
	).Scan(&existingStatus)
	if err == nil && (existingStatus == "posted" || existingStatus == "matched" || existingStatus == "skipped") {
		if nextDueDate != "" && nextDueDate > rule.NextDueDate {
			_, _ = s.txExec(ctx, tx, `UPDATE recurring_rules SET next_due_date = ?, updated_at = ? WHERE id = ?`,
				nextDueDate, domain.NowUTC(), rule.ID)
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("check recurring occurrence: %w", err)
	}

	now := domain.NowUTC()
	today := domain.TodayISO()
	primaryID := domain.NewID()
	extID := fmt.Sprintf("rec:%s:%s", rule.ID, dueDate)

	var transferPairID *string
	isTransfer := rule.TransferAccountID != nil && *rule.TransferAccountID != ""
	var pairedID string
	if isTransfer {
		pairedID = domain.NewID()
		transferPairID = &pairedID
	}

	var currency string
	var connID sql.NullString
	var currentBal int64
	if err := s.txQueryRow(ctx, tx, `SELECT currency, connection_id, current_balance_cents FROM accounts WHERE id = ?`, rule.AccountID).
		Scan(&currency, &connID, &currentBal); err != nil {
		return nil, fmt.Errorf("lookup recurring source account: %w", err)
	}

	txnType := rule.Type
	if isTransfer {
		txnType = "transfer"
	}

	_, err = s.txExec(ctx, tx, `
		INSERT INTO transactions (
			id, account_id, external_id, date, amount_cents, currency,
			original_description, display_name, category_id, recurring_rule_id,
			status, type, transfer_pair_id, notes, is_excluded_from_budget,
			is_manual, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'posted', ?, ?, ?, ?, ?, ?, ?)`,
		primaryID, rule.AccountID, extID, dueDate, rule.AmountCents, currency,
		rule.Name, rule.Name, rule.CategoryID, rule.ID,
		txnType, transferPairID, rule.Notes, s.boolArg(false), s.boolArg(true), now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("insert recurring transaction: %w", err)
	}

	// Update balance & snapshot for manual (non-provider) accounts.
	if !connID.Valid {
		newBal := currentBal + rule.AmountCents
		if _, err := s.txExec(ctx, tx, `UPDATE accounts SET current_balance_cents = ?, updated_at = ? WHERE id = ?`,
			newBal, now, rule.AccountID); err != nil {
			return nil, fmt.Errorf("update manual account balance: %w", err)
		}
		if _, err := s.txExec(ctx, tx, `
			INSERT INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
			VALUES (?, ?, ?, ?, 'manual', ?)
			ON CONFLICT(account_id, snapshot_date) DO UPDATE SET balance_cents = excluded.balance_cents`,
			domain.NewID(), rule.AccountID, today, newBal, now,
		); err != nil {
			return nil, fmt.Errorf("upsert manual balance snapshot: %w", err)
		}
	}

	// Create opposite-sign leg for transfers.
	if isTransfer {
		targetID := *rule.TransferAccountID
		var tCurr string
		var tConnID sql.NullString
		var tBal int64
		if err := s.txQueryRow(ctx, tx, `SELECT currency, connection_id, current_balance_cents FROM accounts WHERE id = ?`, targetID).
			Scan(&tCurr, &tConnID, &tBal); err == nil {
			tExtID := fmt.Sprintf("rec:%s:%s:to", rule.ID, dueDate)
			if _, err := s.txExec(ctx, tx, `
				INSERT INTO transactions (
					id, account_id, external_id, date, amount_cents, currency,
					original_description, display_name, category_id, recurring_rule_id,
					status, type, transfer_pair_id, notes, is_excluded_from_budget,
					is_manual, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'posted', 'transfer', ?, ?, ?, ?, ?, ?)`,
				pairedID, targetID, tExtID, dueDate, -rule.AmountCents, tCurr,
				rule.Name, rule.Name, rule.CategoryID, rule.ID,
				primaryID, rule.Notes, s.boolArg(false), s.boolArg(true), now, now,
			); err != nil {
				return nil, fmt.Errorf("insert paired transfer transaction: %w", err)
			}
			if !tConnID.Valid {
				newTBal := tBal - rule.AmountCents
				if _, err := s.txExec(ctx, tx, `UPDATE accounts SET current_balance_cents = ?, updated_at = ? WHERE id = ?`,
					newTBal, now, targetID); err != nil {
					return nil, fmt.Errorf("update transfer target balance: %w", err)
				}
				if _, err := s.txExec(ctx, tx, `
					INSERT INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
					VALUES (?, ?, ?, ?, 'manual', ?)
					ON CONFLICT(account_id, snapshot_date) DO UPDATE SET balance_cents = excluded.balance_cents`,
					domain.NewID(), targetID, today, newTBal, now,
				); err != nil {
					return nil, fmt.Errorf("upsert transfer target snapshot: %w", err)
				}
			}
		}
	}

	if _, err := s.txExec(ctx, tx, `
		INSERT INTO recurring_occurrences (
			id, rule_id, due_date, expected_amount_cents, status, transaction_id, created_at, updated_at
		) VALUES (?, ?, ?, ?, 'posted', ?, ?, ?)
		ON CONFLICT(rule_id, due_date) DO UPDATE SET
			status = 'posted',
			transaction_id = excluded.transaction_id,
			updated_at = excluded.updated_at`,
		domain.NewID(), rule.ID, dueDate, rule.AmountCents, primaryID, now, now,
	); err != nil {
		return nil, fmt.Errorf("record posted recurring occurrence: %w", err)
	}

	if nextDueDate != "" && dueDate >= rule.NextDueDate {
		if _, err := s.txExec(ctx, tx, `
			UPDATE recurring_rules SET next_due_date = ?, updated_at = ? WHERE id = ?`,
			nextDueDate, now, rule.ID,
		); err != nil {
			return nil, fmt.Errorf("advance recurring next_due_date: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit post recurring tx: %w", err)
	}

	return &domain.Transaction{
		ID:                  primaryID,
		AccountID:           rule.AccountID,
		ExternalID:          &extID,
		Date:                dueDate,
		AmountCents:         rule.AmountCents,
		Currency:            currency,
		OriginalDescription: rule.Name,
		DisplayName:         rule.Name,
		CategoryID:          rule.CategoryID,
		RecurringRuleID:     &rule.ID,
		Status:              "posted",
		Type:                txnType,
		TransferPairID:      transferPairID,
		Notes:               rule.Notes,
		IsManual:            true,
		CreatedAt:           now,
		UpdatedAt:           now,
	}, nil
}

func scanRecurringRule(row scanner) (*domain.RecurringRule, error) {
	var r domain.RecurringRule
	var autoPost, isActive scanBool
	var createdAt, updatedAt scanTime
	err := row.Scan(
		&r.ID, &r.AccountID, &r.AccountName, &r.TransferAccountID, &r.TransferAccountName,
		&r.CategoryID, &r.CategoryName, &r.Name, &r.AmountCents, &r.Type, &r.Frequency,
		&r.IntervalCount, &r.DayOfMonth, &r.SecondDayOfMonth,
		&r.StartDate, &r.EndDate, &r.NextDueDate, &autoPost,
		&r.MatchMerchantPattern, &r.MatchAmountToleranceCents,
		&isActive, &r.Notes, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	r.AutoPost = autoPost.Val
	r.IsActive = isActive.Val
	r.CreatedAt = createdAt.Val
	r.UpdatedAt = updatedAt.Val
	return &r, nil
}
