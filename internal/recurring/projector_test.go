package recurring

import (
	"context"
	"path/filepath"
	"testing"

	"cashcache/internal/domain"
	"cashcache/internal/store/sqlite"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

func TestNextDateMonthEndClamping(t *testing.T) {
	rule := domain.RecurringRule{
		Frequency:     "monthly",
		IntervalCount: 1,
		DayOfMonth:    intPtr(31),
	}

	d1, err := NextDate(rule, "2026-01-31")
	if err != nil || d1 != "2026-02-28" {
		t.Fatalf("got %q err=%v, want 2026-02-28", d1, err)
	}
	d2, err := NextDate(rule, "2026-02-28")
	if err != nil || d2 != "2026-03-31" {
		t.Fatalf("got %q err=%v, want 2026-03-31", d2, err)
	}

	// Leap year 2028
	dLeap, err := NextDate(rule, "2028-01-31")
	if err != nil || dLeap != "2028-02-29" {
		t.Fatalf("got %q err=%v, want 2028-02-29", dLeap, err)
	}
}

func TestNextDateBiweeklyAndSemimonthly(t *testing.T) {
	biweekly := domain.RecurringRule{Frequency: "biweekly", IntervalCount: 1}
	next, err := NextDate(biweekly, "2026-12-04")
	if err != nil || next != "2026-12-18" {
		t.Fatalf("biweekly got %q err=%v, want 2026-12-18", next, err)
	}

	semi := domain.RecurringRule{
		Frequency:        "semimonthly",
		DayOfMonth:       intPtr(1),
		SecondDayOfMonth: intPtr(15),
	}
	s1, err := NextDate(semi, "2026-12-01")
	if err != nil || s1 != "2026-12-15" {
		t.Fatalf("semi 1 got %q err=%v, want 2026-12-15", s1, err)
	}
	s2, err := NextDate(semi, "2026-12-15")
	if err != nil || s2 != "2027-01-01" {
		t.Fatalf("semi 2 got %q err=%v, want 2027-01-01", s2, err)
	}
}

func TestProjectBalancesTransfersSkipsAndLowWaterMark(t *testing.T) {
	checking := domain.Account{
		ID:                  "acc-chk",
		Name:                "Checking",
		Type:                "depository",
		Currency:            "USD",
		CurrentBalanceCents: 100000, // $1,000
		IncludeInNetWorth:   true,
	}
	savings := domain.Account{
		ID:                  "acc-sav",
		Name:                "Savings",
		Type:                "depository",
		Currency:            "USD",
		CurrentBalanceCents: 50000, // $500
		IncludeInNetWorth:   true,
	}

	rules := []domain.RecurringRule{
		{
			ID:            "rule-rent",
			AccountID:     checking.ID,
			Name:          "Rent",
			AmountCents:   -80000, // -$800 on day 2
			Type:          "expense",
			Frequency:     "monthly",
			IntervalCount: 1,
			StartDate:     "2026-12-03",
			NextDueDate:   "2026-12-03",
			IsActive:      true,
		},
		{
			ID:                "rule-transfer",
			AccountID:         checking.ID,
			TransferAccountID: strPtr(savings.ID),
			Name:              "Auto-Save",
			AmountCents:       -10000, // -$100 checking, +$100 savings on day 5
			Type:              "transfer",
			Frequency:         "monthly",
			IntervalCount:     1,
			StartDate:         "2026-12-06",
			NextDueDate:       "2026-12-06",
			IsActive:          true,
		},
		{
			ID:            "rule-pay",
			AccountID:     checking.ID,
			Name:          "Paycheck",
			AmountCents:   200000, // +$2,000 on day 10
			Type:          "income",
			Frequency:     "monthly",
			IntervalCount: 1,
			StartDate:     "2026-12-11",
			NextDueDate:   "2026-12-11",
			IsActive:      true,
		},
		{
			ID:            "rule-skipped",
			AccountID:     checking.ID,
			Name:          "Skipped Gym",
			AmountCents:   -5000,
			Type:          "expense",
			Frequency:     "monthly",
			IntervalCount: 1,
			StartDate:     "2026-12-04",
			NextDueDate:   "2026-12-04",
			IsActive:      true,
		},
	}

	occs := []domain.RecurringOccurrence{
		{
			RuleID:  "rule-skipped",
			DueDate: "2026-12-04",
			Status:  "skipped",
		},
	}

	summary := ProjectBalances([]domain.Account{checking, savings}, rules, occs, "2026-12-01", 15)

	chk := summary.AccountProjections[0]
	sav := summary.AccountProjections[1]

	// Low water mark for checking should be $1000 - $800 - $100 = $100 on 2026-12-06 (skipped gym excluded).
	if chk.LowestBalanceCents != 10000 || chk.LowestBalanceDate != "2026-12-06" {
		t.Fatalf("checking low-water got %d on %s, want 10000 on 2026-12-06", chk.LowestBalanceCents, chk.LowestBalanceDate)
	}
	// Ending checking: 1000 - 800 - 100 + 2000 = 2100.
	if chk.Projected30dCents != 210000 {
		t.Fatalf("checking end got %d, want 210000", chk.Projected30dCents)
	}
	// Ending savings: 500 + 100 = 600.
	if sav.Projected30dCents != 60000 {
		t.Fatalf("savings end got %d, want 60000", sav.Projected30dCents)
	}
	// Transfer is net-worth neutral: 1500 - 800 + 2000 = 2700.
	if summary.ProjectedNetWorth != 270000 {
		t.Fatalf("net worth end got %d, want 270000", summary.ProjectedNetWorth)
	}
}

func TestProcessDueAutoPostsIdempotency(t *testing.T) {
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "rec.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	acc := &domain.Account{
		Name:                "Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 100000,
		IncludeInNetWorth:   true,
		IncludeInBudget:     true,
	}
	if err := st.CreateAccount(ctx, acc); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	rule := &domain.RecurringRule{
		AccountID:     acc.ID,
		Name:          "Weekly Allowance",
		AmountCents:   -5000,
		Type:          "expense",
		Frequency:     "weekly",
		IntervalCount: 1,
		StartDate:     "2026-12-01",
		NextDueDate:   "2026-12-01",
		AutoPost:      true,
		IsActive:      true,
	}
	if err := st.CreateRecurringRule(ctx, rule); err != nil {
		t.Fatalf("CreateRecurringRule: %v", err)
	}

	// Should post 2026-12-01 and 2026-12-08 (2 occurrences).
	posted, err := ProcessDueAutoPosts(ctx, st, "2026-12-10", nil)
	if err != nil {
		t.Fatalf("ProcessDueAutoPosts 1: %v", err)
	}
	if posted != 2 {
		t.Fatalf("expected 2 posted, got %d", posted)
	}

	// Running again for the same date should post 0 (idempotent).
	posted, err = ProcessDueAutoPosts(ctx, st, "2026-12-10", nil)
	if err != nil {
		t.Fatalf("ProcessDueAutoPosts 2: %v", err)
	}
	if posted != 0 {
		t.Fatalf("expected 0 posted on re-run, got %d", posted)
	}

	gotAcc, err := st.GetAccount(ctx, acc.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if gotAcc.CurrentBalanceCents != 90000 {
		t.Fatalf("expected balance 90000, got %d", gotAcc.CurrentBalanceCents)
	}

	gotRule, err := st.GetRecurringRule(ctx, rule.ID)
	if err != nil {
		t.Fatalf("GetRecurringRule: %v", err)
	}
	if gotRule.NextDueDate != "2026-12-15" {
		t.Fatalf("expected next_due_date 2026-12-15, got %s", gotRule.NextDueDate)
	}
}
