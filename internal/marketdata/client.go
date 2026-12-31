package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/providers"
)

const (
	DefaultBaseURL  = "https://query1.finance.yahoo.com"
	FallbackBaseURL = "https://query2.finance.yahoo.com"
	maxChartBytes   = 2 << 20 // 2 MiB
	userAgentHeader = "Mozilla/5.0 (compatible; CashCache/1.0)"
)

var validSymbolRe = regexp.MustCompile(`^[A-Z0-9^.=-]{1,20}$`)

// SupportedBenchmarks defines the curated benchmark indices/ETFs exposed in the UI and API.
var SupportedBenchmarks = []domain.BenchmarkOption{
	{Symbol: "^GSPC", Label: "S&P 500"},
	{Symbol: "VTI", Label: "Total US Stock Market (VTI)"},
	{Symbol: "QQQ", Label: "Nasdaq-100 (QQQ)"},
	{Symbol: "VT", Label: "Total World Stock (VT)"},
	{Symbol: "BND", Label: "Total US Bond Market (BND)"},
}

// IsSupportedBenchmark validates a requested benchmark symbol against SupportedBenchmarks.
func IsSupportedBenchmark(raw string) (domain.BenchmarkOption, bool) {
	sym := strings.ToUpper(strings.TrimSpace(raw))
	for _, opt := range SupportedBenchmarks {
		if opt.Symbol == sym {
			return opt, true
		}
	}
	return domain.BenchmarkOption{}, false
}

// NormalizeSymbol uppercases and validates a market ticker symbol, rejecting cash sentinels.
func NormalizeSymbol(raw string) (string, bool) {
	sym := strings.ToUpper(strings.TrimSpace(raw))
	if sym == "" || strings.Contains(sym, "..") || !validSymbolRe.MatchString(sym) {
		return "", false
	}
	switch sym {
	case "USD", "CUR:USD", "CASH", "CASHUSD":
		return "", false
	}
	if strings.HasPrefix(sym, "CUR:") {
		return "", false
	}
	return sym, true
}

// ChartMeta captures normalized metadata from a Yahoo Finance v8 chart response.
type ChartMeta struct {
	Symbol               string
	Name                 string
	InstrumentType       string
	SecurityType         string
	AssetClass           string
	Currency             string
	ExchangeTimezoneName string
	RegularMarketPrice   float64
	PreviousClose        float64
	RegularMarketTime    int64
}

// Client fetches historical OHLCV close quotes from the keyless Yahoo Finance v8 chart API.
type Client struct {
	mu          sync.RWMutex
	httpClient  *http.Client
	baseURL     string
	fallbackURL string
}

// NewClient constructs a market data HTTP client pointed at Yahoo Finance.
func NewClient() *Client {
	return &Client{
		httpClient:  &http.Client{Timeout: 10 * time.Second},
		baseURL:     DefaultBaseURL,
		fallbackURL: FallbackBaseURL,
	}
}

// SetBaseURL overrides the endpoint (used in tests) and disables the public fallback URL.
func (c *Client) SetBaseURL(u string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	trimmed := strings.TrimRight(strings.TrimSpace(u), "/")
	if trimmed != "" {
		c.baseURL = trimmed
		c.fallbackURL = ""
	}
}

func (c *Client) endpoints() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []string{c.baseURL}
	if c.fallbackURL != "" && c.fallbackURL != c.baseURL {
		out = append(out, c.fallbackURL)
	}
	return out
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Currency             string  `json:"currency"`
				Symbol               string  `json:"symbol"`
				ShortName            string  `json:"shortName"`
				LongName             string  `json:"longName"`
				InstrumentType       string  `json:"instrumentType"`
				ExchangeTimezoneName string  `json:"exchangeTimezoneName"`
				RegularMarketPrice   float64 `json:"regularMarketPrice"`
				RegularMarketTime    int64   `json:"regularMarketTime"`
				PreviousClose        float64 `json:"previousClose"`
				ChartPreviousClose   float64 `json:"chartPreviousClose"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
				AdjClose []struct {
					AdjClose []*float64 `json:"adjclose"`
				} `json:"adjclose"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// FetchChart queries Yahoo Finance v8 chart data for symbol over rangeParam (e.g. "5d", "1mo", "2y").
func (c *Client) FetchChart(ctx context.Context, rawSymbol, rangeParam string) (*ChartMeta, []domain.MarketPricePoint, error) {
	sym, ok := NormalizeSymbol(rawSymbol)
	if !ok {
		return nil, nil, fmt.Errorf("invalid symbol %q", rawSymbol)
	}
	if strings.TrimSpace(rangeParam) == "" {
		rangeParam = "1mo"
	}

	var lastErr error
	for _, base := range c.endpoints() {
		meta, pts, err := c.fetchFromBase(ctx, base, sym, rangeParam)
		if err == nil {
			return meta, pts, nil
		}
		lastErr = err
		// Do not retry on caller cancellation or explicit symbol-not-found errors.
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrSymbolNotFound) {
			return nil, nil, err
		}
	}
	return nil, nil, lastErr
}

// ErrSymbolNotFound indicates the upstream quote provider returned no data for a ticker.
var ErrSymbolNotFound = errors.New("symbol not found")

