package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"cashcache/internal/domain"
	"cashcache/internal/store"
	"cashcache/migrations"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestMigrationsAndSeedIdempotency(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("first seed: %v", err)
	}
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("second seed: %v", err)
	}

	groups, err := st.ListGroupsWithCategories(ctx)
	if err != nil {
		t.Fatalf("ListGroupsWithCategories: %v", err)
	}
	if len(groups) != 4 {
		t.Fatalf("expected 4 default category groups, got %d", len(groups))
	}
	foundCashBack := false
	for _, g := range groups {
		if g.Name == "Income" {
			for _, c := range g.Categories {
				if c.Name == "Cash Back & Rewards" {
					foundCashBack = true
				}
			}
		}
	}
	if !foundCashBack {
		t.Fatalf("expected Cash Back & Rewards category under Income group")
	}
}

func TestAccountBalanceSnapshotAndTransactions(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("seed: %v", err)
	}

	acc := &domain.Account{
		Name:                "Primary Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 250000,
		IncludeInNetWorth:   true,
		IncludeInBudget:     true,
	}
	if err := st.CreateAccount(ctx, acc); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	snap, err := st.RecordBalanceSnapshot(ctx, acc.ID, "2026-12-27", 310000, "manual")
	if err != nil {
		t.Fatalf("RecordBalanceSnapshot: %v", err)
	}
	if snap.BalanceCents != 310000 {
		t.Fatalf("got snapshot %d, want 310000", snap.BalanceCents)
	}

	gotAcc, err := st.GetAccount(ctx, acc.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if gotAcc.CurrentBalanceCents != 310000 {
		t.Fatalf("got balance %d, want 310000", gotAcc.CurrentBalanceCents)
	}

	ext1 := "csv:abc123"
	ext2 := "csv:def456"
	txns := []domain.Transaction{
		{
			AccountID:           acc.ID,
			ExternalID:          &ext1,
			Date:                "2026-12-10",
			AmountCents:         -4250,
			OriginalDescription: "Coffee Shop",
			DisplayName:         "Coffee Shop",
			Type:                "expense",
			IsManual:            true,
		},
		{
			AccountID:           acc.ID,
			ExternalID:          &ext2,
			Date:                "2026-12-15",
			AmountCents:         500000,
			OriginalDescription: "Payroll",
			DisplayName:         "Payroll",
			Type:                "income",
			IsManual:            true,
		},
	}

	imported, skipped, err := st.BulkInsertIdempotent(ctx, txns)
	if err != nil {
		t.Fatalf("BulkInsertIdempotent 1: %v", err)
	}
	if imported != 2 || skipped != 0 {
		t.Fatalf("got imported=%d skipped=%d, want 2/0", imported, skipped)
	}

	// Re-inserting same external IDs should skip all rows.
	imported, skipped, err = st.BulkInsertIdempotent(ctx, txns)
	if err != nil {
		t.Fatalf("BulkInsertIdempotent 2: %v", err)
	}
	if imported != 0 || skipped != 2 {
		t.Fatalf("got imported=%d skipped=%d, want 0/2", imported, skipped)
	}

	list, total, err := st.ListTransactions(ctx, domain.TransactionFilter{Search: "Coffee"})
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].AmountCents != -4250 {
		t.Fatalf("unexpected filter result: total=%d len=%d", total, len(list))
	}

	inc, exp, err := st.MonthlyCashFlow(ctx, "2026-12")
	if err != nil {
		t.Fatalf("MonthlyCashFlow: %v", err)
	}
	if inc != 500000 || exp != 4250 {
		t.Fatalf("got income=%d expense=%d, want 500000/4250", inc, exp)
	}
}

