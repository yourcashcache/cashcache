package healthcare

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cashcache/internal/crypto"
)

func TestStateTableAndCommunityRating(t *testing.T) {
	if len(StateSilverAge40Cents) != 51 {
		t.Fatalf("expected 51 state/DC entries, got %d", len(StateSilverAge40Cents))
	}
	if _, ok := StateSilverAge40Cents["DC"]; !ok {
		t.Fatal("missing DC in StateSilverAge40Cents")
	}

	// Standard 3:1 age curve: age 64 should be ~3.0 / 1.278 of age 40
	rel64 := AgeRelativeTo40(64, "NC")
	if math.Abs(rel64-(3.0/1.278)) > 0.001 {
		t.Fatalf("unexpected NC age-64 ratio: %.4f", rel64)
	}
	// Community-rated states NY & VT: flat adult rate regardless of age
	for _, st := range []string{"NY", "VT"} {
		if r := AgeRelativeTo40(64, st); r != 1.0 {
			t.Fatalf("expected %s adult community rating 1.0, got %.4f", st, r)
		}
		if r := AgeRelativeTo40(10, st); r != 0.58 {
			t.Fatalf("expected %s child community rating 0.58, got %.4f", st, r)
		}
	}
}

func TestHouseholdPremiumAndChildCap(t *testing.T) {
	q := FallbackQuote("NC", "North Carolina")
	if q.Source != "state_2026" || q.Age40SilverMonthlyCents != 63800 {
		t.Fatalf("unexpected fallback quote: %+v", q)
	}

	// 4 children under 21: ACA caps billing at the 3 oldest under 21.
	// Age 22 is billed separately as a young adult. Age 26 rolls off completely.
	t4, s4 := EstimateHouseholdMonthlyPremiumCents(q, "silver", []int{40}, []int{19, 17, 15, 4, 22, 26})
	t3, s3 := EstimateHouseholdMonthlyPremiumCents(q, "silver", []int{40}, []int{19, 17, 15, 22})
	if t4 != t3 || s4 != s3 {
		t.Fatalf("expected 4th under-21 child and age-26 child to add $0: got (%d,%d) vs (%d,%d)", t4, s4, t3, s3)
	}
	if t4 != s4 {
		t.Fatalf("expected silver tier to equal SLCSP: %d vs %d", t4, s4)
	}

	bronze, _ := EstimateHouseholdMonthlyPremiumCents(q, "bronze", []int{55}, nil)
	gold, _ := EstimateHouseholdMonthlyPremiumCents(q, "gold", []int{55}, nil)
	if !(bronze < gold) {
		t.Fatalf("expected bronze (%d) < gold (%d)", bronze, gold)
	}
}

func TestFPLAndAPTCCliff(t *testing.T) {
	if got := FPLAnnualCents(1, "CA"); got != 1_596_000 {
		t.Fatalf("unexpected 1-person contiguous FPL: %d", got)
	}
	if got := FPLAnnualCents(2, "CA"); got != 2_164_000 {
		t.Fatalf("unexpected 2-person contiguous FPL: %d", got)
	}
	if got := FPLAnnualCents(1, "AK"); got != 1_995_000 {
		t.Fatalf("unexpected 1-person AK FPL: %d", got)
	}
	if got := FPLAnnualCents(1, "HI"); got != 1_836_000 {
		t.Fatalf("unexpected 1-person HI FPL: %d", got)
	}

	// Just below 400% FPL for 2 people ($86,560) should receive substantial APTC.
	aptcUnder, fplPctUnder, fpl400, overUnder := EstimateAPTC(8_500_000, 2, "NC", 220_000)
	if fpl400 != 8_656_000 || overUnder || aptcUnder <= 0 || fplPctUnder >= 400 {
		t.Fatalf("expected APTC below cliff: aptc=%d fplPct=%.1f fpl400=%d over=%v", aptcUnder, fplPctUnder, fpl400, overUnder)
	}
	// Just above 400% FPL should hit the cliff: $0 APTC and overCliff=true.
	aptcOver, fplPctOver, _, overCliff := EstimateAPTC(9_000_000, 2, "NC", 220_000)
	if !overCliff || aptcOver != 0 || fplPctOver <= 400 {
		t.Fatalf("expected cliff above 400%% FPL: aptc=%d fplPct=%.1f over=%v", aptcOver, fplPctOver, overCliff)
	}
}

