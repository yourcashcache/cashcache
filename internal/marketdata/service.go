package marketdata

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const (
	defaultManualCooldown   = 60 * time.Second
	defaultFreshnessTTL     = 4 * time.Hour
	maxSymbolsPerRefresh    = 100
	fetchConcurrency        = 4
	expenseRatioCacheKey    = "expense_ratio_cache_v1"
	expenseRatioPositiveTTL = 30 * 24 * time.Hour
	expenseRatioNegativeTTL = 7 * 24 * time.Hour
	erFetchConcurrency      = 3
)

// CachedExpenseRatio stores a fetched fund expense ratio (or negative cache miss) in app_settings.
type CachedExpenseRatio struct {
	ExpenseRatioPct *float64 `json:"expense_ratio_pct,omitempty"`
	FetchedAt       string   `json:"fetched_at"`
	Source          string   `json:"source"` // "yahoo" | "none"
}

// Service coordinates cached market quote lookups, scheduled refreshes, and benchmark comparisons.
type Service struct {
	store          store.Store
	client         *Client
	logger         *slog.Logger
	enabled        bool
	manualCooldown time.Duration
	freshnessTTL   time.Duration

	mu                sync.Mutex
	refreshing        bool
	lastManualRefresh time.Time
	prefsLoader       func(ctx context.Context) (quotesEnabled bool, expenseRatiosEnabled bool)
}

// NewService constructs a market data service backed by store.Store.
func NewService(st store.Store, logger *slog.Logger, enabled bool) *Service {
	return &Service{
		store:          st,
		client:         NewClient(),
		logger:         logger,
		enabled:        enabled,
		manualCooldown: defaultManualCooldown,
		freshnessTTL:   defaultFreshnessTTL,
	}
}

// Enabled reports whether live outbound quote fetching is enabled by host environment config.
func (s *Service) Enabled() bool {
	return s.enabled
}

