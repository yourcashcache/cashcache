package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

// --- Budgets ---

func (s *Store) ListBudgetPeriodsUpTo(ctx context.Context, maxMonth string) ([]domain.BudgetPeriod, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, category_id, month, budgeted_cents, rollover_override_cents, notes
		FROM budget_periods
		WHERE month <= ?
		ORDER BY month ASC`, maxMonth)
	if err != nil {
		return nil, fmt.Errorf("list budget periods: %w", err)
	}
	defer rows.Close()

	out := make([]domain.BudgetPeriod, 0)
	for rows.Next() {
		var p domain.BudgetPeriod
		if err := rows.Scan(&p.ID, &p.CategoryID, &p.Month, &p.BudgetedCents, &p.RolloverOverrideCents, &p.Notes); err != nil {
			return nil, fmt.Errorf("scan budget period: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) UpsertBudgetPeriod(ctx context.Context, p *domain.BudgetPeriod) error {
	if p.ID == "" {
		p.ID = domain.NewID()
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO budget_periods (id, category_id, month, budgeted_cents, rollover_override_cents, notes)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(category_id, month) DO UPDATE SET
			budgeted_cents = excluded.budgeted_cents,
			rollover_override_cents = excluded.rollover_override_cents,
			notes = excluded.notes`,
		p.ID, p.CategoryID, p.Month, p.BudgetedCents, p.RolloverOverrideCents, p.Notes,
	)
	if err != nil {
		return fmt.Errorf("upsert budget period: %w", err)
	}
	return nil
}

// MonthlyCategorySpendUpTo returns split-aware monthly spend (expense) and actual income by month and category_id.
// Refunds (positive amounts on type='expense') naturally reduce net expense spending.
func (s *Store) MonthlyCategorySpendUpTo(ctx context.Context, minMonth, maxMonth string) (map[string]map[string]int64, int64, error) {
	result := make(map[string]map[string]int64)
	add := func(month, catID string, cents int64) {
		if result[month] == nil {
			result[month] = make(map[string]int64)
		}
		result[month][catID] += cents
	}

	minDate := minMonth + "-01"
	maxDate := maxMonth + "-31"

	// 1. Non-split transactions
	rows, err := s.queryRead(ctx, `
		SELECT substr(t.date, 1, 7) AS month,
		       t.category_id,
		       SUM(CASE WHEN t.type = 'income' THEN t.amount_cents ELSE -t.amount_cents END) AS net_cents
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.date >= ?
		  AND t.date <= ?
		  AND t.status != 'removed'
		  AND t.is_excluded_from_budget = ?
		  AND a.include_in_budget = ?
		  AND t.type IN ('expense', 'income')
		  AND t.category_id IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM transaction_splits s WHERE s.transaction_id = t.id)
		GROUP BY month, t.category_id`, minDate, maxDate, s.boolArg(false), s.boolArg(true))
	if err != nil {
		return nil, 0, fmt.Errorf("query non-split monthly spend: %w", err)
	}
	if err := func() error {
		defer rows.Close()
		for rows.Next() {
			var m, catID string
			var net int64
			if err := rows.Scan(&m, &catID, &net); err != nil {
				return err
			}
			add(m, catID, net)
		}
		return rows.Err()
	}(); err != nil {
		return nil, 0, err
	}

	// 2. Split rows (use split category & split amount instead of parent)
	sRows, err := s.queryRead(ctx, `
		SELECT substr(t.date, 1, 7) AS month,
		       s.category_id,
		       SUM(CASE WHEN t.type = 'income' THEN s.amount_cents ELSE -s.amount_cents END) AS net_cents
		FROM transaction_splits s
		JOIN transactions t ON t.id = s.transaction_id
		JOIN accounts a ON a.id = t.account_id
		WHERE t.date >= ?
		  AND t.date <= ?
		  AND t.status != 'removed'
		  AND t.is_excluded_from_budget = ?
		  AND a.include_in_budget = ?
		  AND t.type IN ('expense', 'income')
		  AND s.category_id IS NOT NULL
		GROUP BY month, s.category_id`, minDate, maxDate, s.boolArg(false), s.boolArg(true))
	if err != nil {
		return nil, 0, fmt.Errorf("query split monthly spend: %w", err)
	}
	if err := func() error {
		defer sRows.Close()
		for sRows.Next() {
			var m, catID string
			var net int64
			if err := sRows.Scan(&m, &catID, &net); err != nil {
				return err
			}
			add(m, catID, net)
		}
		return sRows.Err()
	}(); err != nil {
		return nil, 0, err
	}

	// 3. Uncategorized expense spending in targetMonth
	var uncat int64
	targetStart := maxMonth + "-01"
	targetEnd := maxMonth + "-31"
	err = s.queryRowRead(ctx, `
		SELECT COALESCE(SUM(-t.amount_cents), 0)
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.date >= ?
		  AND t.date <= ?
		  AND t.status != 'removed'
		  AND t.is_excluded_from_budget = ?
		  AND a.include_in_budget = ?
		  AND t.type = 'expense'
		  AND t.category_id IS NULL
		  AND NOT EXISTS (SELECT 1 FROM transaction_splits s WHERE s.transaction_id = t.id)`,
		targetStart, targetEnd, s.boolArg(false), s.boolArg(true),
	).Scan(&uncat)
	if err != nil {
		return nil, 0, fmt.Errorf("query uncategorized spend: %w", err)
	}

	return result, uncat, nil
}

