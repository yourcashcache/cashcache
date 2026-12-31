package retirement

import (
	"fmt"
	"math"
	"strings"
	"time"

	"cashcache/internal/healthcare"
)

func boolPtr(v bool) *bool { return &v }

const (
	defaultTaxYear        = 2026
	maxAnnualDollarsCents = int64(100_000_000_00) // $100M/yr safety cap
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

	hasSavedMort := (snap.MortgageMonthlyPICents > 0 && snap.MortgagePayoffYears > 0)
	if !hasSavedMort {
		for _, m := range snap.Mortgages {
			if m.HasSavedTerms && m.MonthlyPICents > 0 && m.EffectivePayoffYears > 0 {
				hasSavedMort = true
				break
			}
		}
	}

	return Profile{
		CurrentAge:                        35,
		RetirementAge:                     60,
		LifeExpectancyAge:                 92,
		PartnerCurrentAge:                 35,
		PartnerRetirementAge:              60,
		PartnerWorking:                    true,
		PartnerSocialSecurityStartAge:     67,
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
		PreMedicareHealthcareMonthlyCents: 0,
		PreMedicareHealthcareMode:         "manual",
		PreMedicareMetalTier:              "silver",
		PreMedicareIncludeOOP:             boolPtr(true),
		PreMedicareExcessInflationPct:     1.5,
		DropMortgageAtPayoff:              hasSavedMort,
		RedirectPaidOffMortgageToSavings:  true,
		SafeWithdrawalRatePct:             4.0,
		SocialSecurityMonthlyCents:        220_000, // $2,200/mo today's dollars
		SocialSecurityStartAge:            67,
		SocialSecurityHaircutPct:          0,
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
		EnableGlidePath:                   false,
		GlideStartYearsBefore:             10,
		RetirementTargetReturnPct:         6.5,
		RetirementTargetVolPct:            9.5,
		AdjustSavingsForChildChanges:      true,
		DisplayDollars:                    "real",
	}
}

// -------------------- Birthday, FRA, RMD & SS Estimator Helpers --------------------

