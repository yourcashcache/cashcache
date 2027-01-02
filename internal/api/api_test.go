package api

import (
	"bytes"
	"compress/gzip"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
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
	"cashcache/internal/healthcare"
	"cashcache/internal/marketdata"
	"cashcache/internal/mortgage"
	"cashcache/internal/providers"
	"cashcache/internal/providers/plaid"
	"cashcache/internal/providers/rentcast"
	"cashcache/internal/providers/simplefin"
	"cashcache/internal/push"
	"cashcache/internal/store"
	"cashcache/internal/store/sqlite"
	syncsvc "cashcache/internal/sync"
)

func doReq(t *testing.T, client *http.Client, method, url string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Requested-With", "fetch")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("client.Do %s %s: %v", method, url, err)
	}
	return resp
}

func TestEndToEndAPIWorkflow(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(t.Context()); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x11}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	sfinClient := simplefin.NewClient()
	sfinClient.EnableInsecureTestMode()
	syncSvc := syncsvc.NewService(st, cipher, sfinClient, plaid.NewClient("", "", "sandbox", ""), nil)
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, syncSvc, nil, nil, ServerOptions{
		Cipher:             cipher,
		DataDir:            t.TempDir(),
		PlaidWebhookSecret: crypto.RedactedString("whsec-test"),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. Health check (public)
	resp := doReq(t, client, http.MethodGet, ts.URL+"/api/v1/health", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}

	// 2. Setup initial admin user
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d", resp.StatusCode)
	}

	// 3. Create checking account
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                  "Checking",
		"type":                  "depository",
		"subtype":               "checking",
		"current_balance_cents": 300000,
	})
	var acc domain.Account
	if err := json.NewDecoder(resp.Body).Decode(&acc); err != nil {
		t.Fatalf("decode account: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || acc.ID == "" {
		t.Fatalf("create account status=%d id=%q", resp.StatusCode, acc.ID)
	}

	// 4. Update balance snapshot
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts/"+acc.ID+"/balance", map[string]any{
		"balance_cents": 350000,
		"snapshot_date": domain.TodayISO(),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update balance status = %d", resp.StatusCode)
	}

	// 5. Create manual transaction
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions", map[string]any{
		"account_id":   acc.ID,
		"date":         domain.TodayISO(),
		"amount_cents": -4500,
		"display_name": "Grocery Market",
		"type":         "expense",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create transaction status = %d", resp.StatusCode)
	}

	// 6. CSV Import
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("account_id", acc.ID)
	_ = mw.WriteField("date_col", "0")
	_ = mw.WriteField("description_col", "1")
	_ = mw.WriteField("amount_col", "2")
	_ = mw.WriteField("has_header", "true")
	fw, _ := mw.CreateFormFile("file", "import.csv")
	_, _ = fw.Write([]byte("Date,Description,Amount\n" + domain.TodayISO() + ",Coffee Shop,-5.50\n"))
	_ = mw.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/transactions/import/csv", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "fetch")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("csv import request: %v", err)
	}
	var csvRes domain.CSVImportResult
	_ = json.NewDecoder(resp.Body).Decode(&csvRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || csvRes.ImportedRows != 1 {
		t.Fatalf("csv import status=%d res=%+v", resp.StatusCode, csvRes)
	}

	// 7. Create recurring rule & verify projection
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/recurring", map[string]any{
		"account_id":   acc.ID,
		"name":         "Apartment Rent",
		"amount_cents": -150000,
		"type":         "expense",
		"frequency":    "monthly",
		"start_date":   domain.TodayISO(),
		"auto_post":    false,
	})
	var rule domain.RecurringRule
	_ = json.NewDecoder(resp.Body).Decode(&rule)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || rule.ID == "" {
		t.Fatalf("create recurring status=%d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/projections?days=60", nil)
	var proj domain.ProjectionSummary
	_ = json.NewDecoder(resp.Body).Decode(&proj)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(proj.UpcomingEvents) == 0 {
		t.Fatalf("projections status=%d events=%d", resp.StatusCode, len(proj.UpcomingEvents))
	}

	// 8. Post recurring occurrence manually
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/recurring/"+rule.ID+"/post", map[string]string{
		"due_date": domain.TodayISO(),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post recurring status=%d", resp.StatusCode)
	}

	// 9. Dashboard reflects updated balance (3500 - 1500 = 2000)
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/dashboard", nil)
	var dash domain.DashboardSummary
	_ = json.NewDecoder(resp.Body).Decode(&dash)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard status = %d", resp.StatusCode)
	}
	if dash.NetWorthCents != 200000 {
		t.Fatalf("expected net worth 200000 after posting rent, got %d", dash.NetWorthCents)
	}

	// 9a. Create recurring rule from source transaction with link_similar_transactions & unlink
	nowUTC := time.Now().UTC()
	firstOfMonth := time.Date(nowUTC.Year(), nowUTC.Month(), 1, 0, 0, 0, 0, time.UTC)
	dPrev := firstOfMonth.AddDate(0, -1, 0).Format("2006-01-02")
	dCurr := firstOfMonth.Format("2006-01-02")
	dNext := firstOfMonth.AddDate(0, 1, 0).Format("2006-01-02")

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                  "Test Mortgage",
		"type":                  "loan",
		"subtype":               "mortgage",
		"current_balance_cents": 20000000,
	})
	var mortAcc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&mortAcc)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create mortgage account status=%d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions", map[string]any{
		"account_id":   mortAcc.ID,
		"date":         dPrev,
		"amount_cents": -304950,
		"display_name": "Payment",
		"type":         "transfer",
		"status":       "posted",
	})
	var mortTxn1 domain.Transaction
	_ = json.NewDecoder(resp.Body).Decode(&mortTxn1)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions", map[string]any{
		"account_id":   mortAcc.ID,
		"date":         dCurr,
		"amount_cents": -307297,
		"display_name": "Payment",
		"type":         "expense",
		"status":       "posted",
	})
	var mortTxn2 domain.Transaction
	_ = json.NewDecoder(resp.Body).Decode(&mortTxn2)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/recurring", map[string]any{
		"account_id":                mortAcc.ID,
		"name":                      "Test Mortgage Payment",
		"match_merchant_pattern":    "Payment",
		"amount_cents":              -307297,
		"type":                      "expense",
		"frequency":                 "monthly",
		"start_date":                dNext,
		"source_transaction_id":     mortTxn2.ID,
		"link_similar_transactions": true,
	})
	var mortRule domain.RecurringRule
	_ = json.NewDecoder(resp.Body).Decode(&mortRule)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || mortRule.ID == "" {
		t.Fatalf("create recurring from txn status=%d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/transactions?account_id="+mortAcc.ID, nil)
	var mortTxnsRes struct {
		Transactions []domain.Transaction `json:"transactions"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&mortTxnsRes)
	resp.Body.Close()
	if len(mortTxnsRes.Transactions) != 2 {
		t.Fatalf("expected 2 mortgage txns, got %d", len(mortTxnsRes.Transactions))
	}
	for _, mt := range mortTxnsRes.Transactions {
		if mt.RecurringRuleID == nil || *mt.RecurringRuleID != mortRule.ID {
			t.Fatalf("expected txn %s linked to rule %s, got %+v", mt.ID, mortRule.ID, mt.RecurringRuleID)
		}
	}

	// Unlink one transaction via PATCH clear_recurring_rule
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/transactions/"+mortTxn1.ID, map[string]any{
		"clear_recurring_rule": true,
	})
	var unlinked domain.Transaction
	_ = json.NewDecoder(resp.Body).Decode(&unlinked)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || unlinked.RecurringRuleID != nil {
		t.Fatalf("unlink recurring status=%d rule_id=%v", resp.StatusCode, unlinked.RecurringRuleID)
	}

	// Cleanup mortgage account so downstream net-worth assertions remain unchanged
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/accounts/"+mortAcc.ID, nil)
	resp.Body.Close()

	// 9b. Connections list & SimpleFIN mock connect
	var sfinSrv *httptest.Server
	sfinSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/claim" {
			_, _ = w.Write([]byte(strings.Replace(sfinSrv.URL, "http://", "http://u:p@", 1) + "/sfin"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"accounts": []map[string]any{
				{"id": "sfin-a1", "name": "Bridge Savings", "currency": "USD", "balance": "100.00", "transactions": []any{}},
			},
		})
	}))
	defer sfinSrv.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/connections/simplefin", map[string]string{
		"setup_token": base64.StdEncoding.EncodeToString([]byte(sfinSrv.URL + "/claim")),
		"label":       "Demo SimpleFIN",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("connect simplefin status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/connections", nil)
	var connsRes struct {
		Connections     []domain.ProviderConnection `json:"connections"`
		PlaidConfigured bool                        `json:"plaid_configured"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&connsRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(connsRes.Connections) != 1 || connsRes.PlaidConfigured {
		t.Fatalf("connections status=%d res=%+v", resp.StatusCode, connsRes)
	}

	// 9c. Phase 3: Budgets, Splits, Tags, Rules & Recurring Suggestions
	groups, _ := st.ListGroupsWithCategories(t.Context())
	grocCatID := groups[1].Categories[2].ID
	houseCatID := groups[1].Categories[0].ID
	curMonth := domain.TodayISO()[:7]

	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/budgets/"+grocCatID+"/"+curMonth, map[string]any{
		"budgeted_cents": 50000,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upsert budget status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/tags", map[string]string{
		"name":  "reimbursable",
		"color": "#f59e0b",
	})
	var tag domain.Tag
	_ = json.NewDecoder(resp.Body).Decode(&tag)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || tag.ID == "" {
		t.Fatalf("create tag status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions", map[string]any{
		"account_id":   acc.ID,
		"date":         domain.TodayISO(),
		"amount_cents": -10000,
		"display_name": "Bulk Store",
		"type":         "expense",
	})
	var splitTxn domain.Transaction
	_ = json.NewDecoder(resp.Body).Decode(&splitTxn)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create split parent status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/transactions/"+splitTxn.ID+"/splits", map[string]any{
		"splits": []map[string]any{
			{"category_id": grocCatID, "amount_cents": -7000},
			{"category_id": houseCatID, "amount_cents": -3000},
		},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("replace splits status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/transactions/"+splitTxn.ID+"/tags", map[string]any{
		"tag_ids": []string{tag.ID},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("attach tag status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/budgets?month="+curMonth, nil)
	var bSum domain.MonthlyBudgetSummary
	_ = json.NewDecoder(resp.Body).Decode(&bSum)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || bSum.TotalSpentCents != 10550 {
		t.Fatalf("budgets status=%d totalSpent=%d want 10550", resp.StatusCode, bSum.TotalSpentCents)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/rules", map[string]any{
		"name":     "Coffee Rule",
		"priority": 10,
		"conditions": map[string]any{
			"match_mode": "all",
			"criteria":   []map[string]string{{"field": "description", "op": "contains", "value": "coffee"}},
		},
		"actions": map[string]any{
			"set_category_id": grocCatID,
			"add_tag_ids":     []string{tag.ID},
		},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create rule status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/rules/apply", map[string]any{
		"dry_run": true,
	})
	var applyRes domain.RuleApplyResult
	_ = json.NewDecoder(resp.Body).Decode(&applyRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || applyRes.MatchedCount == 0 {
		t.Fatalf("rules dry run status=%d res=%+v", resp.StatusCode, applyRes)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/recurring/suggestions", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recurring suggestions status = %d", resp.StatusCode)
	}

	// 9d. Phase 4: Investments Portfolio & Net Worth History
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                  "Vanguard Brokerage",
		"type":                  "investment",
		"subtype":               "brokerage",
		"current_balance_cents": 1500000,
	})
	var invAcc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&invAcc)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create inv account status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id":         invAcc.ID,
		"ticker":             "VOO",
		"security_name":      "Vanguard S&P 500 ETF",
		"security_type":      "etf",
		"asset_class":        "us_equity",
		"quantity_micros":    30000000,
		"market_value_cents": 1500000,
		"cost_basis_cents":   1200000,
	})
	var holding domain.HoldingView
	_ = json.NewDecoder(resp.Body).Decode(&holding)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || holding.SecurityID == "" {
		t.Fatalf("create holding status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/investments/securities/"+holding.SecurityID, map[string]string{
		"asset_class": "us_equity",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update security status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/transactions", map[string]any{
		"account_id":   invAcc.ID,
		"security_id":  holding.SecurityID,
		"date":         domain.TodayISO(),
		"subtype":      "dividend",
		"amount_cents": 18500,
		"description":  "VOO Dividend",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create inv txn status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	var portfolio domain.PortfolioSummary
	_ = json.NewDecoder(resp.Body).Decode(&portfolio)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || portfolio.TotalHoldingsValueCents != 1500000 || portfolio.TotalUnrealizedGainCents != 300000 {
		t.Fatalf("portfolio status=%d res=%+v", resp.StatusCode, portfolio)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/net-worth/backfill", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("net-worth backfill status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/net-worth?range=3M", nil)
	var nw domain.NetWorthHistory
	_ = json.NewDecoder(resp.Body).Decode(&nw)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(nw.Series) < 90 {
		t.Fatalf("net-worth history status=%d points=%d", resp.StatusCode, len(nw.Series))
	}

	// 9e2. Bulk update, status/sort filters, OFX/QFX import, and cash-flow reports
	var ofxBuf bytes.Buffer
	ofxMW := multipart.NewWriter(&ofxBuf)
	_ = ofxMW.WriteField("account_id", acc.ID)
	_ = ofxMW.WriteField("update_balance", "true")
	ofxPart, _ := ofxMW.CreateFormFile("file", "ally.qfx")
	_, _ = ofxPart.Write([]byte(`<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>USD<BANKTRANLIST>` +
		`<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20261220<TRNAMT>-45.00<FITID>T-API-1<NAME>Ally Grocery</STMTTRN>` +
		`<STMTTRN><TRNTYPE>INT<DTPOSTED>20261221<TRNAMT>12.50<FITID>T-API-2<NAME>Interest Paid</STMTTRN>` +
		`</BANKTRANLIST><LEDGERBAL><BALAMT>5123.45<DTASOF>20261227</LEDGERBAL></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`))
	_ = ofxMW.Close()
	ofxReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/transactions/import/ofx", &ofxBuf)
	ofxReq.Header.Set("Content-Type", ofxMW.FormDataContentType())
	ofxReq.Header.Set("X-Requested-With", "fetch")
	ofxResp, err := client.Do(ofxReq)
	if err != nil {
		t.Fatalf("import ofx: %v", err)
	}
	var ofxRes1 domain.OFXImportResult
	_ = json.NewDecoder(ofxResp.Body).Decode(&ofxRes1)
	ofxResp.Body.Close()
	if ofxResp.StatusCode != http.StatusOK || ofxRes1.ImportedRows != 2 || !ofxRes1.BalanceUpdated || ofxRes1.LedgerBalanceCents == nil || *ofxRes1.LedgerBalanceCents != 512345 {
		t.Fatalf("unexpected OFX import 1: status=%d res=%+v", ofxResp.StatusCode, ofxRes1)
	}
	// Re-upload same OFX -> all skipped by FITID
	var ofxBuf2 bytes.Buffer
	ofxMW2 := multipart.NewWriter(&ofxBuf2)
	_ = ofxMW2.WriteField("account_id", acc.ID)
	ofxPart2, _ := ofxMW2.CreateFormFile("file", "ally.qfx")
	_, _ = ofxPart2.Write([]byte(`<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>USD<BANKTRANLIST>` +
		`<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20261220<TRNAMT>-45.00<FITID>T-API-1<NAME>Ally Grocery</STMTTRN>` +
		`<STMTTRN><TRNTYPE>INT<DTPOSTED>20261221<TRNAMT>12.50<FITID>T-API-2<NAME>Interest Paid</STMTTRN>` +
		`</BANKTRANLIST><LEDGERBAL><BALAMT>5123.45<DTASOF>20261227</LEDGERBAL></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`))
	_ = ofxMW2.Close()
	ofxReq2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/transactions/import/ofx", &ofxBuf2)
	ofxReq2.Header.Set("Content-Type", ofxMW2.FormDataContentType())
	ofxReq2.Header.Set("X-Requested-With", "fetch")
	ofxResp2, _ := client.Do(ofxReq2)
	var ofxRes2 domain.OFXImportResult
	_ = json.NewDecoder(ofxResp2.Body).Decode(&ofxRes2)
	ofxResp2.Body.Close()
	if ofxResp2.StatusCode != http.StatusOK || ofxRes2.ImportedRows != 0 || ofxRes2.SkippedRows != 2 {
		t.Fatalf("expected OFX dedup skip=2, got status=%d res=%+v", ofxResp2.StatusCode, ofxRes2)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/transactions?status=posted&sort=amount_asc", nil)
	var listRes struct {
		Transactions []domain.Transaction `json:"transactions"`
		Total        int                  `json:"total"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(listRes.Transactions) == 0 {
		t.Fatalf("filtered list status=%d count=%d", resp.StatusCode, len(listRes.Transactions))
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions/bulk", map[string]any{
		"ids":                     []string{listRes.Transactions[0].ID},
		"is_excluded_from_budget": false,
	})
	var bulkRes struct {
		Updated int `json:"updated"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&bulkRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || bulkRes.Updated != 1 {
		t.Fatalf("bulk update status=%d updated=%d", resp.StatusCode, bulkRes.Updated)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/cashflow?months=6", nil)
	var cf domain.CashFlowReport
	_ = json.NewDecoder(resp.Body).Decode(&cf)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(cf.MonthlySeries) != 6 {
		t.Fatalf("cashflow report status=%d series=%d", resp.StatusCode, len(cf.MonthlySeries))
	}

	// 9e. Phase 5: Password change, TOTP 2FA, household user, backups, export & Plaid webhook
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/password", map[string]string{
		"current_password": "securepassword123",
		"new_password":     "newsecurepassword456",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change password status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/totp/setup", nil)
	var totpSetup struct {
		Secret string `json:"secret"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&totpSetup)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || totpSetup.Secret == "" {
		t.Fatalf("totp setup status=%d", resp.StatusCode)
	}
	code, _ := auth.ComputeTOTP(totpSetup.Secret, uint64(time.Now().UTC().Unix()/30))
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/totp/enable", map[string]string{
		"password": "newsecurepassword456",
		"code":     code,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("totp enable status = %d", resp.StatusCode)
	}

	// Create household member
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/users", map[string]string{
		"username": "partner",
		"password": "partnerpassword123",
		"role":     "member",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create household user status = %d", resp.StatusCode)
	}

	// Verify per-user wrapped DEKs, envelope-encrypted TOTP secret, and no DEK leak in /api/v1/users JSON.
	adamUser, err := st.GetUserByUsername(t.Context(), "adam")
	if err != nil {
		t.Fatalf("GetUserByUsername adam: %v", err)
	}
	partnerUser, err := st.GetUserByUsername(t.Context(), "partner")
	if err != nil {
		t.Fatalf("GetUserByUsername partner: %v", err)
	}
	if adamUser.EncryptedDEK == nil || *adamUser.EncryptedDEK == "" {
		t.Fatal("expected adam to have wrapped DEK")
	}
	if partnerUser.EncryptedDEK == nil || *partnerUser.EncryptedDEK == "" {
		t.Fatal("expected partner to have wrapped DEK")
	}
	if *adamUser.EncryptedDEK == *partnerUser.EncryptedDEK {
		t.Fatal("expected distinct wrapped DEKs for adam and partner")
	}
	if adamUser.TOTPSecretEncrypted == nil || !strings.HasPrefix(*adamUser.TOTPSecretEncrypted, crypto.EnvelopePrefix) {
		t.Fatalf("expected adam TOTP secret to use env1: envelope encryption, got %v", adamUser.TOTPSecretEncrypted)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/users", nil)
	usersRaw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list users status = %d", resp.StatusCode)
	}
	if strings.Contains(string(usersRaw), "encrypted_dek") || strings.Contains(string(usersRaw), "dek_version") {
		t.Fatalf("DEK metadata leaked in /api/v1/users response: %s", string(usersRaw))
	}

	// SQLite online backup & download
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/system/backups", nil)
	var bInfo domain.BackupInfo
	_ = json.NewDecoder(resp.Body).Decode(&bInfo)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || bInfo.Name == "" || bInfo.SizeBytes == 0 {
		t.Fatalf("create backup status=%d info=%+v", resp.StatusCode, bInfo)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/system/backups/"+bInfo.Name+"/download", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download backup status = %d", resp.StatusCode)
	}

	// Exports
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/export/json", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export json status = %d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/export/transactions.csv", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export csv status = %d", resp.StatusCode)
	}

	// Plaid webhook secret verification
	badWH, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/webhooks/plaid", bytes.NewReader([]byte(`{"webhook_type":"TRANSACTIONS"}`)))
	resp, _ = client.Do(badWH)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad webhook secret, got %d", resp.StatusCode)
	}
	// Query-string secret must be rejected to avoid log leakage.
	qsWH, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/webhooks/plaid?secret=whsec-test", bytes.NewReader([]byte(`{"webhook_type":"TRANSACTIONS"}`)))
	resp, _ = client.Do(qsWH)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on query-string webhook secret, got %d", resp.StatusCode)
	}
	goodWH, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/webhooks/plaid", bytes.NewReader([]byte(`{"webhook_type":"TRANSACTIONS"}`)))
	goodWH.Header.Set("X-Webhook-Secret", "whsec-test")
	resp, _ = client.Do(goodWH)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid webhook, got %d", resp.StatusCode)
	}

	// Logout then verify TOTP challenge + replay protection on login
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/logout", nil)
	resp.Body.Close()
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "adam",
		"password": "newsecurepassword456",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 totp_required, got %d", resp.StatusCode)
	}
	// Replaying the exact step already consumed during enable must fail.
	code, _ = auth.ComputeTOTP(totpSetup.Secret, uint64(time.Now().UTC().Unix()/30))
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username":  "adam",
		"password":  "newsecurepassword456",
		"totp_code": code,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected replayed TOTP code to return 401, got %d", resp.StatusCode)
	}
	// Next step (+1 within ±1 skew window) succeeds.
	nextCode, _ := auth.ComputeTOTP(totpSetup.Secret, uint64(time.Now().UTC().Unix()/30)+1)
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username":  "adam",
		"password":  "newsecurepassword456",
		"totp_code": nextCode,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login with TOTP failed: status = %d", resp.StatusCode)
	}

	// 10. Logout
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/logout", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout status = %d", resp.StatusCode)
	}
}

func TestDeleteConnectionWithData(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "disconnect.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x22}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	sfinClient := simplefin.NewClient()
	sfinClient.EnableInsecureTestMode()
	syncSvc := syncsvc.NewService(st, cipher, sfinClient, plaid.NewClient("", "", "sandbox", ""), nil)
	srv := NewServer(st, authSvc, syncSvc, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d", resp.StatusCode)
	}
	owner, err := st.GetUserByUsername(ctx, "adam")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}

	// Seed two connections and an unrelated surviving manual account.
	connKeep := &domain.ProviderConnection{
		OwnerUserID:          &owner.ID,
		Provider:             "simplefin",
		InstitutionName:      "Keep Bank",
		EncryptedCredentials: "dummy-keep",
		Status:               "healthy",
	}
	if err := st.CreateConnection(ctx, connKeep); err != nil {
		t.Fatalf("CreateConnection keep: %v", err)
	}
	connDelete := &domain.ProviderConnection{
		OwnerUserID:          &owner.ID,
		Provider:             "plaid",
		InstitutionName:      "Delete Bank",
		EncryptedCredentials: "dummy-delete",
		Status:               "healthy",
	}
	if err := st.CreateConnection(ctx, connDelete); err != nil {
		t.Fatalf("CreateConnection delete: %v", err)
	}
	if err := st.CreateSyncRun(ctx, &domain.SyncRun{ConnectionID: connDelete.ID, Status: "success"}); err != nil {
		t.Fatalf("CreateSyncRun: %v", err)
	}

	accKeepID, _, err := st.UpsertSyncedAccount(ctx, connKeep.ID, providers.ProviderAccount{
		ExternalID:          "keep-chk-1",
		Name:                "Keep Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 100000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount keep: %v", err)
	}
	accDelCheckID, _, err := st.UpsertSyncedAccount(ctx, connDelete.ID, providers.ProviderAccount{
		ExternalID:          "del-chk-1",
		Name:                "Delete Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 200000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount del check: %v", err)
	}
	accDelBrokerID, _, err := st.UpsertSyncedAccount(ctx, connDelete.ID, providers.ProviderAccount{
		ExternalID:          "del-brk-1",
		Name:                "Delete Brokerage",
		Type:                "investment",
		Subtype:             "brokerage",
		Currency:            "USD",
		CurrentBalanceCents: 500000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount del broker: %v", err)
	}
	accSurvive := &domain.Account{
		Name:                "Manual Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 300000,
		IncludeInNetWorth:   true,
		IncludeInBudget:     true,
	}
	if err := st.CreateAccount(ctx, accSurvive); err != nil {
		t.Fatalf("CreateAccount survive: %v", err)
	}

	today := domain.TodayISO()
	_, txnKeepID, err := st.UpsertSyncedTransaction(ctx, accKeepID, providers.ProviderTransaction{
		ExternalID:          "t-keep-1",
		Date:                today,
		AmountCents:         -2500,
		Currency:            "USD",
		OriginalDescription: "Keep Coffee",
	})
	if err != nil {
		t.Fatalf("UpsertSyncedTransaction keep: %v", err)
	}
	_, txnDelTransferID, err := st.UpsertSyncedTransaction(ctx, accDelCheckID, providers.ProviderTransaction{
		ExternalID:          "t-del-xfer",
		Date:                today,
		AmountCents:         -50000,
		Currency:            "USD",
		OriginalDescription: "Transfer Out",
	})
	if err != nil {
		t.Fatalf("UpsertSyncedTransaction del transfer: %v", err)
	}
	_, txnSurviveTransferID, err := st.UpsertSyncedTransaction(ctx, accSurvive.ID, providers.ProviderTransaction{
		ExternalID:          "t-surv-xfer",
		Date:                today,
		AmountCents:         50000,
		Currency:            "USD",
		OriginalDescription: "Transfer In",
	})
	if err != nil {
		t.Fatalf("UpsertSyncedTransaction survive transfer: %v", err)
	}
	pairs, err := st.LinkTransfers(ctx)
	if err != nil || pairs != 1 {
		t.Fatalf("LinkTransfers pairs=%d err=%v", pairs, err)
	}
	txnSurviveCheck, err := st.GetTransaction(ctx, txnSurviveTransferID)
	if err != nil {
		t.Fatalf("GetTransaction survive before delete: %v", err)
	}
	if txnSurviveCheck.TransferPairID == nil || *txnSurviveCheck.TransferPairID != txnDelTransferID {
		t.Fatalf("expected transfer pair to link to %q, got %v", txnDelTransferID, txnSurviveCheck.TransferPairID)
	}

	if _, err := st.RecordBalanceSnapshot(ctx, accDelCheckID, "2026-01-01", 180000, "sync"); err != nil {
		t.Fatalf("RecordBalanceSnapshot del: %v", err)
	}
	if _, err := st.RecordBalanceSnapshot(ctx, accSurvive.ID, "2026-01-01", 250000, "manual"); err != nil {
		t.Fatalf("RecordBalanceSnapshot survive: %v", err)
	}

	ticker := "VTI"
	if _, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        accDelBrokerID,
		Ticker:           &ticker,
		SecurityName:     "Vanguard Total Stock Market ETF",
		SecurityType:     "etf",
		AssetClass:       "us_equity",
		SnapshotDate:     today,
		QuantityMicros:   10_000_000,
		PriceMicros:      250_000_000,
		MarketValueCents: 250000,
	}); err != nil {
		t.Fatalf("CreateManualHolding: %v", err)
	}

	rule := &domain.RecurringRule{
		AccountID:     accDelCheckID,
		Name:          "Rent",
		AmountCents:   -150000,
		Type:          "expense",
		Frequency:     "monthly",
		IntervalCount: 1,
		StartDate:     today,
		NextDueDate:   today,
		IsActive:      true,
	}
	if err := st.CreateRecurringRule(ctx, rule); err != nil {
		t.Fatalf("CreateRecurringRule: %v", err)
	}

	// 1. Default disconnect keeps linked account and transactions.
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/connections/"+connKeep.ID, nil)
	var keepRes struct {
		OK              bool `json:"ok"`
		DeletedData     bool `json:"deleted_data"`
		DeletedAccounts int  `json:"deleted_accounts"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&keepRes); err != nil {
		t.Fatalf("decode keep delete response: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !keepRes.OK || keepRes.DeletedData || keepRes.DeletedAccounts != 0 {
		t.Fatalf("unexpected keep delete response: status=%d body=%+v", resp.StatusCode, keepRes)
	}
	if _, err := st.GetConnection(ctx, connKeep.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected connKeep deleted, err=%v", err)
	}
	keptAcc, err := st.GetAccount(ctx, accKeepID)
	if err != nil {
		t.Fatalf("expected kept account to survive: %v", err)
	}
	if keptAcc.ConnectionID != nil {
		t.Fatalf("expected kept account connection_id nil, got %v", *keptAcc.ConnectionID)
	}
	if _, err := st.GetTransaction(ctx, txnKeepID); err != nil {
		t.Fatalf("expected kept transaction to survive: %v", err)
	}

	// 2. Disconnect with delete_data=true removes connection, linked accounts, and all history.
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/connections/"+connDelete.ID+"?delete_data=true", nil)
	var delRes struct {
		OK              bool `json:"ok"`
		DeletedData     bool `json:"deleted_data"`
		DeletedAccounts int  `json:"deleted_accounts"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&delRes); err != nil {
		t.Fatalf("decode delete_data response: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !delRes.OK || !delRes.DeletedData || delRes.DeletedAccounts != 2 {
		t.Fatalf("unexpected delete_data response: status=%d body=%+v", resp.StatusCode, delRes)
	}

	if _, err := st.GetConnection(ctx, connDelete.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected connDelete deleted, err=%v", err)
	}
	if _, err := st.GetAccount(ctx, accDelCheckID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected accDelCheck deleted, err=%v", err)
	}
	if _, err := st.GetAccount(ctx, accDelBrokerID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected accDelBroker deleted, err=%v", err)
	}
	if _, err := st.GetTransaction(ctx, txnDelTransferID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected txnDelTransfer deleted, err=%v", err)
	}

	snaps, err := st.ListAllBalanceSnapshots(ctx)
	if err != nil {
		t.Fatalf("ListAllBalanceSnapshots: %v", err)
	}
	for _, snap := range snaps {
		if snap.AccountID == accDelCheckID || snap.AccountID == accDelBrokerID {
			t.Fatalf("found surviving balance snapshot for deleted account: %+v", snap)
		}
	}
	holdings, err := st.ListLatestHoldings(ctx)
	if err != nil {
		t.Fatalf("ListLatestHoldings: %v", err)
	}
	if len(holdings) != 0 {
		t.Fatalf("expected 0 holdings after delete_data, got %d", len(holdings))
	}
	rules, err := st.ListRecurringRules(ctx)
	if err != nil {
		t.Fatalf("ListRecurringRules: %v", err)
	}
	if len(rules) != 0 {
		t.Fatalf("expected 0 recurring rules after delete_data, got %d", len(rules))
	}
	runs, err := st.ListSyncRuns(ctx, connDelete.ID, 10)
	if err != nil {
		t.Fatalf("ListSyncRuns: %v", err)
	}
	if len(runs) != 0 {
		t.Fatalf("expected 0 sync runs after delete_data, got %d", len(runs))
	}

	// Surviving account and transaction remain intact with cleared transfer_pair_id.
	if _, err := st.GetAccount(ctx, accSurvive.ID); err != nil {
		t.Fatalf("expected accSurvive intact: %v", err)
	}
	surviveTxnAfter, err := st.GetTransaction(ctx, txnSurviveTransferID)
	if err != nil {
		t.Fatalf("expected txnSurviveTransfer intact: %v", err)
	}
	if surviveTxnAfter.TransferPairID != nil {
		t.Fatalf("expected surviving transfer_pair_id cleared to nil, got %q", *surviveTxnAfter.TransferPairID)
	}

	// 3. Non-existent connection returns 404.
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/connections/nonexistent?delete_data=true", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for nonexistent connection, got %d", resp.StatusCode)
	}
}

func TestAutoCategorizeTransactionsEndpoint(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "autocat.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x33}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d", resp.StatusCode)
	}

	acc := &domain.Account{
		Name:                "Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 200000,
		IncludeInNetWorth:   true,
		IncludeInBudget:     true,
	}
	if err := st.CreateAccount(ctx, acc); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	groups, err := st.ListGroupsWithCategories(ctx)
	if err != nil {
		t.Fatalf("ListGroupsWithCategories: %v", err)
	}
	catByName := map[string]string{}
	for _, g := range groups {
		for _, c := range g.Categories {
			catByName[c.Name] = c.ID
		}
	}
	groceriesID := catByName["Groceries"]
	shoppingID := catByName["Shopping"]

	// User rule targeting a SimpleFIN-style txn with no merchant_name
	rule := &domain.Rule{
		Name:      "Custom Vendor",
		Priority:  10,
		IsEnabled: true,
		Conditions: domain.RuleConditions{
			MatchMode: "all",
			Criteria:  []domain.RuleCondition{{Field: "merchant", Op: "contains", Value: "custom rule vendor"}},
		},
		Actions: domain.RuleActions{SetCategoryID: &shoppingID},
	}
	if err := st.CreateRule(ctx, rule); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	today := domain.TodayISO()
	// Previously user-categorized transaction to seed merchant history
	userMod := domain.NowUTC()
	if err := st.CreateTransaction(ctx, &domain.Transaction{
		AccountID:           acc.ID,
		Date:                today,
		AmountCents:         -2500,
		Currency:            "USD",
		OriginalDescription: "MYSTERY SHOP #10",
		DisplayName:         "Mystery Shop",
		CategoryID:          &groceriesID,
		Status:              "posted",
		Type:                "expense",
		UserModifiedAt:      &userMod,
	}); err != nil {
		t.Fatalf("seed history txn: %v", err)
	}

	// Uncategorized unmodified transactions
	_, txnRuleID, _ := st.UpsertSyncedTransaction(ctx, acc.ID, providers.ProviderTransaction{
		ExternalID:          "ac-rule",
		Date:                today,
		AmountCents:         -3000,
		Currency:            "USD",
		OriginalDescription: "CUSTOM RULE VENDOR #1",
	})
	_, txnHistID, _ := st.UpsertSyncedTransaction(ctx, acc.ID, providers.ProviderTransaction{
		ExternalID:          "ac-hist",
		Date:                today,
		AmountCents:         -2700,
		Currency:            "USD",
		OriginalDescription: "MYSTERY SHOP #22",
	})
	_, txnHeurUtilID, _ := st.UpsertSyncedTransaction(ctx, acc.ID, providers.ProviderTransaction{
		ExternalID:          "ac-util",
		Date:                today,
		AmountCents:         -11000,
		Currency:            "USD",
		OriginalDescription: "City Electric Utility",
	})
	_, txnHeurCCID, _ := st.UpsertSyncedTransaction(ctx, acc.ID, providers.ProviderTransaction{
		ExternalID:          "ac-cc",
		Date:                today,
		AmountCents:         -50000,
		Currency:            "USD",
		OriginalDescription: "CHASE CARD AUTOPAY",
	})
	// User-modified transaction left uncategorized -> MUST NOT be modified
	_, txnLockedID, _ := st.UpsertSyncedTransaction(ctx, acc.ID, providers.ProviderTransaction{
		ExternalID:          "ac-locked",
		Date:                today,
		AmountCents:         -4000,
		Currency:            "USD",
		OriginalDescription: "Comcast Xfinity",
	})
	lockedTxn, _ := st.GetTransaction(ctx, txnLockedID)
	if err := st.UpdateTransaction(ctx, lockedTxn); err != nil {
		t.Fatalf("lock txn with user_modified_at: %v", err)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions/auto-categorize", nil)
	var res struct {
		Scanned     int `json:"scanned"`
		Categorized int `json:"categorized"`
		ByRules     int `json:"by_rules"`
		ByHistory   int `json:"by_history"`
		ByHeuristic int `json:"by_heuristic"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode auto-categorize response: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("auto-categorize status = %d", resp.StatusCode)
	}
	if res.Scanned != 4 || res.Categorized != 4 || res.ByRules != 1 || res.ByHistory != 1 || res.ByHeuristic != 2 {
		t.Fatalf("unexpected auto-categorize counts: %+v", res)
	}

	tRule, _ := st.GetTransaction(ctx, txnRuleID)
	if tRule.CategoryID == nil || *tRule.CategoryID != shoppingID {
		t.Fatalf("expected rule txn -> Shopping, got %+v", tRule.CategoryID)
	}
	tHist, _ := st.GetTransaction(ctx, txnHistID)
	if tHist.CategoryID == nil || *tHist.CategoryID != groceriesID {
		t.Fatalf("expected history txn -> Groceries, got %+v", tHist.CategoryID)
	}
	tUtil, _ := st.GetTransaction(ctx, txnHeurUtilID)
	if tUtil.CategoryName == nil || *tUtil.CategoryName != "Utilities" {
		t.Fatalf("expected util txn -> Utilities, got %v", tUtil.CategoryName)
	}
	tCC, _ := st.GetTransaction(ctx, txnHeurCCID)
	if tCC.CategoryName == nil || *tCC.CategoryName != "Credit Card Payment" || tCC.Type != "transfer" {
		t.Fatalf("expected cc txn -> Credit Card Payment (transfer), got cat=%v type=%s", tCC.CategoryName, tCC.Type)
	}
	tLocked, _ := st.GetTransaction(ctx, txnLockedID)
	if tLocked.CategoryID != nil {
		t.Fatalf("expected user-modified txn to remain uncategorized, got %v", *tLocked.CategoryID)
	}
}

func TestConnectionPausePurgeAndRevokeEndpoints(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "connctl.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	removedCalls := 0
	tsPlaid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/item/public_token/exchange":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "access-api-1", "item_id": "item-api-1"})
		case "/accounts/get":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{
						"account_id": "api-chk",
						"name":       "API Checking",
						"type":       "depository",
						"subtype":    "checking",
						"balances":   map[string]any{"current": 500.00, "iso_currency_code": "USD"},
					},
				},
			})
		case "/transactions/sync":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"added": []map[string]any{
					{
						"account_id":     "api-chk",
						"transaction_id": "atx-1",
						"amount":         12.34,
						"date":           domain.TodayISO(),
						"name":           "Snack",
						"pending":        false,
					},
				},
				"modified":    []any{},
				"removed":     []any{},
				"next_cursor": "cur-api-1",
				"has_more":    false,
			})
		case "/item/remove":
			removedCalls++
			_ = json.NewEncoder(w).Encode(map[string]string{"request_id": "req-api-rm"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer tsPlaid.Close()

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x55}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	pc := plaid.NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	pc.BaseURL = tsPlaid.URL
	syncSvc := syncsvc.NewService(st, cipher, simplefin.NewClient(), pc, nil)
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, syncSvc, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Connect Plaid via API
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/connections/plaid/exchange", map[string]string{
		"public_token":     "pub-api-1",
		"institution_name": "Mock Plaid",
	})
	var exRes struct {
		Connection domain.ProviderConnection `json:"connection"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&exRes); err != nil {
		t.Fatalf("decode exchange: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || !exRes.Connection.SyncEnabled || exRes.Connection.AccountCount != 1 {
		t.Fatalf("unexpected exchange response: status=%d conn=%+v", resp.StatusCode, exRes.Connection)
	}
	connID := exRes.Connection.ID

	// Pause + delete_data via PATCH
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/connections/"+connID, map[string]any{
		"sync_enabled": false,
		"delete_data":  true,
	})
	var patchRes struct {
		Connection      domain.ProviderConnection `json:"connection"`
		DeletedAccounts int                       `json:"deleted_accounts"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&patchRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || patchRes.Connection.SyncEnabled || patchRes.DeletedAccounts != 1 || patchRes.Connection.AccountCount != 0 {
		t.Fatalf("unexpected pause+purge response: status=%d body=%+v", resp.StatusCode, patchRes)
	}

	// Sync while paused returns 409 Conflict
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/connections/"+connID+"/sync", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 syncing paused connection, got %d", resp.StatusCode)
	}

	// Resume + sync_now via PATCH
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/connections/"+connID, map[string]any{
		"sync_enabled": true,
		"sync_now":     true,
	})
	var resumeRes struct {
		Connection domain.ProviderConnection `json:"connection"`
		SyncRun    *domain.SyncRun           `json:"sync_run"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&resumeRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !resumeRes.Connection.SyncEnabled || resumeRes.Connection.AccountCount != 1 || resumeRes.SyncRun == nil || resumeRes.SyncRun.AddedCount != 1 {
		t.Fatalf("unexpected resume response: status=%d body=%+v", resp.StatusCode, resumeRes)
	}

	// Purge data explicitly while keeping connection
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/connections/"+connID+"/purge-data", nil)
	var purgeRes struct {
		OK              bool `json:"ok"`
		DeletedAccounts int  `json:"deleted_accounts"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&purgeRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !purgeRes.OK || purgeRes.DeletedAccounts != 1 {
		t.Fatalf("unexpected purge response: status=%d body=%+v", resp.StatusCode, purgeRes)
	}

	// Disconnect with delete_data=true&revoke_provider=true
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/connections/"+connID+"?delete_data=true&revoke_provider=true", nil)
	var delRes struct {
		OK              bool `json:"ok"`
		DeletedData     bool `json:"deleted_data"`
		ProviderRevoked bool `json:"provider_revoked"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&delRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !delRes.OK || !delRes.DeletedData || !delRes.ProviderRevoked || removedCalls != 1 {
		t.Fatalf("unexpected disconnect+revoke response: status=%d body=%+v removedCalls=%d", resp.StatusCode, delRes, removedCalls)
	}
}

func TestRealEstateValuationAndPartialOwnership(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "realestate.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	priceUSD := 700000.0
	tsRC := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/avm/value" || r.Header.Get("X-Api-Key") != "rc-test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"price":          priceUSD,
			"priceRangeLow":  priceUSD - 30000,
			"priceRangeHigh": priceUSD + 30000,
		})
	}))
	defer tsRC.Close()

	rc := rentcast.NewClient(crypto.RedactedString("rc-test-key"))
	rc.BaseURL = tsRC.URL

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x66}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:   cipher,
		DataDir:  t.TempDir(),
		RentCast: rc,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Create 50%-owned property with RentCast auto-fetch
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                 "Shared Home",
		"type":                 "asset",
		"subtype":              "real_estate",
		"ownership_pct":        50,
		"property_address":     "123 Main St, Austin, TX 78701",
		"valuation_provider":   "rentcast",
		"auto_fetch_valuation": true,
		"include_in_net_worth": true,
		"include_in_budget":    false,
	})
	var home domain.Account
	if err := json.NewDecoder(resp.Body).Decode(&home); err != nil {
		t.Fatalf("decode home: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create home status=%d", resp.StatusCode)
	}
	if home.CurrentBalanceCents != 70000000 || home.EffectiveBalanceCents != 35000000 || home.OwnershipPct != 50 {
		t.Fatalf("unexpected home values: full=%d eff=%d pct=%v", home.CurrentBalanceCents, home.EffectiveBalanceCents, home.OwnershipPct)
	}
	if home.ValuationLowCents == nil || *home.ValuationLowCents != 67000000 || home.ValuationHighCents == nil || *home.ValuationHighCents != 73000000 {
		t.Fatalf("unexpected valuation range: low=%v high=%v", home.ValuationLowCents, home.ValuationHighCents)
	}

	// Create a joint mortgage initially at 100%, then update ownership to 50% via PATCH
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                  "Shared Mortgage",
		"type":                  "loan",
		"subtype":               "mortgage",
		"current_balance_cents": 40000000,
		"include_in_net_worth":  true,
		"include_in_budget":     false,
	})
	var mtg domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&mtg)
	resp.Body.Close()
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/accounts/"+mtg.ID, map[string]any{
		"ownership_pct": 50,
	})
	_ = json.NewDecoder(resp.Body).Decode(&mtg)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || mtg.OwnershipPct != 50 || mtg.EffectiveBalanceCents != 20000000 {
		t.Fatalf("unexpected patched mortgage: status=%d pct=%v eff=%d", resp.StatusCode, mtg.OwnershipPct, mtg.EffectiveBalanceCents)
	}

	// Verify /accounts reports rentcast_configured=true
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/accounts", nil)
	var listRes struct {
		RentCastConfigured bool `json:"rentcast_configured"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if !listRes.RentCastConfigured {
		t.Fatal("expected rentcast_configured=true")
	}

	// Refresh valuation after appreciation to $740,000 -> 50% equity becomes $370k - $200k = $170k
	priceUSD = 740000.0
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts/"+home.ID+"/valuation/refresh", nil)
	var refreshRes struct {
		Account domain.Account `json:"account"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&refreshRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || refreshRes.Account.CurrentBalanceCents != 74000000 || refreshRes.Account.EffectiveBalanceCents != 37000000 {
		t.Fatalf("unexpected refresh response: status=%d acc=%+v", resp.StatusCode, refreshRes.Account)
	}

	// Dashboard reflects 50% ownership: $370k assets - $200k liabilities = $170k NW
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/dashboard", nil)
	var dash domain.DashboardSummary
	_ = json.NewDecoder(resp.Body).Decode(&dash)
	resp.Body.Close()
	if dash.TotalAssetsCents != 37000000 || dash.TotalLiabilitiesCents != 20000000 || dash.NetWorthCents != 17000000 {
		t.Fatalf("unexpected dashboard totals: assets=%d liab=%d nw=%d",
			dash.TotalAssetsCents, dash.TotalLiabilitiesCents, dash.NetWorthCents)
	}

	// Net worth history matches Dashboard
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/net-worth?range=1M", nil)
	var nw domain.NetWorthHistory
	_ = json.NewDecoder(resp.Body).Decode(&nw)
	resp.Body.Close()
	if nw.OtherAssetsCents != 37000000 || nw.LiabilitiesCents != 20000000 || nw.CurrentNetWorthCents != 17000000 {
		t.Fatalf("unexpected net worth totals: other=%d liab=%d nw=%d",
			nw.OtherAssetsCents, nw.LiabilitiesCents, nw.CurrentNetWorthCents)
	}
}

func TestAllSevenEnhancements(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "enhancements.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x77}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Create checking, investment, mortgage, and linked real estate accounts.
	var chk, inv, mtg, home domain.Account
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Checking", "type": "depository", "subtype": "checking", "current_balance_cents": 60000,
	})
	_ = json.NewDecoder(resp.Body).Decode(&chk)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Brokerage", "type": "investment", "subtype": "brokerage", "current_balance_cents": 1000000,
	})
	_ = json.NewDecoder(resp.Body).Decode(&inv)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Mortgage", "type": "loan", "subtype": "mortgage", "current_balance_cents": 30000000, "ownership_pct": 50,
	})
	_ = json.NewDecoder(resp.Body).Decode(&mtg)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Home", "type": "asset", "subtype": "real_estate", "current_balance_cents": 60000000,
		"ownership_pct": 50, "linked_liability_account_id": mtg.ID,
	})
	_ = json.NewDecoder(resp.Body).Decode(&home)
	resp.Body.Close()
	if home.LinkedLiabilityAccountID == nil || *home.LinkedLiabilityAccountID != mtg.ID {
		t.Fatalf("expected linked_liability_account_id=%q, got %v", mtg.ID, home.LinkedLiabilityAccountID)
	}

	// 2. apply_to_similar + create_rule on transaction categorization
	groups, _ := st.ListGroupsWithCategories(ctx)
	grocID := groups[1].Categories[2].ID
	today := domain.TodayISO()
	_, t1ID, _ := st.UpsertSyncedTransaction(ctx, chk.ID, providers.ProviderTransaction{
		ExternalID: "sim-1", Date: today, AmountCents: -1500, Currency: "USD", OriginalDescription: "CORNER MARKET #10",
	})
	_, t2ID, _ := st.UpsertSyncedTransaction(ctx, chk.ID, providers.ProviderTransaction{
		ExternalID: "sim-2", Date: today, AmountCents: -1500, Currency: "USD", OriginalDescription: "CORNER MARKET #22",
	})
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/transactions/"+t1ID, map[string]any{
		"category_id":      grocID,
		"apply_to_similar": true,
		"create_rule":      true,
	})
	var updRes struct {
		SimilarUpdated int  `json:"similar_updated"`
		RuleCreated    bool `json:"rule_created"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&updRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || updRes.SimilarUpdated != 1 || !updRes.RuleCreated {
		t.Fatalf("unexpected apply_to_similar/create_rule result: status=%d res=%+v", resp.StatusCode, updRes)
	}
	t2, _ := st.GetTransaction(ctx, t2ID)
	if t2.CategoryID == nil || *t2.CategoryID != grocID {
		t.Fatalf("expected similar txn categorized to %q, got %v", grocID, t2.CategoryID)
	}

	// 7. min_amount_cents / max_amount_cents filtering
	_, _, _ = st.UpsertSyncedTransaction(ctx, chk.ID, providers.ProviderTransaction{
		ExternalID: "big-1", Date: today, AmountCents: -25000, Currency: "USD", OriginalDescription: "BIG PURCHASE",
	})
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/transactions?min_amount_cents=10000&max_amount_cents=30000", nil)
	var listTxnRes struct {
		Total int `json:"total"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listTxnRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || listTxnRes.Total != 1 {
		t.Fatalf("expected 1 txn in $100-$300 range, got status=%d total=%d", resp.StatusCode, listTxnRes.Total)
	}

	// 3. Budgets autofill from prior 3 months
	nowUTC := time.Now().UTC()
	prevMonth := time.Date(nowUTC.Year(), nowUTC.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0).Format("2006-01") + "-15"
	_ = st.CreateTransaction(ctx, &domain.Transaction{
		AccountID: chk.ID, Date: prevMonth, AmountCents: -30000, Currency: "USD",
		OriginalDescription: "PRIOR GROCERY", DisplayName: "Prior Grocery", CategoryID: &grocID, Status: "posted", Type: "expense",
	})
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/budgets/autofill", map[string]any{
		"month": today[:7], "lookback_months": 3,
	})
	var afRes struct {
		Updated int `json:"updated"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&afRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || afRes.Updated != 1 {
		t.Fatalf("expected 1 budget autofilled, got status=%d res=%+v", resp.StatusCode, afRes)
	}

	// 4. Portfolio targets, history, and account summaries
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/investments/targets", map[string]any{
		"targets": map[string]float64{"us_equity": 70, "intl_equity": 20, "fixed_income": 10},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set allocation targets status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	var port domain.PortfolioSummary
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || port.AllocationTargets["us_equity"] != 70 || len(port.AccountSummaries) != 1 || len(port.PortfolioHistory) == 0 {
		t.Fatalf("unexpected portfolio response: targets=%+v summaries=%d hist=%d", port.AllocationTargets, len(port.AccountSummaries), len(port.PortfolioHistory))
	}

	// 5. Dashboard alerts (low balance + duplicate + price hike)
	_ = st.CreateRecurringRule(ctx, &domain.RecurringRule{
		AccountID: chk.ID, Name: "Big Purchase", AmountCents: -18000, Type: "expense",
		Frequency: "monthly", IntervalCount: 1, StartDate: today, NextDueDate: today, IsActive: true,
	})
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/dashboard", nil)
	var dash domain.DashboardSummary
	_ = json.NewDecoder(resp.Body).Decode(&dash)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(dash.Alerts) == 0 {
		t.Fatalf("expected dashboard alerts, got status=%d alerts=%+v", resp.StatusCode, dash.Alerts)
	}
	foundDup, foundHike := false, false
	var hikeRuleID string
	var hikeSuggested int64
	for _, al := range dash.Alerts {
		if al.Kind == "duplicate" {
			foundDup = true
		}
		if al.Kind == "price_hike" {
			foundHike = true
			hikeRuleID = al.RuleID
			if al.SuggestedAmountCents != nil {
				hikeSuggested = *al.SuggestedAmountCents
			}
		}
	}
	if !foundDup || !foundHike {
		t.Fatalf("expected duplicate and price_hike alerts, got %+v", dash.Alerts)
	}
	if hikeRuleID == "" || hikeSuggested == 0 {
		t.Fatalf("expected price_hike alert to include rule_id and suggested_amount_cents, got %+v", dash.Alerts)
	}

	// Verify GET /api/v1/recurring attaches latest_actual_amount_cents before update and clears after update
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/recurring", nil)
	var recList struct {
		Rules []domain.RecurringRule `json:"rules"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&recList)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list recurring status=%d", resp.StatusCode)
	}
	var foundLatest bool
	for _, rl := range recList.Rules {
		if rl.ID == hikeRuleID && rl.LatestActualAmountCents != nil && *rl.LatestActualAmountCents == hikeSuggested && rl.LatestActualDate != nil {
			foundLatest = true
			break
		}
	}
	if !foundLatest {
		t.Fatalf("expected rule %s to include latest_actual_amount_cents=%d, got %+v", hikeRuleID, hikeSuggested, recList.Rules)
	}

	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/recurring/"+hikeRuleID, map[string]any{
		"amount_cents": hikeSuggested,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update recurring amount status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/recurring", nil)
	recList.Rules = nil
	_ = json.NewDecoder(resp.Body).Decode(&recList)
	resp.Body.Close()
	for _, rl := range recList.Rules {
		if rl.ID == hikeRuleID && rl.LatestActualAmountCents != nil {
			t.Fatalf("expected latest_actual_amount_cents cleared after updating rule amount, got %+v", rl)
		}
	}

	// 6. Goals CRUD (linked account + manual)
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/goals", map[string]any{
		"name": "Emergency Fund", "target_cents": 100000, "account_id": chk.ID,
	})
	var goal domain.Goal
	_ = json.NewDecoder(resp.Body).Decode(&goal)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || goal.ID == "" {
		t.Fatalf("create goal status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/goals", nil)
	var gList struct {
		Goals []domain.Goal `json:"goals"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&gList)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(gList.Goals) != 1 || gList.Goals[0].EffectiveCents != 60000 {
		t.Fatalf("unexpected goals list: status=%d goals=%+v", resp.StatusCode, gList.Goals)
	}
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/goals/"+goal.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete goal status=%d", resp.StatusCode)
	}
}

func TestWebPushNotificationsAPI(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "push_api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	pushSvc := push.NewService(st, cipher, "mailto:test@example.com", nil)
	pushSvc.EnableInsecureTestMode(nil)
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
		Push:    pushSvc,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	var pushHits int
	mockPush := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		pushHits++
		w.WriteHeader(http.StatusCreated)
	}))
	defer mockPush.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// 1. Fetch initial notification status
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/notifications/status", nil)
	var status struct {
		VAPIDPublicKey string                    `json:"vapid_public_key"`
		Prefs          domain.NotificationPrefs  `json:"prefs"`
		Subscriptions  []domain.PushSubscription `json:"subscriptions"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&status)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || status.VAPIDPublicKey == "" || !status.Prefs.PrivacyMode || len(status.Subscriptions) != 0 {
		t.Fatalf("unexpected notification status: code=%d status=%+v", resp.StatusCode, status)
	}

	// 2. Test notification without subscribed devices returns 400
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/notifications/test", map[string]any{})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when testing with 0 subscriptions, got %d", resp.StatusCode)
	}

	// 3. Update preferences
	status.Prefs.LargeTransactionCents = 25000
	status.Prefs.LargeTransactionDirection = "both"
	status.Prefs.QuietHoursEnabled = true
	status.Prefs.Timezone = "America/New_York"
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/notifications/prefs", status.Prefs)
	var savedPrefs domain.NotificationPrefs
	_ = json.NewDecoder(resp.Body).Decode(&savedPrefs)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || savedPrefs.LargeTransactionCents != 25000 || savedPrefs.LargeTransactionDirection != "both" || savedPrefs.Timezone != "America/New_York" {
		t.Fatalf("unexpected saved prefs: code=%d prefs=%+v", resp.StatusCode, savedPrefs)
	}

	// 4. Subscribe a device
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	authBytes := make([]byte, 16)
	_, _ = rand.Read(authBytes)
	endpoint := mockPush.URL + "/sub/1"
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/notifications/subscribe", map[string]any{
		"endpoint": endpoint,
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(authBytes),
		},
		"device_label": "iPhone PWA",
	})
	var sub domain.PushSubscription
	_ = json.NewDecoder(resp.Body).Decode(&sub)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || sub.ID == "" || sub.DeviceLabel != "iPhone PWA" {
		t.Fatalf("unexpected subscribe response: code=%d sub=%+v", resp.StatusCode, sub)
	}

	// 4b. Update per-device lock-screen privacy override (true -> false -> null)
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/notifications/subscriptions/"+sub.ID, map[string]any{
		"privacy_mode": true,
	})
	var patched domain.PushSubscription
	_ = json.NewDecoder(resp.Body).Decode(&patched)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || patched.PrivacyMode == nil || !*patched.PrivacyMode {
		t.Fatalf("expected privacy_mode=true, code=%d sub=%+v", resp.StatusCode, patched)
	}
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/notifications/subscriptions/"+sub.ID, map[string]any{
		"privacy_mode": false,
	})
	_ = json.NewDecoder(resp.Body).Decode(&patched)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || patched.PrivacyMode == nil || *patched.PrivacyMode {
		t.Fatalf("expected privacy_mode=false, code=%d sub=%+v", resp.StatusCode, patched)
	}
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/notifications/subscriptions/"+sub.ID, map[string]any{
		"privacy_mode": nil,
	})
	_ = json.NewDecoder(resp.Body).Decode(&patched)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || patched.PrivacyMode != nil {
		t.Fatalf("expected privacy_mode=nil, code=%d sub=%+v", resp.StatusCode, patched)
	}
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/notifications/subscriptions/nonexistent", map[string]any{
		"privacy_mode": true,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown subscription id, got %d", resp.StatusCode)
	}

	// 5. Send test notification
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/notifications/test", map[string]any{})
	var testRes struct {
		Sent   int `json:"sent"`
		Failed int `json:"failed"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&testRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || testRes.Sent != 1 || testRes.Failed != 0 || pushHits != 1 {
		t.Fatalf("unexpected test push response: code=%d res=%+v hits=%d", resp.StatusCode, testRes, pushHits)
	}

	// 6. Unsubscribe
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/notifications/unsubscribe", map[string]string{
		"id": sub.ID,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unsubscribe status=%d", resp.StatusCode)
	}
}

