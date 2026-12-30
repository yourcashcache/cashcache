package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var blockedPrefixes = mustParsePrefixes(
	"0.0.0.0/8",          // Current network (RFC 1122)
	"10.0.0.0/8",         // Private RFC 1918
	"100.64.0.0/10",      // CGNAT / Tailscale (RFC 6598)
	"127.0.0.0/8",        // Loopback
	"169.254.0.0/16",     // Link-local / cloud metadata
	"172.16.0.0/12",      // Private RFC 1918
	"192.0.0.0/24",       // IETF protocol assignments
	"192.0.2.0/24",       // TEST-NET-1
	"192.168.0.0/16",     // Private RFC 1918
	"198.18.0.0/15",      // Benchmarking
	"198.51.100.0/24",    // TEST-NET-2
	"203.0.113.0/24",     // TEST-NET-3
	"224.0.0.0/4",        // Multicast
	"240.0.0.0/4",        // Reserved
	"255.255.255.255/32", // Broadcast
	"::/128",             // Unspecified
	"::1/128",            // Loopback
	"64:ff9b::/96",       // NAT64 well-known
	"64:ff9b:1::/48",     // NAT64 local-use
	"100::/64",           // Discard-only
	"2001:db8::/32",      // Documentation
	"fc00::/7",           // Unique local address
	"fe80::/10",          // Link-local
	"fec0::/10",          // Deprecated site-local
	"ff00::/8",           // Multicast
)

func mustParsePrefixes(raw ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(raw))
	for _, s := range raw {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			panic(fmt.Sprintf("invalid prefix %q: %v", s, err))
		}
		out = append(out, p)
	}
	return out
}

// IsBlockedAddr reports whether addr is invalid, non-global, private, loopback, link-local, CGNAT, or reserved.
func IsBlockedAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// IsBlockedIP converts a net.IP to netip.Addr and reports whether it is blocked.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return IsBlockedAddr(addr)
}

// ValidateHTTPSURL enforces HTTPS scheme, optional port 443, non-empty hostname, and rejects blocked IP literals.
func ValidateHTTPSURL(raw string, requirePort443 bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil, errors.New("invalid URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, errors.New("URL must use HTTPS")
	}
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("URL missing hostname")
	}
	if requirePort443 {
		if port := u.Port(); port != "" && port != "443" {
			return nil, errors.New("URL must use port 443")
		}
	}
	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") {
		return nil, errors.New("localhost and .local hosts are not allowed")
	}
	if addr, err := netip.ParseAddr(host); err == nil && IsBlockedAddr(addr) {
		return nil, fmt.Errorf("blocked IP address %q", host)
	}
	return u, nil
}

// NewSafeTransport constructs an http.Transport whose DialContext resolves DNS, rejects any private/reserved IP,
// and dials the validated IP directly to mitigate DNS rebinding.
func NewSafeTransport(dialTimeout time.Duration) *http.Transport {
	if dialTimeout <= 0 {
		dialTimeout = 6 * time.Second
	}
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 15 * time.Second}
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			// Handle IP literals directly.
			if lit, parseErr := netip.ParseAddr(host); parseErr == nil {
				if IsBlockedAddr(lit) {
					return nil, fmt.Errorf("blocked private or reserved IP %q", host)
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(lit.Unmap().String(), port))
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, errors.New("no IP addresses resolved")
			}
			for _, ipAddr := range ips {
				if IsBlockedIP(ipAddr.IP) {
					return nil, fmt.Errorf("blocked private or reserved IP for %q", host)
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
}

// NewSafeHTTPClient builds an SSRF-protected http.Client.
// If maxRedirects == 0, redirects are disabled; otherwise redirects are capped and restricted to validated HTTPS URLs.
func NewSafeHTTPClient(timeout time.Duration, maxRedirects int, requirePort443 bool) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: NewSafeTransport(6 * time.Second),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if maxRedirects <= 0 {
				return http.ErrUseLastResponse
			}
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}
			if _, err := ValidateHTTPSURL(req.URL.String(), requirePort443); err != nil {
				return fmt.Errorf("blocked redirect: %w", err)
			}
			return nil
		},
	}
}
