package merchant

import (
	"testing"

	"cashcache/internal/domain"
)

func TestNormalizeMerchantName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"AMZN MKTP US*AB12CD345", "Amazon"},
		{"AMAZON.COM*1F2G3H", "Amazon"},
		{"WHOLEFDS #10241 AUSTIN TX", "Whole Foods Market"},
		{"TRADER JOE S #123 CA", "Trader Joe's"},
		{"TARGET T-1420", "Target"},
		{"COSTCO WHSE #0412", "Costco"},
		{"SQ *BLUE BOTTLE COFFEE", "Blue Bottle Coffee"},
		{"TST*JOES PIZZA #42 NY", "Joes Pizza"},
		{"POS DEBIT CVS/PHARMACY #04123 WA", "CVS"},
		{"UBER *TRIP HELP.UBER.COM", "Uber"},
		{"UBER *EATS", "Uber Eats"},
		{"DD *DOORDASH CHIPOTLE", "DoorDash"},
		{"Blue Bottle Coffee", "Blue Bottle Coffee"},
	}
	for _, tc := range cases {
		if got := NormalizeMerchantName(tc.in); got != tc.want {
			t.Errorf("NormalizeMerchantName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestApplyAliases(t *testing.T) {
	aliases := []domain.MerchantAlias{
		{ID: "a1", Pattern: "joe coffee", CanonicalName: "Joe's Morning Coffee"},
		{ID: "a2", Pattern: "joe", CanonicalName: "Generic Joe"},
	}
	name, matched := ApplyAliases("SQ *JOE COFFEE #12", aliases)
	if name != "Joe's Morning Coffee" || matched == nil || matched.ID != "a1" {
		t.Fatalf("expected longer/exact alias match a1, got name=%q matched=%+v", name, matched)
	}
	name2, matched2 := ApplyAliases("WHOLEFDS #100", aliases)
	if name2 != "Whole Foods Market" || matched2 != nil {
		t.Fatalf("expected fallback normalization, got name=%q matched=%+v", name2, matched2)
	}
}
