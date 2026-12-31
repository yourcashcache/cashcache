package healthcare

import (
	"math"
	"sort"
	"strings"
)

// NationalSilverAge40Cents is the 2026 KFF national average unsubsidized monthly SLCSP
// (Second-Lowest-Cost Silver Plan) premium for a 40-year-old adult.
const NationalSilverAge40Cents int64 = 62500

// DefaultPlanYear is the baseline ACA benchmark year bundled into this package.
const DefaultPlanYear = 2026

// StateSilverAge40Cents maps all 50 US states + DC to their 2026 average unsubsidized
// age-40 benchmark Silver monthly premium in cents (source: KFF 2026 ACA analysis).
var StateSilverAge40Cents = map[string]int64{
	"AL": 64500,
	"AK": 103200,
	"AZ": 53200,
	"AR": 77400,
	"CA": 57000,
	"CO": 55700,
	"CT": 87000,
	"DE": 69100,
	"DC": 61000,
	"FL": 68300,
	"GA": 61500,
	"HI": 54100,
	"ID": 49000,
	"IL": 64600,
	"IN": 47400,
	"IA": 50100,
	"KS": 67000,
	"KY": 59000,
	"LA": 64600,
	"ME": 70900,
	"MD": 41400,
	"MA": 49400,
	"MI": 52300,
	"MN": 44800,
	"MS": 66200,
	"MO": 60500,
	"MT": 69200,
	"NE": 71000,
	"NV": 49700,
	"NH": 40100,
	"NJ": 54500,
	"NM": 62300,
	"NY": 81700,
	"NC": 63800,
	"ND": 57000,
	"OH": 51300,
	"OK": 60400,
	"OR": 54300,
	"PA": 57200,
	"RI": 50600,
	"SC": 56400,
	"SD": 65500,
	"TN": 71100,
	"TX": 66100,
	"UT": 64000,
	"VT": 129900,
	"VA": 45500,
	"WA": 61200,
	"WV": 107300,
	"WI": 61100,
	"WY": 109000,
}

// cmsAgeCurve is the CMS federal default 3:1 ACA age rating table (age 21 = 1.000).
var cmsAgeCurve = [65]float64{
	0: 0.765, 1: 0.765, 2: 0.765, 3: 0.765, 4: 0.765,
	5: 0.765, 6: 0.765, 7: 0.765, 8: 0.765, 9: 0.765,
	10: 0.765, 11: 0.765, 12: 0.765, 13: 0.765, 14: 0.765,
	15: 0.833, 16: 0.859, 17: 0.885, 18: 0.913, 19: 0.941, 20: 0.970,
	21: 1.000, 22: 1.000, 23: 1.000, 24: 1.000,
	25: 1.004, 26: 1.024, 27: 1.048, 28: 1.087, 29: 1.119,
	30: 1.135, 31: 1.159, 32: 1.183, 33: 1.198, 34: 1.214,
	35: 1.222, 36: 1.230, 37: 1.238, 38: 1.246, 39: 1.262,
	40: 1.278, 41: 1.302, 42: 1.325, 43: 1.357, 44: 1.397,
	45: 1.444, 46: 1.500, 47: 1.563, 48: 1.635, 49: 1.706,
	50: 1.786, 51: 1.865, 52: 1.952, 53: 2.040, 54: 2.135,
	55: 2.230, 56: 2.333, 57: 2.437, 58: 2.548, 59: 2.603,
	60: 2.714, 61: 2.810, 62: 2.873, 63: 2.952, 64: 3.000,
}

// MarketQuote holds age-40 monthly benchmark premiums for a location and plan year.
type MarketQuote struct {
	Source                       string `json:"source"` // "cms_live" | "state_2026" | "national_2026"
	StateCode                    string `json:"state_code,omitempty"`
	StateName                    string `json:"state_name,omitempty"`
	CountyName                   string `json:"county_name,omitempty"`
	CountyFIPS                   string `json:"county_fips,omitempty"`
	ZipCode                      string `json:"zip_code,omitempty"`
	PlanYear                     int    `json:"plan_year"`
	Age40SilverMonthlyCents      int64  `json:"age40_silver_monthly_cents"`
	Age40BronzeMonthlyCents      int64  `json:"age40_bronze_monthly_cents"`
	Age40GoldMonthlyCents        int64  `json:"age40_gold_monthly_cents"`
	TypicalSilverDeductibleCents int64  `json:"typical_silver_deductible_cents,omitempty"`
	TypicalSilverMOOPCents       int64  `json:"typical_silver_moop_cents,omitempty"`
	FetchedAt                    string `json:"fetched_at,omitempty"`
	Note                         string `json:"note,omitempty"`
}

