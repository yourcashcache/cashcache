package mortgage

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"cashcache/internal/store/sqlite"
)

func TestMarketRatesFetchCacheAndFallback(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "mortgage_test.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	var hits atomic.Int32
	var failNext atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if failNext.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		id := r.URL.Query().Get("id")
		switch id {
		case "MORTGAGE30US":
			fmt.Fprintln(w, "observation_date,MORTGAGE30US")
			fmt.Fprintln(w, "2026-12-03,6.40")
			fmt.Fprintln(w, "2026-12-10,6.85")
			fmt.Fprintln(w, "2026-12-17,6.70")
			fmt.Fprintln(w, "2026-12-24,6.62")
		case "MORTGAGE15US":
			fmt.Fprintln(w, "observation_date,MORTGAGE15US")
			fmt.Fprintln(w, "2026-12-10,6.05")
			fmt.Fprintln(w, "2026-12-17,5.98")
			fmt.Fprintln(w, "2026-12-24,5.92")
		case "DGS10":
			fmt.Fprintln(w, "observation_date,DGS10")
			fmt.Fprintln(w, "2026-12-18,4.10")
			fmt.Fprintln(w, "2026-12-21,4.12")
			fmt.Fprintln(w, "2026-12-22,4.15")
			fmt.Fprintln(w, "2026-12-23,4.18")
			fmt.Fprintln(w, "2026-12-24,4.20")
			fmt.Fprintln(w, "2026-12-25,")
			fmt.Fprintln(w, "2026-12-28,.")
			fmt.Fprintln(w, "2026-12-29,4.22")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	svc := NewService(st, nil)
	svc.SetBaseURL(ts.URL)

	// 1. Fresh fetch parses blank/dot rows, deltas, 52w range, and spread.
	rates, err := svc.GetMarketRates(ctx, false)
	if err != nil {
		t.Fatalf("GetMarketRates: %v", err)
	}
	if rates.Stale {
		t.Fatalf("expected fresh rates, got stale")
	}
	if rates.Rate30Y.CurrentPct != 6.62 || rates.Rate30Y.Change1WPct != -0.08 {
		t.Fatalf("unexpected 30Y rate: %+v", rates.Rate30Y)
	}
	if rates.Rate30Y.Low52WPct != 6.40 || rates.Rate30Y.High52WPct != 6.85 {
		t.Fatalf("unexpected 30Y 52w range: %+v", rates.Rate30Y)
	}
	if rates.Rate15Y.CurrentPct != 5.92 || rates.Rate15Y.Change1WPct != -0.06 {
		t.Fatalf("unexpected 15Y rate: %+v", rates.Rate15Y)
	}
	if rates.Treasury10Y.CurrentPct != 4.22 || rates.MortgageSpread10Y != 2.40 {
		t.Fatalf("unexpected treasury/spread: treasury=%+v spread=%.2f", rates.Treasury10Y, rates.MortgageSpread10Y)
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("expected 3 FRED series fetches, got %d", got)
	}

	// 2. Subsequent call within 12h hits cache (no extra HTTP requests).
	cached, err := svc.GetMarketRates(ctx, false)
	if err != nil {
		t.Fatalf("GetMarketRates cached: %v", err)
	}
	if hits.Load() != 3 || cached.Rate30Y.CurrentPct != 6.62 {
		t.Fatalf("expected cache hit without HTTP call, hits=%d", hits.Load())
	}

	// 3. Forced refresh within cooldown returns cached rates without hitting FRED again.
	failNext.Store(true)
	cooldownCached, err := svc.GetMarketRates(ctx, true)
	if err != nil {
		t.Fatalf("expected cooldown cache hit, got: %v", err)
	}
	if hits.Load() != 3 || cooldownCached.Stale || cooldownCached.Rate30Y.CurrentPct != 6.62 {
		t.Fatalf("expected cooldown cache hit without HTTP call, hits=%d stale=%v", hits.Load(), cooldownCached.Stale)
	}

	// 4. Forced refresh past cooldown failing gracefully falls back to stale cache.
	svc.forceRefreshGap = 0
	stale, err := svc.GetMarketRates(ctx, true)
	if err != nil {
		t.Fatalf("expected stale fallback instead of error, got: %v", err)
	}
	if !stale.Stale || stale.Warning == "" || stale.Rate30Y.CurrentPct != 6.62 {
		t.Fatalf("unexpected stale fallback response: %+v", stale)
	}
}

func TestEvaluateRefinanceScenarios(t *testing.T) {
	market := &MarketRates{
		Rate30Y: BenchmarkRate{CurrentPct: 6.25},
		Rate15Y: BenchmarkRate{CurrentPct: 5.50},
	}

	t.Run("strong refinance candidate", func(t *testing.T) {
		p := DefaultProfile("m1")
		p.InterestRatePct = 7.75
		p.RemainingMonths = 348
		p.ClosingCostPct = 2.0
		p.StayYears = 7
		p.ExtraMonthlyCents = 30000
		p.ExpectedInvestReturnPct = 7.0

		ev := Evaluate(-40000000, 55000000, p, market) // -$400k loan, $550k home
		if ev.Error != "" {
			t.Fatalf("unexpected error: %s", ev.Error)
		}
		if ev.Verdict != "refinance" {
			t.Fatalf("expected refinance verdict, got %q (%s)", ev.Verdict, ev.VerdictSummary)
		}
		if ev.Refi30Y == nil || ev.Refi30Y.StayHorizonNetSavingsCents <= 0 || ev.Refi30Y.InterestBreakevenMonths <= 0 {
			t.Fatalf("expected positive 30Y savings and breakeven, got %+v", ev.Refi30Y)
		}
		if ev.PayoffVsInvest.MonthsSaved <= 0 || ev.PayoffVsInvest.InterestSavedCents <= 0 {
			t.Fatalf("expected positive payoff acceleration, got %+v", ev.PayoffVsInvest)
		}
		if ev.PayoffVsInvest.Verdict != "paydown" {
			// 7.75% APR > 7.0% expected return -> wait within 0.75% is balanced!
			if ev.PayoffVsInvest.Verdict != "balanced" {
				t.Fatalf("unexpected payoff vs invest verdict: %+v", ev.PayoffVsInvest)
			}
		}
	})

	t.Run("hold low mortgage rate and compute target trigger", func(t *testing.T) {
		highMarket := &MarketRates{
			Rate30Y: BenchmarkRate{CurrentPct: 7.21},
			Rate15Y: BenchmarkRate{CurrentPct: 6.59},
		}
		p := DefaultProfile("m2")
		p.InterestRatePct = 3.25
		p.RemainingMonths = 300
		p.ClosingCostPct = 2.5
		p.StayYears = 10
		p.ExtraMonthlyCents = 50000
		p.ExpectedInvestReturnPct = 7.0

		ev := Evaluate(32000000, 50000000, p, highMarket)
		if ev.Verdict != "hold" {
			t.Fatalf("expected hold verdict, got %q", ev.Verdict)
		}
		if ev.TargetRefi30RatePct <= 0 || ev.TargetRefi30RatePct >= 3.25 {
			t.Fatalf("expected realistic target refi rate < 3.25%%, got %.2f%%", ev.TargetRefi30RatePct)
		}
		if ev.PayoffVsInvest.Verdict != "invest" {
			t.Fatalf("expected invest verdict for 3.25%% APR vs 7%% return, got %+v", ev.PayoffVsInvest)
		}
	})

	t.Run("pmi removal eligible at or below 80 ltv", func(t *testing.T) {
		p := DefaultProfile("m3")
		p.InterestRatePct = 5.95
		p.RemainingMonths = 330
		p.MonthlyPMICents = 18500
		p.StayYears = 7

		ev := Evaluate(38000000, 50000000, p, market) // 76% LTV
		if !ev.PMIRemovalEligible || ev.PrincipalTo80LTVCents != 0 {
			t.Fatalf("expected PMI removal eligible at 76%% LTV, got ltv=%.2f eligible=%v to80=%d", ev.LTVPct, ev.PMIRemovalEligible, ev.PrincipalTo80LTVCents)
		}
		if ev.Verdict != "watch" {
			t.Fatalf("expected watch verdict when PMI can be dropped, got %q", ev.Verdict)
		}
	})

	t.Run("profile persistence round trip", func(t *testing.T) {
		ctx := t.Context()
		st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "profile.db"))
		if err != nil {
			t.Fatalf("sqlite.Open: %v", err)
		}
		defer func() { _ = st.Close() }()
		svc := NewService(st, nil)

		p, found, err := svc.GetProfile(ctx, "acct-1")
		if err != nil || found {
			t.Fatalf("expected default unpersisted profile, found=%v err=%v", found, err)
		}
		p.InterestRatePct = 6.875
		p.MonthlyPICents = 215000
		p.MonthlyEscrowCents = 42000
		p.OriginationDate = "2024-06-01"
		p.MaturityDate = "2054-06-01"
		p.LoanType = "fixed"
		p.LenderName = "Example Bank"
		if _, err := svc.SaveProfile(ctx, "acct-1", p); err != nil {
			t.Fatalf("SaveProfile: %v", err)
		}
		loaded, found, err := svc.GetProfile(ctx, "acct-1")
		if err != nil || !found || loaded.InterestRatePct != 6.875 || loaded.MonthlyPICents != 215000 || loaded.MonthlyEscrowCents != 42000 || loaded.MaturityDate != "2054-06-01" || loaded.LenderName != "Example Bank" {
			t.Fatalf("unexpected loaded profile: found=%v err=%v p=%+v", found, err, loaded)
		}
		savedMap := svc.ListSavedProfiles(ctx, []string{"acct-1", "acct-missing"})
		if len(savedMap) != 1 || savedMap["acct-1"].InterestRatePct != 6.875 {
			t.Fatalf("unexpected ListSavedProfiles result: %+v", savedMap)
		}
	})

	t.Run("effective remaining months calculation", func(t *testing.T) {
		now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

		pMat := Profile{MaturityDate: "2036-12-30", RemainingMonths: 360}
		if got := pMat.EffectiveRemainingMonths(now); got != 120 {
			t.Fatalf("maturity remaining months: got %d, want 120", got)
		}

		pOrig := Profile{OriginationDate: "2020-12-30", OriginalTermMonths: 360}
		if got := pOrig.EffectiveRemainingMonths(now); got != 288 {
			t.Fatalf("origination remaining months: got %d, want 288", got)
		}

		pUpd := Profile{RemainingMonths: 200, UpdatedAt: now.AddDate(0, -3, 0).Format(time.RFC3339)}
		if got := pUpd.EffectiveRemainingMonths(now); got != 197 {
			t.Fatalf("updated_at auto-decrement: got %d, want 197", got)
		}
	})
}
