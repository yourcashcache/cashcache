package api

import (
	"math"

	"cashcache/internal/domain"
)

func buildTaxAwareRebalancePlan(
	totalHoldings int64,
	targets map[string]float64,
	taxAdvByClass map[string]int64,
	taxableByClass map[string]int64,
	taxableCashCents int64,
	tlhClasses map[string]bool,
) *domain.TaxAwareRebalancePlan {
	hasTargets := false
	for _, v := range targets {
		if v > 0 {
			hasTargets = true
			break
		}
	}
	if !hasTargets || totalHoldings <= 0 {
		return &domain.TaxAwareRebalancePlan{
			HasTargets: false,
			Steps:      make([]domain.TaxAwareRebalanceStep, 0),
		}
	}

	classes := []string{"us_equity", "intl_equity", "fixed_income", "cash", "crypto", "alternatives"}
	over := make(map[string]int64)
	under := make(map[string]int64)
	var totalOver, totalUnder int64

	for _, cls := range classes {
		actual := taxAdvByClass[cls] + taxableByClass[cls]
		targetCents := int64(math.Round(float64(totalHoldings) * (targets[cls] / 100.0)))
		drift := targetCents - actual
		if drift > 10_000 { // > $100
			under[cls] = drift
			totalUnder += drift
		} else if drift < -10_000 {
			over[cls] = -drift
			totalOver += -drift
		}
	}

	totalDrift := max(totalOver, totalUnder)
	steps := make([]domain.TaxAwareRebalanceStep, 0)
	var taxAdvCovered int64

	// Priority 1: Rebalance inside tax-advantaged accounts ($0 taxable gains)
	var taxAdvTrimTotal int64
	for _, cls := range classes {
		if over[cls] <= 0 || taxAdvByClass[cls] <= 0 {
			continue
		}
		amt := min(over[cls], taxAdvByClass[cls])
		if amt <= 10_000 {
			continue
		}
		taxAdvTrimTotal += amt
		over[cls] -= amt
		steps = append(steps, domain.TaxAwareRebalanceStep{
			Priority:        1,
			Bucket:          "Tax-Advantaged (IRA/401k/Roth/HSA)",
			Action:          "trim",
			AssetClass:      cls,
			AssetClassLabel: assetClassLabel(cls),
			AmountCents:     amt,
			Rationale:       "Trim inside tax-advantaged accounts first — triggers $0 current-year capital gains.",
		})
	}
	availToBuyTaxAdv := taxAdvTrimTotal
	for _, cls := range classes {
		if under[cls] <= 0 || availToBuyTaxAdv <= 0 {
			continue
		}
		amt := min(under[cls], availToBuyTaxAdv)
		if amt <= 10_000 {
			continue
		}
		availToBuyTaxAdv -= amt
		under[cls] -= amt
		taxAdvCovered += amt
		steps = append(steps, domain.TaxAwareRebalanceStep{
			Priority:        1,
			Bucket:          "Tax-Advantaged (IRA/401k/Roth/HSA)",
			Action:          "buy",
			AssetClass:      cls,
			AssetClassLabel: assetClassLabel(cls),
			AmountCents:     amt,
			Rationale:       "Redeploy proceeds from tax-advantaged trims into underweight class with zero tax drag.",
		})
	}

	// Priority 2: Direct new contributions / available taxable cash sweep to remaining underweight classes
	availCash := taxableCashCents
	for _, cls := range classes {
		if cls == "cash" || under[cls] <= 10_000 {
			continue
		}
		amt := under[cls]
		rationale := "Direct new contributions or dividend cash toward this underweight class before selling winners."
		if availCash > 0 {
			used := min(availCash, amt)
			availCash -= used
			amt = used
			rationale = "Deploy available taxable cash sweep toward this underweight class before selling appreciated lots."
		}
		under[cls] -= amt
		steps = append(steps, domain.TaxAwareRebalanceStep{
			Priority:        2,
			Bucket:          "New Contributions / Cash",
			Action:          "contribute",
			AssetClass:      cls,
			AssetClassLabel: assetClassLabel(cls),
			AmountCents:     amt,
			Rationale:       rationale,
		})
	}

	// Priority 3: Remaining taxable trims/buys
	for _, cls := range classes {
		if over[cls] <= 10_000 || taxableByClass[cls] <= 0 {
			continue
		}
		amt := min(over[cls], taxableByClass[cls])
		rationale := "Remaining overweight in taxable brokerage — consider selling highest-cost-basis lots or waiting for long-term gains."
		if tlhClasses[cls] {
			rationale = "Tax-loss harvesting candidate(s) exist in this class — harvest loss lots first to offset taxes."
		}
		steps = append(steps, domain.TaxAwareRebalanceStep{
			Priority:        3,
			Bucket:          "Taxable Brokerage",
			Action:          "trim",
			AssetClass:      cls,
			AssetClassLabel: assetClassLabel(cls),
			AmountCents:     amt,
			Rationale:       rationale,
		})
	}

	coveredPct := 100.0
	if totalDrift > 0 {
		coveredPct = math.Round((float64(min(taxAdvCovered, totalDrift))/float64(totalDrift))*1000) / 10
	}
	return &domain.TaxAwareRebalancePlan{
		HasTargets:              true,
		TotalDriftCents:         totalDrift,
		TaxAdvantagedCoveredPct: coveredPct,
		Steps:                   steps,
	}
}