// SetPrefsLoader installs a dynamic callback returning runtime owner toggles for
// market quotes and fund expense-ratio lookups.
func (s *Service) SetPrefsLoader(fn func(ctx context.Context) (quotesEnabled bool, expenseRatiosEnabled bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prefsLoader = fn
}

func (s *Service) quotesEnabled(ctx context.Context) bool {
	if !s.enabled {
		return false
	}
	s.mu.Lock()
	loader := s.prefsLoader
	s.mu.Unlock()
	if loader == nil {
		return true
	}
	q, _ := loader(ctx)
	return q
}

func (s *Service) expenseRatiosEnabled(ctx context.Context) bool {
	if !s.enabled {
		return false
	}
	s.mu.Lock()
	loader := s.prefsLoader
	s.mu.Unlock()
	if loader == nil {
		return true
	}
	_, er := loader(ctx)
	return er
}

// SetBaseURL overrides the Yahoo Finance endpoint (for deterministic tests).
func (s *Service) SetBaseURL(u string) {
	s.client.SetBaseURL(u)
}

// SetManualCooldown overrides the manual refresh cooldown (for tests).
func (s *Service) SetManualCooldown(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.manualCooldown = d
}

// LookupQuote fetches a fresh quote for a ticker symbol (or falls back to cache when disabled).
func (s *Service) LookupQuote(ctx context.Context, rawSymbol string) (*domain.QuoteLookupResult, error) {
	return s.LookupQuoteWithType(ctx, rawSymbol, "")
}

// LookupQuoteWithType fetches a fresh quote using an optional security-type hint
// ("crypto" or "commodity") so bare symbols like SOL normalize to SOL-USD without stock collisions.
func (s *Service) LookupQuoteWithType(ctx context.Context, rawSymbol, securityTypeHint string) (*domain.QuoteLookupResult, error) {
	hint := strings.ToLower(strings.TrimSpace(securityTypeHint))
	sym, ok := NormalizeMarketSymbol(rawSymbol, hint)
	if !ok {
		return nil, fmt.Errorf("invalid ticker symbol %q", rawSymbol)
	}

	defaultSecType := "other"
	defaultAssetClass := "unclassified"
	if hint == "crypto" {
		defaultSecType = "crypto"
		defaultAssetClass = "crypto"
	} else if hint == "commodity" {
		defaultSecType = "commodity"
		defaultAssetClass = "alternatives"
	}

	if !s.quotesEnabled(ctx) {
		cached, err := s.store.GetLatestMarketPrice(ctx, sym)
		if err != nil {
			if !s.enabled {
				return nil, errors.New("market data lookups are disabled (set MARKET_DATA_ENABLED=true)")
			}
			return nil, errors.New("live market quote lookups are disabled in Settings")
		}
		return &domain.QuoteLookupResult{
			Symbol:       sym,
			Name:         sym,
			SecurityType: defaultSecType,
			AssetClass:   defaultAssetClass,
			Currency:     cached.Currency,
			PriceMicros:  cached.CloseMicros,
			PriceDate:    cached.Date,
			Source:       cached.Source + "_cache",
		}, nil
	}

	meta, pts, err := s.client.FetchChart(ctx, sym, "5d")
	if err != nil {
		return nil, err
	}
	if len(pts) > 0 {
		if uErr := s.store.UpsertMarketPrices(ctx, pts); uErr != nil && s.logger != nil {
			s.logger.Warn("failed caching looked-up quote", "symbol", sym, "error", uErr)
		}
	}

	if meta.SecurityType == "other" && hint != "" {
		meta.SecurityType = defaultSecType
		if meta.AssetClass == "unclassified" {
			meta.AssetClass = defaultAssetClass
		}
	}

	var priceMicros, prevMicros int64
	var priceDate string
	if len(pts) > 0 {
		last := pts[len(pts)-1]
		priceMicros = last.CloseMicros
		priceDate = last.Date
		if len(pts) >= 2 {
			prevMicros = pts[len(pts)-2].CloseMicros
		}
	}
	if meta.RegularMarketPrice > 0 {
		priceMicros = int64(math.Round(meta.RegularMarketPrice * 1_000_000))
		if priceDate == "" {
			priceDate = domain.TodayISO()
		}
	}
	if prevMicros == 0 && meta.PreviousClose > 0 {
		prevMicros = int64(math.Round(meta.PreviousClose * 1_000_000))
	}

	var dayChangePct float64
	if prevMicros > 0 && priceMicros > 0 {
		dayChangePct = math.Round(((float64(priceMicros-prevMicros)/float64(prevMicros))*100)*100) / 100
	}

	return &domain.QuoteLookupResult{
		Symbol:              sym,
		Name:                meta.Name,
		SecurityType:        meta.SecurityType,
		AssetClass:          meta.AssetClass,
		Currency:            meta.Currency,
		PriceMicros:         priceMicros,
		PreviousCloseMicros: prevMicros,
		DayChangePct:        dayChangePct,
		PriceDate:           priceDate,
		Source:              "yahoo",
	}, nil
}

// EnsureSymbolHistory returns cached daily prices for symbol, fetching from Yahoo when missing/stale/short.
// Returns (points, stale, error). When fetch fails but cached data exists, returns cached data with stale=true.
func (s *Service) EnsureSymbolHistory(ctx context.Context, rawSymbol string, minDays int, force bool) ([]domain.MarketPricePoint, bool, error) {
	sym, ok := NormalizeSymbol(rawSymbol)
	if !ok {
		return nil, false, fmt.Errorf("invalid symbol %q", rawSymbol)
	}

	cached, err := s.store.ListMarketPrices(ctx, sym, "")
	if err != nil {
		return nil, false, err
	}

	needFetch := force || len(cached) == 0
	if !needFetch && len(cached) > 0 {
		latest := cached[len(cached)-1]
		if t, pErr := time.Parse(time.RFC3339, latest.FetchedAt); pErr != nil || time.Since(t) > s.freshnessTTL {
			needFetch = true
		}
		if minDays > 0 && len(cached) < 200 {
			cutoff := time.Now().UTC().AddDate(0, 0, -minDays).Format("2006-01-02")
			if cached[0].Date > cutoff {
				// Only refetch 2y if we haven't already fetched recently (prevents thrashing newly IPO'd tickers).
				if t, pErr := time.Parse(time.RFC3339, latest.FetchedAt); pErr != nil || time.Since(t) > 24*time.Hour {
					needFetch = true
				}
			}
		}
	}

	quotesOn := s.quotesEnabled(ctx)
	if !needFetch || !quotesOn {
		return cached, !quotesOn && len(cached) > 0, nil
	}

	rangeParam := "1mo"
	if len(cached) < 200 {
		rangeParam = "2y"
	}
	_, pts, fetchErr := s.client.FetchChart(ctx, sym, rangeParam)
	if fetchErr != nil {
		if len(cached) > 0 {
			if s.logger != nil {
				s.logger.Warn("using stale cached market prices", "symbol", sym, "error", fetchErr)
			}
			return cached, true, nil
		}
		return nil, false, fetchErr
	}

	if len(pts) > 0 {
		if uErr := s.store.UpsertMarketPrices(ctx, pts); uErr != nil {
			if len(cached) > 0 {
				return cached, true, nil
			}
			return nil, false, uErr
		}
		updated, lErr := s.store.ListMarketPrices(ctx, sym, "")
		if lErr == nil {
			return updated, false, nil
		}
		return pts, false, nil
	}
	return cached, false, nil
}

// RefreshPortfolioAndBenchmarks fetches quotes for all non-cash portfolio tickers plus ^GSPC,
// updates securities.latest_price_micros, and updates manual holding snapshots + manual investment
// account balance snapshots without ever dropping unquoted holdings or mutating provider holdings.
func (s *Service) RefreshPortfolioAndBenchmarks(ctx context.Context, force bool) (*domain.QuoteRefreshResult, error) {
	now := time.Now().UTC()
	res := &domain.QuoteRefreshResult{
		Enabled:   s.enabled,
		FetchedAt: now.Format(time.RFC3339),
	}
	quotesOn := s.quotesEnabled(ctx)
	erOn := s.expenseRatiosEnabled(ctx)
	if !quotesOn && !erOn {
		return res, nil
	}

	s.mu.Lock()
	if force && !s.lastManualRefresh.IsZero() && s.manualCooldown > 0 && time.Since(s.lastManualRefresh) < s.manualCooldown {
		res.SkippedCooldown = true
		res.FetchedAt = s.lastManualRefresh.Format(time.RFC3339)
		s.mu.Unlock()
		return res, nil
	}
	if s.refreshing {
		s.mu.Unlock()
		return res, nil
	}
	s.refreshing = true
	if force {
		s.lastManualRefresh = now
	}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.refreshing = false
		s.mu.Unlock()
	}()

	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		return nil, fmt.Errorf("list holdings for quote refresh: %w", err)
	}
	if erOn {
		fundSeen := make(map[string]bool)
		fundTickers := make([]string, 0)
		for _, h := range holdings {
			if h.SecurityType == "cash" || h.AssetClass == "cash" || h.SecurityType == "equity" || h.SecurityType == "crypto" || h.SecurityType == "commodity" || h.Ticker == nil {
				continue
			}
			if sym, ok := NormalizeSymbol(*h.Ticker); ok && !fundSeen[sym] {
				fundSeen[sym] = true
				fundTickers = append(fundTickers, sym)
			}
		}
		if len(fundTickers) > 0 {
			_ = s.EnsureExpenseRatios(ctx, fundTickers, force)
		}
	}
	if !quotesOn {
		return res, nil
	}
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts for quote refresh: %w", err)
	}
	accByID := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		accByID[a.ID] = a
	}

	seen := make(map[string]bool)
	symbols := make([]string, 0, len(holdings)+1)
	addSym := func(raw, secType string) {
		if len(symbols) >= maxSymbolsPerRefresh {
			return
		}
		if sym, ok := NormalizeMarketSymbol(raw, secType); ok && !seen[sym] {
			seen[sym] = true
			symbols = append(symbols, sym)
		}
	}

	addSym("^GSPC", "")
	for _, h := range holdings {
		if h.SecurityType == "cash" || h.AssetClass == "cash" || h.Ticker == nil {
			continue
		}
		addSym(*h.Ticker, h.SecurityType)
	}

	type fetchOutcome struct {
		symbol string
		latest *domain.MarketPricePoint
		err    error
	}
	jobs := make(chan string, len(symbols))
	results := make(chan fetchOutcome, len(symbols))
	for _, sym := range symbols {
		jobs <- sym
	}
	close(jobs)

	workers := fetchConcurrency
	if len(symbols) < workers {
		workers = len(symbols)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sym := range jobs {
				pts, stale, fErr := s.EnsureSymbolHistory(ctx, sym, 365, force)
				if fErr != nil {
					results <- fetchOutcome{symbol: sym, err: fErr}
					continue
				}
				if len(pts) == 0 || stale {
					if stale {
						results <- fetchOutcome{symbol: sym, latest: &pts[len(pts)-1]}
					} else {
						results <- fetchOutcome{symbol: sym, err: errors.New("no quote observations")}
					}
					continue
				}
				last := pts[len(pts)-1]
				results <- fetchOutcome{symbol: sym, latest: &last}
			}
		}()
	}
	wg.Wait()
	close(results)

	latestBySym := make(map[string]domain.MarketPricePoint, len(symbols))
	failed := make([]string, 0)
	for out := range results {
		if out.err != nil {
			failed = append(failed, out.symbol)
			if s.logger != nil {
				s.logger.Warn("market quote refresh failed for symbol", "symbol", out.symbol, "error", out.err)
			}
			continue
		}
		if out.latest != nil {
			latestBySym[out.symbol] = *out.latest
			res.RefreshedSymbols++
			if out.symbol != "^GSPC" {
				_ = s.store.UpdateSecurityPrice(ctx, out.symbol, out.latest.CloseMicros, out.latest.Date)
			}
		}
	}
	if len(failed) > 0 {
		res.FailedSymbols = failed
	}

	// Group latest holdings by account_id to enforce strict carry-forward on manual accounts.
	byAccount := make(map[string][]domain.HoldingView)
	for _, h := range holdings {
		byAccount[h.AccountID] = append(byAccount[h.AccountID], h)
	}

	today := domain.TodayISO()
	for accID, accHoldings := range byAccount {
		acc, hasAcc := accByID[accID]
		if !hasAcc || len(accHoldings) == 0 {
			continue
		}

		allManual := true
		anyQuotedManual := false
		maxExistingDate := ""
		for _, h := range accHoldings {
			if h.SnapshotDate > maxExistingDate {
				maxExistingDate = h.SnapshotDate
			}
			if h.Source != "manual" {
				allManual = false
			}
			if h.Source == "manual" && h.Ticker != nil && h.QuantityMicros > 0 && h.SecurityType != "cash" && h.AssetClass != "cash" {
				if sym, ok := NormalizeMarketSymbol(*h.Ticker, h.SecurityType); ok {
					if _, hasQ := latestBySym[sym]; hasQ {
						anyQuotedManual = true
					}
				}
			}
		}

		if !anyQuotedManual {
			continue
		}

		isManualAccount := acc.ConnectionID == nil
		if isManualAccount && allManual {
			// Case 1: Pure manual account. Advance snapshot date to max(today, maxExistingDate) and
			// carry forward EVERY holding (including unquoted & cash) so none disappear from ListLatestHoldings.
			targetDate := today
			if maxExistingDate > targetDate {
				targetDate = maxExistingDate
			}
			var totalMV int64
			accUpdated := 0
			for _, h := range accHoldings {
				priceMicros := h.PriceMicros
				mvCents := h.MarketValueCents
				if h.Ticker != nil && h.QuantityMicros > 0 && h.SecurityType != "cash" && h.AssetClass != "cash" {
					if sym, ok := NormalizeMarketSymbol(*h.Ticker, h.SecurityType); ok {
						if q, hasQ := latestBySym[sym]; hasQ && q.CloseMicros > 0 {
							priceMicros = q.CloseMicros
							mvCents = int64(math.Round((float64(h.QuantityMicros) * float64(priceMicros)) / 1e10))
							accUpdated++
						}
					}
				}
				if uErr := s.store.UpsertManualHoldingSnapshot(
					ctx, accID, h.SecurityID, targetDate,
					h.QuantityMicros, priceMicros, mvCents, h.CostBasisCents,
				); uErr != nil {
					if s.logger != nil {
						s.logger.Warn("failed updating manual holding snapshot", "account_id", accID, "security_id", h.SecurityID, "error", uErr)
					}
					continue
				}
				totalMV += mvCents
			}
			if accUpdated > 0 {
				res.UpdatedHoldings += accUpdated
				if domain.IsHoldingsAccount(acc) {
					if _, bErr := s.store.RecordBalanceSnapshot(ctx, accID, targetDate, totalMV, "manual"); bErr == nil {
						res.UpdatedAccounts++
					}
				}
			}
		} else {
			// Case 2: Connected or mixed account. Never advance MAX(snapshot_date); update manual rows in place only.
			for _, h := range accHoldings {
				if h.Source != "manual" || h.Ticker == nil || h.QuantityMicros <= 0 || h.SecurityType == "cash" || h.AssetClass == "cash" {
					continue
				}
				sym, ok := NormalizeMarketSymbol(*h.Ticker, h.SecurityType)
				if !ok {
					continue
				}
				q, hasQ := latestBySym[sym]
				if !hasQ || q.CloseMicros <= 0 {
					continue
				}
				mvCents := int64(math.Round((float64(h.QuantityMicros) * float64(q.CloseMicros)) / 1e10))
				if uErr := s.store.UpsertManualHoldingSnapshot(
					ctx, accID, h.SecurityID, h.SnapshotDate,
					h.QuantityMicros, q.CloseMicros, mvCents, h.CostBasisCents,
				); uErr == nil {
					res.UpdatedHoldings++
				}
			}
		}
	}

	return res, nil
}

