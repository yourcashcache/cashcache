package categorizer

import (
	"testing"

	"cashcache/internal/domain"
)

func TestNormalizeMerchant(t *testing.T) {
	cases := []struct {
		merchant string
		desc     string
		want     string
	}{
		{"", "TST* JOE'S COFFEE #1234", "joe s coffee"},
		{"", "SQ *BLUE BOTTLE COFFEE", "blue bottle coffee"},
		{"", "PURCHASE AUTHORIZED ON 01/15 TRADER JOE'S #0042", "trader joe s"},
		{"", "CHECKCARD 1234 TARGET 00001234", "target"},
		{"Starbucks", "STARBUCKS STORE 12345", "starbucks"},
		{"", "AB", ""},
	}
	for _, tc := range cases {
		got := NormalizeMerchant(tc.merchant, tc.desc)
		if got != tc.want {
			t.Errorf("NormalizeMerchant(%q, %q) = %q, want %q", tc.merchant, tc.desc, got, tc.want)
		}
	}
}

func TestInferCategoryHint(t *testing.T) {
	cases := []struct {
		merchant string
		desc     string
		amount   int64
		want     string
	}{
		// Payments & Transfers
		{"", "PAYMENT THANK YOU", 50000, "Credit Card Payment"},
		{"", "CHASE CARD AUTOPAY", -120000, "Credit Card Payment"},
		{"", "Zelle transfer to Alex", -20000, "Account Transfer"},
		{"", "Online Transfer to Savings", -50000, "Account Transfer"},

		// Inflows
		{"", "ACME CORP PAYROLL ADP", 350000, "Salary"},
		{"", "INTEREST PAID", 1250, "Dividends & Interest"},
		{"", "SAVINGS INTEREST CREDIT", 1850, "Dividends & Interest"},
		{"", "IRS TREAS TAX REFUND", 90000, "Other Income"},
		{"", "DISCOVER CASHBACK BONUS", 2500, "Cash Back & Rewards"},
		{"", "APPLE CARD DAILY CASH", 412, "Cash Back & Rewards"},
		{"", "CHASE REWARDS REDEMPTION", 5000, "Cash Back & Rewards"},
		{"", "AMEX OFFER STATEMENT CREDIT", 1500, "Cash Back & Rewards"},
		{"", "RAKUTEN CASH BACK", 3200, "Cash Back & Rewards"},
		{"", "BILT REWARDS RENT", -250000, "Housing"},
		// Inflow-only categories should NOT trigger on outflows
		{"", "PAYROLL SERVICE FEE", -500, ""},
		{"", "CASHBACK FEE", -500, ""},

		// High-specificity overrides
		{"", "COSTCO GAS #123", -5500, "Transportation"},
		{"", "COSTCO WHOLESALE #123", -22000, "Groceries"},
		{"", "UBER EATS", -3200, "Dining Out"},
		{"", "UBER TRIP", -1800, "Transportation"},
		{"", "AMAZON FRESH", -9500, "Groceries"},
		{"", "AMAZON PRIME*AB12", -1499, "Subscriptions"},
		{"", "AMAZON.COM", -4200, "Shopping"},
		{"", "WALMART PHARMACY", -1500, "Healthcare"},
		{"", "WALMART SUPERCENTER", -6500, "Shopping"},
		{"", "DELTA DENTAL", -4000, "Insurance"},
		{"", "DELTA AIR LINES", -35000, "Travel"},

		// Standard categories
		{"", "Trader Joe's #102", -8400, "Groceries"},
		{"", "Netflix.com", -1599, "Subscriptions"},
		{"", "GEICO Auto Insurance", -14500, "Insurance"},
		{"", "Walgreens #442", -1850, "Healthcare"},
		{"", "Shell Oil 1234", -4800, "Transportation"},
		{"", "Starbucks Store #12", -675, "Dining Out"},
		{"", "City Electric Utility", -12000, "Utilities"},
		{"", "Comcast Xfinity", -7999, "Utilities"},
		{"", "Home Depot #55", -11000, "Home Maintenance"},
		{"", "Marriott Hotel", -22000, "Travel"},
		{"", "AMC Theatres", -3400, "Entertainment"},
		{"", "Target #1234", -5400, "Shopping"},
		{"", "REI CO-OP", -12000, "Shopping"},

		// Optional household & family categories
		{"", "Brightwheel Tuition", -185000, "Childcare"},
		{"", "KinderCare Learning", -160000, "Childcare"},
		{"", "Bark Plaza Doggy Daycare", -6500, "Pets"},
		{"", "Chewy.com", -7200, "Pets"},
		{"", "Planet Fitness", -2499, "Fitness"},
		{"", "Sephora #21", -5800, "Personal Care"},
		{"", "TurboTax Online", -11900, "Taxes"},
		{"", "GoFundMe Donation", -5000, "Gifts & Charity"},
		{"", "Kumon Math Center", -15000, "Education"},
		{"", "Goldfish Swim School", -11000, "Kids Activities"},

		// Word-boundary safety: short tokens must NOT false-match substrings
		{"", "CURRENT BALANCE", -100, ""},
		{"", "WEBPAY SETTLEMENT", -100, ""},
		{"", "SINGAPORE AIRLINES", -100, "Travel"},
		{"", "MYSTERY SHOP XYZ", -100, ""},
	}
	for _, tc := range cases {
		got := InferCategoryHint(tc.merchant, tc.desc, tc.amount)
		if got != tc.want {
			t.Errorf("InferCategoryHint(%q, %q, %d) = %q, want %q", tc.merchant, tc.desc, tc.amount, got, tc.want)
		}
	}
}

