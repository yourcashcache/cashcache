package plaid

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cashcache/internal/crypto"
)

func TestPlaidLinkExchangeAndSync(t *testing.T) {
	syncCalls := 0
	invCalls := 0
	var gotUpdateMode bool
	var gotInitialDaysRequested float64
	var gotUpdateHasTransactions bool
	var gotInvLookbackDays int
	var gotInitialWebhook string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)

		switch r.URL.Path {
		case "/link/token/create":
			if _, ok := body["access_token"]; ok {
				gotUpdateMode = true
				_, gotUpdateHasTransactions = body["transactions"]
			} else {
				if txCfg, ok := body["transactions"].(map[string]any); ok {
					if d, ok := txCfg["days_requested"].(float64); ok {
						gotInitialDaysRequested = d
					}
				}
				if wh, ok := body["webhook"].(string); ok {
					gotInitialWebhook = wh
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"link_token": "link-sandbox-123"})
		case "/item/public_token/exchange":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "access-sandbox-abc",
				"item_id":      "item-1",
			})
		case "/accounts/get":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": []map[string]any{
					{
						"account_id": "acc-chk",
						"name":       "Plaid Checking",
						"mask":       "0000",
						"type":       "depository",
						"subtype":    "checking",
						"balances":   map[string]any{"current": 2500.00, "available": 2400.00, "iso_currency_code": "USD"},
					},
					{
						"account_id": "acc-inv",
						"name":       "Plaid Brokerage",
						"type":       "investment",
						"subtype":    "brokerage",
						"balances":   map[string]any{"current": 5000.00, "iso_currency_code": "USD"},
					},
				},
			})
		case "/transactions/sync":
			syncCalls++
			if syncCalls == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"added": []map[string]any{
						{
							"account_id":             "acc-chk",
							"transaction_id":         "ptx-posted-1",
							"pending_transaction_id": "ptx-pending-1",
							"amount":                 42.50, // outflow in Plaid -> must become -4250
							"date":                   "2026-12-20",
							"name":                   "Coffee Roasters",
							"merchant_name":          "Blue Bottle",
							"pending":                false,
							"personal_finance_category": map[string]string{
								"primary":  "FOOD_AND_DRINK",
								"detailed": "FOOD_AND_DRINK_GROCERIES",
							},
						},
					},
					"modified":    []any{},
					"removed":     []any{},
					"next_cursor": "cur-page-1",
					"has_more":    true,
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"added": []map[string]any{
						{
							"account_id":     "acc-chk",
							"transaction_id": "ptx-inflow-1",
							"amount":         -1500.00, // inflow in Plaid -> must become +150000
							"date":           "2026-12-21",
							"name":           "Direct Deposit",
							"pending":        false,
						},
					},
					"modified":    []any{},
					"removed":     []map[string]string{{"transaction_id": "ptx-old-1"}},
					"next_cursor": "cur-final",
					"has_more":    false,
				})
			}
		case "/investments/holdings/get":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"securities": []map[string]any{
					{"security_id": "sec-1", "ticker_symbol": "SPY", "name": "SPDR S&P 500 ETF", "type": "etf"},
					{"security_id": "sec-2", "ticker_symbol": "SPAXX", "name": "Fidelity Government Money Market", "type": "cash"},
					{"security_id": "sec-3", "ticker_symbol": "BND", "name": "Vanguard Total Bond Market", "type": "etf"},
					{"security_id": "sec-4", "ticker_symbol": "VXUS", "name": "Vanguard Total International Stock", "type": "etf"},
				},
				"holdings": []map[string]any{
					{"account_id": "acc-inv", "security_id": "sec-1", "quantity": 10.0, "institution_price": 500.0, "institution_value": 5000.0, "cost_basis": 4200.0},
				},
			})
		case "/investments/transactions/get":
			invCalls++
			if sStr, ok := body["start_date"].(string); ok {
				if eStr, ok := body["end_date"].(string); ok {
					sd, e1 := time.Parse("2006-01-02", sStr)
					ed, e2 := time.Parse("2006-01-02", eStr)
					if e1 == nil && e2 == nil {
						gotInvLookbackDays = int(ed.Sub(sd).Hours() / 24)
					}
				}
			}
			if invCalls == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"investment_transactions": []map[string]any{
						{"investment_transaction_id": "itx-1", "account_id": "acc-inv", "security_id": "sec-1", "date": "2026-12-15", "name": "Dividend 1", "amount": -25.0, "type": "cash", "subtype": "dividend"},
					},
					"total_investment_transactions": 2,
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"investment_transactions": []map[string]any{
						{"investment_transaction_id": "itx-2", "account_id": "acc-inv", "security_id": "sec-1", "date": "2025-12-15", "name": "Dividend 2", "amount": -20.0, "type": "cash", "subtype": "dividend"},
					},
					"total_investment_transactions": 2,
				})
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	client := NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	client.BaseURL = ts.URL
	client.WebhookURL = "https://example.com/api/v1/webhooks/plaid"

	tok, err := client.CreateLinkToken(t.Context(), "u-1", "")
	if err != nil || tok != "link-sandbox-123" {
		t.Fatalf("CreateLinkToken got %q err=%v", tok, err)
	}
	if gotInitialWebhook != "https://example.com/api/v1/webhooks/plaid" {
		t.Fatalf("expected webhook URL in link token request, got %q", gotInitialWebhook)
	}
	_, err = client.CreateLinkToken(t.Context(), "u-1", "access-sandbox-abc")
	if err != nil || !gotUpdateMode {
		t.Fatalf("Update mode failed err=%v gotUpdateMode=%v", err, gotUpdateMode)
	}
	if gotInitialDaysRequested != 730 {
		t.Fatalf("expected initial days_requested=730, got %v", gotInitialDaysRequested)
	}
	if gotUpdateHasTransactions {
		t.Fatal("did not expect transactions config in update mode link token")
	}

	accessTok, itemID, err := client.ExchangePublicToken(t.Context(), "public-123")
	if err != nil || itemID != "item-1" || accessTok.Reveal() != "access-sandbox-abc" {
		t.Fatalf("ExchangePublicToken failed err=%v item=%q", err, itemID)
	}

	batch, err := client.Sync(t.Context(), accessTok.Reveal(), "")
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if syncCalls != 2 || batch.NextCursor != "cur-final" {
		t.Fatalf("expected 2 sync pages and cur-final, got %d %q", syncCalls, batch.NextCursor)
	}
	if len(batch.Transactions) != 2 {
		t.Fatalf("expected 2 txns, got %d", len(batch.Transactions))
	}
	// Sign inversion checks!
	if batch.Transactions[0].AmountCents != -4250 || batch.Transactions[0].PendingExternalID != "ptx-pending-1" {
		t.Fatalf("unexpected outflow txn: %+v", batch.Transactions[0])
	}
	if batch.Transactions[0].CategoryHint != "Groceries" {
		t.Fatalf("expected CategoryHint=Groceries, got %q", batch.Transactions[0].CategoryHint)
	}
	if got := batch.Securities["sec-1"].AssetClassHint; got != "us_equity" {
		t.Fatalf("SPY asset class = %q, want us_equity", got)
	}
	if got := batch.Securities["sec-2"].AssetClassHint; got != "cash" {
		t.Fatalf("SPAXX asset class = %q, want cash", got)
	}
	if got := batch.Securities["sec-3"].AssetClassHint; got != "fixed_income" {
		t.Fatalf("BND asset class = %q, want fixed_income", got)
	}
	if got := batch.Securities["sec-4"].AssetClassHint; got != "intl_equity" {
		t.Fatalf("VXUS asset class = %q, want intl_equity", got)
	}
	if batch.Transactions[1].AmountCents != 150000 {
		t.Fatalf("unexpected inflow txn: %+v", batch.Transactions[1])
	}
	if len(batch.RemovedExternalIDs) != 1 || batch.RemovedExternalIDs[0] != "ptx-old-1" {
		t.Fatalf("unexpected removed IDs: %+v", batch.RemovedExternalIDs)
	}
	if len(batch.Holdings) != 1 || len(batch.InvestmentTxns) != 2 || invCalls != 2 {
		t.Fatalf("expected 1 holding, 2 inv txns across 2 pages, got %d/%d (invCalls=%d)", len(batch.Holdings), len(batch.InvestmentTxns), invCalls)
	}
	if gotInvLookbackDays < 729 || gotInvLookbackDays > 731 {
		t.Fatalf("expected ~730-day investment lookback on initial sync, got %d", gotInvLookbackDays)
	}
}

