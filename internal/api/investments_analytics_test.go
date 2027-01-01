package api

import (
	"math"
	"strings"
	"testing"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/taxprofile"
)

func strPtr(s string) *string { return &s }
func i64Ptr(v int64) *int64   { return &v }

func TestCashSweepComparisonCAvsTX(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	holdings := []domain.HoldingView{
		{
			ID:               "h1",
			AccountID:        "acc-tax",
			AccountName:      "Brokerage",
			AccountSubtype:   "brokerage",
			SecurityID:       "s-cash",
			Ticker:           strPtr("SPAXX"),
			SecurityName:     "Fidelity Government Money Market",
			SecurityType:     "cash",
			AssetClass:       "cash",
			MarketValueCents: 10_000_000, // $100,000
			CostBasisCents:   i64Ptr(10_000_000),
		},
	}
	txns := []domain.InvestmentTransactionView{
		{
			ID:           "t1",
			AccountID:    "acc-tax",
			AccountName:  "Brokerage",
			SecurityID:   strPtr("s-cash"),
			Ticker:       strPtr("SPAXX"),
			SecurityName: strPtr("Fidelity Government Money Market"),
			Date:         "2026-05-01",
			Subtype:      "dividend",
			AmountCents:  350_000, // $3,500 => 3.50% actual trailing yield
			Description:  "Dividend SPAXX",
		},
	}

	// CA: 24% fed + 13.3% state
	caProf := taxprofile.Profile{StateCode: "CA", FilingStatus: "mfj", FederalMarginalPct: 24, LongTermCapGainsPct: 15, TreasuryYieldBenchmarkPct: 4.2}
	caRes := taxprofile.Resolve(caProf)
	caOut := buildInvestmentAnalytics(holdings, txns, 10_000_000, 10_000_000, 10_000_000, 0, 0, caProf, caRes, true, nil, nil, nil, now)

	var foundCash *domain.TaxLocationInsight
	for i := range caOut.TaxLocationInsights {
		if caOut.TaxLocationInsights[i].Category == "cash_sweep" {
			foundCash = &caOut.TaxLocationInsights[i]
			break
		}
	}
	if foundCash == nil || foundCash.Comparison == nil {
		t.Fatalf("expected quantified cash_sweep comparison for CA, got %+v", caOut.TaxLocationInsights)
	}
	cmp := foundCash.Comparison
	if cmp.CurrentYieldSource != "actual_12m" || math.Abs(cmp.CurrentYieldPct-3.50) > 0.01 {
		t.Fatalf("expected actual_12m 3.50%%, got %s %.2f%%", cmp.CurrentYieldSource, cmp.CurrentYieldPct)
	}
	if cmp.StateTaxSavingsCents <= 0 || cmp.AnnualExtraNetCents <= 0 {
		t.Fatalf("expected positive state tax savings & extra net in CA: %+v", cmp)
	}
	// TX: 0% state tax
	txProf := taxprofile.Profile{StateCode: "TX", FilingStatus: "mfj", FederalMarginalPct: 24, LongTermCapGainsPct: 15, TreasuryYieldBenchmarkPct: 4.2}
	txRes := taxprofile.Resolve(txProf)
	txOut := buildInvestmentAnalytics(holdings, txns, 10_000_000, 10_000_000, 10_000_000, 0, 0, txProf, txRes, true, nil, nil, nil, now)
	for _, ins := range txOut.TaxLocationInsights {
		if ins.Category == "cash_sweep" && ins.Comparison != nil && ins.Comparison.StateTaxSavingsCents > 0 {
			t.Fatalf("TX should not emit state tax savings on cash sweep: %+v", ins)
		}
	}
}

