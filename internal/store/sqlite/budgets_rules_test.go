package sqlite

import (
	"context"
	"testing"

	"cashcache/internal/domain"
)

func TestSplitsTagsBudgetsAndRules(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("seed: %v", err)
	}
	groups, _ := st.ListGroupsWithCategories(ctx)
	catA := groups[1].Categories[0].ID // Housing
	catB := groups[1].Categories[2].ID // Groceries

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

	txn := &domain.Transaction{
		AccountID:           acc.ID,
		Date:                "2026-12-12",
		AmountCents:         -10000,
		OriginalDescription: "TARGET SUPERSTORE",
		DisplayName:         "TARGET SUPERSTORE",
		Type:                "expense",
		IsManual:            true,
	}
	if err := st.CreateTransaction(ctx, txn); err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}

	// Tag creation & filter
	tag := &domain.Tag{Name: "household", Color: "#0ea5e9"}
	if err := st.CreateTag(ctx, tag); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	if err := st.ReplaceTransactionTags(ctx, txn.ID, []string{tag.ID}); err != nil {
		t.Fatalf("ReplaceTransactionTags: %v", err)
	}
	tagged, total, err := st.ListTransactions(ctx, domain.TransactionFilter{TagID: tag.ID})
	if err != nil || total != 1 || len(tagged[0].Tags) != 1 {
		t.Fatalf("expected 1 tagged txn, got total=%d err=%v", total, err)
	}

	// Splits must sum to parent amount (-10000)
	if err := st.ReplaceTransactionSplits(ctx, txn.ID, []domain.TransactionSplit{
		{CategoryID: &catA, AmountCents: -6000},
		{CategoryID: &catB, AmountCents: -3000},
	}); err == nil {
		t.Fatal("expected error for mismatched split sum")
	}

	if err := st.ReplaceTransactionSplits(ctx, txn.ID, []domain.TransactionSplit{
		{CategoryID: &catA, AmountCents: -6000},
		{CategoryID: &catB, AmountCents: -4000},
	}); err != nil {
		t.Fatalf("ReplaceTransactionSplits: %v", err)
	}

	// Verify split-aware spend aggregation
	spend, uncat, err := st.MonthlyCategorySpendUpTo(ctx, "2026-12", "2026-12")
	if err != nil {
		t.Fatalf("MonthlyCategorySpendUpTo: %v", err)
	}
	if spend["2026-12"][catA] != 6000 || spend["2026-12"][catB] != 4000 || uncat != 0 {
		t.Fatalf("unexpected split spend: %+v uncat=%d", spend, uncat)
	}

	// Budget upsert
	if err := st.UpsertBudgetPeriod(ctx, &domain.BudgetPeriod{
		CategoryID:    catB,
		Month:         "2026-12",
		BudgetedCents: 50000,
	}); err != nil {
		t.Fatalf("UpsertBudgetPeriod: %v", err)
	}
	periods, err := st.ListBudgetPeriodsUpTo(ctx, "2026-12")
	if err != nil || len(periods) != 1 {
		t.Fatalf("expected 1 budget period, got %d err=%v", len(periods), err)
	}

	// Rule persistence & application
	rule := &domain.Rule{
		Name:      "Target Rule",
		Priority:  10,
		IsEnabled: true,
		Conditions: domain.RuleConditions{
			MatchMode: "all",
			Criteria:  []domain.RuleCondition{{Field: "description", Op: "contains", Value: "target"}},
		},
		Actions: domain.RuleActions{SetCategoryID: &catB, AddTagIDs: []string{tag.ID}},
	}
	if err := st.CreateRule(ctx, rule); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	// Transaction was user-modified when split; overwrite=false must skip.
	applied, err := st.ApplyRuleActionsToTransaction(ctx, txn.ID, rule.Actions, false)
	if err != nil || applied {
		t.Fatalf("expected skip on user-modified txn, got applied=%v err=%v", applied, err)
	}
	applied, err = st.ApplyRuleActionsToTransaction(ctx, txn.ID, rule.Actions, true)
	if err != nil || !applied {
		t.Fatalf("expected overwrite=true to apply, got applied=%v err=%v", applied, err)
	}
}
