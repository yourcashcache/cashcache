package retirement

import (
	"math"
	"testing"
)

func TestBlendedReturnAndVolatility(t *testing.T) {
	// Empty holdings -> falls back to balanced default 70/15/15
	snap := Snapshot{}
	p := DefaultProfile(snap)
	nom, real, vol := ComputeBlendedPortfolio(&snap, p)
	if !snap.UsingDefaultAllocation {
		t.Fatalf("expected UsingDefaultAllocation=true when holdings empty")
	}
	wantNom := round2(0.70*p.USEquityReturnPct + 0.15*p.IntlEquityReturnPct + 0.15*p.FixedIncomeReturnPct)
	if math.Abs(nom-wantNom) > 0.02 {
		t.Fatalf("unexpected default blended nominal return: got %.2f, want %.2f", nom, wantNom)
	}
	if real >= nom {
		t.Fatalf("expected real return (%.2f) < nominal return (%.2f)", real, nom)
	}
	if vol <= 8 || vol >= 18 {
		t.Fatalf("unexpected default blended volatility: %.2f", vol)
	}

	// All-cash portfolio -> low return and 1% volatility
	cashSnap := Snapshot{
		AssetClasses: []AssetClassShare{
			{Key: "cash", ValueCents: 10_000_000},
		},
	}
	nomC, _, volC := ComputeBlendedPortfolio(&cashSnap, p)
	if cashSnap.UsingDefaultAllocation {
		t.Fatalf("expected UsingDefaultAllocation=false when classified holdings present")
	}
	if math.Abs(nomC-p.CashReturnPct) > 0.01 {
		t.Fatalf("expected cash return %.2f, got %.2f", p.CashReturnPct, nomC)
	}
	if math.Abs(volC-1.0) > 0.05 {
		t.Fatalf("expected cash vol ~1.0, got %.2f", volC)
	}
}

func TestEvaluateDeterminismAndPercentiles(t *testing.T) {
	snap := Snapshot{
		TaxableInvestmentCents: 200_000_00,
		TaxDeferredCents:       400_000_00,
		RothCents:              100_000_00,
		HSACents:               25_000_00,
		AssetClasses: []AssetClassShare{
			{Key: "us_equity", ValueCents: 500_000_00},
			{Key: "intl_equity", ValueCents: 125_000_00},
			{Key: "fixed_income", ValueCents: 100_000_00},
		},
		AnnualizedIncomeCents:  180_000_00,
		AnnualizedExpenseCents: 75_000_00,
		AnnualizedSavingsCents: 45_000_00,
		Has401kAccount:         true,
		HasRothIRAAccount:      true,
		HasHSAAccount:          true,
		MortgageMonthlyPICents: 220_000,
		MortgagePayoffYears:    15,
	}
	p := DefaultProfile(snap)
	p.CurrentAge = 40
	p.RetirementAge = 60
	p.LifeExpectancyAge = 92

	res1 := Evaluate(snap, p)
	res2 := Evaluate(snap, p)

	if res1.MonteCarlo.SuccessRatePct != res2.MonteCarlo.SuccessRatePct {
		t.Fatalf("expected deterministic Monte Carlo success rate: %.1f vs %.1f", res1.MonteCarlo.SuccessRatePct, res2.MonteCarlo.SuccessRatePct)
	}
	if len(res1.Years) != 53 {
		t.Fatalf("expected 53 projection years (40..92), got %d", len(res1.Years))
	}
	for _, yr := range res1.Years {
		if !(yr.MC10Cents <= yr.MC25Cents && yr.MC25Cents <= yr.MC50Cents && yr.MC50Cents <= yr.MC75Cents && yr.MC75Cents <= yr.MC90Cents) {
			t.Fatalf("percentile ordering violated at age %d: %d %d %d %d %d",
				yr.Age, yr.MC10Cents, yr.MC25Cents, yr.MC50Cents, yr.MC75Cents, yr.MC90Cents)
		}
		if yr.Deflator < 1.0 {
			t.Fatalf("invalid deflator %.4f at age %d", yr.Deflator, yr.Age)
		}
		expectedReal := safeInt64(float64(yr.TotalNominalCents) / yr.Deflator)
		diff := math.Abs(float64(yr.TotalRealCents - expectedReal))
		tol := math.Max(2, float64(expectedReal)*0.0005)
		if diff > tol {
			t.Fatalf("real/nominal mismatch at age %d: got %d, want %d", yr.Age, yr.TotalRealCents, expectedReal)
		}
	}

	// Mortgage payoff drops nominal retirement spend after year 15
	if res1.Years[20].TargetSpendCents >= safeInt64(float64(p.AnnualRetirementSpendCents)*res1.Years[20].Deflator) {
		t.Fatalf("expected mortgage payoff to reduce retirement spend at age %d", res1.Years[20].Age)
	}

	// Higher savings must produce >= success rate
	pHigher := p
	pHigher.AnnualTaxableContribCents += 30_000_00
	resHigher := Evaluate(snap, pHigher)
	if resHigher.MonteCarlo.SuccessRatePct < res1.MonteCarlo.SuccessRatePct {
		t.Fatalf("expected higher savings to not reduce success rate: %.1f < %.1f", resHigher.MonteCarlo.SuccessRatePct, res1.MonteCarlo.SuccessRatePct)
	}
}

