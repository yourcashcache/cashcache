package icons

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"money/internal/domain"
	"money/internal/store"
)

const (
	// CacheTTL defines how long downloaded domain icons remain fresh before automatic background refresh.
	CacheTTL = 30 * 24 * time.Hour
	// MaxIconBytes caps cached icon payloads to prevent oversized responses or abuse.
	MaxIconBytes = 128 * 1024
	minIconBytes = 64
)

var (
	linkTagRe = regexp.MustCompile(`(?is)<link\s+[^>]*>`)
	relAttrRe = regexp.MustCompile(`(?is)rel\s*=\s*["']([^"']+)["']`)
	hrefRe    = regexp.MustCompile(`(?is)href\s*=\s*["']([^"']+)["']`)
)

// Service downloads, validates, caches, and refreshes institution icons server-side.
type Service struct {
	store             store.Store
	httpClient        *http.Client
	logger            *slog.Logger
	nowFn             func() time.Time
	allowPrivateHosts bool
}

// NewService constructs an SSRF-protected icon Service.
func NewService(st store.Store, logger *slog.Logger) *Service {
	dialer := &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 15 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, errors.New("no IP addresses resolved")
			}
			for _, ipAddr := range ips {
				if isBlockedIP(ipAddr.IP) {
					return nil, fmt.Errorf("blocked private or reserved IP for %q", host)
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}

	return &Service{
		store: st,
		httpClient: &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 4 {
					return errors.New("too many redirects")
				}
				if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
					return errors.New("unsupported redirect scheme")
				}
				return nil
			},
		},
		logger: logger,
		nowFn:  func() time.Time { return time.Now().UTC() },
	}
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func (s *Service) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn().UTC()
	}
	return time.Now().UTC()
}

// ValidateImageBytes checks magic bytes and returns a safe Content-Type (or an error for HTML/empty/oversized payloads).
func ValidateImageBytes(data []byte) (string, error) {
	if len(data) < minIconBytes {
		return "", errors.New("icon too small")
	}
	if len(data) > MaxIconBytes {
		return "", errors.New("icon exceeds max size")
	}
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}):
		return "image/png", nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", nil
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif", nil
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp", nil
	case len(data) >= 4 && bytes.HasPrefix(data, []byte{0x00, 0x00, 0x01, 0x00}):
		return "image/x-icon", nil
	}
	return "", errors.New("unsupported or non-image content")
}

// SavePlaidLogo validates and persists an official base64 PNG logo returned by Plaid /institutions/get_by_id.
func (s *Service) SavePlaidLogo(ctx context.Context, institutionID, name, rawDomain, brandColor, logoBase64 string) (string, error) {
	key := PlaidCacheKey(institutionID)
	if key == "" {
		return "", errors.New("invalid plaid institution id")
	}
	cleanB64 := strings.TrimSpace(logoBase64)
	if idx := strings.Index(cleanB64, ","); idx >= 0 && strings.HasPrefix(cleanB64[:idx], "data:") {
		cleanB64 = cleanB64[idx+1:]
	}
	imgBytes, err := base64.StdEncoding.DecodeString(cleanB64)
	if err != nil {
		return "", fmt.Errorf("decode plaid logo: %w", err)
	}
	contentType, err := ValidateImageBytes(imgBytes)
	if err != nil {
		return "", fmt.Errorf("invalid plaid logo: %w", err)
	}

	normDom := NormalizeDomain(rawDomain)
	var domPtr, colorPtr *string
	if normDom != "" {
		domPtr = &normDom
	}
	if c := strings.TrimSpace(brandColor); c != "" {
		colorPtr = &c
	}
	now := s.now().Format(time.RFC3339)
	if err := s.store.UpsertInstitutionIcon(ctx, &domain.InstitutionIcon{
		CacheKey:    key,
		DisplayName: strings.TrimSpace(name),
		Domain:      domPtr,
		ContentType: contentType,
		DataBase64:  base64.StdEncoding.EncodeToString(imgBytes),
		BrandColor:  colorPtr,
		Source:      "plaid",
		FetchedAt:   now,
	}); err != nil {
		return "", err
	}
	return key, nil
}

