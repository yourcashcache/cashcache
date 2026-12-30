package budget

import (
	"testing"

	"cashcache/internal/domain"
)

func int64Ptr(v int64) *int64 { return &v }

func TestComputeMonthlyBudgetInheritanceAndRollover(t *testing.T) {
	groups := []domain.CategoryGroup{
		{
			ID:   "g-exp",
			Name: "Essentials",
			Kind: "expense",
			Categories: []domain.Category{
				{ID: "c-groc", GroupID: "g-exp", Name: "Groceries", RolloverEnabled: true, RolloverAllowNegative: true},
				{ID: "c-dine", GroupID: "g-exp", Name: "Dining", RolloverEnabled: true, RolloverAllowNegative: false},
				{ID: "c-trav", GroupID: "g-exp", Name: "Travel", RolloverEnabled: true, RolloverAllowNegative: true, RolloverCapCents: int64Ptr(15000)},
				{ID: "c-rent", GroupID: "g-exp", Name: "Rent", RolloverEnabled: false},
			},
		},
		{
			ID:   "g-inc",
			Name: "Income",
			Kind: "income",
			Categories: []domain.Category{
				{ID: "c-sal", GroupID: "g-inc", Name: "Salary"},
			},
		},
	}

	periods := []domain.BudgetPeriod{
		{CategoryID: "c-groc", Month: "2026-10", BudgetedCents: 50000},
		{CategoryID: "c-dine", Month: "2026-10", BudgetedCents: 20000},
		{CategoryID: "c-trav", Month: "2026-10", BudgetedCents: 20000},
		{CategoryID: "c-rent", Month: "2026-10", BudgetedCents: 150000},
		// Override rollover on Groceries in Dec to 0
		{CategoryID: "c-groc", Month: "2026-12", BudgetedCents: 50000, RolloverOverrideCents: int64Ptr(0)},
		{CategoryID: "c-sal", Month: "2026-10", BudgetedCents: 400000},
	}

	spend := map[string]map[string]int64{
		"2026-10": {
			"c-groc": 40000,  // +10000 leftover
			"c-dine": 25000,  // -5000 overspent (clamped to 0 because AllowNegative=false)
			"c-trav": 0,      // +20000 leftover (capped to 15000 in Nov)
			"c-rent": 150000, // 0
			"c-sal":  400000,
		},
		"2026-11": {
			"c-groc": 45000, // inherited 50000 + 10000 - 45000 = 15000
			"c-dine": 18000, // inherited 20000 + 0 - 18000 = 2000
			"c-trav": 0,     // inherited 20000 + 15000 = 35000 (capped to 15000 in Dec)
			"c-sal":  410000,
		},
		"2026-12": {
			"c-groc": 48000, // override 0 + 50000 - 48000 = 2000
			"c-dine": 10000, // inherited 20000 + 2000 - 10000 = 12000
			"c-trav": 5000,  // inherited 20000 + 15000 - 5000 = 30000
			"c-sal":  400000,
		},
	}

	nov := ComputeMonthlyBudget("2026-11", groups, periods, spend, 3500)
	expNov := nov.Groups[0].Categories
	// Groceries inherited + 10000 rollover
	if expNov[0].BudgetedCents != 50000 || !expNov[0].InheritedBudget || expNov[0].RolloverInCents != 10000 || expNov[0].AvailableCents != 15000 {
		t.Fatalf("Nov groceries unexpected: %+v", expNov[0])
	}
	// Dining negative clamped to 0
	if expNov[1].RolloverInCents != 0 || expNov[1].AvailableCents != 2000 {
		t.Fatalf("Nov dining unexpected: %+v", expNov[1])
	}
	// Travel capped at 15000
	if expNov[2].RolloverInCents != 15000 || expNov[2].AvailableCents != 35000 {
		t.Fatalf("Nov travel unexpected: %+v", expNov[2])
	}
	if nov.UncategorizedSpentCents != 3500 {
		t.Fatalf("expected uncategorized 3500, got %d", nov.UncategorizedSpentCents)
	}
	if nov.ActualIncomeCents != 410000 {
		t.Fatalf("expected actual income 410000, got %d", nov.ActualIncomeCents)
	}

	dec := ComputeMonthlyBudget("2026-12", groups, periods, spend, 0)
	expDec := dec.Groups[0].Categories
	// Groceries manual override reset to 0
	if expDec[0].RolloverInCents != 0 || expDec[0].AvailableCents != 2000 || expDec[0].InheritedBudget {
		t.Fatalf("Dec groceries override failed: %+v", expDec[0])
	}
}
