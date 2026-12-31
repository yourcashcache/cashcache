package simplefin

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClaimAndSync(t *testing.T) {
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/claim":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST /claim, got %s", r.Method)
			}
			accessURL := strings.Replace(ts.URL, "http://", "http://user123:secretpass@", 1) + "/simplefin"
			_, _ = w.Write([]byte(accessURL))
		case "/simplefin/accounts":
			u, p, ok := r.BasicAuth()
			if !ok || u != "user123" || p != "secretpass" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"errors": []string{},
				"accounts": []map[string]any{
					{
						"org":               map[string]string{"name": "Demo Bank"},
						"id":                "sfin-chk-1",
						"name":              "Checking",
						"currency":          "USD",
						"balance":           "1250.50",
						"available-balance": "1200.00",
						"balance-date":      1766793600,
						"transactions": []map[string]any{
							{
								"id":          "tx-1",
								"posted":      1766707200,
								"amount":      "-45.25",
								"description": "Grocery Store",
								"payee":       "Whole Foods",
								"pending":     false,
							},
							{
								"id":            "tx-2",
								"transacted_at": 1766793600,
								"amount":        "-12.00",
								"description":   "Coffee Shop",
								"pending":       true,
							},
						},
					},
					{
						"org":      map[string]string{"name": "Demo Broker"},
						"id":       "sfin-inv-1",
						"name":     "Taxable Brokerage",
						"currency": "USD",
						"balance":  "10000.00",
						"holdings": []map[string]any{
							{
								"id":           "h-1",
								"symbol":       "VTI",
								"description":  "Vanguard Total Stock Market ETF",
								"shares":       "35.5",
								"market_value": "10000.00",
								"cost_basis":   "8500.00",
							},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	client := &Client{HTTPClient: &http.Client{}, allowInsecureHTTP: true}
	token := base64.StdEncoding.EncodeToString([]byte(ts.URL + "/claim"))
	accessURL, err := client.ClaimSetupToken(t.Context(), token)
	if err != nil {
		t.Fatalf("ClaimSetupToken: %v", err)
	}
	if accessURL.String() != "[REDACTED]" {
		t.Fatalf("expected redacted accessURL string")
	}

	batch, err := client.Sync(t.Context(), accessURL.Reveal(), "")
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if batch.NeedsReauth {
		t.Fatal("unexpected NeedsReauth")
	}
	if len(batch.Accounts) != 2 {
		t.Fatalf("got %d accounts, want 2", len(batch.Accounts))
	}
	if batch.Accounts[0].CurrentBalanceCents != 125050 {
		t.Fatalf("got balance %d, want 125050", batch.Accounts[0].CurrentBalanceCents)
	}
	if batch.Accounts[1].Type != "investment" {
		t.Fatalf("expected investment account, got %s", batch.Accounts[1].Type)
	}
	if len(batch.Transactions) != 2 || batch.Transactions[0].AmountCents != -4525 || !batch.Transactions[1].Pending {
		t.Fatalf("unexpected transactions: %+v", batch.Transactions)
	}
	if len(batch.Holdings) != 1 || batch.Holdings[0].QuantityMicros != 35500000 || batch.Holdings[0].MarketValueCents != 1000000 {
		t.Fatalf("unexpected holdings: %+v", batch.Holdings)
	}
}

func TestSync403NeedsReauthAndNoSecretLeak(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()

	client := &Client{HTTPClient: &http.Client{}, allowInsecureHTTP: true}
	accessURL := strings.Replace(ts.URL, "http://", "http://alice:topsecret@", 1)
	batch, err := client.Sync(t.Context(), accessURL, "")
	if err != nil {
		if strings.Contains(err.Error(), "topsecret") {
			t.Fatalf("secret leaked in error: %v", err)
		}
		t.Fatalf("unexpected error: %v", err)
	}
	if !batch.NeedsReauth {
		t.Fatal("expected NeedsReauth=true on 403")
	}

	// Unreachable host must also never leak embedded credentials.
	_, err = client.Sync(t.Context(), "http://alice:topsecret@127.0.0.1:1", "")
	if err == nil {
		t.Fatal("expected error for unreachable host")
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("secret leaked in connection error: %v", err)
	}
}

func TestBlocksSSRFByDefault(t *testing.T) {
	client := NewClient()
	for _, raw := range []string{
		"http://beta-bridge.simplefin.org/claim",
		"https://127.0.0.1/claim",
		"https://10.0.0.1/claim",
		"https://100.64.0.1/claim",
		"https://169.254.169.254/latest/meta-data",
	} {
		tok := base64.StdEncoding.EncodeToString([]byte(raw))
		if _, err := client.ClaimSetupToken(t.Context(), tok); err == nil {
			t.Errorf("expected ClaimSetupToken(%q) to be blocked", raw)
		}
		if _, err := client.Sync(t.Context(), raw, ""); err == nil {
			t.Errorf("expected Sync(%q) to be blocked", raw)
		}
	}
}

func TestInferAccountTypeCreditCards(t *testing.T) {
	cases := []struct {
		name        string
		hasHoldings bool
		wantType    string
		wantSub     string
	}{
		{"American Express Blue Cash Preferred® (2001)", false, "credit", "credit_card"},
		{"American Express High Yield Savings", false, "depository", "savings"},
		{"Chase Sapphire Reserve", false, "credit", "credit_card"},
		{"Citi Double Cash", false, "credit", "credit_card"},
		{"Capital One Checking", false, "depository", "checking"},
		{"Vanguard Brokerage", true, "investment", "brokerage"},
		{"Home Mortgage", false, "loan", "mortgage"},
	}
	for _, tc := range cases {
		gotType, gotSub := inferAccountType(tc.name, tc.hasHoldings)
		if gotType != tc.wantType || gotSub != tc.wantSub {
			t.Errorf("inferAccountType(%q, %v) = (%q, %q), want (%q, %q)",
				tc.name, tc.hasHoldings, gotType, gotSub, tc.wantType, tc.wantSub)
		}
	}
}

func TestSyncFollowsSameOrigin307AndBlocksCrossOriginRedirect(t *testing.T) {
	t.Run("follows multi-hop same-origin 307 preserving Basic Auth", func(t *testing.T) {
		var paths []string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, p, ok := r.BasicAuth()
			if !ok || u != "user123" || p != "secretpass" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			paths = append(paths, r.URL.RequestURI())
			switch r.URL.Path {
			case "/simplefin/accounts":
				if r.URL.Query().Get("poll") == "1" {
					http.Redirect(w, r, "/simplefin/accounts-ready", http.StatusTemporaryRedirect)
					return
				}
				http.Redirect(w, r, "/simplefin/accounts?poll=1", http.StatusTemporaryRedirect)
			case "/simplefin/accounts-ready":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"errors": []string{},
					"accounts": []map[string]any{
						{
							"org":      map[string]string{"name": "Demo Bank"},
							"id":       "sfin-307-1",
							"name":     "Checking",
							"currency": "USD",
							"balance":  "500.00",
						},
					},
				})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer ts.Close()

		client := NewClient()
		client.EnableInsecureTestMode()
		accessURL := strings.Replace(ts.URL, "http://", "http://user123:secretpass@", 1) + "/simplefin"
		batch, err := client.Sync(t.Context(), accessURL, "prev-cursor")
		if err != nil {
			t.Fatalf("Sync failed on multi-hop same-origin 307: %v", err)
		}
		if len(paths) != 3 || paths[1] != "/simplefin/accounts?poll=1" || paths[2] != "/simplefin/accounts-ready" {
			t.Fatalf("unexpected poll paths: %v", paths)
		}
		if len(batch.Accounts) != 1 || batch.Accounts[0].ExternalID != "sfin-307-1" {
			t.Fatalf("unexpected accounts: %+v", batch.Accounts)
		}
	})

	t.Run("blocks cross-origin 307 without leaking credentials", func(t *testing.T) {
		otherHits := 0
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			otherHits++
			w.WriteHeader(http.StatusOK)
		}))
		defer other.Close()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/steal", http.StatusTemporaryRedirect)
		}))
		defer ts.Close()

		client := NewClient()
		client.EnableInsecureTestMode()
		accessURL := strings.Replace(ts.URL, "http://", "http://alice:supersecret@", 1) + "/simplefin"
		_, err := client.Sync(t.Context(), accessURL, "prev-cursor")
		if err == nil {
			t.Fatal("expected error on cross-origin redirect")
		}
		if !strings.Contains(err.Error(), "blocked cross-origin redirect") {
			t.Fatalf("expected cross-origin redirect message, got: %v", err)
		}
		if strings.Contains(err.Error(), "supersecret") {
			t.Fatalf("credentials leaked in error: %v", err)
		}
		if otherHits != 0 {
			t.Fatalf("expected cross-origin server to receive 0 requests, got %d", otherHits)
		}
	})

	t.Run("rejects redirect loop after max hops", func(t *testing.T) {
		hits := 0
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			http.Redirect(w, r, "/simplefin/accounts", http.StatusTemporaryRedirect)
		}))
		defer ts.Close()

		client := NewClient()
		client.EnableInsecureTestMode()
		accessURL := strings.Replace(ts.URL, "http://", "http://alice:loopsecret@", 1) + "/simplefin"
		_, err := client.Sync(t.Context(), accessURL, "prev-cursor")
		if err == nil {
			t.Fatal("expected error on redirect loop")
		}
		if !strings.Contains(err.Error(), "exceeded redirect limit") {
			t.Fatalf("expected redirect limit message, got: %v", err)
		}
		if strings.Contains(err.Error(), "loopsecret") {
			t.Fatalf("credentials leaked in error: %v", err)
		}
		if hits != maxSimpleFINRedirects+1 {
			t.Fatalf("expected exactly %d requests, got %d", maxSimpleFINRedirects+1, hits)
		}
	})

	t.Run("reports timeout clearly without leaking credentials", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(250 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		client := NewClient()
		client.EnableInsecureTestMode()
		client.HTTPClient.Timeout = 50 * time.Millisecond
		accessURL := strings.Replace(ts.URL, "http://", "http://alice:timeoutsecret@", 1) + "/simplefin"
		_, err := client.Sync(t.Context(), accessURL, "prev-cursor")
		if err == nil {
			t.Fatal("expected timeout error")
		}
		if !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("expected timeout message, got: %v", err)
		}
		if strings.Contains(err.Error(), "timeoutsecret") {
			t.Fatalf("credentials leaked in error: %v", err)
		}
	})
}