func TestAlreadyRetiredEdgeCase(t *testing.T) {
	snap := Snapshot{
		TaxableInvestmentCents: 500_000_00,
		TaxDeferredCents:       1_000_000_00,
		RothCents:              200_000_00,
	}
	p := DefaultProfile(snap)
	p.CurrentAge = 68
	p.RetirementAge = 68
	p.LifeExpectancyAge = 92
	p.AnnualRetirementSpendCents = 70_000_00
	p.SocialSecurityMonthlyCents = 250_000
	p.SocialSecurityStartAge = 67

	if msg := ValidateProfile(p); msg != "" {
		t.Fatalf("expected valid already-retired profile, got: %s", msg)
	}
	res := Evaluate(snap, p)
	if len(res.Years) != 25 {
		t.Fatalf("expected 25 years (68..92), got %d", len(res.Years))
	}
	if res.TaxGuidance.Withdrawal.RMDStartAge != 73 {
		t.Fatalf("expected RMD start age 73 for age 68 (born pre-1960), got %d", res.TaxGuidance.Withdrawal.RMDStartAge)
	}
	if res.TaxGuidance.Withdrawal.ProjectedFirstRMDRealCents <= 0 {
		t.Fatalf("expected positive first RMD for $1M pre-tax balance")
	}
}

func TestTaxGuidance2026LimitsAndProRata(t *testing.T) {
	snap := Snapshot{
		TraditionalIRACents:          120_000_00,
		TaxableFixedIncomeCents:      50_000_00,
		TaxableCashSweepCents:        40_000_00,
		TaxableIntlEquityCents:       30_000_00,
		TaxableUnrealizedLossCents:   5_000_00,
		TaxLossCandidateCount:        2,
		RothEquityCents:              80_000_00,
	}

	// Age 61 super catch-up + high income triggering Backdoor Roth & Pro-Rata warning
	p := DefaultProfile(snap)
	p.CurrentAge = 61
	p.RetirementAge = 65
	p.FilingStatus = "single"
	p.AnnualGrossIncomeCents = 220_000_00
	p.HSAEligible = true
	p.HasMegaBackdoor = true
	p.StateTaxRatePct = 6.0

	res := Evaluate(snap, p)
	tg := res.TaxGuidance
	if tg.ProRataWarning == "" {
		t.Fatalf("expected Pro-Rata Rule warning when high income + Traditional IRA balance > 0")
	}
	var found401k, foundHSA bool
	for _, s := range tg.ContributionWaterfall {
		if s.Key == "max_401k" {
			found401k = true
			if s.AnnualLimitCents != 35_750_00 { // 24,500 + 11,250 super catch-up
				t.Fatalf("expected 2026 super catch-up limit $35,750, got %d", s.AnnualLimitCents)
			}
		}
		if s.Key == "hsa" {
			foundHSA = true
			if s.AnnualLimitCents != 5_400_00 { // 4,400 + 1,000 age 55+
				t.Fatalf("expected 2026 HSA self+55+ limit $5,400, got %d", s.AnnualLimitCents)
			}
		}
	}
	if !found401k || !foundHSA {
		t.Fatalf("missing expected waterfall steps")
	}
	if tg.AssetLocation.EstimatedAnnualTaxDragCents <= 0 {
		t.Fatalf("expected positive annual tax drag from taxable bonds & cash sweep")
	}
	if tg.AssetLocation.EstimatedOptimizableSavingsCents <= 0 {
		t.Fatalf("expected positive optimizable tax savings")
	}
}

