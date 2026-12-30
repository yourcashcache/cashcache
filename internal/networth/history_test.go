package networth

import (
	"testing"

	"cashcache/internal/domain"
)

func TestBuildHistoryCarryForwardAndBuckets(t *testing.T) {
	accounts := []domain.Account{
		{ID: "chk", Name: "Checking", Type: "depository", CurrentBalanceCents: 300000, IncludeInNetWorth: true},
		{ID: "inv", Name: "Brokerage", Type: "investment", CurrentBalanceCents: 1000000, IncludeInNetWorth: true},
		{ID: "home", Name: "Home", Type: "asset", CurrentBalanceCents: 40000000, IncludeInNetWorth: true},
		{ID: "cc", Name: "Card", Type: "credit", CurrentBalanceCents: 50000, IncludeInNetWorth: true},
		{ID: "ign", Name: "Ignored", Type: "depository", CurrentBalanceCents: 999999, IncludeInNetWorth: false},
	}

	snaps := []domain.BalanceSnapshot{
		{AccountID: "chk", SnapshotDate: "2026-12-01", BalanceCents: 200000},
		{AccountID: "chk", SnapshotDate: "2026-12-15", BalanceCents: 250000},
		{AccountID: "inv", SnapshotDate: "2026-12-01", BalanceCents: 900000},
		{AccountID: "home", SnapshotDate: "2026-12-01", BalanceCents: 40000000},
		{AccountID: "cc", SnapshotDate: "2026-12-01", BalanceCents: -80000}, // stored negative -> normalized positive magnitude
	}

	hist := BuildHistory(accounts, snaps, "1M", "2026-12-27")
	if len(hist.Series) != 31 {
		t.Fatalf("expected 31 points for 1M, got %d", len(hist.Series))
	}
	// On Dec 27: 3000 + 10000 + 400000 - 500 = 412500 ($412,500)
	if hist.CurrentNetWorthCents != 41250000 {
		t.Fatalf("got current NW %d, want 41250000", hist.CurrentNetWorthCents)
	}
	// First point carried earliest snaps: 2000 + 9000 + 400000 - 800 = 410200
	if hist.Series[0].NetWorthCents != 41020000 {
		t.Fatalf("got start NW %d, want 41020000", hist.Series[0].NetWorthCents)
	}
	if hist.ChangeCents != 230000 {
		t.Fatalf("got change %d, want 230000", hist.ChangeCents)
	}
	if len(hist.Accounts) != 4 {
		t.Fatalf("expected 4 included accounts, got %d", len(hist.Accounts))
	}

	allHist := BuildHistory(accounts, snaps, "ALL", "2026-12-27")
	if allHist.StartDate != "2026-12-01" {
		t.Fatalf("expected ALL start date 2026-12-01, got %s", allHist.StartDate)
	}
}

func TestBuildHistoryPartialOwnership(t *testing.T) {
	accounts := []domain.Account{
		{ID: "home", Name: "Shared Home", Type: "asset", CurrentBalanceCents: 70000000, OwnershipPct: 50, IncludeInNetWorth: true},
		{ID: "mtg", Name: "Shared Mortgage", Type: "loan", CurrentBalanceCents: 40000000, OwnershipPct: 50, IncludeInNetWorth: true},
	}
	snaps := []domain.BalanceSnapshot{
		{AccountID: "home", SnapshotDate: "2026-12-01", BalanceCents: 68000000},
		{AccountID: "mtg", SnapshotDate: "2026-12-01", BalanceCents: 40200000},
	}
	hist := BuildHistory(accounts, snaps, "1M", "2026-12-27")
	// Current: 50% of $700k ($350k) - 50% of $400k ($200k) = $150k
	if hist.OtherAssetsCents != 35000000 || hist.LiabilitiesCents != 20000000 || hist.CurrentNetWorthCents != 15000000 {
		t.Fatalf("unexpected partial ownership current values: other=%d liab=%d nw=%d",
			hist.OtherAssetsCents, hist.LiabilitiesCents, hist.CurrentNetWorthCents)
	}
	// Start: 50% of $680k ($340k) - 50% of $402k ($201k) = $139k
	if hist.Series[0].NetWorthCents != 13900000 {
		t.Fatalf("got start NW %d, want 13900000", hist.Series[0].NetWorthCents)
	}
}