func TestWashSaleIRADetectionAndReplacements(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	holdings := []domain.HoldingView{
		{
			ID:                  "h-loss",
			AccountID:           "acc-tax",
			AccountName:         "Taxable",
			AccountSubtype:      "brokerage",
			SecurityID:          "sec-vti-1",
			Ticker:              strPtr("VTI"),
			SecurityName:        "Vanguard Total Stock Market ETF",
			SecurityType:        "etf",
			AssetClass:          "us_equity",
			MarketValueCents:    800_000,
			CostBasisCents:      i64Ptr(1_000_000),
			UnrealizedGainCents: i64Ptr(-200_000),
		},
		{
			ID:               "h-ira",
			AccountID:        "acc-roth",
			AccountName:      "Roth IRA",
			AccountSubtype:   "roth",
			SecurityID:       "sec-vti-2",
			Ticker:           strPtr("VTI"),
			SecurityName:     "Vanguard Total Stock Market ETF",
			SecurityType:     "etf",
			AssetClass:       "us_equity",
			MarketValueCents: 500_000,
			CostBasisCents:   i64Ptr(500_000),
		},
	}
	txns := []domain.InvestmentTransactionView{
		{
			ID:             "tx-buy-old",
			AccountID:      "acc-tax",
			AccountName:    "Taxable",
			SecurityID:     strPtr("sec-vti-1"),
			Ticker:         strPtr("VTI"),
			Date:           "2024-01-10",
			Subtype:        "buy",
			QuantityMicros: 5_000_000,
			AmountCents:    1_000_000,
			Description:    "Buy VTI",
		},
		{
			ID:             "tx-drip-ira",
			AccountID:      "acc-roth",
			AccountName:    "Roth IRA",
			SecurityID:     strPtr("sec-vti-2"),
			Ticker:         strPtr("VTI"),
			Date:           "2026-06-05",
			Subtype:        "dividend",
			QuantityMicros: 100_000,
			AmountCents:    2_500,
			Description:    "Dividend Reinvestment VTI",
		},
	}
	prof := taxprofile.Profile{StateCode: "CA", FederalMarginalPct: 24, LongTermCapGainsPct: 15, TreasuryYieldBenchmarkPct: 4.2}
	res := taxprofile.Resolve(prof)
	out := buildInvestmentAnalytics(holdings, txns, 1_300_000, 1_300_000, 1_500_000, -200_000, 0, prof, res, true, nil, nil, nil, now)

	if len(out.TaxLossCandidates) != 1 {
		t.Fatalf("expected 1 TLH candidate, got %d", len(out.TaxLossCandidates))
	}
	c := out.TaxLossCandidates[0]
	if !c.WashSaleRisk || !c.WashSaleInIRA {
		t.Fatalf("expected IRA wash-sale flag, got %+v", c)
	}
	if c.WashSaleClearDate != "2026-07-06" {
		t.Fatalf("expected clear date 2026-07-06, got %q", c.WashSaleClearDate)
	}
	if c.HoldingPeriod != "long_term" {
		t.Fatalf("expected long_term holding period, got %q", c.HoldingPeriod)
	}
	if len(c.ReplacementTickers) == 0 {
		t.Fatalf("expected replacement tickers for VTI")
	}
	for _, r := range c.ReplacementTickers {
		if r == "VTI" {
			t.Fatalf("replacement list must exclude own ticker VTI")
		}
	}
	// CA LTCG combined = 15 + 13.3 = 28.3%
	if math.Abs(c.EffectiveTaxRatePct-28.3) > 0.01 || c.EstTaxSavingsCents != 56_600 {
		t.Fatalf("expected effective rate 28.3%% and savings 56600, got %.2f%% %d", c.EffectiveTaxRatePct, c.EstTaxSavingsCents)
	}
}