// --- Splits ---

func (s *Store) ReplaceTransactionSplits(ctx context.Context, txnID string, splits []domain.TransactionSplit) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace splits tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var parentAmt int64
	if err := s.txQueryRow(ctx, tx, `SELECT amount_cents FROM transactions WHERE id = ?`, txnID).Scan(&parentAmt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return fmt.Errorf("lookup parent txn: %w", err)
	}

	if len(splits) > 0 {
		var sum int64
		for _, sp := range splits {
			sum += sp.AmountCents
		}
		if sum != parentAmt {
			return fmt.Errorf("split amounts sum (%d) must equal transaction amount (%d)", sum, parentAmt)
		}
	}

	if _, err := s.txExec(ctx, tx, `DELETE FROM transaction_splits WHERE transaction_id = ?`, txnID); err != nil {
		return fmt.Errorf("delete old splits: %w", err)
	}

	for _, sp := range splits {
		id := sp.ID
		if id == "" {
			id = domain.NewID()
		}
		var catPtr *string
		if sp.CategoryID != nil && *sp.CategoryID != "" {
			catPtr = sp.CategoryID
		}
		if _, err := s.txExec(ctx, tx, `
			INSERT INTO transaction_splits (id, transaction_id, category_id, amount_cents, notes)
			VALUES (?, ?, ?, ?, ?)`,
			id, txnID, catPtr, sp.AmountCents, sp.Notes,
		); err != nil {
			return fmt.Errorf("insert split: %w", err)
		}
	}

	now := domain.NowUTC()
	if _, err := s.txExec(ctx, tx,
		`UPDATE transactions SET user_modified_at = ?, updated_at = ? WHERE id = ?`,
		now, now, txnID,
	); err != nil {
		return fmt.Errorf("mark parent txn modified: %w", err)
	}

	return tx.Commit()
}

// --- Tags ---

