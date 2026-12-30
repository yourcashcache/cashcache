package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"cashcache/internal/domain"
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