func TestInstitutionIconsAPI(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "icons_api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x55}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Seed a cached PNG icon directly in the store (8-byte PNG header + padding)
	fakePNG := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, bytes.Repeat([]byte{0x01}, 96)...)
	dom := "vanguard.com"
	color := "#96151d"
	if err := st.UpsertInstitutionIcon(ctx, &domain.InstitutionIcon{
		CacheKey:    "domain_vanguard.com",
		DisplayName: "Vanguard",
		Domain:      &dom,
		ContentType: "image/png",
		DataBase64:  base64.StdEncoding.EncodeToString(fakePNG),
		BrandColor:  &color,
		Source:      "domain",
		FetchedAt:   domain.NowUTC(),
	}); err != nil {
		t.Fatalf("UpsertInstitutionIcon: %v", err)
	}

	acc := &domain.Account{
		ID: domain.NewID(), Name: "Brokerage", Type: "investment", Subtype: "brokerage",
		Currency: "USD", OwnershipPct: 100,
	}
	_ = st.CreateAccount(ctx, acc)
	key := "domain_vanguard.com"
	inst := "Vanguard"
	_ = st.UpdateAccountInstitution(ctx, acc.ID, &inst, &dom, &key, &color)

	// Account list returns icon_url
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/accounts", nil)
	var accRes struct {
		Accounts []domain.Account `json:"accounts"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&accRes)
	resp.Body.Close()
	if len(accRes.Accounts) != 1 || accRes.Accounts[0].IconURL == nil || *accRes.Accounts[0].IconURL != "/api/v1/icons/domain_vanguard.com" {
		t.Fatalf("expected icon_url on account, got %+v", accRes.Accounts)
	}

	// Fetch icon bytes + security headers
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/icons/domain_vanguard.com", nil)
	body, _ := io.ReadAll(resp.Body)
	etag := resp.Header.Get("ETag")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(body, fakePNG) {
		t.Fatalf("unexpected icon response: status=%d headers=%v len=%d", resp.StatusCode, resp.Header, len(body))
	}

	// Conditional ETag returns 304 Not Modified
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/icons/domain_vanguard.com", nil)
	req.Header.Set("If-None-Match", etag)
	resp304, err := client.Do(req)
	if err != nil {
		t.Fatalf("etag req: %v", err)
	}
	resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", resp304.StatusCode)
	}
}

func TestMortgageEvaluationAPI(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "mortgage_api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	mockFRED := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("id") {
		case "MORTGAGE30US":
			_, _ = io.WriteString(w, "observation_date,MORTGAGE30US\n2026-12-17,6.35\n2026-12-24,6.25\n")
		case "MORTGAGE15US":
			_, _ = io.WriteString(w, "observation_date,MORTGAGE15US\n2026-12-17,5.60\n2026-12-24,5.50\n")
		case "DGS10":
			_, _ = io.WriteString(w, "observation_date,DGS10\n2026-12-23,4.05\n2026-12-24,4.02\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockFRED.Close()

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x61}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	mortgageSvc := mortgage.NewService(st, nil)
	mortgageSvc.SetBaseURL(mockFRED.URL)
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:   cipher,
		DataDir:  t.TempDir(),
		Mortgage: mortgageSvc,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Seed linked Home (50% owned, $500k) and Mortgage 3455 (-$320k, 100% owned)
	loan := &domain.Account{
		ID: domain.NewID(), Name: "Mortgage 3455", Type: "loan", Subtype: "mortgage",
		Currency: "USD", CurrentBalanceCents: -32000000, OwnershipPct: 100, IncludeInNetWorth: true,
	}
	if err := st.CreateAccount(ctx, loan); err != nil {
		t.Fatalf("CreateAccount loan: %v", err)
	}
	home := &domain.Account{
		ID: domain.NewID(), Name: "Home", Type: "asset", Subtype: "House",
		Currency: "USD", CurrentBalanceCents: 50000000, OwnershipPct: 50,
		LinkedLiabilityAccountID: &loan.ID, IncludeInNetWorth: true,
	}
	if err := st.CreateAccount(ctx, home); err != nil {
		t.Fatalf("CreateAccount home: %v", err)
	}

	// 1. Fetch market rates
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/mortgage/market-rates", nil)
	var rates mortgage.MarketRates
	_ = json.NewDecoder(resp.Body).Decode(&rates)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || rates.Rate30Y.CurrentPct != 6.25 || rates.Rate15Y.CurrentPct != 5.50 {
		t.Fatalf("unexpected market rates: status=%d rates=%+v", resp.StatusCode, rates)
	}

	// 2. Save & fetch profile
	prof := mortgage.DefaultProfile(loan.ID)
	prof.InterestRatePct = 7.50
	prof.RemainingMonths = 340
	prof.ClosingCostPct = 2.0
	prof.StayYears = 7
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/mortgage/profile/"+loan.ID, prof)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save profile status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/mortgage/profile/"+loan.ID, nil)
	var profRes struct {
		Profile mortgage.Profile `json:"profile"`
		Saved   bool             `json:"saved"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&profRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !profRes.Saved || profRes.Profile.InterestRatePct != 7.50 {
		t.Fatalf("unexpected get profile: status=%d res=%+v", resp.StatusCode, profRes)
	}

	// 3. Evaluate using auto-linked balance & property value
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/mortgage/evaluate", map[string]any{
		"account_id": loan.ID,
		"profile":    prof,
	})
	var ev mortgage.Evaluation
	_ = json.NewDecoder(resp.Body).Decode(&ev)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("evaluate status=%d err=%s", resp.StatusCode, ev.Error)
	}
	if ev.BalanceCents != 32000000 || ev.PropertyValueCents != 50000000 || ev.LinkedPropertyName != "Home" || ev.PropertyOwnershipPct != 50 {
		t.Fatalf("unexpected auto-linked values: %+v", ev)
	}
	if ev.Verdict != "refinance" || ev.Refi30Y == nil || ev.Refi15Y == nil {
		t.Fatalf("expected refinance verdict with both scenarios, got %+v", ev)
	}
}

