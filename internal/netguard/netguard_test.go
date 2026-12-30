package netguard

import (
	"net/netip"
	"testing"
)

func TestIsBlockedAddr(t *testing.T) {
	blocked := []string{
		"0.0.0.0",
		"0.1.2.3",
		"10.0.0.1",
		"100.64.0.1",
		"100.127.255.254",
		"127.0.0.1",
		"169.254.169.254",
		"172.16.0.1",
		"192.0.0.1",
		"192.0.2.1",
		"192.168.1.10",
		"198.18.0.1",
		"198.51.100.1",
		"203.0.113.1",
		"224.0.0.1",
		"240.0.0.1",
		"255.255.255.255",
		"::",
		"::1",
		"::ffff:127.0.0.1",
		"::ffff:100.64.0.5",
		"64:ff9b::10.0.0.1",
		"64:ff9b:1::1",
		"100::1",
		"2001:db8::1",
		"fc00::1",
		"fd12:3456::1",
		"fe80::1",
		"fec0::1",
		"ff02::1",
	}
	for _, s := range blocked {
		addr := netip.MustParseAddr(s)
		if !IsBlockedAddr(addr) {
			t.Errorf("expected %s to be blocked", s)
		}
	}

	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"100.63.255.254",
		"100.128.0.1",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, s := range allowed {
		addr := netip.MustParseAddr(s)
		if IsBlockedAddr(addr) {
			t.Errorf("expected %s to be allowed", s)
		}
	}
}

func TestValidateHTTPSURL(t *testing.T) {
	bad := []string{
		"http://example.com",
		"https://localhost/foo",
		"https://service.local/foo",
		"https://127.0.0.1/foo",
		"https://10.0.0.5/foo",
		"https://100.64.0.1/foo",
		"https://169.254.169.254/latest/meta-data",
		"https://example.com:8443/foo",
		"ftp://example.com/foo",
		"",
	}
	for _, raw := range bad {
		if _, err := ValidateHTTPSURL(raw, true); err == nil {
			t.Errorf("expected ValidateHTTPSURL(%q, true) to fail", raw)
		}
	}
	if _, err := ValidateHTTPSURL("https://example.com:8443/foo", false); err != nil {
		t.Errorf("expected port 8443 allowed when requirePort443=false, got %v", err)
	}
	if _, err := ValidateHTTPSURL("https://web.push.apple.com/abc", true); err != nil {
		t.Errorf("expected valid HTTPS URL, got %v", err)
	}
}