// ClearExpenseRatioCache removes all cached Yahoo fund expense ratios from app_settings.
func (s *Service) ClearExpenseRatioCache(ctx context.Context) error {
	return store.SetSettingJSON(ctx, s.store, expenseRatioCacheKey, map[string]CachedExpenseRatio{})
}

// LoadExpenseRatioCache returns cached Yahoo expense ratio percentages keyed by uppercase ticker.
func (s *Service) LoadExpenseRatioCache(ctx context.Context) map[string]float64 {
	raw, ok, err := store.GetSettingJSON[map[string]CachedExpenseRatio](ctx, s.store, expenseRatioCacheKey)
	if err != nil || !ok || len(raw) == 0 {
		return map[string]float64{}
	}
	out := make(map[string]float64, len(raw))
	for sym, entry := range raw {
		if entry.ExpenseRatioPct != nil {
			out[sym] = *entry.ExpenseRatioPct
		}
	}
	return out
}

// EnsureExpenseRatios returns cached expense ratios for rawSymbols, fetching missing or expired
// fundProfile entries from Yahoo Finance when live lookups are enabled.
func (s *Service) EnsureExpenseRatios(ctx context.Context, rawSymbols []string, force bool) map[string]float64 {
	cache, ok, err := store.GetSettingJSON[map[string]CachedExpenseRatio](ctx, s.store, expenseRatioCacheKey)
	if err != nil || !ok || cache == nil {
		cache = make(map[string]CachedExpenseRatio)
	}

	toMap := func(c map[string]CachedExpenseRatio) map[string]float64 {
		out := make(map[string]float64, len(c))
		for sym, entry := range c {
			if entry.ExpenseRatioPct != nil {
				out[sym] = *entry.ExpenseRatioPct
			}
		}
		return out
	}

	if !s.expenseRatiosEnabled(ctx) || len(rawSymbols) == 0 {
		return toMap(cache)
	}

	now := time.Now().UTC()
	seen := make(map[string]bool, len(rawSymbols))
	need := make([]string, 0, len(rawSymbols))
	for _, raw := range rawSymbols {
		sym, valid := NormalizeSymbol(raw)
		if !valid || seen[sym] {
			continue
		}
		seen[sym] = true
		if !force {
			if entry, exists := cache[sym]; exists {
				ttl := expenseRatioNegativeTTL
				if entry.ExpenseRatioPct != nil {
					ttl = expenseRatioPositiveTTL
				}
				if ts, pErr := time.Parse(time.RFC3339, entry.FetchedAt); pErr == nil && now.Sub(ts) < ttl {
					continue
				}
			}
		}
		need = append(need, sym)
	}

	if len(need) == 0 {
		return toMap(cache)
	}

	type erOutcome struct {
		sym   string
		pct   float64
		found bool
		err   error
	}
	jobs := make(chan string, len(need))
	results := make(chan erOutcome, len(need))
	for _, sym := range need {
		jobs <- sym
	}
	close(jobs)

	workers := erFetchConcurrency
	if len(need) < workers {
		workers = len(need)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sym := range jobs {
				fCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				pct, found, fErr := s.client.FetchExpenseRatio(fCtx, sym)
				cancel()
				results <- erOutcome{sym: sym, pct: pct, found: found, err: fErr}
			}
		}()
	}
	wg.Wait()
	close(results)

	fetchedAt := now.Format(time.RFC3339)
	dirty := false
	for out := range results {
		if out.err != nil {
			if s.logger != nil {
				s.logger.Warn("expense ratio lookup failed", "symbol", out.sym, "error", out.err)
			}
			continue
		}
		if out.found {
			v := out.pct
			cache[out.sym] = CachedExpenseRatio{
				ExpenseRatioPct: &v,
				FetchedAt:       fetchedAt,
				Source:          "yahoo",
			}
			dirty = true
		} else {
			cache[out.sym] = CachedExpenseRatio{
				FetchedAt: fetchedAt,
				Source:    "none",
			}
			dirty = true
		}
	}

	if dirty {
		if pErr := store.SetSettingJSON(ctx, s.store, expenseRatioCacheKey, cache); pErr != nil && s.logger != nil {
			s.logger.Warn("failed persisting expense ratio cache", "error", pErr)
		}
	}

	return toMap(cache)
}