func TestCashFlowReportDateFilters(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "reports_api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x72}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()

	chk := &domain.Account{
		ID: domain.NewID(), Name: "Checking", Type: "depository", Subtype: "checking",
		Currency: "USD", CurrentBalanceCents: 100000, OwnershipPct: 100, IncludeInNetWorth: true,
	}
	if err := st.CreateAccount(ctx, chk); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	now := time.Now().UTC()
	thisMonthDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	twoMonthsAgo := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -2, 0)
	olderDate := twoMonthsAgo.Format("2006-01-02")
	olderEnd := twoMonthsAgo.AddDate(0, 1, -1).Format("2006-01-02")

	for _, tx := range []*domain.Transaction{
		{AccountID: chk.ID, Date: thisMonthDate, AmountCents: -5000, Currency: "USD", OriginalDescription: "CURRENT SHOP", DisplayName: "Current Shop", Status: "posted", Type: "expense"},
		{AccountID: chk.ID, Date: olderDate, AmountCents: -9000, Currency: "USD", OriginalDescription: "OLDER SHOP", DisplayName: "Older Shop", Status: "posted", Type: "expense"},
	} {
		if err := st.CreateTransaction(ctx, tx); err != nil {
			t.Fatalf("CreateTransaction: %v", err)
		}
	}

	// months=1 includes only Current Shop
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/cashflow?months=1", nil)
	var rep1 domain.CashFlowReport
	_ = json.NewDecoder(resp.Body).Decode(&rep1)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(rep1.TopMerchants) != 1 || rep1.TopMerchants[0].Merchant != "Current Shop" {
		t.Fatalf("expected only Current Shop for months=1, got status=%d merchants=%+v", resp.StatusCode, rep1.TopMerchants)
	}

	// months=3 includes both
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/cashflow?months=3", nil)
	var rep3 domain.CashFlowReport
	_ = json.NewDecoder(resp.Body).Decode(&rep3)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(rep3.TopMerchants) != 2 {
		t.Fatalf("expected 2 merchants for months=3, got status=%d merchants=%+v", resp.StatusCode, rep3.TopMerchants)
	}

	// Custom range includes only Older Shop
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/cashflow?start_date="+olderDate+"&end_date="+olderEnd, nil)
	var repCustom domain.CashFlowReport
	_ = json.NewDecoder(resp.Body).Decode(&repCustom)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(repCustom.TopMerchants) != 1 || repCustom.TopMerchants[0].Merchant != "Older Shop" {
		t.Fatalf("expected only Older Shop for custom range, got status=%d merchants=%+v", resp.StatusCode, repCustom.TopMerchants)
	}

	// Invalid range (start > end) returns 400
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/cashflow?start_date="+thisMonthDate+"&end_date="+olderDate, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for inverted range, got %d", resp.StatusCode)
	}
}

