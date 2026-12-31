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

// UpsertMarketPrices inserts or updates daily market quote observations in a single transaction.
func (s *Store) UpsertMarketPrices(ctx context.Context, points []domain.MarketPricePoint) error {
	if len(points) == 0 {
		return nil
	}
	now := domain.NowUTC()

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert market prices tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := s.txPrepare(ctx, tx, `
		INSERT INTO market_prices (symbol, price_date, close_micros, adj_close_micros, currency, source, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(symbol, price_date) DO UPDATE SET
			close_micros = excluded.close_micros,
			adj_close_micros = excluded.adj_close_micros,
			currency = excluded.currency,
			source = excluded.source,
			fetched_at = excluded.fetched_at`)
	if err != nil {
		return fmt.Errorf("prepare upsert market prices: %w", err)
	}
	defer stmt.Close()

	for _, pt := range points {
		sym := strings.ToUpper(strings.TrimSpace(pt.Symbol))
		date := strings.TrimSpace(pt.Date)
		if sym == "" || date == "" || pt.CloseMicros <= 0 {
			continue
		}
		curr := strings.ToUpper(strings.TrimSpace(pt.Currency))
		if curr == "" {
			curr = "USD"
		}
		src := strings.TrimSpace(pt.Source)
		if src == "" {
			src = "yahoo"
		}
		fetchedAt := strings.TrimSpace(pt.FetchedAt)
		if fetchedAt == "" {
			fetchedAt = now
		}
		if _, err := stmt.ExecContext(ctx, sym, date, pt.CloseMicros, pt.AdjCloseMicros, curr, src, fetchedAt); err != nil {
			return fmt.Errorf("upsert market price %s %s: %w", sym, date, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert market prices: %w", err)
	}
	return nil
}

// ListMarketPrices returns cached daily price points for symbol ordered chronologically (price_date ASC).
func (s *Store) ListMarketPrices(ctx context.Context, symbol, startDate string) ([]domain.MarketPricePoint, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return []domain.MarketPricePoint{}, nil
	}

	var rows *sql.Rows
	var err error
	if sd := strings.TrimSpace(startDate); sd != "" {
		rows, err = s.queryRead(ctx, `
			SELECT symbol, price_date, close_micros, adj_close_micros, currency, source, fetched_at
			FROM market_prices
			WHERE UPPER(symbol) = ? AND price_date >= ?
			ORDER BY price_date ASC`, sym, sd)
	} else {
		rows, err = s.queryRead(ctx, `
			SELECT symbol, price_date, close_micros, adj_close_micros, currency, source, fetched_at
			FROM market_prices
			WHERE UPPER(symbol) = ?
			ORDER BY price_date ASC`, sym)
	}
	if err != nil {
		return nil, fmt.Errorf("list market prices for %s: %w", sym, err)
	}
	defer rows.Close()

	out := make([]domain.MarketPricePoint, 0)
	for rows.Next() {
		var pt domain.MarketPricePoint
		var adj sql.NullInt64
		var fetched scanTime
		if err := rows.Scan(&pt.Symbol, &pt.Date, &pt.CloseMicros, &adj, &pt.Currency, &pt.Source, &fetched); err != nil {
			return nil, fmt.Errorf("scan market price: %w", err)
		}
		if adj.Valid {
			v := adj.Int64
			pt.AdjCloseMicros = &v
		}
		pt.FetchedAt = fetched.Val
		out = append(out, pt)
	}
	return out, rows.Err()
}

// GetLatestMarketPrice returns the most recent cached daily quote for symbol, or store.ErrNotFound.
func (s *Store) GetLatestMarketPrice(ctx context.Context, symbol string) (*domain.MarketPricePoint, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, store.ErrNotFound
	}
	var pt domain.MarketPricePoint
	var adj sql.NullInt64
	var fetched scanTime
	err := s.queryRowRead(ctx, `
		SELECT symbol, price_date, close_micros, adj_close_micros, currency, source, fetched_at
		FROM market_prices
		WHERE UPPER(symbol) = ?
		ORDER BY price_date DESC
		LIMIT 1`, sym).Scan(&pt.Symbol, &pt.Date, &pt.CloseMicros, &adj, &pt.Currency, &pt.Source, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get latest market price for %s: %w", sym, err)
	}
	if adj.Valid {
		v := adj.Int64
		pt.AdjCloseMicros = &v
	}
	pt.FetchedAt = fetched.Val
	return &pt, nil
}

// UpdateSecurityPrice refreshes latest_price_micros and price_as_of for securities matching ticker.
func (s *Store) UpdateSecurityPrice(ctx context.Context, ticker string, priceMicros int64, priceDate string) error {
	t := strings.ToUpper(strings.TrimSpace(ticker))
	if t == "" || priceMicros <= 0 || strings.TrimSpace(priceDate) == "" {
		return nil
	}
	_, err := s.execWrite(ctx, `
		UPDATE securities
		SET latest_price_micros = ?, price_as_of = ?
		WHERE UPPER(ticker) = ?`,
		priceMicros, strings.TrimSpace(priceDate), t,
	)
	if err != nil {
		return fmt.Errorf("update security price for %s: %w", t, err)
	}
	return nil
}

// UpsertManualHoldingSnapshot inserts or updates a manual holding snapshot without modifying securities.
func (s *Store) UpsertManualHoldingSnapshot(
	ctx context.Context,
	accountID, securityID, snapshotDate string,
	quantityMicros, priceMicros, marketValueCents int64,
	costBasisCents *int64,
) error {
	if strings.TrimSpace(accountID) == "" || strings.TrimSpace(securityID) == "" || strings.TrimSpace(snapshotDate) == "" {
		return errors.New("account_id, security_id, and snapshot_date are required")
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO holdings_snapshots (
			id, account_id, security_id, snapshot_date, quantity_micros, price_micros, market_value_cents, cost_basis_cents, source
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'manual')
		ON CONFLICT(account_id, security_id, snapshot_date) DO UPDATE SET
			quantity_micros = excluded.quantity_micros,
			price_micros = excluded.price_micros,
			market_value_cents = excluded.market_value_cents,
			cost_basis_cents = excluded.cost_basis_cents,
			source = 'manual'`,
		domain.NewID(), accountID, securityID, snapshotDate,
		quantityMicros, priceMicros, marketValueCents, costBasisCents,
	)
	if err != nil {
		return fmt.Errorf("upsert manual holding snapshot: %w", err)
	}
	return nil
}