// EnsureDomainIcon returns the cache key for domain's icon, downloading and caching it if missing or stale (>30d).
func (s *Service) EnsureDomainIcon(ctx context.Context, rawDomain, displayName, brandColor string, forceRefresh bool) (string, error) {
	norm := NormalizeDomain(rawDomain)
	if norm == "" && !s.allowPrivateHosts {
		return "", errors.New("invalid institution domain")
	}
	if norm == "" {
		norm = strings.ToLower(strings.TrimSpace(rawDomain))
	}
	key := "domain_" + norm

	if !forceRefresh {
		if existing, err := s.store.GetInstitutionIcon(ctx, key); err == nil && existing != nil {
			if fetchedAt, pErr := time.Parse(time.RFC3339, existing.FetchedAt); pErr == nil && s.now().Sub(fetchedAt) < CacheTTL {
				return key, nil
			}
		}
	}

	imgBytes, contentType, err := s.fetchIconForDomain(ctx, norm)
	if err != nil {
		return "", err
	}

	domVal := norm
	var colorPtr *string
	if c := strings.TrimSpace(brandColor); c != "" {
		colorPtr = &c
	}
	now := s.now().Format(time.RFC3339)
	if err := s.store.UpsertInstitutionIcon(ctx, &domain.InstitutionIcon{
		CacheKey:    key,
		DisplayName: strings.TrimSpace(displayName),
		Domain:      &domVal,
		ContentType: contentType,
		DataBase64:  base64.StdEncoding.EncodeToString(imgBytes),
		BrandColor:  colorPtr,
		Source:      "domain",
		FetchedAt:   now,
	}); err != nil {
		return "", err
	}
	return key, nil
}

func (s *Service) fetchIconForDomain(ctx context.Context, dom string) ([]byte, string, error) {
	// Test helper path allows pointing at an httptest server URL directly when allowPrivateHosts is true.
	if s.allowPrivateHosts && (strings.HasPrefix(dom, "http://") || strings.HasPrefix(dom, "https://")) {
		candidates := []string{
			strings.TrimRight(dom, "/") + "/apple-touch-icon.png",
			strings.TrimRight(dom, "/") + "/favicon.ico",
		}
		for _, u := range candidates {
			if b, ct, err := s.downloadImage(ctx, u); err == nil {
				return b, ct, nil
			}
		}
		return nil, "", errors.New("no valid icon found")
	}

	// 1. Direct apple-touch-icon (highest quality)
	directFirst := []string{
		"https://" + dom + "/apple-touch-icon.png",
		"https://www." + dom + "/apple-touch-icon.png",
	}
	for _, u := range directFirst {
		if b, ct, err := s.downloadImage(ctx, u); err == nil {
			return b, ct, nil
		}
	}

	// 2. HTML <link rel="apple-touch-icon"|"icon"> discovery
	if discovered := s.discoverIconURLs(ctx, "https://"+dom+"/"); len(discovered) > 0 {
		for _, u := range discovered {
			if b, ct, err := s.downloadImage(ctx, u); err == nil {
				return b, ct, nil
			}
		}
	}

	// 3. Direct favicon.ico
	directFallback := []string{
		"https://" + dom + "/favicon.ico",
		"https://www." + dom + "/favicon.ico",
	}
	for _, u := range directFallback {
		if b, ct, err := s.downloadImage(ctx, u); err == nil {
			return b, ct, nil
		}
	}

	// 4. Server-side favicon aggregator fallback (banks often block automated apex fetches via WAF)
	aggregates := []string{
		"https://www.google.com/s2/favicons?domain=" + url.QueryEscape(dom) + "&sz=128",
		"https://icons.duckduckgo.com/ip3/" + url.QueryEscape(dom) + ".ico",
	}
	for _, u := range aggregates {
		if b, ct, err := s.downloadImage(ctx, u); err == nil {
			return b, ct, nil
		}
	}

	return nil, "", fmt.Errorf("could not fetch a valid icon for %s", dom)
}

func (s *Service) downloadImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MoneyIconFetcher/1.0)")
	req.Header.Set("Accept", "image/png,image/webp,image/jpeg,image/x-icon,image/*;q=0.8")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxIconBytes+1))
	if err != nil {
		return nil, "", err
	}
	ct, err := ValidateImageBytes(body)
	if err != nil {
		return nil, "", err
	}
	return body, ct, nil
}