// NormalizeMetalTier normalizes a metal tier string to bronze, silver, or gold.
func NormalizeMetalTier(tier string) string {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "bronze":
		return "bronze"
	case "gold":
		return "gold"
	default:
		return "silver"
	}
}

// MetalMultiplier returns the benchmark price ratio of a metal tier relative to Silver.
func MetalMultiplier(tier string) float64 {
	switch NormalizeMetalTier(tier) {
	case "bronze":
		return 0.78
	case "gold":
		return 1.15
	default:
		return 1.00
	}
}

// DefaultAnnualOOPCents returns a typical expected annual out-of-pocket medical allowance
// (deductibles/copays/coinsurance, below MOOP) in cents for a covered household size and tier.
func DefaultAnnualOOPCents(tier string, coveredCount int) int64 {
	if coveredCount <= 0 {
		return 0
	}
	norm := NormalizeMetalTier(tier)
	if coveredCount == 1 {
		switch norm {
		case "bronze":
			return 300_000 // $3,000/yr
		case "gold":
			return 120_000 // $1,200/yr
		default:
			return 200_000 // $2,000/yr
		}
	}
	switch norm {
	case "bronze":
		return 550_000 // $5,500/yr
	case "gold":
		return 240_000 // $2,400/yr
	default:
		return 380_000 // $3,800/yr
	}
}

// CMSAgeFactor returns the CMS standard 3:1 age rating factor for the given age.
func CMSAgeFactor(age int) float64 {
	if age <= 0 {
		return cmsAgeCurve[0]
	}
	if age >= 64 {
		return cmsAgeCurve[64]
	}
	return cmsAgeCurve[age]
}

// AgeRelativeTo40 scales an age-40 benchmark premium to another age, respecting
// community-rated states (NY and VT apply flat adult premiums regardless of age).
func AgeRelativeTo40(age int, stateCode string) float64 {
	st := strings.ToUpper(strings.TrimSpace(stateCode))
	if st == "NY" || st == "VT" {
		if age >= 21 {
			return 1.0
		}
		return 0.58
	}
	return CMSAgeFactor(age) / cmsAgeCurve[40]
}

// FallbackQuote builds a 2026 state-level benchmark quote, falling back to the
// US national average when stateCode is empty or unrecognized.
func FallbackQuote(stateCode, stateName string) MarketQuote {
	code := strings.ToUpper(strings.TrimSpace(stateCode))
	silver, ok := StateSilverAge40Cents[code]
	source := "state_2026"
	if !ok {
		silver = NationalSilverAge40Cents
		source = "national_2026"
		code = ""
		stateName = ""
	} else if strings.TrimSpace(stateName) == "" {
		stateName = code
	}
	return MarketQuote{
		Source:                  source,
		StateCode:               code,
		StateName:               stateName,
		PlanYear:                DefaultPlanYear,
		Age40SilverMonthlyCents: silver,
		Age40BronzeMonthlyCents: int64(math.Round(float64(silver) * MetalMultiplier("bronze"))),
		Age40GoldMonthlyCents:   int64(math.Round(float64(silver) * MetalMultiplier("gold"))),
	}
}

