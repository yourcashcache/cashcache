package investments

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestComputeXIRR(t *testing.T) {
	// Invest $10,000 on Jan 1, 2024; worth $11,000 on Jan 1, 2025 => ~10.0% XIRR
	flows := []CashFlowPoint{
		{Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), AmountCents: -1_000_000},
		{Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), AmountCents: 1_100_000},
	}
	rate, ok := ComputeXIRR(flows)
	if !ok || math.Abs(rate-10.0) > 0.15 {
		t.Fatalf("expected XIRR ~10.0%%, got %.2f%% (ok=%v)", rate, ok)
	}
}

func TestPreviewFIFOAndWashSale(t *testing.T) {
	lots := []TaxLot{
		{ID: "l1", Ticker: "VTI", AccountName: "Taxable", AcquiredDate: "2024-01-10", QuantityMicros: 10_000_000, RemainingMicros: 10_000_000, CostBasisCents: 200_000},
		{ID: "l2", Ticker: "VTI", AccountName: "Roth IRA", AcquiredDate: "2026-12-15", QuantityMicros: 5_000_000, RemainingMicros: 5_000_000, CostBasisCents: 150_000},
	}
	saleDate := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	allocs, st, lt := PreviewFIFO(lots, 12_000_000, 300_000_000, saleDate) // $300/sh
	if len(allocs) != 2 || lt <= 0 || st != 0 {
		t.Fatalf("unexpected FIFO split: allocs=%+v st=%d lt=%d", allocs, st, lt)
	}
	risk, dt, acc := DetectWashSaleWindow(lots, "VTI", saleDate)
	if !risk || dt != "2026-12-15" || acc != "Roth IRA" {
		t.Fatalf("expected IRA wash sale warning, got risk=%v dt=%s acc=%s", risk, dt, acc)
	}
}

func TestParseBrokerageCSV(t *testing.T) {
	fidelity := `Run Date,Action,Symbol,Description,Quantity,Price ($),Amount ($),Commission
12/15/2026,YOU BOUGHT VTI,VTI,VANGUARD TOTAL STOCK,10,$280.00,-2800.00,0
12/20/2026,DIVIDEND RECEIVED,VTI,VANGUARD TOTAL STOCK,0,0,45.50,0
`
	trades, broker, err := ParseBrokerageCSV(strings.NewReader(fidelity))
	if err != nil {
		t.Fatalf("ParseBrokerageCSV failed: %v", err)
	}
	if broker != "fidelity" || len(trades) != 2 || trades[0].Action != "buy" || trades[1].Action != "dividend" {
		t.Fatalf("unexpected parse result: broker=%s trades=%+v", broker, trades)
	}
}