func TestValidateProfileRejectsInvalid(t *testing.T) {
	base := DefaultProfile(Snapshot{})
	badAge := base
	badAge.CurrentAge = 15
	if ValidateProfile(badAge) == "" {
		t.Fatalf("expected validation error for current_age=15")
	}
	badStatus := base
	badStatus.FilingStatus = "invalid"
	if ValidateProfile(badStatus) == "" {
		t.Fatalf("expected validation error for invalid filing_status")
	}
	badInfl := base
	badInfl.InflationPct = 99
	if ValidateProfile(badInfl) == "" {
		t.Fatalf("expected validation error for inflation_pct=99")
	}
	badDOB := base
	badDOB.BirthDate = "not-a-date"
	if ValidateProfile(badDOB) == "" {
		t.Fatalf("expected validation error for invalid birth_date")
	}
	badChild := base
	badChild.Children = []ChildProfile{{ID: "c1", Name: "Kid", BirthDate: "bad"}}
	if ValidateProfile(badChild) == "" {
		t.Fatalf("expected validation error for invalid child birth_date")
	}
}

func TestBirthdayFRARMDCatchupsAndSSEstimator(t *testing.T) {
	if y, m, lbl := ssaFullRetirementAge(1958); y != 66 || m != 8 || lbl != "66y 8m" {
		t.Fatalf("unexpected FRA for 1958: %d %d %s", y, m, lbl)
	}
	if y, _, lbl := ssaFullRetirementAge(1965); y != 67 || lbl != "67" {
		t.Fatalf("unexpected FRA for 1965: %d %s", y, lbl)
	}
	if got := rmdStartAgeForBirthYear(1958); got != 73 {
		t.Fatalf("expected RMD age 73 for 1958, got %d", got)
	}
	if got := rmdStartAgeForBirthYear(1962); got != 75 {
		t.Fatalf("expected RMD age 75 for 1962, got %d", got)
	}
	est67 := EstimateSocialSecurityMonthlyCents(120_000_00, 67, 1985)
	est70 := EstimateSocialSecurityMonthlyCents(120_000_00, 70, 1985)
	if est67 <= 100_000 || est70 <= est67 {
		t.Fatalf("unexpected SS estimates: 67=%d 70=%d", est67, est70)
	}

	// Birth date in Dec 1976 turns 50 in calendar year 2026 => eligible for 50+ catch-up even before birthday
	snap := Snapshot{}
	p := DefaultProfile(snap)
	p.BirthDate = "1976-12-31"
	p.TaxYear = 2026
	p.RetirementAge = 65
	res := Evaluate(snap, p)
	if res.BirthYear != 1976 || res.FullRetirementAgeLabel != "67" {
		t.Fatalf("unexpected birthday metadata: year=%d fra=%s", res.BirthYear, res.FullRetirementAgeLabel)
	}
	var found50 bool
	for _, s := range res.TaxGuidance.ContributionWaterfall {
		if s.Key == "max_401k" && s.AnnualLimitCents == 32_500_00 {
			found50 = true
		}
	}
	if !found50 {
		t.Fatalf("expected calendar-year age 50+ 401k limit ($32,500) for DOB 1976-12-31 in 2026")
	}
}