func (s *Service) discoverIconURLs(ctx context.Context, pageURL string) []string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MoneyIconFetcher/1.0)")
	resp, err := s.httpClient.Do(req)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil
	}
	baseURL := resp.Request.URL
	var touchIcons, otherIcons []string
	for _, tag := range linkTagRe.FindAllString(string(raw), 32) {
		relMatch := relAttrRe.FindStringSubmatch(tag)
		hrefMatch := hrefRe.FindStringSubmatch(tag)
		if len(relMatch) < 2 || len(hrefMatch) < 2 {
			continue
		}
		rel := strings.ToLower(relMatch[1])
		if !strings.Contains(rel, "icon") {
			continue
		}
		parsed, err := url.Parse(strings.TrimSpace(hrefMatch[1]))
		if err != nil {
			continue
		}
		resolved := baseURL.ResolveReference(parsed)
		if resolved.Scheme != "https" {
			continue
		}
		if strings.Contains(rel, "apple-touch-icon") {
			touchIcons = append(touchIcons, resolved.String())
		} else {
			otherIcons = append(otherIcons, resolved.String())
		}
	}
	out := append(touchIcons, otherIcons...)
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// BackfillAndRefresh resolves missing icons on existing connections/accounts and refreshes stale cached domain icons (>30d).
func (s *Service) BackfillAndRefresh(ctx context.Context, forceRefresh bool) int {
	updated := 0

	// 1. Connections
	if conns, err := s.store.ListConnections(ctx); err == nil {
		for _, c := range conns {
			// Skip if connection already has a fresh Plaid logo unless forceRefresh is set on domain fallback.
			if c.IconKey != nil && strings.HasPrefix(*c.IconKey, "plaid_") && !forceRefresh {
				continue
			}
			dom := ""
			if c.InstitutionDomain != nil {
				dom = NormalizeDomain(*c.InstitutionDomain)
			}
			color := ""
			if c.BrandColor != nil {
				color = *c.BrandColor
			}
			displayName := c.InstitutionName
			if dom == "" {
				if brand, ok := InferBrand(c.InstitutionName, c.Provider); ok {
					dom = brand.Domain
					if color == "" {
						color = brand.Color
					}
					if displayName == "" {
						displayName = brand.DisplayName
					}
				}
			}
			if dom == "" {
				continue
			}
			key, err := s.EnsureDomainIcon(ctx, dom, displayName, color, forceRefresh)
			if err != nil {
				if s.logger != nil {
					s.logger.Debug("connection icon fetch failed", "connection_id", c.ID, "domain", dom, "error", err)
				}
				continue
			}
			if c.IconKey == nil || *c.IconKey != key || c.InstitutionDomain == nil || *c.InstitutionDomain != dom || (color != "" && (c.BrandColor == nil || *c.BrandColor != color)) {
				var colorPtr *string
				if color != "" {
					colorPtr = &color
				}
				if err := s.store.UpdateConnectionInstitution(ctx, c.ID, nil, &dom, &key, colorPtr); err == nil {
					updated++
				}
			}
		}
	}

	// 2. Accounts (resolve distinct per-account institution icons, e.g. SimpleFIN Amex or manual accounts)
	if accounts, err := s.store.ListAccounts(ctx); err == nil {
		for _, a := range accounts {
			if a.IconKey != nil && strings.HasPrefix(*a.IconKey, "plaid_") && !forceRefresh {
				continue
			}
			// Skip real estate / property accounts without explicit domain
			if a.Type == "asset" && (a.InstitutionDomain == nil || *a.InstitutionDomain == "") {
				continue
			}
			dom := ""
			if a.InstitutionDomain != nil {
				dom = NormalizeDomain(*a.InstitutionDomain)
			}
			color := ""
			if a.BrandColor != nil {
				color = *a.BrandColor
			}
			instName := ""
			if a.InstitutionName != nil {
				instName = *a.InstitutionName
			}
			// Prefer inferring from the account name if it clearly names a bank (e.g. Amex under SimpleFIN Bridge).
			if brand, ok := InferBrand(a.Name, instName); ok {
				if dom == "" || (dom == "simplefin.org" && brand.Domain != "simplefin.org") {
					dom = brand.Domain
					instName = brand.DisplayName
					if color == "" || dom == brand.Domain {
						color = brand.Color
					}
				} else if color == "" {
					color = brand.Color
				}
			}
			if dom == "" {
				continue
			}
			key, err := s.EnsureDomainIcon(ctx, dom, instName, color, forceRefresh)
			if err != nil {
				if s.logger != nil {
					s.logger.Debug("account icon fetch failed", "account_id", a.ID, "domain", dom, "error", err)
				}
				continue
			}
			var instPtr, colorPtr *string
			if instName != "" {
				instPtr = &instName
			}
			if color != "" {
				colorPtr = &color
			}
			if a.IconKey == nil || *a.IconKey != key || a.InstitutionDomain == nil || *a.InstitutionDomain != dom {
				if err := s.store.UpdateAccountInstitution(ctx, a.ID, instPtr, &dom, &key, colorPtr); err == nil {
					updated++
				}
			}
		}
	}

	// 3. Refresh any stale cached domain icons older than CacheTTL
	staleCutoff := s.now().Add(-CacheTTL).Format(time.RFC3339)
	if stale, err := s.store.ListStaleInstitutionIcons(ctx, staleCutoff); err == nil {
		for _, ic := range stale {
			if ic.Domain == nil || *ic.Domain == "" {
				continue
			}
			color := ""
			if ic.BrandColor != nil {
				color = *ic.BrandColor
			}
			if _, err := s.EnsureDomainIcon(ctx, *ic.Domain, ic.DisplayName, color, true); err == nil {
				updated++
			}
		}
	}

	return updated
}