func parseBirthDate(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if len(s) != 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func exactAge(dob, now time.Time) int {
	age := now.Year() - dob.Year()
	if now.Month() < dob.Month() || (now.Month() == dob.Month() && now.Day() < dob.Day()) {
		age--
	}
	return age
}

func calendarYearAge(dob time.Time, calYear int) int {
	return calYear - dob.Year()
}

func resolvePrimaryAges(p Profile, now time.Time) (effAge, birthYear, irsCatchupAge int) {
	if dob, ok := parseBirthDate(p.BirthDate); ok {
		effAge = exactAge(dob, now)
		if effAge < 18 {
			effAge = 18
		}
		if effAge > 90 {
			effAge = 90
		}
		birthYear = dob.Year()
		taxYr := p.TaxYear
		if taxYr <= 0 {
			taxYr = now.Year()
		}
		irsCatchupAge = calendarYearAge(dob, taxYr)
		return effAge, birthYear, irsCatchupAge
	}
	effAge = p.CurrentAge
	if effAge < 18 {
		effAge = 35
	}
	return effAge, now.Year() - effAge, effAge
}

func resolvePartnerAges(p Profile, now time.Time) (effAge, birthYear, irsCatchupAge int) {
	if dob, ok := parseBirthDate(p.PartnerBirthDate); ok {
		effAge = exactAge(dob, now)
		if effAge < 18 {
			effAge = 18
		}
		if effAge > 95 {
			effAge = 95
		}
		birthYear = dob.Year()
		taxYr := p.TaxYear
		if taxYr <= 0 {
			taxYr = now.Year()
		}
		irsCatchupAge = calendarYearAge(dob, taxYr)
		return effAge, birthYear, irsCatchupAge
	}
	effAge = p.PartnerCurrentAge
	if effAge <= 0 {
		effAge = p.CurrentAge
	}
	return effAge, now.Year() - effAge, effAge
}

func rmdStartAgeForBirthYear(birthYear int) int {
	switch {
	case birthYear <= 1950:
		return 72
	case birthYear <= 1959:
		return 73
	default:
		return 75
	}
}

func ssaFullRetirementAge(birthYear int) (years, months int, label string) {
	switch {
	case birthYear <= 1954:
		return 66, 0, "66"
	case birthYear == 1955:
		return 66, 2, "66y 2m"
	case birthYear == 1956:
		return 66, 4, "66y 4m"
	case birthYear == 1957:
		return 66, 6, "66y 6m"
	case birthYear == 1958:
		return 66, 8, "66y 8m"
	case birthYear == 1959:
		return 66, 10, "66y 10m"
	default:
		return 67, 0, "67"
	}
}

// ssClaimFactor computes the exact SSA early-reduction / delayed-credit multiplier
// relative to the birth-year Full Retirement Age.
func ssClaimFactor(claimAge, birthYear int) float64 {
	if claimAge < 62 {
		claimAge = 62
	}
	if claimAge > 70 {
		claimAge = 70
	}
	fraY, fraM, _ := ssaFullRetirementAge(birthYear)
	fraMonths := fraY*12 + fraM
	diff := claimAge*12 - fraMonths
	if diff == 0 {
		return 1.0
	}
	if diff > 0 {
		// Delayed retirement credits: 8%/yr (2/3% per month) up to age 70
		return 1.0 + float64(diff)*(0.08/12.0)
	}
	early := -diff
	// First 36 months early: 5/9 of 1% per month; beyond 36: 5/12 of 1% per month
	if early <= 36 {
		return math.Max(0.5, 1.0-float64(early)*(5.0/900.0))
	}
	return math.Max(0.5, 1.0-36.0*(5.0/900.0)-float64(early-36)*(5.0/1200.0))
}

// EstimateSocialSecurityMonthlyCents approximates a monthly SSA benefit in today's dollars
// using 2026 taxable wage cap ($184,500) and 2026 PIA bend points ($1,286 / $7,749).
func EstimateSocialSecurityMonthlyCents(annualGrossIncomeCents int64, claimAge, birthYear int) int64 {
	if annualGrossIncomeCents <= 0 {
		return 0
	}
	annual := math.Min(float64(annualGrossIncomeCents)/100.0, 184500.0)
	aime := annual / 12.0
	var pia float64
	if aime <= 1286 {
		pia = 0.90 * aime
	} else if aime <= 7749 {
		pia = 0.90*1286 + 0.32*(aime-1286)
	} else {
		pia = 0.90*1286 + 0.32*(7749-1286) + 0.15*(aime-7749)
	}
	est := pia * ssClaimFactor(claimAge, birthYear)
	return safeInt64(math.Round(est) * 100.0)
}

// -------------------- Validation --------------------

// ValidateProfile checks bounds and finite numbers on user-provided retirement assumptions.
func ValidateProfile(p Profile) string {
	now := time.Now().UTC()
	curAge := p.CurrentAge
	if strings.TrimSpace(p.BirthDate) != "" {
		dob, ok := parseBirthDate(p.BirthDate)
		if !ok {
			return "birth_date must be a valid YYYY-MM-DD date"
		}
		curAge = exactAge(dob, now)
		if curAge < 18 || curAge > 90 {
			return "birth_date must result in an age between 18 and 90"
		}
	} else if curAge < 18 || curAge > 90 {
		return "current_age must be between 18 and 90"
	}

	if p.RetirementAge < curAge || p.RetirementAge > 95 {
		return "retirement_age must be between current age and 95"
	}
	if p.LifeExpectancyAge <= p.RetirementAge || p.LifeExpectancyAge > 110 {
		return "life_expectancy_age must be greater than retirement_age and at most 110"
	}

	if p.HasPartner {
		if strings.TrimSpace(p.PartnerBirthDate) != "" {
			pdob, ok := parseBirthDate(p.PartnerBirthDate)
			if !ok {
				return "partner_birth_date must be a valid YYYY-MM-DD date"
			}
			pAge := exactAge(pdob, now)
			if pAge < 18 || pAge > 95 {
				return "partner_birth_date must result in an age between 18 and 95"
			}
		} else if p.PartnerCurrentAge != 0 && (p.PartnerCurrentAge < 18 || p.PartnerCurrentAge > 95) {
			return "partner_current_age must be between 18 and 95"
		}
		if p.PartnerSocialSecurityStartAge != 0 && (p.PartnerSocialSecurityStartAge < 62 || p.PartnerSocialSecurityStartAge > 70) {
			return "partner_social_security_start_age must be between 62 and 70"
		}
		if p.PartnerSocialSecurityMonthlyCents < 0 || p.PartnerSocialSecurityMonthlyCents > 5_000_000 {
			return "partner_social_security_monthly_cents must be between 0 and $50,000"
		}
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
	if p.PreMedicareHealthcareMonthlyCents < 0 || p.PreMedicareHealthcareMonthlyCents > 5_000_000 {
		return "pre_medicare_healthcare_monthly_cents must be between 0 and $50,000"
	}
	switch strings.ToLower(strings.TrimSpace(p.PreMedicareHealthcareMode)) {
	case "", "manual", "auto":
	default:
		return "pre_medicare_healthcare_mode must be manual or auto"
	}
	switch strings.ToLower(strings.TrimSpace(p.PreMedicareMetalTier)) {
	case "", "bronze", "silver", "gold":
	default:
		return "pre_medicare_metal_tier must be bronze, silver, or gold"
	}
	if p.PreMedicareOOPAnnualCents < 0 || p.PreMedicareOOPAnnualCents > 10_000_000 {
		return "pre_medicare_oop_annual_cents must be between 0 and $100,000"
	}
	if errMsg := checkRate("pre_medicare_excess_inflation_pct", p.PreMedicareExcessInflationPct, 0, 8); errMsg != "" {
		return errMsg
	}
	if strings.TrimSpace(p.PreMedicareZipCode) != "" && !healthcare.ValidateZipCode(p.PreMedicareZipCode) {
		return "pre_medicare_zip_code must be a 5-digit US ZIP code"
	}
	if errMsg := checkRate("social_security_haircut_pct", p.SocialSecurityHaircutPct, 0, 100); errMsg != "" {
		return errMsg
	}
	if p.RetirementStateTaxRatePct != nil {
		if errMsg := checkRate("retirement_state_tax_rate_pct", *p.RetirementStateTaxRatePct, 0, 60); errMsg != "" {
			return errMsg
		}
	}
	if p.GlideStartYearsBefore < 0 || p.GlideStartYearsBefore > 30 {
		return "glide_start_years_before must be between 0 and 30"
	}
	if errMsg := checkRate("retirement_target_return_pct", p.RetirementTargetReturnPct, -5, 25); errMsg != "" {
		return errMsg
	}
	if errMsg := checkRate("retirement_target_vol_pct", p.RetirementTargetVolPct, 0, 60); errMsg != "" {
		return errMsg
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

	if len(p.Milestones) > 25 {
		return "milestones cannot exceed 25 entries"
	}
	for _, m := range p.Milestones {
		if m.Age < 18 || m.Age > 110 {
			return "milestone age must be between 18 and 110"
		}
		if m.AmountCents < -maxAnnualDollarsCents || m.AmountCents > maxAnnualDollarsCents {
			return "milestone amount_cents out of range"
		}
	}

	if len(p.Children) > 15 {
		return "children cannot exceed 15 entries"
	}
	baseYear := now.Year()
	for _, c := range p.Children {
		dob, ok := parseBirthDate(c.BirthDate)
		if !ok {
			return "child birth_date must be a valid YYYY-MM-DD date"
		}
		if dob.Year() < 1995 || dob.Year() > baseYear+10 {
			return "child birth_date year must be between 1995 and 10 years from now"
		}
		if c.AnnualExpenseOverrideCents < 0 || c.AnnualExpenseOverrideCents > 50_000_000 {
			return "child annual_expense_override_cents out of range"
		}
		if c.AnnualCollegeCents < 0 || c.AnnualCollegeCents > 50_000_000 {
			return "child annual_college_cents out of range"
		}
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

func normalizeProfile(p Profile, now time.Time) Profile {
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
	switch strings.ToLower(strings.TrimSpace(p.PreMedicareHealthcareMode)) {
	case "auto":
		p.PreMedicareHealthcareMode = "auto"
	default:
		p.PreMedicareHealthcareMode = "manual"
	}
	p.PreMedicareMetalTier = healthcare.NormalizeMetalTier(p.PreMedicareMetalTier)
	if p.PreMedicareIncludeOOP == nil {
		p.PreMedicareIncludeOOP = boolPtr(true)
	}
	p.PreMedicareZipCode = strings.TrimSpace(p.PreMedicareZipCode)
	if p.SafeWithdrawalRatePct <= 0 {
		p.SafeWithdrawalRatePct = 4.0
	}
	if p.SocialSecurityStartAge < 62 {
		p.SocialSecurityStartAge = 67
	}
	if p.SocialSecurityStartAge > 70 {
		p.SocialSecurityStartAge = 70
	}
	if p.PartnerSocialSecurityStartAge < 62 {
		p.PartnerSocialSecurityStartAge = 67
	}
	if p.PartnerSocialSecurityStartAge > 70 {
		p.PartnerSocialSecurityStartAge = 70
	}
	if p.GlideStartYearsBefore <= 0 {
		p.GlideStartYearsBefore = 10
	}
	if p.RetirementTargetReturnPct == 0 && !p.EnableGlidePath {
		p.RetirementTargetReturnPct = 6.5
	}
	if p.RetirementTargetVolPct == 0 && !p.EnableGlidePath {
		p.RetirementTargetVolPct = 9.5
	}
	effAge, _, _ := resolvePrimaryAges(p, now)
	p.CurrentAge = effAge
	if p.RetirementAge < p.CurrentAge {
		p.RetirementAge = p.CurrentAge
	}
	if p.LifeExpectancyAge <= p.RetirementAge {
		p.LifeExpectancyAge = p.RetirementAge + 1
	}
	if p.HasPartner {
		pAge, _, _ := resolvePartnerAges(p, now)
		p.PartnerCurrentAge = pAge
		if p.PartnerRetirementAge <= 0 {
			p.PartnerRetirementAge = p.RetirementAge
		}
	}
	return p
}