func TestPartnerChildrenHealthcareMilestonesGlidePathAndMortgages(t *testing.T) {
	snap := Snapshot{
		TaxableInvestmentCents: 150_000_00,
		TaxDeferredCents:       350_000_00,
		RothCents:              80_000_00,
		Mortgages: []MortgageSummary{
			{
				AccountID:            "m1",
				Name:                 "Primary Mortgage",
				BalanceCents:         300_000_00,
				FullBalanceCents:     300_000_00,
				OwnershipPct:         100,
				InterestRatePct:      3.25,
				MonthlyPICents:       200_000,
				EffectivePayoffYears: 10,
				HasSavedTerms:        true,
			},
			{
				AccountID:            "m2",
				Name:                 "Cabin Mortgage",
				BalanceCents:         100_000_00,
				FullBalanceCents:     100_000_00,
				OwnershipPct:         100,
				InterestRatePct:      7.25,
				MonthlyPICents:       70_000,
				EffectivePayoffYears: 15,
				HasSavedTerms:        true,
			},
		},
	}

	p := DefaultProfile(snap)
	p.BirthDate = "1986-05-15"
	p.RetirementAge = 55 // triggers early-retirement <59.5 bridge
	p.LifeExpectancyAge = 90
	p.FilingStatus = "mfj"
	p.HasPartner = true
	p.PartnerBirthDate = "1987-03-10"
	p.PartnerWorking = true
	p.PartnerRetirementAge = 55
	p.PartnerSocialSecurityMonthlyCents = 150_000
	p.PartnerSocialSecurityStartAge = 67
	p.SocialSecurityMonthlyCents = 250_000
	p.SocialSecurityStartAge = 67
	p.SocialSecurityHaircutPct = 25
	zeroState := 0.0
	p.RetirementStateTaxRatePct = &zeroState
	p.PreMedicareHealthcareMonthlyCents = 120_000 // $1,200/mo
	p.AnnualGrossIncomeCents = 260_000_00
	p.AnnualRetirementSpendCents = 90_000_00
	p.AnnualTaxableContribCents = 20_000_00
	p.EnableGlidePath = true
	p.GlideStartYearsBefore = 10
	p.RetirementTargetReturnPct = 5.5
	p.RetirementTargetVolPct = 8.0
	p.Milestones = []MilestoneEvent{
		{ID: "w1", Label: "Inheritance", Age: 58, AmountCents: 100_000_00},
		{ID: "e1", Label: "Roof", Age: 62, AmountCents: -25_000_00},
	}
	p.Children = []ChildProfile{
		{ID: "k1", Name: "Alice", BirthDate: "2020-06-01", IncludeCollege: true},
		{ID: "k2", Name: "Bob", BirthDate: "2024-02-01", IncludeCollege: true},
	}

	if msg := ValidateProfile(p); msg != "" {
		t.Fatalf("expected valid full household profile, got: %s", msg)
	}
	res := Evaluate(snap, p)

	if !res.TaxGuidance.PartnerIncluded {
		t.Fatalf("expected PartnerIncluded=true")
	}
	if res.TaxGuidance.ChildTaxCreditCents != 440_000 { // 2 kids * $2,200
		t.Fatalf("expected CTC $4,400, got %d", res.TaxGuidance.ChildTaxCreditCents)
	}
	if res.ChildrenSummary == nil || res.ChildrenSummary.ChildCount != 2 || res.ChildrenSummary.TotalRemainingCollegeRealCents <= 0 {
		t.Fatalf("unexpected ChildrenSummary: %+v", res.ChildrenSummary)
	}
	if res.EarlyRetirementBridge == nil || !res.EarlyRetirementBridge.Applicable || res.EarlyRetirementBridge.BridgeYears <= 0 {
		t.Fatalf("expected early retirement bridge check for retire age 55, got %+v", res.EarlyRetirementBridge)
	}

	// Doubled 401k limit for 2 working MFJ earners
	for _, s := range res.TaxGuidance.ContributionWaterfall {
		if s.Key == "max_401k" && s.AnnualLimitCents != 49_000_00 {
			t.Fatalf("expected doubled 401k limit $49,000, got %d", s.AnnualLimitCents)
		}
	}

	// Pre-Medicare healthcare active at age 60, drops to 0 when both >= 65
	var foundHC60, foundHC67, foundMortLow, foundMortHigh, found529 bool
	for _, yr := range res.Years {
		if yr.Age == 60 && yr.HealthcareCents > 0 {
			foundHC60 = true
		}
		if yr.Age == 67 && yr.HealthcareCents == 0 {
			foundHC67 = true
		}
		if yr.Age == 68 && yr.SocialSecurityCents > 0 {
			// Verify 25% haircut applied (allow tiny rounding tolerance from 4-decimal deflator)
			wantSS := float64(p.SocialSecurityMonthlyCents*12) * 0.75 * yr.Deflator
			if math.Abs(float64(yr.SocialSecurityCents)-wantSS) > math.Max(5, wantSS*0.0005) {
				t.Fatalf("SS haircut mismatch at age 68: got %d want %.0f", yr.SocialSecurityCents, wantSS)
			}
		}
	}
	if !foundHC60 || !foundHC67 {
		t.Fatalf("expected healthcare bridge active at 60 (%v) and 0 at 67 (%v)", foundHC60, foundHC67)
	}
	for _, it := range res.TaxGuidance.AssetLocation.Items {
		if it.Category == "Education Planning" {
			found529 = true
		}
		if it.Category == "Mortgage Strategy" && it.Severity == "positive" {
			foundMortLow = true
		}
		if it.Category == "Mortgage Strategy" && it.Severity == "medium" {
			foundMortHigh = true
		}
	}
	if !found529 || !foundMortLow || !foundMortHigh {
		t.Fatalf("expected 529 (%v), low-APR mortgage (%v), and high-APR mortgage (%v) insights", found529, foundMortLow, foundMortHigh)
	}
}