func TestPortfolioAnalyticsAndCostBasisOverrides(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "inv_analytics.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x33}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam", "password": "securepassword123",
	})
	resp.Body.Close()

	taxable := &domain.Account{
		ID: domain.NewID(), Name: "Taxable Brokerage", Type: "investment", Subtype: "brokerage",
		Currency: "USD", CurrentBalanceCents: 20000000, OwnershipPct: 100, IncludeInNetWorth: true,
	}
	if err := st.CreateAccount(ctx, taxable); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	today := domain.TodayISO()
	vgt := "VGT"
	goog := "GOOG"
	vmfxx := "VMFXX"
	vustx := "VUSTX"
	lossCB := int64(1500000)

	// Unclassified VGT (auto-reclassifies to us_equity), GOOG (missing basis), VMFXX (cash par), VUSTX (taxable bond loss)
	_, err = st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID: taxable.ID, Ticker: &vgt, SecurityName: "Vanguard Info Tech", SecurityType: "etf", AssetClass: "unclassified",
		SnapshotDate: today, QuantityMicros: 100_000_000, MarketValueCents: 5000000, CostBasisCents: ptrInt64(3000000),
	})
	if err != nil {
		t.Fatalf("create VGT: %v", err)
	}
	hGOOG, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID: taxable.ID, Ticker: &goog, SecurityName: "Alphabet Class C", SecurityType: "equity", AssetClass: "us_equity",
		SnapshotDate: today, QuantityMicros: 100_000_000, MarketValueCents: 10000000, CostBasisCents: nil,
	})
	if err != nil {
		t.Fatalf("create GOOG: %v", err)
	}
	_, err = st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID: taxable.ID, Ticker: &vmfxx, SecurityName: "Money Market", SecurityType: "cash", AssetClass: "cash",
		SnapshotDate: today, QuantityMicros: 40000_000_000, MarketValueCents: 4000000, CostBasisCents: nil,
	})
	if err != nil {
		t.Fatalf("create VMFXX: %v", err)
	}
	_, err = st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID: taxable.ID, Ticker: &vustx, SecurityName: "Vanguard Treasury", SecurityType: "mutual_fund", AssetClass: "fixed_income",
		SnapshotDate: today, QuantityMicros: 1000_000_000, MarketValueCents: 1000000, CostBasisCents: &lossCB,
	})
	if err != nil {
		t.Fatalf("create VUSTX: %v", err)
	}

	_ = st.CreateManualInvestmentTransaction(ctx, &domain.InvestmentTransactionView{
		AccountID: taxable.ID, Date: today, Subtype: "dividend", AmountCents: -25000, Description: "Dividend",
	})

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio?range=1Y", nil)
	var port domain.PortfolioSummary
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || port.Analytics == nil {
		t.Fatalf("expected portfolio analytics, status=%d", resp.StatusCode)
	}
	if port.Analytics.MissingCostBasisCount != 1 {
		t.Fatalf("expected 1 missing cost basis (GOOG only; VMFXX uses cash_par), got %d", port.Analytics.MissingCostBasisCount)
	}
	if len(port.Analytics.TaxLossCandidates) != 1 || !port.Analytics.TaxLossCandidates[0].Taxable {
		t.Fatalf("expected 1 taxable TLH candidate (VUSTX), got %+v", port.Analytics.TaxLossCandidates)
	}
	if port.Analytics.Concentration.UnclassifiedCents != 0 {
		t.Fatalf("expected VGT auto-reclassified to us_equity, unclassified=%d", port.Analytics.Concentration.UnclassifiedCents)
	}

	// Override GOOG cost basis
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/investments/cost-basis", map[string]any{
		"account_id":       taxable.ID,
		"security_id":      hGOOG.SecurityID,
		"cost_basis_cents": 8000000,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set cost basis override status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if port.Analytics.MissingCostBasisCount != 0 || port.Analytics.CostBasisCoveragePct != 100 {
		t.Fatalf("expected 100%% coverage after override, got missing=%d pct=%.1f", port.Analytics.MissingCostBasisCount, port.Analytics.CostBasisCoveragePct)
	}
}

func TestZeroCostBasisStockGrant(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "zero_basis.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x35}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam", "password": "securepassword123",
	})
	resp.Body.Close()

	taxable := &domain.Account{
		ID: domain.NewID(), Name: "Equity Awards", Type: "investment", Subtype: "brokerage",
		Currency: "USD", CurrentBalanceCents: 1000000, OwnershipPct: 100, IncludeInNetWorth: true,
	}
	if err := st.CreateAccount(ctx, taxable); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	today := domain.TodayISO()
	grantTicker := "ACME"
	hGrant, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID: taxable.ID, Ticker: &grantTicker, SecurityName: "Acme Stock Grant", SecurityType: "equity", AssetClass: "us_equity",
		SnapshotDate: today, QuantityMicros: 10_000_000, MarketValueCents: 1000000, CostBasisCents: nil,
	})
	if err != nil {
		t.Fatalf("create grant holding: %v", err)
	}

	// Initially missing
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	var port domain.PortfolioSummary
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || port.Analytics == nil || port.Analytics.MissingCostBasisCount != 1 {
		t.Fatalf("expected 1 missing cost basis initially, status=%d analytics=%+v", resp.StatusCode, port.Analytics)
	}

	// Set explicit $0 cost basis override
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/investments/cost-basis", map[string]any{
		"account_id":       taxable.ID,
		"security_id":      hGrant.SecurityID,
		"cost_basis_cents": 0,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set zero cost basis override status=%d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	port = domain.PortfolioSummary{}
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || port.Analytics == nil {
		t.Fatalf("portfolio fetch failed status=%d", resp.StatusCode)
	}
	if port.Analytics.MissingCostBasisCount != 0 || port.Analytics.CostBasisCoveragePct != 100 {
		t.Fatalf("expected 0 missing and 100%% coverage, got missing=%d pct=%.1f", port.Analytics.MissingCostBasisCount, port.Analytics.CostBasisCoveragePct)
	}
	if len(port.Holdings) != 1 {
		t.Fatalf("expected 1 holding, got %d", len(port.Holdings))
	}
	got := port.Holdings[0]
	if got.CostBasisCents == nil || *got.CostBasisCents != 0 || got.CostBasisSource != "manual_override" {
		t.Fatalf("expected cost basis 0 manual_override, got basis=%v src=%q", got.CostBasisCents, got.CostBasisSource)
	}
	if got.UnrealizedGainCents == nil || *got.UnrealizedGainCents != 1000000 || got.UnrealizedGainPct != nil {
		t.Fatalf("expected gain=1000000 and pct=nil, got gain=%v pct=%v", got.UnrealizedGainCents, got.UnrealizedGainPct)
	}
	if len(port.Analytics.PositionsByTicker) != 1 {
		t.Fatalf("expected 1 aggregated position, got %d", len(port.Analytics.PositionsByTicker))
	}
	pos := port.Analytics.PositionsByTicker[0]
	if pos.CostBasisCents == nil || *pos.CostBasisCents != 0 || pos.UnrealizedGainCents == nil || *pos.UnrealizedGainCents != 1000000 {
		t.Fatalf("expected aggregated position basis=0 gain=1000000, got basis=%v gain=%v", pos.CostBasisCents, pos.UnrealizedGainCents)
	}
	if port.Analytics.TaxHarvesting == nil || len(port.Analytics.TaxHarvesting.CharitableCandidates) != 1 {
		t.Fatalf("expected 1 charitable candidate, got %+v", port.Analytics.TaxHarvesting)
	}
	ch := port.Analytics.TaxHarvesting.CharitableCandidates[0]
	if ch.CostBasisCents != 0 || ch.UnrealizedGainCents != 1000000 || ch.GainPct != 0 || ch.CapGainsTaxAvoidedCents <= 0 {
		t.Fatalf("unexpected charitable candidate for zero-basis lot: %+v", ch)
	}

	// Verify holding-detail endpoint
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/holding-detail?security_id="+hGrant.SecurityID, nil)
	var detail domain.HoldingDetail
	_ = json.NewDecoder(resp.Body).Decode(&detail)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("holding-detail status=%d", resp.StatusCode)
	}
	if detail.CostBasisCents == nil || *detail.CostBasisCents != 0 || detail.UnrealizedGainCents == nil || *detail.UnrealizedGainCents != 1000000 {
		t.Fatalf("expected detail basis=0 gain=1000000, got basis=%v gain=%v", detail.CostBasisCents, detail.UnrealizedGainCents)
	}
	if detail.AvgCostPerShareMicros != 0 || detail.TotalReturnCents == nil || *detail.TotalReturnCents != 1000000 {
		t.Fatalf("expected avgCost=0 totalReturn=1000000, got avgCost=%d totalReturn=%v", detail.AvgCostPerShareMicros, detail.TotalReturnCents)
	}

	// Clear override with null -> back to missing
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/investments/cost-basis", map[string]any{
		"account_id":       taxable.ID,
		"security_id":      hGrant.SecurityID,
		"cost_basis_cents": nil,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear override status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	port = domain.PortfolioSummary{}
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if port.Analytics.MissingCostBasisCount != 1 || port.Holdings[0].CostBasisSource != "missing" {
		t.Fatalf("expected missing restored after null clear, missing=%d src=%q", port.Analytics.MissingCostBasisCount, port.Holdings[0].CostBasisSource)
	}

	// Create manual holding with explicit cost_basis_cents: 0
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id":         taxable.ID,
		"ticker":             "RSU",
		"security_name":      "RSU Grant Lot",
		"security_type":      "equity",
		"asset_class":        "us_equity",
		"snapshot_date":      today,
		"quantity_micros":    5_000_000,
		"market_value_cents": 500000,
		"cost_basis_cents":   0,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create manual zero-basis holding status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	port = domain.PortfolioSummary{}
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	var foundRSU *domain.HoldingView
	for i := range port.Holdings {
		if port.Holdings[i].Ticker != nil && *port.Holdings[i].Ticker == "RSU" {
			foundRSU = &port.Holdings[i]
			break
		}
	}
	if foundRSU == nil || foundRSU.CostBasisCents == nil || *foundRSU.CostBasisCents != 0 || foundRSU.CostBasisSource != "manual" {
		t.Fatalf("expected manual zero-basis holding RSU with basis=0 src=manual, got %+v", foundRSU)
	}
}

func TestReportsAnalyticsAPI(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "reports_analytics.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x44}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam", "password": "securepassword123",
	})
	resp.Body.Close()

	chk := &domain.Account{
		ID: domain.NewID(), Name: "Checking", Type: "depository", Subtype: "checking",
		Currency: "USD", CurrentBalanceCents: 1500000, OwnershipPct: 100, IncludeInNetWorth: true,
	}
	_ = st.CreateAccount(ctx, chk)
	tg := &domain.Tag{Name: "tax-deductible", Color: "#10b981"}
	_ = st.CreateTag(ctx, tg)

	today := domain.TodayISO()
	tx := &domain.Transaction{
		AccountID: chk.ID, Date: today, AmountCents: -25000, Currency: "USD",
		OriginalDescription: "CHARITY DONATION", DisplayName: "Charity", Status: "posted", Type: "expense",
	}
	_ = st.CreateTransaction(ctx, tx)
	_ = st.ReplaceTransactionTags(ctx, tx.ID, []string{tg.ID})
	_ = st.CreateTransaction(ctx, &domain.Transaction{
		AccountID: chk.ID, Date: today, AmountCents: 500000, Currency: "USD",
		OriginalDescription: "PAYROLL", DisplayName: "Payroll", Status: "posted", Type: "income",
	})

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/analytics?months=3", nil)
	var rep domain.ReportsAnalytics
	_ = json.NewDecoder(resp.Body).Decode(&rep)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reports analytics status=%d", resp.StatusCode)
	}
	if len(rep.Sankey.Nodes) == 0 || len(rep.Sankey.Links) == 0 {
		t.Fatalf("expected non-empty sankey flow, got %+v", rep.Sankey)
	}
	if len(rep.TagRollup) != 1 || rep.TagRollup[0].TagName != "tax-deductible" || rep.TagRollup[0].ExpenseCents != 25000 {
		t.Fatalf("unexpected tag rollup: %+v", rep.TagRollup)
	}
	if len(rep.WeekdayAverages) != 7 || rep.FinancialHealth.LiquidCashCents != 1500000 {
		t.Fatalf("unexpected health/weekday metrics: health=%+v wd=%d", rep.FinancialHealth, len(rep.WeekdayAverages))
	}
	if rep.CashFlow == nil || rep.CashFlow.TotalIncomeCents != 500000 || rep.CashFlow.TotalExpenseCents != 25000 {
		t.Fatalf("expected embedded cash_flow in analytics response, got %+v", rep.CashFlow)
	}
}

