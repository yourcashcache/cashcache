package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"money/internal/domain"
	"money/internal/store"
)

// ListAllBalanceSnapshots returns all balance snapshots ordered chronologically per account.
func (s *Store) ListAllBalanceSnapshots(ctx context.Context) ([]domain.BalanceSnapshot, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, account_id, snapshot_date, balance_cents, source, created_at
		FROM balance_snapshots
		ORDER BY account_id ASC, snapshot_date ASC`)
	if err != nil {
		return nil, fmt.Errorf("list balance snapshots: %w", err)
	}
	defer rows.Close()

	out := make([]domain.BalanceSnapshot, 0)
	for rows.Next() {
		var b domain.BalanceSnapshot
		var createdAt scanTime
		if err := rows.Scan(&b.ID, &b.AccountID, &b.SnapshotDate, &b.BalanceCents, &b.Source, &createdAt); err != nil {
			return nil, fmt.Errorf("scan balance snapshot: %w", err)
		}
		b.CreatedAt = createdAt.Val
		out = append(out, b)
	}
	return out, rows.Err()
}

// BackfillBalanceSnapshots walks backward from each depository/credit account's current balance
// using posted transactions to fill missing daily snapshots (never overwrites sync or manual snapshots).
func (s *Store) BackfillBalanceSnapshots(ctx context.Context, days int) (int, error) {
	if days <= 0 {
		days = 180
	}
	today := domain.TodayISO()
	todayTime, _ := time.Parse("2006-01-02", today)
	startDate := todayTime.AddDate(0, 0, -days).Format("2006-01-02")

	accounts, err := s.ListAccounts(ctx)
	if err != nil {
		return 0, err
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin backfill tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := s.txPrepare(ctx, tx, s.insertIgnoreSuffix(`
		INSERT OR IGNORE INTO balance_snapshots (id, account_id, snapshot_date, balance_cents, source, created_at)
		VALUES (?, ?, ?, ?, 'backfill', ?)`))
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := domain.NowUTC()
	inserted := 0

	for _, acc := range accounts {
		if acc.Type != "depository" && acc.Type != "credit" {
			continue
		}

		// Sum posted transaction flows per day for this account in [startDate, today].
		rows, err := s.queryRead(ctx, `
			SELECT date, SUM(amount_cents)
			FROM transactions
			WHERE account_id = ?
			  AND status = 'posted'
			  AND date >= ?
			  AND date <= ?
			GROUP BY date`, acc.ID, startDate, today)
		if err != nil {
			continue
		}
		flowByDate := make(map[string]int64)
		for rows.Next() {
			var d string
			var sum int64
			if err := rows.Scan(&d, &sum); err == nil {
				flowByDate[d] = sum
			}
		}
		rows.Close()

		running := acc.CurrentBalanceCents
		for d := 0; d <= days; d++ {
			curTime := todayTime.AddDate(0, 0, -d)
			dayISO := curTime.Format("2006-01-02")

			res, err := stmt.ExecContext(ctx, domain.NewID(), acc.ID, dayISO, running, now)
			if err == nil {
				if aff, _ := res.RowsAffected(); aff > 0 {
					inserted++
				}
			}

			// Step backward: prior day balance = today end balance - today's net flow.
			if acc.Type == "credit" {
				// For credit cards stored as positive debt, an expense (-amount) increases balance.
				running += flowByDate[dayISO]
			} else {
				running -= flowByDate[dayISO]
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit backfill: %w", err)
	}
	return inserted, nil
}

// ListLatestHoldings returns the most recent holdings_snapshots per account joined with securities & accounts.
func (s *Store) ListLatestHoldings(ctx context.Context) ([]domain.HoldingView, error) {
	rows, err := s.queryRead(ctx, `
		WITH latest_dates AS (
			SELECT account_id, MAX(snapshot_date) AS max_date
			FROM holdings_snapshots
			GROUP BY account_id
		)
		SELECT h.id, h.account_id, a.name, a.subtype,
		       h.security_id, s.ticker, s.name, s.security_type, s.asset_class,
		       h.snapshot_date, h.quantity_micros, h.price_micros, h.market_value_cents,
		       h.cost_basis_cents, h.source
		FROM holdings_snapshots h
		JOIN latest_dates ld ON ld.account_id = h.account_id AND ld.max_date = h.snapshot_date
		JOIN accounts a ON a.id = h.account_id
		JOIN securities s ON s.id = h.security_id
		ORDER BY h.market_value_cents DESC, s.name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list latest holdings: %w", err)
	}
	defer rows.Close()

	out := make([]domain.HoldingView, 0)
	for rows.Next() {
		var h domain.HoldingView
		if err := rows.Scan(
			&h.ID, &h.AccountID, &h.AccountName, &h.AccountSubtype,
			&h.SecurityID, &h.Ticker, &h.SecurityName, &h.SecurityType, &h.AssetClass,
			&h.SnapshotDate, &h.QuantityMicros, &h.PriceMicros, &h.MarketValueCents,
			&h.CostBasisCents, &h.Source,
		); err != nil {
			return nil, fmt.Errorf("scan holding: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// CreateManualHolding upserts a security and inserts/updates a manual holding snapshot.
func (s *Store) CreateManualHolding(ctx context.Context, h domain.HoldingView) (*domain.HoldingView, error) {
	if h.SnapshotDate == "" {
		h.SnapshotDate = domain.TodayISO()
	}
	if h.SecurityType == "" {
		h.SecurityType = "etf"
	}
	if h.AssetClass == "" {
		h.AssetClass = "unclassified"
	}
	if h.PriceMicros == 0 && h.QuantityMicros > 0 {
		h.PriceMicros = (h.MarketValueCents * 10000000000) / h.QuantityMicros
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Find or create security
	var secID string
	err = sql.ErrNoRows
	if h.Ticker != nil && strings.TrimSpace(*h.Ticker) != "" {
		tUpper := strings.ToUpper(strings.TrimSpace(*h.Ticker))
		h.Ticker = &tUpper
		err = s.txQueryRow(ctx, tx, `SELECT id FROM securities WHERE UPPER(ticker) = ? LIMIT 1`, tUpper).Scan(&secID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = s.txQueryRow(ctx, tx, `SELECT id FROM securities WHERE name = ? LIMIT 1`, h.SecurityName).Scan(&secID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		secID = domain.NewID()
		var pPtr *int64
		if h.PriceMicros > 0 {
			p := h.PriceMicros
			pPtr = &p
		}
		if _, err := s.txExec(ctx, tx, `
			INSERT INTO securities (id, ticker, name, security_type, asset_class, currency, latest_price_micros, price_as_of)
			VALUES (?, ?, ?, ?, ?, 'USD', ?, ?)`,
			secID, h.Ticker, h.SecurityName, h.SecurityType, h.AssetClass, pPtr, h.SnapshotDate,
		); err != nil {
			return nil, fmt.Errorf("insert manual security: %w", err)
		}
	} else if err != nil {
		return nil, err
	} else {
		_, _ = s.txExec(ctx, tx, `
			UPDATE securities SET security_type = ?, asset_class = ?, latest_price_micros = ?, price_as_of = ? WHERE id = ?`,
			h.SecurityType, h.AssetClass, h.PriceMicros, h.SnapshotDate, secID,
		)
	}

	snapID := domain.NewID()
	if _, err := s.txExec(ctx, tx, `
		INSERT INTO holdings_snapshots (
			id, account_id, security_id, snapshot_date, quantity_micros, price_micros, market_value_cents, cost_basis_cents, source
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'manual')
		ON CONFLICT(account_id, security_id, snapshot_date) DO UPDATE SET
			quantity_micros = excluded.quantity_micros,
			price_micros = excluded.price_micros,
			market_value_cents = excluded.market_value_cents,
			cost_basis_cents = excluded.cost_basis_cents,
			source = 'manual'`,
		snapID, h.AccountID, secID, h.SnapshotDate,
		h.QuantityMicros, h.PriceMicros, h.MarketValueCents, h.CostBasisCents,
	); err != nil {
		return nil, fmt.Errorf("upsert manual holding: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	h.ID = snapID
	h.SecurityID = secID
	h.Source = "manual"
	return &h, nil
}

func (s *Store) DeleteHoldingSnapshot(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM holdings_snapshots WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete holding snapshot: %w", err)
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) UpdateSecurityClassification(ctx context.Context, securityID, assetClass, securityType string) error {
	sets := make([]string, 0, 2)
	args := make([]any, 0, 3)
	if assetClass != "" {
		sets = append(sets, "asset_class = ?")
		args = append(args, assetClass)
	}
	if securityType != "" {
		sets = append(sets, "security_type = ?")
		args = append(args, securityType)
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, securityID)
	res, err := s.execWrite(ctx, `UPDATE securities SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return fmt.Errorf("update security classification: %w", err)
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) ListInvestmentTransactions(ctx context.Context, limit int) ([]domain.InvestmentTransactionView, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.queryRead(ctx, `
		SELECT it.id, it.account_id, a.name, it.security_id, s.ticker, s.name,
		       it.date, it.subtype, it.quantity_micros, it.price_micros, it.fees_cents,
		       it.amount_cents, it.currency, it.description
		FROM investment_transactions it
		JOIN accounts a ON a.id = it.account_id
		LEFT JOIN securities s ON s.id = it.security_id
		ORDER BY it.date DESC, it.created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list investment transactions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.InvestmentTransactionView, 0)
	for rows.Next() {
		var v domain.InvestmentTransactionView
		if err := rows.Scan(
			&v.ID, &v.AccountID, &v.AccountName, &v.SecurityID, &v.Ticker, &v.SecurityName,
			&v.Date, &v.Subtype, &v.QuantityMicros, &v.PriceMicros, &v.FeesCents,
			&v.AmountCents, &v.Currency, &v.Description,
		); err != nil {
			return nil, fmt.Errorf("scan investment transaction: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) ListInvestmentTransactionsSince(ctx context.Context, startDate string) ([]domain.InvestmentTransactionView, error) {
	rows, err := s.queryRead(ctx, `
		SELECT it.id, it.account_id, a.name, it.security_id, s.ticker, s.name,
		       it.date, it.subtype, it.quantity_micros, it.price_micros, it.fees_cents,
		       it.amount_cents, it.currency, it.description
		FROM investment_transactions it
		JOIN accounts a ON a.id = it.account_id
		LEFT JOIN securities s ON s.id = it.security_id
		WHERE it.date >= ?
		ORDER BY it.date DESC, it.created_at DESC`, startDate)
	if err != nil {
		return nil, fmt.Errorf("list investment transactions since %s: %w", startDate, err)
	}
	defer rows.Close()

	out := make([]domain.InvestmentTransactionView, 0)
	for rows.Next() {
		var v domain.InvestmentTransactionView
		if err := rows.Scan(
			&v.ID, &v.AccountID, &v.AccountName, &v.SecurityID, &v.Ticker, &v.SecurityName,
			&v.Date, &v.Subtype, &v.QuantityMicros, &v.PriceMicros, &v.FeesCents,
			&v.AmountCents, &v.Currency, &v.Description,
		); err != nil {
			return nil, fmt.Errorf("scan investment transaction: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ListHoldingSnapshots returns daily aggregated holding snapshots for a security/ticker (optionally scoped to account & startDate).
func (s *Store) ListHoldingSnapshots(ctx context.Context, securityID, ticker, accountID, startDate string) ([]domain.HoldingSnapshotPoint, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)

	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	secID := strings.TrimSpace(securityID)
	accID := strings.TrimSpace(accountID)

	if tUpper != "" && accID == "" {
		where = append(where, "UPPER(s.ticker) = ?")
		args = append(args, tUpper)
	} else if secID != "" {
		where = append(where, "h.security_id = ?")
		args = append(args, secID)
	} else if tUpper != "" {
		where = append(where, "UPPER(s.ticker) = ?")
		args = append(args, tUpper)
	} else {
		return []domain.HoldingSnapshotPoint{}, nil
	}

	if accID != "" {
		where = append(where, "h.account_id = ?")
		args = append(args, accID)
	}
	if sd := strings.TrimSpace(startDate); sd != "" {
		where = append(where, "h.snapshot_date >= ?")
		args = append(args, sd)
	}

	query := `
		SELECT h.snapshot_date,
		       SUM(h.quantity_micros),
		       MAX(h.price_micros),
		       SUM(h.market_value_cents),
		       CASE WHEN COUNT(*) = COUNT(h.cost_basis_cents) THEN SUM(h.cost_basis_cents) ELSE NULL END
		FROM holdings_snapshots h
		JOIN securities s ON s.id = h.security_id
		WHERE ` + strings.Join(where, " AND ") + `
		GROUP BY h.snapshot_date
		ORDER BY h.snapshot_date ASC`

	rows, err := s.queryRead(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list holding snapshots: %w", err)
	}
	defer rows.Close()

	out := make([]domain.HoldingSnapshotPoint, 0)
	for rows.Next() {
		var pt domain.HoldingSnapshotPoint
		var cb sql.NullInt64
		if err := rows.Scan(&pt.Date, &pt.QuantityMicros, &pt.PriceMicros, &pt.MarketValueCents, &cb); err != nil {
			return nil, fmt.Errorf("scan holding snapshot: %w", err)
		}
		if pt.QuantityMicros > 0 && pt.MarketValueCents > 0 {
			// Compute value-weighted average price in micros (price * 1e6 = market_value_cents * 1e10 / qty_micros)
			pt.PriceMicros = (pt.MarketValueCents * 10000000000) / pt.QuantityMicros
		}
		if cb.Valid {
			v := cb.Int64
			pt.CostBasisCents = &v
			gain := pt.MarketValueCents - v
			pt.UnrealizedGainCents = &gain
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

// ListFilteredInvestmentTransactions returns investment transactions matching optional date, account, security/ticker, and subtype filters.
func (s *Store) ListFilteredInvestmentTransactions(ctx context.Context, filter domain.InvestmentTxnFilter) ([]domain.InvestmentTransactionView, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 250
	}
	if limit > 1000 {
		limit = 1000
	}

	where := make([]string, 0, 6)
	args := make([]any, 0, 7)
	if sd := strings.TrimSpace(filter.StartDate); sd != "" {
		where = append(where, "it.date >= ?")
		args = append(args, sd)
	}
	if ed := strings.TrimSpace(filter.EndDate); ed != "" {
		where = append(where, "it.date <= ?")
		args = append(args, ed)
	}
	if accID := strings.TrimSpace(filter.AccountID); accID != "" {
		where = append(where, "it.account_id = ?")
		args = append(args, accID)
	}
	if tUpper := strings.ToUpper(strings.TrimSpace(filter.Ticker)); tUpper != "" && strings.TrimSpace(filter.AccountID) == "" {
		where = append(where, "UPPER(s.ticker) = ?")
		args = append(args, tUpper)
	} else if secID := strings.TrimSpace(filter.SecurityID); secID != "" {
		where = append(where, "it.security_id = ?")
		args = append(args, secID)
	} else if tUpper != "" {
		where = append(where, "UPPER(s.ticker) = ?")
		args = append(args, tUpper)
	}
	if sub := strings.ToLower(strings.TrimSpace(filter.Subtype)); sub != "" {
		where = append(where, "it.subtype = ?")
		args = append(args, sub)
	}

	query := `
		SELECT it.id, it.account_id, a.name, it.security_id, s.ticker, s.name,
		       it.date, it.subtype, it.quantity_micros, it.price_micros, it.fees_cents,
		       it.amount_cents, it.currency, it.description
		FROM investment_transactions it
		JOIN accounts a ON a.id = it.account_id
		LEFT JOIN securities s ON s.id = it.security_id`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY it.date DESC, it.created_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.queryRead(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list filtered investment transactions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.InvestmentTransactionView, 0)
	for rows.Next() {
		var v domain.InvestmentTransactionView
		if err := rows.Scan(
			&v.ID, &v.AccountID, &v.AccountName, &v.SecurityID, &v.Ticker, &v.SecurityName,
			&v.Date, &v.Subtype, &v.QuantityMicros, &v.PriceMicros, &v.FeesCents,
			&v.AmountCents, &v.Currency, &v.Description,
		); err != nil {
			return nil, fmt.Errorf("scan filtered investment transaction: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) MonthlyInvestmentIncome(ctx context.Context, months int) ([]domain.MonthlyAmountPoint, error) {
	if months <= 0 {
		months = 12
	}
	now := time.Now().UTC()
	startMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)
	startDate := startMonth.Format("2006-01-02")

	rows, err := s.queryRead(ctx, `
		SELECT substr(date, 1, 7) AS month, SUM(ABS(amount_cents))
		FROM investment_transactions
		WHERE subtype IN ('dividend', 'interest')
		  AND date >= ?
		GROUP BY month
		ORDER BY month ASC`, startDate)
	if err != nil {
		return nil, fmt.Errorf("query monthly investment income: %w", err)
	}
	defer rows.Close()

	byMonth := make(map[string]int64)
	for rows.Next() {
		var m string
		var sum int64
		if err := rows.Scan(&m, &sum); err != nil {
			return nil, err
		}
		byMonth[m] = sum
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]domain.MonthlyAmountPoint, 0, months)
	for i := 0; i < months; i++ {
		m := startMonth.AddDate(0, i, 0).Format("2006-01")
		out = append(out, domain.MonthlyAmountPoint{Month: m, AmountCents: byMonth[m]})
	}
	return out, nil
}

func (s *Store) CreateManualInvestmentTransaction(ctx context.Context, txn *domain.InvestmentTransactionView) error {
	if txn.ID == "" {
		txn.ID = domain.NewID()
	}
	if txn.Currency == "" {
		txn.Currency = "USD"
	}
	if txn.Date == "" {
		txn.Date = domain.TodayISO()
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO investment_transactions (
			id, account_id, security_id, date, subtype, quantity_micros, price_micros,
			fees_cents, amount_cents, currency, description, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		txn.ID, txn.AccountID, txn.SecurityID, txn.Date, txn.Subtype,
		txn.QuantityMicros, txn.PriceMicros, txn.FeesCents, txn.AmountCents,
		txn.Currency, txn.Description, domain.NowUTC(),
	)
	if err != nil {
		return fmt.Errorf("create investment txn: %w", err)
	}
	return nil
}