func (c *Client) fetchFromBase(ctx context.Context, base, sym, rangeParam string) (*ChartMeta, []domain.MarketPricePoint, error) {
	u, err := url.Parse(base + "/v8/finance/chart/" + url.PathEscape(sym))
	if err != nil {
		return nil, nil, fmt.Errorf("build chart url: %w", err)
	}
	q := u.Query()
	q.Set("range", rangeParam)
	q.Set("interval", "1d")
	q.Set("includeAdjustedClose", "true")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgentHeader)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("request %s: %w", sym, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil, fmt.Errorf("%w: %s", ErrSymbolNotFound, sym)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("yahoo HTTP %d for %s", resp.StatusCode, sym)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxChartBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("read chart response: %w", err)
	}

	var parsed yahooChartResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, nil, fmt.Errorf("decode chart json for %s: %w", sym, err)
	}
	if parsed.Chart.Error != nil && len(parsed.Chart.Result) == 0 {
		code := strings.ToLower(parsed.Chart.Error.Code)
		if strings.Contains(code, "not found") || strings.Contains(code, "not_found") {
			return nil, nil, fmt.Errorf("%w: %s", ErrSymbolNotFound, sym)
		}
		return nil, nil, fmt.Errorf("yahoo error %s: %s", parsed.Chart.Error.Code, parsed.Chart.Error.Description)
	}
	if len(parsed.Chart.Result) == 0 {
		return nil, nil, fmt.Errorf("%w: %s", ErrSymbolNotFound, sym)
	}

	res := parsed.Chart.Result[0]
	m := res.Meta
	loc := time.UTC
	if m.ExchangeTimezoneName != "" {
		if l, err := time.LoadLocation(m.ExchangeTimezoneName); err == nil {
			loc = l
		}
	}

	name := strings.TrimSpace(m.ShortName)
	if name == "" {
		name = strings.TrimSpace(m.LongName)
	}
	if name == "" {
		name = sym
	}
	secType := mapInstrumentType(m.InstrumentType)
	assetClass := providers.ClassifyAssetClass(&sym, name, secType)
	curr := strings.ToUpper(strings.TrimSpace(m.Currency))
	if curr == "" {
		curr = "USD"
	}
	prevClose := m.PreviousClose
	if prevClose <= 0 {
		prevClose = m.ChartPreviousClose
	}
	meta := &ChartMeta{
		Symbol:               sym,
		Name:                 name,
		InstrumentType:       m.InstrumentType,
		SecurityType:         secType,
		AssetClass:           assetClass,
		Currency:             curr,
		ExchangeTimezoneName: m.ExchangeTimezoneName,
		RegularMarketPrice:   m.RegularMarketPrice,
		PreviousClose:        prevClose,
		RegularMarketTime:    m.RegularMarketTime,
	}

	fetchedAt := time.Now().UTC().Format(time.RFC3339)
	byDate := make(map[string]domain.MarketPricePoint, len(res.Timestamp))
	var closes []*float64
	if len(res.Indicators.Quote) > 0 {
		closes = res.Indicators.Quote[0].Close
	}
	var adjCloses []*float64
	if len(res.Indicators.AdjClose) > 0 {
		adjCloses = res.Indicators.AdjClose[0].AdjClose
	}

	for i, ts := range res.Timestamp {
		if i >= len(closes) || closes[i] == nil {
			continue
		}
		cVal := *closes[i]
		if math.IsNaN(cVal) || math.IsInf(cVal, 0) || cVal <= 0 {
			continue
		}
		dateStr := time.Unix(ts, 0).In(loc).Format("2006-01-02")
		pt := domain.MarketPricePoint{
			Symbol:      sym,
			Date:        dateStr,
			CloseMicros: int64(math.Round(cVal * 1_000_000)),
			Currency:    curr,
			Source:      "yahoo",
			FetchedAt:   fetchedAt,
		}
		if i < len(adjCloses) && adjCloses[i] != nil {
			aVal := *adjCloses[i]
			if !math.IsNaN(aVal) && !math.IsInf(aVal, 0) && aVal > 0 {
				adjMicros := int64(math.Round(aVal * 1_000_000))
				pt.AdjCloseMicros = &adjMicros
			}
		}
		// Keep latest observation for each date.
		byDate[dateStr] = pt
	}

	if len(byDate) == 0 && m.RegularMarketPrice > 0 {
		ts := m.RegularMarketTime
		if ts <= 0 {
			ts = time.Now().UTC().Unix()
		}
		dateStr := time.Unix(ts, 0).In(loc).Format("2006-01-02")
		closeMicros := int64(math.Round(m.RegularMarketPrice * 1_000_000))
		adjCopy := closeMicros
		byDate[dateStr] = domain.MarketPricePoint{
			Symbol:         sym,
			Date:           dateStr,
			CloseMicros:    closeMicros,
			AdjCloseMicros: &adjCopy,
			Currency:       curr,
			Source:         "yahoo",
			FetchedAt:      fetchedAt,
		}
	}

	pts := make([]domain.MarketPricePoint, 0, len(byDate))
	for _, pt := range byDate {
		pts = append(pts, pt)
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].Date < pts[j].Date })
	return meta, pts, nil
}

func mapInstrumentType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "EQUITY":
		return "equity"
	case "ETF":
		return "etf"
	case "MUTUALFUND":
		return "mutual_fund"
	case "CRYPTOCURRENCY":
		return "crypto"
	case "BOND":
		return "bond"
	case "INDEX":
		return "other"
	default:
		return "other"
	}
}
