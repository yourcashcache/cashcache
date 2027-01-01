package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const transactionSelectFrom = `
		SELECT t.id, t.account_id, a.name, t.external_id, t.pending_external_id,
		       t.date, t.authorized_date, t.amount_cents, t.currency,
		       t.merchant_name, t.original_description, t.display_name,
		       t.category_id, c.name, c.color, t.recurring_rule_id, t.status, t.type, t.transfer_pair_id,
		       t.notes, t.is_excluded_from_budget, t.is_manual, t.user_modified_at, t.reviewed_at,
		       t.raw_json, t.created_at, t.updated_at
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		LEFT JOIN categories c ON c.id = t.category_id`

func (s *Store) ListTransactions(ctx context.Context, filter domain.TransactionFilter) ([]domain.Transaction, int, error) {
	where := []string{"t.status != 'removed'"}
	args := make([]any, 0)

	if filter.AccountID != "" {
		where = append(where, "t.account_id = ?")
		args = append(args, filter.AccountID)
	}
	if filter.CategoryID == "uncategorized" {
		where = append(where, "t.category_id IS NULL")
	} else if filter.CategoryID != "" {
		where = append(where, "t.category_id = ?")
		args = append(args, filter.CategoryID)
	}
	if filter.TagID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM transaction_tags tt WHERE tt.transaction_id = t.id AND tt.tag_id = ?)")
		args = append(args, filter.TagID)
	}
	if filter.Type != "" {
		where = append(where, "t.type = ?")
		args = append(args, filter.Type)
	}
	if filter.Status == "pending" || filter.Status == "posted" {
		where = append(where, "t.status = ?")
		args = append(args, filter.Status)
	}
	if filter.UnreviewedOnly {
		where = append(where, "t.reviewed_at IS NULL")
	}
	if filter.StartDate != "" {
		where = append(where, "t.date >= ?")
		args = append(args, filter.StartDate)
	}
	if filter.EndDate != "" {
		where = append(where, "t.date <= ?")
		args = append(args, filter.EndDate)
	}
	if filter.MinAmountCents != nil {
		where = append(where, "ABS(t.amount_cents) >= ?")
		args = append(args, *filter.MinAmountCents)
	}
	if filter.MaxAmountCents != nil {
		where = append(where, "ABS(t.amount_cents) <= ?")
		args = append(args, *filter.MaxAmountCents)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		pattern := "%" + escaped + "%"
		op := "LIKE"
		if s.dialect == DialectPostgres {
			op = "ILIKE"
		}
		where = append(where, "(t.display_name "+op+" ? ESCAPE '\\' OR t.original_description "+op+" ? ESCAPE '\\' OR COALESCE(t.merchant_name, '') "+op+" ? ESCAPE '\\' OR COALESCE(t.notes, '') "+op+" ? ESCAPE '\\')")
		args = append(args, pattern, pattern, pattern, pattern)
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	countQuery := "SELECT COUNT(*) FROM transactions t WHERE " + whereSQL
	if err := s.queryRowRead(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count transactions: %w", err)
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	orderBy := "t.date DESC, t.created_at DESC"
	switch filter.SortBy {
	case "date_asc":
		orderBy = "t.date ASC, t.created_at ASC"
	case "amount_desc":
		orderBy = "t.amount_cents DESC, t.date DESC"
	case "amount_asc":
		orderBy = "t.amount_cents ASC, t.date DESC"
	}

	query := transactionSelectFrom + `
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT ? OFFSET ?`

	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.queryRead(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	txns := make([]domain.Transaction, 0)
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan transaction: %w", err)
		}
		txns = append(txns, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.hydrateTransactions(ctx, txns); err != nil {
		return nil, 0, err
	}
	return txns, total, nil
}

func (s *Store) GetTransaction(ctx context.Context, id string) (*domain.Transaction, error) {
	row := s.queryRowRead(ctx, transactionSelectFrom+`
		WHERE t.id = ?`, id)
	t, err := scanTransaction(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get transaction: %w", err)
	}
	slice := []domain.Transaction{*t}
	if err := s.hydrateTransactions(ctx, slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

func (s *Store) CreateTransaction(ctx context.Context, txn *domain.Transaction) error {
	now := domain.NowUTC()
	if txn.ID == "" {
		txn.ID = domain.NewID()
	}
	if txn.Currency == "" {
		txn.Currency = "USD"
	}
	if txn.Status == "" {
		txn.Status = "posted"
	}
	if txn.Type == "" {
		if txn.AmountCents > 0 {
			txn.Type = "income"
		} else {
			txn.Type = "expense"
		}
	}
	if txn.DisplayName == "" {
		txn.DisplayName = txn.OriginalDescription
	}
	txn.CreatedAt = now
	txn.UpdatedAt = now

	_, err := s.execWrite(ctx, `
		INSERT INTO transactions (
			id, account_id, external_id, pending_external_id, date, authorized_date,
			amount_cents, currency, merchant_name, original_description, display_name,
			category_id, recurring_rule_id, status, type, transfer_pair_id, notes, is_excluded_from_budget,
			is_manual, user_modified_at, raw_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		txn.ID, txn.AccountID, txn.ExternalID, txn.PendingExternalID, txn.Date, txn.AuthorizedDate,
		txn.AmountCents, txn.Currency, txn.MerchantName, txn.OriginalDescription, txn.DisplayName,
		txn.CategoryID, txn.RecurringRuleID, txn.Status, txn.Type, txn.TransferPairID, txn.Notes,
		s.boolArg(txn.IsExcludedFromBudget), s.boolArg(txn.IsManual), txn.UserModifiedAt,
		txn.RawJSON, txn.CreatedAt, txn.UpdatedAt,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create transaction: %w", err)
	}
	return nil
}

func (s *Store) UpdateTransaction(ctx context.Context, txn *domain.Transaction) error {
	now := domain.NowUTC()
	txn.UpdatedAt = now
	txn.UserModifiedAt = &now

	res, err := s.execWrite(ctx, `
		UPDATE transactions SET
			date = ?, amount_cents = ?, display_name = ?, merchant_name = ?,
			category_id = ?, recurring_rule_id = ?, type = ?, notes = ?, is_excluded_from_budget = ?,
			status = ?, user_modified_at = ?, updated_at = ?
		WHERE id = ?`,
		txn.Date, txn.AmountCents, txn.DisplayName, txn.MerchantName,
		txn.CategoryID, txn.RecurringRuleID, txn.Type, txn.Notes, s.boolArg(txn.IsExcludedFromBudget),
		txn.Status, txn.UserModifiedAt, txn.UpdatedAt, txn.ID,
	)
	if err != nil {
		return fmt.Errorf("update transaction: %w", err)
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

func (s *Store) DeleteTransaction(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM transactions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete transaction: %w", err)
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

func (s *Store) BulkInsertIdempotent(ctx context.Context, txns []domain.Transaction) (int, int, error) {
	if len(txns) == 0 {
		return 0, 0, nil
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("begin bulk insert tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := s.txPrepare(ctx, tx, s.insertIgnoreSuffix(`
		INSERT OR IGNORE INTO transactions (
			id, account_id, external_id, date, amount_cents, currency,
			merchant_name, original_description, display_name, category_id,
			status, type, notes, is_excluded_from_budget, is_manual, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`))
	if err != nil {
		return 0, 0, fmt.Errorf("prepare bulk insert: %w", err)
	}
	defer stmt.Close()

	now := domain.NowUTC()
	imported := 0
	skipped := 0
	for i := range txns {
		t := txns[i]
		if t.ID == "" {
			t.ID = domain.NewID()
		}
		if t.Currency == "" {
			t.Currency = "USD"
		}
		if t.Status == "" {
			t.Status = "posted"
		}
		if t.Type == "" {
			if t.AmountCents > 0 {
				t.Type = "income"
			} else {
				t.Type = "expense"
			}
		}
		if t.DisplayName == "" {
			t.DisplayName = t.OriginalDescription
		}
		res, err := stmt.ExecContext(ctx,
			t.ID, t.AccountID, t.ExternalID, t.Date, t.AmountCents, t.Currency,
			t.MerchantName, t.OriginalDescription, t.DisplayName, t.CategoryID,
			t.Status, t.Type, t.Notes, s.boolArg(t.IsExcludedFromBudget), s.boolArg(t.IsManual),
			now, now,
		)
		if err != nil {
			return 0, 0, fmt.Errorf("insert csv row %d: %w", i, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, 0, err
		}
		if affected > 0 {
			imported++
		} else {
			skipped++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("commit bulk insert: %w", err)
	}
	return imported, skipped, nil
}

func (s *Store) MarkTransactionsReviewed(ctx context.Context, ids []string, reviewed bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	now := domain.NowUTC()
	var val any
	if reviewed {
		val = now
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+2)
	args = append(args, val, now)
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	res, err := s.execWrite(ctx,
		`UPDATE transactions SET reviewed_at = ?, updated_at = ? WHERE id IN (`+strings.Join(placeholders, ",")+`)`,
		args...,
	)
	if err != nil {
		return 0, fmt.Errorf("mark transactions reviewed: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// SetTransactionsRecurringRule links or unlinks the given transaction IDs to a recurring rule.
func (s *Store) SetTransactionsRecurringRule(ctx context.Context, ruleID *string, txnIDs []string) (int, error) {
	if len(txnIDs) == 0 {
		return 0, nil
	}
	now := domain.NowUTC()
	var val any
	if ruleID != nil && *ruleID != "" {
		val = *ruleID
	}
	placeholders := make([]string, len(txnIDs))
	args := make([]any, 0, len(txnIDs)+2)
	args = append(args, val, now)
	for i, id := range txnIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	res, err := s.execWrite(ctx,
		`UPDATE transactions SET recurring_rule_id = ?, updated_at = ? WHERE id IN (`+strings.Join(placeholders, ",")+`)`,
		args...,
	)
	if err != nil {
		return 0, fmt.Errorf("set transactions recurring rule: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) CountUncategorizedTransactions(ctx context.Context) (int, error) {
	var count int
	err := s.queryRowRead(ctx, `
		SELECT COUNT(*) FROM transactions
		WHERE status != 'removed' AND category_id IS NULL AND type IN ('expense', 'income')`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count uncategorized: %w", err)
	}
	return count, nil
}

func (s *Store) MonthlyCashFlow(ctx context.Context, month string) (int64, int64, error) {
	startDate := month + "-01"
	endDate := month + "-31"
	var income, expense int64
	err := s.queryRowRead(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN t.type = 'income' AND t.amount_cents > 0 THEN t.amount_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN t.type = 'expense' THEN -t.amount_cents ELSE 0 END), 0)
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.date >= ?
		  AND t.date <= ?
		  AND t.status != 'removed'
		  AND t.is_excluded_from_budget = ?
		  AND a.include_in_budget = ?`,
		startDate, endDate, s.boolArg(false), s.boolArg(true),
	).Scan(&income, &expense)
	if err != nil {
		return 0, 0, fmt.Errorf("monthly cash flow: %w", err)
	}
	return income, expense, nil
}

func scanTransaction(row scanner) (*domain.Transaction, error) {
	var t domain.Transaction
	var excluded, isManual scanBool
	var userMod, reviewedAt scanNullTime
	var createdAt, updatedAt scanTime
	err := row.Scan(
		&t.ID, &t.AccountID, &t.AccountName, &t.ExternalID, &t.PendingExternalID,
		&t.Date, &t.AuthorizedDate, &t.AmountCents, &t.Currency,
		&t.MerchantName, &t.OriginalDescription, &t.DisplayName,
		&t.CategoryID, &t.CategoryName, &t.CategoryColor, &t.RecurringRuleID, &t.Status, &t.Type, &t.TransferPairID,
		&t.Notes, &excluded, &isManual, &userMod, &reviewedAt,
		&t.RawJSON, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	t.IsExcludedFromBudget = excluded.Val
	t.IsManual = isManual.Val
	t.UserModifiedAt = userMod.Val
	t.ReviewedAt = reviewedAt.Val
	t.CreatedAt = createdAt.Val
	t.UpdatedAt = updatedAt.Val
	return &t, nil
}
