package rentcast

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cashcache/internal/crypto"
)

func TestGetValuationSuccessAndErrors(t *testing.T) {
	const testKey = "rc-secret-test-key-xyz"
	mode := "ok"
	var gotKey string
	var gotAddr string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Api-Key")
		gotAddr = r.URL.Query().Get("address")
		switch mode {
		case "ok":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"price":          700000.45,
				"priceRangeLow":  665000.00,
				"priceRangeHigh": 735000.00,
			})
		case "404":
			w.WriteHeader(http.StatusNotFound)
		case "429":
			w.WriteHeader(http.StatusTooManyRequests)
		case "401":
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer ts.Close()

	c := NewClient(crypto.RedactedString(testKey))
	c.BaseURL = ts.URL

	val, err := c.GetValuation(t.Context(), "123 Main St, Austin, TX 78701")
	if err != nil {
		t.Fatalf("GetValuation ok: %v", err)
	}
	if gotKey != testKey {
		t.Fatalf("expected X-Api-Key header %q, got %q", testKey, gotKey)
	}
	if gotAddr != "123 Main St, Austin, TX 78701" {
		t.Fatalf("unexpected address query param: %q", gotAddr)
	}
	if val.PriceCents != 70000045 {
		t.Fatalf("PriceCents = %d, want 70000045", val.PriceCents)
	}
	if val.PriceLowCents == nil || *val.PriceLowCents != 66500000 {
		t.Fatalf("PriceLowCents = %v, want 66500000", val.PriceLowCents)
	}
	if val.PriceHighCents == nil || *val.PriceHighCents != 73500000 {
		t.Fatalf("PriceHighCents = %v, want 73500000", val.PriceHighCents)
	}

	for _, m := range []string{"404", "429", "401"} {
		mode = m
		_, err := c.GetValuation(t.Context(), "123 Main St")
		if err == nil {
			t.Fatalf("expected error for mode %s", m)
		}
		if strings.Contains(err.Error(), testKey) {
			t.Fatalf("API key leaked in error: %v", err)
		}
	}
}
