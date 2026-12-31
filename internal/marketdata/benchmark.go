package marketdata

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"cashcache/internal/domain"
)

// ComputeBenchmark computes a simulated trailing return comparison of the caller's ownership-scaled
// holdings against a supported benchmark (e.g. ^GSPC, VTI, QQQ, VT, BND) using daily cached market prices.
func (s *Service) ComputeBenchmark(
	ctx context.Context,
	holdings []domain.HoldingView,
	benchmarkSym string,
	rangeKey string,
) (*domain.PortfolioBenchmarkResponse, error) {
	benchOpt, ok := IsSupportedBenchmark(benchmarkSym)
	if !ok {
		benchOpt = SupportedBenchmarks[0]
	}
	rng := strings.ToUpper(strings.TrimSpace(rangeKey))
	now := time.Now().UTC()
	var startDate string
	var minDays int
	switch rng {
	case "1M":
		startDate = now.AddDate(0, 0, -30).Format("2006-01-02")
		minDays = 35
	case "3M":
		startDate = now.AddDate(0, 0, -90).Format("2006-01-02")
		minDays = 95
	case "6M":
		startDate = now.AddDate(0, 0, -180).Format("2006-01-02")
		minDays = 185
	case "YTD":
		startDate = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		minDays = 365
	case "1Y":
		startDate = now.AddDate(0, 0, -365).Format("2006-01-02")
		minDays = 365
	default:
		rng = "1Y"
		startDate = now.AddDate(0, 0, -365).Format("2006-01-02")
		minDays = 365
	}

	resp := &domain.PortfolioBenchmarkResponse{
		BenchmarkSymbol:     benchOpt.Symbol,
		BenchmarkLabel:      benchOpt.Label,
		Range:               rng,
		StartDate:           startDate,
		AvailableBenchmarks: SupportedBenchmarks,
		Series:              []domain.BenchmarkSeriesPoint{},
		HoldingsPerformance: []domain.BenchmarkHoldingMover{},
	}

	if len(holdings) == 0 {
		resp.Warning = "Add holdings or sync a brokerage account to compare against benchmarks."
		return resp, nil
	}

	benchAll, benchStale, err := s.EnsureSymbolHistory(ctx, benchOpt.Symbol, minDays, false)
	if benchStale {
		resp.Stale = true
	}
	if err != nil || len(benchAll) == 0 {
		resp.Warning = "Benchmark price history is currently unavailable."
		return resp, nil
	}

	benchWindow := filterByStartDate(benchAll, startDate)
	if len(benchWindow) < 2 {
		resp.Warning = "Not enough benchmark observations for the selected date range."
		return resp, nil
	}
	resp.StartDate = benchWindow[0].Date
	resp.EndDate = benchWindow[len(benchWindow)-1].Date
	lastFetched := benchWindow[len(benchWindow)-1].FetchedAt

	// Aggregate ownership-scaled holdings by normalized ticker or cash.
	type tickerAgg struct {
		symbol string
		name   string
		mv     int64
	}
	var totalMV, cashMV int64
	var unpricedNoTicker int
	aggBySym := make(map[string]*tickerAgg)

	for _, h := range holdings {
		if h.MarketValueCents <= 0 {
			continue
		}
		totalMV += h.MarketValueCents
		if h.SecurityType == "cash" || h.AssetClass == "cash" {
			cashMV += h.MarketValueCents
			continue
		}
		if h.Ticker == nil {
			unpricedNoTicker++
			continue
		}
		sym, ok := NormalizeSymbol(*h.Ticker)
		if !ok {
			unpricedNoTicker++
			continue
		}
		if existing, exists := aggBySym[sym]; exists {
			existing.mv += h.MarketValueCents
		} else {
			aggBySym[sym] = &tickerAgg{symbol: sym, name: h.SecurityName, mv: h.MarketValueCents}
		}
	}

	syms := make([]string, 0, len(aggBySym))
	for sym := range aggBySym {
		syms = append(syms, sym)
	}
	sort.Strings(syms)

	type histRes struct {
		sym   string
		pts   []domain.MarketPricePoint
		stale bool
		err   error
	}
	jobs := make(chan string, len(syms))
	outcomes := make(chan histRes, len(syms))
	for _, sym := range syms {
		jobs <- sym
	}
	close(jobs)

	workers := fetchConcurrency
	if len(syms) < workers {
		workers = len(syms)
	}
	if workers > 0 {
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for sym := range jobs {
					pts, st, fErr := s.EnsureSymbolHistory(ctx, sym, minDays, false)
					outcomes <- histRes{sym: sym, pts: pts, stale: st, err: fErr}
				}
			}()
		}
		wg.Wait()
	}
	close(outcomes)

	pricesBySym := make(map[string][]domain.MarketPricePoint, len(syms))
	unpricedCount := unpricedNoTicker
	pricedCount := 0
	if cashMV > 0 {
		pricedCount++
	}
	pricedMV := cashMV

	for o := range outcomes {
		if o.stale {
			resp.Stale = true
		}
		if o.err != nil || len(o.pts) == 0 {
			unpricedCount++
			continue
		}
		if latestFetch := o.pts[len(o.pts)-1].FetchedAt; latestFetch > lastFetched {
			lastFetched = latestFetch
		}
		pricesBySym[o.sym] = o.pts
		pricedMV += aggBySym[o.sym].mv
		pricedCount++
	}

	resp.PricedHoldingCount = pricedCount
	resp.UnpricedHoldingCount = unpricedCount
	resp.LastFetchedAt = lastFetched
	if totalMV > 0 {
		resp.PricedCoveragePct = round1((float64(pricedMV) / float64(totalMV)) * 100)
	}

	if pricedMV <= 0 {
		resp.Warning = "No holdings with daily market quotes were available to chart."
		return resp, nil
	}

	endDate := benchWindow[len(benchWindow)-1].Date
	// Precompute implied units per ticker anchored to its latest close on or before endDate.
	type preparedTicker struct {
		sym       string
		name      string
		mv        int64
		units     float64
		pts       []domain.MarketPricePoint
		cursor    int
		lastPrice float64
		startPx   float64
		endPx     float64
		endDate   string
	}
	prepared := make([]*preparedTicker, 0, len(pricesBySym))
	for _, sym := range syms {
		pts := pricesBySym[sym]
		if len(pts) == 0 {
			continue
		}
		agg := aggBySym[sym]
		endPx := effectivePrice(pts[len(pts)-1])
		endPtDate := pts[len(pts)-1].Date
		for i := len(pts) - 1; i >= 0; i-- {
			if pts[i].Date <= endDate {
				endPx = effectivePrice(pts[i])
				endPtDate = pts[i].Date
				break
			}
		}
		if endPx <= 0 {
			continue
		}
		// Seed cursor and initial forward-filled price on or before benchWindow[0].Date.
		initPx := effectivePrice(pts[0])
		cursor := 0
		for cursor < len(pts) && pts[cursor].Date <= benchWindow[0].Date {
			initPx = effectivePrice(pts[cursor])
			cursor++
		}
		prepared = append(prepared, &preparedTicker{
			sym:       sym,
			name:      agg.name,
			mv:        agg.mv,
			units:     float64(agg.mv) / endPx,
			pts:       pts,
			cursor:    cursor,
			lastPrice: initPx,
			startPx:   initPx,
			endPx:     endPx,
			endDate:   endPtDate,
		})
	}

	benchStart := effectivePrice(benchWindow[0])
	if benchStart <= 0 {
		resp.Warning = "Invalid benchmark starting price."
		return resp, nil
	}

	series := make([]domain.BenchmarkSeriesPoint, 0, len(benchWindow))
	portVals := make([]float64, 0, len(benchWindow))
	benchVals := make([]float64, 0, len(benchWindow))

	var portStart float64
	for i, bp := range benchWindow {
		dayVal := float64(cashMV)
		for _, pt := range prepared {
			for pt.cursor < len(pt.pts) && pt.pts[pt.cursor].Date <= bp.Date {
				pt.lastPrice = effectivePrice(pt.pts[pt.cursor])
				pt.cursor++
			}
			dayVal += pt.units * pt.lastPrice
		}
		bPx := effectivePrice(bp)
		if i == 0 {
			portStart = dayVal
		}
		if portStart <= 0 {
			continue
		}
		pRet := ((dayVal / portStart) - 1) * 100
		bRet := ((bPx / benchStart) - 1) * 100
		portVals = append(portVals, dayVal)
		benchVals = append(benchVals, bPx)
		series = append(series, domain.BenchmarkSeriesPoint{
			Date:               bp.Date,
			PortfolioReturnPct: round2(pRet),
			BenchmarkReturnPct: round2(bRet),
			PortfolioGrowth10k: round2(10000 * (dayVal / portStart)),
			BenchmarkGrowth10k: round2(10000 * (bPx / benchStart)),
		})
	}

	if len(series) < 2 {
		resp.Warning = "Insufficient overlapping price history for benchmark comparison."
		return resp, nil
	}

	last := series[len(series)-1]
	resp.HasData = true
	resp.Series = series
	resp.PortfolioReturnPct = last.PortfolioReturnPct
	resp.BenchmarkReturnPct = last.BenchmarkReturnPct
	resp.AlphaPct = round2(last.PortfolioReturnPct - last.BenchmarkReturnPct)
	resp.PortfolioMaxDrawdownPct = round2(maxDrawdownPct(portVals))
	resp.BenchmarkMaxDrawdownPct = round2(maxDrawdownPct(benchVals))
	resp.PortfolioVolatilityPct = round2(annualizedVolPct(portVals))
	resp.BenchmarkVolatilityPct = round2(annualizedVolPct(benchVals))

	movers := make([]domain.BenchmarkHoldingMover, 0, len(prepared))
	for _, pt := range prepared {
		if pt.startPx <= 0 || pricedMV <= 0 {
			continue
		}
		movers = append(movers, domain.BenchmarkHoldingMover{
			Ticker:          pt.sym,
			SecurityName:    pt.name,
			WeightPct:       round1((float64(pt.mv) / float64(pricedMV)) * 100),
			PeriodReturnPct: round2(((pt.endPx / pt.startPx) - 1) * 100),
			PriceDate:       pt.endDate,
		})
	}
	sort.Slice(movers, func(i, j int) bool { return movers[i].WeightPct > movers[j].WeightPct })
	if len(movers) > 15 {
		movers = movers[:15]
	}
	resp.HoldingsPerformance = movers

	if resp.Stale {
		resp.Warning = "Showing cached market prices because live quote refresh is unavailable."
	}
	return resp, nil
}

