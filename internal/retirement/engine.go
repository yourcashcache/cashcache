package retirement

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	defaultTaxYear         = 2026
	mainMonteCarloRuns     = 1000
	whatIfMonteCarloRuns   = 500
	maxAnnualDollarsCents  = int64(100_000_000_00) // $100M/yr safety cap
	maxBalanceFloatDollars = 1e13                  // prevent int64 overflow during compounding
)

// DefaultProfile constructs an initial profile auto-seeded from the user's live financial snapshot.
func DefaultProfile(snap Snapshot) Profile {
	income := snap.AnnualizedIncomeCents
	if income <= 0 {
		income = 100_000_00
	}
	spend := snap.AnnualizedExpenseCents
	if spend <= 0 {
		spend = 60_000_00
	}

	var preTax, roth, hsa, taxable int64
	if snap.AnnualizedSavingsCents > 0 {
		rem := snap.AnnualizedSavingsCents
		if snap.Has401kAccount && rem > 0 {
			alloc := int64(math.Round(float64(rem) * 0.60))
			if alloc > 15_000_00 {
				alloc = 15_000_00
			}
			preTax = alloc
			rem -= alloc
		}
		if snap.HasHSAAccount && rem > 0 {
			alloc := rem
			if alloc > 4_400_00 {
				alloc = 4_400_00
			}
			hsa = alloc
			rem -= alloc
		}
		if snap.HasRothIRAAccount && rem > 0 {
			alloc := rem
			if alloc > 7_500_00 {
				alloc = 7_500_00
			}
			roth = alloc
			rem -= alloc
		}
		if rem > 0 {
			taxable = rem
		}
	}

	return Profile{
		CurrentAge:                        35,
		RetirementAge:                     60,
		LifeExpectancyAge:                 92,
		TaxYear:                           defaultTaxYear,
		FilingStatus:                      "single",
		AnnualGrossIncomeCents:            income,
		StateTaxRatePct:                   5.0,
		RetirementEffectiveTaxPct:         0,
		HSAEligible:                       snap.HasHSAAccount,
		HSACoverage:                       "self",
		HasMegaBackdoor:                   false,
		AnnualPreTaxContribCents:          preTax,
		AnnualEmployerMatchCents:          0,
		AnnualRothContribCents:            roth,
		AnnualHSAContribCents:             hsa,
		AnnualTaxableContribCents:         taxable,
		ContribGrowthPct:                  2.5,
		AnnualRetirementSpendCents:        spend,
		DropMortgageAtPayoff:              snap.MortgageMonthlyPICents > 0 && snap.MortgagePayoffYears > 0,
		SafeWithdrawalRatePct:             4.0,
		SocialSecurityMonthlyCents:        220_000, // $2,200/mo today's dollars
		SocialSecurityStartAge:            67,
		OtherRetirementIncomeMonthlyCents: 0,
		IncludeCashInPortfolio:            false,
		UseHoldingsBlendedReturn:          true,
		CustomReturnPct:                   8.0,
		CustomVolatilityPct:               13.5,
		InflationPct:                      2.5,
		USEquityReturnPct:                 9.5,
		IntlEquityReturnPct:               8.5,
		FixedIncomeReturnPct:              4.5,
		CashReturnPct:                     3.0,
		AlternativesReturnPct:             7.5,
		DisplayDollars:                    "real",
	}
}

