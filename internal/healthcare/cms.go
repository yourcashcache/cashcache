package healthcare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/netguard"
	"cashcache/internal/store"
	"cashcache/internal/taxprofile"
)

const (
	// DefaultCMSBaseURL is the official CMS HealthCare.gov Marketplace API base URL.
	DefaultCMSBaseURL = "https://marketplace.api.healthcare.gov"
	// SettingCMSAPIKey is the app_settings key storing the encrypted CMS API key JSON record.
	SettingCMSAPIKey = "cms_marketplace_api_key"
	// SettingCMSQuoteCachePrefix prefixes cached ZIP quote entries in app_settings.
	SettingCMSQuoteCachePrefix = "cms_quote_cache:"
	// CMSKeyCipherPurpose binds the system HKDF subkey AAD for the CMS API key.
	CMSKeyCipherPurpose = "cms-marketplace-api-key"
	// CMSKeyCipherRecordID is the record identifier bound in the system cipher AAD.
	CMSKeyCipherRecordID = "global"
	// QuoteCacheTTL controls how long a ZIP quote stays fresh before refreshing from CMS.
	QuoteCacheTTL = 7 * 24 * time.Hour
	// ForceRefreshCooldown limits back-to-back live CMS calls for the same ZIP code.
	ForceRefreshCooldown = 2 * time.Minute

	maxCMSResponseBytes = 4 << 20 // 4 MiB
)

var (
	// ErrNoAPIKey indicates neither a UI-configured nor environment CMS Marketplace API key is set.
	ErrNoAPIKey = errors.New("CMS Marketplace API key is not configured")
	// ErrInvalidAPIKey indicates CMS rejected the provided API key (HTTP 401/403).
	ErrInvalidAPIKey = errors.New("CMS Marketplace API key was rejected (401/403)")
	// ErrInvalidZipCode indicates the ZIP code is not a 5-digit ASCII US ZIP.
	ErrInvalidZipCode = errors.New("ZIP code must be exactly 5 digits")
	// ErrInvalidKeyFormat indicates a submitted API key failed basic format checks.
	ErrInvalidKeyFormat = errors.New("API key must be 8-256 printable ASCII characters with no whitespace")

	apiKeyParamPattern = regexp.MustCompile(`(?i)(apikey=)[^&\s"']+`)
)

