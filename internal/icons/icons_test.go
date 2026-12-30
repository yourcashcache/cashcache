package icons

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"cashcache/internal/netguard"
	"cashcache/internal/store/sqlite"
)

func makeTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func newTestIconEnv(t *testing.T) (*sqlite.Store, *Service) {
	t.Helper()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "icons.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, NewService(st, nil)
}

func TestNormalizeDomainAndInferBrand(t *testing.T) {
	cases := map[string]string{
		"https://www.Vanguard.com/investor/login": "vanguard.com",
		"americanexpress.com":                     "americanexpress.com",
		"localhost":                               "",
		"http://127.0.0.1:8080":                   "",
		"bank.local":                              "",
		"10.0.0.1":                                "",
		"not a domain":                            "",
	}
	for in, want := range cases {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", in, got, want)
		}
	}

	b, ok := InferBrand("American Express Blue Cash Preferred® (2001)")
	if !ok || b.Domain != "americanexpress.com" {
		t.Fatalf("expected americanexpress.com, got %+v ok=%v", b, ok)
	}
	b, ok = InferBrand("Vanguard")
	if !ok || b.Domain != "vanguard.com" {
		t.Fatalf("expected vanguard.com, got %+v ok=%v", b, ok)
	}
}

func TestBlockedIPs(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.0.0.5", "100.64.0.1", "192.168.1.1", "169.254.169.254", "::1"} {
		if !netguard.IsBlockedIP(net.ParseIP(s)) {
			t.Errorf("expected IP %s to be blocked", s)
		}
	}
	if netguard.IsBlockedIP(net.ParseIP("93.184.216.34")) {
		t.Errorf("public IP should not be blocked")
	}
}

func TestEnsureDomainIconCachesAndRefreshes(t *testing.T) {
	st, svc := newTestIconEnv(t)
	ctx := context.Background()

	pngBytes := makeTestPNG(t, color.RGBA{0, 111, 207, 255})
	var hits atomic.Int32
	serveHTML := atomic.Bool{}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if serveHTML.Load() {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>not an image at all, just padding to exceed min bytes threshold for test</body></html>"))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer ts.Close()

	svc.allowPrivateHosts = true
	svc.httpClient = ts.Client()
	baseNow := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return baseNow }

	// First call downloads & caches
	key, err := svc.EnsureDomainIcon(ctx, ts.URL, "Test Bank", "#006fcf", false)
	if err != nil {
		t.Fatalf("EnsureDomainIcon: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits.Load())
	}

	// Second call within TTL hits DB cache with 0 additional HTTP requests
	key2, err := svc.EnsureDomainIcon(ctx, ts.URL, "Test Bank", "#006fcf", false)
	if err != nil || key2 != key {
		t.Fatalf("cached EnsureDomainIcon err=%v key=%q", err, key2)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected cache hit (1 total), got %d", hits.Load())
	}

	// Advance clock past 30 days -> refreshes
	svc.nowFn = func() time.Time { return baseNow.Add(31 * 24 * time.Hour) }
	if _, err := svc.EnsureDomainIcon(ctx, ts.URL, "Test Bank", "#006fcf", false); err != nil {
		t.Fatalf("stale refresh: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected stale refresh hit (2 total), got %d", hits.Load())
	}

	// HTML payload rejected
	serveHTML.Store(true)
	if _, err := svc.EnsureDomainIcon(ctx, ts.URL+"/bad", "Bad", "", true); err == nil {
		t.Fatalf("expected HTML payload to be rejected")
	}

	stored, err := st.GetInstitutionIcon(ctx, key)
	if err != nil || stored.ContentType != "image/png" || stored.Source != "domain" {
		t.Fatalf("unexpected stored icon: %+v err=%v", stored, err)
	}
}

func TestSavePlaidLogo(t *testing.T) {
	st, svc := newTestIconEnv(t)
	ctx := context.Background()
	pngB64 := base64.StdEncoding.EncodeToString(makeTestPNG(t, color.RGBA{150, 21, 29, 255}))

	key, err := svc.SavePlaidLogo(ctx, "ins_115616", "Vanguard", "https://investor.vanguard.com", "#96151d", pngB64)
	if err != nil {
		t.Fatalf("SavePlaidLogo: %v", err)
	}
	if key != "plaid_ins_115616" {
		t.Fatalf("unexpected key %q", key)
	}
	ic, err := st.GetInstitutionIcon(ctx, key)
	if err != nil || ic.Source != "plaid" || ic.ContentType != "image/png" {
		t.Fatalf("unexpected saved plaid icon: %+v err=%v", ic, err)
	}
}
