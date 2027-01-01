package mortgage

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"cashcache/internal/store"
)

const (
	defaultFREDBaseURL = "https://fred.stlouisfed.org/graph/fredgraph.csv"
	marketCacheKey     = "mortgage_market_rates_v1"
	marketCacheTTL     = 12 * time.Hour
	forceRefreshMinGap = 5 * time.Minute
	maxCSVBytes        = 512 * 1024
)

// RateSeriesPoint represents a single historical observation date and percentage rate.
type RateSeriesPoint struct {
	Date string  `json:"date"`
	Rate float64 `json:"rate"`
}

// BenchmarkRate summarizes a single FRED interest rate series with 1-week delta and 52-week range.
type BenchmarkRate struct {
	SeriesID        string            `json:"series_id"`
	Label           string            `json:"label"`
	CurrentPct      float64           `json:"current_pct"`
	PreviousPct     float64           `json:"previous_pct"`
	Change1WPct     float64           `json:"change_1w_pct"`
	Low52WPct       float64           `json:"low_52w_pct"`
	High52WPct      float64           `json:"high_52w_pct"`
	ObservationDate string            `json:"observation_date"`
	History         []RateSeriesPoint `json:"history"`
}

// MarketRates holds cached US mortgage benchmark rates and macro context.
type MarketRates struct {
	Source            string        `json:"source"`
	FetchedAt         string        `json:"fetched_at"`
	Rate30Y           BenchmarkRate `json:"rate_30y"`
	Rate15Y           BenchmarkRate `json:"rate_15y"`
	Treasury10Y       BenchmarkRate `json:"treasury_10y"`
	MortgageSpread10Y float64       `json:"mortgage_spread_10y"`
	MarketCondition   string        `json:"market_condition"`
	MarketSummary     string        `json:"market_summary"`
	Stale             bool          `json:"stale"`
	Warning           string        `json:"warning,omitempty"`
}

// ErrMarketRatesDisabled indicates live FRED mortgage rate lookups are turned off in Settings.
var ErrMarketRatesDisabled = errors.New("live mortgage rate lookups are disabled in Settings")

// Service fetches/caches benchmark mortgage rates and persists per-account loan profiles.
type Service struct {
	store           store.Store
	client          *http.Client
	baseURL         string
	logger          *slog.Logger
	forceRefreshGap time.Duration
	enabledChecker  func(ctx context.Context) bool
	mu              sync.Mutex
	fetching        bool
}

// NewService constructs a mortgage market and evaluation service.
func NewService(st store.Store, logger *slog.Logger) *Service {
	return &Service{
		store: st,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		baseURL:         defaultFREDBaseURL,
		logger:          logger,
		forceRefreshGap: forceRefreshMinGap,
	}
}

// SetBaseURL overrides the FRED CSV endpoint (primarily for unit/integration tests).
func (s *Service) SetBaseURL(u string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(u) != "" {
		s.baseURL = strings.TrimSpace(u)
	}
}

// SetEnabledChecker installs a callback controlling whether outbound FRED fetches are permitted.
func (s *Service) SetEnabledChecker(fn func(ctx context.Context) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabledChecker = fn
}

func (s *Service) isFetchEnabled(ctx context.Context) bool {
	s.mu.Lock()
	fn := s.enabledChecker
	s.mu.Unlock()
	if fn == nil {
		return true
	}
	return fn(ctx)
}

// GetMarketRates returns cached Freddie Mac PMMS 30Y/15Y and 10Y Treasury rates,
// refreshing from FRED when the 12-hour cache has expired or forceRefresh is true (respecting a 5-min cooldown).
// Network I/O runs without holding s.mu to prevent blocking concurrent readers.
func (s *Service) GetMarketRates(ctx context.Context, forceRefresh bool) (*MarketRates, error) {
	cached := s.loadCachedRates(ctx)
	if cached != nil {
		if t, err := time.Parse(time.RFC3339, cached.FetchedAt); err == nil {
			age := time.Since(t)
			if (!forceRefresh && age < marketCacheTTL) || (forceRefresh && age < s.forceRefreshGap) {
				cp := *cached
				cp.Stale = false
				cp.Warning = ""
				return &cp, nil
			}
		}
	}

	if !s.isFetchEnabled(ctx) {
		if cached != nil {
			cp := *cached
			cp.Stale = true
			cp.Warning = "Live FRED mortgage rate lookups are disabled in Settings."
			return &cp, nil
		}
		return nil, ErrMarketRatesDisabled
	}

	s.mu.Lock()
	if s.fetching {
		s.mu.Unlock()
		if cached != nil {
			cp := *cached
			cp.Stale = false
			return &cp, nil
		}
		return nil, errors.New("market rate refresh already in progress")
	}
	s.fetching = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.fetching = false
		s.mu.Unlock()
	}()

	fresh, err := s.fetchMarketRates(ctx)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed fetching FRED mortgage rates", "error", err)
		}
		if cached != nil {
			cp := *cached
			cp.Stale = true
			cp.Warning = "Using previously cached market rates because live FRED fetch failed."
			return &cp, nil
		}
		return nil, fmt.Errorf("fetch market mortgage rates: %w", err)
	}

	if sErr := store.SetSettingJSON(ctx, s.store, marketCacheKey, fresh); sErr != nil && s.logger != nil {
		s.logger.Warn("failed caching mortgage market rates", "error", sErr)
	}
	return fresh, nil
}

