package auth

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"testing"

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/store/sqlite"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword("correct-horse-battery-staple", hash) {
		t.Fatal("expected password to verify")
	}
	if VerifyPassword("wrong-password", hash) {
		t.Fatal("expected wrong password to fail verification")
	}
}

func TestSessionMiddlewareAndCSRF(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	svc := NewService(st, false, "")
	user := &domain.User{
		Username:     "adam",
		PasswordHash: "placeholder",
		Role:         "owner",
	}
	if err := st.CreateUser(t.Context(), user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	rrLogin := httptest.NewRecorder()
	if err := svc.CreateSession(t.Context(), rrLogin, user.ID); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	cookies := rrLogin.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	protected := RequireCSRF(svc.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFromContext(r.Context())
		if !ok || u.Username != "adam" {
			t.Fatalf("missing user in context")
		}
		w.WriteHeader(http.StatusOK)
	})))

	// Unauthenticated GET fails with 401.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	rr := httptest.NewRecorder()
	protected.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	// Authenticated GET succeeds.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	req.AddCookie(cookies[0])
	rr = httptest.NewRecorder()
	protected.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// POST without X-Requested-With fails with 403.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/accounts", nil)
	req.AddCookie(cookies[0])
	rr = httptest.NewRecorder()
	protected.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF header, got %d", rr.Code)
	}

	// POST with X-Requested-With: fetch succeeds.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/accounts", nil)
	req.AddCookie(cookies[0])
	req.Header.Set("X-Requested-With", "fetch")
	rr = httptest.NewRecorder()
	protected.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 with CSRF header, got %d", rr.Code)
	}
}

func TestTrustedHeaderAutoProvision(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "proxy.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	svc := NewService(st, true, "Remote-User")
	svc.SetTrustedProxies([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, true)
	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x55}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	svc.SetCipher(cipher)

	// Untrusted peer must NOT be able to spoof Remote-User.
	spoofReq := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	spoofReq.RemoteAddr = "203.0.113.99:54321"
	spoofReq.Header.Set("Remote-User", "tailscale-user")
	if u, err := svc.CurrentUser(spoofReq); err != nil || u != nil {
		t.Fatalf("expected untrusted peer header to be ignored, got u=%+v err=%v", u, err)
	}

	// Trusted proxy auto-provisions first user as owner.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	req.RemoteAddr = "127.0.0.1:44444"
	req.Header.Set("Remote-User", "tailscale-user")

	user, err := svc.CurrentUser(req)
	if err != nil {
		t.Fatalf("CurrentUser: %v", err)
	}
	if user == nil || user.Username != "tailscale-user" || user.Role != "owner" {
		t.Fatalf("expected auto-provisioned owner user, got %+v", user)
	}
	if user.EncryptedDEK == nil || *user.EncryptedDEK == "" {
		t.Fatalf("expected auto-provisioned user to have wrapped DEK")
	}

	// Second auto-provisioned user must get member role, NOT owner.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	req2.RemoteAddr = "127.0.0.1:44445"
	req2.Header.Set("Remote-User", "second-user")
	user2, err := svc.CurrentUser(req2)
	if err != nil {
		t.Fatalf("CurrentUser 2: %v", err)
	}
	if user2 == nil || user2.Role != "member" {
		t.Fatalf("expected second auto-provisioned user to be member, got %+v", user2)
	}
}

func TestVerifyPasswordRejectsMalformedPHC(t *testing.T) {
	cases := []string{
		"",
		"$argon2id$v=18$m=65536,t=1,p=4$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=65536,t=0,p=4$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=65536,t=1,p=0$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=65536,t=1,p=256$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=9999999,t=1,p=4$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
	}
	for _, c := range cases {
		if VerifyPassword("pw", c) {
			t.Errorf("expected VerifyPassword to reject malformed hash %q", c)
		}
	}
}