func TestFeeDragAndDividendForecast(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	holdings := []domain.HoldingView{
		{
			ID:               "h1",
			AccountID:        "a1",
			AccountName:      "Brokerage",
			AccountSubtype:   "brokerage",
			SecurityID:       "s1",
			Ticker:           strPtr("ARKK"),
			SecurityName:     "ARK Innovation ETF",
			SecurityType:     "etf",
			AssetClass:       "us_equity",
			MarketValueCents: 1_000_000, // $10,000 * 0.75% = $75/yr
		},
		{
			ID:               "h2",
			AccountID:        "a1",
			AccountName:      "Brokerage",
			AccountSubtype:   "brokerage",
			SecurityID:       "s2",
			Ticker:           strPtr("VTI"),
			SecurityName:     "Vanguard Total Stock Market",
			SecurityType:     "etf",
			AssetClass:       "us_equity",
			MarketValueCents: 1_000_000, // $10,000 * 0.03% = $3/yr
		},
	}
	txns := []domain.InvestmentTransactionView{
		{ID: "d1", AccountID: "a1", AccountName: "Brokerage", SecurityID: strPtr("s2"), Ticker: strPtr("VTI"), Date: "2025-09-20", Subtype: "dividend", AmountCents: 10_000, Description: "VTI Div"},
		{ID: "d2", AccountID: "a1", AccountName: "Brokerage", SecurityID: strPtr("s2"), Ticker: strPtr("VTI"), Date: "2025-12-20", Subtype: "dividend", AmountCents: 10_000, Description: "VTI Div"},
		{ID: "d3", AccountID: "a1", AccountName: "Brokerage", SecurityID: strPtr("s2"), Ticker: strPtr("VTI"), Date: "2026-03-20", Subtype: "dividend", AmountCents: 10_000, Description: "VTI Div"},
		{ID: "d4", AccountID: "a1", AccountName: "Brokerage", SecurityID: strPtr("s2"), Ticker: strPtr("VTI"), Date: "2026-06-10", Subtype: "dividend", AmountCents: 10_000, Description: "VTI Div"},
	}

	prof := taxprofile.DefaultProfile()
	res := taxprofile.Resolve(prof)
	out := buildInvestmentAnalytics(holdings, txns, 2_000_000, 2_000_000, 2_000_000, 0, 0, prof, res, false, nil, nil, nil, now)

	if out.FeeAnalysis == nil {
		t.Fatalf("expected fee analysis")
	}
	if out.FeeAnalysis.TotalAnnualFeeCents != 7_800 { // $75 + $3
		t.Fatalf("expected total annual fee 7800, got %d", out.FeeAnalysis.TotalAnnualFeeCents)
	}
	if out.FeeAnalysis.HighFeeCount != 1 {
		t.Fatalf("expected 1 high-fee holding (ARKK), got %d", out.FeeAnalysis.HighFeeCount)
	}
	if out.FeeAnalysis.TenYearFeeDragCents <= 0 {
		t.Fatalf("expected positive 10-year fee drag")
	}
	if out.DividendForecast == nil || out.DividendForecast.ProjectedAnnualCents != 40_000 {
		t.Fatalf("expected projected annual dividends 40000, got %+v", out.DividendForecast)
	}
}

