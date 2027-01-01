package rules

import (
	"testing"

	"cashcache/internal/domain"
)

func strPtr(v string) *string { return &v }

func TestMatchesAndPriorityMerge(t *testing.T) {
	merch := "WHOLEFDS #1024"
	txn := domain.Transaction{
		AccountID:           "acc-1",
		OriginalDescription: "POS DEBIT WHOLEFDS #1024 AUSTIN",
		DisplayName:         "POS DEBIT WHOLEFDS #1024 AUSTIN",
		MerchantName:        &merch,
		AmountCents:         -8450,
		Type:                "expense",
	}

	r1 := domain.Rule{
		ID:        "r1",
		Priority:  10,
		IsEnabled: true,
		Conditions: domain.RuleConditions{
			MatchMode: "all",
			Criteria: []domain.RuleCondition{
				{Field: "description", Op: "contains", Value: "wholefds"},
				{Field: "amount_cents", Op: "lt", Value: "-5000"},
			},
		},
		Actions: domain.RuleActions{
			SetDisplayName: strPtr("Whole Foods"),
			SetCategoryID:  strPtr("cat-groceries"),
			AddTagIDs:      []string{"tag-food"},
		},
	}

	r2 := domain.Rule{
		ID:        "r2",
		Priority:  20,
		IsEnabled: true,
		Conditions: domain.RuleConditions{
			MatchMode: "any",
			Criteria: []domain.RuleCondition{
				{Field: "merchant", Op: "regex", Value: "^wholefds"},
				{Field: "type", Op: "equals", Value: "income"},
			},
		},
		Actions: domain.RuleActions{
			SetDisplayName: strPtr("Lower Priority Name"),
			SetCategoryID:  strPtr("cat-other"),
			AddTagIDs:      []string{"tag-food", "tag-store"},
		},
	}

	rBadRegex := domain.Rule{
		ID:        "r3",
		Priority:  5,
		IsEnabled: true,
		Conditions: domain.RuleConditions{
			Criteria: []domain.RuleCondition{{Field: "description", Op: "regex", Value: "[unclosed"}},
		},
		Actions: domain.RuleActions{SetCategoryID: strPtr("bad")},
	}

	actions, ok := Evaluate([]domain.Rule{r2, rBadRegex, r1}, txn)
	if !ok {
		t.Fatal("expected rule match")
	}
	if *actions.SetDisplayName != "Whole Foods" || *actions.SetCategoryID != "cat-groceries" {
		t.Fatalf("priority merge wrong: %+v", actions)
	}
	if len(actions.AddTagIDs) != 2 {
		t.Fatalf("expected 2 deduplicated tags, got %+v", actions.AddTagIDs)
	}
}

func TestMerchantRuleMatchesWithoutMerchantName(t *testing.T) {
	// SimpleFIN often omits payee so MerchantName is nil.
	txn := domain.Transaction{
		AccountID:           "acc-1",
		OriginalDescription: "TRADER JOE'S #042",
		DisplayName:         "TRADER JOE'S #042",
		MerchantName:        nil,
		AmountCents:         -6400,
		Type:                "expense",
	}
	r := domain.Rule{
		ID:        "r-merch",
		Priority:  10,
		IsEnabled: true,
		Conditions: domain.RuleConditions{
			MatchMode: "all",
			Criteria:  []domain.RuleCondition{{Field: "merchant", Op: "contains", Value: "trader joe"}},
		},
		Actions: domain.RuleActions{SetCategoryID: strPtr("cat-groceries")},
	}
	actions, ok := Evaluate([]domain.Rule{r}, txn)
	if !ok || actions.SetCategoryID == nil || *actions.SetCategoryID != "cat-groceries" {
		t.Fatalf("expected merchant rule to match via display/original description, got ok=%v actions=%+v", ok, actions)
	}
}
