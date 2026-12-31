package rewards

import (
	"testing"

	"cashcache/internal/domain"
)

func strPtr(s string) *string { return &s }

func TestBuiltinCatalogValid(t *testing.T) {
	cat := BuiltinCatalog()
	if len(cat.Cards) < 25 {
		t.Fatalf("expected >= 25 built-in cards, got %d", len(cat.Cards))
	}
	if err := ValidateCatalog(&cat); err != nil {
		t.Fatalf("ValidateCatalog(builtin) failed: %v", err)
	}
	if cat.Source != "builtin" {
		t.Fatalf("expected source=builtin, got %q", cat.Source)
	}
}

func TestValidateCatalogRejectsInvalid(t *testing.T) {
	cases := []CatalogFile{
		{},
		{Cards: []CatalogCard{{ID: "", Name: "No ID"}}},
		{Cards: []CatalogCard{{ID: "dup", Name: "One"}, {ID: "dup", Name: "Two"}}},
		{Cards: []CatalogCard{{ID: "bad-cur", Name: "Bad", Currency: "bitcoin"}}},
		{Cards: []CatalogCard{{ID: "bad-cap", Name: "Bad", Rules: []RewardRule{{Category: "Groceries", Rate: 3, CapPeriod: "weekly"}}}}},
	}
	for i, c := range cases {
		if err := ValidateCatalog(&c); err == nil {
			t.Errorf("case %d: expected validation error, got nil", i)
		}
	}
}

func TestMatchCard(t *testing.T) {
	cards := BuiltinCatalog().Cards

	bcp := domain.Account{
		Name:            "Blue Cash Preferred",
		InstitutionName: strPtr("American Express"),
		Type:            "credit",
	}
	m, score := MatchCard(bcp, cards)
	if m == nil || m.ID != "amex-blue-cash-preferred" || score < 0.9 {
		t.Fatalf("MatchCard(BCP) = (%v, %v), want amex-blue-cash-preferred >= 0.9", m, score)
	}

	csp := domain.Account{
		Name:            "Chase Sapphire Preferred Visa",
		InstitutionName: strPtr("Chase"),
		Type:            "credit",
	}
	m, score = MatchCard(csp, cards)
	if m == nil || m.ID != "chase-sapphire-preferred" {
		t.Fatalf("MatchCard(CSP) = (%v, %v), want chase-sapphire-preferred", m, score)
	}

	generic := domain.Account{
		Name:            "Credit Card",
		InstitutionName: strPtr("Local Credit Union"),
		Type:            "credit",
	}
	if m, _ := MatchCard(generic, cards); m != nil {
		t.Fatalf("expected nil match for generic card, got %s", m.ID)
	}
}