func TestBuildMerchantHistoryAndResolvePrecedence(t *testing.T) {
	catGroceries := "cat-groceries"
	catDining := "cat-dining"
	catShopping := "cat-shopping"
	catTravel := "cat-travel"
	userMod := "2026-12-01T00:00:00Z"

	catIDByName := map[string]string{
		"groceries":  catGroceries,
		"dining out": catDining,
		"shopping":   catShopping,
		"travel":     catTravel,
	}

	// 2 auto-categorized votes for dining (weight 2) vs 1 user-modified vote for groceries (weight 3) -> groceries wins!
	history := BuildMerchantHistory([]domain.Transaction{
		{OriginalDescription: "MYSTERY CORNER #10", DisplayName: "Mystery Corner", CategoryID: &catDining},
		{OriginalDescription: "MYSTERY CORNER #22", DisplayName: "Mystery Corner", CategoryID: &catDining},
		{OriginalDescription: "MYSTERY CORNER #99", DisplayName: "Mystery Corner", CategoryID: &catGroceries, UserModifiedAt: &userMod},
	})

	// 1. Learned history overrides both provider hint and heuristic
	cid, src, _ := ResolveCategory("", "MYSTERY CORNER #55", -4000, "Travel", catIDByName, history)
	if cid == nil || *cid != catGroceries || src != "history" {
		t.Fatalf("expected history override -> %q, got cid=%v src=%q", catGroceries, cid, src)
	}

	// 2. Provider hint overrides heuristic when no history match exists
	cid, src, hint := ResolveCategory("", "TARGET #1234", -4000, "Travel", catIDByName, history)
	if cid == nil || *cid != catTravel || src != "provider" || hint != "Travel" {
		t.Fatalf("expected provider hint -> %q, got cid=%v src=%q hint=%q", catTravel, cid, src, hint)
	}

	// 3. Heuristic fallback when no history or provider hint exists
	cid, src, hint = ResolveCategory("", "TARGET #1234", -4000, "", catIDByName, history)
	if cid == nil || *cid != catShopping || src != "heuristic" || hint != "Shopping" {
		t.Fatalf("expected heuristic -> %q, got cid=%v src=%q hint=%q", catShopping, cid, src, hint)
	}

	// 4. Unknown merchant returns nil
	cid, src, hint = ResolveCategory("", "UNKNOWN LOCAL VENDOR 999", -1000, "", catIDByName, history)
	if cid != nil || src != "" || hint != "" {
		t.Fatalf("expected nil match, got cid=%v src=%q hint=%q", cid, src, hint)
	}
}

