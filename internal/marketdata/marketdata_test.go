package marketdata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/providers"
	"cashcache/internal/store/sqlite"
)

func openMarketTestStore(t *testing.T) *sqlite.Store {
	t.Helper()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "market.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func newStubYahooServer(t *testing.T, quotes map[string][]float64, names map[string]string, types map[string]string, statusOverride *int) *httptest.Server {
	t.Helper()
	// Fixed business-day timestamps ending yesterday so tests are deterministic.
	base := time.Now().UTC().Truncate(24 * time.Hour)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if statusOverride != nil && *statusOverride != http.StatusOK {
			w.WriteHeader(*statusOverride)
			return
		}
		sym := strings.TrimPrefix(r.URL.Path, "/v8/finance/chart/")
		closes, ok := quotes[strings.ToUpper(sym)]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		ts := make([]int64, len(closes))
		for i := range closes {
			ts[i] = base.AddDate(0, 0, -(len(closes)-1-i)*2).Unix()
		}
		prev := closes[0]
		if len(closes) >= 2 {
			prev = closes[len(closes)-2]
		}
		payload := map[string]any{
			"chart": map[string]any{
				"result": []map[string]any{
					{
						"meta": map[string]any{
							"currency":             "USD",
							"symbol":               strings.ToUpper(sym),
							"shortName":            names[strings.ToUpper(sym)],
							"instrumentType":       types[strings.ToUpper(sym)],
							"exchangeTimezoneName": "America/New_York",
							"regularMarketPrice":   closes[len(closes)-1],
							"previousClose":        prev,
							"regularMarketTime":    ts[len(ts)-1],
						},
						"timestamp": ts,
						"indicators": map[string]any{
							"quote":    []map[string]any{{"close": closes}},
							"adjclose": []map[string]any{{"adjclose": closes}},
						},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestNormalizeSymbol(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"vti", "VTI", true},
		{"^GSPC", "^GSPC", true},
		{"BRK.B", "BRK.B", true},
		{"BTC-USD", "BTC-USD", true},
		{"USD", "", false},
		{"CUR:USD", "", false},
		{"CASH", "", false},
		{"", "", false},
		{"../etc/passwd", "x", false},
		{"SPY?range=max", "x", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeSymbol(tc.in)
		if ok != tc.ok {
			t.Errorf("NormalizeSymbol(%q): ok=%v want %v", tc.in, ok, tc.ok)
		}
		if ok && got != tc.want {
			t.Errorf("NormalizeSymbol(%q): got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestLookupQuoteAndRefreshCarryForward(t *testing.T) {
	ctx := context.Background()
	st := openMarketTestStore(t)

	status := http.StatusOK
	stub := newStubYahooServer(
		t,
		map[string][]float64{
			"^GSPC": {5000, 5100, 5200, 5300, 5400, 5500, 5600, 5700, 5800, 5900, 6000},
			"VTI":   {250, 255, 260, 265, 270, 275, 280, 285, 290, 295, 300},
			"AAPL":  {200, 202, 204, 206, 208, 210, 212, 214, 216, 218, 220},
		},
		map[string]string{
			"^GSPC": "S&P 500",
			"VTI":   "Vanguard Total Stock Market ETF",
			"AAPL":  "Apple Inc.",
		},
		map[string]string{
			"^GSPC": "INDEX",
			"VTI":   "ETF",
			"AAPL":  "EQUITY",
		},
		&status,
	)

	svc := NewService(st, nil, true)
	svc.SetBaseURL(stub.URL)
	svc.SetManualCooldown(0)

	// LookupQuote returns parsed metadata & day change.
	q, err := svc.LookupQuote(ctx, "vti")
	if err != nil {
		t.Fatalf("LookupQuote: %v", err)
	}
	if q.Symbol != "VTI" || q.SecurityType != "etf" || q.AssetClass != "us_equity" || q.PriceMicros != 300_000_000 {
		t.Fatalf("unexpected quote lookup: %+v", q)
	}
	if q.DayChangePct <= 0 {
		t.Fatalf("expected positive day change, got %v", q.DayChangePct)
	}

	// Create a pure manual investment account with 1 quoted holding + 1 unquoted cash holding.
	manualAcc := &domain.Account{
		Name:                "Manual IRA",
		Type:                "investment",
		Subtype:             "ira",
		Currency:            "USD",
		CurrentBalanceCents: 350000,
		IncludeInNetWorth:   true,
	}
	if err := st.CreateAccount(ctx, manualAcc); err != nil {
		t.Fatalf("CreateAccount manual: %v", err)
	}
	vti := "VTI"
	cb := int64(200000)
	if _, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        manualAcc.ID,
		Ticker:           &vti,
		SecurityName:     "Vanguard Total Stock Market ETF",
		SecurityType:     "etf",
		AssetClass:       "us_equity",
		SnapshotDate:     "2026-12-01",
		QuantityMicros:   10_000_000,
		PriceMicros:      250_000_000,
		MarketValueCents: 250000,
		CostBasisCents:   &cb,
	}); err != nil {
		t.Fatalf("CreateManualHolding VTI: %v", err)
	}
	if _, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        manualAcc.ID,
		SecurityName:     "Cash Sweep",
		SecurityType:     "cash",
		AssetClass:       "cash",
		SnapshotDate:     "2026-12-01",
		QuantityMicros:   100_000_000,
		PriceMicros:      1_000_000,
		MarketValueCents: 100000,
	}); err != nil {
		t.Fatalf("CreateManualHolding Cash: %v", err)
	}

	// Create a connected provider account with AAPL — must NOT be mutated by quote refresh.
	conn := &domain.ProviderConnection{
		Provider:             "plaid",
		InstitutionName:      "Fidelity",
		EncryptedCredentials: "enc",
		Status:               "healthy",
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	provAccID, _, err := st.UpsertSyncedAccount(ctx, conn.ID, providers.ProviderAccount{
		ExternalID:          "ext-1",
		Name:                "Synced Brokerage",
		Type:                "investment",
		Subtype:             "brokerage",
		Currency:            "USD",
		CurrentBalanceCents: 100000,
		BalanceDate:         "2026-12-01",
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount: %v", err)
	}
	aapl := "AAPL"
	secID, err := st.UpsertSecurity(ctx, providers.ProviderSecurity{
		Ticker:         &aapl,
		Name:           "Apple Inc.",
		SecurityType:   "equity",
		AssetClassHint: "us_equity",
		Currency:       "USD",
	})
	if err != nil {
		t.Fatalf("UpsertSecurity: %v", err)
	}
	if err := st.UpsertHoldingSnapshot(ctx, provAccID, secID, "2026-12-01", providers.ProviderHolding{
		QuantityMicros:   5_000_000,
		PriceMicros:      200_000_000,
		MarketValueCents: 100000,
	}); err != nil {
		t.Fatalf("UpsertHoldingSnapshot: %v", err)
	}

	refreshRes, err := svc.RefreshPortfolioAndBenchmarks(ctx, true)
	if err != nil {
		t.Fatalf("RefreshPortfolioAndBenchmarks: %v", err)
	}
	if refreshRes.UpdatedHoldings != 1 || refreshRes.UpdatedAccounts != 1 {
		t.Fatalf("expected 1 manual holding & 1 manual account updated, got %+v", refreshRes)
	}

	latest, err := st.ListLatestHoldings(ctx)
	if err != nil {
		t.Fatalf("ListLatestHoldings: %v", err)
	}
	// Verify NO holding disappeared: 2 manual (VTI + Cash) + 1 provider (AAPL) = 3.
	if len(latest) != 3 {
		t.Fatalf("expected 3 latest holdings after refresh, got %d: %+v", len(latest), latest)
	}
	foundCash := false
	foundVTI := false
	foundAAPL := false
	for _, h := range latest {
		if h.AccountID == manualAcc.ID && h.SecurityType == "cash" {
			foundCash = true
			if h.MarketValueCents != 100000 {
				t.Fatalf("cash holding value mutated: %+v", h)
			}
		}
		if h.AccountID == manualAcc.ID && h.Ticker != nil && *h.Ticker == "VTI" {
			foundVTI = true
			if h.MarketValueCents != 300000 || h.PriceMicros != 300_000_000 {
				t.Fatalf("VTI not repriced to 300: %+v", h)
			}
			if h.CostBasisCents == nil || *h.CostBasisCents != 200000 {
				t.Fatalf("VTI cost basis not preserved: %+v", h)
			}
		}
		if h.AccountID == provAccID && h.Ticker != nil && *h.Ticker == "AAPL" {
			foundAAPL = true
			if h.MarketValueCents != 100000 || h.SnapshotDate != "2026-12-01" {
				t.Fatalf("provider holding unexpectedly mutated: %+v", h)
			}
		}
	}
	if !foundCash || !foundVTI || !foundAAPL {
		t.Fatalf("missing holdings after refresh: cash=%v vti=%v aapl=%v", foundCash, foundVTI, foundAAPL)
	}

	// Verify manual account balance snapshot synced to 300000 + 100000 = 400000.
	updatedManualAcc, err := st.GetAccount(ctx, manualAcc.ID)
	if err != nil {
		t.Fatalf("GetAccount manual: %v", err)
	}
	if updatedManualAcc.CurrentBalanceCents != 400000 {
		t.Fatalf("expected manual account balance 400000, got %d", updatedManualAcc.CurrentBalanceCents)
	}

	// Compute benchmark comparison: both VTI and ^GSPC rose 20% over the 11 stub points,
	// cash drag lowers portfolio return below 20% (negative alpha vs S&P 500).
	bench, err := svc.ComputeBenchmark(ctx, latest, "^GSPC", "1M")
	if err != nil {
		t.Fatalf("ComputeBenchmark: %v", err)
	}
	if !bench.HasData || len(bench.Series) < 2 {
		t.Fatalf("expected benchmark series data, got %+v", bench)
	}
	if bench.BenchmarkReturnPct <= 0 || bench.PortfolioReturnPct <= 0 {
		t.Fatalf("expected positive returns, got port=%v bench=%v", bench.PortfolioReturnPct, bench.BenchmarkReturnPct)
	}
	if bench.AlphaPct >= 0 {
		t.Fatalf("expected negative alpha due to cash drag, got alpha=%v (port=%v bench=%v)", bench.AlphaPct, bench.PortfolioReturnPct, bench.BenchmarkReturnPct)
	}
	if bench.PricedCoveragePct != 100 {
		t.Fatalf("expected 100%% coverage, got %v", bench.PricedCoveragePct)
	}
	if bench.PortfolioVolatilityPct <= 0 || bench.BenchmarkVolatilityPct <= 0 {
		t.Fatalf("expected positive volatility metrics, got port=%v bench=%v", bench.PortfolioVolatilityPct, bench.BenchmarkVolatilityPct)
	}

	// Verify graceful stale cache fallback when upstream returns 500.
	status = http.StatusInternalServerError
	pts, stale, err := svc.EnsureSymbolHistory(ctx, "^GSPC", 30, true)
	if err != nil || !stale || len(pts) == 0 {
		t.Fatalf("expected graceful stale fallback on 500, got len=%d stale=%v err=%v", len(pts), stale, err)
	}
}

func TestFetchAndCacheExpenseRatios(t *testing.T) {
	var hits atomic.Int64
	var mu sync.Mutex
	vftaxNet := 0.0011
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v10/finance/quoteSummary/VFTAX":
			mu.Lock()
			net := vftaxNet
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"quoteSummary": map[string]any{
					"result": []map[string]any{
						{
							"fundProfile": map[string]any{
								"feesExpensesInvestment": map[string]any{
									"netExpRatio":              map[string]any{"raw": net},
									"annualReportExpenseRatio": map[string]any{"raw": net},
								},
								// Category average MUST be ignored.
								"feesExpensesInvestmentCat": map[string]any{
									"annualReportExpenseRatio": map[string]any{"raw": 0.0078},
								},
							},
						},
					},
				},
			})
		case "/v10/finance/quoteSummary/AAPL":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"quoteSummary": map[string]any{
					"result": []map[string]any{{}},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "er.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	svc := NewService(st, nil, true)
	svc.SetBaseURL(ts.URL)
	ctx := context.Background()

	got := svc.EnsureExpenseRatios(ctx, []string{"VFTAX", "AAPL"}, false)
	if got["VFTAX"] != 0.11 {
		t.Fatalf("expected VFTAX=0.11 (ignoring category avg 0.78), got %+v", got)
	}
	if _, ok := got["AAPL"]; ok {
		t.Fatalf("expected AAPL negative-cached without ER, got %+v", got)
	}
	firstHits := hits.Load()
	if firstHits != 2 {
		t.Fatalf("expected 2 upstream hits, got %d", firstHits)
	}

	// Second call within TTL must hit cache without making upstream requests.
	got2 := svc.EnsureExpenseRatios(ctx, []string{"VFTAX", "AAPL"}, false)
	if got2["VFTAX"] != 0.11 || hits.Load() != firstHits {
		t.Fatalf("expected cached VFTAX=0.11 with 0 new hits (hits %d -> %d), got %+v", firstHits, hits.Load(), got2)
	}

	// Forced refresh picks up updated expense ratio (e.g. fee cut 0.11% -> 0.09%).
	mu.Lock()
	vftaxNet = 0.0009
	mu.Unlock()
	got3 := svc.EnsureExpenseRatios(ctx, []string{"VFTAX"}, true)
	if got3["VFTAX"] != 0.09 {
		t.Fatalf("expected updated VFTAX=0.09 on force refresh, got %+v", got3)
	}
}

func TestNormalizeMarketSymbolAndCryptoAssetRefresh(t *testing.T) {
	// Collision-safe normalization
	cases := []struct {
		raw  string
		hint string
		want string
		ok   bool
	}{
		{"BTC", "", "BTC-USD", true},
		{"eth", "", "ETH-USD", true},
		{"SOL", "", "SOL", true},
		{"SOL", "crypto", "SOL-USD", true},
		{"SOL-USD", "", "SOL-USD", true},
		{"GOLD", "", "GC=F", true},
		{"xau", "", "GC=F", true},
		{"SILVER", "", "SI=F", true},
		{"PLATINUM", "", "PL=F", true},
		{"CASH", "crypto", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeMarketSymbol(tc.raw, tc.hint)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizeMarketSymbol(%q, %q) = (%q, %v), want (%q, %v)", tc.raw, tc.hint, got, ok, tc.want, tc.ok)
		}
	}

	// Stub Yahoo chart server for BTC-USD, GC=F, and ^GSPC
	nowTs := time.Now().UTC().Unix()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sym := strings.TrimPrefix(r.URL.Path, "/v8/finance/chart/")
		var price float64
		var instType, name string
		switch sym {
		case "BTC-USD":
			price, instType, name = 95000, "CRYPTOCURRENCY", "Bitcoin USD"
		case "GC=F":
			price, instType, name = 2700, "FUTURE", "Gold Futures"
		case "^GSPC":
			price, instType, name = 6000, "INDEX", "S&P 500"
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"chart": map[string]any{
				"result": []map[string]any{
					{
						"meta": map[string]any{
							"symbol":               sym,
							"shortName":            name,
							"instrumentType":       instType,
							"currency":             "USD",
							"exchangeTimezoneName": "UTC",
							"regularMarketPrice":   price,
							"previousClose":        price * 0.98,
							"regularMarketTime":    nowTs,
						},
						"timestamp": []int64{nowTs},
						"indicators": map[string]any{
							"quote": []map[string]any{
								{"close": []float64{price}},
							},
						},
					},
				},
			},
		})
	}))
	defer ts.Close()

	st := openMarketTestStore(t)
	ctx := context.Background()
	svc := NewService(st, nil, true)
	svc.SetBaseURL(ts.URL)
	svc.SetManualCooldown(0)

	qBTC, err := svc.LookupQuoteWithType(ctx, "BTC", "crypto")
	if err != nil {
		t.Fatalf("LookupQuoteWithType(BTC): %v", err)
	}
	if qBTC.Symbol != "BTC-USD" || qBTC.SecurityType != "crypto" || qBTC.AssetClass != "crypto" {
		t.Fatalf("unexpected BTC quote: %+v", qBTC)
	}
	qGold, err := svc.LookupQuoteWithType(ctx, "GOLD", "commodity")
	if err != nil {
		t.Fatalf("LookupQuoteWithType(GOLD): %v", err)
	}
	if qGold.Symbol != "GC=F" || qGold.SecurityType != "commodity" || qGold.AssetClass != "alternatives" {
		t.Fatalf("unexpected Gold quote: %+v", qGold)
	}

	// Create a manual crypto asset account with 0.5 BTC and verify RefreshPortfolioAndBenchmarks updates its balance snapshot.
	wallet := &domain.Account{
		ID:                  domain.NewID(),
		Name:                "Cold Storage",
		Type:                "asset",
		Subtype:             "crypto",
		Currency:            "USD",
		CurrentBalanceCents: 4000000,
		IncludeInNetWorth:   true,
	}
	if err := st.CreateAccount(ctx, wallet); err != nil {
		t.Fatalf("CreateAccount(wallet): %v", err)
	}
	btc := "BTC"
	if _, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        wallet.ID,
		Ticker:           &btc,
		SecurityName:     "Bitcoin",
		SecurityType:     "crypto",
		AssetClass:       "crypto",
		SnapshotDate:     "2026-12-01",
		QuantityMicros:   500_000, // 0.5 BTC
		PriceMicros:      80_000_000_000,
		MarketValueCents: 4000000,
	}); err != nil {
		t.Fatalf("CreateManualHolding: %v", err)
	}

	res, err := svc.RefreshPortfolioAndBenchmarks(ctx, true)
	if err != nil {
		t.Fatalf("RefreshPortfolioAndBenchmarks: %v", err)
	}
	if res.UpdatedHoldings != 1 || res.UpdatedAccounts != 1 {
		t.Fatalf("expected 1 updated holding & 1 updated crypto asset account, got %+v", res)
	}
	updated, err := st.GetAccount(ctx, wallet.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	// 0.5 BTC * $95,000 = $47,500 = 4,750,000 cents
	if updated.CurrentBalanceCents != 4750000 {
		t.Fatalf("expected wallet balance updated to 4750000 cents, got %d", updated.CurrentBalanceCents)
	}
}
