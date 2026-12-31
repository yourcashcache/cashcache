package retirement

import (
	"fmt"
	"math"

	"cashcache/internal/healthcare"
)

const defaultCollegeCents = int64(2_800_000) // $28,000/yr default ages 18-21

func childAnnualCostRealCents(c ChildProfile, calYear int) (livingCents, collegeCents int64) {
	dob, ok := parseBirthDate(c.BirthDate)
	if !ok {
		return 0, 0
	}
	cAge := calYear - dob.Year()
	if cAge < 0 || cAge > 21 {
		return 0, 0
	}
	if cAge <= 17 {
		if c.AnnualExpenseOverrideCents > 0 {
			return c.AnnualExpenseOverrideCents, 0
		}
		switch {
		case cAge <= 4:
			return 2_000_000, 0 // $20k/yr (daycare/early childhood)
		case cAge <= 12:
			return 1_400_000, 0 // $14k/yr
		default:
			return 1_600_000, 0 // $16k/yr
		}
	}
	if c.IncludeCollege {
		if c.AnnualCollegeCents > 0 {
			return 0, c.AnnualCollegeCents
		}
		return 0, defaultCollegeCents
	}
	return 0, 0
}

func computeChildrenSchedule(p Profile, baseYear int) (totalByYear []int64, summary *ChildrenExpenseSummary) {
	totalYears := p.LifeExpectancyAge - p.CurrentAge
	totalByYear = make([]int64, totalYears+1)
	if len(p.Children) == 0 {
		return totalByYear, nil
	}

	var curAnnual, peakAnnual, totalLiving, totalCollege int64
	emptyNestAge := 0
	for t := 0; t <= totalYears; t++ {
		calYear := baseYear + t
		var yrLiving, yrCollege int64
		for _, c := range p.Children {
			liv, col := childAnnualCostRealCents(c, calYear)
			yrLiving += liv
			yrCollege += col
		}
		yrTotal := yrLiving + yrCollege
		totalByYear[t] = yrTotal
		if t == 0 {
			curAnnual = yrTotal
		}
		if yrTotal > peakAnnual {
			peakAnnual = yrTotal
		}
		totalLiving += yrLiving
		totalCollege += yrCollege
		if yrTotal > 0 {
			emptyNestAge = p.CurrentAge + t + 1
		}
	}

	return totalByYear, &ChildrenExpenseSummary{
		ChildCount:                     len(p.Children),
		CurrentAnnualCostRealCents:     curAnnual,
		PeakAnnualCostRealCents:        peakAnnual,
		TotalRemainingLivingRealCents:  totalLiving,
		TotalRemainingCollegeRealCents: totalCollege,
		EmptyNestAge:                   emptyNestAge,
	}
}

type activeMortgageLine struct {
	annualNominalCents int64
	payoffYears        int
}

func resolveMortgageLines(snap Snapshot) []activeMortgageLine {
	lines := make([]activeMortgageLine, 0)
	for _, m := range snap.Mortgages {
		if m.HasSavedTerms && m.MonthlyPICents > 0 && m.EffectivePayoffYears > 0 {
			lines = append(lines, activeMortgageLine{
				annualNominalCents: (m.MonthlyPICents + m.MonthlyPMICents) * 12,
				payoffYears:        m.EffectivePayoffYears,
			})
		}
	}
	if len(lines) == 0 && snap.MortgageMonthlyPICents > 0 && snap.MortgagePayoffYears > 0 {
		lines = append(lines, activeMortgageLine{
			annualNominalCents: snap.MortgageMonthlyPICents * 12,
			payoffYears:        snap.MortgagePayoffYears,
		})
	}
	return lines
}

// mortgageCashFlowsAtYear returns:
//   - totalStartNominal: sum of all tracked mortgages' fixed annual P&I+PMI today
//   - activeNominal: sum still owed in year t
//   - freedNominal: sum paid off by year t (for working-year savings boost)
func mortgageCashFlowsAtYear(lines []activeMortgageLine, yearIdx int) (totalStart, active, freed float64) {
	for _, l := range lines {
		amt := float64(l.annualNominalCents)
		totalStart += amt
		if yearIdx <= l.payoffYears {
			active += amt
		} else {
			freed += amt
		}
	}
	return
}

func milestoneNetRealAtAge(p Profile, age int) float64 {
	var net float64
	for _, m := range p.Milestones {
		if m.Age == age {
			net += float64(m.AmountCents)
		}
	}
	return net
}

func healthcareAnnualReal(p Profile, primaryAge, partnerAge int, primaryRetired bool) float64 {
	if !primaryRetired || p.PreMedicareHealthcareMonthlyCents <= 0 {
		return 0
	}
	full := float64(p.PreMedicareHealthcareMonthlyCents * 12)
	if primaryAge < 65 {
		return full
	}
	if p.HasPartner && partnerAge < 65 && partnerAge >= p.PartnerRetirementAge {
		return full * 0.5
	}
	return 0
}