func TestPlaidItemLoginRequired(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error_type":    "ITEM_ERROR",
			"error_code":    "ITEM_LOGIN_REQUIRED",
			"error_message": "login details have changed",
		})
	}))
	defer ts.Close()

	client := NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	client.BaseURL = ts.URL

	batch, err := client.Sync(t.Context(), "access-bad", "")
	if err != nil {
		t.Fatalf("expected NeedsReauth batch instead of error, got %v", err)
	}
	if !batch.NeedsReauth {
		t.Fatal("expected NeedsReauth=true")
	}
}

func TestPlaidRemoveItem(t *testing.T) {
	calls := 0
	var gotPath string
	var gotToken string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if tok, ok := body["access_token"].(string); ok {
			gotToken = tok
		}
		if calls == 1 {
			_ = json.NewEncoder(w).Encode(map[string]string{"request_id": "req-1"})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error_type":    "ITEM_ERROR",
			"error_code":    "ITEM_NOT_FOUND",
			"error_message": "item not found",
		})
	}))
	defer ts.Close()

	client := NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
	client.BaseURL = ts.URL

	if err := client.RemoveItem(t.Context(), "access-abc"); err != nil {
		t.Fatalf("RemoveItem HTTP 200 failed: %v", err)
	}
	if gotPath != "/item/remove" || gotToken != "access-abc" {
		t.Fatalf("unexpected request path=%q token=%q", gotPath, gotToken)
	}
	if err := client.RemoveItem(t.Context(), "access-gone"); err != nil {
		t.Fatalf("expected ITEM_NOT_FOUND treated as success, got %v", err)
	}
}

