package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/store/sqlite"
)

func newTestPushEnv(t *testing.T) (*sqlite.Store, *crypto.Cipher, *Service, *domain.User) {
	t.Helper()
	dir := t.TempDir()
	st, err := sqlite.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	cipher, err := crypto.NewCipher(key)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	user := &domain.User{
		ID:           domain.NewID(),
		Username:     "tester",
		PasswordHash: "x",
		Role:         "owner",
		CreatedAt:    domain.NowUTC(),
	}
	if err := st.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	svc := NewService(st, cipher, "mailto:test@example.com", nil)
	svc.EnableInsecureTestMode(nil)
	return st, cipher, svc, user
}

func TestPushBlocksSSRFEndpointsByDefault(t *testing.T) {
	st, cipher, _, user := newTestPushEnv(t)
	strict := NewService(st, cipher, "mailto:test@example.com", nil)
	_, pubB64, _, authB64 := makeTestReceiver(t)

	blocked := []string{
		"http://127.0.0.1:8080/push",
		"http://localhost/push",
		"https://10.0.0.1/push",
		"https://100.64.0.1/push",
		"https://169.254.169.254/latest/meta-data",
		"https://web.push.apple.com:8443/push",
	}
	for _, ep := range blocked {
		if _, err := strict.Subscribe(context.Background(), user.ID, ep, pubB64, authB64, "test"); err == nil {
			t.Errorf("expected SSRF push endpoint %q to be rejected", ep)
		}
	}
}

func makeTestReceiver(t *testing.T) (*ecdh.PrivateKey, string, []byte, string) {
	t.Helper()
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen ua key: %v", err)
	}
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)
	return uaPriv, base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()), authSecret, base64.RawURLEncoding.EncodeToString(authSecret)
}