func TestPerformanceOptimizations(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "perf.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	// Verify migration v8 indexes exist in SQLite
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open readonly: %v", err)
	}
	defer func() { _ = rawDB.Close() }()
	for _, idxName := range []string{
		"idx_transactions_status_date",
		"idx_transactions_uncategorized",
		"idx_transaction_tags_tag_txn",
		"idx_investment_txns_date",
	} {
		var got string
		if err := rawDB.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='index' AND name=?`, idxName).Scan(&got); err != nil {
			t.Fatalf("expected index %s to exist: %v", idxName, err)
		}
	}

	authSvc := auth.NewService(st, false, "")
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam", "password": "securepassword123",
	})
	resp.Body.Close()

	// Verify gzip compression and embedded lock_prefs/has_passkeys in /auth/status
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/auth/status", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Requested-With", "fetch")
	gResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("gzip status req: %v", err)
	}
	defer gResp.Body.Close()
	if gResp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", gResp.Header.Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(gResp.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer gr.Close()
	var statusPayload map[string]any
	if err := json.NewDecoder(gr).Decode(&statusPayload); err != nil {
		t.Fatalf("decode gzipped auth/status: %v", err)
	}
	if _, ok := statusPayload["lock_prefs"]; !ok {
		t.Fatalf("expected lock_prefs in authenticated /auth/status: %+v", statusPayload)
	}
	if _, ok := statusPayload["has_passkeys"]; !ok {
		t.Fatalf("expected has_passkeys in authenticated /auth/status: %+v", statusPayload)
	}

	// Verify session cache invalidates cleanly on logout
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 before logout, got %d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/logout", map[string]any{})
	resp.Body.Close()
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout (cache invalidated), got %d", resp.StatusCode)
	}
}

func ptrInt64(v int64) *int64 { return &v }

func TestWebAuthnPasskeyAndAppLockAPI(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "webauthn.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	authSvc := auth.NewService(st, false, "")
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Setup owner account
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "adam", "password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d", resp.StatusCode)
	}

	// Initially no passkeys registered
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/auth/status", nil)
	var status struct {
		PasskeyLoginAvailable bool `json:"passkey_login_available"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&status)
	resp.Body.Close()
	if status.PasskeyLoginAvailable {
		t.Fatal("expected passkey_login_available=false initially")
	}

	// Helper CBOR builders for synthetic P-256 passkey
	cborHead := func(major byte, n uint64) []byte {
		p := major << 5
		if n < 24 {
			return []byte{p | byte(n)}
		}
		if n <= 0xff {
			return []byte{p | 24, byte(n)}
		}
		b := []byte{p | 25, 0, 0}
		binary.BigEndian.PutUint16(b[1:], uint16(n))
		return b
	}
	cborInt := func(v int64) []byte {
		if v >= 0 {
			return cborHead(0, uint64(v))
		}
		return cborHead(1, uint64(-1-v))
	}
	cborBytes := func(b []byte) []byte { return append(cborHead(2, uint64(len(b))), b...) }
	cborText := func(s string) []byte { return append(cborHead(3, uint64(len(s))), s...) }

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	credID := []byte("api-test-cred-id-999")
	credIDB64 := base64.RawURLEncoding.EncodeToString(credID)

	// Register begin
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/passkey/register/begin", map[string]any{})
	var regOpts struct {
		Challenge string `json:"challenge"`
		RP        struct {
			ID string `json:"id"`
		} `json:"rp"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&regOpts)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || regOpts.Challenge == "" {
		t.Fatalf("register/begin status=%d ch=%q", resp.StatusCode, regOpts.Challenge)
	}

	x, y := make([]byte, 32), make([]byte, 32)
	priv.X.FillBytes(x)
	priv.Y.FillBytes(y)
	var cose []byte
	cose = append(cose, cborHead(5, 5)...)
	cose = append(cose, cborInt(1)...)
	cose = append(cose, cborInt(2)...)
	cose = append(cose, cborInt(3)...)
	cose = append(cose, cborInt(-7)...)
	cose = append(cose, cborInt(-1)...)
	cose = append(cose, cborInt(1)...)
	cose = append(cose, cborInt(-2)...)
	cose = append(cose, cborBytes(x)...)
	cose = append(cose, cborInt(-3)...)
	cose = append(cose, cborBytes(y)...)

	rpHash := sha256.Sum256([]byte(regOpts.RP.ID))
	var authData []byte
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x45) // UP | UV | AT
	authData = append(authData, 0, 0, 0, 0)
	authData = append(authData, make([]byte, 16)...)
	lenBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBuf, uint16(len(credID)))
	authData = append(authData, lenBuf...)
	authData = append(authData, credID...)
	authData = append(authData, cose...)

	var att []byte
	att = append(att, cborHead(5, 2)...)
	att = append(att, cborText("fmt")...)
	att = append(att, cborText("none")...)
	att = append(att, cborText("authData")...)
	att = append(att, cborBytes(authData)...)

	cdRegRaw, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": regOpts.Challenge,
		"origin":    ts.URL,
	})

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/passkey/register/finish", map[string]any{
		"label": "iPhone Face ID",
		"id":    credIDB64,
		"rawId": credIDB64,
		"response": map[string]string{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(cdRegRaw),
			"attestationObject": base64.RawURLEncoding.EncodeToString(att),
		},
	})
	var created domain.PasskeySummary
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || created.ID == "" || created.Label != "iPhone Face ID" {
		t.Fatalf("register/finish status=%d created=%+v", resp.StatusCode, created)
	}

	// auth/status should now advertise passkey login
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/auth/status", nil)
	_ = json.NewDecoder(resp.Body).Decode(&status)
	resp.Body.Close()
	if !status.PasskeyLoginAvailable {
		t.Fatal("expected passkey_login_available=true after registering passkey")
	}

	// Update lock prefs
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/auth/lock-prefs", auth.AppLockPrefs{
		Enabled:                 true,
		TimeoutMinutes:          0,
		RequireOnLaunch:         true,
		PrivacyBlurOnBackground: true,
	})
	var savedPrefs auth.AppLockPrefs
	_ = json.NewDecoder(resp.Body).Decode(&savedPrefs)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !savedPrefs.Enabled || savedPrefs.TimeoutMinutes != 0 {
		t.Fatalf("lock-prefs status=%d prefs=%+v", resp.StatusCode, savedPrefs)
	}

	// Verify independent per-device lock-prefs across phone vs desktop sessions
	deskJar, _ := cookiejar.New(nil)
	deskClient := &http.Client{Transport: ts.Client().Transport, Jar: deskJar}
	resp = doReq(t, deskClient, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "adam",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("desktop login status=%d", resp.StatusCode)
	}
	resp = doReq(t, deskClient, http.MethodPut, ts.URL+"/api/v1/auth/lock-prefs", map[string]any{
		"enabled":                    false,
		"timeout_minutes":            15,
		"require_on_launch":          false,
		"privacy_blur_on_background": false,
		"scope":                      "device",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("desktop lock-prefs PUT status=%d", resp.StatusCode)
	}

	// Phone session still has enabled=true, privacy_blur_on_background=true, scope=device
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/auth/passkey/status", nil)
	var phoneStatus struct {
		LockPrefs auth.AppLockPrefs `json:"lock_prefs"`
		Scope     string            `json:"lock_prefs_scope"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&phoneStatus)
	resp.Body.Close()
	if !phoneStatus.LockPrefs.Enabled || !phoneStatus.LockPrefs.PrivacyBlurOnBackground || phoneStatus.Scope != "device" {
		t.Fatalf("unexpected phone lock status: %+v", phoneStatus)
	}

	// Desktop session has enabled=false, privacy_blur_on_background=false, scope=device
	resp = doReq(t, deskClient, http.MethodGet, ts.URL+"/api/v1/auth/passkey/status", nil)
	var deskStatus struct {
		LockPrefs auth.AppLockPrefs `json:"lock_prefs"`
		Scope     string            `json:"lock_prefs_scope"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&deskStatus)
	resp.Body.Close()
	if deskStatus.LockPrefs.Enabled || deskStatus.LockPrefs.PrivacyBlurOnBackground || deskStatus.Scope != "device" {
		t.Fatalf("unexpected desktop lock status: %+v", deskStatus)
	}

	// Resetting desktop back to default restores scope=default
	resp = doReq(t, deskClient, http.MethodPut, ts.URL+"/api/v1/auth/lock-prefs", map[string]any{
		"reset_to_default": true,
	})
	var resetOut struct {
		Scope string `json:"scope"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&resetOut)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resetOut.Scope != "default" {
		t.Fatalf("expected reset scope=default, code=%d out=%+v", resp.StatusCode, resetOut)
	}

	signAssertion := func(challenge, rpID string) map[string]any {
		cdRaw, _ := json.Marshal(map[string]any{
			"type":      "webauthn.get",
			"challenge": challenge,
			"origin":    ts.URL,
		})
		hashRP := sha256.Sum256([]byte(rpID))
		var ad []byte
		ad = append(ad, hashRP[:]...)
		ad = append(ad, 0x05, 0, 0, 0, 0) // UP | UV, signCount=0 (iCloud Keychain)
		cdH := sha256.Sum256(cdRaw)
		signed := append(append([]byte{}, ad...), cdH[:]...)
		dig := sha256.Sum256(signed)
		sig, _ := ecdsa.SignASN1(rand.Reader, priv, dig[:])
		return map[string]any{
			"id":    credIDB64,
			"rawId": credIDB64,
			"response": map[string]string{
				"clientDataJSON":    base64.RawURLEncoding.EncodeToString(cdRaw),
				"authenticatorData": base64.RawURLEncoding.EncodeToString(ad),
				"signature":         base64.RawURLEncoding.EncodeToString(sig),
			},
		}
	}

	// Unlock with passkey
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/passkey/unlock/begin", map[string]any{})
	var unlockOpts struct {
		Challenge string `json:"challenge"`
		RPID      string `json:"rpId"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&unlockOpts)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unlock/begin status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/passkey/unlock/finish", signAssertion(unlockOpts.Challenge, unlockOpts.RPID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unlock/finish status=%d", resp.StatusCode)
	}

	// Password fallback unlock
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/unlock-password", map[string]string{"password": "wrong"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong unlock password, got %d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/unlock-password", map[string]string{"password": "securepassword123"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid unlock password, got %d", resp.StatusCode)
	}

	// Logout and sign back in passwordlessly
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/logout", map[string]any{})
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/passkey/login/begin", map[string]any{})
	var loginOpts struct {
		Challenge string `json:"challenge"`
		RPID      string `json:"rpId"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginOpts)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login/begin status=%d", resp.StatusCode)
	}
	loginAssertion := signAssertion(loginOpts.Challenge, loginOpts.RPID)
	loginAssertion["response"].(map[string]string)["userHandle"] = "dXNlci1oYW5kbGU"
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/passkey/login/finish", loginAssertion)
	var loggedIn domain.User
	_ = json.NewDecoder(resp.Body).Decode(&loggedIn)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || loggedIn.Username != "adam" {
		t.Fatalf("login/finish status=%d user=%+v", resp.StatusCode, loggedIn)
	}

	// Delete passkey
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/auth/passkey/"+created.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete passkey status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/auth/status", nil)
	_ = json.NewDecoder(resp.Body).Decode(&status)
	resp.Body.Close()
	if status.PasskeyLoginAvailable {
		t.Fatal("expected passkey_login_available=false after deleting last passkey")
	}
}