type healthcareScheduleMeta struct {
	firstYearSLCSPMonthlyRealCents int64
	firstBridgeYearIndex           int
	quoteStateCode                 string
	quoteSource                    string
}

func resolveHealthcareQuote(snap Snapshot) healthcare.MarketQuote {
	if snap.HealthcareQuote != nil && snap.HealthcareQuote.Age40SilverMonthlyCents > 0 {
		return *snap.HealthcareQuote
	}
	return healthcare.FallbackQuote(snap.StateCode, snap.StateName)
}

func healthcareLocationLabel(q healthcare.MarketQuote) string {
	yr := q.PlanYear
	if yr <= 0 {
		yr = healthcare.DefaultPlanYear
	}
	switch q.Source {
	case "cms_live":
		loc := q.StateCode
		if q.CountyName != "" {
			loc = fmt.Sprintf("%s, %s", q.CountyName, q.StateCode)
		}
		if q.ZipCode != "" {
			loc = fmt.Sprintf("%s (%s)", loc, q.ZipCode)
		}
		return fmt.Sprintf("%s · %d CMS Live", loc, yr)
	case "state_2026":
		if q.CountyName != "" && q.StateCode != "" {
			return fmt.Sprintf("%s, %s · 2026 State Avg", q.CountyName, q.StateCode)
		}
		name := q.StateName
		if name == "" {
			name = q.StateCode
		}
		return fmt.Sprintf("%s · 2026 State Avg", name)
	default:
		return "US National Avg · 2026"
	}
}

func computeHealthcareSchedule(p Profile, snap Snapshot, baseYear, partnerStartAge int) (annualRealByYear []float64, summary *PreMedicareHealthcareSummary, meta healthcareScheduleMeta) {
	totalYears := p.LifeExpectancyAge - p.CurrentAge
	if totalYears < 0 {
		totalYears = 0
	}
	annualRealByYear = make([]float64, totalYears+1)

	quote := resolveHealthcareQuote(snap)
	tier := healthcare.NormalizeMetalTier(p.PreMedicareMetalTier)
	includeOOP := p.PreMedicareIncludeOOP == nil || *p.PreMedicareIncludeOOP
	mode := p.PreMedicareHealthcareMode
	if mode != "auto" {
		mode = "manual"
	}

	meta = healthcareScheduleMeta{
		firstBridgeYearIndex: -1,
		quoteStateCode:       quote.StateCode,
		quoteSource:          quote.Source,
	}

	summary = &PreMedicareHealthcareSummary{
		Mode:          mode,
		Source:        quote.Source,
		LocationLabel: healthcareLocationLabel(quote),
		MetalTier:     tier,
		Note:          quote.Note,
	}

	for t := 0; t <= totalYears; t++ {
		age := p.CurrentAge + t
		partnerAge := partnerStartAge + t
		calYear := baseYear + t
		retired := age >= p.RetirementAge

		if !retired {
			continue
		}
		// Partner's active employer plan can cover the household until partner retires.
		if p.PreMedicareEmployerCoverageUntilPartnerRetires && p.HasPartner && p.PartnerWorking && partnerAge < p.PartnerRetirementAge {
			continue
		}

		adults := make([]int, 0, 2)
		if age < 65 {
			adults = append(adults, age)
		}
		if p.HasPartner && partnerAge < 65 {
			adults = append(adults, partnerAge)
		}

		var kids []int
		if len(adults) > 0 {
			for _, c := range p.Children {
				dob, ok := parseBirthDate(c.BirthDate)
				if !ok {
					continue
				}
				cAge := calYear - dob.Year()
				if cAge >= 0 && cAge < 26 {
					kids = append(kids, cAge)
				}
			}
		}

		coveredCount := len(adults) + len(kids)
		var marketAnnualReal float64
		var marketPremMo, marketOOPMo, slcspMo int64

		if coveredCount > 0 {
			tierMo, slcspBaseMo := healthcare.EstimateHouseholdMonthlyPremiumCents(quote, tier, adults, kids)
			medFactor := math.Pow(1.0+p.PreMedicareExcessInflationPct/100.0, float64(t))
			marketPremMo = safeInt64(float64(tierMo) * medFactor)
			slcspMo = safeInt64(float64(slcspBaseMo) * medFactor)
			if includeOOP {
				oopAnnual := p.PreMedicareOOPAnnualCents
				if oopAnnual <= 0 {
					oopAnnual = healthcare.DefaultAnnualOOPCents(tier, coveredCount)
				}
				marketOOPMo = safeInt64((float64(oopAnnual) / 12.0) * medFactor)
			}
			marketAnnualReal = float64(marketPremMo+marketOOPMo) * 12.0

			if !summary.Applicable {
				summary.Applicable = true
				summary.FirstYearAge = age
				summary.FirstYearHouseholdSize = coveredCount
				summary.FirstYearMonthlyPremiumRealCents = marketPremMo
				summary.FirstYearMonthlyOOPRealCents = marketOOPMo
				summary.FirstYearTotalMonthlyRealCents = marketPremMo + marketOOPMo
				meta.firstYearSLCSPMonthlyRealCents = slcspMo
				meta.firstBridgeYearIndex = t
			}
			summary.BridgeYears++
			if marketPremMo+marketOOPMo > summary.PeakMonthlyRealCents {
				summary.PeakMonthlyRealCents = marketPremMo + marketOOPMo
			}
			summary.TotalBridgeCostRealCents += safeInt64(marketAnnualReal)
		}

		if mode == "auto" {
			annualRealByYear[t] = marketAnnualReal
		} else {
			annualRealByYear[t] = healthcareAnnualReal(p, age, partnerAge, retired)
		}
	}

	return annualRealByYear, summary, meta
}