func TestZeroTaxableCostBasisNotTreatedAsDefault(t *testing.T) {
	baseSnap := Snapshot{
		TaxableInvestmentCents: 1_000_000_00,
		InvestableTotalCents:   1_000_000_00,
	}
	p := DefaultProfile(baseSnap)
	p.CurrentAge = 65
	p.RetirementAge = 65
	p.LifeExpectancyAge = 70
	p.FilingStatus = "single"
	p.AnnualGrossIncomeCents = 100_000_00
	p.AnnualRetirementSpendCents = 100_000_00
	p.SocialSecurityMonthlyCents = 0
	p.IncludeCashInPortfolio = false
	p.AnnualTaxableContribCents = 0
	p.AnnualPreTaxContribCents = 0
	p.AnnualRothContribCents = 0
	p.AnnualHSAContribCents = 0
	p.StateTaxRatePct = 5.0

	snapDefault := baseSnap
	snapDefault.TaxableTrackedMVCents = 0
	snapDefault.TaxableCostBasisCents = 0

	snapZero := baseSnap
	snapZero.TaxableTrackedMVCents = 1_000_000_00
	snapZero.TaxableCostBasisCents = 0

	resDefault := Evaluate(snapDefault, p)
	resZero := Evaluate(snapZero, p)
	if len(resDefault.Years) < 2 || len(resZero.Years) < 2 {
		t.Fatalf("expected at least 2 projection years")
	}
	if resZero.Years[1].EstimatedTaxCents <= resDefault.Years[1].EstimatedTaxCents {
		t.Fatalf("expected 0%% tracked taxable basis to incur higher tax than 70%% default fallback: zero=%d default=%d",
			resZero.Years[1].EstimatedTaxCents, resDefault.Years[1].EstimatedTaxCents)
	}
}