func TestRetirementPlannerEndpoints(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "retirement.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(t.Context())

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, syncsvc.NewService(st, cipher, nil, nil, nil), nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Setup owner
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "planner",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("setup status=%d", resp.StatusCode)
	}

	// Seed investment accounts (taxable, 401k, roth IRA)
	err = st.CreateAccount(t.Context(), &domain.Account{
		Name:                "Taxable Brokerage",
		Type:                "investment",
		Subtype:             "brokerage",
		Currency:            "USD",
		CurrentBalanceCents: 150_000_00,
		IncludeInNetWorth:   true,
	})
	if err != nil {
		t.Fatalf("CreateAccount taxable: %v", err)
	}
	err = st.CreateAccount(t.Context(), &domain.Account{
		Name:                "Employer 401k",
		Type:                "investment",
		Subtype:             "401k",
		Currency:            "USD",
		CurrentBalanceCents: 250_000_00,
		IncludeInNetWorth:   true,
	})
	if err != nil {
		t.Fatalf("CreateAccount 401k: %v", err)
	}
	err = st.CreateAccount(t.Context(), &domain.Account{
		Name:                "Roth IRA",
		Type:                "investment",
		Subtype:             "roth_ira",
		Currency:            "USD",
		CurrentBalanceCents: 80_000_00,
		IncludeInNetWorth:   true,
	})
	if err != nil {
		t.Fatalf("CreateAccount roth: %v", err)
	}

	// 1. GET /retirement/plan
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/retirement/plan", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /retirement/plan status=%d", resp.StatusCode)
	}
	var planResp struct {
		Saved    bool           `json:"saved"`
		Profile  map[string]any `json:"profile"`
		Snapshot map[string]any `json:"snapshot"`
		Plan     map[string]any `json:"plan"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&planResp); err != nil {
		t.Fatalf("decode plan response: %v", err)
	}
	resp.Body.Close()
	if planResp.Saved {
		t.Fatalf("expected saved=false initially")
	}
	if inv, _ := planResp.Snapshot["investable_total_cents"].(float64); int64(inv) != 480_000_00 {
		t.Fatalf("expected investable_total_cents=48000000, got %v", planResp.Snapshot["investable_total_cents"])
	}
	years, _ := planResp.Plan["years"].([]any)
	if len(years) == 0 {
		t.Fatalf("expected non-empty projection years")
	}
	sens, _ := planResp.Plan["sensitivities"].([]any)
	if len(sens) == 0 {
		t.Fatalf("expected non-empty sensitivity scenarios")
	}

	// 2. PUT /retirement/profile persists custom values
	prof := planResp.Profile
	prof["current_age"] = 42
	prof["retirement_age"] = 62
	prof["life_expectancy_age"] = 93
	prof["filing_status"] = "mfj"
	prof["annual_gross_income_cents"] = 240_000_00
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/retirement/profile", prof)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /retirement/profile status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	// Verify round-trip
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/retirement/plan", nil)
	if err := json.NewDecoder(resp.Body).Decode(&planResp); err != nil {
		t.Fatalf("decode reloaded plan: %v", err)
	}
	resp.Body.Close()
	if !planResp.Saved {
		t.Fatalf("expected saved=true after PUT")
	}
	if age, _ := planResp.Profile["current_age"].(float64); int(age) != 42 {
		t.Fatalf("expected persisted current_age=42, got %v", age)
	}

	// 3. POST /retirement/evaluate runs without overwriting saved profile
	evalProf := map[string]any{}
	for k, v := range prof {
		evalProf[k] = v
	}
	evalProf["current_age"] = 50
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/retirement/evaluate", evalProf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /retirement/evaluate status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	// Reject invalid inputs
	for name, patch := range map[string]map[string]any{
		"bad_age":    {"current_age": 10},
		"bad_dob":    {"birth_date": "1990-99-99"},
		"bad_infl":   {"inflation_pct": 99},
		"bad_status": {"filing_status": "bogus"},
	} {
		bad := map[string]any{}
		for k, v := range prof {
			bad[k] = v
		}
		for k, v := range patch {
			bad[k] = v
		}
		resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/retirement/evaluate", bad)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", name, resp.StatusCode)
		}
	}

	// Test linked mortgage terms round-trip + GET /mortgage/profiles + rich retirement evaluation
	mortAcc := &domain.Account{
		Name:                "Home Mortgage",
		Type:                "loan",
		Subtype:             "mortgage",
		Currency:            "USD",
		CurrentBalanceCents: -350_000_00,
		OwnershipPct:        100,
		IncludeInNetWorth:   true,
	}
	if err := st.CreateAccount(t.Context(), mortAcc); err != nil {
		t.Fatalf("CreateAccount mortgage: %v", err)
	}
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/mortgage/profile/"+mortAcc.ID, map[string]any{
		"interest_rate_pct":    3.75,
		"monthly_pi_cents":     195_000,
		"monthly_escrow_cents": 45_000,
		"remaining_months":     300,
		"origination_date":     "2021-12-01",
		"maturity_date":        "2051-12-01",
		"loan_type":            "fixed",
		"lender_name":          "Test Lender",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT mortgage profile status=%d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/mortgage/profiles", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /mortgage/profiles status=%d", resp.StatusCode)
	}
	var mpResp struct {
		Profiles map[string]mortgage.Profile `json:"profiles"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&mpResp)
	resp.Body.Close()
	if mpResp.Profiles[mortAcc.ID].InterestRatePct != 3.75 || mpResp.Profiles[mortAcc.ID].MonthlyEscrowCents != 45_000 {
		t.Fatalf("unexpected /mortgage/profiles response: %+v", mpResp.Profiles)
	}

	// Rich retirement payload with birthday, partner, children, milestones, healthcare, glide path, SS haircut & 0% state tax
	richProf := map[string]any{}
	for k, v := range prof {
		richProf[k] = v
	}
	richProf["birth_date"] = "1986-04-15"
	richProf["retirement_age"] = 58
	richProf["has_partner"] = true
	richProf["partner_birth_date"] = "1988-08-20"
	richProf["partner_working"] = true
	richProf["pre_medicare_healthcare_monthly_cents"] = 110_000
	richProf["social_security_haircut_pct"] = 20
	richProf["retirement_state_tax_rate_pct"] = 0
	richProf["enable_glide_path"] = true
	richProf["glide_start_years_before"] = 8
	richProf["retirement_target_return_pct"] = 6.0
	richProf["retirement_target_vol_pct"] = 9.0
	richProf["children"] = []map[string]any{
		{"id": "c1", "name": "Maya", "birth_date": "2021-07-01", "include_college": true},
	}
	richProf["milestones"] = []map[string]any{
		{"id": "ms1", "label": "Downsize", "age": 65, "amount_cents": 150_000_00},
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/retirement/evaluate", richProf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST rich retirement evaluate status=%d", resp.StatusCode)
	}
	var richOut struct {
		Snapshot map[string]any `json:"snapshot"`
		Plan     map[string]any `json:"plan"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&richOut)
	resp.Body.Close()
	if morts, _ := richOut.Snapshot["mortgages"].([]any); len(morts) != 1 {
		t.Fatalf("expected 1 mortgage in snapshot, got %v", richOut.Snapshot["mortgages"])
	}
	if richOut.Plan["early_retirement_bridge"] == nil || richOut.Plan["children_summary"] == nil {
		t.Fatalf("expected early_retirement_bridge and children_summary in rich plan output")
	}

	// 4. Locked session returns 423
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/lock", map[string]any{})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("lock status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/retirement/plan", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusLocked {
		t.Fatalf("expected 423 Locked when session is locked, got %d", resp.StatusCode)
	}
}

func TestInvestorAnalyticsAndTaxProfileAPI(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "inv_analytics.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(t.Context()); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	authSvc := auth.NewService(st, false, "")
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Setup owner
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "investor",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d", resp.StatusCode)
	}

	// Save a retirement profile first to verify sync_retirement
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/retirement/plan", nil)
	var retGet struct {
		Profile map[string]any `json:"profile"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&retGet); err != nil {
		t.Fatalf("decode retirement plan: %v", err)
	}
	resp.Body.Close()
	retGet.Profile["state_tax_rate_pct"] = 5.0
	retGet.Profile["filing_status"] = "single"
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/retirement/profile", retGet.Profile)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save retirement profile status = %d", resp.StatusCode)
	}

	// GET default tax profile (should seed 5.0% override & single from retirement profile)
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/tax-profile", nil)
	var tpResp struct {
		Profile  map[string]any `json:"profile"`
		Saved    bool           `json:"saved"`
		Resolved map[string]any `json:"resolved"`
		States   []any          `json:"states"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tpResp); err != nil {
		t.Fatalf("decode tax profile: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(tpResp.States) != 51 || tpResp.Saved {
		t.Fatalf("unexpected GET /tax-profile status=%d states=%d saved=%v", resp.StatusCode, len(tpResp.States), tpResp.Saved)
	}
	if tpResp.Resolved["effective_state_rate_pct"] != 5.0 {
		t.Fatalf("expected seeded state rate 5.0, got %v", tpResp.Resolved["effective_state_rate_pct"])
	}

	// PUT CA tax profile with default sync_retirement=true
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/tax-profile", map[string]any{
		"state_code":                   "CA",
		"filing_status":                "mfj",
		"federal_marginal_pct":         24.0,
		"long_term_cap_gains_pct":      15.0,
		"treasury_yield_benchmark_pct": 4.2,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT CA tax profile status=%d", resp.StatusCode)
	}

	// Verify retirement profile synced to CA (13.3%, mfj)
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/retirement/plan", nil)
	var retSynced struct {
		Profile map[string]any `json:"profile"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&retSynced)
	resp.Body.Close()
	if retSynced.Profile["state_tax_rate_pct"] != 13.3 || retSynced.Profile["filing_status"] != "mfj" {
		t.Fatalf("expected retirement synced to CA 13.3 mfj, got %v %v", retSynced.Profile["state_tax_rate_pct"], retSynced.Profile["filing_status"])
	}

	// Create taxable brokerage and Roth IRA accounts
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Taxable Brokerage", "type": "investment", "subtype": "brokerage", "current_balance_cents": 15_000_000,
	})
	var taxAcc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&taxAcc)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Roth IRA", "type": "investment", "subtype": "roth", "current_balance_cents": 5_000_000,
	})
	var rothAcc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&rothAcc)
	resp.Body.Close()

	today := domain.TodayISO()
	tenDaysAgo := time.Now().UTC().AddDate(0, 0, -10).Format("2006-01-02")
	sixMonthsAgo := time.Now().UTC().AddDate(0, -6, 0).Format("2006-01-02")

	// Add holdings: taxable SPAXX cash sweep ($100k), taxable VTI loss ($8k mv / $10k basis), Roth VTI ($5k)
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id": taxAcc.ID, "ticker": "SPAXX", "security_name": "Fidelity Gov Money Market",
		"security_type": "cash", "asset_class": "cash", "snapshot_date": today,
		"quantity_micros": 100_000_000_000, "market_value_cents": 10_000_000, "cost_basis_cents": 10_000_000,
	})
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id": taxAcc.ID, "ticker": "VTI", "security_name": "Vanguard Total Stock Market",
		"security_type": "etf", "asset_class": "us_equity", "snapshot_date": today,
		"quantity_micros": 30_000_000, "market_value_cents": 800_000, "cost_basis_cents": 1_000_000,
	})
	var vtiTax domain.HoldingView
	_ = json.NewDecoder(resp.Body).Decode(&vtiTax)
	resp.Body.Close()

	// Earlier snapshot for holding-detail chart
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id": taxAcc.ID, "ticker": "VTI", "security_name": "Vanguard Total Stock Market",
		"security_type": "etf", "asset_class": "us_equity", "snapshot_date": sixMonthsAgo,
		"quantity_micros": 30_000_000, "market_value_cents": 750_000, "cost_basis_cents": 1_000_000,
	})
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id": rothAcc.ID, "ticker": "VTI", "security_name": "Vanguard Total Stock Market",
		"security_type": "etf", "asset_class": "us_equity", "snapshot_date": today,
		"quantity_micros": 18_000_000, "market_value_cents": 500_000, "cost_basis_cents": 500_000,
	})
	resp.Body.Close()

	// Log IRA wash-sale DRIP purchase of VTI 10 days ago + older taxable buy
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/transactions", map[string]any{
		"account_id": rothAcc.ID, "security_id": vtiTax.SecurityID, "date": tenDaysAgo,
		"subtype": "dividend", "quantity_micros": 100_000, "amount_cents": 2_500, "description": "Dividend Reinvestment VTI",
	})
	resp.Body.Close()

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/transactions", map[string]any{
		"account_id": taxAcc.ID, "security_id": vtiTax.SecurityID, "date": sixMonthsAgo,
		"subtype": "buy", "quantity_micros": 30_000_000, "amount_cents": 1_000_000, "description": "Buy VTI",
	})
	resp.Body.Close()

	// 1. Portfolio in CA: quantified cash sweep & IRA wash sale detection
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio?range=6M", nil)
	var port domain.PortfolioSummary
	if err := json.NewDecoder(resp.Body).Decode(&port); err != nil {
		t.Fatalf("decode portfolio: %v", err)
	}
	resp.Body.Close()
	if port.Analytics == nil {
		t.Fatalf("expected analytics on portfolio")
	}
	var foundCash bool
	for _, ins := range port.Analytics.TaxLocationInsights {
		if ins.Category == "cash_sweep" && ins.Comparison != nil && ins.Comparison.StateTaxSavingsCents > 0 {
			foundCash = true
		}
	}
	if !foundCash {
		t.Fatalf("expected CA quantified cash_sweep insight, got %+v", port.Analytics.TaxLocationInsights)
	}
	if len(port.Analytics.TaxLossCandidates) != 1 || !port.Analytics.TaxLossCandidates[0].WashSaleInIRA {
		t.Fatalf("expected 1 TLH candidate with WashSaleInIRA=true, got %+v", port.Analytics.TaxLossCandidates)
	}

	// 2. Switch to TX: state tax savings on cash sweep disappears
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/tax-profile", map[string]any{
		"state_code": "TX", "filing_status": "mfj", "federal_marginal_pct": 24.0,
		"long_term_cap_gains_pct": 15.0, "treasury_yield_benchmark_pct": 4.2, "sync_retirement": false,
	})
	resp.Body.Close()
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio?range=6M", nil)
	var portTX domain.PortfolioSummary
	_ = json.NewDecoder(resp.Body).Decode(&portTX)
	resp.Body.Close()
	for _, ins := range portTX.Analytics.TaxLocationInsights {
		if ins.Category == "cash_sweep" && ins.Comparison != nil && ins.Comparison.StateTaxSavingsCents > 0 {
			t.Fatalf("TX should have 0 state tax savings, got %+v", ins.Comparison)
		}
	}

	// 3. Holding Detail endpoint
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/holding-detail?ticker=VTI&range=1Y", nil)
	var hd domain.HoldingDetail
	if err := json.NewDecoder(resp.Body).Decode(&hd); err != nil {
		t.Fatalf("decode holding-detail: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(hd.AccountBreakdown) != 2 || len(hd.Snapshots) < 2 || !hd.WashSaleInIRA {
		t.Fatalf("unexpected holding detail: status=%d accts=%d snaps=%d ira=%v", resp.StatusCode, len(hd.AccountBreakdown), len(hd.Snapshots), hd.WashSaleInIRA)
	}

	// 4. Activity filter endpoint
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/activity?range=1M&subtype=dividend", nil)
	var actResp struct {
		Transactions []domain.InvestmentTransactionView `json:"transactions"`
		Summary      domain.InvestmentActivitySummary   `json:"summary"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&actResp); err != nil {
		t.Fatalf("decode activity: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(actResp.Transactions) != 1 || actResp.Summary.DividendsCents != 2_500 {
		t.Fatalf("unexpected activity filter result: status=%d len=%d sum=%+v", resp.StatusCode, len(actResp.Transactions), actResp.Summary)
	}

	// 5. Expense ratio override endpoint
	ov := 0.35
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/investments/expense-ratio", map[string]any{
		"security_id": vtiTax.SecurityID, "ticker": "VTI", "expense_ratio_pct": ov,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT expense-ratio status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/holding-detail?security_id="+vtiTax.SecurityID, nil)
	var hdOv domain.HoldingDetail
	_ = json.NewDecoder(resp.Body).Decode(&hdOv)
	resp.Body.Close()
	if hdOv.ExpenseRatioPct == nil || *hdOv.ExpenseRatioPct != 0.35 || hdOv.ExpenseRatioSource != "override" {
		t.Fatalf("expected ER override 0.35, got %v %q", hdOv.ExpenseRatioPct, hdOv.ExpenseRatioSource)
	}

	// 6. Dashboard missing_info drops missing_state once a state is configured
	st2, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "dash_missing.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st2.Close() }()
	authSvc2 := auth.NewService(st2, false, "")
	srv2 := NewServer(st2, authSvc2, nil, nil, nil, ServerOptions{DataDir: t.TempDir()})
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	jar2, _ := cookiejar.New(nil)
	client2 := &http.Client{Jar: jar2}
	resp = doReq(t, client2, http.MethodPost, ts2.URL+"/api/v1/auth/setup", map[string]string{
		"username": "dashowner",
		"password": "securepassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup2 status = %d", resp.StatusCode)
	}

	resp = doReq(t, client2, http.MethodPost, ts2.URL+"/api/v1/accounts", map[string]any{
		"name": "Checking", "type": "depository", "subtype": "checking", "current_balance_cents": 100_000,
	})
	resp.Body.Close()

	resp = doReq(t, client2, http.MethodGet, ts2.URL+"/api/v1/dashboard", nil)
	var dashBefore domain.DashboardSummary
	if err := json.NewDecoder(resp.Body).Decode(&dashBefore); err != nil {
		t.Fatalf("decode dashboard before: %v", err)
	}
	resp.Body.Close()
	hasMissingState := false
	for _, mi := range dashBefore.MissingInfo {
		if mi.ID == "missing_state" {
			hasMissingState = true
		}
	}
	if !hasMissingState {
		t.Fatalf("expected missing_state on dashboard before setting state, got %+v", dashBefore.MissingInfo)
	}

	resp = doReq(t, client2, http.MethodPut, ts2.URL+"/api/v1/tax-profile", map[string]any{
		"state_code": "CA", "filing_status": "mfj", "federal_marginal_pct": 24.0, "long_term_cap_gains_pct": 15.0, "treasury_yield_benchmark_pct": 4.2,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT tax-profile CA status=%d", resp.StatusCode)
	}

	resp = doReq(t, client2, http.MethodGet, ts2.URL+"/api/v1/dashboard", nil)
	var dashAfter domain.DashboardSummary
	if err := json.NewDecoder(resp.Body).Decode(&dashAfter); err != nil {
		t.Fatalf("decode dashboard after: %v", err)
	}
	resp.Body.Close()
	for _, mi := range dashAfter.MissingInfo {
		if mi.ID == "missing_state" {
			t.Fatalf("expected missing_state cleared after setting CA, got %+v", dashAfter.MissingInfo)
		}
	}
}

func doBearerReq(t *testing.T, client *http.Client, method, url, token string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("client.Do %s %s: %v", method, url, err)
	}
	return resp
}

func TestMetaAndDeviceTokenAuthFlow(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "device_api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedDefaultCategories(t.Context()); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x33}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:  cipher,
		DataDir: t.TempDir(),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	plainClient := &http.Client{}
	ownerJar, _ := cookiejar.New(nil)
	ownerClient := &http.Client{Jar: ownerJar}
	memberJar, _ := cookiejar.New(nil)
	memberClient := &http.Client{Jar: memberJar}

	// 1. GET /api/v1/meta is public and returns the exact contract.
	resp := doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/meta", "", nil)
	var meta struct {
		App              string   `json:"app"`
		APIVersion       string   `json:"api_version"`
		MinMobileVersion string   `json:"min_mobile_version"`
		Features         []string `json:"features"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || meta.App != "cashcache" || meta.APIVersion != "v1" || meta.MinMobileVersion != "0.1.0" {
		t.Fatalf("unexpected meta status=%d body=%+v", resp.StatusCode, meta)
	}
	wantFeatures := "device_tokens,passkeys,push,investments,retirement,plaid,simplefin"
	if got := strings.Join(meta.Features, ","); got != wantFeatures {
		t.Fatalf("meta features = %q, want %q", got, wantFeatures)
	}

	// 2. Setup owner and create member.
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
	resp = doReq(t, memberClient, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "member",
		"password": "memberpassword123",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login member status=%d", resp.StatusCode)
	}

	// 3. Validation errors on device login (no X-Requested-With header required).
	resp = doBearerReq(t, plainClient, http.MethodPost, ts.URL+"/api/v1/auth/device/login", "", map[string]string{
		"username":    "owner",
		"password":    "ownerpassword123",
		"device_name": "Bad Platform",
		"platform":    "windows",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid platform, got %d", resp.StatusCode)
	}
	resp = doBearerReq(t, plainClient, http.MethodPost, ts.URL+"/api/v1/auth/device/login", "", map[string]string{
		"username":    "owner",
		"password":    "wrong-password",
		"device_name": "iPhone 16 Pro",
		"platform":    "ios",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 bad password, got %d", resp.StatusCode)
	}

	// 4. Successful device login (no X-Requested-With, no cookies).
	type deviceResp struct {
		ID         string  `json:"id"`
		DeviceName string  `json:"device_name"`
		Platform   string  `json:"platform"`
		LastUsedAt *string `json:"last_used_at"`
		ExpiresAt  string  `json:"expires_at"`
		CreatedAt  string  `json:"created_at"`
		Current    bool    `json:"current"`
	}
	loginDevice := func(username, password, totp, name, platform string) (string, deviceResp, int, map[string]any) {
		body := map[string]string{
			"username":    username,
			"password":    password,
			"device_name": name,
			"platform":    platform,
		}
		if totp != "" {
			body["totp_code"] = totp
		}
		r := doBearerReq(t, plainClient, http.MethodPost, ts.URL+"/api/v1/auth/device/login", "", body)
		defer r.Body.Close()
		var raw map[string]any
		rawBytes, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(rawBytes, &raw)
		if r.StatusCode != http.StatusOK {
			return "", deviceResp{}, r.StatusCode, raw
		}
		var parsed struct {
			Token  string     `json:"token"`
			Device deviceResp `json:"device"`
		}
		if err := json.Unmarshal(rawBytes, &parsed); err != nil {
			t.Fatalf("unmarshal device login: %v", err)
		}
		return parsed.Token, parsed.Device, r.StatusCode, raw
	}

	tok1, dev1, status, raw1 := loginDevice("owner", "ownerpassword123", "", "iPhone 16 Pro", "ios")
	if status != http.StatusOK || tok1 == "" || dev1.ID == "" || dev1.Platform != "ios" || dev1.DeviceName != "iPhone 16 Pro" {
		t.Fatalf("device login 1 failed status=%d raw=%v", status, raw1)
	}
	if _, exists := raw1["device"].(map[string]any)["last_used_at"]; !exists || dev1.LastUsedAt != nil {
		t.Fatalf("expected device.last_used_at to be JSON null on login, got %v", raw1["device"])
	}

	tok2, dev2, status, _ := loginDevice("owner", "ownerpassword123", "", "Pixel 9", "android")
	if status != http.StatusOK || tok2 == "" || dev2.ID == "" {
		t.Fatalf("device login 2 failed status=%d", status)
	}

	// 5. Mutating API call with Bearer token (and NO X-Requested-With) succeeds.
	resp = doBearerReq(t, plainClient, http.MethodPost, ts.URL+"/api/v1/accounts", tok1, map[string]any{
		"name":                  "Mobile Checking",
		"type":                  "depository",
		"subtype":               "checking",
		"current_balance_cents": 100000,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating account via Bearer without CSRF header, got %d", resp.StatusCode)
	}

	// 6. GET /api/v1/auth/devices works with Bearer (marks current=true) and cookie (marks current=false).
	resp = doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/auth/devices", tok1, nil)
	var listRes struct {
		Devices []deviceResp `json:"devices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listRes); err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(listRes.Devices) != 2 {
		t.Fatalf("expected 2 devices, got status=%d len=%d", resp.StatusCode, len(listRes.Devices))
	}
	for _, d := range listRes.Devices {
		if d.ID == dev1.ID {
			if !d.Current || d.LastUsedAt == nil {
				t.Fatalf("expected dev1 current=true and last_used_at populated, got %+v", d)
			}
		} else if d.ID == dev2.ID {
			if d.Current {
				t.Fatalf("expected dev2 current=false, got %+v", d)
			}
		}
	}

	resp = doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/auth/devices", nil)
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	for _, d := range listRes.Devices {
		if d.Current {
			t.Fatalf("expected cookie caller to see current=false for all devices, got %+v", d)
		}
	}

	// 7. Member cannot delete owner's device token.
	resp = doReq(t, memberClient, http.MethodDelete, ts.URL+"/api/v1/auth/devices/"+dev1.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 deleting another user's device, got %d", resp.StatusCode)
	}

	// 8. Device logout rejects cookie-only (401), succeeds with Bearer (200), and immediately revokes token.
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/device/logout", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on device/logout with cookie only, got %d", resp.StatusCode)
	}
	resp = doBearerReq(t, plainClient, http.MethodPost, ts.URL+"/api/v1/auth/device/logout", tok1, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on device/logout with Bearer, got %d", resp.StatusCode)
	}
	resp = doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/auth/me", tok1, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after device logout, got %d", resp.StatusCode)
	}

	// 9. Owner deletes dev2 via cookie session.
	resp = doReq(t, ownerClient, http.MethodDelete, ts.URL+"/api/v1/auth/devices/"+dev2.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting own device via cookie, got %d", resp.StatusCode)
	}
	resp = doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/auth/me", tok2, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after deleting device, got %d", resp.StatusCode)
	}

	// 10. TOTP-enabled user requires totp_code on device login.
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/totp/setup", nil)
	var totpSetup struct {
		Secret string `json:"secret"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&totpSetup)
	resp.Body.Close()
	step := uint64(time.Now().UTC().Unix() / 30)
	code, err := auth.ComputeTOTP(totpSetup.Secret, step)
	if err != nil {
		t.Fatalf("ComputeTOTP: %v", err)
	}
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/totp/enable", map[string]string{
		"password": "ownerpassword123",
		"code":     code,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("enable TOTP status=%d", resp.StatusCode)
	}

	_, _, status, rawTOTP := loginDevice("owner", "ownerpassword123", "", "iPad", "ios")
	if status != http.StatusUnauthorized || rawTOTP["totp_required"] != true || rawTOTP["error"] != "two-factor authentication code required" {
		t.Fatalf("expected 401 totp_required=true, got status=%d raw=%v", status, rawTOTP)
	}
	nextCode, err := auth.ComputeTOTP(totpSetup.Secret, step+1)
	if err != nil {
		t.Fatalf("ComputeTOTP next: %v", err)
	}
	tok3, _, status, raw3 := loginDevice("owner", "ownerpassword123", nextCode, "iPad", "ios")
	if status != http.StatusOK || tok3 == "" {
		t.Fatalf("expected device login with TOTP to succeed, got status=%d raw=%v", status, raw3)
	}

	// 11. Password change revokes and evicts all user device tokens.
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/password", map[string]string{
		"current_password": "ownerpassword123",
		"new_password":     "ownernewpass456",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("password change status=%d", resp.StatusCode)
	}
	resp = doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/auth/me", tok3, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on device token after password change, got %d", resp.StatusCode)
	}

	// 12. Deleting a user revokes and evicts their cached device token immediately.
	memberUser, err := st.GetUserByUsername(t.Context(), "member")
	if err != nil {
		t.Fatalf("GetUserByUsername member: %v", err)
	}
	memberTok, _, status, _ := loginDevice("member", "memberpassword123", "", "Member Phone", "other")
	if status != http.StatusOK || memberTok == "" {
		t.Fatalf("member device login failed status=%d", status)
	}
	// Warm the in-memory device cache.
	resp = doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/auth/me", memberTok, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 warming member device cache, got %d", resp.StatusCode)
	}
	resp = doReq(t, ownerClient, http.MethodDelete, ts.URL+"/api/v1/users/"+memberUser.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete member status=%d", resp.StatusCode)
	}
	resp = doBearerReq(t, plainClient, http.MethodGet, ts.URL+"/api/v1/auth/me", memberTok, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on deleted user's cached device token, got %d", resp.StatusCode)
	}
}

func TestMarketQuotesAndBenchmarkAPI(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "market_api.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	_ = st.SeedDefaultCategories(ctx)

	base := time.Now().UTC().Truncate(24 * time.Hour)
	stubYahoo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sym := strings.TrimPrefix(r.URL.Path, "/v8/finance/chart/")
		var closes []float64
		var name, instType string
		switch strings.ToUpper(sym) {
		case "^GSPC":
			closes = []float64{5000, 5050, 5100, 5150, 5200, 5250, 5300, 5350, 5400, 5450, 5500}
			name, instType = "S&P 500", "INDEX"
		case "VTI":
			closes = []float64{250, 255, 260, 265, 270, 275, 280, 285, 290, 295, 300}
			name, instType = "Vanguard Total Stock Market ETF", "ETF"
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		ts := make([]int64, len(closes))
		for i := range closes {
			ts[i] = base.AddDate(0, 0, -(len(closes)-1-i)*2).Unix()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"chart": map[string]any{
				"result": []map[string]any{{
					"meta": map[string]any{
						"currency":             "USD",
						"symbol":               strings.ToUpper(sym),
						"shortName":            name,
						"instrumentType":       instType,
						"exchangeTimezoneName": "America/New_York",
						"regularMarketPrice":   closes[len(closes)-1],
						"previousClose":        closes[len(closes)-2],
						"regularMarketTime":    ts[len(ts)-1],
					},
					"timestamp": ts,
					"indicators": map[string]any{
						"quote":    []map[string]any{{"close": closes}},
						"adjclose": []map[string]any{{"adjclose": closes}},
					},
				}},
			},
		})
	}))
	defer stubYahoo.Close()

	mdSvc := marketdata.NewService(st, nil, true)
	mdSvc.SetBaseURL(stubYahoo.URL)
	mdSvc.SetManualCooldown(0)

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:     cipher,
		DataDir:    t.TempDir(),
		MarketData: mdSvc,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "investor", "password": "securepassword123",
	})
	resp.Body.Close()

	// Create manual brokerage account.
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name": "Manual Brokerage", "type": "investment", "subtype": "brokerage", "current_balance_cents": 250000,
	})
	var acc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&acc)
	resp.Body.Close()

	// 1. Lookup quote.
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/quotes/lookup?symbol=vti", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("lookup status=%d", resp.StatusCode)
	}
	var q domain.QuoteLookupResult
	_ = json.NewDecoder(resp.Body).Decode(&q)
	resp.Body.Close()
	if q.Symbol != "VTI" || q.PriceMicros != 300_000_000 {
		t.Fatalf("unexpected quote: %+v", q)
	}

	// Reject invalid symbol.
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/quotes/lookup?symbol=CASH", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid symbol CASH, got %d", resp.StatusCode)
	}

	// 2. Create manual holding using price_micros only (market_value_cents omitted -> computed).
	vti := "VTI"
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id":      acc.ID,
		"ticker":          vti,
		"security_name":   q.Name,
		"security_type":   q.SecurityType,
		"asset_class":     q.AssetClass,
		"snapshot_date":   "2026-12-01",
		"quantity_micros": 10_000_000,
		"price_micros":    250_000_000,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create holding status=%d", resp.StatusCode)
	}
	var created domain.HoldingView
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if created.MarketValueCents != 250000 {
		t.Fatalf("expected computed market value 250000, got %d", created.MarketValueCents)
	}

	// 3. Refresh quotes -> updates manual holding + balance snapshot.
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/quotes/refresh", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status=%d", resp.StatusCode)
	}
	var refRes domain.QuoteRefreshResult
	_ = json.NewDecoder(resp.Body).Decode(&refRes)
	resp.Body.Close()
	if refRes.UpdatedHoldings != 1 || refRes.UpdatedAccounts != 1 || refRes.RefreshedSymbols < 2 {
		t.Fatalf("unexpected refresh result: %+v", refRes)
	}

	// 4. Benchmark comparison against ^GSPC.
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/benchmark?benchmark=%5EGSPC&range=1M", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("benchmark status=%d", resp.StatusCode)
	}
	var bench domain.PortfolioBenchmarkResponse
	_ = json.NewDecoder(resp.Body).Decode(&bench)
	resp.Body.Close()
	if !bench.HasData || bench.AlphaPct <= 0 || len(bench.Series) < 2 {
		t.Fatalf("expected positive alpha (VTI +20%% vs ^GSPC +10%%), got %+v", bench)
	}

	// 5. Holding detail returns cached price_history without outbound calls.
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/holding-detail?ticker=VTI&range=1M", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("holding-detail status=%d", resp.StatusCode)
	}
	var detail domain.HoldingDetail
	_ = json.NewDecoder(resp.Body).Decode(&detail)
	resp.Body.Close()
	if len(detail.PriceHistory) < 2 {
		t.Fatalf("expected price_history in holding-detail, got len=%d", len(detail.PriceHistory))
	}
}