// ValidateProfile checks bounds and finite numbers on user-provided retirement assumptions.
func ValidateProfile(p Profile) string {
	if p.CurrentAge < 18 || p.CurrentAge > 90 {
		return "current_age must be between 18 and 90"
	}
	if p.RetirementAge < p.CurrentAge || p.RetirementAge > 95 {
		return "retirement_age must be between current_age and 95"
	}
	if p.LifeExpectancyAge <= p.RetirementAge || p.LifeExpectancyAge > 110 {
		return "life_expectancy_age must be greater than retirement_age and at most 110"
	}
	switch p.FilingStatus {
	case "single", "mfj", "hoh", "mfs":
	default:
		return "filing_status must be one of single, mfj, hoh, or mfs"
	}
	switch p.HSACoverage {
	case "", "self", "family":
	default:
		return "hsa_coverage must be self or family"
	}
	switch p.DisplayDollars {
	case "", "real", "nominal":
	default:
		return "display_dollars must be real or nominal"
	}
	if p.SocialSecurityStartAge < 62 || p.SocialSecurityStartAge > 70 {
		return "social_security_start_age must be between 62 and 70"
	}
	if errMsg := checkRate("contrib_growth_pct", p.ContribGrowthPct, -5, 20); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("safe_withdrawal_rate_pct", p.SafeWithdrawalRatePct, 1, 15); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("state_tax_rate_pct", p.StateTaxRatePct, 0, 60); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("retirement_effective_tax_pct", p.RetirementEffectiveTaxPct, 0, 60); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("inflation_pct", p.InflationPct, 0, 15); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("custom_return_pct", p.CustomReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("custom_volatility_pct", p.CustomVolatilityPct, 0, 60); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("us_equity_return_pct", p.USEquityReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("intl_equity_return_pct", p.IntlEquityReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("fixed_income_return_pct", p.FixedIncomeReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("cash_return_pct", p.CashReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("alternatives_return_pct", p.AlternativesReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}

	amounts := []struct {
		name string
		val  int64
	}{
		{"annual_gross_income_cents", p.AnnualGrossIncomeCents},
		{"annual_pretax_contrib_cents", p.AnnualPreTaxContribCents},
		{"annual_employer_match_cents", p.AnnualEmployerMatchCents},
		{"annual_roth_contrib_cents", p.AnnualRothContribCents},
		{"annual_hsa_contrib_cents", p.AnnualHSAContribCents},
		{"annual_taxable_contrib_cents", p.AnnualTaxableContribCents},
		{"annual_retirement_spend_cents", p.AnnualRetirementSpendCents},
		{"social_security_monthly_cents", p.SocialSecurityMonthlyCents},
		{"other_retirement_income_monthly_cents", p.OtherRetirementIncomeMonthlyCents},
	}
	for _, a := range amounts {
		if a.val < 0 || a.val > maxAnnualDollarsCents {
			return fmt.Sprintf("%s must be between 0 and $100,000,000", a.name)
		}
	}
	return ""
}

func checkRate(name string, v, lo, hi float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Sprintf("%s must be a finite value between %.1f and %.1f", name, lo, hi)
	}
	return ""
}

func normalizeProfile(p Profile) Profile {
	if p.TaxYear <= 0 {
		p.TaxYear = defaultTaxYear
	}
	if p.FilingStatus == "" {
		p.FilingStatus = "single"
	}
	if p.HSACoverage == "" {
		p.HSACoverage = "self"
	}
	if p.DisplayDollars == "" {
		p.DisplayDollars = "real"
	}
	if p.SafeWithdrawalRatePct <= 0 {
		p.SafeWithdrawalRatePct = 4.0
	}
	if p.SocialSecurityStartAge < 62 {
		p.SocialSecurityStartAge = 67
	}
	if p.SocialSecurityStartAge > 70 {
		p.SocialSecurityStartAge = 70
	}
	return p
}

// ComputeBlendedPortfolio returns expected nominal return %, real return %, volatility %,
// and updated AssetClassShare slice using the live holdings mix (or balanced fallback).
func ComputeBlendedPortfolio(snap *Snapshot, p Profile) (nomPct, realPct, volPct float64) {
	retByClass := map[string]float64{
		"us_equity":    p.USEquityReturnPct,
		"intl_equity":  p.IntlEquityReturnPct,
		"fixed_income": p.FixedIncomeReturnPct,
		"cash":         p.CashReturnPct,
		"alternatives": p.AlternativesReturnPct,
	}
	volByClass := map[string]float64{
		"us_equity":    16.0,
		"intl_equity":  17.5,
		"fixed_income": 6.0,
		"cash":         1.0,
		"alternatives": 14.0,
	}
	labelByClass := map[string]string{
		"us_equity":    "US Equity",
		"intl_equity":  "International Equity",
		"fixed_income": "Fixed Income",
		"cash":         "Cash",
		"alternatives": "Alternatives",
	}
	classOrder := []string{"us_equity", "intl_equity", "fixed_income", "cash", "alternatives"}

	valByClass := make(map[string]int64)
	var totalClassified int64
	if snap != nil {
		for _, ac := range snap.AssetClasses {
			if _, ok := labelByClass[ac.Key]; ok && ac.ValueCents > 0 {
				valByClass[ac.Key] += ac.ValueCents
				totalClassified += ac.ValueCents
			}
		}
	}

	weights := make(map[string]float64, len(classOrder))
	usingDefault := false
	if totalClassified > 0 {
		for _, k := range classOrder {
			weights[k] = float64(valByClass[k]) / float64(totalClassified)
		}
	} else {
		usingDefault = true
		weights["us_equity"] = 0.70
		weights["intl_equity"] = 0.15
		weights["fixed_income"] = 0.15
	}

	if snap != nil {
		snap.UsingDefaultAllocation = usingDefault
		shares := make([]AssetClassShare, 0, len(classOrder))
		for _, k := range classOrder {
			shares = append(shares, AssetClassShare{
				Key:               k,
				Label:             labelByClass[k],
				ValueCents:        valByClass[k],
				WeightPct:         round1(weights[k] * 100),
				ExpectedReturnPct: round2(retByClass[k]),
				VolatilityPct:     round1(volByClass[k]),
			})
		}
		snap.AssetClasses = shares
	}

	if !p.UseHoldingsBlendedReturn {
		nomPct = p.CustomReturnPct
		volPct = p.CustomVolatilityPct
	} else {
		for _, k := range classOrder {
			nomPct += weights[k] * retByClass[k]
		}
		// Portfolio variance using correlation matrix
		var variance float64
		for _, a := range classOrder {
			wa := weights[a]
			if wa == 0 {
				continue
			}
			sa := volByClass[a] / 100.0
			for _, b := range classOrder {
				wb := weights[b]
				if wb == 0 {
					continue
				}
				sb := volByClass[b] / 100.0
				variance += wa * wb * sa * sb * assetCorrelation(a, b)
			}
		}
		if variance > 0 {
			volPct = math.Sqrt(variance) * 100.0
		}
	}

	infl := p.InflationPct / 100.0
	realPct = (((1.0 + nomPct/100.0) / (1.0 + infl)) - 1.0) * 100.0
	return round2(nomPct), round2(realPct), round2(volPct)
}

func assetCorrelation(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "cash" || b == "cash" {
		return 0.0
	}
	if a > b {
		a, b = b, a
	}
	switch a + ":" + b {
	case "intl_equity:us_equity":
		return 0.78
	case "alternatives:us_equity":
		return 0.55
	case "alternatives:intl_equity":
		return 0.50
	case "fixed_income:us_equity":
		return 0.10
	case "fixed_income:intl_equity":
		return 0.10
	case "alternatives:fixed_income":
		return 0.15
	default:
		return 0.0
	}
}

// Evaluate runs the full deterministic projection, Monte Carlo simulation,
// sensitivity analyses, and 2026 IRS tax-advantage guidance.
func Evaluate(snap Snapshot, p Profile) PlanResult {
	p = normalizeProfile(p)
	baseYear := time.Now().UTC().Year()
	birthYear := baseYear - p.CurrentAge

	nomPct, realPct, volPct := ComputeBlendedPortfolio(&snap, p)
	taxProfile := estimateTaxes(p, snap)

	// Starting portfolio buckets (cents -> float dollars inside simulation)
	startTaxable := math.Max(0, float64(snap.TaxableInvestmentCents))
	if p.IncludeCashInPortfolio && snap.CashCents > 0 {
		startTaxable += float64(snap.CashCents)
	}
	startDeferred := math.Max(0, float64(snap.TaxDeferredCents))
	startRoth := math.Max(0, float64(snap.RothCents))
	startHSA := math.Max(0, float64(snap.HSACents))
	startTotal := startTaxable + startDeferred + startRoth + startHSA

	// Taxable cost basis initialized proportionally (default 70% if untracked)
	startBasis := startTaxable * 0.70
	if snap.TaxableTrackedMVCents > 0 && snap.TaxableCostBasisCents > 0 && snap.TaxableInvestmentCents > 0 {
		ratio := clampFloat(float64(snap.TaxableCostBasisCents)/float64(snap.TaxableTrackedMVCents), 0.0, 1.2)
		startBasis = math.Min(startTaxable, float64(snap.TaxableInvestmentCents)*ratio)
		if p.IncludeCashInPortfolio && snap.CashCents > 0 {
			startBasis += float64(snap.CashCents) // cash basis = par
		}
	}

	// Estimate annual taxable return drag from taxable bond/cash/dividend taxation
	taxDragPct := computeTaxableDragPct(snap, p, taxProfile.combinedMarginalPct, taxProfile.ltcgRatePct)

	// Projected retirement effective tax rate (user override or auto-estimated)
	retEffTax := p.RetirementEffectiveTaxPct / 100.0
	if retEffTax <= 0 {
		retEffTax = taxProfile.retEffectivePct / 100.0
	}
	retEffTax = clampFloat(retEffTax, 0, 0.50)

	// RMD start age under SECURE 2.0 (born >= 1960 => 75, else 73)
	rmdStartAge := 73
	if birthYear >= 1960 {
		rmdStartAge = 75
	}

	// Run deterministic bucket-by-bucket simulation
	years, firstRMDReal, firstRMDNom, peakRMDReal, retireBuckets := runDeterministic(
		snap, p, baseYear,
		startTaxable, startDeferred, startRoth, startHSA, startBasis,
		nomPct/100.0, taxDragPct/100.0, p.InflationPct/100.0,
		taxProfile.ltcgRatePct/100.0, retEffTax, rmdStartAge,
	)

	// Retirement targets & milestones (today's real dollars)
	infl := p.InflationPct / 100.0
	yearsToRetire := p.RetirementAge - p.CurrentAge
	if yearsToRetire < 0 {
		yearsToRetire = 0
	}
	retireDeflator := math.Pow(1.0+infl, float64(yearsToRetire))

	retireSpendReal := float64(p.AnnualRetirementSpendCents)
	if p.DropMortgageAtPayoff && snap.MortgageMonthlyPICents > 0 && snap.MortgagePayoffYears > 0 {
		mortAnnual := float64(snap.MortgageMonthlyPICents * 12)
		if yearsToRetire >= snap.MortgagePayoffYears && mortAnnual < retireSpendReal {
			retireSpendReal -= mortAnnual
		}
	}
	ssAnnualReal := float64(p.SocialSecurityMonthlyCents * 12)
	otherAnnualReal := float64(p.OtherRetirementIncomeMonthlyCents * 12)

	postSSGap := math.Max(0, retireSpendReal-ssAnnualReal-otherAnnualReal)
	// Modest gross-up for estimated retirement tax on blended portfolio withdrawals
	grossUp := 1.0 / math.Max(0.55, 1.0-retEffTax*0.65)
	postSSGapGrossed := postSSGap * grossUp

	swr := math.Max(0.01, p.SafeWithdrawalRatePct/100.0)
	baseSWRTarget := postSSGapGrossed / swr

	var preSSBridge float64
	if p.RetirementAge < p.SocialSecurityStartAge && ssAnnualReal > 0 {
		bridgeYears := p.SocialSecurityStartAge - p.RetirementAge
		rReal := math.Max(0, realPct/100.0)
		preSSBridge = presentValueAnnuity(ssAnnualReal*grossUp, rReal, bridgeYears)
	}
	reqNestEggReal := baseSWRTarget + preSSBridge
	reqNestEggNom := reqNestEggReal * retireDeflator

	// Projected balance at retirement from deterministic path
	retireIdx := yearsToRetire
	if retireIdx >= len(years) {
		retireIdx = len(years) - 1
	}
	projRetireReal := int64(0)
	projRetireNom := int64(0)
	if retireIdx >= 0 && retireIdx < len(years) {
		projRetireReal = years[retireIdx].TotalRealCents
		projRetireNom = years[retireIdx].TotalNominalCents
	}

	fundedPct := 0.0
	if reqNestEggReal > 0 {
		fundedPct = round1((float64(projRetireReal) / reqNestEggReal) * 100.0)
	} else {
		fundedPct = 100.0
	}
	surplusReal := projRetireReal - safeInt64(reqNestEggReal)

	// Coast FI: dollars needed today that compound at real return to reach RequiredNestEgg at RetirementAge
	coastFI := reqNestEggReal
	if yearsToRetire > 0 {
		rReal := realPct / 100.0
		if rReal > -0.5 {
			coastFI = reqNestEggReal / math.Pow(1.0+rReal, float64(yearsToRetire))
		}
	}
	coastReached := startTotal >= coastFI

	// Estimated FI age (first age where deterministic real portfolio >= required nest egg)
	var fiAgePtr *int
	for _, yr := range years {
		if float64(yr.TotalRealCents) >= reqNestEggReal {
			a := yr.Age
			fiAgePtr = &a
			break
		}
	}

	// Main Monte Carlo (1,000 paths, deterministic seed)
	mcSummary, mcBands := runMonteCarlo(
		snap, p,
		startTotal,
		nomPct/100.0, volPct/100.0, taxDragPct/100.0, infl, retEffTax,
		mainMonteCarloRuns, 0x9E3779B97F4A7C15,
	)
	for i := range years {
		if i < len(mcBands) {
			years[i].MC10Cents = safeInt64(mcBands[i][0])
			years[i].MC25Cents = safeInt64(mcBands[i][1])
			years[i].MC50Cents = safeInt64(mcBands[i][2])
			years[i].MC75Cents = safeInt64(mcBands[i][3])
			years[i].MC90Cents = safeInt64(mcBands[i][4])
		}
	}

	// What-If Sensitivities (500 paths each, same seed for fair comparison)
	sensitivities := buildSensitivities(snap, p, startTotal, nomPct, volPct, taxDragPct, infl, retEffTax, mcSummary)

	// 2026 IRS Tax-Advantage Guidance
	taxGuidance := buildTaxGuidance(snap, p, taxProfile, retireBuckets, retireSpendReal, rmdStartAge, firstRMDReal, firstRMDNom, peakRMDReal)

	return PlanResult{
		BlendedNominalReturnPct:       nomPct,
		BlendedRealReturnPct:          realPct,
		BlendedVolatilityPct:          volPct,
		TaxDragPct:                    round2(taxDragPct),
		StartingPortfolioCents:        safeInt64(startTotal),
		RequiredNestEggRealCents:      safeInt64(reqNestEggReal),
		RequiredNestEggNominalCents:   safeInt64(reqNestEggNom),
		BaseSWRTargetRealCents:        safeInt64(baseSWRTarget),
		PreSSBridgeRealCents:          safeInt64(preSSBridge),
		ProjectedAtRetireRealCents:    projRetireReal,
		ProjectedAtRetireNominalCents: projRetireNom,
		FundedPct:                     fundedPct,
		SurplusShortfallRealCents:     surplusReal,
		CoastFINumberRealCents:        safeInt64(coastFI),
		CoastFIReached:                coastReached,
		EstimatedFIAge:                fiAgePtr,
		RetireAnnualSpendRealCents:    safeInt64(retireSpendReal),
		RetireAnnualGapRealCents:      safeInt64(postSSGap),
		Years:                         years,
		MonteCarlo:                    mcSummary,
		Sensitivities:                 sensitivities,
		TaxGuidance:                   taxGuidance,
	}
}

type bucketMixAtRetire struct {
	taxable  float64
	deferred float64
	rothHSA  float64
}

func runDeterministic(
	snap Snapshot,
	p Profile,
	baseYear int,
	taxable, deferred, roth, hsa, taxableBasis float64,
	nomReturn, taxDrag, infl, ltcgRate, retEffTax float64,
	rmdStartAge int,
) (years []ProjectionYear, firstRMDReal, firstRMDNom, peakRMDReal int64, retireBuckets bucketMixAtRetire) {
	totalYears := p.LifeExpectancyAge - p.CurrentAge
	years = make([]ProjectionYear, 0, totalYears+1)

	contribGrowth := p.ContribGrowthPct / 100.0
	taxableNetReturn := nomReturn - taxDrag
	if taxableNetReturn < -0.50 {
		taxableNetReturn = -0.50
	}

	retireIdx := p.RetirementAge - p.CurrentAge
	if retireIdx < 0 {
		retireIdx = 0
	}

	for t := 0; t <= totalYears; t++ {
		age := p.CurrentAge + t
		calYear := baseYear + t
		deflator := math.Pow(1.0+infl, float64(t))
		retired := age >= p.RetirementAge

		var annualContrib, targetSpend, ssInc, otherInc, rmdNom, withdrawalNom, estTaxNom, shortfallNom float64

		if t > 0 {
			// Apply market growth to start-of-year balances
			taxable = math.Max(0, taxable*(1.0+taxableNetReturn))
			deferred = math.Max(0, deferred*(1.0+nomReturn))
			roth = math.Max(0, roth*(1.0+nomReturn))
			hsa = math.Max(0, hsa*(1.0+nomReturn))

			if !retired {
				gFactor := math.Pow(1.0+contribGrowth, float64(t-1))
				preTaxC := float64(p.AnnualPreTaxContribCents+p.AnnualEmployerMatchCents) * gFactor
				rothC := float64(p.AnnualRothContribCents) * gFactor
				hsaC := float64(p.AnnualHSAContribCents) * gFactor
				taxC := float64(p.AnnualTaxableContribCents) * gFactor

				deferred += preTaxC
				roth += rothC
				hsa += hsaC
				taxable += taxC
				taxableBasis += taxC
				annualContrib = preTaxC + rothC + hsaC + taxC
			} else {
				// Target spending (nominal)
				targetSpend = nominalAnnualSpend(snap, p, t, deflator)

				// Guaranteed income
				if age >= p.SocialSecurityStartAge {
					ssInc = float64(p.SocialSecurityMonthlyCents*12) * deflator
				}
				otherInc = float64(p.OtherRetirementIncomeMonthlyCents*12) * deflator

				need := math.Max(0, targetSpend-ssInc-otherInc)

				// Required Minimum Distribution (if age >= rmdStartAge)
				if age >= rmdStartAge && deferred > 0 {
					divisor := rmdDivisor(age)
					rmdNom = math.Min(deferred, deferred/divisor)
					deferred -= rmdNom
					rmdTax := rmdNom * retEffTax
					estTaxNom += rmdTax
					afterTaxRMD := rmdNom - rmdTax
					withdrawalNom += rmdNom

					if afterTaxRMD >= need {
						surplus := afterTaxRMD - need
						taxable += surplus
						taxableBasis += surplus
						need = 0
					} else {
						need -= afterTaxRMD
					}

					rmdReal := rmdNom / deflator
					if firstRMDNom == 0 {
						firstRMDNom = safeInt64(rmdNom)
						firstRMDReal = safeInt64(rmdReal)
					}
					if safeInt64(rmdReal) > peakRMDReal {
						peakRMDReal = safeInt64(rmdReal)
					}
				}

				// Tax-efficient withdrawal sequence: Taxable -> Tax-Deferred -> HSA -> Roth
				if need > 0 && taxable > 0 {
					gainRatio := 0.0
					if taxable > taxableBasis {
						gainRatio = clampFloat((taxable-taxableBasis)/taxable, 0, 1)
					}
					effCapRate := gainRatio * ltcgRate
					grossNeeded := need / math.Max(0.5, 1.0-effCapRate)
					take := math.Min(taxable, grossNeeded)
					taxPaid := take * effCapRate
					netUsed := take - taxPaid
					ratioRemaining := 0.0
					if taxable > 0 {
						ratioRemaining = math.Max(0, (taxable-take)/taxable)
					}
					taxable -= take
					taxableBasis *= ratioRemaining
					withdrawalNom += take
					estTaxNom += taxPaid
					need = math.Max(0, need-netUsed)
				}
				if need > 0 && deferred > 0 {
					grossNeeded := need / math.Max(0.5, 1.0-retEffTax)
					take := math.Min(deferred, grossNeeded)
					taxPaid := take * retEffTax
					netUsed := take - taxPaid
					deferred -= take
					withdrawalNom += take
					estTaxNom += taxPaid
					need = math.Max(0, need-netUsed)
				}
				if need > 0 && hsa > 0 {
					take := math.Min(hsa, need)
					hsa -= take
					withdrawalNom += take
					need = math.Max(0, need-take)
				}
				if need > 0 && roth > 0 {
					take := math.Min(roth, need)
					roth -= take
					withdrawalNom += take
					need = math.Max(0, need-take)
				}
				shortfallNom = need
			}
		}

		// Cap runaway values for safe int64 conversion
		taxable = math.Min(taxable, maxBalanceFloatDollars)
		deferred = math.Min(deferred, maxBalanceFloatDollars)
		roth = math.Min(roth, maxBalanceFloatDollars)
		hsa = math.Min(hsa, maxBalanceFloatDollars)
		totalNom := taxable + deferred + roth + hsa
		totalReal := totalNom / deflator

		if t == retireIdx {
			retireBuckets = bucketMixAtRetire{
				taxable:  taxable,
				deferred: deferred,
				rothHSA:  roth + hsa,
			}
		}

		years = append(years, ProjectionYear{
			YearIndex:                t,
			CalendarYear:             calYear,
			Age:                      age,
			Retired:                  retired,
			Deflator:                 round4(deflator),
			TaxableCents:             safeInt64(taxable),
			TaxDeferredCents:         safeInt64(deferred),
			RothCents:                safeInt64(roth),
			HSACents:                 safeInt64(hsa),
			TotalNominalCents:        safeInt64(totalNom),
			TotalRealCents:           safeInt64(totalReal),
			ContributionCents:        safeInt64(annualContrib),
			TargetSpendCents:         safeInt64(targetSpend),
			SocialSecurityCents:      safeInt64(ssInc),
			OtherIncomeCents:         safeInt64(otherInc),
			RMDCents:                 safeInt64(rmdNom),
			PortfolioWithdrawalCents: safeInt64(withdrawalNom),
			EstimatedTaxCents:        safeInt64(estTaxNom),
			ShortfallCents:           safeInt64(shortfallNom),
		})
	}
	return
}

func nominalAnnualSpend(snap Snapshot, p Profile, yearIdx int, deflator float64) float64 {
	base := float64(p.AnnualRetirementSpendCents)
	if p.DropMortgageAtPayoff && snap.MortgageMonthlyPICents > 0 && snap.MortgagePayoffYears > 0 {
		mortAnnual := float64(snap.MortgageMonthlyPICents * 12)
		if mortAnnual < base {
			nonMort := base - mortAnnual
			mortThisYear := 0.0
			if yearIdx <= snap.MortgagePayoffYears {
				mortThisYear = mortAnnual
			}
			return nonMort*deflator + mortThisYear
		}
	}
	return base * deflator
}

func runMonteCarlo(
	snap Snapshot,
	p Profile,
	startTotal float64,
	nomReturn, vol, taxDrag, infl, retEffTax float64,
	runs int,
	seed uint64,
) (MonteCarloSummary, [][5]float64) {
	if runs < 1 {
		runs = 1
	}
	totalYears := p.LifeExpectancyAge - p.CurrentAge
	numCols := totalYears + 1
	rng := newSplitMix64(seed)

	// Blended net return drags gently only on the taxable share
	taxableShare := 0.25
	if startTotal > 0 {
		taxable := math.Max(0, float64(snap.TaxableInvestmentCents))
		if p.IncludeCashInPortfolio && snap.CashCents > 0 {
			taxable += float64(snap.CashCents)
		}
		taxableShare = clampFloat(taxable/startTotal, 0, 1)
	}
	effReturn := nomReturn - taxDrag*taxableShare
	muLog := math.Log(math.Max(0.50, 1.0+effReturn))
	sigma := math.Max(0, vol)
	drift := muLog - 0.5*sigma*sigma

	// Store per-year balances across all runs for exact percentile bands
	matrix := make([][]float64, numCols)
	for c := range matrix {
		matrix[c] = make([]float64, runs)
	}

	contribGrowth := p.ContribGrowthPct / 100.0
	baseAnnualContrib := float64(p.AnnualPreTaxContribCents + p.AnnualEmployerMatchCents + p.AnnualRothContribCents + p.AnnualHSAContribCents + p.AnnualTaxableContribCents)
	grossUp := 1.0 / math.Max(0.55, 1.0-retEffTax*0.65)
	retireIdx := p.RetirementAge - p.CurrentAge
	if retireIdx < 0 {
		retireIdx = 0
	}
	if retireIdx >= numCols {
		retireIdx = numCols - 1
	}

	// Precompute per-year deterministic cash flow items
	deflators := make([]float64, numCols)
	spends := make([]float64, numCols)
	guarIncomes := make([]float64, numCols)
	contribs := make([]float64, numCols)
	for t := 0; t < numCols; t++ {
		def := math.Pow(1.0+infl, float64(t))
		deflators[t] = def
		age := p.CurrentAge + t
		if t > 0 {
			if age < p.RetirementAge {
				contribs[t] = baseAnnualContrib * math.Pow(1.0+contribGrowth, float64(t-1))
			} else {
				spends[t] = nominalAnnualSpend(snap, p, t, def)
				inc := float64(p.OtherRetirementIncomeMonthlyCents*12) * def
				if age >= p.SocialSecurityStartAge {
					inc += float64(p.SocialSecurityMonthlyCents*12) * def
				}
				guarIncomes[t] = inc
			}
		}
	}

	successCount := 0
	for rIdx := 0; rIdx < runs; rIdx++ {
		bal := startTotal
		matrix[0][rIdx] = bal
		depleted := false
		for t := 1; t < numCols; t++ {
			z := rng.normal()
			yrRet := math.Exp(drift+sigma*z) - 1.0
			if yrRet < -0.55 {
				yrRet = -0.55
			}
			bal = math.Max(0, bal*(1.0+yrRet))
			if p.CurrentAge+t < p.RetirementAge {
				bal += contribs[t]
			} else {
				need := math.Max(0, spends[t]-guarIncomes[t]) * grossUp
				if need > bal {
					bal = 0
					depleted = true
				} else {
					bal -= need
				}
			}
			if bal > maxBalanceFloatDollars {
				bal = maxBalanceFloatDollars
			}
			matrix[t][rIdx] = bal
		}
		if !depleted {
			successCount++
		}
	}

	bands := make([][5]float64, numCols)
	depletionRiskAge := 0
	for t := 0; t < numCols; t++ {
		col := matrix[t]
		sort.Float64s(col)
		bands[t][0] = percentileSorted(col, 0.10)
		bands[t][1] = percentileSorted(col, 0.25)
		bands[t][2] = percentileSorted(col, 0.50)
		bands[t][3] = percentileSorted(col, 0.75)
		bands[t][4] = percentileSorted(col, 0.90)
		if depletionRiskAge == 0 && t > 0 && p.CurrentAge+t >= p.RetirementAge && bands[t][0] <= 0 {
			depletionRiskAge = p.CurrentAge + t
		}
	}

	retDef := deflators[retireIdx]
	endDef := deflators[numCols-1]
	summary := MonteCarloSummary{
		Simulations:                 runs,
		SuccessRatePct:              round1((float64(successCount) / float64(runs)) * 100.0),
		DepletionRiskAge:            depletionRiskAge,
		MedianAtRetirementRealCents: safeInt64(bands[retireIdx][2] / retDef),
		P10AtRetirementRealCents:    safeInt64(bands[retireIdx][0] / retDef),
		P90AtRetirementRealCents:    safeInt64(bands[retireIdx][4] / retDef),
		MedianEndingRealCents:       safeInt64(bands[numCols-1][2] / endDef),
		P10EndingRealCents:          safeInt64(bands[numCols-1][0] / endDef),
	}
	return summary, bands
}

func buildSensitivities(
	snap Snapshot,
	baseProfile Profile,
	startTotal, nomPct, volPct, taxDragPct, infl, retEffTax float64,
	baseMC MonteCarloSummary,
) []SensitivityScenario {
	const seed uint64 = 0x517CC1B727220A95
	out := make([]SensitivityScenario, 0, 5)

	add := func(key, label, desc string, mod Profile, modNomPct float64) {
		mc, _ := runMonteCarlo(snap, mod, startTotal, modNomPct/100.0, volPct/100.0, taxDragPct/100.0, infl, retEffTax, whatIfMonteCarloRuns, seed)
		out = append(out, SensitivityScenario{
			Key:                         key,
			Label:                       label,
			Description:                 desc,
			SuccessRatePct:              mc.SuccessRatePct,
			SuccessDeltaPct:             round1(mc.SuccessRatePct - baseMC.SuccessRatePct),
			RetireBalanceRealCents:      mc.MedianAtRetirementRealCents,
			RetireBalanceDeltaRealCents: mc.MedianAtRetirementRealCents - baseMC.MedianAtRetirementRealCents,
		})
	}

	// 1. Retire 2 years later
	if baseProfile.RetirementAge+2 <= 95 && baseProfile.RetirementAge+2 < baseProfile.LifeExpectancyAge {
		p2 := baseProfile
		p2.RetirementAge += 2
		add("retire_later", "Retire +2 Years", fmt.Sprintf("Work until age %d", p2.RetirementAge), p2, nomPct)
	}

	// 2. Retire 2 years earlier
	if baseProfile.RetirementAge-2 >= baseProfile.CurrentAge {
		p2 := baseProfile
		p2.RetirementAge -= 2
		add("retire_earlier", "Retire -2 Years", fmt.Sprintf("Stop working at age %d", p2.RetirementAge), p2, nomPct)
	}

	// 3. Save +$500/mo ($6,000/yr)
	pSave := baseProfile
	pSave.AnnualTaxableContribCents += 600_000
	add("save_more", "Save +$500/mo", "Add $6,000/yr invested", pSave, nomPct)

	// 4. Lower Market Return (-1.0%)
	add("lower_returns", "Return -1.0%", fmt.Sprintf("%.2f%% nominal vs %.2f%%", nomPct-1.0, nomPct), baseProfile, nomPct-1.0)

	// 5. Delay Social Security to 70 (or claim early at 62 if already 70)
	if baseProfile.SocialSecurityMonthlyCents > 0 {
		pSS := baseProfile
		if baseProfile.SocialSecurityStartAge < 70 {
			oldMult := ssClaimMultiplier(baseProfile.SocialSecurityStartAge)
			newMult := ssClaimMultiplier(70)
			pSS.SocialSecurityStartAge = 70
			pSS.SocialSecurityMonthlyCents = safeInt64(float64(baseProfile.SocialSecurityMonthlyCents) * (newMult / oldMult))
			add("delay_ss", "Delay SS to 70", "+8%/yr delayed credit vs FRA", pSS, nomPct)
		} else {
			oldMult := ssClaimMultiplier(70)
			newMult := ssClaimMultiplier(62)
			pSS.SocialSecurityStartAge = 62
			pSS.SocialSecurityMonthlyCents = safeInt64(float64(baseProfile.SocialSecurityMonthlyCents) * (newMult / oldMult))
			add("delay_ss", "Claim SS at 62", "Early benefit reduction (~30%)", pSS, nomPct)
		}
	}

	return out
}

// ssClaimMultiplier approximates SSA adjustment factors relative to FRA 67.
func ssClaimMultiplier(claimAge int) float64 {
	switch {
	case claimAge <= 62:
		return 0.70
	case claimAge == 63:
		return 0.75
	case claimAge == 64:
		return 0.80
	case claimAge == 65:
		return 0.8667
	case claimAge == 66:
		return 0.9333
	case claimAge == 67:
		return 1.00
	case claimAge == 68:
		return 1.08
	case claimAge == 69:
		return 1.16
	default:
		return 1.24
	}
}

// -------------------- 2026 Federal Taxes & Guidance --------------------

type taxBracket struct {
	upper float64 // taxable income upper bound (math.MaxFloat64 for top)
	rate  float64 // decimal e.g. 0.22
}

type taxProfileEst struct {
	fedMarginalPct    float64
	statePct          float64
	combinedMarginalPct float64
	effFedPct         float64
	ltcgRatePct       float64
	niitApplies       bool
	retMarginalPct    float64
	retEffectivePct   float64
	stdDeduction      float64
	brackets          []taxBracket
}

func fedParams2026(filing string) (stdDed float64, brackets []taxBracket, ltcg15Start, ltcg20Start, niitThreshold float64) {
	switch filing {
	case "mfj":
		stdDed = 32200
		brackets = []taxBracket{
			{24800, 0.10},
			{100800, 0.12},
			{211400, 0.22},
			{403550, 0.24},
			{512450, 0.32},
			{768700, 0.35},
			{math.MaxFloat64, 0.37},
		}
		ltcg15Start, ltcg20Start, niitThreshold = 98900, 613700, 250000
	case "hoh":
		stdDed = 24150
		brackets = []taxBracket{
			{17700, 0.10},
			{67450, 0.12},
			{105700, 0.22},
			{201750, 0.24},
			{256200, 0.32},
			{640600, 0.35},
			{math.MaxFloat64, 0.37},
		}
		ltcg15Start, ltcg20Start, niitThreshold = 66200, 579600, 200000
	case "mfs":
		stdDed = 16100
		brackets = []taxBracket{
			{12400, 0.10},
			{50400, 0.12},
			{105700, 0.22},
			{201775, 0.24},
			{256225, 0.32},
			{384350, 0.35},
			{math.MaxFloat64, 0.37},
		}
		ltcg15Start, ltcg20Start, niitThreshold = 49450, 306850, 125000
	default: // single
		stdDed = 16100
		brackets = []taxBracket{
			{12400, 0.10},
			{50400, 0.12},
			{105700, 0.22},
			{201775, 0.24},
			{256225, 0.32},
			{640600, 0.35},
			{math.MaxFloat64, 0.37},
		}
		ltcg15Start, ltcg20Start, niitThreshold = 49450, 545500, 200000
	}
	return
}

func computeFedTax(taxableIncome float64, brackets []taxBracket) (tax float64, marginalRate float64) {
	if taxableIncome <= 0 {
		return 0, brackets[0].rate
	}
	prev := 0.0
	marginalRate = brackets[0].rate
	for _, b := range brackets {
		if taxableIncome > prev {
			slice := math.Min(taxableIncome, b.upper) - prev
			tax += slice * b.rate
			marginalRate = b.rate
		}
		if taxableIncome <= b.upper {
			break
		}
		prev = b.upper
	}
	return tax, marginalRate
}

func estimateTaxes(p Profile, snap Snapshot) taxProfileEst {
	stdDed, brackets, ltcg15, ltcg20, niitThreshold := fedParams2026(p.FilingStatus)
	gross := float64(p.AnnualGrossIncomeCents) / 100.0
	preTaxDed := float64(p.AnnualPreTaxContribCents+p.AnnualHSAContribCents) / 100.0
	magi := math.Max(0, gross-preTaxDed)
	taxable := math.Max(0, magi-stdDed)

	fedTax, fedMarg := computeFedTax(taxable, brackets)
	effFed := 0.0
	if gross > 0 {
		effFed = (fedTax / gross) * 100.0
	}

	ltcg := 0.0
	if taxable >= ltcg20 {
		ltcg = 20.0
	} else if taxable >= ltcg15 {
		ltcg = 15.0
	}
	niit := magi > niitThreshold
	if niit {
		ltcg += 3.8
	}

	// Estimate retirement marginal & effective rates based on target spending (today's dollars)
	retSpend := float64(p.AnnualRetirementSpendCents) / 100.0
	if p.DropMortgageAtPayoff && snap.MortgageMonthlyPICents > 0 && snap.MortgagePayoffYears > 0 {
		yearsToRet := p.RetirementAge - p.CurrentAge
		mortAnnual := float64(snap.MortgageMonthlyPICents*12) / 100.0
		if yearsToRet >= snap.MortgagePayoffYears && mortAnnual < retSpend {
			retSpend -= mortAnnual
		}
	}
	ssAnnual := float64(p.SocialSecurityMonthlyCents*12) / 100.0
	// Assume ~75% of retirement spending is ordinary taxable (Pre-Tax + taxable SS) for a conservative bracket check
	estRetTaxableIncome := math.Max(0, retSpend*0.80+ssAnnual*0.15-stdDed)
	retFedTax, retFedMarg := computeFedTax(estRetTaxableIncome, brackets)
	retEffPct := p.RetirementEffectiveTaxPct
	if retEffPct <= 0 {
		if retSpend > 0 {
			retEffPct = (retFedTax/retSpend)*100.0 + p.StateTaxRatePct*0.65
		} else {
			retEffPct = 12.0
		}
		retEffPct = clampFloat(retEffPct, 5.0, 42.0)
	}

	return taxProfileEst{
		fedMarginalPct:      round1(fedMarg * 100.0),
		statePct:            round1(p.StateTaxRatePct),
		combinedMarginalPct: round1(fedMarg*100.0 + p.StateTaxRatePct),
		effFedPct:           round1(effFed),
		ltcgRatePct:         round1(ltcg),
		niitApplies:         niit,
		retMarginalPct:      round1(retFedMarg*100.0 + p.StateTaxRatePct*0.65),
		retEffectivePct:     round1(retEffPct),
		stdDeduction:        stdDed,
		brackets:            brackets,
	}
}

func computeTaxableDragPct(snap Snapshot, p Profile, combinedMargPct, ltcgRatePct float64) float64 {
	totalTaxable := float64(snap.TaxableInvestmentCents)
	if p.IncludeCashInPortfolio && snap.CashCents > 0 {
		totalTaxable += float64(snap.CashCents)
	}
	if totalTaxable <= 0 {
		return 0
	}
	bondDollars := float64(snap.TaxableFixedIncomeCents)
	cashDollars := float64(snap.TaxableCashSweepCents)
	if p.IncludeCashInPortfolio && snap.CashCents > 0 {
		cashDollars += float64(snap.CashCents)
	}
	eqDollars := math.Max(0, totalTaxable-bondDollars-cashDollars)

	bondTax := bondDollars * 0.045 * (combinedMargPct / 100.0)
	cashTax := cashDollars * 0.035 * (combinedMargPct / 100.0)
	eqDiv := float64(snap.Trailing12MTaxableDividendsCents)
	if eqDiv <= 0 {
		eqDiv = eqDollars * 0.016
	}
	eqTax := eqDiv * (ltcgRatePct / 100.0)

	dragPct := ((bondTax + cashTax + eqTax) / totalTaxable) * 100.0
	return clampFloat(dragPct, 0, 2.5)
}

func buildTaxGuidance(
	snap Snapshot,
	p Profile,
	tp taxProfileEst,
	retireBuckets bucketMixAtRetire,
	retireSpendReal float64,
	rmdStartAge int,
	firstRMDReal, firstRMDNom, peakRMDReal int64,
) TaxGuidance {
	// 1. Pre-Tax vs Roth Verdict
	spread := tp.combinedMarginalPct - tp.retEffectivePct
	verdict := "split"
	summary := fmt.Sprintf("Your current combined marginal rate (%.1f%%) is close to your projected retirement effective rate (%.1f%%). Splitting contributions between Pre-Tax and Roth keeps retirement tax brackets flexible.", tp.combinedMarginalPct, tp.retEffectivePct)
	if spread >= 3.0 {
		verdict = "pretax"
		summary = fmt.Sprintf("Your current combined marginal rate (%.1f%%) exceeds your projected retirement effective rate (%.1f%%) by %.1f pts. Prioritizing Pre-Tax 401(k)/403(b) & HSA deductions generally captures immediate tax arbitrage.", tp.combinedMarginalPct, tp.retEffectivePct, spread)
	} else if spread <= -2.0 {
		verdict = "roth"
		summary = fmt.Sprintf("Your projected retirement effective rate (%.1f%%) is higher than or near your current marginal rate (%.1f%%). Prioritizing Roth contributions locks in today's lower tax rate for tax-free compounding.", tp.retEffectivePct, tp.combinedMarginalPct)
	}

	// 2. 2026 IRS Contribution Priority Waterfall
	var hsaLimit int64 = 4_400_00
	if p.HSACoverage == "family" {
		hsaLimit = 8_750_00
	}
	if p.CurrentAge >= 55 {
		hsaLimit += 1_000_00
	}

	var iraLimit int64 = 7_500_00
	if p.CurrentAge >= 50 {
		iraLimit += 1_100_00
	}

	var k401Limit int64 = 24_500_00
	k401Badge := "2026 limit"
	if p.CurrentAge >= 60 && p.CurrentAge <= 63 {
		k401Limit += 11_250_00
		k401Badge = "Age 60–63 super catch-up"
	} else if p.CurrentAge >= 50 {
		k401Limit += 8_000_00
		k401Badge = "Age 50+ catch-up"
	}

	var sec415Cap int64 = 72_000_00
	if p.CurrentAge >= 60 && p.CurrentAge <= 63 {
		sec415Cap += 11_250_00
	} else if p.CurrentAge >= 50 {
		sec415Cap += 8_000_00
	}

	// Check Roth IRA MAGI phase-out (2026 thresholds)
	magi := math.Max(0, float64(p.AnnualGrossIncomeCents-p.AnnualPreTaxContribCents-p.AnnualHSAContribCents)/100.0)
	backdoorNeeded := false
	phaseOutNote := "Direct Roth IRA eligible at current income."
	switch p.FilingStatus {
	case "mfj":
		if magi >= 242000 {
			backdoorNeeded = true
			phaseOutNote = "MAGI is inside/above the 2026 MFJ Roth IRA phase-out ($242k–$252k); use Backdoor Roth IRA."
		}
	case "mfs":
		if magi >= 0 {
			backdoorNeeded = true
			phaseOutNote = "MFS Roth IRA phase-out starts at $0 ($0–$10k); Backdoor Roth IRA is typically required."
		}
	default:
		if magi >= 153000 {
			backdoorNeeded = true
			phaseOutNote = "MAGI is inside/above the 2026 Single/HoH Roth IRA phase-out ($153k–$168k); use Backdoor Roth IRA."
		}
	}

	var proRataWarning string
	if backdoorNeeded && snap.TraditionalIRACents > 0 {
		proRataWarning = fmt.Sprintf("Pro-Rata Rule Alert: You hold %s in Traditional/Rollover IRA accounts. Doing a Backdoor Roth conversion triggers proportional taxation on pre-tax IRA balances on IRS Form 8606. Consider rolling pre-tax IRAs into an employer 401(k) first if permitted.", fmtUSD(snap.TraditionalIRACents))
	}

	steps := make([]ContributionStep, 0, 6)

	// Step 1: 401(k) Employer Match
	matchStatus := "opportunity"
	matchDetail := "Contribute enough to capture 100% of your employer's 401(k)/403(b) match — an immediate guaranteed return."
	if p.AnnualEmployerMatchCents > 0 && p.AnnualPreTaxContribCents+p.AnnualRothContribCents > 0 {
		matchStatus = "complete"
		matchDetail = fmt.Sprintf("Capturing %s/yr in employer match. Verify your plan has no true-up gap if you front-load.", fmtUSD(p.AnnualEmployerMatchCents))
	} else if !snap.Has401kAccount && p.AnnualEmployerMatchCents == 0 {
		matchStatus = "not_applicable"
		matchDetail = "No employer 401(k)/403(b) match detected. Enter your employer match above if offered."
	}
	steps = append(steps, ContributionStep{
		Order:            1,
		Key:              "employer_match",
		Title:            "Capture Full Employer 401(k) Match",
		Status:           matchStatus,
		AnnualLimitCents: p.AnnualEmployerMatchCents,
		PlannedCents:     p.AnnualEmployerMatchCents,
		Badge:            "Free return",
		Detail:           matchDetail,
	})

	// Step 2: HSA
	hsaStatus := "not_applicable"
	hsaRem := int64(0)
	hsaTaxSave := int64(0)
	hsaDetail := "Enable HSA Eligible in Advanced settings if enrolled in a qualifying High-Deductible Health Plan (HDHP)."
	if p.HSAEligible {
		hsaRem = maxInt64(0, hsaLimit-p.AnnualHSAContribCents)
		hsaTaxSave = safeInt64(float64(minInt64(hsaLimit, p.AnnualHSAContribCents)) * ((tp.combinedMarginalPct + 7.65) / 100.0))
		if p.AnnualHSAContribCents >= hsaLimit {
			hsaStatus = "complete"
		} else if p.AnnualHSAContribCents > 0 {
			hsaStatus = "partial"
		} else {
			hsaStatus = "opportunity"
		}
		hsaDetail = "Triple-tax-advantaged (pre-tax in, tax-free growth, tax-free medical out). Payroll contributions also save 7.65% FICA."
	}
	hsaBadge := "2026 limit"
	if p.CurrentAge >= 55 {
		hsaBadge = "Age 55+ catch-up"
	}
	steps = append(steps, ContributionStep{
		Order:                    2,
		Key:                      "hsa",
		Title:                    "Max Health Savings Account (HSA)",
		Status:                   hsaStatus,
		AnnualLimitCents:         hsaLimit,
		PlannedCents:             p.AnnualHSAContribCents,
		RemainingRoomCents:       hsaRem,
		EstAnnualTaxSavingsCents: hsaTaxSave,
		Badge:                    hsaBadge,
		Detail:                   hsaDetail,
	})

	// Step 3: Roth IRA / Backdoor Roth
	rothPlanned := minInt64(iraLimit, p.AnnualRothContribCents)
	rothRem := maxInt64(0, iraLimit-rothPlanned)
	rothStatus := "opportunity"
	if rothPlanned >= iraLimit {
		rothStatus = "complete"
	} else if rothPlanned > 0 {
		rothStatus = "partial"
	}
	if proRataWarning != "" {
		rothStatus = "caution"
	}
	rothTitle := "Max Roth IRA"
	rothBadge := "Tax-free growth"
	if backdoorNeeded {
		rothTitle = "Backdoor Roth IRA"
		rothBadge = "MAGI phase-out"
	}
	steps = append(steps, ContributionStep{
		Order:              3,
		Key:                "roth_ira",
		Title:              rothTitle,
		Status:             rothStatus,
		AnnualLimitCents:   iraLimit,
		PlannedCents:       rothPlanned,
		RemainingRoomCents: rothRem,
		Badge:              rothBadge,
		Detail:             phaseOutNote + " Note: Roth IRA contributions entered above are shared across IRA/Roth 401(k).",
		Warning:            proRataWarning,
	})

	// Step 4: Max 401(k) / 403(b) Elective Deferral
	kPlanned := minInt64(k401Limit, p.AnnualPreTaxContribCents)
	kRem := maxInt64(0, k401Limit-kPlanned)
	kStatus := "opportunity"
	if kPlanned >= k401Limit {
		kStatus = "complete"
	} else if kPlanned > 0 {
		kStatus = "partial"
	}
	kTaxSave := safeInt64(float64(kPlanned) * (tp.combinedMarginalPct / 100.0))
	steps = append(steps, ContributionStep{
		Order:                    4,
		Key:                      "max_401k",
		Title:                    "Max 401(k) / 403(b) Deferral",
		Status:                   kStatus,
		AnnualLimitCents:         k401Limit,
		PlannedCents:             kPlanned,
		RemainingRoomCents:       kRem,
		EstAnnualTaxSavingsCents: kTaxSave,
		Badge:                    k401Badge,
		Detail:                   fmt.Sprintf("Each additional $1,000 pre-tax saves ~%s in current combined federal + state tax.", fmtUSD(safeInt64(100_000*(tp.combinedMarginalPct/100.0)))),
	})

	// Step 5: Mega Backdoor Roth
	megaRoom := maxInt64(0, sec415Cap-kPlanned-p.AnnualEmployerMatchCents)
	megaStatus := "not_applicable"
	megaDetail := "Optional: check if your 401(k) allows after-tax contributions plus in-plan Roth conversions (2026 §415(c) cap $72,000 excl. catch-up)."
	if p.HasMegaBackdoor && megaRoom > 0 {
		megaStatus = "opportunity"
		megaDetail = fmt.Sprintf("Your plan allows after-tax Mega Backdoor Roth. Estimated remaining §415(c) room: %s/yr.", fmtUSD(megaRoom))
	}
	steps = append(steps, ContributionStep{
		Order:              5,
		Key:                "mega_backdoor",
		Title:              "Mega Backdoor Roth (After-Tax 401k)",
		Status:             megaStatus,
		AnnualLimitCents:   megaRoom,
		PlannedCents:       0,
		RemainingRoomCents: megaRoom,
		Badge:              "High savers",
		Detail:             megaDetail,
	})

	// Step 6: Taxable Brokerage
	taxableStatus := "opportunity"
	if p.AnnualTaxableContribCents > 0 {
		taxableStatus = "complete"
	}
	steps = append(steps, ContributionStep{
		Order:            6,
		Key:              "taxable_brokerage",
		Title:            "Invest Surplus in Taxable Brokerage",
		Status:           taxableStatus,
		AnnualLimitCents: 0,
		PlannedCents:     p.AnnualTaxableContribCents,
		Badge:            "No limit · LTCG",
		Detail:           "Flexible early-retirement bridge with no age-59½ penalty, tax-loss harvesting, and step-up in basis.",
	})

	// 3. Asset Location & Tax Drag Report
	assetLoc := buildAssetLocationReport(snap, p, tp)

	// 4. Withdrawal Sequencing, RMD Risk & Roth Conversion Window
	withdrawal := buildWithdrawalStrategy(p, tp, retireBuckets, retireSpendReal, rmdStartAge, firstRMDReal, firstRMDNom, peakRMDReal)

	return TaxGuidance{
		TaxYear:                         p.TaxYear,
		FilingStatus:                    p.FilingStatus,
		EstimatedFederalMarginalPct:     tp.fedMarginalPct,
		EstimatedStatePct:               tp.statePct,
		CombinedMarginalPct:             tp.combinedMarginalPct,
		EstimatedEffectiveFedPct:        tp.effFedPct,
		EstimatedLTCGRatePct:            tp.ltcgRatePct,
		NIITApplies:                     tp.niitApplies,
		ProjectedRetirementMarginalPct:  tp.retMarginalPct,
		ProjectedRetirementEffectivePct: tp.retEffectivePct,
		PreTaxVsRothVerdict:             verdict,
		PreTaxVsRothSummary:             summary,
		ProRataWarning:                  proRataWarning,
		ContributionWaterfall:           steps,
		AssetLocation:                   assetLoc,
		Withdrawal:                      withdrawal,
	}
}

func buildAssetLocationReport(snap Snapshot, p Profile, tp taxProfileEst) AssetLocationReport {
	items := make([]TaxInsightItem, 0, 6)
	var totalDrag, optimizable int64

	bondTax := safeInt64(float64(snap.TaxableFixedIncomeCents) * 0.045 * (tp.combinedMarginalPct / 100.0))
	cashTax := safeInt64(float64(snap.TaxableCashSweepCents) * 0.035 * (tp.combinedMarginalPct / 100.0))
	eqDiv := float64(snap.Trailing12MTaxableDividendsCents)
	if eqDiv <= 0 {
		eqDiv = float64(snap.TaxableUSEquityCents+snap.TaxableIntlEquityCents) * 0.016
	}
	eqTax := safeInt64(eqDiv * (tp.ltcgRatePct / 100.0))
	totalDrag = bondTax + cashTax + eqTax

	if snap.TaxableFixedIncomeCents >= 500_000 { // >= $5k
		items = append(items, TaxInsightItem{
			Severity:    "high",
			Category:    "Asset Location",
			Title:       "Move Bonds Out of Taxable Brokerage",
			Detail:      fmt.Sprintf("%s of fixed income in taxable generates ordinary-income interest taxed at ~%.1f%%. Shifting bonds into Pre-Tax 401(k)/IRA frees taxable space for low-turnover index ETFs.", fmtUSD(snap.TaxableFixedIncomeCents), tp.combinedMarginalPct),
			ImpactCents: bondTax,
		})
		optimizable += bondTax
	}
	if snap.RothFixedIncomeCents >= 500_000 {
		estOpp := safeInt64(float64(snap.RothFixedIncomeCents) * 0.03 * (tp.ltcgRatePct / 100.0))
		items = append(items, TaxInsightItem{
			Severity:    "medium",
			Category:    "Asset Location",
			Title:       "Consider Higher-Growth Equities in Roth",
			Detail:      fmt.Sprintf("%s of fixed income sits inside tax-free Roth space. Holding high-growth equities in Roth and bonds in Pre-Tax maximizes long-term tax-free compounding.", fmtUSD(snap.RothFixedIncomeCents)),
			ImpactCents: estOpp,
		})
		optimizable += estOpp
	}
	if snap.TaxableCashSweepCents >= 2_500_000 && p.StateTaxRatePct >= 4.0 {
		stateSave := safeInt64(float64(snap.TaxableCashSweepCents) * 0.035 * (p.StateTaxRatePct / 100.0))
		items = append(items, TaxInsightItem{
			Severity:    "medium",
			Category:    "State Taxes",
			Title:       "Use State-Tax-Exempt Treasury Funds for Cash",
			Detail:      fmt.Sprintf("%s in taxable cash/money market funds may owe %.1f%% state tax. U.S. Treasury ETFs/money markets (e.g. SGOV, VUSXX) are generally state-tax-exempt.", fmtUSD(snap.TaxableCashSweepCents), p.StateTaxRatePct),
			ImpactCents: stateSave,
		})
		optimizable += stateSave
	}
	if snap.TaxableIntlEquityCents >= 1_000_000 {
		ftc := safeInt64(float64(snap.TaxableIntlEquityCents) * 0.0022)
		items = append(items, TaxInsightItem{
			Severity:    "positive",
			Category:    "Foreign Tax Credit",
			Title:       "International Equity Well-Placed in Taxable",
			Detail:      fmt.Sprintf("%s in taxable international funds qualifies for the Foreign Tax Credit (~%s/yr estimated credit), which is lost inside IRAs/401(k)s.", fmtUSD(snap.TaxableIntlEquityCents), fmtUSD(ftc)),
			ImpactCents: ftc,
		})
	}
	if snap.RothEquityCents > 0 {
		items = append(items, TaxInsightItem{
			Severity: "positive",
			Category: "Asset Location",
			Title:    "Growth Equities Compounding Tax-Free in Roth",
			Detail:   fmt.Sprintf("%s of equities sit inside Roth accounts, shielding future appreciation and dividends from tax permanently.", fmtUSD(snap.RothEquityCents)),
		})
	}
	if snap.TaxableUnrealizedLossCents > 10_000 && snap.TaxLossCandidateCount > 0 {
		tlhSave := safeInt64(float64(snap.TaxableUnrealizedLossCents) * (tp.combinedMarginalPct / 100.0))
		items = append(items, TaxInsightItem{
			Severity:    "info",
			Category:    "Tax-Loss Harvesting",
			Title:       fmt.Sprintf("%d Harvestable Taxable Loss Position(s)", snap.TaxLossCandidateCount),
			Detail:      fmt.Sprintf("%s in unrealized taxable losses could offset gains or up to $3,000/yr of ordinary income at your ~%.1f%% marginal rate. Avoid repurchasing substantially identical funds within 30 days (wash-sale rule).", fmtUSD(snap.TaxableUnrealizedLossCents), tp.combinedMarginalPct),
			ImpactCents: tlhSave,
		})
	}
	if len(items) == 0 {
		items = append(items, TaxInsightItem{
			Severity: "info",
			Category: "Asset Location",
			Title:    "Connect or Classify Holdings for Tailored Guidance",
			Detail:   "Once taxable, Pre-Tax, and Roth holdings are synced and assigned asset classes, Money quantifies exact annual tax drag and relocation ideas.",
		})
	}

	return AssetLocationReport{
		EstimatedAnnualTaxDragCents:      totalDrag,
		EstimatedOptimizableSavingsCents: optimizable,
		Items:                            items,
	}
}

func buildWithdrawalStrategy(
	p Profile,
	tp taxProfileEst,
	b bucketMixAtRetire,
	retireSpendReal float64,
	rmdStartAge int,
	firstRMDReal, firstRMDNom, peakRMDReal int64,
) WithdrawalStrategy {
	total := b.taxable + b.deferred + b.rothHSA
	taxPct, defPct, rothPct := 0.0, 0.0, 0.0
	if total > 0 {
		taxPct = round1((b.taxable / total) * 100.0)
		defPct = round1((b.deferred / total) * 100.0)
		rothPct = round1(math.Max(0, 100.0-taxPct-defPct))
	}

	preTaxHeavy := defPct > 75.0
	rmdRisk := "low"
	if firstRMDReal > 10_000_000 || (retireSpendReal > 0 && float64(firstRMDReal) > retireSpendReal*0.60) {
		rmdRisk = "high"
	} else if firstRMDReal > 4_000_000 || (retireSpendReal > 0 && float64(firstRMDReal) > retireSpendReal*0.30) {
		rmdRisk = "moderate"
	}

	convYears := rmdStartAge - p.RetirementAge
	if convYears < 0 {
		convYears = 0
	}

	// Suggested annual Roth conversion headroom up to top of 22% (or 12% if lower income) federal bracket
	var targetBracketTop float64
	if len(tp.brackets) >= 3 {
		if tp.retMarginalPct <= 16.0 {
			targetBracketTop = tp.brackets[1].upper // top of 12%
		} else {
			targetBracketTop = tp.brackets[2].upper // top of 22%
		}
	}
	var suggestedConvReal int64
	if convYears > 0 && b.deferred > 0 && targetBracketTop > 0 {
		ssAnnual := float64(p.SocialSecurityMonthlyCents*12) / 100.0
		room := math.Max(0, targetBracketTop+tp.stdDeduction-ssAnnual*0.50)
		suggestedConvReal = safeInt64(room * 100.0)
	}

	steps := []string{
		"1. Satisfy Required Minimum Distributions (RMDs) first once age " + fmt.Sprint(rmdStartAge) + " begins to avoid the 25% IRS penalty.",
		"2. Draw from Taxable Brokerage next, harvesting 0% long-term capital gains up to the standard deduction + 0% LTCG threshold.",
		"3. Fill low ordinary brackets (10% / 12%) with Pre-Tax 401(k)/IRA withdrawals or proactive Roth conversions during low-income gap years.",
		"4. Preserve Roth & HSA for last — maximizing tax-free growth, flexibility for ACA subsidies/Medicare IRMAA cliffs, and legacy efficiency.",
	}

	return WithdrawalStrategy{
		TaxableShareAtRetirePct:            taxPct,
		TaxDeferredShareAtRetirePct:        defPct,
		RothHSAShareAtRetirePct:            rothPct,
		RMDStartAge:                        rmdStartAge,
		ProjectedFirstRMDRealCents:         firstRMDReal,
		ProjectedFirstRMDNominalCents:      firstRMDNom,
		ProjectedPeakRMDRealCents:          peakRMDReal,
		RMDRiskLevel:                       rmdRisk,
		RothConversionWindowYears:          convYears,
		SuggestedAnnualConversionRealCents: suggestedConvReal,
		PreTaxHeavyWarning:                 preTaxHeavy,
		SequencingSteps:                    steps,
	}
}

// IRS Uniform Lifetime Table (2022+) distribution periods for RMDs.
func rmdDivisor(age int) float64 {
	table := map[int]float64{
		72: 27.4, 73: 26.5, 74: 25.5, 75: 24.6, 76: 23.7, 77: 22.9, 78: 22.0, 79: 21.1,
		80: 20.2, 81: 19.4, 82: 18.5, 83: 17.7, 84: 16.8, 85: 16.0, 86: 15.2, 87: 14.4,
		88: 13.7, 89: 12.9, 90: 12.2, 91: 11.5, 92: 10.8, 93: 10.1, 94: 9.5, 95: 8.9,
		96: 8.4, 97: 7.8, 98: 7.3, 99: 6.8, 100: 6.4, 101: 6.0, 102: 5.6, 103: 5.2,
		104: 4.9, 105: 4.6, 106: 4.3, 107: 4.1, 108: 3.9, 109: 3.7, 110: 3.5,
	}
	if age < 72 {
		return 27.4
	}
	if age > 110 {
		return 3.5
	}
	if d, ok := table[age]; ok {
		return d
	}
	return 20.0
}

// -------------------- Helpers & Deterministic PRNG --------------------

type splitMix64 struct {
	state uint64
}

func newSplitMix64(seed uint64) *splitMix64 {
	return &splitMix64{state: seed}
}

func (r *splitMix64) nextUint64() uint64 {
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *splitMix64) uniform() float64 {
	// (0, 1) strictly positive to keep math.Log safe
	return (float64(r.nextUint64()>>11) + 0.5) / (float64(uint64(1)<<53) + 1.0)
}

func (r *splitMix64) normal() float64 {
	u1 := r.uniform()
	u2 := r.uniform()
	return math.Sqrt(-2.0*math.Log(u1)) * math.Cos(2.0*math.Pi*u2)
}

func presentValueAnnuity(payment, realRate float64, years int) float64 {
	if years <= 0 || payment <= 0 {
		return 0
	}
	if math.Abs(realRate) < 1e-6 {
		return payment * float64(years)
	}
	return payment * (1.0 - math.Pow(1.0+realRate, float64(-years))) / realRate
}

func percentileSorted(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return sorted[lo]
	}
	frac := idx - float64(lo)
	return sorted[lo] + (sorted[hi]-sorted[lo])*frac
}

func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func safeInt64(v float64) int64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v > 9e15 {
		return 9e15
	}
	if v < -9e15 {
		return -9e15
	}
	return int64(math.Round(v))
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10000) / 10000
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func fmtUSD(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	dollars := cents / 100
	s := fmt.Sprintf("%d", dollars)
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-$" + b.String()
	}
	return "$" + b.String()
}
