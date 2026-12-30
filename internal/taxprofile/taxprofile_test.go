package taxprofile

import (
	"math"
	"testing"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func TestAllStatesCountAndZeroTaxStates(t *testing.T) {
	all := AllStates()
	if len(all) != 51 {
		t.Fatalf("expected 51 jurisdictions (50 states + DC), got %d", len(all))
	}

	zeroStates := []string{"AK", "FL", "NV", "NH", "SD", "TN", "TX", "WA", "WY"}
	for _, code := range zeroStates {
		st, ok := LookupState(code)
		if !ok {
			t.Fatalf("missing zero-tax state %s", code)
		}
		if st.HasIncomeTax {
			t.Errorf("%s expected HasIncomeTax=false", code)
		}
		if st.TopIncomeRatePct != 0 {
			t.Errorf("%s expected TopIncomeRatePct=0, got %v", code, st.TopIncomeRatePct)
		}
		if st.ExemptsUSTreasuries {
			t.Errorf("%s expected ExemptsUSTreasuries=false (no state income tax)", code)
		}
	}

	// Verify every state with income tax exempts US Treasuries (31 U.S.C. § 3124)
	for _, st := range all {
		if st.HasIncomeTax && !st.ExemptsUSTreasuries {
			t.Errorf("%s has income tax but ExemptsUSTreasuries=false", st.Code)
		}
		if st.HasIncomeTax && st.TopIncomeRatePct <= 0 {
			t.Errorf("%s has income tax but TopIncomeRatePct=%v", st.Code, st.TopIncomeRatePct)
		}
	}
}

func TestResolveHighAndZeroTaxStates(t *testing.T) {
	defRes := Resolve(DefaultProfile())
	if defRes.StateConfigured {
		t.Fatalf("expected DefaultProfile() StateConfigured=false, got %+v", defRes)
	}

	p := DefaultProfile()
	p.StateCode = "ca"
	r := Resolve(p)
	if !r.StateConfigured {
		t.Fatalf("expected CA StateConfigured=true, got %+v", r)
	}
	if r.StateCode != "CA" || r.StateName != "California" {
		t.Fatalf("unexpected CA state resolution: %+v", r)
	}
	if !r.HasStateIncomeTax || !r.ExemptsUSTreasuries {
		t.Fatalf("CA should have income tax and exempt US Treasuries: %+v", r)
	}
	if !almostEqual(r.EffectiveStateRatePct, 13.3) {
		t.Fatalf("CA rate = %v, want 13.3", r.EffectiveStateRatePct)
	}
	if !almostEqual(r.CombinedOrdinaryPct, 37.3) {
		t.Fatalf("CA combined ordinary = %v, want 37.3", r.CombinedOrdinaryPct)
	}
	if !almostEqual(r.CombinedLTCGPct, 28.3) {
		t.Fatalf("CA combined LTCG = %v, want 28.3", r.CombinedLTCGPct)
	}

	for _, tc := range []struct {
		code string
		rate float64
	}{
		{"NY", 10.9},
		{"NJ", 10.75},
		{"TX", 0},
		{"FL", 0},
		{"WA", 0},
	} {
		p.StateCode = tc.code
		res := Resolve(p)
		if !res.StateConfigured {
			t.Errorf("%s expected StateConfigured=true", tc.code)
		}
		if !almostEqual(res.EffectiveStateRatePct, tc.rate) {
			t.Errorf("%s rate = %v, want %v", tc.code, res.EffectiveStateRatePct, tc.rate)
		}
		if tc.rate == 0 && res.HasStateIncomeTax {
			t.Errorf("%s expected HasStateIncomeTax=false", tc.code)
		}
		if tc.rate > 0 && !almostEqual(res.CombinedOrdinaryPct, 24.0+tc.rate) {
			t.Errorf("%s combined ordinary = %v, want %v", tc.code, res.CombinedOrdinaryPct, 24.0+tc.rate)
		}
	}
}

func TestOverridePrecedence(t *testing.T) {
	p := DefaultProfile()
	p.StateCode = "NY"
	ov := 14.78 // e.g., NY + NYC combined
	p.StateTaxRateOverridePct = &ov
	r := Resolve(p)
	if !r.StateRateIsOverride || !almostEqual(r.EffectiveStateRatePct, 14.78) {
		t.Fatalf("expected override 14.78, got %+v", r)
	}
	if !almostEqual(r.CombinedOrdinaryPct, 38.78) {
		t.Fatalf("expected combined ordinary 38.78, got %v", r.CombinedOrdinaryPct)
	}
	if !r.ExemptsUSTreasuries {
		t.Fatalf("expected NY with positive override to exempt US Treasuries")
	}

	zero := 0.0
	p.StateTaxRateOverridePct = &zero
	r0 := Resolve(p)
	if !r0.StateConfigured {
		t.Fatalf("expected explicit 0%% override StateConfigured=true: %+v", r0)
	}
	if r0.HasStateIncomeTax || r0.EffectiveStateRatePct != 0 || r0.ExemptsUSTreasuries {
		t.Fatalf("zero override should disable state tax drag: %+v", r0)
	}
	if !almostEqual(r0.CombinedOrdinaryPct, 24.0) || !almostEqual(r0.CombinedLTCGPct, 15.0) {
		t.Fatalf("unexpected rates with zero override: %+v", r0)
	}

	noStateZero := DefaultProfile()
	noStateZero.StateTaxRateOverridePct = &zero
	rn0 := Resolve(noStateZero)
	if !rn0.StateConfigured || rn0.HasStateIncomeTax || rn0.EffectiveStateRatePct != 0 {
		t.Fatalf("expected no-state with explicit 0%% override to be configured 0%%: %+v", rn0)
	}
}

func TestValidateBounds(t *testing.T) {
	valid := DefaultProfile()
	valid.StateCode = "CA"
	if msg := Validate(valid); msg != "" {
		t.Fatalf("expected valid profile, got %q", msg)
	}

	badState := valid
	badState.StateCode = "ZZ"
	if Validate(badState) == "" {
		t.Error("expected error for invalid state_code")
	}

	badFiling := valid
	badFiling.FilingStatus = "invalid"
	if Validate(badFiling) == "" {
		t.Error("expected error for invalid filing_status")
	}

	badFed := valid
	badFed.FederalMarginalPct = 55
	if Validate(badFed) == "" {
		t.Error("expected error for federal_marginal_pct > 50")
	}

	badLTCG := valid
	badLTCG.LongTermCapGainsPct = -1
	if Validate(badLTCG) == "" {
		t.Error("expected error for negative long_term_cap_gains_pct")
	}

	badOv := 30.0
	badOverride := valid
	badOverride.StateTaxRateOverridePct = &badOv
	if Validate(badOverride) == "" {
		t.Error("expected error for state_tax_rate_override_pct > 25")
	}

	badYield := valid
	badYield.TreasuryYieldBenchmarkPct = 25
	if Validate(badYield) == "" {
		t.Error("expected error for treasury_yield_benchmark_pct > 20")
	}
}