func TestCMSMarketplaceIntegrationAndHealthcareQuote(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()

	const expectedKey = "cms-owner-api-key-9876"
	mockCMS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != expectedKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/counties/by/zip/27360":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"counties": []map[string]any{
					{"fips": "37057", "name": "Davidson County", "state": "NC"},
				},
			})
		case "/api/v1/plans/search":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"plans": []map[string]any{
					{"metal_level": "Bronze", "premium": 420.0},
					{"metal_level": "Silver", "premium": 580.0},
					{"metal_level": "Silver", "premium": 610.0, "deductibles": []map[string]any{{"amount": 4500}}, "moops": []map[string]any{{"amount": 8700}}},
					{"metal_level": "Gold", "premium": 700.0},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockCMS.Close()

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	hcSvc := healthcare.NewService(st, cipher, "", nil)
	hcSvc.SetBaseURL(mockCMS.URL)
	hcSvc.SetHTTPClient(mockCMS.Client())
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{
		Cipher:     cipher,
		DataDir:    t.TempDir(),
		Healthcare: hcSvc,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ownerJar, _ := cookiejar.New(nil)
	ownerClient := &http.Client{Jar: ownerJar}
	resp := doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Create a non-owner household member
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/users", map[string]string{
		"username": "member",
		"password": "securepassword123",
		"role":     "member",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create member status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	memberJar, _ := cookiejar.New(nil)
	memberClient := &http.Client{Jar: memberJar}
	resp = doReq(t, memberClient, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "member",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// 1. Member is forbidden (403) on all owner integration routes
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/system/integrations/cms-marketplace"},
		{http.MethodPut, "/api/v1/system/integrations/cms-marketplace"},
		{http.MethodDelete, "/api/v1/system/integrations/cms-marketplace"},
		{http.MethodPost, "/api/v1/system/integrations/cms-marketplace/test"},
	} {
		resp = doReq(t, memberClient, tc.method, ts.URL+tc.path, map[string]string{"api_key": expectedKey})
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for member on %s %s, got %d", tc.method, tc.path, resp.StatusCode)
		}
	}

	// 2. Owner saves API key -> stored encrypted (sys1:), raw key never exposed
	resp = doReq(t, ownerClient, http.MethodPut, ts.URL+"/api/v1/system/integrations/cms-marketplace", map[string]string{
		"api_key": expectedKey,
	})
	var ks healthcare.KeyStatus
	_ = json.NewDecoder(resp.Body).Decode(&ks)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !ks.Configured || ks.Source != "ui" || ks.MaskedHint != "••••9876" {
		t.Fatalf("unexpected save key response: status=%d ks=%+v", resp.StatusCode, ks)
	}
	rawSetting, err := st.GetAppSetting(ctx, healthcare.SettingCMSAPIKey)
	if err != nil {
		t.Fatalf("GetAppSetting: %v", err)
	}
	if strings.Contains(rawSetting, expectedKey) || !strings.Contains(rawSetting, crypto.SystemPrefix) {
		t.Fatalf("expected sys1: encrypted key without plaintext, got %q", rawSetting)
	}

	resp = doReq(t, ownerClient, http.MethodGet, ts.URL+"/api/v1/system/integrations/cms-marketplace", nil)
	rawGet, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.Contains(string(rawGet), expectedKey) {
		t.Fatalf("GET status=%d leaked key or failed: %s", resp.StatusCode, string(rawGet))
	}

	// 3. Test endpoint verifies saved key
	resp = doReq(t, ownerClient, http.MethodPost, ts.URL+"/api/v1/system/integrations/cms-marketplace/test", map[string]string{})
	var testRes struct {
		OK           bool   `json:"ok"`
		SampleCounty string `json:"sample_county"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&testRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !testRes.OK || !strings.Contains(testRes.SampleCounty, "Davidson County") {
		t.Fatalf("unexpected test response: status=%d res=%+v", resp.StatusCode, testRes)
	}

	// 4. Member can look up quote using the owner-configured key (and it caches for evaluate)
	resp = doReq(t, memberClient, http.MethodPost, ts.URL+"/api/v1/retirement/healthcare-quote", map[string]any{
		"zip_code":      "27360",
		"force_refresh": true,
	})
	var qRes struct {
		Quote            healthcare.MarketQuote `json:"quote"`
		CMSAPIConfigured bool                   `json:"cms_api_configured"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&qRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !qRes.CMSAPIConfigured || qRes.Quote.Source != "cms_live" || qRes.Quote.Age40SilverMonthlyCents != 61000 {
		t.Fatalf("unexpected quote response: status=%d res=%+v", resp.StatusCode, qRes)
	}

	// 5. Evaluate picks up the cached CMS live quote cleanly
	resp = doReq(t, memberClient, http.MethodPost, ts.URL+"/api/v1/retirement/evaluate", map[string]any{
		"current_age":                       50,
		"retirement_age":                    55,
		"life_expectancy_age":               85,
		"filing_status":                     "single",
		"annual_gross_income_cents":         12000000,
		"annual_retirement_spend_cents":     8000000,
		"safe_withdrawal_rate_pct":          4,
		"social_security_start_age":         67,
		"inflation_pct":                     2.5,
		"custom_return_pct":                 8,
		"custom_volatility_pct":             13.5,
		"pre_medicare_healthcare_mode":      "auto",
		"pre_medicare_metal_tier":           "silver",
		"pre_medicare_excess_inflation_pct": 1.5,
		"pre_medicare_zip_code":             "27360",
	})
	var evalRes struct {
		Snapshot struct {
			CMSMarketplaceActive bool `json:"cms_marketplace_active"`
		} `json:"snapshot"`
		Plan struct {
			PreMedicareHealthcare struct {
				Applicable    bool   `json:"applicable"`
				Source        string `json:"source"`
				LocationLabel string `json:"location_label"`
			} `json:"pre_medicare_healthcare"`
		} `json:"plan"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&evalRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !evalRes.Snapshot.CMSMarketplaceActive || !evalRes.Plan.PreMedicareHealthcare.Applicable || evalRes.Plan.PreMedicareHealthcare.Source != "cms_live" {
		t.Fatalf("unexpected evaluate response: status=%d res=%+v", resp.StatusCode, evalRes)
	}

	// 6. Owner deletes key
	resp = doReq(t, ownerClient, http.MethodDelete, ts.URL+"/api/v1/system/integrations/cms-marketplace", nil)
	_ = json.NewDecoder(resp.Body).Decode(&ks)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || ks.Configured || ks.Source != "none" {
		t.Fatalf("unexpected delete response: status=%d ks=%+v", resp.StatusCode, ks)
	}
}

func TestPhase1ReviewQueueMerchantsTransfersAndSinkingFunds(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	cipher, err := crypto.NewCipher(bytes.Repeat([]byte{0x55}, 32))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	resp.Body.Close()

	chk := &domain.Account{ID: domain.NewID(), Name: "Checking", Type: "depository", Subtype: "checking", Currency: "USD", CurrentBalanceCents: 500000, IncludeInNetWorth: true, IncludeInBudget: true}
	cc := &domain.Account{ID: domain.NewID(), Name: "Visa", Type: "credit", Subtype: "credit card", Currency: "USD", CurrentBalanceCents: -100000, IncludeInNetWorth: true, IncludeInBudget: true}
	_ = st.CreateAccount(ctx, chk)
	_ = st.CreateAccount(ctx, cc)

	today := time.Now().UTC().Format("2006-01-02")
	twoDaysAgo := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	t1 := &domain.Transaction{ID: domain.NewID(), AccountID: chk.ID, Date: today, AmountCents: -65000, OriginalDescription: "AMZN MKTP US*1234", DisplayName: "AMZN MKTP US*1234", Status: "posted", Type: "expense"}
	t2 := &domain.Transaction{ID: domain.NewID(), AccountID: chk.ID, Date: twoDaysAgo, AmountCents: -25000, OriginalDescription: "AUTOPAY CC PAYMENT", DisplayName: "AUTOPAY CC PAYMENT", Status: "posted", Type: "expense"}
	t3 := &domain.Transaction{ID: domain.NewID(), AccountID: cc.ID, Date: today, AmountCents: 25000, OriginalDescription: "PAYMENT THANK YOU", DisplayName: "PAYMENT THANK YOU", Status: "posted", Type: "income"}
	for _, tx := range []*domain.Transaction{t1, t2, t3} {
		if err := st.CreateTransaction(ctx, tx); err != nil {
			t.Fatalf("CreateTransaction: %v", err)
		}
	}

	// 1. Review queue detects uncategorized, large charge, new merchant, and CC transfer suggestion
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/transactions/review-queue", nil)
	var rq domain.ReviewQueueResponse
	_ = json.NewDecoder(resp.Body).Decode(&rq)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || rq.Counts.Unreviewed != 3 || rq.Counts.TransferSuggestions != 1 {
		t.Fatalf("unexpected review queue: status=%d counts=%+v sugs=%+v", resp.StatusCode, rq.Counts, rq.TransferSuggestions)
	}

	// 2. Link transfer pair
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions/link-transfer", map[string]string{
		"transaction_id_1": t2.ID,
		"transaction_id_2": t3.ID,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("link transfer status=%d", resp.StatusCode)
	}

	// 3. Mark Amazon txn reviewed
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/transactions/review", map[string]any{
		"ids": []string{t1.ID},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mark reviewed status=%d", resp.StatusCode)
	}

	// 4. Merchants & alias normalization
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/merchants/insights?name=AMZN%20MKTP%20US*1234", nil)
	var mi domain.MerchantInsights
	_ = json.NewDecoder(resp.Body).Decode(&mi)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || mi.CanonicalName != "Amazon" || mi.VisitCount != 1 {
		t.Fatalf("unexpected merchant insights: status=%d mi=%+v", resp.StatusCode, mi)
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/merchants/aliases", map[string]any{
		"pattern":           "amzn mktp",
		"canonical_name":    "Amazon Retail",
		"apply_to_existing": true,
	})
	var aliasRes struct {
		Updated int `json:"updated"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&aliasRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || aliasRes.Updated != 1 {
		t.Fatalf("unexpected alias upsert: status=%d res=%+v", resp.StatusCode, aliasRes)
	}

	// 5. Category sinking fund & cadence
	groups, _ := st.ListGroupsWithCategories(ctx)
	var expCatID string
	for _, g := range groups {
		if g.Kind == "expense" && len(g.Categories) > 0 {
			expCatID = g.Categories[0].ID
			break
		}
	}
	target := int64(120000)
	resp = doReq(t, client, http.MethodPatch, ts.URL+"/api/v1/categories/"+expCatID, map[string]any{
		"budget_cadence":       "annual",
		"sinking_target_cents": target,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch category sinking fund status=%d", resp.StatusCode)
	}
	month := time.Now().UTC().Format("2006-01")
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/budgets?month="+month, nil)
	var bSum domain.MonthlyBudgetSummary
	_ = json.NewDecoder(resp.Body).Decode(&bSum)
	resp.Body.Close()
	var foundSuggested bool
	for _, g := range bSum.Groups {
		for _, c := range g.Categories {
			if c.Category.ID == expCatID && c.SuggestedMonthlyCents == 10000 {
				foundSuggested = true
			}
		}
	}
	if !foundSuggested {
		t.Fatalf("expected suggested_monthly_cents=10000 for annual $1,200 sinking target")
	}
}

func TestPhase2To4FlagshipEndpoints(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()
	_ = st.SeedDefaultCategories(ctx)

	cipher, _ := crypto.NewCipher(bytes.Repeat([]byte{0x77}, 32))
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	dataDir := t.TempDir()
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: dataDir})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// 1. Onboarding status -> seed demo -> verify CFO briefing -> clear demo
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/onboarding/status", nil)
	var onb struct {
		Completed   bool `json:"completed"`
		HasDemoData bool `json:"has_demo_data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&onb)
	resp.Body.Close()
	if onb.Completed || onb.HasDemoData {
		t.Fatalf("expected fresh onboarding state, got %+v", onb)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/onboarding/seed-demo", map[string]any{})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("seed demo status=%d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/reports/cfo-briefing", nil)
	var cfo struct {
		NetWorthCents int64    `json:"net_worth_cents"`
		Highlights    []string `json:"highlights"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&cfo)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || cfo.NetWorthCents <= 0 || len(cfo.Highlights) == 0 {
		t.Fatalf("unexpected CFO briefing: status=%d cfo=%+v", resp.StatusCode, cfo)
	}

	// 2. Account reconciliation
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/accounts/reconciliation", nil)
	var rec struct {
		Accounts []accountReconciliationItem `json:"accounts"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&rec)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(rec.Accounts) == 0 {
		t.Fatalf("unexpected reconciliation response: status=%d", resp.StatusCode)
	}

	// 3. Retirement scenario save & compare (with Historical Backtest & Roth Optimizer)
	baseProf := map[string]any{
		"current_age":                   45,
		"retirement_age":                58,
		"life_expectancy_age":           90,
		"filing_status":                 "mfj",
		"annual_gross_income_cents":     18000000,
		"annual_retirement_spend_cents": 9000000,
		"safe_withdrawal_rate_pct":      4,
		"social_security_start_age":     67,
		"inflation_pct":                 2.5,
		"custom_return_pct":             8,
		"custom_volatility_pct":         13.5,
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/retirement/scenarios", map[string]any{
		"name":    "Plan A (58)",
		"profile": baseProf,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save scenario status=%d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/retirement/compare", map[string]any{
		"scenarios": []map[string]any{{"id": "a", "name": "Plan A", "profile": baseProf}},
	})
	var cmp struct {
		Results []struct {
			Plan struct {
				HistoricalBacktest *struct {
					CohortsTested int `json:"cohorts_tested"`
				} `json:"historical_backtest"`
				RothOptimizer *struct {
					Applicable bool `json:"applicable"`
				} `json:"roth_optimizer"`
			} `json:"plan"`
		} `json:"results"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&cmp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(cmp.Results) != 1 || cmp.Results[0].Plan.HistoricalBacktest == nil || cmp.Results[0].Plan.HistoricalBacktest.CohortsTested < 20 {
		t.Fatalf("unexpected compare response: status=%d res=%+v", resp.StatusCode, cmp)
	}

	// 4. Encrypted document vault upload -> download -> verify roundtrip -> delete
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("entity_type", "general")
	_ = mw.WriteField("entity_id", "general")
	fw, _ := mw.CreateFormFile("file", "receipt.txt")
	_, _ = fw.Write([]byte("Whole Foods Receipt $123.45"))
	mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/documents", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "fetch")
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload doc failed: status=%v err=%v", resp, err)
	}
	var doc domain.DocumentMeta
	_ = json.NewDecoder(resp.Body).Decode(&doc)
	resp.Body.Close()

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/documents/"+doc.ID+"/download", nil)
	plain, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(plain) != "Whole Foods Receipt $123.45" {
		t.Fatalf("download doc mismatch: status=%d body=%q", resp.StatusCode, string(plain))
	}
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/documents/"+doc.ID, nil)
	resp.Body.Close()

	// 5. Clear demo data cleanly
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/onboarding/clear-demo", map[string]any{})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear demo status=%d", resp.StatusCode)
	}
}