func TestPlaidSyncMutationDuringPaginationAndProductNotReady(t *testing.T) {
	t.Run("mutation during pagination retries from original cursor", func(t *testing.T) {
		var cursors []string
		call := 0
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch r.URL.Path {
			case "/accounts/get":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"accounts": []map[string]any{
						{
							"account_id": "acc-1",
							"name":       "Checking",
							"type":       "depository",
							"subtype":    "checking",
							"balances":   map[string]any{"current": 100.0, "iso_currency_code": "USD"},
						},
					},
				})
			case "/transactions/sync":
				call++
				cur, _ := body["cursor"].(string)
				cursors = append(cursors, cur)
				switch call {
				case 1:
					_ = json.NewEncoder(w).Encode(map[string]any{
						"added": []map[string]any{
							{"account_id": "acc-1", "transaction_id": "t-stale", "amount": 10.0, "date": "2026-12-28", "name": "Stale"},
						},
						"modified":    []any{},
						"removed":     []any{},
						"next_cursor": "cur-mid",
						"has_more":    true,
					})
				case 2:
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{
						"error_type":    "TRANSACTIONS_ERROR",
						"error_code":    "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION",
						"error_message": "Underlying transaction data changed during pagination",
					})
				case 3:
					_ = json.NewEncoder(w).Encode(map[string]any{
						"added": []map[string]any{
							{"account_id": "acc-1", "transaction_id": "t-fresh-1", "amount": 12.0, "date": "2026-12-29", "name": "Fresh 1"},
						},
						"modified":    []any{},
						"removed":     []any{},
						"next_cursor": "cur-fresh-1",
						"has_more":    true,
					})
				case 4:
					_ = json.NewEncoder(w).Encode(map[string]any{
						"added": []map[string]any{
							{"account_id": "acc-1", "transaction_id": "t-fresh-2", "amount": 15.0, "date": "2026-12-30", "name": "Fresh 2"},
						},
						"modified":    []any{},
						"removed":     []any{},
						"next_cursor": "cur-final",
						"has_more":    false,
					})
				default:
					t.Fatalf("unexpected sync call %d", call)
				}
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer ts.Close()

		client := NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
		client.BaseURL = ts.URL

		batch, err := client.Sync(t.Context(), "access-mut", "cur-start")
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		wantCursors := []string{"cur-start", "cur-mid", "cur-start", "cur-fresh-1"}
		if len(cursors) != len(wantCursors) {
			t.Fatalf("cursors=%v want %v", cursors, wantCursors)
		}
		for i := range wantCursors {
			if cursors[i] != wantCursors[i] {
				t.Fatalf("cursor[%d]=%q want %q (all=%v)", i, cursors[i], wantCursors[i], cursors)
			}
		}
		if len(batch.Transactions) != 2 || batch.Transactions[0].ExternalID != "t-fresh-1" || batch.Transactions[1].ExternalID != "t-fresh-2" {
			t.Fatalf("unexpected transactions after retry: %+v", batch.Transactions)
		}
		if batch.NextCursor != "cur-final" {
			t.Fatalf("NextCursor=%q want cur-final", batch.NextCursor)
		}
	})

	t.Run("product not ready preserves accounts and original cursor", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/accounts/get":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"accounts": []map[string]any{
						{
							"account_id": "acc-1",
							"name":       "Checking",
							"type":       "depository",
							"subtype":    "checking",
							"balances":   map[string]any{"current": 250.0, "iso_currency_code": "USD"},
						},
					},
				})
			case "/transactions/sync":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error_type":    "ITEM_ERROR",
					"error_code":    "PRODUCT_NOT_READY",
					"error_message": "the requested product is not yet ready",
				})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer ts.Close()

		client := NewClient("cid", crypto.RedactedString("sec"), "sandbox", "")
		client.BaseURL = ts.URL

		batch, err := client.Sync(t.Context(), "access-pnr", "cur-orig")
		if err != nil {
			t.Fatalf("expected PRODUCT_NOT_READY to succeed with warning, got %v", err)
		}
		if len(batch.Accounts) != 1 {
			t.Fatalf("expected 1 account preserved, got %d", len(batch.Accounts))
		}
		if len(batch.Warnings) != 1 {
			t.Fatalf("expected 1 warning, got %v", batch.Warnings)
		}
		if batch.NextCursor != "cur-orig" {
			t.Fatalf("NextCursor=%q want cur-orig", batch.NextCursor)
		}
	})
}

