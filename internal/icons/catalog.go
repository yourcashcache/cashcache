package icons

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// BrandMeta holds canonical domain and brand color metadata for well-known financial institutions.
type BrandMeta struct {
	Domain      string
	Color       string
	DisplayName string
}

type brandRule struct {
	keywords []string
	meta     BrandMeta
}

var brandCatalog = []brandRule{
	{[]string{"vanguard"}, BrandMeta{Domain: "vanguard.com", Color: "#96151d", DisplayName: "Vanguard"}},
	{[]string{"american express", "amex"}, BrandMeta{Domain: "americanexpress.com", Color: "#006fcf", DisplayName: "American Express"}},
	{[]string{"jpmorgan", "jp morgan", "chase"}, BrandMeta{Domain: "chase.com", Color: "#117aca", DisplayName: "Chase"}},
	{[]string{"ally bank", "ally invest", "ally"}, BrandMeta{Domain: "ally.com", Color: "#650360", DisplayName: "Ally"}},
	{[]string{"fidelity"}, BrandMeta{Domain: "fidelity.com", Color: "#4c8c2b", DisplayName: "Fidelity"}},
	{[]string{"charles schwab", "schwab"}, BrandMeta{Domain: "schwab.com", Color: "#00a0df", DisplayName: "Charles Schwab"}},
	{[]string{"bank of america", "bofa"}, BrandMeta{Domain: "bankofamerica.com", Color: "#012169", DisplayName: "Bank of America"}},
	{[]string{"wells fargo"}, BrandMeta{Domain: "wellsfargo.com", Color: "#d71e28", DisplayName: "Wells Fargo"}},
	{[]string{"capital one"}, BrandMeta{Domain: "capitalone.com", Color: "#004977", DisplayName: "Capital One"}},
	{[]string{"citibank", "citicard", "citi "}, BrandMeta{Domain: "citi.com", Color: "#003b70", DisplayName: "Citi"}},
	{[]string{"discover"}, BrandMeta{Domain: "discover.com", Color: "#ff6000", DisplayName: "Discover"}},
	{[]string{"sofi"}, BrandMeta{Domain: "sofi.com", Color: "#00a2c7", DisplayName: "SoFi"}},
	{[]string{"robinhood"}, BrandMeta{Domain: "robinhood.com", Color: "#00c805", DisplayName: "Robinhood"}},
	{[]string{"marcus"}, BrandMeta{Domain: "marcus.com", Color: "#0b2545", DisplayName: "Marcus"}},
	{[]string{"usaa"}, BrandMeta{Domain: "usaa.com", Color: "#12395b", DisplayName: "USAA"}},
	{[]string{"navy federal"}, BrandMeta{Domain: "navyfederal.org", Color: "#003865", DisplayName: "Navy Federal"}},
	{[]string{"wealthfront"}, BrandMeta{Domain: "wealthfront.com", Color: "#4840bb", DisplayName: "Wealthfront"}},
	{[]string{"betterment"}, BrandMeta{Domain: "betterment.com", Color: "#1d6ae5", DisplayName: "Betterment"}},
	{[]string{"paypal"}, BrandMeta{Domain: "paypal.com", Color: "#003087", DisplayName: "PayPal"}},
	{[]string{"venmo"}, BrandMeta{Domain: "venmo.com", Color: "#008cff", DisplayName: "Venmo"}},
	{[]string{"apple card", "apple cash", "apple savings"}, BrandMeta{Domain: "apple.com", Color: "#1d1d1f", DisplayName: "Apple"}},
	{[]string{"e*trade", "etrade", "e-trade"}, BrandMeta{Domain: "etrade.com", Color: "#6633cc", DisplayName: "E*TRADE"}},
	{[]string{"morgan stanley"}, BrandMeta{Domain: "morganstanley.com", Color: "#002b51", DisplayName: "Morgan Stanley"}},
	{[]string{"interactive brokers", "ibkr"}, BrandMeta{Domain: "interactivebrokers.com", Color: "#d81222", DisplayName: "Interactive Brokers"}},
	{[]string{"barclays"}, BrandMeta{Domain: "barclaysus.com", Color: "#00aeef", DisplayName: "Barclays"}},
	{[]string{"pnc"}, BrandMeta{Domain: "pnc.com", Color: "#f58025", DisplayName: "PNC"}},
	{[]string{"td bank"}, BrandMeta{Domain: "td.com", Color: "#34b233", DisplayName: "TD Bank"}},
	{[]string{"u.s. bank", "us bank", "usbank"}, BrandMeta{Domain: "usbank.com", Color: "#0c2074", DisplayName: "U.S. Bank"}},
	{[]string{"bilt"}, BrandMeta{Domain: "biltrewards.com", Color: "#111827", DisplayName: "Bilt"}},
	{[]string{"coinbase"}, BrandMeta{Domain: "coinbase.com", Color: "#0052ff", DisplayName: "Coinbase"}},
	{[]string{"simplefin"}, BrandMeta{Domain: "simplefin.org", Color: "#10b981", DisplayName: "SimpleFIN"}},
}

var (
	domainRegex = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
	keySafeRe   = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

// NormalizeDomain cleans a URL or hostname into a strict lowercase apex/subdomain string (e.g. "vanguard.com").
// Returns "" for invalid domains, IPs, localhost, .local, or .internal hosts.
func NormalizeDomain(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			s = u.Hostname()
		} else {
			return ""
		}
	} else {
		if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
			s = s[:idx]
		}
		if host, _, err := net.SplitHostPort(s); err == nil {
			s = host
		}
	}
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "www.")
	s = strings.TrimSuffix(s, ".")
	if s == "" || s == "localhost" || strings.HasSuffix(s, ".local") || strings.HasSuffix(s, ".localhost") || strings.HasSuffix(s, ".internal") {
		return ""
	}
	if net.ParseIP(s) != nil {
		return ""
	}
	if !domainRegex.MatchString(s) {
		return ""
	}
	return s
}

// DomainCacheKey returns the URL-safe database key for a domain icon.
func DomainCacheKey(domain string) string {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return ""
	}
	return "domain_" + norm
}

// PlaidCacheKey returns the URL-safe database key for a Plaid institution logo.
func PlaidCacheKey(institutionID string) string {
	clean := keySafeRe.ReplaceAllString(strings.TrimSpace(institutionID), "_")
	if clean == "" {
		return ""
	}
	return "plaid_" + clean
}

// IsValidCacheKey validates an icon cache key received in an HTTP URL parameter.
func IsValidCacheKey(key string) bool {
	if len(key) < 3 || len(key) > 120 {
		return false
	}
	if strings.Contains(key, "..") || strings.ContainsAny(key, "/\\") {
		return false
	}
	return strings.HasPrefix(key, "domain_") || strings.HasPrefix(key, "plaid_")
}

// InferBrand matches institution or account names against the built-in brand catalog.
func InferBrand(names ...string) (BrandMeta, bool) {
	for _, n := range names {
		low := strings.ToLower(strings.TrimSpace(n))
		if low == "" {
			continue
		}
		for _, rule := range brandCatalog {
			for _, kw := range rule.keywords {
				if strings.Contains(low, kw) {
					return rule.meta, true
				}
			}
		}
	}
	return BrandMeta{}, false
}