func (s *Store) ListTags(ctx context.Context) ([]domain.Tag, error) {
	rows, err := s.queryRead(ctx, `SELECT id, name, color FROM tags ORDER BY name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Tag, 0)
	for rows.Next() {
		var t domain.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateTag(ctx context.Context, tag *domain.Tag) error {
	if tag.ID == "" {
		tag.ID = domain.NewID()
	}
	if tag.Color == "" {
		tag.Color = "#64748b"
	}
	tag.Name = strings.TrimSpace(tag.Name)
	_, err := s.execWrite(ctx, `INSERT INTO tags (id, name, color) VALUES (?, ?, ?)`, tag.ID, tag.Name, tag.Color)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create tag: %w", err)
	}
	return nil
}

func (s *Store) DeleteTag(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM tags WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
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

func (s *Store) ReplaceTransactionTags(ctx context.Context, txnID string, tagIDs []string) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace tags tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := s.txExec(ctx, tx, `DELETE FROM transaction_tags WHERE transaction_id = ?`, txnID); err != nil {
		return fmt.Errorf("clear txn tags: %w", err)
	}
	for _, tid := range tagIDs {
		if tid == "" {
			continue
		}
		if _, err := s.txExec(ctx, tx, s.insertIgnoreSuffix(`INSERT OR IGNORE INTO transaction_tags (transaction_id, tag_id) VALUES (?, ?)`), txnID, tid); err != nil {
			return fmt.Errorf("attach txn tag: %w", err)
		}
	}
	return tx.Commit()
}

// hydrateTransactions batch-loads splits and tags for a slice of transactions (no N+1).
func (s *Store) hydrateTransactions(ctx context.Context, txns []domain.Transaction) error {
	if len(txns) == 0 {
		return nil
	}
	idxByID := make(map[string]int, len(txns))
	placeholders := make([]string, len(txns))
	args := make([]any, len(txns))
	for i := range txns {
		idxByID[txns[i].ID] = i
		placeholders[i] = "?"
		args[i] = txns[i].ID
	}
	inClause := strings.Join(placeholders, ",")

	// Splits
	sRows, err := s.queryRead(ctx, `
		SELECT s.id, s.transaction_id, s.category_id, c.name, s.amount_cents, s.notes
		FROM transaction_splits s
		LEFT JOIN categories c ON c.id = s.category_id
		WHERE s.transaction_id IN (`+inClause+`)
		ORDER BY s.id ASC`, args...)
	if err != nil {
		return fmt.Errorf("hydrate splits: %w", err)
	}
	if err := func() error {
		defer sRows.Close()
		for sRows.Next() {
			var sp domain.TransactionSplit
			if err := sRows.Scan(&sp.ID, &sp.TransactionID, &sp.CategoryID, &sp.CategoryName, &sp.AmountCents, &sp.Notes); err != nil {
				return err
			}
			if idx, ok := idxByID[sp.TransactionID]; ok {
				txns[idx].Splits = append(txns[idx].Splits, sp)
			}
		}
		return sRows.Err()
	}(); err != nil {
		return err
	}

	// Tags
	tRows, err := s.queryRead(ctx, `
		SELECT tt.transaction_id, tg.id, tg.name, tg.color
		FROM transaction_tags tt
		JOIN tags tg ON tg.id = tt.tag_id
		WHERE tt.transaction_id IN (`+inClause+`)
		ORDER BY tg.name ASC`, args...)
	if err != nil {
		return fmt.Errorf("hydrate tags: %w", err)
	}
	if err := func() error {
		defer tRows.Close()
		for tRows.Next() {
			var txnID string
			var tg domain.Tag
			if err := tRows.Scan(&txnID, &tg.ID, &tg.Name, &tg.Color); err != nil {
				return err
			}
			if idx, ok := idxByID[txnID]; ok {
				txns[idx].Tags = append(txns[idx].Tags, tg)
			}
		}
		return tRows.Err()
	}(); err != nil {
		return err
	}
	return nil
}

// --- Rules ---

func (s *Store) ListRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, name, priority, conditions_json, actions_json, is_enabled, created_at, updated_at
		FROM rules
		ORDER BY priority ASC, created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Rule, 0)
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("scan rule: %w", err)
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Store) GetRule(ctx context.Context, id string) (*domain.Rule, error) {
	row := s.queryRowRead(ctx, `
		SELECT id, name, priority, conditions_json, actions_json, is_enabled, created_at, updated_at
		FROM rules WHERE id = ?`, id)
	r, err := scanRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get rule: %w", err)
	}
	return r, nil
}

func (s *Store) CreateRule(ctx context.Context, rule *domain.Rule) error {
	now := domain.NowUTC()
	if rule.ID == "" {
		rule.ID = domain.NewID()
	}
	if rule.Priority == 0 {
		rule.Priority = 100
	}
	rule.CreatedAt = now
	rule.UpdatedAt = now

	condJSON, err := json.Marshal(rule.Conditions)
	if err != nil {
		return fmt.Errorf("marshal rule conditions: %w", err)
	}
	actJSON, err := json.Marshal(rule.Actions)
	if err != nil {
		return fmt.Errorf("marshal rule actions: %w", err)
	}

	_, err = s.execWrite(ctx, `
		INSERT INTO rules (id, name, priority, conditions_json, actions_json, is_enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rule.ID, rule.Name, rule.Priority, string(condJSON), string(actJSON),
		s.boolArg(rule.IsEnabled), rule.CreatedAt, rule.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create rule: %w", err)
	}
	return nil
}

func (s *Store) UpdateRule(ctx context.Context, rule *domain.Rule) error {
	rule.UpdatedAt = domain.NowUTC()
	condJSON, err := json.Marshal(rule.Conditions)
	if err != nil {
		return fmt.Errorf("marshal rule conditions: %w", err)
	}
	actJSON, err := json.Marshal(rule.Actions)
	if err != nil {
		return fmt.Errorf("marshal rule actions: %w", err)
	}

	res, err := s.execWrite(ctx, `
		UPDATE rules SET name = ?, priority = ?, conditions_json = ?, actions_json = ?, is_enabled = ?, updated_at = ?
		WHERE id = ?`,
		rule.Name, rule.Priority, string(condJSON), string(actJSON), s.boolArg(rule.IsEnabled), rule.UpdatedAt, rule.ID,
	)
	if err != nil {
		return fmt.Errorf("update rule: %w", err)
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

func (s *Store) DeleteRule(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM rules WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete rule: %w", err)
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

func (s *Store) ApplyRuleActionsToTransaction(ctx context.Context, txnID string, actions domain.RuleActions, overwriteUserEdits bool) (bool, error) {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var userMod sql.NullString
	if err := s.txQueryRow(ctx, tx, `SELECT user_modified_at FROM transactions WHERE id = ?`, txnID).Scan(&userMod); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, store.ErrNotFound
		}
		return false, err
	}
	if !overwriteUserEdits && userMod.Valid {
		return false, nil
	}

	sets := []string{"updated_at = ?"}
	args := []any{domain.NowUTC()}
	if actions.SetDisplayName != nil && strings.TrimSpace(*actions.SetDisplayName) != "" {
		sets = append(sets, "display_name = ?")
		args = append(args, strings.TrimSpace(*actions.SetDisplayName))
	}
	if actions.SetCategoryID != nil && *actions.SetCategoryID != "" {
		sets = append(sets, "category_id = ?")
		args = append(args, *actions.SetCategoryID)
	}
	if actions.SetType != nil && domain.IsValidTransactionType(*actions.SetType) {
		sets = append(sets, "type = ?")
		args = append(args, *actions.SetType)
	}
	if actions.SetExcludedFromBudget != nil {
		sets = append(sets, "is_excluded_from_budget = ?")
		args = append(args, s.boolArg(*actions.SetExcludedFromBudget))
	}
	args = append(args, txnID)
	if len(sets) > 1 {
		if _, err := s.txExec(ctx, tx, `UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			return false, fmt.Errorf("apply rule updates: %w", err)
		}
	}

	for _, tid := range actions.AddTagIDs {
		if tid == "" {
			continue
		}
		_, _ = s.txExec(ctx, tx, s.insertIgnoreSuffix(`INSERT OR IGNORE INTO transaction_tags (transaction_id, tag_id) VALUES (?, ?)`), txnID, tid)
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func scanRule(row scanner) (*domain.Rule, error) {
	var r domain.Rule
	var condStr, actStr string
	var enabled scanBool
	var createdAt, updatedAt scanTime
	if err := row.Scan(&r.ID, &r.Name, &r.Priority, &condStr, &actStr, &enabled, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(condStr), &r.Conditions)
	_ = json.Unmarshal([]byte(actStr), &r.Actions)
	r.IsEnabled = enabled.Val
	r.CreatedAt = createdAt.Val
	r.UpdatedAt = updatedAt.Val
	return &r, nil
}
