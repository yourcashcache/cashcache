package syncsvc

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/providers/plaid"
	"cashcache/internal/providers/simplefin"
	"cashcache/internal/store/sqlite"
)

func setupTestEnv(t *testing.T) (*sqlite.Store, *crypto.Cipher) {
	t.Helper()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SeedDefaultCategories(t.Context()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	return st, cipher
}

func TestSimpleFINSyncPendingPromotionTransfersAndRecurring(t *testing.T) {
	st, cipher := setupTestEnv(t)
	ctx := t.Context()
	today := domain.TodayISO()
	nowUnix := time.Now().UTC().Unix()

	syncStep := 1
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/claim":
			_, _ = w.Write([]byte(strings.Replace(ts.URL, "http://", "http://u:p@", 1) + "/sfin"))
		case "/sfin/accounts":
			var chkTxns []map[string]any
			if syncStep == 1 {
				chkTxns = []map[string]any{
					{"id": "s-pend-1", "transacted_at": nowUnix, "amount": "-65.00", "description": "ACME Market", "pending": true},
				}
			} else if syncStep == 2 {
				chkTxns = []map[string]any{
					{"id": "s-post-1", "posted": nowUnix, "amount": "-65.00", "description": "ACME Market #12", "pending": false},
					{"id": "s-xfer-out", "posted": nowUnix, "amount": "-500.00", "description": "Card Payment", "pending": false},
					{"id": "s-util", "posted": nowUnix, "amount": "-120.00", "description": "City Electric Utility", "pending": false},
				}
			} else {
				chkTxns = []map[string]any{
					{"id": "s-post-1", "posted": nowUnix, "amount": "-65.00", "description": "ACME Market #12", "pending": false},
					{"id": "s-xfer-out", "posted": nowUnix, "amount": "-500.00", "description": "Card Payment", "pending": false},
					{"id": "s-util", "posted": nowUnix, "amount": "-120.00", "description": "City Electric Utility", "pending": false},
					{"id": "s-post-2", "posted": nowUnix, "amount": "-42.00", "description": "ACME Market #99", "pending": false},
				}
			}
			var ccTxns []map[string]any
			if syncStep >= 2 {
				ccTxns = []map[string]any{
					{"id": "s-xfer-in", "posted": nowUnix, "amount": "500.00", "description": "Payment Thank You", "pending": false},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{"id": "a-chk", "name": "Checking", "currency": "USD", "balance": "2000.00", "transactions": chkTxns},
					{"id": "a-cc", "name": "Visa Card", "currency": "USD", "balance": "500.00", "transactions": ccTxns},
				},
			})
		}
	}))
	defer ts.Close()

	owner := &domain.User{
		ID:           domain.NewID(),
		Username:     "owner",
		PasswordHash: "hash",
		Role:         "owner",
		CreatedAt:    domain.NowUTC(),
	}
	if err := st.CreateUser(ctx, owner); err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}

	sfinClient := simplefin.NewClient()
	sfinClient.EnableInsecureTestMode()
	svc := NewService(st, cipher, sfinClient, plaid.NewClient("", "", "sandbox", ""), nil)
	token := base64.StdEncoding.EncodeToString([]byte(ts.URL + "/claim"))
	conn, run1, err := svc.ConnectSimpleFIN(ctx, owner.ID, token, "My Bank")
	if err != nil {
		t.Fatalf("ConnectSimpleFIN: %v", err)
	}
	if !strings.HasPrefix(conn.EncryptedCredentials, crypto.EnvelopePrefix) {
		t.Fatalf("expected envelope-encrypted credentials, got %q", conn.EncryptedCredentials)
	}
	if conn.OwnerUserID == nil || *conn.OwnerUserID != owner.ID {
		t.Fatalf("expected OwnerUserID=%q, got %v", owner.ID, conn.OwnerUserID)
	}
	if run1 == nil || run1.AddedCount != 1 {
		t.Fatalf("expected 1 added on initial sync, got %+v", run1)
	}

	// User categorizes the pending transaction.
	groups, _ := st.ListGroupsWithCategories(ctx)
	catID := groups[1].Categories[0].ID
	txns, _, _ := st.ListTransactions(ctx, domain.TransactionFilter{})
	txns[0].CategoryID = &catID
	if err := st.UpdateTransaction(ctx, &txns[0]); err != nil {
		t.Fatalf("UpdateTransaction: %v", err)
	}

	// Create an auto_post=false recurring rule matching City Electric.
	accounts, _ := st.ListAccounts(ctx)
	var chkID string
	for _, a := range accounts {
		if a.Name == "Checking" {
			chkID = a.ID
		}
	}
	rule := &domain.RecurringRule{
		AccountID:                 chkID,
		Name:                      "City Electric",
		AmountCents:               -12000,
		Type:                      "expense",
		Frequency:                 "monthly",
		IntervalCount:             1,
		StartDate:                 today,
		NextDueDate:               today,
		AutoPost:                  false,
		MatchAmountToleranceCents: 500,
		IsActive:                  true,
	}
	if err := st.CreateRecurringRule(ctx, rule); err != nil {
		t.Fatalf("CreateRecurringRule: %v", err)
	}

	// Step 2: posted version arrives -> promotes pending preserving category, links transfer pair, matches recurring rule.
	syncStep = 2
	run2, err := svc.SyncConnection(ctx, conn.ID)
	if err != nil {
		t.Fatalf("SyncConnection step 2: %v", err)
	}
	if run2.AddedCount != 3 || run2.UpdatedCount != 1 {
		t.Fatalf("expected added=3 updated=1, got added=%d updated=%d", run2.AddedCount, run2.UpdatedCount)
	}

	// Verify category survived pending->posted promotion.
	txns, total, _ := st.ListTransactions(ctx, domain.TransactionFilter{Search: "ACME"})
	if total != 1 || txns[0].Status != "posted" || txns[0].CategoryID == nil || *txns[0].CategoryID != catID {
		t.Fatalf("pending promotion failed to preserve category: total=%d txn=%+v", total, txns)
	}

	// Verify transfer auto-linking.
	xfers, xTotal, _ := st.ListTransactions(ctx, domain.TransactionFilter{Type: "transfer"})
	if xTotal != 2 || xfers[0].TransferPairID == nil || xfers[1].TransferPairID == nil {
		t.Fatalf("expected 2 linked transfer txns, got %d", xTotal)
	}

	// Verify recurring rule matched and advanced next_due_date.
	updatedRule, _ := st.GetRecurringRule(ctx, rule.ID)
	if updatedRule.NextDueDate <= today {
		t.Fatalf("expected recurring rule next_due_date to advance past %s, got %s", today, updatedRule.NextDueDate)
	}

	// Verify built-in SimpleFIN auto-categorization ran.
	utilTxns, uTotal, _ := st.ListTransactions(ctx, domain.TransactionFilter{Search: "City Electric Utility"})
	if uTotal != 1 || utilTxns[0].CategoryName == nil || *utilTxns[0].CategoryName != "Utilities" {
		t.Fatalf("expected City Electric Utility -> Utilities, got %+v", utilTxns)
	}
	ccPayTxns, ccTotal, _ := st.ListTransactions(ctx, domain.TransactionFilter{Search: "Payment Thank You"})
	if ccTotal != 1 || ccPayTxns[0].CategoryName == nil || *ccPayTxns[0].CategoryName != "Credit Card Payment" || ccPayTxns[0].Type != "transfer" {
		t.Fatalf("expected Payment Thank You -> Credit Card Payment (transfer), got %+v", ccPayTxns)
	}

	// Step 3: a second ACME Market transaction arrives -> inherits category from learned merchant history.
	syncStep = 3
	run3, err := svc.SyncConnection(ctx, conn.ID)
	if err != nil {
		t.Fatalf("SyncConnection step 3: %v", err)
	}
	if run3.AddedCount != 1 {
		t.Fatalf("expected 1 added on step 3, got %+v", run3)
	}
	acmeNew, aTotal, _ := st.ListTransactions(ctx, domain.TransactionFilter{Search: "ACME Market #99"})
	if aTotal != 1 || acmeNew[0].CategoryID == nil || *acmeNew[0].CategoryID != catID {
		t.Fatalf("expected ACME Market #99 to learn category %q from history, got %+v", catID, acmeNew)
	}
}