func TestCandidateChainFallbackAndFuzzyHistory(t *testing.T) {
	defaultCats := map[string]string{
		"housing":       "cat-housing",
		"shopping":      "cat-shopping",
		"subscriptions": "cat-subs",
		"entertainment": "cat-ent",
	}

	// Default DB without optional categories falls back safely.
	cid, src, hint := ResolveCategory("", "HOME DEPOT #55", -11000, "", defaultCats, nil)
	if cid == nil || *cid != "cat-housing" || src != "heuristic" || hint != "Housing" {
		t.Fatalf("Home Depot fallback = (%v, %q, %q), want (cat-housing, heuristic, Housing)", cid, src, hint)
	}
	cid, src, hint = ResolveCategory("", "CHEWY.COM", -7200, "", defaultCats, nil)
	if cid == nil || *cid != "cat-shopping" || src != "heuristic" || hint != "Shopping" {
		t.Fatalf("Chewy fallback = (%v, %q, %q), want (cat-shopping, heuristic, Shopping)", cid, src, hint)
	}

	// When optional categories exist, they take precedence.
	withOptional := map[string]string{
		"housing":          "cat-housing",
		"home maintenance": "cat-home-maint",
		"shopping":         "cat-shopping",
		"pets":             "cat-pets",
		"daycare":          "cat-daycare",
	}
	cid, src, hint = ResolveCategory("", "HOME DEPOT #55", -11000, "", withOptional, nil)
	if cid == nil || *cid != "cat-home-maint" || src != "heuristic" || hint != "Home Maintenance" {
		t.Fatalf("Home Depot optional = (%v, %q, %q), want (cat-home-maint, heuristic, Home Maintenance)", cid, src, hint)
	}
	cid, src, hint = ResolveCategory("", "CHEWY.COM", -7200, "", withOptional, nil)
	if cid == nil || *cid != "cat-pets" || src != "heuristic" || hint != "Pets" {
		t.Fatalf("Chewy optional = (%v, %q, %q), want (cat-pets, heuristic, Pets)", cid, src, hint)
	}

	// Plaid hint "Childcare" matches alias "Daycare" via ExpandCategoryCandidates.
	cid, src, hint = ResolveCategory("", "LITTLE ACORNS LLC", -150000, "Childcare", withOptional, nil)
	if cid == nil || *cid != "cat-daycare" || src != "provider" || hint != "Daycare" {
		t.Fatalf("Childcare alias = (%v, %q, %q), want (cat-daycare, provider, Daycare)", cid, src, hint)
	}
	// When no childcare alias exists, Plaid hint "Childcare" returns nil (never misfiles).
	cid, src, hint = ResolveCategory("", "LITTLE ACORNS LLC", -150000, "Childcare", defaultCats, nil)
	if cid != nil || src != "" || hint != "" {
		t.Fatalf("Childcare without category should be nil, got (%v, %q, %q)", cid, src, hint)
	}

	// Fuzzy 3-gram history matches similar merchant strings but rejects unrelated short strings.
	learned := map[string]string{
		"brightwheel tuition dec": "cat-daycare",
		"cafe":                    "cat-ent",
	}
	cid, src, _ = ResolveCategory("", "BRIGHTWHEEL TUITION JAN", -150000, "", withOptional, learned)
	if cid == nil || *cid != "cat-daycare" || src != "history" {
		t.Fatalf("fuzzy history match = (%v, %q), want (cat-daycare, history)", cid, src)
	}
	cid, src, _ = ResolveCategory("", "CAFES", -500, "", withOptional, learned)
	if cid != nil || src != "" {
		t.Fatalf("expected short history key 'cafe' (len 4) not to fuzzy-match 'cafes', got (%v, %q)", cid, src)
	}
	cid, src, _ = ResolveCategory("", "CAFE", -500, "", withOptional, learned)
	if cid == nil || *cid != "cat-ent" || src != "history" {
		t.Fatalf("expected exact match for 'cafe', got (%v, %q)", cid, src)
	}
	cid, src, _ = ResolveCategory("", "COMPLETELY DIFFERENT PLACE", -1000, "", withOptional, learned)
	if cid != nil || src != "" {
		t.Fatalf("expected unrelated merchant not to fuzzy-match, got (%v, %q)", cid, src)
	}
}

func TestCashBackOverridesGenericProviderHint(t *testing.T) {
	withCashBack := map[string]string{
		"dividends & interest": "cat-div",
		"cash back & rewards":  "cat-cb",
		"other income":         "cat-other",
		"shopping":             "cat-shop",
	}
	withoutCashBack := map[string]string{
		"dividends & interest": "cat-div",
		"other income":         "cat-other",
	}

	cid, src, hint := ResolveCategory("", "DISCOVER CASHBACK BONUS", 2500, "Dividends & Interest", withCashBack, nil)
	if cid == nil || *cid != "cat-cb" || src != "heuristic" || hint != "Cash Back & Rewards" {
		t.Fatalf("cashback w/ Dividends & Interest hint = (%v, %q, %q), want (cat-cb, heuristic, Cash Back & Rewards)", cid, src, hint)
	}

	cid, src, hint = ResolveCategory("", "CHASE REWARDS REDEMPTION", 5000, "Other Income", withCashBack, nil)
	if cid == nil || *cid != "cat-cb" || src != "heuristic" || hint != "Cash Back & Rewards" {
		t.Fatalf("rewards w/ Other Income hint = (%v, %q, %q), want (cat-cb, heuristic, Cash Back & Rewards)", cid, src, hint)
	}

	cid, src, hint = ResolveCategory("", "DISCOVER CASHBACK BONUS", 2500, "Dividends & Interest", withoutCashBack, nil)
	if cid == nil || *cid != "cat-other" || src != "heuristic" || hint != "Other Income" {
		t.Fatalf("cashback fallback = (%v, %q, %q), want (cat-other, heuristic, Other Income)", cid, src, hint)
	}

	// Explicit learned merchant history still takes precedence.
	history := map[string]string{
		"discover cashback bonus": "cat-shop",
	}
	cid, src, _ = ResolveCategory("", "DISCOVER CASHBACK BONUS", 2500, "Dividends & Interest", withCashBack, history)
	if cid == nil || *cid != "cat-shop" || src != "history" {
		t.Fatalf("history override = (%v, %q), want (cat-shop, history)", cid, src)
	}
}