func finalizeHealthcareSummary(summary *PreMedicareHealthcareSummary, meta healthcareScheduleMeta, snap Snapshot, projectedMAGIRealCents int64) {
	if summary == nil || !summary.Applicable {
		return
	}
	hhSize := summary.FirstYearHouseholdSize
	if hhSize < 1 {
		hhSize = 1
	}
	if projectedMAGIRealCents < 0 {
		projectedMAGIRealCents = 0
	}
	aptcMo, fplPct, fpl400, overCliff := healthcare.EstimateAPTC(
		projectedMAGIRealCents, hhSize, meta.quoteStateCode, meta.firstYearSLCSPMonthlyRealCents,
	)
	summary.FPL400ThresholdRealCents = fpl400
	summary.ProjectedPre65MAGIRealCents = projectedMAGIRealCents
	summary.EstimatedFPLPct = fplPct
	summary.OverFPLCliff = overCliff
	summary.EstimatedMonthlyAPTCRealCents = aptcMo
	net := summary.FirstYearTotalMonthlyRealCents - aptcMo
	if net < 0 {
		net = 0
	}
	summary.EstimatedNetMonthlyAfterAPTCRealCents = net

	// Show how much annual subsidy is at stake just under the 400% FPL cliff.
	justUnder := int64(math.Round(float64(fpl400) * 0.98))
	maxAPTC, _, _, _ := healthcare.EstimateAPTC(justUnder, hhSize, meta.quoteStateCode, meta.firstYearSLCSPMonthlyRealCents)
	summary.MaxAnnualSubsidyAtCliffRealCents = maxAPTC * 12

	var guidance []string
	if overCliff && summary.MaxAnnualSubsidyAtCliffRealCents > 100_000 {
		guidance = append(guidance, fmt.Sprintf(
			"2026 400%% FPL cliff: projected pre-65 MAGI ($%s) exceeds the $%s cutoff for a %d-person household. Drawing from Roth or Taxable principal basis to stay below 400%% FPL could unlock up to ~$%s/yr in ACA subsidies.",
			formatCommaInt(projectedMAGIRealCents/100),
			formatCommaInt(fpl400/100),
			hhSize,
			formatCommaInt(summary.MaxAnnualSubsidyAtCliffRealCents/100),
		))
	} else if !overCliff && aptcMo > 0 {
		guidance = append(guidance, fmt.Sprintf(
			"Estimated ~$%s/mo in 2026 ACA Premium Tax Credits at %.0f%% FPL, lowering sticker price from $%s/mo to ~$%s/mo (including OOP allowance).",
			formatCommaInt(aptcMo/100),
			fplPct,
			formatCommaInt(summary.FirstYearTotalMonthlyRealCents/100),
			formatCommaInt(net/100),
		))
	}
	if snap.HSACents > 0 {
		guidance = append(guidance, "Your HSA balance can cover ACA deductibles and out-of-pocket medical costs tax-free during pre-Medicare years.")
	}
	if meta.quoteSource == "national_2026" {
		guidance = append(guidance, "Using US national averages — set your US state in Settings → Tax Profile (or look up a ZIP code) for local rates.")
	}
	if summary.Note != "" {
		guidance = append(guidance, summary.Note)
	}
	summary.Guidance = guidance
}

func formatCommaInt(v int64) string {
	s := fmt.Sprintf("%d", v)
	n := len(s)
	if n <= 3 {
		return s
	}
	var out []byte
	rem := n % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if n > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < n; i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < n {
			out = append(out, ',')
		}
	}
	return string(out)
}