func TestPlaidNeedsReauthMarksConnection(t *testing.T) {
	st, cipher := setupTestEnv(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/item/public_token/exchange":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "acc-1", "item_id": "item-1"})
		case "/accounts/get":
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error_code":    "ITEM_LOGIN_REQUIRED",
				"error_message": "re-login required",
			})
		}
	}))
	defer ts.Close()

	owner := &domain.User{
		ID:           domain.NewID(),
		Username:     "plaid-owner",
		PasswordHash: "hash",
		Role:         "owner",
		CreatedAt:    domain.NowUTC(),
	}
	if err := st.CreateUser(t.Context(), owner); err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}

	pc := plaid.NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	pc.BaseURL = ts.URL
	svc := NewService(st, cipher, simplefin.NewClient(), pc, nil)

	conn, _, err := svc.ConnectPlaid(t.Context(), owner.ID, "public-1", "Chase")
	if err != nil {
		t.Fatalf("ConnectPlaid: %v", err)
	}
	if !strings.HasPrefix(conn.EncryptedCredentials, crypto.EnvelopePrefix) {
		t.Fatalf("expected envelope-encrypted Plaid credentials, got %q", conn.EncryptedCredentials)
	}
	if conn.OwnerUserID == nil || *conn.OwnerUserID != owner.ID {
		t.Fatalf("expected OwnerUserID=%q, got %v", owner.ID, conn.OwnerUserID)
	}
	if conn.Status != "needs_reauth" {
		t.Fatalf("expected status needs_reauth, got %s", conn.Status)
	}
}