func TestEvaluateExclusionsCapsMissedAndROI(t *testing.T) {
	cat := BuiltinCatalog()
	accounts := []domain.Account{
		{ID: "acc-bcp", Name: "Blue Cash Preferred", InstitutionName: strPtr("American Express"), Type: "credit"},
		{ID: "acc-dc", Name: "Double Cash", InstitutionName: strPtr("Citi"), Type: "credit"},
		{ID: "acc-chk", Name: "Checking", Type: "depository"},
	}

	txns := []domain.Transaction{
		// Supermarket on Double Cash (2%) -> should have used BCP (6%) -> missed 4% of $500 = $20.00
		{ID: "t1", AccountID: "acc-dc", Date: "2026-01-10", DisplayName: "Trader Joe's", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -50000, Status: "posted"},
		// Walmart categorized as Groceries on Double Cash (2%) -> BCP excludes Walmart (1%), so Double Cash is optimal ($0 missed!)
		{ID: "t2", AccountID: "acc-dc", Date: "2026-01-15", DisplayName: "Walmart Supercenter", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -20000, Status: "posted"},
		// BCP supermarket spend crossing the $6,000 annual cap: $5,800 -> then $500 (splits $200 @ 6% + $300 @ 1% = $15 vs Double Cash $10)
		{ID: "t3", AccountID: "acc-bcp", Date: "2026-02-01", DisplayName: "Whole Foods", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -580000, Status: "posted"},
		{ID: "t4", AccountID: "acc-bcp", Date: "2026-03-01", DisplayName: "Kroger", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -50000, Status: "posted"},
		// Post-cap supermarket on BCP (1%) -> should have used Double Cash (2%) -> missed $1.00 on $100
		{ID: "t5", AccountID: "acc-bcp", Date: "2026-04-01", DisplayName: "Safeway", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -10000, Status: "posted"},
		// Actual cash back inflow
		{ID: "t6", AccountID: "acc-chk", Date: "2026-04-05", DisplayName: "Citi Cash Back", CategoryName: strPtr("Cash Back & Rewards"), Type: "income", AmountCents: 12345, Status: "posted"},
	}

	rep := Evaluate(EvalInput{
		Accounts:     accounts,
		Transactions: txns,
		Catalog:      cat,
		Range:        "12m",
		PeriodStart:  "2026-01-01",
		PeriodEnd:    "2026-12-31",
		PeriodDays:   365,
	})

	if rep.Summary.ActualCashbackInflowsCents != 12345 {
		t.Fatalf("actual cashback inflows = %d, want 12345", rep.Summary.ActualCashbackInflowsCents)
	}
	// Expected rewards:
	// t1 (DC): $500 * 2% = $10 (best BCP 6% = $30, missed $20)
	// t2 (DC): $200 * 2% = $4  (BCP excludes walmart -> 1% = $2, missed $0)
	// t3 (BCP): $5800 * 6% = $348 (best BCP, missed $0)
	// t4 (BCP): $200 * 6% + $300 * 1% = $15 (best BCP, DC = $10, missed $0)
	// t5 (BCP): $100 * 1% = $1  (best DC 2% = $2, missed $1)
	// Total est = $378.00 (37800), total missed = $21.00 (2100)
	if rep.Summary.EstimatedRewardsCents != 37800 {
		t.Fatalf("estimated rewards = %d, want 37800", rep.Summary.EstimatedRewardsCents)
	}
	if rep.Summary.MissedRewardsCents != 2100 {
		t.Fatalf("missed rewards = %d, want 2100", rep.Summary.MissedRewardsCents)
	}

	// Verify BCP cap progress shows 100% used ($6,000 / $6,000).
	foundCap := false
	for _, cp := range rep.CapProgress {
		if cp.AccountID == "acc-bcp" && cp.Label == "Groceries" {
			foundCap = true
			if cp.SpentCents != 600000 || cp.UsedPct != 100 {
				t.Fatalf("BCP cap progress = %+v, want spent=600000 used=100%%", cp)
			}
		}
	}
	if !foundCap {
		t.Fatalf("expected BCP Groceries cap progress entry")
	}

	// Verify BCP NetAnnualValueCents = $364 - $95 fee = $269.
	for _, c := range rep.Cards {
		if c.AccountID == "acc-bcp" {
			if c.EstimatedRewardsCents != 36400 || c.NetAnnualValueCents != 26900 {
				t.Fatalf("BCP summary = %+v, want est=36400 net=26900", c)
			}
		}
	}

	// Verify BestCardByCategory picks BCP for Groceries and Double Cash for Everything Else.
	var bestGroceries, bestElse string
	for _, b := range rep.BestCardByCategory {
		if b.Category == "Groceries" {
			bestGroceries = b.CardName
		}
		if b.Category == "Everything Else" {
			bestElse = b.CardName
		}
	}
	if bestGroceries != "Blue Cash Preferred" || bestElse != "Double Cash" {
		t.Fatalf("best cards = (groceries=%q, else=%q), want (Blue Cash Preferred, Double Cash)", bestGroceries, bestElse)
	}
}

