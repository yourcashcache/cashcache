package taxprofile

import (
	"fmt"
	"math"
	"strings"
)

// StateInfo describes a US state or DC's 2026 top marginal individual income tax rate.
type StateInfo struct {
	Code                string  `json:"code"`
	Name                string  `json:"name"`
	TopIncomeRatePct    float64 `json:"top_income_rate_pct"`
	HasIncomeTax        bool    `json:"has_income_tax"`
	ExemptsUSTreasuries bool    `json:"exempts_us_treasuries"`
	Notes               string  `json:"notes,omitempty"`
}

// Profile stores a user's tax & state settings for planning estimates.
type Profile struct {
	StateCode                 string   `json:"state_code"`              // "" or 2-letter US state/DC
	FilingStatus              string   `json:"filing_status"`           // single | mfj | hoh | mfs
	FederalMarginalPct        float64  `json:"federal_marginal_pct"`    // default 24.0
	LongTermCapGainsPct       float64  `json:"long_term_cap_gains_pct"` // default 15.0
	StateTaxRateOverridePct   *float64 `json:"state_tax_rate_override_pct,omitempty"`
	TreasuryYieldBenchmarkPct float64  `json:"treasury_yield_benchmark_pct"` // default 4.2
	UpdatedAt                 string   `json:"updated_at,omitempty"`
}

// ResolvedRates holds the effective combined rates derived from a Profile.
type ResolvedRates struct {
	StateCode             string  `json:"state_code"`
	StateName             string  `json:"state_name"`
	StateConfigured       bool    `json:"state_configured"`
	EffectiveStateRatePct float64 `json:"effective_state_rate_pct"`
	StateRateIsOverride   bool    `json:"state_rate_is_override"`
	HasStateIncomeTax     bool    `json:"has_state_income_tax"`
	ExemptsUSTreasuries   bool    `json:"exempts_us_treasuries"`
	FederalMarginalPct    float64 `json:"federal_marginal_pct"`
	LongTermCapGainsPct   float64 `json:"long_term_cap_gains_pct"`
	CombinedOrdinaryPct   float64 `json:"combined_ordinary_pct"`
	CombinedLTCGPct       float64 `json:"combined_ltcg_pct"`
	StateNotes            string  `json:"state_notes,omitempty"`
}