func TestMapPlaidCategoryHintOptionalCategories(t *testing.T) {
	cases := []struct {
		primary  string
		detailed string
		want     string
	}{
		{"GENERAL_SERVICES", "GENERAL_SERVICES_CHILDCARE", "Childcare"},
		{"GENERAL_SERVICES", "GENERAL_SERVICES_EDUCATION", "Education"},
		{"GENERAL_MERCHANDISE", "GENERAL_MERCHANDISE_PET_SUPPLIES", "Pets"},
		{"GENERAL_SERVICES", "GENERAL_SERVICES_VETERINARY", "Pets"},
		{"PERSONAL_CARE", "PERSONAL_CARE_GYMS_AND_FITNESS_CENTERS", "Fitness"},
		{"PERSONAL_CARE", "PERSONAL_CARE_HAIR_AND_BEAUTY", "Personal Care"},
		{"HOME_IMPROVEMENT", "HOME_IMPROVEMENT_REPAIR_AND_MAINTENANCE", "Home Maintenance"},
		{"HOME_IMPROVEMENT", "HOME_IMPROVEMENT_OTHER", "Home Maintenance"},
		{"GOVERNMENT_AND_NON_PROFIT", "GOVERNMENT_AND_NON_PROFIT_DONATIONS", "Gifts & Charity"},
		{"GOVERNMENT_AND_NON_PROFIT", "GOVERNMENT_AND_NON_PROFIT_TAX_PAYMENT", "Taxes"},
		{"GENERAL_SERVICES", "GENERAL_SERVICES_ACCOUNTING_AND_FINANCIAL_PLANNING", "Professional Services"},
	}
	for _, tc := range cases {
		if got := mapPlaidCategoryHint(tc.primary, tc.detailed); got != tc.want {
			t.Errorf("mapPlaidCategoryHint(%q, %q) = %q, want %q", tc.primary, tc.detailed, got, tc.want)
		}
	}
}