func effectivePrice(pt domain.MarketPricePoint) float64 {
	if pt.AdjCloseMicros != nil && *pt.AdjCloseMicros > 0 {
		return float64(*pt.AdjCloseMicros)
	}
	return float64(pt.CloseMicros)
}

func filterByStartDate(pts []domain.MarketPricePoint, startDate string) []domain.MarketPricePoint {
	out := make([]domain.MarketPricePoint, 0, len(pts))
	for _, pt := range pts {
		if pt.Date >= startDate {
			out = append(out, pt)
		}
	}
	return out
}

func maxDrawdownPct(vals []float64) float64 {
	if len(vals) < 2 {
		return 0
	}
	peak := vals[0]
	maxDD := 0.0
	for _, v := range vals[1:] {
		if v > peak {
			peak = v
		}
		if peak > 0 {
			dd := ((v - peak) / peak) * 100
			if dd < maxDD {
				maxDD = dd
			}
		}
	}
	return maxDD
}

func annualizedVolPct(vals []float64) float64 {
	if len(vals) < 10 {
		return 0
	}
	rets := make([]float64, 0, len(vals)-1)
	for i := 1; i < len(vals); i++ {
		if vals[i-1] <= 0 || vals[i] <= 0 {
			continue
		}
		rets = append(rets, (vals[i]-vals[i-1])/vals[i-1])
	}
	if len(rets) < 9 {
		return 0
	}
	var sum float64
	for _, r := range rets {
		sum += r
	}
	mean := sum / float64(len(rets))
	var sq float64
	for _, r := range rets {
		d := r - mean
		sq += d * d
	}
	stdDev := math.Sqrt(sq / float64(len(rets)-1))
	return stdDev * math.Sqrt(252) * 100
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
