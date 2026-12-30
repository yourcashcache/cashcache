package retirement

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
