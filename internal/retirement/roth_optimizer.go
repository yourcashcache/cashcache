package retirement

import (
	"fmt"

	"cashcache/internal/healthcare"
)

// RothConversionStrategy evaluates one Roth conversion policy across the pre-RMD window.
type RothConversionStrategy struct {
	Key                           string  `json:"key"`
	Label                         string  `json:"label"`
	Description                   string  `json:"description"`
	WindowYears                   int     `json:"window_years"`
	AnnualConversionRealCents     int64   `json:"annual_conversion_real_cents"`
	TotalConvertedRealCents       int64   `json:"total_converted_real_cents"`
	EstConversionTaxRealCents     int64   `json:"est_conversion_tax_real_cents"`
	ProjectedFirstRMDRealCents    int64   `json:"projected_first_rmd_real_cents"`
	EstLifetimeTaxPlusRMDCents    int64   `json:"est_lifetime_tax_real_cents"`
	EstTaxSavingsVsBaselineCents  int64   `json:"est_tax_savings_vs_baseline_cents"`
	CrossesACA400FPL              bool    `json:"crosses_aca_400_fpl"`
	CrossesIRMAA                  bool    `json:"crosses_irmaa"`
	Recommended                   bool    `json:"recommended"`
}

// RothOptimizerSummary compares Roth conversion schedules against the 2026 ACA 400% FPL cliff and IRMAA.
type RothOptimizerSummary struct {
	Applicable         bool                     `json:"applicable"`
	WindowYears        int                      `json:"window_years"`
	ACA400LimitCents   int64                    `json:"aca_400_limit_cents"`
	IRMAAThresholdCents int64                   `json:"irmaa_threshold_cents"`
	RecommendedKey     string                   `json:"recommended_key"`
	RecommendedReason  string                   `json:"recommended_reason"`
	Strategies         []RothConversionStrategy `json:"strategies"`
}