func TestEnvelopeEncryptionUserIsolationAndCryptoShred(t *testing.T) {
	st, cipher := setupTestEnv(t)
	ctx := t.Context()

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/claim-alice":
			_, _ = w.Write([]byte(strings.Replace(ts.URL, "http://", "http://alice:p1@", 1) + "/sfin-alice"))
		case "/claim-bob":
			_, _ = w.Write([]byte(strings.Replace(ts.URL, "http://", "http://bob:p2@", 1) + "/sfin-bob"))
		case "/sfin-alice/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{"id": "alice-chk", "name": "Alice Checking", "currency": "USD", "balance": "1000.00"},
				},
			})
		case "/sfin-bob/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{"id": "bob-chk", "name": "Bob Checking", "currency": "USD", "balance": "2000.00"},
				},
			})
		}
	}))
	defer ts.Close()

	alice := &domain.User{ID: domain.NewID(), Username: "alice", PasswordHash: "h1", Role: "owner", CreatedAt: domain.NowUTC()}
	bob := &domain.User{ID: domain.NewID(), Username: "bob", PasswordHash: "h2", Role: "member", CreatedAt: domain.NowUTC()}
	if err := st.CreateUser(ctx, alice); err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	if err := st.CreateUser(ctx, bob); err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}

	sfinClient := simplefin.NewClient()
	sfinClient.EnableInsecureTestMode()
	svc := NewService(st, cipher, sfinClient, plaid.NewClient("", "", "sandbox", ""), nil)
	tokAlice := base64.StdEncoding.EncodeToString([]byte(ts.URL + "/claim-alice"))
	tokBob := base64.StdEncoding.EncodeToString([]byte(ts.URL + "/claim-bob"))

	connAlice, _, err := svc.ConnectSimpleFIN(ctx, alice.ID, tokAlice, "Alice Bank")
	if err != nil {
		t.Fatalf("ConnectSimpleFIN alice: %v", err)
	}
	connBob, _, err := svc.ConnectSimpleFIN(ctx, bob.ID, tokBob, "Bob Bank")
	if err != nil {
		t.Fatalf("ConnectSimpleFIN bob: %v", err)
	}

	gotAlice, err := st.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatalf("GetUserByID alice: %v", err)
	}
	gotBob, err := st.GetUserByID(ctx, bob.ID)
	if err != nil {
		t.Fatalf("GetUserByID bob: %v", err)
	}
	if gotAlice.EncryptedDEK == nil || gotBob.EncryptedDEK == nil || *gotAlice.EncryptedDEK == *gotBob.EncryptedDEK {
		t.Fatal("expected distinct wrapped DEKs for alice and bob")
	}
	if !strings.HasPrefix(connAlice.EncryptedCredentials, crypto.EnvelopePrefix) || !strings.HasPrefix(connBob.EncryptedCredentials, crypto.EnvelopePrefix) {
		t.Fatal("expected both connections to use env1: envelope encryption")
	}

	// Deleting Bob cascades to Bob's connection (crypto-shred), preserves historical account, and leaves Alice's sync working.
	if err := st.DeleteUser(ctx, bob.ID); err != nil {
		t.Fatalf("DeleteUser bob: %v", err)
	}
	if _, err := st.GetConnection(ctx, connBob.ID); err == nil {
		t.Fatal("expected bob's connection to be deleted via cascade")
	}
	accounts, err := st.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	foundBobAcc := false
	for _, a := range accounts {
		if a.Name == "Bob Checking" {
			foundBobAcc = true
			if a.ConnectionID != nil {
				t.Fatalf("expected Bob Checking connection_id to be NULL after cascade, got %v", *a.ConnectionID)
			}
		}
	}
	if !foundBobAcc {
		t.Fatal("expected Bob Checking historical account to remain intact")
	}
	if run, err := svc.SyncConnection(ctx, connAlice.ID); err != nil || run.Status != "success" {
		t.Fatalf("expected alice sync to succeed after deleting bob, got run=%+v err=%v", run, err)
	}

	// Re-linking Alice's bank on a new connection should re-attach her orphaned account instead of duplicating it.
	if err := st.DeleteConnection(ctx, connAlice.ID); err != nil {
		t.Fatalf("DeleteConnection alice: %v", err)
	}
	beforeRelink, _ := st.ListAccounts(ctx)
	countAliceBefore := 0
	for _, a := range beforeRelink {
		if a.Name == "Alice Checking" {
			countAliceBefore++
		}
	}
	if _, _, err := svc.ConnectSimpleFIN(ctx, alice.ID, tokAlice, "Alice Bank Relinked"); err != nil {
		t.Fatalf("relink Alice: %v", err)
	}
	afterRelink, _ := st.ListAccounts(ctx)
	countAliceAfter := 0
	reattached := false
	for _, a := range afterRelink {
		if a.Name == "Alice Checking" {
			countAliceAfter++
			if a.ConnectionID != nil {
				reattached = true
			}
		}
	}
	if countAliceAfter != countAliceBefore || !reattached {
		t.Fatalf("expected Alice Checking to re-attach without duplicate: before=%d after=%d reattached=%v", countAliceBefore, countAliceAfter, reattached)
	}
}