func TestRFC8291AppendixAVector(t *testing.T) {
	// RFC 8291 Appendix A test vector
	asPrivBytes, _ := base64.RawURLEncoding.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	uaPubBytes, _ := base64.RawURLEncoding.DecodeString("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	authSecret, _ := base64.RawURLEncoding.DecodeString("BTBZMqHH6r4Tts7J_aSIgg")
	salt, _ := base64.RawURLEncoding.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")
	wantBody, _ := base64.RawURLEncoding.DecodeString("DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN")

	asPriv, err := ecdh.P256().NewPrivateKey(asPrivBytes)
	if err != nil {
		t.Fatalf("new asPriv: %v", err)
	}
	plaintext := []byte("When I grow up, I want to be a watermelon")
	got, err := encryptPayloadWithParams(uaPubBytes, authSecret, plaintext, salt, asPriv)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !bytes.Equal(got, wantBody) {
		t.Fatalf("RFC 8291 mismatch:\ngot:  %x\nwant: %x", got, wantBody)
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	uaPriv, _, authSecret, _ := makeTestReceiver(t)
	plaintext := []byte(`{"title":"CashCache","body":"$742.50 at Best Buy","url":"/transactions"}`)
	encrypted, err := EncryptPayload(uaPriv.PublicKey().Bytes(), authSecret, plaintext)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	decrypted, err := decryptPayload(uaPriv, authSecret, encrypted)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("got %q want %q", decrypted, plaintext)
	}
}

func TestVAPIDPersistenceAndSignature(t *testing.T) {
	st, cipher, _, _ := newTestPushEnv(t)
	ctx := context.Background()

	k1, err := LoadOrCreateVAPIDKeys(ctx, st, cipher, "mailto:admin@example.com")
	if err != nil {
		t.Fatalf("create vapid: %v", err)
	}
	k2, err := LoadOrCreateVAPIDKeys(ctx, st, cipher, "mailto:admin@example.com")
	if err != nil {
		t.Fatalf("reload vapid: %v", err)
	}
	if k1.PublicKeyB64 != k2.PublicKeyB64 {
		t.Fatalf("reloaded public key mismatch")
	}

	rawSetting, _ := st.GetAppSetting(ctx, vapidSettingKey)
	if strings.Contains(rawSetting, `"priv"`) {
		t.Fatalf("VAPID private key must be encrypted at rest in app_settings")
	}

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	hdr, err := SignVAPIDHeader(k1, "https://web.push.apple.com/abc123", now)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if !strings.HasPrefix(hdr, "vapid t=") || !strings.Contains(hdr, ", k="+k1.PublicKeyB64) {
		t.Fatalf("unexpected header: %s", hdr)
	}
	jwtPart := strings.TrimPrefix(strings.Split(hdr, ",")[0], "vapid t=")
	parts := strings.Split(jwtPart, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT segments")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("expected 64-byte IEEE P1363 signature, got len=%d err=%v", len(sig), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(sig[0:32])
	s := new(big.Int).SetBytes(sig[32:64])
	pubBytes, _ := base64.RawURLEncoding.DecodeString(k1.PublicKeyB64)
	pub := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(pubBytes[1:33]),
		Y:     new(big.Int).SetBytes(pubBytes[33:65]),
	}
	if !ecdsa.Verify(pub, digest[:], r, s) {
		t.Fatalf("VAPID ES256 JWT signature failed verification")
	}
}

func TestNormalizeSubjectRejectsDotLocal(t *testing.T) {
	cases := map[string]string{
		"mailto:cashcache@example.local": defaultVAPIDSubject,
		"https://cashcache.local":        defaultVAPIDSubject,
		"http://cashcache.example.com":   defaultVAPIDSubject,
		"mailto:user@localhost":          defaultVAPIDSubject,
		"https://cashcache.example.com":  "https://cashcache.example.com",
		"mailto:user@example.com":        "mailto:user@example.com",
	}
	for in, want := range cases {
		if got := normalizeSubject(in); got != want {
			t.Errorf("normalizeSubject(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSendToUserPrivacyQuietHoursAndGonePruning(t *testing.T) {
	st, _, svc, user := newTestPushEnv(t)
	ctx := context.Background()

	uaPriv, pubB64, authSecret, authB64 := makeTestReceiver(t)

	var (
		mu       sync.Mutex
		received []Payload
		lastHdr  http.Header
		status   = http.StatusCreated
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		lastHdr = r.Header.Clone()
		if status >= 200 && status < 300 {
			plain, err := decryptPayload(uaPriv, authSecret, body)
			if err != nil {
				t.Errorf("decrypt received payload: %v", err)
			} else {
				var p Payload
				_ = json.Unmarshal(plain, &p)
				received = append(received, p)
			}
		}
		w.WriteHeader(status)
	}))
	defer ts.Close()

	if _, err := svc.Subscribe(ctx, user.ID, ts.URL+"/push", pubB64, authB64, "iPhone PWA"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	full := Payload{Title: "Large Transaction", Body: "$742.50 at Best Buy", URL: "/transactions"}
	redacted := Payload{Title: "CashCache — Large Transaction", Body: "A large transaction was recorded.", URL: "/transactions"}

	// Default prefs have PrivacyMode=true
	sent, failed, err := svc.SendToUser(ctx, user.ID, full, redacted, false)
	if err != nil || sent != 1 || failed != 0 {
		t.Fatalf("privacy send got sent=%d failed=%d err=%v", sent, failed, err)
	}
	mu.Lock()
	if got := received[0].Body; got != redacted.Body || strings.Contains(got, "Best Buy") || strings.Contains(got, "742.50") {
		mu.Unlock()
		t.Fatalf("expected redacted body, got %q", got)
	}
	if lastHdr.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(lastHdr.Get("Authorization"), "vapid t=") || lastHdr.Get("TTL") != "86400" {
		mu.Unlock()
		t.Fatalf("missing required Web Push headers: %v", lastHdr)
	}
	mu.Unlock()

	// Disable privacy mode and verify full payload
	prefs, _ := svc.GetPrefs(ctx, user.ID)
	prefs.PrivacyMode = false
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)
	if sent, _, _ := svc.SendToUser(ctx, user.ID, full, redacted, false); sent != 1 {
		t.Fatalf("expected full send to deliver 1, got %d", sent)
	}
	mu.Lock()
	if received[1].Body != full.Body {
		mu.Unlock()
		t.Fatalf("expected full body, got %q", received[1].Body)
	}
	mu.Unlock()

	// Quiet hours suppress non-bypass sends
	svc.nowFn = func() time.Time { return time.Date(2026, 12, 29, 23, 30, 0, 0, time.UTC) }
	prefs.QuietHoursEnabled = true
	prefs.QuietStartHour = 22
	prefs.QuietEndHour = 7
	prefs.Timezone = "UTC"
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)
	if sent, _, _ := svc.SendToUser(ctx, user.ID, full, redacted, false); sent != 0 {
		t.Fatalf("expected quiet hours to suppress send, got %d", sent)
	}
	// Test notification bypasses quiet hours
	if sent, _, _ := svc.SendTest(ctx, user.ID); sent != 1 {
		t.Fatalf("expected test notification to bypass quiet hours, got %d", sent)
	}

	// 410 Gone auto-prunes subscription
	mu.Lock()
	status = http.StatusGone
	mu.Unlock()
	prefs.QuietHoursEnabled = false
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)
	_, _, _ = svc.SendToUser(ctx, user.ID, full, redacted, false)
	subs, _ := st.ListPushSubscriptionsByUser(ctx, user.ID)
	if len(subs) != 0 {
		t.Fatalf("expected 410 Gone subscription to be pruned, %d remain", len(subs))
	}
}

