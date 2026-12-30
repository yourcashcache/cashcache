package sqlite

import (
	"context"
	"testing"

	"cashcache/internal/domain"
)

func TestInvestmentsHoldingsDividendsAndBackfill(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	invAcc := &domain.Account{
		Name:                "Roth IRA",
		Type:                "investment",
		Subtype:             "roth_ira",
		Currency:            "USD",
		CurrentBalanceCents: 1000000,
		IncludeInNetWorth:   true,
	}
	if err := st.CreateAccount(ctx, invAcc); err != nil {
		t.Fatalf("CreateAccount inv: %v", err)
	}

	ticker := "VTI"
	cb := int64(800000)
	// Older snapshot
	if _, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        invAcc.ID,
		Ticker:           &ticker,
		SecurityName:     "Vanguard Total Stock Market ETF",
		SecurityType:     "etf",
		AssetClass:       "us_equity",
		SnapshotDate:     "2026-11-01",
		QuantityMicros:   30000000,
		MarketValueCents: 900000,
		CostBasisCents:   &cb,
	}); err != nil {
		t.Fatalf("CreateManualHolding old: %v", err)
	}
	// Latest snapshot
	h, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        invAcc.ID,
		Ticker:           &ticker,
		SecurityName:     "Vanguard Total Stock Market ETF",
		SecurityType:     "etf",
		AssetClass:       "us_equity",
		SnapshotDate:     "2026-12-27",
		QuantityMicros:   35000000,
		MarketValueCents: 1000000,
		CostBasisCents:   &cb,
	})
	if err != nil {
		t.Fatalf("CreateManualHolding new: %v", err)
	}

	holdings, err := st.ListLatestHoldings(ctx)
	if err != nil || len(holdings) != 1 || holdings[0].MarketValueCents != 1000000 {
		t.Fatalf("expected only latest holding (1000000), got %+v err=%v", holdings, err)
	}

	if err := st.UpdateSecurityClassification(ctx, h.SecurityID, "intl_equity", "etf"); err != nil {
		t.Fatalf("UpdateSecurityClassification: %v", err)
	}
	holdings, _ = st.ListLatestHoldings(ctx)
	if holdings[0].AssetClass != "intl_equity" {
		t.Fatalf("expected updated asset_class intl_equity, got %s", holdings[0].AssetClass)
	}

	// Dividend
	if err := st.CreateManualInvestmentTransaction(ctx, &domain.InvestmentTransactionView{
		AccountID:   invAcc.ID,
		SecurityID:  &h.SecurityID,
		Date:        domain.TodayISO(),
		Subtype:     "dividend",
		AmountCents: 12500,
		Description: "VTI Quarterly Dividend",
	}); err != nil {
		t.Fatalf("CreateManualInvestmentTransaction: %v", err)
	}
	divs, err := st.MonthlyInvestmentIncome(ctx, 12)
	if err != nil || len(divs) != 12 || divs[11].AmountCents != 12500 {
		t.Fatalf("expected 12500 dividend in current month, got %+v err=%v", divs, err)
	}

	// Checking account backfill preserves manual snapshot
	chk := &domain.Account{
		Name:                "Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 200000,
		IncludeInNetWorth:   true,
	}
	if err := st.CreateAccount(ctx, chk); err != nil {
		t.Fatalf("CreateAccount chk: %v", err)
	}
	if err := st.CreateTransaction(ctx, &domain.Transaction{
		AccountID:           chk.ID,
		Date:                domain.TodayISO(),
		AmountCents:         50000,
		OriginalDescription: "Paycheck",
		DisplayName:         "Paycheck",
		Status:              "posted",
		Type:                "income",
		IsManual:            true,
	}); err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}
	inserted, err := st.BackfillBalanceSnapshots(ctx, 10)
	if err != nil || inserted < 5 {
		t.Fatalf("expected >=5 backfilled snapshots, got %d err=%v", inserted, err)
	}
}