// EstimateHouseholdMonthlyPremiumCents calculates monthly unsubsidized premiums for
// the chosen metal tier and the Silver SLCSP benchmark across pre-65 adults and
// dependent children (<26). Under ACA rules, at most the 3 oldest children under 21
// are billed; ages 21-25 are each billed as young adults.
func EstimateHouseholdMonthlyPremiumCents(quote MarketQuote, metalTier string, adultAges []int, childAges []int) (tierMonthlyCents int64, slcspMonthlyCents int64) {
	silverBase := quote.Age40SilverMonthlyCents
	if silverBase <= 0 {
		silverBase = NationalSilverAge40Cents
	}
	norm := NormalizeMetalTier(metalTier)
	var tierBase int64
	switch norm {
	case "bronze":
		tierBase = quote.Age40BronzeMonthlyCents
	case "gold":
		tierBase = quote.Age40GoldMonthlyCents
	default:
		tierBase = silverBase
	}
	if tierBase <= 0 {
		tierBase = int64(math.Round(float64(silverBase) * MetalMultiplier(norm)))
	}

	var factorSum float64
	for _, age := range adultAges {
		if age >= 0 && age < 65 {
			factorSum += AgeRelativeTo40(age, quote.StateCode)
		}
	}

	var under21 []int
	for _, age := range childAges {
		if age < 0 || age >= 26 {
			continue
		}
		if age < 21 {
			under21 = append(under21, age)
		} else {
			factorSum += AgeRelativeTo40(age, quote.StateCode)
		}
	}
	if len(under21) > 3 {
		sort.Sort(sort.Reverse(sort.IntSlice(under21)))
		under21 = under21[:3]
	}
	for _, age := range under21 {
		factorSum += AgeRelativeTo40(age, quote.StateCode)
	}

	tierMonthlyCents = int64(math.Round(float64(tierBase) * factorSum))
	slcspMonthlyCents = int64(math.Round(float64(silverBase) * factorSum))
	return tierMonthlyCents, slcspMonthlyCents
}

// FPLAnnualCents returns the 2026 HHS Federal Poverty Level (100% FPL) in annual cents
// for the given household size and state (AK and HI have distinct statutory guidelines).
func FPLAnnualCents(householdSize int, stateCode string) int64 {
	n := householdSize
	if n < 1 {
		n = 1
	}
	extra := int64(n - 1)
	switch strings.ToUpper(strings.TrimSpace(stateCode)) {
	case "AK":
		return 1_995_000 + 710_000*extra
	case "HI":
		return 1_836_000 + 653_000*extra
	default:
		return 1_596_000 + 568_000*extra
	}
}

// applicablePctForFPL returns the post-2025 (2026) ACA applicable percentage of MAGI
// expected to be contributed toward the benchmark Silver plan (SLCSP).
func applicablePctForFPL(fplPct float64) float64 {
	switch {
	case fplPct < 133:
		return 0.0210
	case fplPct < 150:
		return 0.0314 + ((fplPct-133.0)/(150.0-133.0))*(0.0419-0.0314)
	case fplPct < 200:
		return 0.0419 + ((fplPct-150.0)/(200.0-150.0))*(0.0660-0.0419)
	case fplPct < 250:
		return 0.0660 + ((fplPct-200.0)/(250.0-200.0))*(0.0844-0.0660)
	case fplPct < 300:
		return 0.0844 + ((fplPct-250.0)/(300.0-250.0))*(0.0996-0.0844)
	default:
		return 0.0996
	}
}

// EstimateAPTC computes the estimated monthly Advance Premium Tax Credit (APTC)
// under the post-2025 ACA rules (hard 400% FPL eligibility cliff).
func EstimateAPTC(magiAnnualCents int64, householdSize int, stateCode string, slcspMonthlyCents int64) (aptcMonthlyCents int64, fplPct float64, fpl400Cents int64, overCliff bool) {
	fpl := FPLAnnualCents(householdSize, stateCode)
	fpl400Cents = fpl * 4
	if magiAnnualCents < 0 {
		magiAnnualCents = 0
	}
	fplPct = (float64(magiAnnualCents) / float64(fpl)) * 100.0
	fplPct = math.Round(fplPct*10.0) / 10.0

	if fplPct < 100.0 {
		return 0, fplPct, fpl400Cents, false
	}
	if fplPct > 400.0 {
		return 0, fplPct, fpl400Cents, true
	}
	if slcspMonthlyCents <= 0 {
		return 0, fplPct, fpl400Cents, false
	}

	pct := applicablePctForFPL(fplPct)
	expectedMonthly := int64(math.Round((float64(magiAnnualCents) * pct) / 12.0))
	if slcspMonthlyCents > expectedMonthly {
		aptcMonthlyCents = slcspMonthlyCents - expectedMonthly
	}
	return aptcMonthlyCents, fplPct, fpl400Cents, false
}