func TestParseCatalogPayloadOpenCardDB(t *testing.T) {
	rawArray := []byte(`[
		{
			"id": "us-chase-sapphire-preferred",
			"name": "Chase Sapphire Preferred® Card",
			"country": "us",
			"issuer": "Chase",
			"type": "credit",
			"status": "active",
			"annual_fee": { "amount": 95, "currency": "USD" },
			"rewards": {
				"currency_label": "Ultimate Rewards points",
				"base_rate": { "points_per_dollar": 1 },
				"categories": [
					{ "label": "Dining including eligible delivery services", "points_per_dollar": 3 }
				]
			}
		},
		{
			"id": "us-example-grocery-plus",
			"name": "Example Grocery Plus®",
			"country": "us",
			"issuer": "Example Bank",
			"type": "credit",
			"status": "active",
			"annual_fee": { "amount": 49, "currency": "USD" },
			"rewards": {
				"currency_label": "Cash Back",
				"base_rate": { "percent": 1.5 },
				"categories": [
					{ "label": "US Supermarkets and grocery stores", "percent": 4 },
					{ "label": "Restaurants and dining", "percent": 3 }
				]
			}
		},
		{
			"id": "ca-ignored-card",
			"name": "Canada Card",
			"country": "ca",
			"issuer": "RBC",
			"type": "credit",
			"status": "active",
			"rewards": { "base_rate": { "percent": 2 } }
		},
		{
			"id": "us-old-card",
			"name": "Discontinued Card",
			"country": "us",
			"issuer": "Old Bank",
			"type": "credit",
			"status": "discontinued",
			"rewards": { "base_rate": { "percent": 2 } }
		}
	]`)

	builtinCount := len(BuiltinCatalog().Cards)
	parsed, err := ParseCatalogPayload(rawArray)
	if err != nil {
		t.Fatalf("ParseCatalogPayload(array): %v", err)
	}
	if parsed.Version != "opencard-db" {
		t.Fatalf("expected version=opencard-db, got %q", parsed.Version)
	}
	if len(parsed.Cards) != builtinCount+1 {
		t.Fatalf("expected %d cards (builtin + 1 new US active card), got %d", builtinCount+1, len(parsed.Cards))
	}

	var found *CatalogCard
	for i := range parsed.Cards {
		if parsed.Cards[i].ID == "us-example-grocery-plus" {
			found = &parsed.Cards[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected us-example-grocery-plus in merged catalog")
	}
	if found.AnnualFeeCents != 4900 || found.BaseRate != 1.5 || len(found.Rules) != 2 {
		t.Fatalf("unexpected converted card: %+v", found)
	}
	if found.Rules[0].Category != "Groceries" || len(found.Rules[0].ExcludeMerchants) == 0 {
		t.Fatalf("expected Groceries rule with supermarket exclusions, got %+v", found.Rules[0])
	}

	// Verify wrapped {"cards": [...]} format also works.
	wrapped := append([]byte(`{"cards":`), append(rawArray, '}')...)
	parsedWrapped, err := ParseCatalogPayload(wrapped)
	if err != nil {
		t.Fatalf("ParseCatalogPayload(wrapped): %v", err)
	}
	if len(parsedWrapped.Cards) != builtinCount+1 {
		t.Fatalf("wrapped expected %d cards, got %d", builtinCount+1, len(parsedWrapped.Cards))
	}
}

func TestAnnotateTransactions(t *testing.T) {
	cat := BuiltinCatalog()
	accounts := []domain.Account{
		{ID: "acc-bcp", Name: "Blue Cash Preferred", InstitutionName: strPtr("American Express"), Type: "credit"},
		{ID: "acc-dc", Name: "Double Cash", InstitutionName: strPtr("Citi"), Type: "credit"},
		{ID: "acc-chk", Name: "Checking", Type: "depository"},
	}
	txns := []domain.Transaction{
		{ID: "t1", AccountID: "acc-dc", Date: "2026-06-01", DisplayName: "Trader Joe's", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -10000, Status: "posted"},
		{ID: "t2", AccountID: "acc-dc", Date: "2026-06-02", DisplayName: "Walmart Supercenter", CategoryName: strPtr("Groceries"), Type: "expense", AmountCents: -10000, Status: "posted"},
		{ID: "t3", AccountID: "acc-chk", Date: "2026-06-03", DisplayName: "Paycheck", Type: "income", AmountCents: 250000, Status: "posted"},
	}

	AnnotateTransactions(txns, accounts, cat, nil)

	if txns[0].EstimatedReward == nil {
		t.Fatalf("expected reward estimate on Trader Joe's")
	}
	if txns[0].EstimatedReward.EstimatedCents != 200 || txns[0].EstimatedReward.MissedCents != 400 || txns[0].EstimatedReward.BestCardName != "Blue Cash Preferred" {
		t.Fatalf("unexpected Trader Joe's estimate: %+v", txns[0].EstimatedReward)
	}
	if txns[1].EstimatedReward == nil || txns[1].EstimatedReward.EstimatedCents != 200 || txns[1].EstimatedReward.MissedCents != 0 {
		t.Fatalf("unexpected Walmart estimate (exclusion should prevent missed): %+v", txns[1].EstimatedReward)
	}
	if txns[2].EstimatedReward != nil {
		t.Fatalf("expected nil estimate on checking income txn, got %+v", txns[2].EstimatedReward)
	}
}
