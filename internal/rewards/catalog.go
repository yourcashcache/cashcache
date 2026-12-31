package rewards

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"cashcache/internal/domain"
)

//go:embed catalog.json
var builtinCatalogJSON []byte

var parsedBuiltinCatalog = mustParseBuiltin()

func mustParseBuiltin() CatalogFile {
	var cat CatalogFile
	if err := json.Unmarshal(builtinCatalogJSON, &cat); err != nil {
		panic(fmt.Sprintf("invalid embedded rewards catalog.json: %v", err))
	}
	if err := ValidateCatalog(&cat); err != nil {
		panic(fmt.Sprintf("invalid embedded rewards catalog schema: %v", err))
	}
	cat.Source = "builtin"
	return cat
}

// BuiltinCatalog returns a deep copy of the embedded credit card rewards catalog.
func BuiltinCatalog() CatalogFile {
	return cloneCatalog(parsedBuiltinCatalog)
}

func cloneCatalog(src CatalogFile) CatalogFile {
	out := src
	out.Cards = make([]CatalogCard, len(src.Cards))
	for i, c := range src.Cards {
		cc := c
		if len(c.Aliases) > 0 {
			cc.Aliases = append([]string(nil), c.Aliases...)
		}
		if len(c.Rules) > 0 {
			cc.Rules = make([]RewardRule, len(c.Rules))
			for j, r := range c.Rules {
				rr := r
				if len(r.MerchantContains) > 0 {
					rr.MerchantContains = append([]string(nil), r.MerchantContains...)
				}
				if len(r.ExcludeMerchants) > 0 {
					rr.ExcludeMerchants = append([]string(nil), r.ExcludeMerchants...)
				}
				cc.Rules[j] = rr
			}
		}
		out.Cards[i] = cc
	}
	return out
}

// ValidateCatalog verifies a catalog JSON payload before accepting it as an override.
func ValidateCatalog(cat *CatalogFile) error {
	if cat == nil {
		return errors.New("catalog is required")
	}
	if len(cat.Cards) == 0 || len(cat.Cards) > 1000 {
		return fmt.Errorf("catalog must contain between 1 and 1000 cards (got %d)", len(cat.Cards))
	}
	seenIDs := make(map[string]bool, len(cat.Cards))
	for i := range cat.Cards {
		c := &cat.Cards[i]
		c.ID = strings.TrimSpace(c.ID)
		c.Name = strings.TrimSpace(c.Name)
		c.Issuer = strings.TrimSpace(c.Issuer)
		if c.ID == "" {
			return fmt.Errorf("card at index %d is missing id", i)
		}
		if c.Name == "" {
			return fmt.Errorf("card %q is missing name", c.ID)
		}
		lowerID := strings.ToLower(c.ID)
		if seenIDs[lowerID] {
			return fmt.Errorf("duplicate card id %q", c.ID)
		}
		seenIDs[lowerID] = true
		c.Currency = strings.ToLower(strings.TrimSpace(c.Currency))
		if c.Currency == "" {
			c.Currency = "cashback"
		}
		if c.Currency != "cashback" && c.Currency != "points" && c.Currency != "miles" {
			return fmt.Errorf("card %q has invalid currency %q", c.ID, c.Currency)
		}
		if c.DefaultPointValueCents <= 0 {
			c.DefaultPointValueCents = 1
		}
		if c.DefaultPointValueCents > 25 {
			return fmt.Errorf("card %q default_point_value_cents out of range", c.ID)
		}
		if c.AnnualFeeCents < 0 {
			return fmt.Errorf("card %q annual_fee_cents must be >= 0", c.ID)
		}
		if c.BaseRate < 0 || c.BaseRate > 50 {
			return fmt.Errorf("card %q base_rate out of range", c.ID)
		}
		for j := range c.Rules {
			r := &c.Rules[j]
			r.Category = strings.TrimSpace(r.Category)
			r.CapPeriod = strings.ToLower(strings.TrimSpace(r.CapPeriod))
			if r.Rate < 0 || r.Rate > 50 {
				return fmt.Errorf("card %q rule %d rate out of range", c.ID, j)
			}
			if r.CapCents < 0 {
				return fmt.Errorf("card %q rule %d cap_cents must be >= 0", c.ID, j)
			}
			switch r.CapPeriod {
			case "", "monthly", "quarterly", "annual":
			default:
				return fmt.Errorf("card %q rule %d invalid cap_period %q", c.ID, j, r.CapPeriod)
			}
		}
	}
	return nil
}

// ProfileFromCatalog converts a CatalogCard into an Account-bound CardProfile.
func ProfileFromCatalog(accountID string, c CatalogCard, autoMatched bool) CardProfile {
	rules := make([]RewardRule, len(c.Rules))
	for i, r := range c.Rules {
		rr := r
		if len(r.MerchantContains) > 0 {
			rr.MerchantContains = append([]string(nil), r.MerchantContains...)
		}
		if len(r.ExcludeMerchants) > 0 {
			rr.ExcludeMerchants = append([]string(nil), r.ExcludeMerchants...)
		}
		rules[i] = rr
	}
	return CardProfile{
		AccountID:       accountID,
		CatalogID:       c.ID,
		CardName:        c.Name,
		Issuer:          c.Issuer,
		Currency:        c.Currency,
		PointValueCents: c.DefaultPointValueCents,
		AnnualFeeCents:  c.AnnualFeeCents,
		BaseRate:        c.BaseRate,
		Rules:           rules,
		AutoMatched:     autoMatched,
	}
}

func normCardText(s string) string {
	s = strings.ToLower(s)
	replacer := strings.NewReplacer("-", " ", "_", " ", "®", "", "™", "", "℠", "")
	s = replacer.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// MatchCard attempts to match a linked credit card account to a card in the catalog.
// Returns the best match and a confidence score in (0, 1], or (nil, 0) if no confident match exists.
func MatchCard(acct domain.Account, cards []CatalogCard) (*CatalogCard, float64) {
	inst := ""
	if acct.InstitutionName != nil {
		inst = *acct.InstitutionName
	}
	custom := ""
	if acct.CustomName != nil {
		custom = *acct.CustomName
	}
	hay := normCardText(inst + " " + acct.Name + " " + custom)
	if hay == "" {
		return nil, 0
	}
	paddedHay := " " + hay + " "

	var bestIdx = -1
	var bestScore float64
	var bestLen int

	for i := range cards {
		c := &cards[i]
		issuerNorm := normCardText(c.Issuer)
		issuerMatch := issuerNorm != "" && strings.Contains(paddedHay, " "+issuerNorm+" ")

		candidates := make([]string, 0, len(c.Aliases)+2)
		candidates = append(candidates, c.Name)
		if issuerNorm != "" {
			candidates = append(candidates, issuerNorm+" "+c.Name)
		}
		candidates = append(candidates, c.Aliases...)

		for _, raw := range candidates {
			cand := normCardText(raw)
			if len(cand) < 3 {
				continue
			}
			// Require token-bounded phrase match to prevent partial-word false positives.
			if !strings.Contains(paddedHay, " "+cand+" ") {
				continue
			}
			score := 0.55
			if len(cand) >= 12 {
				score = 0.80
			} else if len(cand) >= 7 {
				score = 0.70
			}
			if issuerMatch {
				score += 0.15
			}
			if score > 0.99 {
				score = 0.99
			}
			if score > bestScore || (score == bestScore && len(cand) > bestLen) {
				bestScore = score
				bestLen = len(cand)
				bestIdx = i
			}
		}
	}

	if bestIdx < 0 {
		return nil, 0
	}
	matched := cards[bestIdx]
	return &matched, bestScore
}