func TestDeviceTokenCRUD(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	u1 := &domain.User{Username: "alice", PasswordHash: "hash1", Role: "owner"}
	u2 := &domain.User{Username: "bob", PasswordHash: "hash2", Role: "member"}
	if err := st.CreateUser(ctx, u1); err != nil {
		t.Fatalf("CreateUser u1: %v", err)
	}
	if err := st.CreateUser(ctx, u2); err != nil {
		t.Fatalf("CreateUser u2: %v", err)
	}

	now := time.Now().UTC()
	dt := &domain.DeviceToken{
		UserID:     u1.ID,
		DeviceName: "iPhone 16 Pro",
		Platform:   "ios",
		TokenHash:  "sha256-hash-1",
		ExpiresAt:  now.Add(90 * 24 * time.Hour).Format(time.RFC3339),
		CreatedAt:  now.Format(time.RFC3339),
	}
	if err := st.CreateDeviceToken(ctx, dt); err != nil {
		t.Fatalf("CreateDeviceToken: %v", err)
	}

	// Duplicate hash rejected with ErrConflict.
	dup := *dt
	dup.ID = domain.NewID()
	if err := st.CreateDeviceToken(ctx, &dup); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate token_hash, got %v", err)
	}

	gotDT, gotU, err := st.GetDeviceTokenByHash(ctx, "sha256-hash-1")
	if err != nil {
		t.Fatalf("GetDeviceTokenByHash: %v", err)
	}
	if gotDT.ID != dt.ID || gotDT.DeviceName != "iPhone 16 Pro" || gotDT.Platform != "ios" || gotDT.LastUsedAt != nil {
		t.Fatalf("unexpected device token: %+v", gotDT)
	}
	if gotU.ID != u1.ID || gotU.Username != "alice" {
		t.Fatalf("unexpected user: %+v", gotU)
	}

	usedAt := now.Add(time.Minute).Format(time.RFC3339)
	if err := st.TouchDeviceTokenLastUsed(ctx, "sha256-hash-1", usedAt); err != nil {
		t.Fatalf("TouchDeviceTokenLastUsed: %v", err)
	}
	list, err := st.ListDeviceTokensByUserID(ctx, u1.ID)
	if err != nil || len(list) != 1 || list[0].LastUsedAt == nil || *list[0].LastUsedAt != usedAt {
		t.Fatalf("unexpected list after touch: len=%d err=%v", len(list), err)
	}

	// Wrong user cannot delete another user's token.
	if err := st.DeleteDeviceTokenByIDForUser(ctx, u2.ID, dt.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting another user's token, got %v", err)
	}

	// Owner can delete.
	if err := st.DeleteDeviceTokenByIDForUser(ctx, u1.ID, dt.ID); err != nil {
		t.Fatalf("DeleteDeviceTokenByIDForUser: %v", err)
	}
	if _, _, err := st.GetDeviceTokenByHash(ctx, "sha256-hash-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// Expired token cleanup.
	expDT := &domain.DeviceToken{
		UserID:     u1.ID,
		DeviceName: "Old Android",
		Platform:   "android",
		TokenHash:  "sha256-hash-expired",
		ExpiresAt:  now.Add(-time.Hour).Format(time.RFC3339),
		CreatedAt:  now.Add(-2 * time.Hour).Format(time.RFC3339),
	}
	if err := st.CreateDeviceToken(ctx, expDT); err != nil {
		t.Fatalf("CreateDeviceToken expired: %v", err)
	}
	if err := st.DeleteExpiredDeviceTokens(ctx, now.Format(time.RFC3339)); err != nil {
		t.Fatalf("DeleteExpiredDeviceTokens: %v", err)
	}
	if list, _ := st.ListDeviceTokensByUserID(ctx, u1.ID); len(list) != 0 {
		t.Fatalf("expected expired token pruned, got %d", len(list))
	}
}

func TestMarketPricesCRUD(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	if _, err := st.GetLatestMarketPrice(ctx, "VTI"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing symbol, got %v", err)
	}

	adj1 := int64(280500000)
	adj2 := int64(285250000)
	now := time.Now().UTC().Format(time.RFC3339)
	pts := []domain.MarketPricePoint{
		{Symbol: "vti", Date: "2026-12-28", CloseMicros: 281000000, AdjCloseMicros: &adj1, Currency: "USD", Source: "yahoo", FetchedAt: now},
		{Symbol: "VTI", Date: "2026-12-29", CloseMicros: 285250000, AdjCloseMicros: &adj2, Currency: "USD", Source: "yahoo", FetchedAt: now},
	}
	if err := st.UpsertMarketPrices(ctx, pts); err != nil {
		t.Fatalf("UpsertMarketPrices: %v", err)
	}

	// Upsert same date should update close_micros cleanly.
	pts[1].CloseMicros = 286000000
	if err := st.UpsertMarketPrices(ctx, pts[1:]); err != nil {
		t.Fatalf("UpsertMarketPrices overwrite: %v", err)
	}

	list, err := st.ListMarketPrices(ctx, "vti", "2026-12-28")
	if err != nil {
		t.Fatalf("ListMarketPrices: %v", err)
	}
	if len(list) != 2 || list[0].Date != "2026-12-28" || list[1].CloseMicros != 286000000 {
		t.Fatalf("unexpected ListMarketPrices result: %+v", list)
	}

	latest, err := st.GetLatestMarketPrice(ctx, "VTI")
	if err != nil {
		t.Fatalf("GetLatestMarketPrice: %v", err)
	}
	if latest.Date != "2026-12-29" || latest.CloseMicros != 286000000 {
		t.Fatalf("unexpected latest quote: %+v", latest)
	}

	filtered, err := st.ListMarketPrices(ctx, "VTI", "2026-12-29")
	if err != nil || len(filtered) != 1 {
		t.Fatalf("unexpected filtered market prices: len=%d err=%v", len(filtered), err)
	}

	// Manual holding upsert + security price refresh.
	acc := &domain.Account{
		Name:                "Manual Brokerage",
		Type:                "investment",
		Subtype:             "brokerage",
		Currency:            "USD",
		CurrentBalanceCents: 281000,
		IncludeInNetWorth:   true,
		IncludeInBudget:     false,
	}
	if err := st.CreateAccount(ctx, acc); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	tick := "VTI"
	cb := int64(250000)
	h, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        acc.ID,
		Ticker:           &tick,
		SecurityName:     "Vanguard Total Stock Market",
		SecurityType:     "etf",
		AssetClass:       "us_equity",
		SnapshotDate:     "2026-12-28",
		QuantityMicros:   10_000_000,
		PriceMicros:      281_000_000,
		MarketValueCents: 281000,
		CostBasisCents:   &cb,
	})
	if err != nil {
		t.Fatalf("CreateManualHolding: %v", err)
	}

	if err := st.UpdateSecurityPrice(ctx, "vti", 286_000_000, "2026-12-29"); err != nil {
		t.Fatalf("UpdateSecurityPrice: %v", err)
	}
	if err := st.UpsertManualHoldingSnapshot(ctx, acc.ID, h.SecurityID, "2026-12-29", 10_000_000, 286_000_000, 286000, &cb); err != nil {
		t.Fatalf("UpsertManualHoldingSnapshot: %v", err)
	}
	holdings, err := st.ListLatestHoldings(ctx)
	if err != nil || len(holdings) != 1 {
		t.Fatalf("expected 1 latest holding, got len=%d err=%v", len(holdings), err)
	}
	if holdings[0].SnapshotDate != "2026-12-29" || holdings[0].MarketValueCents != 286000 || holdings[0].CostBasisCents == nil || *holdings[0].CostBasisCents != 250000 {
		t.Fatalf("unexpected updated holding: %+v", holdings[0])
	}
}

func TestMigration00016PreservesSecuritiesAndChildRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mig16.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose.SetDialect: %v", err)
	}
	if err := goose.UpTo(db, "sqlite", 15); err != nil {
		t.Fatalf("goose.UpTo(15): %v", err)
	}

	// Seed an account, IBIT security (initially alternatives), holding snapshot, investment txn, and tax lot.
	now := "2026-12-01T00:00:00Z"
	stmts := []string{
		`INSERT INTO accounts (id, name, type, subtype, currency, current_balance_cents, include_in_net_worth, include_in_budget, created_at, updated_at) VALUES ('acc-1', 'Brokerage', 'investment', 'brokerage', 'USD', 500000, 1, 0, '` + now + `', '` + now + `')`,
		`INSERT INTO securities (id, ticker, name, security_type, asset_class, currency) VALUES ('sec-ibit', 'IBIT', 'iShares Bitcoin Trust', 'etf', 'alternatives', 'USD')`,
		`INSERT INTO holdings_snapshots (id, account_id, security_id, snapshot_date, quantity_micros, price_micros, market_value_cents, source) VALUES ('hs-1', 'acc-1', 'sec-ibit', '2026-12-01', 10000000, 50000000, 500000, 'manual')`,
		`INSERT INTO investment_transactions (id, account_id, security_id, date, subtype, quantity_micros, price_micros, fees_cents, amount_cents, currency, description, created_at) VALUES ('it-1', 'acc-1', 'sec-ibit', '2026-12-01', 'buy', 10000000, 50000000, 0, -500000, 'USD', 'Buy IBIT', '` + now + `')`,
		`INSERT INTO investment_lots (id, account_id, security_id, acquired_date, quantity_micros, remaining_micros, cost_basis_cents, source, created_at, updated_at) VALUES ('lot-1', 'acc-1', 'sec-ibit', '2026-12-01', 10000000, 10000000, 500000, 'manual', '` + now + `', '` + now + `')`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed stmt failed: %v (%s)", err, q)
		}
	}

	if err := goose.Up(db, "sqlite"); err != nil {
		t.Fatalf("goose.Up(16): %v", err)
	}

	var cls string
	if err := db.QueryRow(`SELECT asset_class FROM securities WHERE id = 'sec-ibit'`).Scan(&cls); err != nil {
		t.Fatalf("query IBIT: %v", err)
	}
	if cls != "crypto" {
		t.Fatalf("expected IBIT reclassified to crypto, got %q", cls)
	}
	for _, tbl := range []string{"holdings_snapshots", "investment_transactions", "investment_lots"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + tbl).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", tbl, err)
		}
		if count != 1 {
			t.Fatalf("expected 1 preserved row in %s after migration 00016, got %d", tbl, count)
		}
	}
	if _, err := db.Exec(`INSERT INTO securities (id, ticker, name, security_type, asset_class, currency) VALUES ('sec-gold', 'GC=F', 'Gold Futures', 'commodity', 'alternatives', 'USD')`); err != nil {
		t.Fatalf("expected commodity security_type allowed after migration 00016: %v", err)
	}
}
