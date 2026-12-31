package investments

import (
	"math"
	"time"
)

// CashFlowPoint represents a dated cash flow in cents for money-weighted return (XIRR).
// Outflows (buys/contributions) are negative; inflows (sells/dividends/ending value) are positive.
type CashFlowPoint struct {
	Date        time.Time
	AmountCents int64
}

// ComputeXIRR computes the annualized money-weighted internal rate of return (%)
// using Newton-Raphson with a bisection fallback for guaranteed convergence.
// Returns (0, false) if cash flows lack both positive and negative entries or span < 7 days.
func ComputeXIRR(flows []CashFlowPoint) (float64, bool) {
	if len(flows) < 2 {
		return 0, false
	}
	var hasPos, hasNeg bool
	minDate := flows[0].Date
	maxDate := flows[0].Date
	for _, f := range flows {
		if f.AmountCents > 0 {
			hasPos = true
		} else if f.AmountCents < 0 {
			hasNeg = true
		}
		if f.Date.Before(minDate) {
			minDate = f.Date
		}
		if f.Date.After(maxDate) {
			maxDate = f.Date
		}
	}
	if !hasPos || !hasNeg || maxDate.Sub(minDate).Hours() < 24*7 {
		return 0, false
	}

	npv := func(rate float64) float64 {
		sum := 0.0
		for _, f := range flows {
			years := f.Date.Sub(minDate).Hours() / (24.0 * 365.25)
			sum += (float64(f.AmountCents) / 100.0) / math.Pow(1.0+rate, years)
		}
		return sum
	}
	dnpv := func(rate float64) float64 {
		sum := 0.0
		for _, f := range flows {
			years := f.Date.Sub(minDate).Hours() / (24.0 * 365.25)
			if years == 0 {
				continue
			}
			sum -= years * (float64(f.AmountCents) / 100.0) / math.Pow(1.0+rate, years+1.0)
		}
		return sum
	}

	// Newton-Raphson first
	r := 0.08
	for i := 0; i < 60; i++ {
		if r <= -0.99 || r > 10.0 {
			break
		}
		v := npv(r)
		if math.Abs(v) < 1e-4 {
			return math.Round(r*10000) / 100, true
		}
		dv := dnpv(r)
		if math.Abs(dv) < 1e-9 {
			break
		}
		next := r - v/dv
		if math.IsNaN(next) || math.IsInf(next, 0) {
			break
		}
		if math.Abs(next-r) < 1e-7 {
			return math.Round(next*10000) / 100, true
		}
		r = next
	}

	// Bisection fallback on [-0.95, 5.0]
	lo, hi := -0.95, 5.0
	fLo := npv(lo)
	fHi := npv(hi)
	if fLo*fHi > 0 {
		return 0, false
	}
	for i := 0; i < 100; i++ {
		mid := (lo + hi) / 2.0
		fMid := npv(mid)
		if math.Abs(fMid) < 1e-4 || (hi-lo) < 1e-6 {
			return math.Round(mid*10000) / 100, true
		}
		if fLo*fMid <= 0 {
			hi = mid
			fHi = fMid
		} else {
			lo = mid
			fLo = fMid
		}
	}
	return 0, false
}