func TestDashboardLayoutEndpoints(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()

	cipher, _ := crypto.NewCipher(bytes.Repeat([]byte{0x33}, 32))
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// 1. Default layout
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/dashboard/layout", nil)
	var getRes struct {
		Layout DashboardLayout `json:"layout"`
		Saved  bool            `json:"saved"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&getRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || getRes.Saved || len(getRes.Layout.Widgets) != 7 || getRes.Layout.Widgets[0].ID != "kpis" {
		t.Fatalf("unexpected default layout: status=%d res=%+v", resp.StatusCode, getRes)
	}

	// 2. Save custom layout (dedupes + ignores unknown IDs + appends missing widgets)
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/dashboard/layout", map[string]any{
		"widgets": []map[string]any{
			{"id": "recent_transactions", "visible": true, "width": "full"},
			{"id": "unknown_widget", "visible": true},
			{"id": "recent_transactions", "visible": false},
			{"id": "kpis", "visible": true, "width": "half"},
		},
	})
	_ = json.NewDecoder(resp.Body).Decode(&getRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !getRes.Saved || len(getRes.Layout.Widgets) != 7 {
		t.Fatalf("unexpected save layout response: status=%d res=%+v", resp.StatusCode, getRes)
	}
	if getRes.Layout.Widgets[0].ID != "recent_transactions" || getRes.Layout.Widgets[0].Width != "full" || getRes.Layout.Widgets[1].ID != "kpis" || getRes.Layout.Widgets[1].Width != "half" {
		t.Fatalf("unexpected normalized order: %+v", getRes.Layout.Widgets)
	}

	// 3. Rejects all-hidden layout
	allHidden := make([]map[string]any, 0, len(defaultDashboardWidgetOrder))
	for _, id := range defaultDashboardWidgetOrder {
		allHidden = append(allHidden, map[string]any{"id": id, "visible": false})
	}
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/dashboard/layout", map[string]any{
		"widgets": allHidden,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when all widgets hidden, got %d", resp.StatusCode)
	}
}

func TestCardRewardsEndpoints(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()
	_ = st.SeedDefaultCategories(ctx)

	cipher, _ := crypto.NewCipher(bytes.Repeat([]byte{0x44}, 32))
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Create a second non-owner member to verify owner-only catalog update.
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/users", map[string]string{
		"username": "member",
		"password": "memberpassword123",
		"role":     "member",
	})
	resp.Body.Close()

	// 1. Default settings: disabled, builtin catalog
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/card-rewards/settings", nil)
	var settings map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&settings)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || settings["enabled"] != false || settings["catalog_source"] != "builtin" {
		t.Fatalf("unexpected default settings: status=%d body=%+v", resp.StatusCode, settings)
	}

	// 2. Report returns enabled=false while opted out
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/card-rewards/report", nil)
	var rep map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&rep)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || rep["enabled"] != false {
		t.Fatalf("expected disabled report, got status=%d body=%+v", resp.StatusCode, rep)
	}

	// 3. Opt in
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/card-rewards/settings", map[string]bool{"enabled": true})
	_ = json.NewDecoder(resp.Body).Decode(&settings)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || settings["enabled"] != true {
		t.Fatalf("failed enabling card rewards: status=%d body=%+v", resp.StatusCode, settings)
	}

	// 4. Create credit card accounts + grocery txn
	amexName := "American Express"
	citiName := "Citi"
	bcp := &domain.Account{ID: domain.NewID(), Name: "Blue Cash Preferred", InstitutionName: &amexName, Type: "credit", Subtype: "credit card", Currency: "USD", IncludeInNetWorth: true, IncludeInBudget: true}
	dc := &domain.Account{ID: domain.NewID(), Name: "Double Cash", InstitutionName: &citiName, Type: "credit", Subtype: "credit card", Currency: "USD", IncludeInNetWorth: true, IncludeInBudget: true}
	if err := st.CreateAccount(ctx, bcp); err != nil {
		t.Fatalf("CreateAccount bcp: %v", err)
	}
	if err := st.CreateAccount(ctx, dc); err != nil {
		t.Fatalf("CreateAccount dc: %v", err)
	}
	groups, _ := st.ListGroupsWithCategories(ctx)
	var groceriesID string
	for _, g := range groups {
		for _, c := range g.Categories {
			if c.Name == "Groceries" {
				groceriesID = c.ID
			}
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	_ = st.CreateTransaction(ctx, &domain.Transaction{
		ID: domain.NewID(), AccountID: dc.ID, Date: today, AmountCents: -20000, Currency: "USD",
		OriginalDescription: "TRADER JOE'S", DisplayName: "Trader Joe's", CategoryID: &groceriesID, Status: "posted", Type: "expense",
	})

	// 5. Report detects missed rewards ($200 @ 6% BCP = $12 vs 2% DC = $4 -> $8 missed)
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/card-rewards/report?range=90d", nil)
	var fullRep struct {
		Enabled bool `json:"enabled"`
		Summary struct {
			EstimatedRewardsCents int64 `json:"estimated_rewards_cents"`
			MissedRewardsCents    int64 `json:"missed_rewards_cents"`
		} `json:"summary"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&fullRep)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !fullRep.Enabled || fullRep.Summary.EstimatedRewardsCents != 400 || fullRep.Summary.MissedRewardsCents != 800 {
		t.Fatalf("unexpected rewards report: status=%d body=%+v", resp.StatusCode, fullRep)
	}

	// 5b. Transactions endpoint annotates estimated_reward when opted in
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/transactions?limit=10", nil)
	var listRes struct {
		Transactions []domain.Transaction `json:"transactions"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(listRes.Transactions) != 1 || listRes.Transactions[0].EstimatedReward == nil {
		t.Fatalf("expected estimated_reward on transaction, got status=%d txns=%+v", resp.StatusCode, listRes.Transactions)
	}
	est := listRes.Transactions[0].EstimatedReward
	if est.EstimatedCents != 400 || est.MissedCents != 800 || est.BestCardName != "Blue Cash Preferred" {
		t.Fatalf("unexpected estimated_reward: %+v", est)
	}
	// Verify opted-out omits estimated_reward
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/card-rewards/settings", map[string]bool{"enabled": false})
	resp.Body.Close()
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/transactions?limit=10", nil)
	var offRes struct {
		Transactions []domain.Transaction `json:"transactions"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&offRes)
	resp.Body.Close()
	if len(offRes.Transactions) != 1 || offRes.Transactions[0].EstimatedReward != nil {
		t.Fatalf("expected nil estimated_reward when opted out, got %+v", offRes.Transactions)
	}
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/card-rewards/settings", map[string]bool{"enabled": true})
	resp.Body.Close()

	// 6. Save & reset custom card profile
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/card-rewards/cards/"+dc.ID, map[string]any{
		"card_name": "Custom DC", "currency": "cashback", "point_value_cents": 1, "base_rate": 3, "annual_fee_cents": 0,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving profile, got %d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/card-rewards/cards/"+dc.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 resetting profile, got %d", resp.StatusCode)
	}

	// 7. Owner JSON catalog import & reset
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/system/integrations/card-rewards-catalog/refresh", map[string]any{
		"catalog": map[string]any{
			"version": "2026.custom",
			"cards": []map[string]any{
				{"id": "custom-1", "issuer": "Test Bank", "name": "Test Card", "currency": "cashback", "default_point_value_cents": 1, "base_rate": 2},
			},
		},
	})
	var catMeta map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&catMeta)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || catMeta["catalog_source"] != "import" || catMeta["catalog_version"] != "2026.custom" {
		t.Fatalf("unexpected catalog import: status=%d body=%+v", resp.StatusCode, catMeta)
	}
	// 7b. Auto-sync schedule: reject non-HTTPS, accept default OpenCard DB URL, disable on reset
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/system/integrations/card-rewards-catalog/auto-sync", map[string]any{
		"enabled": true,
		"url":     "http://insecure.example.com/cards.json",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-HTTPS auto-sync URL, got %d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/system/integrations/card-rewards-catalog/auto-sync", map[string]any{
		"enabled":       true,
		"interval_days": 7,
	})
	var autoMeta map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&autoMeta)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || autoMeta["auto_sync_enabled"] != true || autoMeta["auto_sync_interval_days"] != float64(7) {
		t.Fatalf("unexpected auto-sync response: status=%d body=%+v", resp.StatusCode, autoMeta)
	}
	if autoMeta["auto_sync_url"] != "https://cdn.jsdelivr.net/gh/thedavidweng/opencard-db@main/exports/cards-all.json" {
		t.Fatalf("expected default OpenCard DB URL, got %v", autoMeta["auto_sync_url"])
	}

	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/system/integrations/card-rewards-catalog", nil)
	_ = json.NewDecoder(resp.Body).Decode(&catMeta)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || catMeta["catalog_source"] != "builtin" || catMeta["auto_sync_enabled"] != false {
		t.Fatalf("unexpected catalog reset: status=%d body=%+v", resp.StatusCode, catMeta)
	}

	// 8. Non-owner member gets 403 on catalog refresh and auto-sync
	memJar, _ := cookiejar.New(nil)
	memClient := &http.Client{Jar: memJar}
	resp = doReq(t, memClient, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "member",
		"password": "memberpassword123",
	})
	resp.Body.Close()
	resp = doReq(t, memClient, http.MethodPost, ts.URL+"/api/v1/system/integrations/card-rewards-catalog/refresh", map[string]any{
		"catalog": map[string]any{"cards": []map[string]any{{"id": "x", "name": "X", "base_rate": 1}}},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member catalog refresh, got %d", resp.StatusCode)
	}
	resp = doReq(t, memClient, http.MethodPut, ts.URL+"/api/v1/system/integrations/card-rewards-catalog/auto-sync", map[string]any{
		"enabled": true,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member auto-sync, got %d", resp.StatusCode)
	}

	// 9. External services toggles (owner GET defaults, PUT air-gapped, mortgage 503, cache clear, member 403)
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/system/integrations/external-services", nil)
	var extStatus domain.ExternalServicesStatus
	_ = json.NewDecoder(resp.Body).Decode(&extStatus)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !extStatus.MarketQuotesEnabled || extStatus.ExpenseRatiosEnabled || !extStatus.MortgageRatesEnabled || !extStatus.InstitutionIconsEnabled {
		t.Fatalf("unexpected default external services status: status=%d body=%+v", resp.StatusCode, extStatus)
	}

	resp = doReq(t, client, http.MethodPut, ts.URL+"/api/v1/system/integrations/external-services", map[string]any{
		"market_quotes_enabled":     false,
		"expense_ratios_enabled":    false,
		"mortgage_rates_enabled":    false,
		"institution_icons_enabled": false,
	})
	_ = json.NewDecoder(resp.Body).Decode(&extStatus)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || extStatus.MarketQuotesEnabled || extStatus.ExpenseRatiosEnabled || extStatus.MortgageRatesEnabled || extStatus.InstitutionIconsEnabled {
		t.Fatalf("expected all external services disabled: status=%d body=%+v", resp.StatusCode, extStatus)
	}

	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/mortgage/market-rates", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when mortgage_rates_enabled=false, got %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/system/integrations/external-services/expense-ratio-cache", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 clearing expense ratio cache, got %d", resp.StatusCode)
	}

	resp = doReq(t, memClient, http.MethodGet, ts.URL+"/api/v1/system/integrations/external-services", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member external-services GET, got %d", resp.StatusCode)
	}
	resp = doReq(t, memClient, http.MethodPut, ts.URL+"/api/v1/system/integrations/external-services", map[string]any{
		"market_quotes_enabled": true,
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member external-services PUT, got %d", resp.StatusCode)
	}
}

func TestCryptoAccountEnforcesCryptoHoldingAndNormalizesTicker(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()
	_ = st.SeedDefaultCategories(ctx)

	cipher, _ := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	resp.Body.Close()

	// Create an asset account with subtype crypto
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                  "Ledger Cold Storage",
		"type":                  "asset",
		"subtype":               "crypto",
		"current_balance_cents": 0,
	})
	var cryptoAcc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&cryptoAcc)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create crypto account status = %d", resp.StatusCode)
	}

	// Attempt to create a holding with mismatched etf/us_equity and bare ticker BTC
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id":         cryptoAcc.ID,
		"ticker":             "BTC",
		"security_name":      "Bitcoin",
		"security_type":      "etf",
		"asset_class":        "us_equity",
		"quantity_micros":    500000,
		"market_value_cents": 4500000,
	})
	var h domain.HoldingView
	_ = json.NewDecoder(resp.Body).Decode(&h)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create crypto holding status = %d", resp.StatusCode)
	}
	if h.SecurityType != "crypto" || h.AssetClass != "crypto" {
		t.Fatalf("expected crypto/crypto enforced, got security_type=%q asset_class=%q", h.SecurityType, h.AssetClass)
	}
	if h.Ticker == nil || *h.Ticker != "BTC-USD" {
		t.Fatalf("expected normalized ticker BTC-USD, got %v", h.Ticker)
	}

	// Verify crypto account balance synced from manual holding
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/accounts", nil)
	var accList struct {
		Accounts []domain.Account `json:"accounts"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&accList)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list accounts status = %d", resp.StatusCode)
	}
	var foundCrypto *domain.Account
	for i := range accList.Accounts {
		if accList.Accounts[i].ID == cryptoAcc.ID {
			foundCrypto = &accList.Accounts[i]
			break
		}
	}
	if foundCrypto == nil || foundCrypto.CurrentBalanceCents != 4500000 {
		t.Fatalf("expected crypto account balance 4500000 after create, got %+v", foundCrypto)
	}

	// Verify portfolio summary shows synced balance and Crypto · Taxable bucket
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/investments/portfolio", nil)
	var port domain.PortfolioSummary
	_ = json.NewDecoder(resp.Body).Decode(&port)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get portfolio status = %d", resp.StatusCode)
	}
	var foundSum *domain.InvestmentAccountSummary
	for i := range port.AccountSummaries {
		if port.AccountSummaries[i].AccountID == cryptoAcc.ID {
			foundSum = &port.AccountSummaries[i]
			break
		}
	}
	if foundSum == nil || foundSum.BalanceCents != 4500000 || foundSum.TaxBucket != "Crypto · Taxable" {
		t.Fatalf("unexpected crypto account summary: %+v", foundSum)
	}

	// Delete holding and confirm balance resets to 0
	resp = doReq(t, client, http.MethodDelete, ts.URL+"/api/v1/investments/holdings/"+h.ID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete crypto holding status = %d", resp.StatusCode)
	}
	resp = doReq(t, client, http.MethodGet, ts.URL+"/api/v1/accounts", nil)
	_ = json.NewDecoder(resp.Body).Decode(&accList)
	resp.Body.Close()
	foundCrypto = nil
	for i := range accList.Accounts {
		if accList.Accounts[i].ID == cryptoAcc.ID {
			foundCrypto = &accList.Accounts[i]
			break
		}
	}
	if foundCrypto == nil || foundCrypto.CurrentBalanceCents != 0 {
		t.Fatalf("expected crypto account balance 0 after delete, got %+v", foundCrypto)
	}

	// Create a precious_metals asset account and ensure empty fields default to commodity/alternatives
	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/accounts", map[string]any{
		"name":                  "Bullion Safe",
		"type":                  "asset",
		"subtype":               "precious_metals",
		"current_balance_cents": 0,
	})
	var metalAcc domain.Account
	_ = json.NewDecoder(resp.Body).Decode(&metalAcc)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create metals account status = %d", resp.StatusCode)
	}

	resp = doReq(t, client, http.MethodPost, ts.URL+"/api/v1/investments/holdings", map[string]any{
		"account_id":         metalAcc.ID,
		"ticker":             "GOLD",
		"security_name":      "Gold Bullion",
		"quantity_micros":    2000000,
		"market_value_cents": 540000,
	})
	var mh domain.HoldingView
	_ = json.NewDecoder(resp.Body).Decode(&mh)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create metal holding status = %d", resp.StatusCode)
	}
	if mh.SecurityType != "commodity" || mh.AssetClass != "alternatives" {
		t.Fatalf("expected commodity/alternatives defaults, got security_type=%q asset_class=%q", mh.SecurityType, mh.AssetClass)
	}
	if mh.Ticker == nil || *mh.Ticker != "GC=F" {
		t.Fatalf("expected normalized ticker GC=F, got %v", mh.Ticker)
	}
}

func TestAccountReconciliationSyncHealth(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := sqlite.Open("sqlite://" + dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()
	_ = st.SeedDefaultCategories(ctx)

	cipher, _ := crypto.NewCipher(bytes.Repeat([]byte{0x42}, 32))
	authSvc := auth.NewService(st, false, "")
	authSvc.SetCipher(cipher)
	srv := NewServer(st, authSvc, nil, nil, nil, ServerOptions{Cipher: cipher, DataDir: t.TempDir()})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	setupResp := doReq(t, client, http.MethodPost, ts.URL+"/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "securepassword123",
	})
	setupResp.Body.Close()
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d", setupResp.StatusCode)
	}
	owner, err := st.GetUserByUsername(ctx, "owner")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}

	now := time.Now().UTC()
	recentSync := now.Add(-2 * time.Hour).Format(time.RFC3339)
	staleSync := now.Add(-72 * time.Hour).Format(time.RFC3339)

	// 1. Healthy connection with checking + credit card + posted transactions (no fake drift)
	healthyConn := &domain.ProviderConnection{
		OwnerUserID:          &owner.ID,
		Provider:             "plaid",
		InstitutionName:      "Healthy Bank",
		EncryptedCredentials: "dummy-healthy",
		Status:               "healthy",
		SyncEnabled:          true,
	}
	if err := st.CreateConnection(ctx, healthyConn); err != nil {
		t.Fatalf("CreateConnection healthy: %v", err)
	}
	if err := st.UpdateConnectionStatus(ctx, healthyConn.ID, "healthy", nil, nil, &recentSync); err != nil {
		t.Fatalf("UpdateConnectionStatus healthy: %v", err)
	}
	chkID, _, err := st.UpsertSyncedAccount(ctx, healthyConn.ID, providers.ProviderAccount{
		ExternalID:          "healthy-chk",
		Name:                "Healthy Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 250000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount healthy chk: %v", err)
	}
	ccID, _, err := st.UpsertSyncedAccount(ctx, healthyConn.ID, providers.ProviderAccount{
		ExternalID:          "healthy-cc",
		Name:                "Healthy Card",
		Type:                "credit",
		Subtype:             "credit_card",
		Currency:            "USD",
		CurrentBalanceCents: 80000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount healthy cc: %v", err)
	}
	for _, tx := range []*domain.Transaction{
		{
			AccountID:           chkID,
			Date:                domain.TodayISO(),
			AmountCents:         -5000,
			Currency:            "USD",
			OriginalDescription: "Coffee",
			DisplayName:         "Coffee",
			Status:              "posted",
			Type:                "expense",
		},
		{
			AccountID:           ccID,
			Date:                domain.TodayISO(),
			AmountCents:         -12000,
			Currency:            "USD",
			OriginalDescription: "Grocery",
			DisplayName:         "Grocery",
			Status:              "posted",
			Type:                "expense",
		},
	} {
		if err := st.CreateTransaction(ctx, tx); err != nil {
			t.Fatalf("CreateTransaction: %v", err)
		}
	}

	// Hidden account should be excluded from response
	hiddenID, _, err := st.UpsertSyncedAccount(ctx, healthyConn.ID, providers.ProviderAccount{
		ExternalID:          "healthy-hidden",
		Name:                "Hidden Savings",
		Type:                "depository",
		Subtype:             "savings",
		Currency:            "USD",
		CurrentBalanceCents: 10000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount hidden: %v", err)
	}
	hiddenAcc, err := st.GetAccount(ctx, hiddenID)
	if err != nil {
		t.Fatalf("GetAccount hidden: %v", err)
	}
	hiddenAcc.IsHidden = true
	if err := st.UpdateAccount(ctx, hiddenAcc); err != nil {
		t.Fatalf("UpdateAccount hidden: %v", err)
	}

	// 2. Unhealthy connection (needs_reauth, never synced) with 2 accounts -> counts ONCE
	reauthConn := &domain.ProviderConnection{
		OwnerUserID:          &owner.ID,
		Provider:             "plaid",
		InstitutionName:      "Reauth Bank",
		EncryptedCredentials: "dummy-reauth",
		Status:               "needs_reauth",
		SyncEnabled:          true,
	}
	if err := st.CreateConnection(ctx, reauthConn); err != nil {
		t.Fatalf("CreateConnection reauth: %v", err)
	}
	reauthMsg := "ITEM_LOGIN_REQUIRED"
	if err := st.UpdateConnectionStatus(ctx, reauthConn.ID, "needs_reauth", &reauthMsg, nil, nil); err != nil {
		t.Fatalf("UpdateConnectionStatus reauth: %v", err)
	}
	for _, ext := range []string{"reauth-1", "reauth-2"} {
		if _, _, err := st.UpsertSyncedAccount(ctx, reauthConn.ID, providers.ProviderAccount{
			ExternalID:          ext,
			Name:                "Reauth " + ext,
			Type:                "depository",
			Subtype:             "checking",
			Currency:            "USD",
			CurrentBalanceCents: 10000,
		}); err != nil {
			t.Fatalf("UpsertSyncedAccount %s: %v", ext, err)
		}
	}

	// 3. Stale healthy connection (last synced 72h ago)
	staleConn := &domain.ProviderConnection{
		OwnerUserID:          &owner.ID,
		Provider:             "simplefin",
		InstitutionName:      "Stale Bank",
		EncryptedCredentials: "dummy-stale",
		Status:               "healthy",
		SyncEnabled:          true,
	}
	if err := st.CreateConnection(ctx, staleConn); err != nil {
		t.Fatalf("CreateConnection stale: %v", err)
	}
	if err := st.UpdateConnectionStatus(ctx, staleConn.ID, "healthy", nil, nil, &staleSync); err != nil {
		t.Fatalf("UpdateConnectionStatus stale: %v", err)
	}

	// 4. Disabled connection (sync_enabled=false, old last_synced_at) -> NOT flagged
	pausedConn := &domain.ProviderConnection{
		OwnerUserID:          &owner.ID,
		Provider:             "plaid",
		InstitutionName:      "Paused Bank",
		EncryptedCredentials: "dummy-paused",
		Status:               "healthy",
		SyncEnabled:          true,
	}
	if err := st.CreateConnection(ctx, pausedConn); err != nil {
		t.Fatalf("CreateConnection paused: %v", err)
	}
	if err := st.UpdateConnectionStatus(ctx, pausedConn.ID, "healthy", nil, nil, &staleSync); err != nil {
		t.Fatalf("UpdateConnectionStatus paused: %v", err)
	}
	if err := st.SetConnectionSyncEnabled(ctx, pausedConn.ID, false); err != nil {
		t.Fatalf("SetConnectionSyncEnabled paused: %v", err)
	}

	resp := doReq(t, client, http.MethodGet, ts.URL+"/api/v1/accounts/reconciliation", nil)
	var body struct {
		Accounts             []accountReconciliationItem `json:"accounts"`
		Connections          []connectionHealthItem      `json:"connections"`
		StaleConnectionCount int                         `json:"stale_connection_count"`
		TotalAbsDriftCents   int64                       `json:"total_abs_drift_cents"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		resp.Body.Close()
		t.Fatalf("decode reconciliation: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reconciliation status = %d", resp.StatusCode)
	}
	if body.TotalAbsDriftCents != 0 {
		t.Fatalf("expected total_abs_drift_cents=0, got %d", body.TotalAbsDriftCents)
	}
	if body.StaleConnectionCount != 2 {
		t.Fatalf("expected stale_connection_count=2 (reauth + stale, deduped), got %d (conns=%+v)", body.StaleConnectionCount, body.Connections)
	}

	connByID := make(map[string]connectionHealthItem, len(body.Connections))
	for _, c := range body.Connections {
		connByID[c.ConnectionID] = c
	}
	if c := connByID[healthyConn.ID]; c.NeedsAttention {
		t.Fatalf("healthy connection should not need attention: %+v", c)
	}
	if c := connByID[reauthConn.ID]; !c.NeedsAttention || c.AccountCount != 2 {
		t.Fatalf("reauth connection should need attention with account_count=2: %+v", c)
	}
	if c := connByID[staleConn.ID]; !c.NeedsAttention || c.StaleHours < 71 {
		t.Fatalf("stale connection should need attention with stale_hours>=71: %+v", c)
	}
	if c := connByID[pausedConn.ID]; c.NeedsAttention {
		t.Fatalf("paused connection should not need attention: %+v", c)
	}

	for _, a := range body.Accounts {
		if a.AccountID == hiddenID {
			t.Fatalf("hidden account %s should be excluded", hiddenID)
		}
		if a.DriftCents != 0 {
			t.Fatalf("expected drift_cents=0 for %s, got %d", a.AccountName, a.DriftCents)
		}
		if a.AccountID == chkID || a.AccountID == ccID {
			if a.NeedsAttention {
				t.Fatalf("healthy account %s should not need attention: %+v", a.AccountName, a)
			}
		}
		if a.ConnectionID == reauthConn.ID && !a.NeedsAttention {
			t.Fatalf("reauth account %s should need attention: %+v", a.AccountName, a)
		}
	}
}