func (s *Service) loadCachedRates(ctx context.Context) *MarketRates {
	out, ok, err := store.GetSettingJSON[MarketRates](ctx, s.store, marketCacheKey)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed reading cached mortgage market rates", "error", err)
		}
		return nil
	}
	if !ok || out.Rate30Y.CurrentPct <= 0 {
		return nil
	}
	return &out
}

func (s *Service) fetchMarketRates(ctx context.Context) (*MarketRates, error) {
	cosd := time.Now().UTC().AddDate(0, -14, 0).Format("2006-01-02")

	type fetchResult struct {
		series string
		points []RateSeriesPoint
		err    error
	}

	seriesList := []string{"MORTGAGE30US", "MORTGAGE15US", "DGS10"}
	results := make(chan fetchResult, len(seriesList))
	var wg sync.WaitGroup
	for _, id := range seriesList {
		wg.Add(1)
		go func(seriesID string) {
			defer wg.Done()
			pts, err := s.fetchSeries(ctx, seriesID, cosd)
			results <- fetchResult{series: seriesID, points: pts, err: err}
		}(id)
	}
	wg.Wait()
	close(results)

	byID := make(map[string][]RateSeriesPoint, len(seriesList))
	errs := make(map[string]error, len(seriesList))
	for res := range results {
		if res.err != nil {
			errs[res.series] = res.err
		} else {
			byID[res.series] = res.points
		}
	}

	if err := errs["MORTGAGE30US"]; err != nil {
		return nil, fmt.Errorf("MORTGAGE30US: %w", err)
	}
	if err := errs["MORTGAGE15US"]; err != nil {
		return nil, fmt.Errorf("MORTGAGE15US: %w", err)
	}

	rate30 := buildWeeklyBenchmark("MORTGAGE30US", "30-Year Fixed", byID["MORTGAGE30US"])
	rate15 := buildWeeklyBenchmark("MORTGAGE15US", "15-Year Fixed", byID["MORTGAGE15US"])

	var treasury10 BenchmarkRate
	if pts := byID["DGS10"]; len(pts) > 0 {
		treasury10 = buildDailyTreasuryBenchmark("DGS10", "10-Year Treasury", pts)
	}

	spread := 0.0
	if rate30.CurrentPct > 0 && treasury10.CurrentPct > 0 {
		spread = round2(rate30.CurrentPct - treasury10.CurrentPct)
	}

	condition, summary := classifyMarketCondition(rate30, spread)
	return &MarketRates{
		Source:            "Freddie Mac PMMS & U.S. Treasury via FRED",
		FetchedAt:         time.Now().UTC().Format(time.RFC3339),
		Rate30Y:           rate30,
		Rate15Y:           rate15,
		Treasury10Y:       treasury10,
		MortgageSpread10Y: spread,
		MarketCondition:   condition,
		MarketSummary:     summary,
		Stale:             false,
	}, nil
}

func (s *Service) fetchSeries(ctx context.Context, seriesID, cosd string) ([]RateSeriesPoint, error) {
	u, err := url.Parse(s.baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	q := u.Query()
	q.Set("id", seriesID)
	q.Set("cosd", cosd)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CashCache/1.0 (+self-hosted)")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	pts, err := parseFREDCSV(io.LimitReader(resp.Body, maxCSVBytes))
	if err != nil {
		return nil, err
	}
	if len(pts) == 0 {
		return nil, errors.New("no valid observations returned")
	}
	return pts, nil
}

func parseFREDCSV(r io.Reader) ([]RateSeriesPoint, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse csv: %w", err)
	}
	pts := make([]RateSeriesPoint, 0, len(rows))
	for i, row := range rows {
		if i == 0 || len(row) < 2 {
			continue
		}
		dateStr := strings.TrimSpace(row[0])
		valStr := strings.TrimSpace(row[1])
		if dateStr == "" || valStr == "" || valStr == "." {
			continue
		}
		if _, err := time.Parse("2006-01-02", dateStr); err != nil {
			continue
		}
		val, err := strconv.ParseFloat(valStr, 64)
		if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
			continue
		}
		pts = append(pts, RateSeriesPoint{
			Date: dateStr,
			Rate: round2(val),
		})
	}
	return pts, nil
}

