package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cashcache/internal/auth"
	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/providers/simplefin"
	"cashcache/internal/push"
	"cashcache/internal/store/sqlite"
	syncsvc "cashcache/internal/sync"
)

func TestSecurityHardeningControls(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "sec.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x77}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, true, "")
	authSvc.SetCipher(cipher)
	pushSvc := push.NewService(st, cipher, "mailto:sec@example.com", nil)
	syncSvc := syncsvc.NewService(st, cipher, simplefin.NewClient(), nil, nil)
	srv := NewServer(st, authSvc, syncSvc, nil, nil, ServerOptions{
		Cipher:       cipher,
		DataDir:      t.TempDir(),
		CookieSecure: true,
		Push:         pushSvc,
	})
	ts := httptest.NewTLSServer(srv.Handler())
	defer ts.Close()

	// Helper clients with distinct cookie jars trusting httptest TLS cert
	makeClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{
			Transport: ts.Client().Transport,
			Jar:       jar,
		}
	}
	ownerClient := makeClient()
	memberClient := makeClient()

	// 1. Global security headers & no-store on APIs
	resp := doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/auth/status", nil)
	resp.Body.Close()
	for _, hdr := range []string{
		"Content-Security-Policy",
		"Strict-Transport-Security",
		"X-Frame-Options",
		"X-Content-Type-Options",
		"Referrer-Policy",
		"Permissions-Policy",
	} {
		if resp.Header.Get(hdr) == "" {
			t.Errorf("missing security header %s", hdr)
		}
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		t.Errorf("expected no-store Cache-Control, got %q", resp.Header.Get("Cache-Control"))
	}
	if strings.Contains(resp.Header.Get("Content-Security-Policy"), "'unsafe-inline'") && strings.Contains(strings.Split(resp.Header.Get("Content-Security-Policy"), "script-src")[1], "'unsafe-inline'") {
		// Check specifically script-src directive
		for _, part := range strings.Split(resp.Header.Get("Content-Security-Policy"), ";") {
			p := strings.TrimSpace(part)
			if strings.HasPrefix(p, "script-src ") && strings.Contains(p, "unsafe-inline") {
				t.Errorf("script-src must not allow unsafe-inline: %q", p)
			}
		}
	}

	// 2. Fail-closed Plaid webhook when neither secret nor Plaid creds are configured
	whReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/webhooks/plaid", bytes.NewReader([]byte(`{"webhook_type":"TRANSACTIONS"}`)))
	resp, _ = ownerClient.Do(whReq)
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed Plaid webhook, got %d", resp.StatusCode)
	}

	// 3. Setup owner & create member
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "ownerpassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup owner status=%d", resp.StatusCode)
	}

	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/users", map[string]string{
		"username": "member",
		"password": "memberpassword123",
		"role":     "member",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create member status=%d", resp.StatusCode)
	}

	// Seed an owner-owned provider connection
	ownerUser, _ := st.GetUserByUsername(ctx, "owner")
	conn := &domain.ProviderConnection{
		ID:                   domain.NewID(),
		OwnerUserID:          &ownerUser.ID,
		Provider:             "simplefin",
		InstitutionName:      "Owner Bank",
		EncryptedCredentials: "dummy",
		Status:               "healthy",
		CreatedAt:            domain.NowUTC(),
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}

	// Login as member
	resp = doReq(t, memberClient, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "member",
		"password": "memberpassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("member login status=%d", resp.StatusCode)
	}

	// 4. Member must be forbidden (403) from owner-only routes and owner's connections
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/system/backups", nil},
		{http.MethodPost, "/api/v1/system/backups", nil},
		{http.MethodPost, "/api/v1/icons/refresh", nil},
		{http.MethodPost, "/api/v1/connections/simplefin", map[string]string{"setup_token": "abc"}},
		{http.MethodPatch, "/api/v1/connections/" + conn.ID, map[string]any{"sync_enabled": false}},
		{http.MethodPost, "/api/v1/connections/" + conn.ID + "/purge-data", nil},
		{http.MethodDelete, "/api/v1/connections/" + conn.ID, nil},
	} {
		resp = doReq(t, memberClient, tc.method, ts.URL+tc.path, tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("member %s %s: got %d, want 403", tc.method, tc.path, resp.StatusCode)
		}
	}

	// 5. Server-side App Lock enforcement (423 Locked)
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/lock", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("lock session status=%d", resp.StatusCode)
	}
	resp = doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/dashboard", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusLocked {
		t.Fatalf("expected 423 Locked on dashboard while locked, got %d", resp.StatusCode)
	}
	resp = doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/export/json", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusLocked {
		t.Fatalf("expected 423 Locked on export while locked, got %d", resp.StatusCode)
	}
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/unlock-password", map[string]string{
		"password": "ownerpassword123",
	})
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unlock password status=%d body=%s", resp.StatusCode, string(bodyBytes))
	}
	resp = doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/dashboard", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on dashboard after unlock, got %d", resp.StatusCode)
	}

	// 6. Password change must revoke OTHER sessions in DB while issuing fresh session for caller
	secondOwnerClient := makeClient()
	resp = doReq(t, secondOwnerClient, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "owner",
		"password": "ownerpassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second owner login status=%d", resp.StatusCode)
	}

	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/password", map[string]string{
		"current_password": "ownerpassword123",
		"new_password":     "ownernewpass456",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("password change status=%d", resp.StatusCode)
	}
	// Second session must now be dead (401).
	resp = doReq(t, secondOwnerClient, http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected revoked second session to return 401, got %d", resp.StatusCode)
	}
	// Caller session stays valid (rotated cookie).
	resp = doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected caller session to remain valid after password change, got %d", resp.StatusCode)
	}

	// 7. TOTP enable must reject client-supplied empty secret / missing password
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/totp/setup", nil)
	var totpSetup struct {
		Secret string `json:"secret"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&totpSetup)
	resp.Body.Close()
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/totp/enable", map[string]string{
		"secret": "",
		"code":   "000000",
	})
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("expected TOTP enable with unknown secret field to be rejected")
	}

	// 8. CSV formula injection neutralization
	if got := sanitizeCSVCell("=SUM(A1:A2)"); got != "'=SUM(A1:A2)" {
		t.Errorf("sanitizeCSVCell failed: got %q", got)
	}
	if got := sanitizeCSVCell("  @cmd"); got != "'  @cmd" {
		t.Errorf("sanitizeCSVCell trimmed failed: got %q", got)
	}
	if got := sanitizeCSVCell("Whole Foods"); got != "Whole Foods" {
		t.Errorf("sanitizeCSVCell altered safe value: got %q", got)
	}

	// 9. Reject invalid CSS color on category/tag creation
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/tags", map[string]string{
		"name":  "badcolor",
		"color": "red; background-image: url(https://evil.example)",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid tag color, got %d", resp.StatusCode)
	}

	// 10. Reject extreme snapshot dates (DoS guard)
	if err := domain.ValidateDateISO("0001-01-01"); err == nil {
		t.Fatal("expected ValidateDateISO to reject year 0001")
	}

	// 11. Reject cross-site Sec-Fetch-Site on mutating CSRF route & export navigation
	crossReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/tags", bytes.NewReader([]byte(`{"name":"x"}`)))
	crossReq.Header.Set("Content-Type", "application/json")
	crossReq.Header.Set("X-Requested-With", "fetch")
	crossReq.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, _ = ownerClient.Do(crossReq)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-site Sec-Fetch-Site POST, got %d", resp.StatusCode)
	}
	_ = time.Second
}
