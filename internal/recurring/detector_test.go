package recurring

import (
	"testing"

	"cashcache/internal/domain"
)

func TestDetectPatterns(t *testing.T) {
	txns := []domain.Transaction{
		// Monthly Netflix (3 hits, exact -> high confidence)
		{AccountID: "a1", AccountName: "Checking", Date: "2026-10-05", AmountCents: -1599, DisplayName: "NETFLIX.COM #123", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-11-05", AmountCents: -1599, DisplayName: "NETFLIX.COM #456", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-05", AmountCents: -1599, DisplayName: "NETFLIX.COM #789", Status: "posted", Type: "expense"},
		// Biweekly Payroll (2 hits -> medium confidence)
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-04", AmountCents: 220000, DisplayName: "ACME PAYROLL", Status: "posted", Type: "income"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-18", AmountCents: 220000, DisplayName: "ACME PAYROLL", Status: "posted", Type: "income"},
		// Already covered by existing rule
		{AccountID: "a1", AccountName: "Checking", Date: "2026-11-01", AmountCents: -180000, DisplayName: "Apartment Rent", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-01", AmountCents: -180000, DisplayName: "Apartment Rent", Status: "posted", Type: "expense"},
		// Irregular coffee shop (too wide amount variance or irregular)
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-02", AmountCents: -500, DisplayName: "Random Store", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-20", AmountCents: -15000, DisplayName: "Random Store", Status: "posted", Type: "expense"},
	}

	existing := []domain.RecurringRule{
		{ID: "r1", AccountID: "a1", Name: "Apartment Rent", IsActive: true},
	}

	sugg := DetectPatterns(txns, existing, "2026-12-27")
	if len(sugg) != 2 {
		t.Fatalf("expected 2 suggestions, got %d: %+v", len(sugg), sugg)
	}
	if sugg[0].Frequency != "monthly" || sugg[0].Confidence != "high" || sugg[0].NextExpectedDate != "2027-01-05" {
		t.Fatalf("unexpected top suggestion: %+v", sugg[0])
	}
	if sugg[1].Frequency != "biweekly" || sugg[1].Type != "income" {
		t.Fatalf("unexpected second suggestion: %+v", sugg[1])
	}
}