// KeyStatus describes whether a CMS Marketplace API key is configured without exposing its value.
type KeyStatus struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source"` // "ui" | "env" | "none"
	MaskedHint string `json:"masked_hint,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
}

type storedAPIKey struct {
	EncryptedKey string `json:"encrypted_key"`
	MaskedHint   string `json:"masked_hint"`
	UpdatedAt    string `json:"updated_at"`
}

type cachedQuote struct {
	quote    MarketQuote
	cachedAt time.Time
}

// Service manages the encrypted CMS Marketplace API key and live county/ZIP benchmark lookups.
type Service struct {
	store      store.Store
	cipher     *crypto.Cipher
	envAPIKey  crypto.RedactedString
	logger     *slog.Logger
	httpClient *http.Client
	baseURL    string

	mu          sync.Mutex
	memCache    map[string]cachedQuote
	lastRefresh map[string]time.Time
}

// NewService constructs a CMS Marketplace healthcare service using an SSRF-guarded HTTP transport.
func NewService(st store.Store, cipher *crypto.Cipher, envAPIKey crypto.RedactedString, logger *slog.Logger) *Service {
	return &Service{
		store:     st,
		cipher:    cipher,
		envAPIKey: envAPIKey,
		logger:    logger,
		httpClient: &http.Client{
			Transport: netguard.NewSafeTransport(8 * time.Second),
			Timeout:   15 * time.Second,
		},
		baseURL:     DefaultCMSBaseURL,
		memCache:    make(map[string]cachedQuote),
		lastRefresh: make(map[string]time.Time),
	}
}

// SetBaseURL overrides the CMS Marketplace API base URL (primarily for tests).
func (s *Service) SetBaseURL(raw string) {
	s.baseURL = strings.TrimRight(strings.TrimSpace(raw), "/")
}

// SetHTTPClient overrides the HTTP client (primarily for unit/integration tests using httptest).
func (s *Service) SetHTTPClient(c *http.Client) {
	if c != nil {
		s.httpClient = c
	}
}

// ValidateZipCode reports whether zip is strictly 5 ASCII digits.
func ValidateZipCode(zip string) bool {
	z := strings.TrimSpace(zip)
	if len(z) != 5 {
		return false
	}
	for i := 0; i < 5; i++ {
		if z[i] < '0' || z[i] > '9' {
			return false
		}
	}
	return true
}

func validateAPIKeyFormat(raw string) (string, error) {
	k := strings.TrimSpace(raw)
	if len(k) < 8 || len(k) > 256 {
		return "", ErrInvalidKeyFormat
	}
	for i := 0; i < len(k); i++ {
		b := k[i]
		if b <= 0x20 || b >= 0x7f {
			return "", ErrInvalidKeyFormat
		}
	}
	return k, nil
}

func maskAPIKey(k string) string {
	if len(k) <= 4 {
		return "••••"
	}
	return "••••" + k[len(k)-4:]
}

func sanitizeCMSError(err error) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		msg := apiKeyParamPattern.ReplaceAllString(ue.Err.Error(), "${1}[REDACTED]")
		return fmt.Errorf("CMS Marketplace request failed: %s", msg)
	}
	msg := apiKeyParamPattern.ReplaceAllString(err.Error(), "${1}[REDACTED]")
	return errors.New(msg)
}

func (s *Service) loadStoredKeyRecord(ctx context.Context) (storedAPIKey, bool) {
	if s.store == nil {
		return storedAPIKey{}, false
	}
	raw, err := s.store.GetAppSetting(ctx, SettingCMSAPIKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return storedAPIKey{}, false
	}
	var rec storedAPIKey
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return storedAPIKey{}, false
	}
	if strings.TrimSpace(rec.EncryptedKey) == "" {
		return storedAPIKey{}, false
	}
	return rec, true
}

// GetKeyStatus reports API key configuration status without ever returning the raw key.
func (s *Service) GetKeyStatus(ctx context.Context) KeyStatus {
	if rec, ok := s.loadStoredKeyRecord(ctx); ok {
		hint := rec.MaskedHint
		if hint == "" {
			hint = "••••"
		}
		return KeyStatus{
			Configured: true,
			Source:     "ui",
			MaskedHint: hint,
			UpdatedAt:  rec.UpdatedAt,
		}
	}
	if envKey := strings.TrimSpace(s.envAPIKey.Reveal()); envKey != "" {
		return KeyStatus{
			Configured: true,
			Source:     "env",
			MaskedHint: maskAPIKey(envKey),
		}
	}
	return KeyStatus{
		Configured: false,
		Source:     "none",
	}
}

// SaveAPIKey validates, encrypts at rest under the system HKDF subkey, and stores the CMS API key.
func (s *Service) SaveAPIKey(ctx context.Context, rawKey string) (KeyStatus, error) {
	if s.store == nil || s.cipher == nil {
		return KeyStatus{}, errors.New("secure storage cipher is unavailable")
	}
	key, err := validateAPIKeyFormat(rawKey)
	if err != nil {
		return KeyStatus{}, err
	}
	enc, err := s.cipher.EncryptSystem(CMSKeyCipherPurpose, CMSKeyCipherRecordID, key)
	if err != nil {
		return KeyStatus{}, fmt.Errorf("encrypt CMS API key: %w", err)
	}
	rec := storedAPIKey{
		EncryptedKey: enc,
		MaskedHint:   maskAPIKey(key),
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return KeyStatus{}, fmt.Errorf("marshal CMS API key record: %w", err)
	}
	if err := s.store.SetAppSetting(ctx, SettingCMSAPIKey, string(b)); err != nil {
		return KeyStatus{}, fmt.Errorf("store CMS API key: %w", err)
	}
	return KeyStatus{
		Configured: true,
		Source:     "ui",
		MaskedHint: rec.MaskedHint,
		UpdatedAt:  rec.UpdatedAt,
	}, nil
}

// DeleteAPIKey clears the UI-saved CMS API key (falling back to CMS_MARKETPLACE_API_KEY if set).
func (s *Service) DeleteAPIKey(ctx context.Context) (KeyStatus, error) {
	if s.store == nil {
		return KeyStatus{}, errors.New("storage is unavailable")
	}
	if err := s.store.SetAppSetting(ctx, SettingCMSAPIKey, ""); err != nil {
		return KeyStatus{}, fmt.Errorf("clear CMS API key: %w", err)
	}
	return s.GetKeyStatus(ctx), nil
}

// ResolveAPIKey decrypts and returns the active CMS API key (UI-saved first, env fallback).
func (s *Service) ResolveAPIKey(ctx context.Context) (key string, source string, err error) {
	if rec, ok := s.loadStoredKeyRecord(ctx); ok {
		if s.cipher == nil {
			return "", "", errors.New("cipher unavailable to decrypt CMS API key")
		}
		plain, err := s.cipher.DecryptSystem(CMSKeyCipherPurpose, CMSKeyCipherRecordID, rec.EncryptedKey)
		if err != nil {
			return "", "", fmt.Errorf("decrypt CMS API key: %w", err)
		}
		plain = strings.TrimSpace(plain)
		if plain != "" {
			return plain, "ui", nil
		}
	}
	if envKey := strings.TrimSpace(s.envAPIKey.Reveal()); envKey != "" {
		return envKey, "env", nil
	}
	return "", "none", nil
}

// ReencryptAPIKeySetting re-encrypts the stored app_settings JSON blob during master KEK rotation.
func ReencryptAPIKeySetting(oldMaster, newMaster *crypto.Cipher, rawJSON string) (string, error) {
	var rec storedAPIKey
	if err := json.Unmarshal([]byte(rawJSON), &rec); err != nil {
		return "", fmt.Errorf("decode stored CMS API key: %w", err)
	}
	if strings.TrimSpace(rec.EncryptedKey) == "" {
		return rawJSON, nil
	}
	plain, err := oldMaster.DecryptSystem(CMSKeyCipherPurpose, CMSKeyCipherRecordID, rec.EncryptedKey)
	if err != nil {
		return "", fmt.Errorf("decrypt CMS API key for rotation: %w", err)
	}
	reEnc, err := newMaster.EncryptSystem(CMSKeyCipherPurpose, CMSKeyCipherRecordID, plain)
	if err != nil {
		return "", fmt.Errorf("re-encrypt CMS API key for rotation: %w", err)
	}
	rec.EncryptedKey = reEnc
	b, err := json.Marshal(rec)
	if err != nil {
		return "", fmt.Errorf("encode rotated CMS API key: %w", err)
	}
	return string(b), nil
}

// GetCachedQuote returns a fresh cached quote (within QuoteCacheTTL) for a ZIP code, if available.
func (s *Service) GetCachedQuote(ctx context.Context, zip string) (*MarketQuote, bool) {
	z := strings.TrimSpace(zip)
	if !ValidateZipCode(z) {
		return nil, false
	}
	now := time.Now().UTC()

	s.mu.Lock()
	if c, ok := s.memCache[z]; ok && now.Sub(c.cachedAt) <= QuoteCacheTTL {
		cp := c.quote
		s.mu.Unlock()
		return &cp, true
	}
	s.mu.Unlock()

	if s.store == nil {
		return nil, false
	}
	raw, err := s.store.GetAppSetting(ctx, SettingCMSQuoteCachePrefix+z)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil, false
	}
	var q MarketQuote
	if err := json.Unmarshal([]byte(raw), &q); err != nil || q.Age40SilverMonthlyCents <= 0 {
		return nil, false
	}
	fetchedAt, err := time.Parse(time.RFC3339, q.FetchedAt)
	if err != nil || now.Sub(fetchedAt) > QuoteCacheTTL {
		return nil, false
	}
	s.mu.Lock()
	s.memCache[z] = cachedQuote{quote: q, cachedAt: fetchedAt}
	s.mu.Unlock()
	return &q, true
}

func (s *Service) saveQuoteCache(ctx context.Context, zip string, q MarketQuote) {
	now := time.Now().UTC()
	if q.FetchedAt == "" {
		q.FetchedAt = now.Format(time.RFC3339)
	}
	s.mu.Lock()
	s.memCache[zip] = cachedQuote{quote: q, cachedAt: now}
	s.mu.Unlock()
	if s.store != nil {
		_ = store.SetSettingJSON(ctx, s.store, SettingCMSQuoteCachePrefix+zip, q)
	}
}

type cmsCounty struct {
	FIPS  string `json:"fips"`
	Name  string `json:"name"`
	State string `json:"state"`
}

type cmsCountiesResp struct {
	Counties []cmsCounty `json:"counties"`
}

type cmsCostShare struct {
	Amount float64 `json:"amount"`
	Type   string  `json:"type"`
}

type cmsPlan struct {
	MetalLevel      string         `json:"metal_level"`
	Premium         float64        `json:"premium"`
	Deductible      float64        `json:"deductible"`
	OutOfPocketMax  float64        `json:"out_of_pocket_max"`
	Deductibles     []cmsCostShare `json:"deductibles"`
	MOOPs           []cmsCostShare `json:"moops"`
}

type cmsPlansResp struct {
	Plans []cmsPlan `json:"plans"`
}

func extractPlanAmount(flat float64, list []cmsCostShare) int64 {
	if flat > 0 {
		return int64(math.Round(flat * 100.0))
	}
	for _, item := range list {
		if item.Amount > 0 {
			return int64(math.Round(item.Amount * 100.0))
		}
	}
	return 0
}

func (s *Service) fetchCounties(ctx context.Context, zip, apiKey string) ([]cmsCounty, error) {
	endpoint := fmt.Sprintf("%s/api/v1/counties/by/zip/%s?apikey=%s", s.baseURL, url.PathEscape(zip), url.QueryEscape(apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, sanitizeCMSError(err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, sanitizeCMSError(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCMSResponseBytes))
	if err != nil {
		return nil, sanitizeCMSError(err)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrInvalidAPIKey
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("CMS counties lookup returned HTTP %d", resp.StatusCode)
	}
	var parsed cmsCountiesResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("invalid CMS counties response: %w", err)
	}
	return parsed.Counties, nil
}

func (s *Service) fetchPlans(ctx context.Context, county cmsCounty, zip, apiKey string, planYear int) ([]cmsPlan, int, error) {
	payload := map[string]any{
		"household": map[string]any{
			"income": 250000,
			"people": []map[string]any{
				{
					"age":           40,
					"aptc_eligible": true,
					"gender":        "Female",
					"uses_tobacco":  false,
				},
			},
		},
		"market": "Individual",
		"place": map[string]any{
			"countyfips": county.FIPS,
			"state":      county.State,
			"zipcode":    zip,
		},
		"year":  planYear,
		"limit": 50,
		"order": "asc",
		"sort":  "premium",
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	endpoint := fmt.Sprintf("%s/api/v1/plans/search?apikey=%s", s.baseURL, url.QueryEscape(apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return nil, 0, sanitizeCMSError(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, 0, sanitizeCMSError(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCMSResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, sanitizeCMSError(err)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, resp.StatusCode, ErrInvalidAPIKey
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, fmt.Errorf("CMS plans search returned HTTP %d", resp.StatusCode)
	}
	var parsed cmsPlansResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("invalid CMS plans response: %w", err)
	}
	return parsed.Plans, resp.StatusCode, nil
}

// TestAPIKey verifies a CMS Marketplace API key (or the currently saved key if overrideKey is empty)
// using a synthetic public county lookup for ZIP 27360.
func (s *Service) TestAPIKey(ctx context.Context, overrideKey string) (string, error) {
	key := strings.TrimSpace(overrideKey)
	if key != "" {
		var err error
		key, err = validateAPIKeyFormat(key)
		if err != nil {
			return "", err
		}
	} else {
		var err error
		key, _, err = s.ResolveAPIKey(ctx)
		if err != nil {
			return "", err
		}
		if key == "" {
			return "", ErrNoAPIKey
		}
	}

	counties, err := s.fetchCounties(ctx, "27360", key)
	if err != nil {
		return "", err
	}
	if len(counties) == 0 {
		return "", errors.New("CMS responded without county data")
	}
	c := counties[0]
	label := strings.TrimSpace(c.Name)
	if c.State != "" {
		if label != "" {
			label = label + ", " + c.State
		} else {
			label = c.State
		}
	}
	return label, nil
}

// LookupByZIP fetches county-level age-40 benchmark premiums from the CMS Marketplace API
// using a synthetic single-adult profile (zero user PII leaves the server). State-based
// exchanges with no plans listed on HealthCare.gov gracefully fall back to the 2026 state benchmark.
func (s *Service) LookupByZIP(ctx context.Context, zip string, forceRefresh bool) (MarketQuote, error) {
	z := strings.TrimSpace(zip)
	if !ValidateZipCode(z) {
		return MarketQuote{}, ErrInvalidZipCode
	}

	if !forceRefresh {
		if q, ok := s.GetCachedQuote(ctx, z); ok {
			return *q, nil
		}
	} else {
		s.mu.Lock()
		last := s.lastRefresh[z]
		inCooldown := !last.IsZero() && time.Since(last) < ForceRefreshCooldown
		s.mu.Unlock()
		if inCooldown {
			if q, ok := s.GetCachedQuote(ctx, z); ok {
				return *q, nil
			}
		}
	}

	apiKey, _, err := s.ResolveAPIKey(ctx)
	if err != nil {
		return MarketQuote{}, err
	}
	if apiKey == "" {
		return MarketQuote{}, ErrNoAPIKey
	}

	s.mu.Lock()
	s.lastRefresh[z] = time.Now().UTC()
	s.mu.Unlock()

	counties, err := s.fetchCounties(ctx, z, apiKey)
	if err != nil {
		return MarketQuote{}, err
	}
	if len(counties) == 0 {
		return MarketQuote{}, errors.New("ZIP code not found in CMS county database")
	}
	county := counties[0]
	stateCode := strings.ToUpper(strings.TrimSpace(county.State))
	stateName := stateCode
	if st, ok := taxprofile.LookupState(stateCode); ok {
		stateName = st.Name
	}

	planYear := time.Now().UTC().Year()
	if planYear < DefaultPlanYear {
		planYear = DefaultPlanYear
	}

	plans, status, err := s.fetchPlans(ctx, county, z, apiKey, planYear)
	if err != nil && !errors.Is(err, ErrInvalidAPIKey) && planYear > DefaultPlanYear && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || status == http.StatusNotFound) {
		planYear = DefaultPlanYear
		plans, _, err = s.fetchPlans(ctx, county, z, apiKey, planYear)
	} else if err == nil && len(plans) == 0 && planYear > DefaultPlanYear {
		if fallbackPlans, _, fbErr := s.fetchPlans(ctx, county, z, apiKey, DefaultPlanYear); fbErr == nil && len(fallbackPlans) > 0 {
			planYear = DefaultPlanYear
			plans = fallbackPlans
		}
	}
	if err != nil {
		return MarketQuote{}, err
	}

	fetchedAt := time.Now().UTC().Format(time.RFC3339)

	var silverPrices []int64
	var bronzePrices []int64
	var goldPrices []int64
	var silverDeds []int64
	var silverMOOPs []int64

	for _, pl := range plans {
		if pl.Premium <= 0 {
			continue
		}
		premCents := int64(math.Round(pl.Premium * 100.0))
		switch strings.ToLower(strings.TrimSpace(pl.MetalLevel)) {
		case "silver":
			silverPrices = append(silverPrices, premCents)
			if d := extractPlanAmount(pl.Deductible, pl.Deductibles); d > 0 {
				silverDeds = append(silverDeds, d)
			}
			if m := extractPlanAmount(pl.OutOfPocketMax, pl.MOOPs); m > 0 {
				silverMOOPs = append(silverMOOPs, m)
			}
		case "bronze":
			bronzePrices = append(bronzePrices, premCents)
		case "gold":
			goldPrices = append(goldPrices, premCents)
		}
	}

	if len(silverPrices) == 0 {
		fb := FallbackQuote(stateCode, stateName)
		fb.CountyName = county.Name
		fb.CountyFIPS = county.FIPS
		fb.ZipCode = z
		fb.FetchedAt = fetchedAt
		fb.Note = fmt.Sprintf("State-based exchange (%s plans are not listed on HealthCare.gov) — using 2026 %s Marketplace benchmark.", stateCode, stateName)
		s.saveQuoteCache(ctx, z, fb)
		return fb, nil
	}

	sort.Slice(silverPrices, func(i, j int) bool { return silverPrices[i] < silverPrices[j] })
	slcsp := silverPrices[0]
	if len(silverPrices) >= 2 {
		slcsp = silverPrices[1]
	}

	var bronzeMin int64
	if len(bronzePrices) > 0 {
		sort.Slice(bronzePrices, func(i, j int) bool { return bronzePrices[i] < bronzePrices[j] })
		bronzeMin = bronzePrices[0]
	} else {
		bronzeMin = int64(math.Round(float64(slcsp) * MetalMultiplier("bronze")))
	}

	var goldMin int64
	if len(goldPrices) > 0 {
		sort.Slice(goldPrices, func(i, j int) bool { return goldPrices[i] < goldPrices[j] })
		goldMin = goldPrices[0]
	} else {
		goldMin = int64(math.Round(float64(slcsp) * MetalMultiplier("gold")))
	}

	q := MarketQuote{
		Source:                       "cms_live",
		StateCode:                    stateCode,
		StateName:                    stateName,
		CountyName:                   county.Name,
		CountyFIPS:                   county.FIPS,
		ZipCode:                      z,
		PlanYear:                     planYear,
		Age40SilverMonthlyCents:      slcsp,
		Age40BronzeMonthlyCents:      bronzeMin,
		Age40GoldMonthlyCents:        goldMin,
		TypicalSilverDeductibleCents: medianInt64(silverDeds),
		TypicalSilverMOOPCents:       medianInt64(silverMOOPs),
		FetchedAt:                    fetchedAt,
	}
	s.saveQuoteCache(ctx, z, q)
	return q, nil
}

func medianInt64(vals []int64) int64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]int64(nil), vals...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	return cp[len(cp)/2]
}