// All 50 US states + DC (51 entries), ordered alphabetically by Name.
// Top marginal rates reflect 2026 planning benchmarks; all income-tax states exempt
// direct U.S. Treasury interest under 31 U.S.C. § 3124.
var states = []StateInfo{
	{Code: "AL", Name: "Alabama", TopIncomeRatePct: 5.0, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Allows partial federal tax deduction; U.S. Treasury interest exempt."},
	{Code: "AK", Name: "Alaska", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
	{Code: "AZ", Name: "Arizona", TopIncomeRatePct: 2.5, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 2.5% income tax."},
	{Code: "AR", Name: "Arkansas", TopIncomeRatePct: 3.9, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "CA", Name: "California", TopIncomeRatePct: 13.3, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Top bracket includes 1% Mental Health Services Tax; capital gains taxed as ordinary income. U.S. Treasuries exempt from CA tax."},
	{Code: "CO", Name: "Colorado", TopIncomeRatePct: 4.4, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 4.4% income tax."},
	{Code: "CT", Name: "Connecticut", TopIncomeRatePct: 6.99, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "DE", Name: "Delaware", TopIncomeRatePct: 6.6, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "DC", Name: "District of Columbia", TopIncomeRatePct: 10.75, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Top rate applies above $1M taxable income."},
	{Code: "FL", Name: "Florida", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
	{Code: "GA", Name: "Georgia", TopIncomeRatePct: 5.19, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Scheduled flat rate step-down for 2026."},
	{Code: "HI", Name: "Hawaii", TopIncomeRatePct: 11.0, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "ID", Name: "Idaho", TopIncomeRatePct: 5.3, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat income tax above standard deduction threshold."},
	{Code: "IL", Name: "Illinois", TopIncomeRatePct: 4.95, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 4.95% income tax."},
	{Code: "IN", Name: "Indiana", TopIncomeRatePct: 2.95, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Excludes optional county income taxes."},
	{Code: "IA", Name: "Iowa", TopIncomeRatePct: 3.8, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 3.8% income tax."},
	{Code: "KS", Name: "Kansas", TopIncomeRatePct: 5.58, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "KY", Name: "Kentucky", TopIncomeRatePct: 3.5, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat rate effective 2026."},
	{Code: "LA", Name: "Louisiana", TopIncomeRatePct: 3.0, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 3.0% income tax."},
	{Code: "ME", Name: "Maine", TopIncomeRatePct: 7.15, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "MD", Name: "Maryland", TopIncomeRatePct: 5.75, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Excludes county income taxes (typically 2.25%–3.2%)."},
	{Code: "MA", Name: "Massachusetts", TopIncomeRatePct: 5.0, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "5.0% base rate; 4% surtax applies to income over $1M (9% total)."},
	{Code: "MI", Name: "Michigan", TopIncomeRatePct: 4.25, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 4.25% income tax; some cities levy local tax."},
	{Code: "MN", Name: "Minnesota", TopIncomeRatePct: 9.85, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "MS", Name: "Mississippi", TopIncomeRatePct: 4.0, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat rate above $10k threshold."},
	{Code: "MO", Name: "Missouri", TopIncomeRatePct: 4.7, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "MT", Name: "Montana", TopIncomeRatePct: 5.9, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "NE", Name: "Nebraska", TopIncomeRatePct: 4.55, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "NV", Name: "Nevada", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
	{Code: "NH", Name: "New Hampshire", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state income tax (interest & dividends tax repealed in 2025)."},
	{Code: "NJ", Name: "New Jersey", TopIncomeRatePct: 10.75, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Top bracket applies above $1M; U.S. Treasuries exempt."},
	{Code: "NM", Name: "New Mexico", TopIncomeRatePct: 5.9, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "NY", Name: "New York", TopIncomeRatePct: 10.9, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "State top rate only; NYC residents add up to 3.876% local tax. Use override if applicable."},
	{Code: "NC", Name: "North Carolina", TopIncomeRatePct: 3.99, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat rate scheduled for 2026."},
	{Code: "ND", Name: "North Dakota", TopIncomeRatePct: 2.5, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "OH", Name: "Ohio", TopIncomeRatePct: 3.5, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Excludes municipal income taxes."},
	{Code: "OK", Name: "Oklahoma", TopIncomeRatePct: 4.75, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "OR", Name: "Oregon", TopIncomeRatePct: 9.9, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "High marginal tax; U.S. Treasuries exempt from OR income tax."},
	{Code: "PA", Name: "Pennsylvania", TopIncomeRatePct: 3.07, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat 3.07% state rate; excludes local earned income taxes."},
	{Code: "RI", Name: "Rhode Island", TopIncomeRatePct: 5.99, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "SC", Name: "South Carolina", TopIncomeRatePct: 6.2, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "SD", Name: "South Dakota", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
	{Code: "TN", Name: "Tennessee", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
	{Code: "TX", Name: "Texas", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
	{Code: "UT", Name: "Utah", TopIncomeRatePct: 4.5, HasIncomeTax: true, ExemptsUSTreasuries: true, Notes: "Flat income tax."},
	{Code: "VT", Name: "Vermont", TopIncomeRatePct: 8.75, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "VA", Name: "Virginia", TopIncomeRatePct: 5.75, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "WA", Name: "Washington", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state ordinary income tax. Note: 7% excise tax may apply to large long-term capital gains."},
	{Code: "WV", Name: "West Virginia", TopIncomeRatePct: 4.82, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "WI", Name: "Wisconsin", TopIncomeRatePct: 7.65, HasIncomeTax: true, ExemptsUSTreasuries: true},
	{Code: "WY", Name: "Wyoming", TopIncomeRatePct: 0, HasIncomeTax: false, ExemptsUSTreasuries: false, Notes: "No state individual income tax."},
}

var stateByCode = func() map[string]StateInfo {
	m := make(map[string]StateInfo, len(states))
	for _, st := range states {
		m[st.Code] = st
	}
	return m
}()

// DefaultProfile returns baseline federal planning defaults with no state selected.
func DefaultProfile() Profile {
	return Profile{
		StateCode:                 "",
		FilingStatus:              "mfj",
		FederalMarginalPct:        24.0,
		LongTermCapGainsPct:       15.0,
		StateTaxRateOverridePct:   nil,
		TreasuryYieldBenchmarkPct: 4.2,
	}
}

// AllStates returns a copy of all 50 US states + DC sorted alphabetically by name.
func AllStates() []StateInfo {
	out := make([]StateInfo, len(states))
	copy(out, states)
	return out
}

// LookupState looks up a state or DC by its 2-letter code (case-insensitive).
func LookupState(code string) (StateInfo, bool) {
	st, ok := stateByCode[strings.ToUpper(strings.TrimSpace(code))]
	return st, ok
}

// Validate checks Profile fields and returns a user-facing error message or "" if valid.
func Validate(p Profile) string {
	code := strings.ToUpper(strings.TrimSpace(p.StateCode))
	if code != "" {
		if _, ok := stateByCode[code]; !ok {
			return fmt.Sprintf("invalid state_code %q", p.StateCode)
		}
	}
	switch strings.ToLower(strings.TrimSpace(p.FilingStatus)) {
	case "", "single", "mfj", "hoh", "mfs":
	default:
		return "filing_status must be single, mfj, hoh, or mfs"
	}
	if math.IsNaN(p.FederalMarginalPct) || math.IsInf(p.FederalMarginalPct, 0) || p.FederalMarginalPct < 0 || p.FederalMarginalPct > 50 {
		return "federal_marginal_pct must be between 0 and 50"
	}
	if math.IsNaN(p.LongTermCapGainsPct) || math.IsInf(p.LongTermCapGainsPct, 0) || p.LongTermCapGainsPct < 0 || p.LongTermCapGainsPct > 40 {
		return "long_term_cap_gains_pct must be between 0 and 40"
	}
	if p.StateTaxRateOverridePct != nil {
		ov := *p.StateTaxRateOverridePct
		if math.IsNaN(ov) || math.IsInf(ov, 0) || ov < 0 || ov > 25 {
			return "state_tax_rate_override_pct must be between 0 and 25"
		}
	}
	if math.IsNaN(p.TreasuryYieldBenchmarkPct) || math.IsInf(p.TreasuryYieldBenchmarkPct, 0) || p.TreasuryYieldBenchmarkPct < 0 || p.TreasuryYieldBenchmarkPct > 20 {
		return "treasury_yield_benchmark_pct must be between 0 and 20"
	}
	return ""
}

// Normalize trims/normalizes state code, filing status, and defaults zero benchmark when unset.
func Normalize(p Profile) Profile {
	p.StateCode = strings.ToUpper(strings.TrimSpace(p.StateCode))
	fs := strings.ToLower(strings.TrimSpace(p.FilingStatus))
	if fs == "" {
		fs = "mfj"
	}
	p.FilingStatus = fs
	if p.TreasuryYieldBenchmarkPct == 0 {
		p.TreasuryYieldBenchmarkPct = 4.2
	}
	p.FederalMarginalPct = round2(p.FederalMarginalPct)
	p.LongTermCapGainsPct = round2(p.LongTermCapGainsPct)
	p.TreasuryYieldBenchmarkPct = round2(p.TreasuryYieldBenchmarkPct)
	if p.StateTaxRateOverridePct != nil {
		v := round2(*p.StateTaxRateOverridePct)
		p.StateTaxRateOverridePct = &v
	}
	return p
}

// Resolve computes effective state and combined federal+state rates from a Profile.
func Resolve(p Profile) ResolvedRates {
	code := strings.ToUpper(strings.TrimSpace(p.StateCode))
	r := ResolvedRates{
		StateCode:           code,
		StateConfigured:     code != "" || p.StateTaxRateOverridePct != nil,
		FederalMarginalPct:  round2(p.FederalMarginalPct),
		LongTermCapGainsPct: round2(p.LongTermCapGainsPct),
	}

	if st, ok := stateByCode[code]; ok {
		r.StateName = st.Name
		r.HasStateIncomeTax = st.HasIncomeTax
		r.ExemptsUSTreasuries = st.ExemptsUSTreasuries
		r.EffectiveStateRatePct = st.TopIncomeRatePct
		r.StateNotes = st.Notes
	}

	if p.StateTaxRateOverridePct != nil {
		ov := round2(*p.StateTaxRateOverridePct)
		r.EffectiveStateRatePct = ov
		r.StateRateIsOverride = true
		r.HasStateIncomeTax = ov > 0
		if ov > 0 {
			// If user sets a positive override with no state selected, treat US Treasuries as exempt under federal law.
			if r.StateCode == "" {
				r.ExemptsUSTreasuries = true
			}
		} else {
			r.ExemptsUSTreasuries = false
		}
	}

	r.CombinedOrdinaryPct = round2(r.FederalMarginalPct + r.EffectiveStateRatePct)
	r.CombinedLTCGPct = round2(r.LongTermCapGainsPct + r.EffectiveStateRatePct)
	return r
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