func TestDetectPatternsYearlyVariableStaleAndIrregular(t *testing.T) {
	txns := []domain.Transaction{
		// Yearly subscription (~365 days)
		{AccountID: "a1", AccountName: "Checking", Date: "2025-12-10", AmountCents: -9900, DisplayName: "DOMAIN REGISTRAR", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-10", AmountCents: -9900, DisplayName: "DOMAIN REGISTRAR", Status: "posted", Type: "expense"},
		// Variable monthly utility bill (spread $25 on ~$122 avg -> ~20%, allowed for 3+ hits)
		{AccountID: "a1", AccountName: "Checking", Date: "2026-10-15", AmountCents: -11000, DisplayName: "CITY ELECTRIC", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-11-15", AmountCents: -13500, DisplayName: "CITY ELECTRIC", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-15", AmountCents: -12200, DisplayName: "CITY ELECTRIC", Status: "posted", Type: "expense"},
		// Stale / cancelled monthly subscription (last hit 5 months ago)
		{AccountID: "a1", AccountName: "Checking", Date: "2026-06-05", AmountCents: -1299, DisplayName: "OLD MAGAZINE", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-07-05", AmountCents: -1299, DisplayName: "OLD MAGAZINE", Status: "posted", Type: "expense"},
		// Irregular cadence (2 days then 58 days -> median 30d but inconsistent)
		{AccountID: "a1", AccountName: "Checking", Date: "2026-10-25", AmountCents: -2500, DisplayName: "IRREGULAR SHOP", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-10-27", AmountCents: -2500, DisplayName: "IRREGULAR SHOP", Status: "posted", Type: "expense"},
		{AccountID: "a1", AccountName: "Checking", Date: "2026-12-24", AmountCents: -2500, DisplayName: "IRREGULAR SHOP", Status: "posted", Type: "expense"},
	}

	sugg := DetectPatterns(txns, nil, "2026-12-27")
	byName := make(map[string]domain.RecurringSuggestion, len(sugg))
	for _, s := range sugg {
		byName[s.SuggestedName] = s
	}
	if s, ok := byName["DOMAIN REGISTRAR"]; !ok || s.Frequency != "yearly" {
		t.Fatalf("expected yearly DOMAIN REGISTRAR suggestion, got %+v", sugg)
	}
	if s, ok := byName["CITY ELECTRIC"]; !ok || s.Frequency != "monthly" {
		t.Fatalf("expected variable monthly CITY ELECTRIC suggestion, got %+v", sugg)
	}
	if _, ok := byName["OLD MAGAZINE"]; ok {
		t.Fatalf("did not expect stale OLD MAGAZINE suggestion, got %+v", sugg)
	}
	if _, ok := byName["IRREGULAR SHOP"]; ok {
		t.Fatalf("did not expect irregular cadence IRREGULAR SHOP suggestion, got %+v", sugg)
	}
}

func TestDetectPatternsMortgageUnpairedTransfersAndPatternSuppression(t *testing.T) {
	housingID := "cat-housing"
	housingName := "Housing"
	pairID := "pair-1"
	pat := "Payment"

	accounts := []domain.Account{
		{ID: "mort", Name: "Mortgage 3455", Type: "loan"},
		{ID: "chk", Name: "Checking", Type: "depository"},
		{ID: "sav", Name: "Savings", Type: "depository"},
	}

	txns := []domain.Transaction{
		// Mortgage loan account: older rows unpaired transfers (-$3049.50), latest two expense/transfer (-$3072.97)
		{AccountID: "mort", AccountName: "Mortgage 3455", Date: "2026-09-01", AmountCents: -304950, DisplayName: "Payment", Status: "posted", Type: "transfer", CategoryID: &housingID, CategoryName: &housingName},
		{AccountID: "mort", AccountName: "Mortgage 3455", Date: "2026-10-01", AmountCents: -307297, DisplayName: "Payment", Status: "posted", Type: "transfer", CategoryID: &housingID, CategoryName: &housingName},
		{AccountID: "mort", AccountName: "Mortgage 3455", Date: "2026-11-02", AmountCents: -307297, DisplayName: "Payment", Status: "posted", Type: "transfer", CategoryID: &housingID, CategoryName: &housingName},
		{AccountID: "mort", AccountName: "Mortgage 3455", Date: "2026-12-01", AmountCents: -307297, DisplayName: "Payment", Status: "posted", Type: "expense", CategoryID: &housingID, CategoryName: &housingName},
		// Paired transfer: both legs present, should emit only ONE outflow suggestion with type "transfer"
		{AccountID: "chk", AccountName: "Checking", Date: "2026-10-15", AmountCents: -50000, DisplayName: "Monthly Savings", Status: "posted", Type: "transfer", TransferPairID: &pairID},
		{AccountID: "sav", AccountName: "Savings", Date: "2026-10-15", AmountCents: 50000, DisplayName: "Monthly Savings", Status: "posted", Type: "transfer", TransferPairID: &pairID},
		{AccountID: "chk", AccountName: "Checking", Date: "2026-11-15", AmountCents: -50000, DisplayName: "Monthly Savings", Status: "posted", Type: "transfer", TransferPairID: &pairID},
		{AccountID: "sav", AccountName: "Savings", Date: "2026-11-15", AmountCents: 50000, DisplayName: "Monthly Savings", Status: "posted", Type: "transfer", TransferPairID: &pairID},
		{AccountID: "chk", AccountName: "Checking", Date: "2026-12-15", AmountCents: -50000, DisplayName: "Monthly Savings", Status: "posted", Type: "transfer", TransferPairID: &pairID},
		{AccountID: "sav", AccountName: "Savings", Date: "2026-12-15", AmountCents: 50000, DisplayName: "Monthly Savings", Status: "posted", Type: "transfer", TransferPairID: &pairID},
	}

	sugg := DetectPatternsWithAccounts(txns, nil, accounts, "2026-12-31")
	if len(sugg) != 2 {
		t.Fatalf("expected 2 suggestions (mortgage + single paired transfer leg), got %d: %+v", len(sugg), sugg)
	}
	var mort, xfer *domain.RecurringSuggestion
	for i := range sugg {
		if sugg[i].AccountID == "mort" {
			mort = &sugg[i]
		} else if sugg[i].AccountID == "chk" {
			xfer = &sugg[i]
		}
	}
	if mort == nil {
		t.Fatalf("expected mortgage suggestion, got %+v", sugg)
	}
	if mort.SuggestedName != "Mortgage 3455 Payment" || mort.MatchPattern != "Payment" {
		t.Fatalf("unexpected mortgage names: %+v", mort)
	}
	if mort.AverageAmountCents != -307297 || mort.Type != "expense" || mort.Frequency != "monthly" || mort.Confidence != "high" {
		t.Fatalf("unexpected mortgage fields: %+v", mort)
	}
	if mort.CategoryID == nil || *mort.CategoryID != housingID || mort.AccountType != "loan" {
		t.Fatalf("expected mortgage category & account type preserved: %+v", mort)
	}
	if xfer == nil || xfer.Type != "transfer" || xfer.AverageAmountCents != -50000 {
		t.Fatalf("expected single outflow transfer suggestion, got %+v", sugg)
	}

	// Existing rule with MatchMerchantPattern "Payment" must suppress re-suggesting even with custom Name.
	existing := []domain.RecurringRule{
		{ID: "r-mort", AccountID: "mort", Name: "My House Mortgage", MatchMerchantPattern: &pat, IsActive: true},
	}
	sugg2 := DetectPatternsWithAccounts(txns, existing, accounts, "2026-12-31")
	for _, s := range sugg2 {
		if s.AccountID == "mort" {
			t.Fatalf("expected mortgage suggestion to be suppressed by MatchMerchantPattern, got %+v", s)
		}
	}
}
