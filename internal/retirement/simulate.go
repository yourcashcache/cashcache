package retirement

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	mainMonteCarloRuns     = 1000
	whatIfMonteCarloRuns   = 500
	maxBalanceFloatDollars = 1e13 // prevent int64 overflow during compounding
)

// Evaluate runs the full deterministic projection, Monte Carlo simulation,
// sensitivity analyses, early-retirement bridge check, and 2026 IRS tax-advantage guidance.
func Evaluate(snap Snapshot, p Profile) PlanResult {
	now := time.Now().UTC()
	p = normalizeProfile(p, now)
	baseYear := now.Year()

	effAge, birthYear, irsCatchupAge := resolvePrimaryAges(p, now)
	p.CurrentAge = effAge
	var partnerEffAge, partnerCatchupAge int
	if p.HasPartner {
		partnerEffAge, _, partnerCatchupAge = resolvePartnerAges(p, now)
	}
	_, _, fraLabel := ssaFullRetirementAge(birthYear)
	rmdStartAge := rmdStartAgeForBirthYear(birthYear)

	estSSMonthly := EstimateSocialSecurityMonthlyCents(p.AnnualGrossIncomeCents, p.SocialSecurityStartAge, birthYear)
	var partnerEstSSMonthly int64
	if p.HasPartner && p.PartnerWorking {
		_, pBirthYr, _ := resolvePartnerAges(p, now)
		// Rough spousal estimate: half of primary FRA or scaled estimate from half household income
		partnerEstSSMonthly = EstimateSocialSecurityMonthlyCents(p.AnnualGrossIncomeCents/2, p.PartnerSocialSecurityStartAge, pBirthYr)
	}

	nomPct, realPct, volPct := ComputeBlendedPortfolio(&snap, p)
	taxProfile := estimateTaxes(p, snap, baseYear)

	startTaxable := math.Max(0, float64(snap.TaxableInvestmentCents))
	if p.IncludeCashInPortfolio && snap.CashCents > 0 {
		startTaxable += float64(snap.CashCents)
	}
	startDeferred := math.Max(0, float64(snap.TaxDeferredCents))
	startRoth := math.Max(0, float64(snap.RothCents))
	startHSA := math.Max(0, float64(snap.HSACents))
	startTotal := startTaxable + startDeferred + startRoth + startHSA

	startBasis := startTaxable * 0.70
	if snap.TaxableTrackedMVCents > 0 && snap.TaxableCostBasisCents >= 0 && snap.TaxableInvestmentCents > 0 {
		ratio := clampFloat(float64(snap.TaxableCostBasisCents)/float64(snap.TaxableTrackedMVCents), 0.0, 1.2)
		startBasis = math.Min(startTaxable, float64(snap.TaxableInvestmentCents)*ratio)
		if p.IncludeCashInPortfolio && snap.CashCents > 0 {
			startBasis += float64(snap.CashCents)
		}
	}

	taxDragPct := computeTaxableDragPct(snap, p, taxProfile.combinedMarginalPct, taxProfile.ltcgRatePct)

	retEffTax := p.RetirementEffectiveTaxPct / 100.0
	if retEffTax <= 0 {
		retEffTax = taxProfile.retEffectivePct / 100.0
	}
	retEffTax = clampFloat(retEffTax, 0, 0.50)

	childByYear, childSummary := computeChildrenSchedule(p, baseYear)
	healthcareByYear, hcSummary, hcMeta := computeHealthcareSchedule(p, snap, baseYear, partnerEffAge)
	mortLines := resolveMortgageLines(snap)
	ssFactor := 1.0 - clampFloat(p.SocialSecurityHaircutPct, 0, 100)/100.0

	// Run deterministic bucket-by-bucket simulation
	years, firstRMDReal, firstRMDNom, peakRMDReal, retireBuckets, bridgeMAGIReal := runDeterministic(
		p, baseYear, partnerEffAge, mortLines, childByYear, healthcareByYear, hcMeta.firstBridgeYearIndex, ssFactor,
		startTaxable, startDeferred, startRoth, startHSA, startBasis,
		nomPct/100.0, volPct/100.0, taxDragPct/100.0, p.InflationPct/100.0,
		taxProfile.ltcgRatePct/100.0, retEffTax, rmdStartAge,
	)
	if hcSummary.Applicable {
		magi := safeInt64(bridgeMAGIReal)
		if magi <= 0 && hcMeta.firstBridgeYearIndex == 0 {
			// Already retired & under 65 right now: approximate annual taxable draw from target spend.
			magi = safeInt64(float64(p.AnnualRetirementSpendCents) * 0.70)
		}
		finalizeHealthcareSummary(hcSummary, hcMeta, snap, magi)
	}

	// Retirement targets & milestones (today's real dollars)
	infl := p.InflationPct / 100.0
	yearsToRetire := p.RetirementAge - p.CurrentAge
	if yearsToRetire < 0 {
		yearsToRetire = 0
	}
	retireDeflator := math.Pow(1.0+infl, float64(yearsToRetire))

	retireSpendReal := float64(p.AnnualRetirementSpendCents)
	if p.DropMortgageAtPayoff && len(mortLines) > 0 {
		_, _, freedAtRet := mortgageCashFlowsAtYear(mortLines, yearsToRetire)
		if freedAtRet > 0 && freedAtRet < retireSpendReal {
			retireSpendReal -= freedAtRet
		}
	}
	ssAnnualReal := float64(p.SocialSecurityMonthlyCents*12) * ssFactor
	if p.HasPartner {
		ssAnnualReal += float64(p.PartnerSocialSecurityMonthlyCents*12) * ssFactor
	}
	otherAnnualReal := float64(p.OtherRetirementIncomeMonthlyCents * 12)

	postSSGap := math.Max(0, retireSpendReal-ssAnnualReal-otherAnnualReal)
	grossUp := 1.0 / math.Max(0.55, 1.0-retEffTax*0.65)
	postSSGapGrossed := postSSGap * grossUp

	swr := math.Max(0.01, p.SafeWithdrawalRatePct/100.0)
	baseSWRTarget := postSSGapGrossed / swr

	var preSSBridge float64
	if p.RetirementAge < p.SocialSecurityStartAge && p.SocialSecurityMonthlyCents > 0 {
		bridgeYears := p.SocialSecurityStartAge - p.RetirementAge
		rReal := math.Max(0, realPct/100.0)
		preSSBridge = presentValueAnnuity(float64(p.SocialSecurityMonthlyCents*12)*ssFactor*grossUp, rReal, bridgeYears)
	}
	reqNestEggReal := baseSWRTarget + preSSBridge
	reqNestEggNom := reqNestEggReal * retireDeflator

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

	coastFI := reqNestEggReal
	if yearsToRetire > 0 {
		rReal := realPct / 100.0
		if rReal > -0.5 {
			coastFI = reqNestEggReal / math.Pow(1.0+rReal, float64(yearsToRetire))
		}
	}
	coastReached := startTotal >= coastFI

	var fiAgePtr *int
	for _, yr := range years {
		if float64(yr.TotalRealCents) >= reqNestEggReal {
			a := yr.Age
			fiAgePtr = &a
			break
		}
	}

	// Early-retirement (<59.5) penalty bridge check
	earlyBridge := buildEarlyRetirementBridge(p, years, retireIdx)

	// Main Monte Carlo (1,000 paths, deterministic seed)
	mcSummary, mcBands := runMonteCarlo(
		snap, p, partnerEffAge, mortLines, childByYear, healthcareByYear, ssFactor,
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

	sensitivities := buildSensitivities(snap, p, baseYear, partnerEffAge, mortLines, childByYear, healthcareByYear, ssFactor, startTotal, nomPct, volPct, taxDragPct, infl, retEffTax, mcSummary)

	taxGuidance := buildTaxGuidance(
		snap, p, baseYear, irsCatchupAge, partnerCatchupAge,
		taxProfile, retireBuckets, retireSpendReal, nomPct,
		rmdStartAge, firstRMDReal, firstRMDNom, peakRMDReal,
	)

	histBacktest := runHistoricalBacktest(
		snap, p, float64(projRetireReal), retireSpendReal, ssFactor, retEffTax, healthcareByYear, childByYear,
	)
	retireDefReal := 0.0
	if retireIdx >= 0 && retireIdx < len(years) && years[retireIdx].Deflator > 0 {
		retireDefReal = float64(years[retireIdx].TaxDeferredCents) / years[retireIdx].Deflator
	}
	retStatePct := p.StateTaxRatePct
	if p.RetirementStateTaxRatePct != nil {
		retStatePct = *p.RetirementStateTaxRatePct
	}
	rothOpt := buildRothOptimizer(p, snap, retireDefReal, rmdStartAge, realPct/100.0, retStatePct, hcSummary)

	return PlanResult{
		EffectiveCurrentAge:            p.CurrentAge,
		BirthYear:                      birthYear,
		FullRetirementAgeLabel:         fraLabel,
		EstimatedSSMonthlyCents:        estSSMonthly,
		PartnerEstimatedSSMonthlyCents: partnerEstSSMonthly,
		BlendedNominalReturnPct:        nomPct,
		BlendedRealReturnPct:           realPct,
		BlendedVolatilityPct:           volPct,
		TaxDragPct:                     round2(taxDragPct),
		StartingPortfolioCents:         safeInt64(startTotal),
		RequiredNestEggRealCents:       safeInt64(reqNestEggReal),
		RequiredNestEggNominalCents:    safeInt64(reqNestEggNom),
		BaseSWRTargetRealCents:         safeInt64(baseSWRTarget),
		PreSSBridgeRealCents:           safeInt64(preSSBridge),
		ProjectedAtRetireRealCents:     projRetireReal,
		ProjectedAtRetireNominalCents:  projRetireNom,
		FundedPct:                      fundedPct,
		SurplusShortfallRealCents:      surplusReal,
		CoastFINumberRealCents:         safeInt64(coastFI),
		CoastFIReached:                 coastReached,
		EstimatedFIAge:                 fiAgePtr,
		RetireAnnualSpendRealCents:     safeInt64(retireSpendReal),
		RetireAnnualGapRealCents:       safeInt64(postSSGap),
		Years:                          years,
		MonteCarlo:                     mcSummary,
		Sensitivities:                  sensitivities,
		TaxGuidance:                    taxGuidance,
		EarlyRetirementBridge:          earlyBridge,
		ChildrenSummary:                childSummary,
		PreMedicareHealthcare:          hcSummary,
		HistoricalBacktest:             histBacktest,
		RothOptimizer:                  rothOpt,
	}
}

type bucketMixAtRetire struct {
	taxable  float64
	deferred float64
	rothHSA  float64
}

func runDeterministic(
	p Profile,
	baseYear, partnerStartAge int,
	mortLines []activeMortgageLine,
	childByYear []int64,
	healthcareByYear []float64,
	firstBridgeIdx int,
	ssFactor float64,
	taxable, deferred, roth, hsa, taxableBasis float64,
	nomReturn, vol, taxDrag, infl, ltcgRate, retEffTax float64,
	rmdStartAge int,
) (years []ProjectionYear, firstRMDReal, firstRMDNom, peakRMDReal int64, retireBuckets bucketMixAtRetire, firstBridgeMAGIReal float64) {
	totalYears := p.LifeExpectancyAge - p.CurrentAge
	years = make([]ProjectionYear, 0, totalYears+1)

	contribGrowth := p.ContribGrowthPct / 100.0
	retireIdx := p.RetirementAge - p.CurrentAge
	if retireIdx < 0 {
		retireIdx = 0
	}
	baseChildReal := 0.0
	if len(childByYear) > 0 {
		baseChildReal = float64(childByYear[0])
	}

	for t := 0; t <= totalYears; t++ {
		age := p.CurrentAge + t
		partnerAge := partnerStartAge + t
		calYear := baseYear + t
		deflator := math.Pow(1.0+infl, float64(t))
		retired := age >= p.RetirementAge

		yrNom, _ := yearReturnAndVol(p, age, nomReturn, vol)
		taxableNetReturn := yrNom - taxDrag
		if taxableNetReturn < -0.50 {
			taxableNetReturn = -0.50
		}

		var annualContrib, targetSpend, hcNom, childNom, mortActiveNom, milestoneNetNom float64
		var ssInc, partnerSSInc, otherInc, rmdNom, withdrawalNom, estTaxNom, shortfallNom float64

		curChildReal := 0.0
		if t < len(childByYear) {
			curChildReal = float64(childByYear[t])
		}
		_, mortActive, mortFreed := mortgageCashFlowsAtYear(mortLines, t)

		if t > 0 {
			taxable = math.Max(0, taxable*(1.0+taxableNetReturn))
			deferred = math.Max(0, deferred*(1.0+yrNom))
			roth = math.Max(0, roth*(1.0+yrNom))
			hsa = math.Max(0, hsa*(1.0+yrNom))

			milestoneNetNom = milestoneNetRealAtAge(p, age) * deflator
			if milestoneNetNom > 0 {
				taxable += milestoneNetNom
				taxableBasis += milestoneNetNom
			}

			if !retired {
				gFactor := math.Pow(1.0+contribGrowth, float64(t-1))
				preTaxC := float64(p.AnnualPreTaxContribCents+p.AnnualEmployerMatchCents) * gFactor
				rothC := float64(p.AnnualRothContribCents) * gFactor
				hsaC := float64(p.AnnualHSAContribCents) * gFactor
				taxC := float64(p.AnnualTaxableContribCents) * gFactor

				// Working-year mortgage payoff frees fixed P&I+PMI into taxable savings
				if p.DropMortgageAtPayoff && p.RedirectPaidOffMortgageToSavings && mortFreed > 0 {
					taxC += mortFreed
				}
				mortActiveNom = mortActive

				// Zero double-counting: adjust working-year savings only by delta from t=0 child cost
				if p.AdjustSavingsForChildChanges && len(childByYear) > 0 {
					childDeltaNom := (curChildReal - baseChildReal) * deflator
					childNom = curChildReal * deflator
					taxC -= childDeltaNom
				}

				// Negative milestone expense during working years comes out of taxable contributions/balance
				if milestoneNetNom < 0 {
					taxC += milestoneNetNom
				}

				deferred += preTaxC
				roth += rothC
				hsa += hsaC
				if taxC >= 0 {
					taxable += taxC
					taxableBasis += taxC
				} else {
					draw := -taxC
					if draw <= taxable {
						ratio := 0.0
						if taxable > 0 {
							ratio = math.Max(0, (taxable-draw)/taxable)
						}
						taxable -= draw
						taxableBasis *= ratio
					} else {
						shortfallNom = draw - taxable
						taxable = 0
						taxableBasis = 0
					}
				}
				annualContrib = preTaxC + rothC + hsaC + taxC
			} else {
				// Retirement base spend + mortgage payoff handling
				baseSpend := float64(p.AnnualRetirementSpendCents)
				if p.DropMortgageAtPayoff && len(mortLines) > 0 {
					totalStartMort, activeMort, _ := mortgageCashFlowsAtYear(mortLines, t)
					if totalStartMort < baseSpend {
						targetSpend = (baseSpend-totalStartMort)*deflator + activeMort
					} else {
						targetSpend = math.Max(0, baseSpend*deflator-(totalStartMort-activeMort))
					}
					mortActiveNom = activeMort
				} else {
					targetSpend = baseSpend * deflator
					mortActiveNom = mortActive
				}

				// Pre-Medicare healthcare bridge (<65)
				if t < len(healthcareByYear) {
					hcNom = healthcareByYear[t] * deflator
				}
				targetSpend += hcNom

				// Children / college expenses continuing into retirement
				if curChildReal > 0 {
					childNom = curChildReal * deflator
					targetSpend += childNom
				}

				// One-time negative milestone expense in retirement
				if milestoneNetNom < 0 {
					targetSpend += -milestoneNetNom
				}

				// Guaranteed income (with optional SS haircut)
				if age >= p.SocialSecurityStartAge {
					ssInc = float64(p.SocialSecurityMonthlyCents*12) * ssFactor * deflator
				}
				if p.HasPartner && partnerAge >= p.PartnerSocialSecurityStartAge {
					partnerSSInc = float64(p.PartnerSocialSecurityMonthlyCents*12) * ssFactor * deflator
				}
				otherInc = float64(p.OtherRetirementIncomeMonthlyCents*12) * deflator

				need := math.Max(0, targetSpend-ssInc-partnerSSInc-otherInc)

				// Required Minimum Distribution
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

				// Drawdown order: Taxable -> Tax-Deferred -> HSA -> Roth
				var taxableGainDraw, deferredDraw float64
				if need > 0 && taxable > 0 {
					gainRatio := 0.0
					if taxable > taxableBasis {
						gainRatio = clampFloat((taxable-taxableBasis)/taxable, 0, 1)
					}
					effCapRate := gainRatio * ltcgRate
					grossNeeded := need / math.Max(0.5, 1.0-effCapRate)
					take := math.Min(taxable, grossNeeded)
					taxableGainDraw = take * gainRatio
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
					deferredDraw = take
					taxPaid := take * retEffTax
					netUsed := take - taxPaid
					deferred -= take
					withdrawalNom += take
					estTaxNom += taxPaid
					need = math.Max(0, need-netUsed)
				}
				if t == firstBridgeIdx || (firstBridgeIdx == 0 && t == 1) {
					firstBridgeMAGIReal = (otherInc + ssInc*0.85 + partnerSSInc*0.85 + taxableGainDraw + deferredDraw + rmdNom) / deflator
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
		} else {
			mortActiveNom = mortActive
			childNom = curChildReal
		}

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
			YearIndex:                  t,
			CalendarYear:               calYear,
			Age:                        age,
			Retired:                    retired,
			Deflator:                   round4(deflator),
			TaxableCents:               safeInt64(taxable),
			TaxDeferredCents:           safeInt64(deferred),
			RothCents:                  safeInt64(roth),
			HSACents:                   safeInt64(hsa),
			TotalNominalCents:          safeInt64(totalNom),
			TotalRealCents:             safeInt64(totalReal),
			ContributionCents:          safeInt64(annualContrib),
			TargetSpendCents:           safeInt64(targetSpend),
			HealthcareCents:            safeInt64(hcNom),
			ChildExpenseCents:          safeInt64(childNom),
			MilestoneNetCents:          safeInt64(milestoneNetNom),
			MortgagePaymentCents:       safeInt64(mortActiveNom),
			SocialSecurityCents:        safeInt64(ssInc),
			PartnerSocialSecurityCents: safeInt64(partnerSSInc),
			OtherIncomeCents:           safeInt64(otherInc),
			RMDCents:                   safeInt64(rmdNom),
			PortfolioWithdrawalCents:   safeInt64(withdrawalNom),
			EstimatedTaxCents:          safeInt64(estTaxNom),
			ShortfallCents:             safeInt64(shortfallNom),
		})
	}
	return
}

func buildEarlyRetirementBridge(p Profile, years []ProjectionYear, retireIdx int) *EarlyRetirementBridge {
	if p.RetirementAge >= 60 {
		return nil
	}
	bridgeYears := math.Max(0, 59.5-float64(p.RetirementAge))
	var needReal float64
	for _, yr := range years {
		if !yr.Retired || yr.Age >= 60 {
			continue
		}
		weight := 1.0
		if yr.Age == 59 {
			weight = 0.5
		}
		if yr.Deflator > 0 {
			needReal += (float64(yr.PortfolioWithdrawalCents+yr.ShortfallCents) / yr.Deflator) * weight
		}
	}
	var taxableAtRet float64
	if retireIdx >= 0 && retireIdx < len(years) && years[retireIdx].Deflator > 0 {
		taxableAtRet = float64(years[retireIdx].TaxableCents) / years[retireIdx].Deflator
	}
	covered := taxableAtRet >= needReal
	gap := int64(0)
	if !covered {
		gap = safeInt64(needReal - taxableAtRet)
	}
	guidance := []string{
		"Roth Conversion Ladder: Convert Pre-Tax → Roth each early-retirement year; converted principal becomes penalty-free after 5 tax years.",
		"Rule of 55: If you separate from service in or after the year you turn 55, withdrawals from that employer's 401(k)/403(b) avoid the 10% penalty.",
		"SEPP / Rule 72(t): Substantially Equal Periodic Payments allow penalty-free Pre-Tax withdrawals for at least 5 years or until age 59½ (whichever is longer).",
	}
	if covered {
		guidance = append([]string{"Your projected Taxable Brokerage balance covers early-retirement spending until age 59½ without needing 10%-penalty withdrawals."}, guidance...)
	}
	return &EarlyRetirementBridge{
		Applicable:                        true,
		BridgeYears:                       round1(bridgeYears),
		BridgeNeedRealCents:               safeInt64(needReal),
		ProjectedTaxableAtRetireRealCents: safeInt64(taxableAtRet),
		CoveredByTaxable:                  covered,
		GapRealCents:                      gap,
		Guidance:                          guidance,
	}
}

func runMonteCarlo(
	snap Snapshot,
	p Profile,
	partnerStartAge int,
	mortLines []activeMortgageLine,
	childByYear []int64,
	healthcareByYear []float64,
	ssFactor float64,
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

	taxableShare := 0.25
	if startTotal > 0 {
		taxable := math.Max(0, float64(snap.TaxableInvestmentCents))
		if p.IncludeCashInPortfolio && snap.CashCents > 0 {
			taxable += float64(snap.CashCents)
		}
		taxableShare = clampFloat(taxable/startTotal, 0, 1)
	}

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
	baseChildReal := 0.0
	if len(childByYear) > 0 {
		baseChildReal = float64(childByYear[0])
	}

	deflators := make([]float64, numCols)
	spends := make([]float64, numCols)
	guarIncomes := make([]float64, numCols)
	contribs := make([]float64, numCols)
	windfalls := make([]float64, numCols)
	drifts := make([]float64, numCols)
	sigmas := make([]float64, numCols)

	for t := 0; t < numCols; t++ {
		def := math.Pow(1.0+infl, float64(t))
		deflators[t] = def
		age := p.CurrentAge + t
		partnerAge := partnerStartAge + t

		yrNom, yrVol := yearReturnAndVol(p, age, nomReturn, vol)
		effRet := yrNom - taxDrag*taxableShare
		muLog := math.Log(math.Max(0.50, 1.0+effRet))
		sigmas[t] = math.Max(0, yrVol)
		drifts[t] = muLog - 0.5*sigmas[t]*sigmas[t]

		if t > 0 {
			mNet := milestoneNetRealAtAge(p, age) * def
			if mNet > 0 {
				windfalls[t] = mNet
			}
			curChildReal := 0.0
			if t < len(childByYear) {
				curChildReal = float64(childByYear[t])
			}
			if age < p.RetirementAge {
				c := baseAnnualContrib * math.Pow(1.0+contribGrowth, float64(t-1))
				if p.DropMortgageAtPayoff && p.RedirectPaidOffMortgageToSavings && len(mortLines) > 0 {
					_, _, freed := mortgageCashFlowsAtYear(mortLines, t)
					c += freed
				}
				if p.AdjustSavingsForChildChanges && len(childByYear) > 0 {
					c -= (curChildReal - baseChildReal) * def
				}
				if mNet < 0 {
					c += mNet
				}
				contribs[t] = c
			} else {
				baseSpend := float64(p.AnnualRetirementSpendCents)
				var sp float64
				if p.DropMortgageAtPayoff && len(mortLines) > 0 {
					totalStartMort, activeMort, _ := mortgageCashFlowsAtYear(mortLines, t)
					if totalStartMort < baseSpend {
						sp = (baseSpend-totalStartMort)*def + activeMort
					} else {
						sp = math.Max(0, baseSpend*def-(totalStartMort-activeMort))
					}
				} else {
					sp = baseSpend * def
				}
				if t < len(healthcareByYear) {
					sp += healthcareByYear[t] * def
				}
				sp += curChildReal * def
				if mNet < 0 {
					sp += -mNet
				}
				spends[t] = sp

				inc := float64(p.OtherRetirementIncomeMonthlyCents*12) * def
				if age >= p.SocialSecurityStartAge {
					inc += float64(p.SocialSecurityMonthlyCents*12) * ssFactor * def
				}
				if p.HasPartner && partnerAge >= p.PartnerSocialSecurityStartAge {
					inc += float64(p.PartnerSocialSecurityMonthlyCents*12) * ssFactor * def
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
			yrRet := math.Exp(drifts[t]+sigmas[t]*z) - 1.0
			if yrRet < -0.55 {
				yrRet = -0.55
			}
			bal = math.Max(0, bal*(1.0+yrRet)+windfalls[t])
			if p.CurrentAge+t < p.RetirementAge {
				bal = math.Max(0, bal+contribs[t])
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
	baseYear, partnerStartAge int,
	mortLines []activeMortgageLine,
	childByYear []int64,
	baseHealthcareByYear []float64,
	ssFactor float64,
	startTotal, nomPct, volPct, taxDragPct, infl, retEffTax float64,
	baseMC MonteCarloSummary,
) []SensitivityScenario {
	const seed uint64 = 0x517CC1B727220A95
	out := make([]SensitivityScenario, 0, 5)

	add := func(key, label, desc string, mod Profile, modNomPct float64, hcByYear []float64) {
		mc, _ := runMonteCarlo(snap, mod, partnerStartAge, mortLines, childByYear, hcByYear, ssFactor, startTotal, modNomPct/100.0, volPct/100.0, taxDragPct/100.0, infl, retEffTax, whatIfMonteCarloRuns, seed)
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

	if baseProfile.RetirementAge+2 <= 95 && baseProfile.RetirementAge+2 < baseProfile.LifeExpectancyAge {
		p2 := baseProfile
		p2.RetirementAge += 2
		hc2, _, _ := computeHealthcareSchedule(p2, snap, baseYear, partnerStartAge)
		add("retire_later", "Retire +2 Years", fmt.Sprintf("Work until age %d", p2.RetirementAge), p2, nomPct, hc2)
	}
	if baseProfile.RetirementAge-2 >= baseProfile.CurrentAge {
		p2 := baseProfile
		p2.RetirementAge -= 2
		hc2, _, _ := computeHealthcareSchedule(p2, snap, baseYear, partnerStartAge)
		add("retire_earlier", "Retire -2 Years", fmt.Sprintf("Stop working at age %d", p2.RetirementAge), p2, nomPct, hc2)
	}

	pSave := baseProfile
	pSave.AnnualTaxableContribCents += 600_000
	add("save_more", "Save +$500/mo", "Add $6,000/yr invested", pSave, nomPct, baseHealthcareByYear)

	add("lower_returns", "Return -1.0%", fmt.Sprintf("%.2f%% nominal vs %.2f%%", nomPct-1.0, nomPct), baseProfile, nomPct-1.0, baseHealthcareByYear)

	if baseProfile.SocialSecurityMonthlyCents > 0 {
		pSS := baseProfile
		_, birthYr, _ := resolvePrimaryAges(baseProfile, time.Now().UTC())
		if baseProfile.SocialSecurityStartAge < 70 {
			oldMult := ssClaimFactor(baseProfile.SocialSecurityStartAge, birthYr)
			newMult := ssClaimFactor(70, birthYr)
			pSS.SocialSecurityStartAge = 70
			pSS.SocialSecurityMonthlyCents = safeInt64(float64(baseProfile.SocialSecurityMonthlyCents) * (newMult / oldMult))
			add("delay_ss", "Delay SS to 70", "+8%/yr delayed credit vs FRA", pSS, nomPct, baseHealthcareByYear)
		} else {
			oldMult := ssClaimFactor(70, birthYr)
			newMult := ssClaimFactor(62, birthYr)
			pSS.SocialSecurityStartAge = 62
			pSS.SocialSecurityMonthlyCents = safeInt64(float64(baseProfile.SocialSecurityMonthlyCents) * (newMult / oldMult))
			add("delay_ss", "Claim SS at 62", "Early benefit reduction vs FRA", pSS, nomPct, baseHealthcareByYear)
		}
	}

	return out
}