// buildRothOptimizer evaluates baseline (no conversion), ACA 400% FPL-safe fill, 12% bracket fill,
// 22% bracket fill, and IRMAA-aware 24% bracket fill across the retirement -> RMD window.
func buildRothOptimizer(
	p Profile,
	snap Snapshot,
	retireDeferredReal float64,
	rmdStartAge int,
	retireRealReturn float64,
	retStatePct float64,
	hcSummary *PreMedicareHealthcareSummary,
) *RothOptimizerSummary {
	if retireDeferredReal < 50_000_00 {
		return nil
	}
	windowYears := rmdStartAge - p.RetirementAge
	if windowYears <= 0 {
		return nil
	}

	isMFJ := p.FilingStatus == "mfj" || (p.HasPartner && p.FilingStatus == "")
	stdDed := int64(1_610_000) // 2026 single est
	top12Taxable := int64(5_040_000)
	top22Taxable := int64(10_570_000)
	irmaaThreshold := int64(10_900_000) // 2026 single IRMAA tier 1 est
	hhSize := 1
	if isMFJ {
		stdDed = 3_220_000
		top12Taxable = 10_080_000
		top22Taxable = 21_140_000
		irmaaThreshold = 21_800_000
		hhSize = 2
	}
	if hcSummary != nil && hcSummary.FirstYearHouseholdSize > hhSize {
		hhSize = hcSummary.FirstYearHouseholdSize
	}

	fpl400 := healthcare.FPLAnnualCents(hhSize, snap.StateCode) * 4
	baseIncome := p.OtherRetirementIncomeMonthlyCents * 12
	stateRate := retStatePct / 100.0
	rReal := clampFloat(retireRealReturn, 0.0, 0.12)

	evalStrategy := func(key, label, desc string, annualCapMAGI int64, fedMargRate float64, avoidACA bool) RothConversionStrategy {
		annualConv := int64(0)
		if annualCapMAGI > baseIncome {
			annualConv = annualCapMAGI - baseIncome
		}
		// Never convert more than evenly draining pre-tax over the window
		maxPerYr := safeInt64(retireDeferredReal / float64(windowYears))
		if annualConv > maxPerYr {
			annualConv = maxPerYr
		}

		// Project pre-tax balance at RMD start age
		bal := retireDeferredReal
		totalConv := int64(0)
		totalConvTax := float64(0)
		pre65Years := 0
		if p.RetirementAge < 65 {
			pre65Years = min(65-p.RetirementAge, windowYears)
		}
		for y := 0; y < windowYears; y++ {
			conv := annualConv
			if avoidACA && y < pre65Years && baseIncome+conv > fpl400 {
				conv = max(0, fpl400-baseIncome)
			}
			bal = bal * (1.0 + rReal)
			if conv > safeInt64(bal) {
				conv = safeInt64(bal)
			}
			bal -= float64(conv)
			totalConv += conv
			totalConvTax += float64(conv) * (fedMargRate + stateRate)
		}

		firstRMD := safeInt64(bal / rmdDivisor(rmdStartAge))
		// Approximate lifetime ordinary tax on remaining pre-tax pool + RMD growth (~20yr payout)
		futurePreTaxTaxRate := 0.22 + stateRate
		if bal > 1_500_000_00 {
			futurePreTaxTaxRate = 0.24 + stateRate
		}
		if bal > 3_000_000_00 {
			futurePreTaxTaxRate = 0.32 + stateRate
		}
		estFutureRMDTax := bal * futurePreTaxTaxRate
		// ACA cliff penalty if conversions push pre-65 MAGI over 400% FPL
		crossesACA := pre65Years > 0 && annualConv > 0 && (baseIncome+annualConv > fpl400)
		if crossesACA && hcSummary != nil && hcSummary.MaxAnnualSubsidyAtCliffRealCents > 0 {
			estFutureRMDTax += float64(hcSummary.MaxAnnualSubsidyAtCliffRealCents * int64(pre65Years))
		}
		crossesIRMAA := annualConv > 0 && (baseIncome+annualConv > irmaaThreshold)
		if crossesIRMAA {
			estFutureRMDTax += float64(windowYears) * 180_000 // rough ~$1,800/yr IRMAA surcharge
		}

		return RothConversionStrategy{
			Key:                        key,
			Label:                      label,
			Description:                desc,
			WindowYears:                windowYears,
			AnnualConversionRealCents:  annualConv,
			TotalConvertedRealCents:    totalConv,
			EstConversionTaxRealCents:  safeInt64(totalConvTax),
			ProjectedFirstRMDRealCents: firstRMD,
			EstLifetimeTaxPlusRMDCents: safeInt64(totalConvTax + estFutureRMDTax),
			CrossesACA400FPL:           crossesACA,
			CrossesIRMAA:               crossesIRMAA,
		}
	}

	strategies := []RothConversionStrategy{
		evalStrategy("baseline", "No Conversions", "Let pre-tax grow until RMDs begin", 0, 0.0, false),
		evalStrategy("aca_safe", "ACA-Safe Fill", "Keep pre-65 MAGI under 400% FPL, then fill to 12%", stdDed+top12Taxable, 0.12, true),
		evalStrategy("fill_12", "Fill 12% Bracket", "Convert up to top of 12% federal bracket each year", stdDed+top12Taxable, 0.12, false),
		evalStrategy("fill_22", "Fill 22% Bracket", "Aggressive pre-RMD drawdown up to top of 22%", stdDed+top22Taxable, 0.22, false),
	}

	baseCost := strategies[0].EstLifetimeTaxPlusRMDCents
	bestIdx := 0
	for i := range strategies {
		strategies[i].EstTaxSavingsVsBaselineCents = baseCost - strategies[i].EstLifetimeTaxPlusRMDCents
		if strategies[i].EstLifetimeTaxPlusRMDCents < strategies[bestIdx].EstLifetimeTaxPlusRMDCents {
			bestIdx = i
		}
	}
	strategies[bestIdx].Recommended = true
	reason := fmt.Sprintf("Saves an estimated $%s vs. waiting for RMDs", formatCommaInt(max(0, strategies[bestIdx].EstTaxSavingsVsBaselineCents)/100))
	if strategies[bestIdx].Key == "baseline" {
		reason = "Waiting until RMDs currently minimizes combined taxes and subsidy loss"
	} else if strategies[bestIdx].Key == "aca_safe" {
		reason += " while preserving pre-65 ACA subsidies under 400% FPL"
	}

	return &RothOptimizerSummary{
		Applicable:          true,
		WindowYears:         windowYears,
		ACA400LimitCents:    fpl400,
		IRMAAThresholdCents: irmaaThreshold,
		RecommendedKey:      strategies[bestIdx].Key,
		RecommendedReason:   reason,
		Strategies:          strategies,
	}
}