func TestPauseResumePurgeAndPlaidRevoke(t *testing.T) {
	st, cipher := setupTestEnv(t)
	ctx := t.Context()

	removedCalls := 0
	var removedToken string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/item/public_token/exchange":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "access-pause-1", "item_id": "item-p1"})
		case "/accounts/get":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{
						"account_id": "p-chk",
						"name":       "Pause Checking",
						"type":       "depository",
						"subtype":    "checking",
						"balances":   map[string]any{"current": 1200.00, "iso_currency_code": "USD"},
					},
				},
			})
		case "/transactions/sync":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"added": []map[string]any{
					{
						"account_id":     "p-chk",
						"transaction_id": "ptx-p1",
						"amount":         25.00,
						"date":           domain.TodayISO(),
						"name":           "Coffee Shop",
						"pending":        false,
					},
				},
				"modified":    []any{},
				"removed":     []any{},
				"next_cursor": "cur-p1",
				"has_more":    false,
			})
		case "/item/remove":
			removedCalls++
			if tok, ok := body["access_token"].(string); ok {
				removedToken = tok
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"request_id": "req-rm"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	owner := &domain.User{
		ID:           domain.NewID(),
		Username:     "pause-owner",
		PasswordHash: "hash",
		Role:         "owner",
		CreatedAt:    domain.NowUTC(),
	}
	if err := st.CreateUser(ctx, owner); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	pc := plaid.NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	pc.BaseURL = ts.URL
	svc := NewService(st, cipher, simplefin.NewClient(), pc, nil)

	conn, _, err := svc.ConnectPlaid(ctx, owner.ID, "pub-p1", "Vanguard Trial")
	if err != nil {
		t.Fatalf("ConnectPlaid: %v", err)
	}
	if conn.AccountCount != 1 || !conn.SyncEnabled {
		t.Fatalf("expected 1 synced account & sync_enabled=true, got %+v", conn)
	}

	// Pause & purge linked data while keeping connection + credentials intact.
	deletedAccs, err := svc.SetSyncEnabled(ctx, conn.ID, false, true)
	if err != nil || deletedAccs != 1 {
		t.Fatalf("SetSyncEnabled(false, true) deleted=%d err=%v", deletedAccs, err)
	}
	pausedConn, err := st.GetConnection(ctx, conn.ID)
	if err != nil {
		t.Fatalf("GetConnection after pause: %v", err)
	}
	if pausedConn.SyncEnabled || pausedConn.AccountCount != 0 || pausedConn.SyncCursor != nil {
		t.Fatalf("expected paused conn with 0 accounts and nil cursor, got enabled=%v accounts=%d cursor=%v",
			pausedConn.SyncEnabled, pausedConn.AccountCount, pausedConn.SyncCursor)
	}
	if _, err := svc.SyncConnection(ctx, conn.ID); err != ErrSyncPaused {
		t.Fatalf("expected ErrSyncPaused while paused, got %v", err)
	}
	// SyncAllDue must skip paused connection.
	if err := svc.SyncAllDue(ctx); err != nil {
		t.Fatalf("SyncAllDue: %v", err)
	}
	if _, total, _ := st.ListTransactions(ctx, domain.TransactionFilter{}); total != 0 {
		t.Fatalf("expected 0 transactions after pause+purge, got %d", total)
	}

	// Resume & sync re-imports cleanly from cleared cursor.
	if _, err := svc.SetSyncEnabled(ctx, conn.ID, true, false); err != nil {
		t.Fatalf("SetSyncEnabled(true, false): %v", err)
	}
	run, err := svc.SyncConnection(ctx, conn.ID)
	if err != nil || run.AddedCount != 1 {
		t.Fatalf("expected resume sync to re-add 1 txn, got run=%+v err=%v", run, err)
	}

	// Disconnect with revokeProvider=true calls Plaid /item/remove and removes accounts/connection.
	delAccs, revoked, err := svc.DisconnectConnection(ctx, conn.ID, true, true)
	if err != nil || !revoked || delAccs != 1 {
		t.Fatalf("DisconnectConnection delAccs=%d revoked=%v err=%v", delAccs, revoked, err)
	}
	if removedCalls != 1 || removedToken != "access-pause-1" {
		t.Fatalf("expected 1 /item/remove call with access-pause-1, got calls=%d tok=%q", removedCalls, removedToken)
	}
}