func TestPreMedicareACAAutoAndManualSummary(t *testing.T) {
	snap := Snapshot{
		TaxableInvestmentCents: 200_000_00,
		TaxDeferredCents:       900_000_00,
		HSACents:               50_000_00,
		StateCode:              "NC",
		StateName:              "North Carolina",
	}

	// 1. Auto mode: age-indexed rising cost 55 -> 64, drops to 0 at 65, partner employer bridge skips 55-57
	p := DefaultProfile(snap)
	p.CurrentAge = 50
	p.RetirementAge = 55
	p.LifeExpectancyAge = 80
	p.FilingStatus = "mfj"
	p.HasPartner = true
	p.PartnerCurrentAge = 50
	p.PartnerWorking = true
	p.PartnerRetirementAge = 58
	p.PreMedicareHealthcareMode = "auto"
	p.PreMedicareMetalTier = "silver"
	p.PreMedicareExcessInflationPct = 1.5
	p.PreMedicareEmployerCoverageUntilPartnerRetires = true
	p.AnnualRetirementSpendCents = 110_000_00

	if msg := ValidateProfile(p); msg != "" {
		t.Fatalf("expected valid auto healthcare profile, got: %s", msg)
	}
	res := Evaluate(snap, p)
	hc := res.PreMedicareHealthcare
	if hc == nil || !hc.Applicable || hc.Mode != "auto" || hc.Source != "state_2026" {
		t.Fatalf("unexpected auto healthcare summary: %+v", hc)
	}
	if hc.FirstYearAge != 58 {
		t.Fatalf("expected employer coverage to defer bridge until age 58, got %d", hc.FirstYearAge)
	}
	if hc.BridgeYears != 7 { // ages 58..64
		t.Fatalf("expected 7 bridge years (58..64), got %d", hc.BridgeYears)
	}
	if hc.PeakMonthlyRealCents <= hc.FirstYearTotalMonthlyRealCents {
		t.Fatalf("expected peak monthly (%d) > start monthly (%d) due to age curve + excess inflation", hc.PeakMonthlyRealCents, hc.FirstYearTotalMonthlyRealCents)
	}

	var hcReal57, hcReal58, hcReal64, hcReal65 float64
	for _, yr := range res.Years {
		switch yr.Age {
		case 57:
			hcReal57 = float64(yr.HealthcareCents) / yr.Deflator
		case 58:
			hcReal58 = float64(yr.HealthcareCents) / yr.Deflator
		case 64:
			hcReal64 = float64(yr.HealthcareCents) / yr.Deflator
		case 65:
			hcReal65 = float64(yr.HealthcareCents) / yr.Deflator
		}
	}
	if hcReal57 != 0 || hcReal58 <= 0 || hcReal64 <= hcReal58 || hcReal65 != 0 {
		t.Fatalf("unexpected healthcare curve: age57=%.0f age58=%.0f age64=%.0f age65=%.0f", hcReal57, hcReal58, hcReal64, hcReal65)
	}

	// 2. Manual mode keeps flat manual cost in simulation while still providing market summary & FPL cliff info
	pm := p
	pm.PreMedicareHealthcareMode = "manual"
	pm.PreMedicareEmployerCoverageUntilPartnerRetires = false
	pm.PreMedicareHealthcareMonthlyCents = 100_000 // $1,000/mo
	resM := Evaluate(snap, pm)
	if resM.PreMedicareHealthcare == nil || !resM.PreMedicareHealthcare.Applicable || resM.PreMedicareHealthcare.Mode != "manual" {
		t.Fatalf("expected manual healthcare summary to remain applicable: %+v", resM.PreMedicareHealthcare)
	}
	if resM.PreMedicareHealthcare.FPL400ThresholdRealCents <= 0 {
		t.Fatalf("expected FPL 400%% threshold populated: %+v", resM.PreMedicareHealthcare)
	}
	for _, yr := range resM.Years {
		if yr.Age == 56 {
			gotReal := float64(yr.HealthcareCents) / yr.Deflator
			if math.Abs(gotReal-1_200_000) > 100 {
				t.Fatalf("expected manual flat $12,000/yr real at age 56, got %.0f", gotReal)
			}
		}
	}

	// 3. Invalid ZIP code fails validation
	badZip := p
	badZip.PreMedicareZipCode = "2736"
	if ValidateProfile(badZip) == "" {
		t.Fatal("expected validation error for 4-digit ZIP")
	}
}