func TestNotifyAfterSyncLargeTxnRulesAndDedup(t *testing.T) {
	st, _, svc, user := newTestPushEnv(t)
	ctx := context.Background()

	fixedNow := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return fixedNow }
	uaPriv, pubB64, authSecret, authB64 := makeTestReceiver(t)

	var (
		mu       sync.Mutex
		received []Payload
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		plain, err := decryptPayload(uaPriv, authSecret, body)
		if err == nil {
			var p Payload
			_ = json.Unmarshal(plain, &p)
			mu.Lock()
			received = append(received, p)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	_, _ = svc.Subscribe(ctx, user.ID, ts.URL+"/push", pubB64, authB64, "Desktop")
	prefs := DefaultPrefs()
	prefs.PrivacyMode = false
	prefs.LargeTransactionCents = 50000
	prefs.LargeTransactionDirection = "outflows"
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)

	acc := &domain.Account{ID: domain.NewID(), Name: "Checking", Type: "depository", Subtype: "checking", Currency: "USD", OwnershipPct: 100}
	if err := st.CreateAccount(ctx, acc); err != nil {
		t.Fatalf("create account: %v", err)
	}

	makeTxn := func(name string, amt int64, typ string) string {
		tx := &domain.Transaction{
			ID:                  domain.NewID(),
			AccountID:           acc.ID,
			Date:                "2026-12-28",
			AmountCents:         amt,
			Currency:            "USD",
			OriginalDescription: name,
			DisplayName:         name,
			Type:                typ,
			Status:              "posted",
		}
		if err := st.CreateTransaction(ctx, tx); err != nil {
			t.Fatalf("create txn: %v", err)
		}
		return tx.ID
	}

	idSmall := makeTxn("Coffee", -500, "expense")
	idLarge := makeTxn("Best Buy", -74250, "expense")
	idDeposit := makeTxn("Paycheck", 250000, "income")
	idTransfer := makeTxn("Savings Transfer", -100000, "transfer")
	conn := &domain.ProviderConnection{ID: domain.NewID(), InstitutionName: "Chase"}

	// Non-incremental (initial sync) must NOT fire large transaction alerts
	svc.NotifyAfterSync(ctx, conn, []string{idLarge}, false, "", false)
	mu.Lock()
	if len(received) != 0 {
		mu.Unlock()
		t.Fatalf("expected 0 alerts on initial sync, got %d", len(received))
	}
	mu.Unlock()

	// Incremental sync: only Best Buy outflow qualifies (deposit & transfer & small ignored)
	svc.NotifyAfterSync(ctx, conn, []string{idSmall, idLarge, idDeposit, idTransfer}, true, "", false)
	// Calling again must deduplicate
	svc.NotifyAfterSync(ctx, conn, []string{idLarge}, true, "", false)
	mu.Lock()
	if len(received) != 1 || !strings.Contains(received[0].Body, "742.50") || !strings.Contains(received[0].Body, "Best Buy") {
		mu.Unlock()
		t.Fatalf("unexpected large txn alerts: %+v", received)
	}
	mu.Unlock()

	// Switch direction to "both": deposit now triggers too
	prefs.LargeTransactionDirection = "both"
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)
	svc.NotifyAfterSync(ctx, conn, []string{idDeposit}, true, "", false)
	mu.Lock()
	if len(received) != 2 || !strings.Contains(received[1].Body, "2500.00") {
		mu.Unlock()
		t.Fatalf("expected deposit alert with direction=both, got %+v", received)
	}
	mu.Unlock()
}

func TestRunScheduledChecksAndDedup(t *testing.T) {
	st, _, svc, user := newTestPushEnv(t)
	ctx := context.Background()

	fixedNow := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return fixedNow }
	uaPriv, pubB64, authSecret, authB64 := makeTestReceiver(t)

	var (
		mu       sync.Mutex
		received []Payload
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		plain, err := decryptPayload(uaPriv, authSecret, body)
		if err == nil {
			var p Payload
			_ = json.Unmarshal(plain, &p)
			mu.Lock()
			received = append(received, p)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	_, _ = svc.Subscribe(ctx, user.ID, ts.URL+"/push", pubB64, authB64, "Phone")
	prefs := DefaultPrefs()
	prefs.PrivacyMode = false
	prefs.LowBalanceCents = 50000
	prefs.UpcomingBillsDays = 3
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)

	acc := &domain.Account{ID: domain.NewID(), Name: "Main Checking", Type: "depository", Subtype: "checking", Currency: "USD", CurrentBalanceCents: 60000, OwnershipPct: 100}
	_ = st.CreateAccount(ctx, acc)
	rl := &domain.RecurringRule{
		ID:            domain.NewID(),
		AccountID:     acc.ID,
		Name:          "Electric Bill",
		AmountCents:   -20000,
		Type:          "expense",
		Frequency:     "monthly",
		IntervalCount: 1,
		StartDate:     "2026-12-30",
		NextDueDate:   "2026-12-30",
		IsActive:      true,
	}
	_ = st.CreateRecurringRule(ctx, rl)

	svc.RunScheduledChecks(ctx)
	svc.RunScheduledChecks(ctx) // must dedup

	mu.Lock()
	defer mu.Unlock()
	kinds := map[string]int{}
	for _, p := range received {
		kinds[p.Kind]++
	}
	if kinds["low_balance"] != 1 || kinds["upcoming_bill"] != 1 {
		t.Fatalf("expected 1 low_balance and 1 upcoming_bill alert, got %+v (%+v)", kinds, received)
	}
}