func TestSyncAllDueWithIntervalRespectsIntervalAndRetryBackoff(t *testing.T) {
	st, cipher := setupTestEnv(t)
	ctx := t.Context()

	syncCalls := make(map[string]int)
	failToken := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		tok, _ := body["access_token"].(string)

		switch r.URL.Path {
		case "/item/public_token/exchange":
			pub, _ := body["public_token"].(string)
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "access-" + pub, "item_id": "item-" + pub})
		case "/accounts/get":
			syncCalls[tok]++
			if failToken && tok == "access-fail" {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error_type":    "API_ERROR",
					"error_code":    "INTERNAL_SERVER_ERROR",
					"error_message": "temporary upstream failure",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{
						"account_id": "acc-" + tok,
						"name":       "Checking " + tok,
						"type":       "depository",
						"subtype":    "checking",
						"balances":   map[string]any{"current": 100.00, "iso_currency_code": "USD"},
					},
				},
			})
		case "/transactions/sync":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"added":       []any{},
				"modified":    []any{},
				"removed":     []any{},
				"next_cursor": "cur-" + tok,
				"has_more":    false,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	owner := &domain.User{
		ID:           domain.NewID(),
		Username:     "interval-owner",
		PasswordHash: "hash",
		Role:         "owner",
		CreatedAt:    domain.NowUTC(),
	}
	if err := st.CreateUser(ctx, owner); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	pc := plaid.NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	pc.BaseURL = ts.URL
	svc := NewService(st, cipher, simplefin.NewClient(), pc, nil)

	recentConn, _, err := svc.ConnectPlaid(ctx, owner.ID, "recent", "Recent Bank")
	if err != nil {
		t.Fatalf("ConnectPlaid recent: %v", err)
	}
	overdueConn, _, err := svc.ConnectPlaid(ctx, owner.ID, "overdue", "Overdue Bank")
	if err != nil {
		t.Fatalf("ConnectPlaid overdue: %v", err)
	}
	failConn, _, err := svc.ConnectPlaid(ctx, owner.ID, "fail", "Failing Bank")
	if err != nil {
		t.Fatalf("ConnectPlaid fail: %v", err)
	}

	// Reset counters after initial connects and position last_synced_at timestamps.
	syncCalls = make(map[string]int)
	twoHoursAgo := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	fifteenHoursAgo := time.Now().UTC().Add(-15 * time.Hour).Format(time.RFC3339)
	if err := st.UpdateConnectionStatus(ctx, recentConn.ID, "healthy", nil, nil, &twoHoursAgo); err != nil {
		t.Fatalf("UpdateConnectionStatus recent: %v", err)
	}
	if err := st.UpdateConnectionStatus(ctx, overdueConn.ID, "healthy", nil, nil, &fifteenHoursAgo); err != nil {
		t.Fatalf("UpdateConnectionStatus overdue: %v", err)
	}
	if err := st.UpdateConnectionStatus(ctx, failConn.ID, "healthy", nil, nil, &fifteenHoursAgo); err != nil {
		t.Fatalf("UpdateConnectionStatus fail: %v", err)
	}
	failToken = true

	// 12h interval: recent (2h) skipped, overdue (15h) synced, failing (15h) attempted once.
	if err := svc.SyncAllDueWithInterval(ctx, 12*time.Hour); err != nil {
		t.Fatalf("SyncAllDueWithInterval(12h): %v", err)
	}
	if syncCalls["access-recent"] != 0 {
		t.Fatalf("expected recent skipped at 12h interval, got %d calls", syncCalls["access-recent"])
	}
	if syncCalls["access-overdue"] != 1 {
		t.Fatalf("expected overdue synced once at 12h interval, got %d calls", syncCalls["access-overdue"])
	}
	if syncCalls["access-fail"] != 1 {
		t.Fatalf("expected failing attempted once at 12h interval, got %d calls", syncCalls["access-fail"])
	}

	// Immediate second 12h call: failing must be skipped due to retry backoff.
	if err := svc.SyncAllDueWithInterval(ctx, 12*time.Hour); err != nil {
		t.Fatalf("second SyncAllDueWithInterval(12h): %v", err)
	}
	if syncCalls["access-fail"] != 1 {
		t.Fatalf("expected failing skipped by retry backoff, got %d calls", syncCalls["access-fail"])
	}
	if syncCalls["access-recent"] != 0 {
		t.Fatalf("expected recent still skipped at 12h interval, got %d calls", syncCalls["access-recent"])
	}

	// 1h interval: recent (2h ago) is now due and gets synced.
	if err := svc.SyncAllDueWithInterval(ctx, 1*time.Hour); err != nil {
		t.Fatalf("SyncAllDueWithInterval(1h): %v", err)
	}
	if syncCalls["access-recent"] != 1 {
		t.Fatalf("expected recent synced at 1h interval, got %d calls", syncCalls["access-recent"])
	}
}