func TestCMSLookupAndErrorSanitization(t *testing.T) {
	const secretKey = "test-super-secret-cms-key"
	var sawKey string

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/counties/by/zip/27360", func(w http.ResponseWriter, r *http.Request) {
		sawKey = r.URL.Query().Get("apikey")
		if sawKey != secretKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"counties": []map[string]any{
				{"fips": "37057", "name": "Davidson County", "state": "NC"},
			},
		})
	})
	mux.HandleFunc("/api/v1/counties/by/zip/94107", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"counties": []map[string]any{
				{"fips": "06075", "name": "San Francisco County", "state": "CA"},
			},
		})
	})
	mux.HandleFunc("/api/v1/plans/search", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Place struct {
				State string `json:"state"`
			} `json:"place"`
			Year int `json:"year"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Place.State == "CA" {
			_ = json.NewEncoder(w).Encode(map[string]any{"plans": []any{}})
			return
		}
		if req.Year > 2026 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"unsupported year"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"plans": []map[string]any{
				{"metal_level": "Bronze", "premium": 450.25},
				{"metal_level": "Silver", "premium": 590.00, "deductibles": []map[string]any{{"amount": 4500}}, "moops": []map[string]any{{"amount": 8900}}},
				{"metal_level": "Silver", "premium": 612.50, "deductible": 5000, "out_of_pocket_max": 9100},
				{"metal_level": "Silver", "premium": 650.00, "deductibles": []map[string]any{{"amount": 4000}}, "moops": []map[string]any{{"amount": 8500}}},
				{"metal_level": "Gold", "premium": 710.00},
			},
		})
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	svc := NewService(nil, nil, crypto.RedactedString(secretKey), nil)
	svc.SetBaseURL(ts.URL)
	svc.SetHTTPClient(ts.Client())

	q, err := svc.LookupByZIP(context.Background(), "27360", true)
	if err != nil {
		t.Fatalf("LookupByZIP NC failed: %v", err)
	}
	if q.Source != "cms_live" || q.CountyName != "Davidson County" || q.PlanYear != 2026 {
		t.Fatalf("unexpected NC live quote: %+v", q)
	}
	if q.Age40SilverMonthlyCents != 61250 || q.Age40BronzeMonthlyCents != 45025 || q.Age40GoldMonthlyCents != 71000 {
		t.Fatalf("unexpected tier premiums: %+v", q)
	}
	if q.TypicalSilverDeductibleCents == 0 || q.TypicalSilverMOOPCents == 0 {
		t.Fatalf("expected deductible & MOOP to be extracted: %+v", q)
	}

	// State-based exchange (CA) gracefully falls back to 2026 state benchmark.
	caQ, err := svc.LookupByZIP(context.Background(), "94107", true)
	if err != nil {
		t.Fatalf("LookupByZIP CA failed: %v", err)
	}
	if caQ.Source != "state_2026" || caQ.Age40SilverMonthlyCents != StateSilverAge40Cents["CA"] || !strings.Contains(caQ.Note, "State-based exchange") {
		t.Fatalf("unexpected CA fallback quote: %+v", caQ)
	}

	// Invalid key returns ErrInvalidAPIKey and never leaks the key string.
	badSvc := NewService(nil, nil, crypto.RedactedString("bad-secret-value-1234"), nil)
	badSvc.SetBaseURL(ts.URL)
	badSvc.SetHTTPClient(ts.Client())
	_, err = badSvc.LookupByZIP(context.Background(), "27360", true)
	if !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("expected ErrInvalidAPIKey, got %v", err)
	}
	if strings.Contains(err.Error(), "bad-secret-value-1234") {
		t.Fatalf("API key leaked in error: %v", err)
	}
}

func TestReencryptAPIKeySetting(t *testing.T) {
	oldKey := make([]byte, 32)
	newKey := make([]byte, 32)
	for i := range oldKey {
		oldKey[i] = byte(i + 1)
		newKey[i] = byte(i + 101)
	}
	oldCipher, err := crypto.NewCipher(oldKey)
	if err != nil {
		t.Fatal(err)
	}
	newCipher, err := crypto.NewCipher(newKey)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := oldCipher.EncryptSystem(CMSKeyCipherPurpose, CMSKeyCipherRecordID, "my-cms-api-key-9876")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(storedAPIKey{
		EncryptedKey: enc,
		MaskedHint:   maskAPIKey("my-cms-api-key-9876"),
		UpdatedAt:    "2026-12-31T00:00:00Z",
	})

	rotated, err := ReencryptAPIKeySetting(oldCipher, newCipher, string(raw))
	if err != nil {
		t.Fatalf("ReencryptAPIKeySetting failed: %v", err)
	}
	var rec storedAPIKey
	if err := json.Unmarshal([]byte(rotated), &rec); err != nil {
		t.Fatal(err)
	}
	plain, err := newCipher.DecryptSystem(CMSKeyCipherPurpose, CMSKeyCipherRecordID, rec.EncryptedKey)
	if err != nil {
		t.Fatalf("decrypt rotated key failed: %v", err)
	}
	if plain != "my-cms-api-key-9876" {
		t.Fatalf("unexpected rotated plaintext: %q", plain)
	}
}
