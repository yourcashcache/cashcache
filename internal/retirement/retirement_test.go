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
}