func buildWeeklyBenchmark(seriesID, label string, pts []RateSeriesPoint) BenchmarkRate {
	if len(pts) == 0 {
		return BenchmarkRate{SeriesID: seriesID, Label: label, History: []RateSeriesPoint{}}
	}
	window := pts
	if len(window) > 52 {
		window = pts[len(pts)-52:]
	}
	cur := window[len(window)-1]
	prev := cur
	if len(window) >= 2 {
		prev = window[len(window)-2]
	}
	low, high := window[0].Rate, window[0].Rate
	for _, p := range window[1:] {
		if p.Rate < low {
			low = p.Rate
		}
		if p.Rate > high {
			high = p.Rate
		}
	}
	hist := make([]RateSeriesPoint, len(window))
	copy(hist, window)
	return BenchmarkRate{
		SeriesID:        seriesID,
		Label:           label,
		CurrentPct:      cur.Rate,
		PreviousPct:     prev.Rate,
		Change1WPct:     round2(cur.Rate - prev.Rate),
		Low52WPct:       low,
		High52WPct:      high,
		ObservationDate: cur.Date,
		History:         hist,
	}
}

func buildDailyTreasuryBenchmark(seriesID, label string, pts []RateSeriesPoint) BenchmarkRate {
	if len(pts) == 0 {
		return BenchmarkRate{SeriesID: seriesID, Label: label, History: []RateSeriesPoint{}}
	}
	cur := pts[len(pts)-1]
	prevIdx := len(pts) - 6 // ~5 trading days ago
	if prevIdx < 0 {
		prevIdx = 0
	}
	prev := pts[prevIdx]

	// Downsample to last observation per ISO week for sparkline/history.
	weekly := make([]RateSeriesPoint, 0, 56)
	lastKey := ""
	for _, p := range pts {
		t, err := time.Parse("2006-01-02", p.Date)
		if err != nil {
			continue
		}
		yr, wk := t.ISOWeek()
		key := fmt.Sprintf("%04d-W%02d", yr, wk)
		if key == lastKey && len(weekly) > 0 {
			weekly[len(weekly)-1] = p
		} else {
			weekly = append(weekly, p)
			lastKey = key
		}
	}
	if len(weekly) > 52 {
		weekly = weekly[len(weekly)-52:]
	}

	low, high := weekly[0].Rate, weekly[0].Rate
	for _, p := range weekly[1:] {
		if p.Rate < low {
			low = p.Rate
		}
		if p.Rate > high {
			high = p.Rate
		}
	}

	return BenchmarkRate{
		SeriesID:        seriesID,
		Label:           label,
		CurrentPct:      cur.Rate,
		PreviousPct:     prev.Rate,
		Change1WPct:     round2(cur.Rate - prev.Rate),
		Low52WPct:       low,
		High52WPct:      high,
		ObservationDate: cur.Date,
		History:         weekly,
	}
}

func classifyMarketCondition(rate30 BenchmarkRate, spread10Y float64) (string, string) {
	span := rate30.High52WPct - rate30.Low52WPct
	pos := 0.5
	if span > 0.01 {
		pos = (rate30.CurrentPct - rate30.Low52WPct) / span
	}

	var condition string
	var summary string
	switch {
	case pos <= 0.25:
		condition = "favorable"
		summary = fmt.Sprintf("30Y rates (%.2f%%) sit near the bottom of their 52-week range (%.2f%%–%.2f%%).", rate30.CurrentPct, rate30.Low52WPct, rate30.High52WPct)
	case pos >= 0.75:
		condition = "elevated"
		summary = fmt.Sprintf("30Y rates (%.2f%%) sit near the top of their 52-week range (%.2f%%–%.2f%%).", rate30.CurrentPct, rate30.Low52WPct, rate30.High52WPct)
	default:
		condition = "normal"
		summary = fmt.Sprintf("30Y rates (%.2f%%) sit mid-range within the past 52 weeks (%.2f%%–%.2f%%).", rate30.CurrentPct, rate30.Low52WPct, rate30.High52WPct)
	}

	if spread10Y > 2.35 {
		summary += fmt.Sprintf(" Mortgage–10Y Treasury spread is wide at %.2f%%, suggesting room for rates to ease if spreads normalize.", spread10Y)
	} else if spread10Y > 0 {
		summary += fmt.Sprintf(" Mortgage–10Y Treasury spread is %.2f%%.", spread10Y)
	}
	return condition, summary
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