func TestPerDevicePrivacyModeOverride(t *testing.T) {
	_, _, svc, user := newTestPushEnv(t)
	ctx := context.Background()

	phonePriv, phonePubB64, phoneAuth, phoneAuthB64 := makeTestReceiver(t)
	deskPriv, deskPubB64, deskAuth, deskAuthB64 := makeTestReceiver(t)
	defPriv, defPubB64, defAuth, defAuthB64 := makeTestReceiver(t)

	var (
		mu       sync.Mutex
		byDevice = map[string]Payload{}
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var (
			plain []byte
			err   error
			key   string
		)
		switch r.URL.Path {
		case "/phone":
			plain, err = decryptPayload(phonePriv, phoneAuth, body)
			key = "phone"
		case "/desktop":
			plain, err = decryptPayload(deskPriv, deskAuth, body)
			key = "desktop"
		case "/default":
			plain, err = decryptPayload(defPriv, defAuth, body)
			key = "default"
		}
		if err == nil {
			var p Payload
			_ = json.Unmarshal(plain, &p)
			mu.Lock()
			byDevice[key] = p
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	phoneSub, err := svc.Subscribe(ctx, user.ID, ts.URL+"/phone", phonePubB64, phoneAuthB64, "iPhone")
	if err != nil {
		t.Fatalf("subscribe phone: %v", err)
	}
	deskSub, err := svc.Subscribe(ctx, user.ID, ts.URL+"/desktop", deskPubB64, deskAuthB64, "Desktop")
	if err != nil {
		t.Fatalf("subscribe desktop: %v", err)
	}
	_, err = svc.Subscribe(ctx, user.ID, ts.URL+"/default", defPubB64, defAuthB64, "Tablet")
	if err != nil {
		t.Fatalf("subscribe tablet: %v", err)
	}

	// Global default: private (true)
	prefs := DefaultPrefs()
	prefs.PrivacyMode = true
	_, _ = svc.SavePrefs(ctx, user.ID, prefs)

	trueVal, falseVal := true, false
	if _, err := svc.UpdateSubscriptionPrivacy(ctx, user.ID, phoneSub.ID, &trueVal); err != nil {
		t.Fatalf("set phone privacy=true: %v", err)
	}
	if _, err := svc.UpdateSubscriptionPrivacy(ctx, user.ID, deskSub.ID, &falseVal); err != nil {
		t.Fatalf("set desktop privacy=false: %v", err)
	}

	// Re-subscribing existing endpoint must preserve privacy_mode override
	reSub, err := svc.Subscribe(ctx, user.ID, ts.URL+"/desktop", deskPubB64, deskAuthB64, "Desktop Renamed")
	if err != nil {
		t.Fatalf("resubscribe desktop: %v", err)
	}
	if reSub.PrivacyMode == nil || *reSub.PrivacyMode != false {
		t.Fatalf("expected privacy_mode=false preserved on resubscribe, got %+v", reSub.PrivacyMode)
	}

	full := Payload{Title: "Large Transaction", Body: "$742.50 at Best Buy", URL: "/transactions"}
	redacted := Payload{Title: "CashCache", Body: "A large transaction was recorded.", URL: "/transactions"}

	sent, failed, err := svc.SendToUser(ctx, user.ID, full, redacted, true)
	if err != nil || sent != 3 || failed != 0 {
		t.Fatalf("SendToUser: sent=%d failed=%d err=%v", sent, failed, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if byDevice["phone"].Body != redacted.Body {
		t.Fatalf("phone expected redacted payload, got %+v", byDevice["phone"])
	}
	if byDevice["desktop"].Body != full.Body {
		t.Fatalf("desktop expected full payload, got %+v", byDevice["desktop"])
	}
	if byDevice["default"].Body != redacted.Body {
		t.Fatalf("tablet (nil override) expected global default redacted payload, got %+v", byDevice["default"])
	}
}