func TestUnconfiguredStateAndUnknownERMissingInfo(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	holdings := []domain.HoldingView{
		{
			ID:               "h-cash",
			AccountID:        "acc-tax",
			AccountName:      "Brokerage",
			AccountSubtype:   "brokerage",
			SecurityID:       "s-cash",
			Ticker:           strPtr("VMFXX"),
			SecurityName:     "Vanguard Federal Money Market",
			SecurityType:     "cash",
			AssetClass:       "cash",
			MarketValueCents: 5_000_000, // $50,000
			CostBasisCents:   i64Ptr(5_000_000),
		},
		{
			ID:               "h-unk",
			AccountID:        "acc-tax",
			AccountName:      "Brokerage",
			AccountSubtype:   "brokerage",
			SecurityID:       "s-custom",
			Ticker:           strPtr("XYZF"),
			SecurityName:     "Custom Target Fund",
			SecurityType:     "mutual_fund",
			AssetClass:       "us_equity",
			MarketValueCents: 2_000_000, // $20,000
			CostBasisCents:   i64Ptr(1_800_000),
		},
	}

	prof := taxprofile.DefaultProfile()
	res := taxprofile.Resolve(prof)
	out := buildInvestmentAnalytics(holdings, nil, 7_000_000, 7_000_000, 6_800_000, 200_000, 0, prof, res, false, nil, nil, nil, now)

	if out.TaxProfile == nil || out.TaxProfile.StateConfigured {
		t.Fatalf("expected TaxProfile.StateConfigured=false, got %+v", out.TaxProfile)
	}

	var foundCash bool
	for _, ins := range out.TaxLocationInsights {
		if ins.Category == "cash_sweep" {
			foundCash = true
			if ins.Title != "Add your state to calculate cash-sweep tax savings" {
				t.Fatalf("unexpected cash sweep title for unconfigured state: %q", ins.Title)
			}
			if strings.Contains(strings.ToLower(ins.Detail), "0% state income tax") {
				t.Fatalf("unconfigured state must not claim 0%% state income tax: %q", ins.Detail)
			}
		}
	}
	if !foundCash {
		t.Fatalf("expected cash_sweep insight when unconfigured state holds >=$10k taxable cash")
	}

	if out.FeeAnalysis == nil || out.FeeAnalysis.UnknownERCount != 1 {
		t.Fatalf("expected UnknownERCount=1, got %+v", out.FeeAnalysis)
	}
	hasMissingState := false
	hasUnknownER := false
	for _, mi := range out.MissingInfo {
		if mi.ID == "missing_state" {
			hasMissingState = true
		}
		if mi.ID == "unknown_expense_ratios" && mi.Count == 1 {
			hasUnknownER = true
		}
	}
	if !hasMissingState {
		t.Fatalf("expected missing_state in MissingInfo: %+v", out.MissingInfo)
	}
	if !hasUnknownER {
		t.Fatalf("expected unknown_expense_ratios in MissingInfo: %+v", out.MissingInfo)
	}
}

func TestResolveExpenseRatioPrecedence(t *testing.T) {
	live := map[string]float64{"VGT": 0.08, "VFTAX": 0.11}
	overrides := map[string]float64{"sec-1": 0.015, "VGT": 0.05}

	if pct, src, ok := resolveExpenseRatio("sec-1", "VGT", "etf", "us_equity", overrides, live); !ok || src != "override" || pct != 0.015 {
		t.Fatalf("expected security_id override 0.015, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-2", "VGT", "etf", "us_equity", overrides, live); !ok || src != "override" || pct != 0.05 {
		t.Fatalf("expected ticker override 0.05, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-3", "VGT", "etf", "us_equity", nil, live); !ok || src != "yahoo" || pct != 0.08 {
		t.Fatalf("expected live yahoo cache 0.08 over builtin 0.09, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-4", "VTI", "etf", "us_equity", nil, live); !ok || src != "builtin" || pct != 0.03 {
		t.Fatalf("expected builtin 0.03, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-5", "AAPL", "equity", "us_equity", nil, live); !ok || src != "equity_zero" || pct != 0 {
		t.Fatalf("expected equity_zero, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-6", "BTC-USD", "crypto", "crypto", nil, live); !ok || src != "spot_zero" || pct != 0 {
		t.Fatalf("expected spot_zero for crypto, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-7", "GC=F", "commodity", "alternatives", nil, live); !ok || src != "spot_zero" || pct != 0 {
		t.Fatalf("expected spot_zero for commodity, got %v %q %v", pct, src, ok)
	}
	if pct, src, ok := resolveExpenseRatio("sec-8", "IBIT", "etf", "crypto", nil, live); !ok || src != "builtin" || pct != 0.25 {
		t.Fatalf("expected builtin 0.25 for IBIT ETF, got %v %q %v", pct, src, ok)
	}
}
