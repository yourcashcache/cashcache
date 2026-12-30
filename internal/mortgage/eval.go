package mortgage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"money/internal/store"
)

const profileKeyPrefix = "mortgage_profile:"

// Profile stores user-configured loan terms and evaluation assumptions per mortgage account.
type Profile struct {
	AccountID               string  `json:"account_id"`
	InterestRatePct         float64 `json:"interest_rate_pct"`
	MonthlyPICents          int64   `json:"monthly_pi_cents"`
	MonthlyEscrowCents      int64   `json:"monthly_escrow_cents"`
	RemainingMonths         int     `json:"remaining_months"`
	OriginalTermMonths      int     `json:"original_term_months"`
	OriginationDate         string  `json:"origination_date,omitempty"`
	MaturityDate            string  `json:"maturity_date,omitempty"`
	LoanType                string  `json:"loan_type,omitempty"` // fixed | arm
	LenderName              string  `json:"lender_name,omitempty"`
	MonthlyPMICents         int64   `json:"monthly_pmi_cents"`
	ExtraMonthlyCents       int64   `json:"extra_monthly_cents"`
	ClosingCostPct          float64 `json:"closing_cost_pct"`
	ClosingCostCents        int64   `json:"closing_cost_cents"`
	StayYears               int     `json:"stay_years"`
	ExpectedInvestReturnPct float64 `json:"expected_invest_return_pct"`
	MarginalTaxRatePct      float64 `json:"marginal_tax_rate_pct"`
	CustomRefi30Pct         float64 `json:"custom_refi_30_pct"`
	CustomRefi15Pct         float64 `json:"custom_refi_15_pct"`
	UpdatedAt               string  `json:"updated_at,omitempty"`
}

// EffectiveRemainingMonths computes remaining term dynamically using MaturityDate,
// OriginationDate + OriginalTermMonths, or auto-decrementing RemainingMonths since UpdatedAt.
func (p Profile) EffectiveRemainingMonths(now time.Time) int {
	if s := strings.TrimSpace(p.MaturityDate); s != "" {
		if mat, err := time.Parse("2006-01-02", s); err == nil {
			months := (mat.Year()-now.Year())*12 + int(mat.Month()-now.Month())
			if mat.Day() > now.Day() && months > 0 {
				// Keep full month count if maturity day is still ahead in the final month
			} else if mat.Day() < now.Day() && months > 0 {
				months--
			}
			if months < 0 {
				return 0
			}
			return months
		}
	}
	if s := strings.TrimSpace(p.OriginationDate); s != "" && p.OriginalTermMonths > 0 {
		if orig, err := time.Parse("2006-01-02", s); err == nil {
			elapsed := (now.Year()-orig.Year())*12 + int(now.Month()-orig.Month())
			if now.Day() < orig.Day() {
				elapsed--
			}
			if elapsed < 0 {
				elapsed = 0
			}
			rem := p.OriginalTermMonths - elapsed
			if rem < 0 {
				return 0
			}
			return rem
		}
	}
	if p.RemainingMonths > 0 && strings.TrimSpace(p.UpdatedAt) != "" {
		if upd, err := time.Parse(time.RFC3339, p.UpdatedAt); err == nil {
			elapsed := (now.Year()-upd.Year())*12 + int(now.Month()-upd.Month())
			if now.Day() < upd.Day() {
				elapsed--
			}
			if elapsed >= 1 {
				rem := p.RemainingMonths - elapsed
				if rem < 0 {
					return 0
				}
				return rem
			}
		}
	}
	if p.RemainingMonths < 0 {
		return 0
	}
	return p.RemainingMonths
}

// ListSavedProfiles loads saved mortgage profiles keyed by account_id, omitting unsaved accounts.
func (s *Service) ListSavedProfiles(ctx context.Context, accountIDs []string) map[string]Profile {
	out := make(map[string]Profile)
	for _, rawID := range accountIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		p, saved, err := s.GetProfile(ctx, id)
		if err == nil && saved {
			out[id] = p
		}
	}
	return out
}

// DefaultProfile returns baseline assumptions for a new mortgage profile.
func DefaultProfile(accountID string) Profile {
	if strings.TrimSpace(accountID) == "" {
		accountID = "manual"
	}
	return Profile{
		AccountID:               accountID,
		InterestRatePct:         6.5,
		MonthlyPICents:          0,
		RemainingMonths:         360,
		OriginalTermMonths:      360,
		MonthlyPMICents:         0,
		ExtraMonthlyCents:       30000,
		ClosingCostPct:          2.5,
		ClosingCostCents:        0,
		StayYears:               7,
		ExpectedInvestReturnPct: 7.0,
		MarginalTaxRatePct:      0,
		CustomRefi30Pct:         0,
		CustomRefi15Pct:         0,
	}
}

// GetProfile loads a saved mortgage profile from app_settings or returns defaults.
func (s *Service) GetProfile(ctx context.Context, accountID string) (Profile, bool, error) {
	id := strings.TrimSpace(accountID)
	if id == "" {
		id = "manual"
	}
	raw, err := s.store.GetAppSetting(ctx, profileKeyPrefix+id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return DefaultProfile(id), false, nil
		}
		return DefaultProfile(id), false, err
	}
	p := DefaultProfile(id)
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return DefaultProfile(id), false, nil
	}
	p.AccountID = id
	return p, true, nil
}

// SaveProfile persists a mortgage profile to app_settings.
func (s *Service) SaveProfile(ctx context.Context, accountID string, p Profile) (Profile, error) {
	id := strings.TrimSpace(accountID)
	if id == "" {
		id = "manual"
	}
	p.AccountID = id
	if p.OriginalTermMonths <= 0 {
		p.OriginalTermMonths = 360
	}
	if p.RemainingMonths < 0 {
		p.RemainingMonths = 0
	}
	if p.StayYears <= 0 {
		p.StayYears = 7
	}
	if p.ClosingCostPct < 0 {
		p.ClosingCostPct = 0
	}
	if p.ClosingCostCents < 0 {
		p.ClosingCostCents = 0
	}
	if p.MonthlyPMICents < 0 {
		p.MonthlyPMICents = 0
	}
	if p.ExtraMonthlyCents < 0 {
		p.ExtraMonthlyCents = 0
	}
	if p.MonthlyEscrowCents < 0 {
		p.MonthlyEscrowCents = 0
	}
	p.OriginationDate = strings.TrimSpace(p.OriginationDate)
	p.MaturityDate = strings.TrimSpace(p.MaturityDate)
	p.LoanType = strings.ToLower(strings.TrimSpace(p.LoanType))
	p.LenderName = strings.TrimSpace(p.LenderName)
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	if err := s.store.SetAppSetting(ctx, profileKeyPrefix+id, string(raw)); err != nil {
		return p, err
	}
	return p, nil
}

// RefiScenario describes the economics of refinancing into a given term and APR.
type RefiScenario struct {
	Label                      string  `json:"label"`
	TermMonths                 int     `json:"term_months"`
	NewRatePct                 float64 `json:"new_rate_pct"`
	IsCustomRate               bool    `json:"is_custom_rate"`
	RateSpreadPct              float64 `json:"rate_spread_pct"`
	NewMonthlyPICents          int64   `json:"new_monthly_pi_cents"`
	NewMonthlyPMICents         int64   `json:"new_monthly_pmi_cents"`
	MonthlySavingsCents        int64   `json:"monthly_savings_cents"`
	ClosingCostsCents          int64   `json:"closing_costs_cents"`
	RemovesPMI                 bool    `json:"removes_pmi"`
	CashFlowBreakevenMonths    int     `json:"cash_flow_breakeven_months"`
	InterestBreakevenMonths    int     `json:"interest_breakeven_months"`
	StayHorizonNetSavingsCents int64   `json:"stay_horizon_net_savings_cents"`
	LifetimeInterestDeltaCents int64   `json:"lifetime_interest_delta_cents"`
	TotalInterestCents         int64   `json:"total_interest_cents"`
	EndingBalanceAtStayCents   int64   `json:"ending_balance_at_stay_cents"`
}

// PayoffVsInvest compares accelerated principal paydown against investing extra monthly cash.
type PayoffVsInvest struct {
	ExtraMonthlyCents                    int64   `json:"extra_monthly_cents"`
	BaseMonths                           int     `json:"base_months"`
	BaseTotalInterestCents               int64   `json:"base_total_interest_cents"`
	AccelMonths                          int     `json:"accel_months"`
	AccelTotalInterestCents              int64   `json:"accel_total_interest_cents"`
	MonthsSaved                          int     `json:"months_saved"`
	InterestSavedCents                   int64   `json:"interest_saved_cents"`
	EffectiveMortgageAPRPct              float64 `json:"effective_mortgage_apr_pct"`
	ExpectedInvestReturnPct              float64 `json:"expected_invest_return_pct"`
	HorizonMonths                        int     `json:"horizon_months"`
	ExtraPrincipalInterestSavedHorizon   int64   `json:"extra_principal_interest_saved_horizon_cents"`
	InvestProjectedGainHorizonCents      int64   `json:"invest_projected_gain_horizon_cents"`
	NetAdvantageInvestHorizonCents       int64   `json:"net_advantage_invest_horizon_cents"`
	ExtraPrincipalInterestSavedFullCents int64   `json:"extra_principal_interest_saved_full_cents"`
	InvestProjectedGainFullCents         int64   `json:"invest_projected_gain_full_cents"`
	Verdict                              string  `json:"verdict"`
	Summary                              string  `json:"summary"`
}

// Evaluation is the full server-computed mortgage, refinance, LTV/PMI, and payoff evaluation.
type Evaluation struct {
	BalanceCents            int64          `json:"balance_cents"`
	PropertyValueCents      int64          `json:"property_value_cents"`
	EquityCents             int64          `json:"equity_cents"`
	LTVPct                  float64        `json:"ltv_pct"`
	PrincipalTo80LTVCents   int64          `json:"principal_to_80_ltv_cents"`
	PMIRemovalEligible      bool           `json:"pmi_removal_eligible"`
	CurrentRatePct          float64        `json:"current_rate_pct"`
	CurrentMonthlyPICents   int64          `json:"current_monthly_pi_cents"`
	CurrentMonthlyPMICents  int64          `json:"current_monthly_pmi_cents"`
	CurrentRemainingMonths  int            `json:"current_remaining_months"`
	CurrentTotalInterest    int64          `json:"current_total_interest_cents"`
	CurrentEndingBalAtStay  int64          `json:"current_ending_balance_at_stay_cents"`
	StayYears               int            `json:"stay_years"`
	TargetRefi30RatePct     float64        `json:"target_refi_30_rate_pct"`
	Verdict                 string         `json:"verdict"`
	VerdictTitle            string         `json:"verdict_title"`
	VerdictSummary          string         `json:"verdict_summary"`
	RecommendedOption       string         `json:"recommended_option"`
	Refi30Y                 *RefiScenario  `json:"refi_30y,omitempty"`
	Refi15Y                 *RefiScenario  `json:"refi_15y,omitempty"`
	PayoffVsInvest          PayoffVsInvest `json:"payoff_vs_invest"`
	Market                  *MarketRates   `json:"market,omitempty"`
	Error                   string         `json:"error,omitempty"`
	LoanOwnershipPct        float64        `json:"loan_ownership_pct"`
	PropertyOwnershipPct    float64        `json:"property_ownership_pct"`
	LinkedPropertyName      string         `json:"linked_property_name,omitempty"`
	LinkedMortgageName      string         `json:"linked_mortgage_name,omitempty"`
}

// MonthlyPayment computes the standard fixed-rate P&I monthly payment in cents.
func MonthlyPayment(balanceCents int64, aprPct float64, months int) int64 {
	if balanceCents <= 0 || months <= 0 {
		return 0
	}
	p := float64(balanceCents)
	if aprPct <= 0 {
		return int64(math.Round(p / float64(months)))
	}
	r := (aprPct / 100.0) / 12.0
	factor := math.Pow(1.0+r, float64(months))
	pmt := p * (r * factor) / (factor - 1.0)
	return int64(math.Round(pmt))
}

// SimulateAmortization steps month-by-month until balance hits 0 or maxMonths is reached.
func SimulateAmortization(balanceCents int64, aprPct float64, monthlyPaymentCents int64, maxMonths int) (int, int64, bool) {
	if balanceCents <= 0 || monthlyPaymentCents <= 0 || maxMonths <= 0 {
		return 0, 0, false
	}
	r := math.Max(0, aprPct/100.0) / 12.0
	bal := float64(balanceCents)
	pmt := float64(monthlyPaymentCents)
	if pmt <= bal*r {
		return 0, 0, false
	}
	totalInt := 0.0
	months := 0
	for bal > 0.5 && months < maxMonths {
		intAmt := bal * r
		paid := math.Min(bal+intAmt, pmt)
		totalInt += intAmt
		bal = bal + intAmt - paid
		months++
	}
	if bal > 0.5 {
		return months, int64(math.Round(totalInt)), false
	}
	return months, int64(math.Round(totalInt)), true
}

// SimulateHorizon computes interest paid and ending balance after horizonMonths.
func SimulateHorizon(balanceCents int64, aprPct float64, monthlyPaymentCents int64, horizonMonths int) (int64, int64, int, bool) {
	if balanceCents <= 0 || monthlyPaymentCents <= 0 || horizonMonths <= 0 {
		return 0, maxInt64(0, balanceCents), 0, false
	}
	r := math.Max(0, aprPct/100.0) / 12.0
	bal := float64(balanceCents)
	pmt := float64(monthlyPaymentCents)
	if pmt <= bal*r {
		return 0, balanceCents, 0, false
	}
	totalInt := 0.0
	paidOffMonth := 0
	for m := 1; m <= horizonMonths; m++ {
		if bal <= 0.5 {
			break
		}
		intAmt := bal * r
		paid := math.Min(bal+intAmt, pmt)
		totalInt += intAmt
		bal = bal + intAmt - paid
		if bal <= 0.5 {
			bal = 0
			paidOffMonth = m
			break
		}
	}
	return int64(math.Round(totalInt)), int64(math.Round(bal)), paidOffMonth, true
}

// Evaluate computes LTV/PMI analysis, 30Y/15Y refinance comparisons, target refi rate,
// overall verdict, and extra-payment vs investing comparison.
func Evaluate(balanceCents, propertyValueCents int64, profile Profile, market *MarketRates) Evaluation {
	bal := absInt64(balanceCents)
	propVal := absInt64(propertyValueCents)
	stayYears := profile.StayYears
	if stayYears <= 0 {
		stayYears = 7
	}
	stayMonths := stayYears * 12

	eval := Evaluation{
		BalanceCents:           bal,
		PropertyValueCents:     propVal,
		CurrentRatePct:         round2(math.Max(0, profile.InterestRatePct)),
		CurrentMonthlyPMICents: maxInt64(0, profile.MonthlyPMICents),
		StayYears:              stayYears,
		Market:                 market,
		LoanOwnershipPct:       100,
		PropertyOwnershipPct:   100,
		Verdict:                "hold",
	}

	if propVal > 0 {
		eval.EquityCents = propVal - bal
		eval.LTVPct = round2((float64(bal) / float64(propVal)) * 100.0)
		threshold80 := int64(math.Round(float64(propVal) * 0.80))
		if bal > threshold80 {
			eval.PrincipalTo80LTVCents = bal - threshold80
		}
		eval.PMIRemovalEligible = eval.LTVPct <= 80.0 && eval.CurrentMonthlyPMICents > 0
	}

	if bal <= 0 {
		eval.Error = "Enter a positive mortgage balance to evaluate."
		return eval
	}

	// Resolve current P&I and remaining term.
	remMonths := profile.RemainingMonths
	if remMonths <= 0 || strings.TrimSpace(profile.MaturityDate) != "" {
		remMonths = profile.EffectiveRemainingMonths(time.Now().UTC())
	}
	if remMonths <= 0 {
		remMonths = profile.OriginalTermMonths
	}
	if remMonths <= 0 {
		remMonths = 360
	}
	if remMonths > 600 {
		remMonths = 600
	}

	curPI := profile.MonthlyPICents
	var curTotalInt int64
	var curMonths int
	var ok bool
	if curPI > 0 {
		curMonths, curTotalInt, ok = SimulateAmortization(bal, eval.CurrentRatePct, curPI, 600)
		if !ok {
			eval.CurrentMonthlyPICents = curPI
			eval.Error = "Monthly P&I must exceed monthly interest for the entered balance and APR."
			return eval
		}
	} else {
		curPI = MonthlyPayment(bal, eval.CurrentRatePct, remMonths)
		curMonths, curTotalInt, ok = SimulateAmortization(bal, eval.CurrentRatePct, curPI, 600)
		if !ok {
			curMonths = remMonths
		}
	}

	eval.CurrentMonthlyPICents = curPI
	eval.CurrentRemainingMonths = curMonths
	eval.CurrentTotalInterest = curTotalInt

	_, curEndAtStay, _, _ := SimulateHorizon(bal, eval.CurrentRatePct, curPI, stayMonths)
	eval.CurrentEndingBalAtStay = curEndAtStay

	closingCosts := profile.ClosingCostCents
	if closingCosts <= 0 {
		pct := profile.ClosingCostPct
		if pct <= 0 && profile.ClosingCostPct == 0 {
			pct = 2.5
		}
		closingCosts = int64(math.Round(float64(bal) * (pct / 100.0)))
	}

	// Determine benchmark / custom refi rates.
	var r30, r15 float64
	var custom30, custom15 bool
	if profile.CustomRefi30Pct > 0 {
		r30 = round2(profile.CustomRefi30Pct)
		custom30 = true
	} else if market != nil && market.Rate30Y.CurrentPct > 0 {
		r30 = round2(market.Rate30Y.CurrentPct)
	}
	if profile.CustomRefi15Pct > 0 {
		r15 = round2(profile.CustomRefi15Pct)
		custom15 = true
	} else if market != nil && market.Rate15Y.CurrentPct > 0 {
		r15 = round2(market.Rate15Y.CurrentPct)
	}

	if r30 > 0 {
		sc := buildRefiScenario(
			"30-Year Fixed Refi", 360, r30, custom30,
			bal, propVal, eval.LTVPct, closingCosts, stayMonths,
			eval.CurrentRatePct, curPI, eval.CurrentMonthlyPMICents, curMonths, curTotalInt,
		)
		eval.Refi30Y = &sc
	}
	if r15 > 0 {
		sc := buildRefiScenario(
			"15-Year Fixed Refi", 180, r15, custom15,
			bal, propVal, eval.LTVPct, closingCosts, stayMonths,
			eval.CurrentRatePct, curPI, eval.CurrentMonthlyPMICents, curMonths, curTotalInt,
		)
		eval.Refi15Y = &sc
	}

	eval.TargetRefi30RatePct = solveTargetRefi30Rate(
		bal, propVal, eval.LTVPct, closingCosts, stayMonths,
		eval.CurrentRatePct, curPI, eval.CurrentMonthlyPMICents, curMonths, curTotalInt,
	)

	// Verdict decision across available scenarios.
	var best *RefiScenario
	for _, cand := range []*RefiScenario{eval.Refi30Y, eval.Refi15Y} {
		if cand == nil {
			continue
		}
		if best == nil || cand.StayHorizonNetSavingsCents > best.StayHorizonNetSavingsCents {
			best = cand
		}
	}

	targetStr := ""
	if eval.TargetRefi30RatePct > 0 {
		targetStr = fmt.Sprintf(" Watch for 30Y rates near %.2f%% or lower to break even within %d years.", eval.TargetRefi30RatePct, minInt(3, stayYears))
	}

	if best != nil && best.RateSpreadPct >= 0.65 && best.StayHorizonNetSavingsCents > 0 && best.InterestBreakevenMonths > 0 && best.InterestBreakevenMonths <= stayMonths {
		eval.Verdict = "refinance"
		eval.RecommendedOption = best.Label
		eval.VerdictTitle = "Strong Refinance Candidate"
		eval.VerdictSummary = fmt.Sprintf(
			"%s drops your rate by %.2f%% and recoups closing costs in ~%s (true interest breakeven), saving %s net over %d years.",
			best.Label, best.RateSpreadPct, formatMonthsShort(best.InterestBreakevenMonths), formatDollarsCompact(best.StayHorizonNetSavingsCents), stayYears,
		)
	} else if eval.PMIRemovalEligible {
		eval.Verdict = "watch"
		eval.RecommendedOption = "Request PMI Removal"
		eval.VerdictTitle = "Drop PMI First — Watch Rates"
		eval.VerdictSummary = fmt.Sprintf(
			"Your LTV is %.1f%% (≤ 80%%), so you may be able to cancel %s/mo in PMI with your current servicer without refinancing.%s",
			eval.LTVPct, formatDollarsCompact(eval.CurrentMonthlyPMICents), targetStr,
		)
	} else if best != nil && ((best.RateSpreadPct >= 0.25 && best.StayHorizonNetSavingsCents > 0) || (best.RateSpreadPct >= 0.50 && best.LifetimeInterestDeltaCents > 0)) {
		eval.Verdict = "watch"
		eval.RecommendedOption = best.Label
		eval.VerdictTitle = "Borderline / Worth Watching"
		if best.InterestBreakevenMonths > 0 {
			eval.VerdictSummary = fmt.Sprintf(
				"%s offers a %.2f%% rate drop, but true interest breakeven takes ~%s. Compare lender credits or wait for slightly lower rates.%s",
				best.Label, best.RateSpreadPct, formatMonthsShort(best.InterestBreakevenMonths), targetStr,
			)
		} else {
			eval.VerdictSummary = fmt.Sprintf(
				"%s offers a %.2f%% rate drop with %s lifetime interest delta; negotiate lower closing costs or wait for a wider spread.%s",
				best.Label, best.RateSpreadPct, formatDollarsCompact(best.LifetimeInterestDeltaCents), targetStr,
			)
		}
	} else {
		eval.Verdict = "hold"
		eval.RecommendedOption = "Keep Current Mortgage"
		eval.VerdictTitle = "Keep Your Current Rate"
		if best != nil && best.RateSpreadPct <= 0 {
			eval.VerdictSummary = fmt.Sprintf(
				"Your %.2f%% rate is already %.2f%% below current market quotes for %s.%s",
				eval.CurrentRatePct, math.Abs(best.RateSpreadPct), best.Label, targetStr,
			)
		} else if best != nil {
			eval.VerdictSummary = fmt.Sprintf(
				"Current quotes (%.2f%% lower) do not recoup %s in closing costs within your %d-year stay horizon.%s",
				best.RateSpreadPct, formatDollarsCompact(best.ClosingCostsCents), stayYears, targetStr,
			)
		} else {
			eval.VerdictSummary = fmt.Sprintf("Market quotes unavailable; keep your %.2f%% rate or enter a custom lender quote to compare.", eval.CurrentRatePct)
		}
	}

	eval.PayoffVsInvest = evaluatePayoffVsInvest(bal, eval.CurrentRatePct, curPI, curMonths, curTotalInt, stayMonths, profile)
	return eval
}

func buildRefiScenario(
	label string,
	termMonths int,
	newRatePct float64,
	isCustom bool,
	bal, propVal int64,
	ltvPct float64,
	closingCosts int64,
	stayMonths int,
	curRatePct float64,
	curPI, curPMI int64,
	curMonths int,
	curTotalInt int64,
) RefiScenario {
	newPI := MonthlyPayment(bal, newRatePct, termMonths)
	removesPMI := propVal > 0 && ltvPct <= 80.0 && curPMI > 0
	newPMI := curPMI
	if removesPMI {
		newPMI = 0
	}

	_, newTotalInt, _ := SimulateAmortization(bal, newRatePct, newPI, maxInt(termMonths+12, 600))
	curIntStay, _, _, _ := SimulateHorizon(bal, curRatePct, curPI, stayMonths)
	refiIntStay, refiEndStay, _, _ := SimulateHorizon(bal, newRatePct, newPI, stayMonths)

	curPMIStayMonths := minInt(stayMonths, curMonths)
	newPMIStayMonths := minInt(stayMonths, termMonths)
	curPMIStay := curPMI * int64(curPMIStayMonths)
	newPMIStay := newPMI * int64(newPMIStayMonths)
	curPMITotal := curPMI * int64(curMonths)
	newPMITotal := newPMI * int64(termMonths)

	// Adjust PMI lifetime if LTV > 80% roughly? Keep deterministic with user's entered PMI.
	monthlySavings := (curPI + curPMI) - (newPI + newPMI)
	cfBreakeven := 0
	if monthlySavings > 0 {
		cfBreakeven = int(math.Ceil(float64(closingCosts) / float64(monthlySavings)))
	}

	intBreakeven := computeInterestBreakevenMonths(
		bal, curRatePct, curPI, curPMI, curMonths,
		newRatePct, newPI, newPMI, termMonths, closingCosts,
	)

	stayNet := (curIntStay + curPMIStay) - (refiIntStay + newPMIStay + closingCosts)
	lifetimeDelta := (curTotalInt + curPMITotal) - (newTotalInt + newPMITotal + closingCosts)

	return RefiScenario{
		Label:                      label,
		TermMonths:                 termMonths,
		NewRatePct:                 round2(newRatePct),
		IsCustomRate:               isCustom,
		RateSpreadPct:              round2(curRatePct - newRatePct),
		NewMonthlyPICents:          newPI,
		NewMonthlyPMICents:         newPMI,
		MonthlySavingsCents:        monthlySavings,
		ClosingCostsCents:          closingCosts,
		RemovesPMI:                 removesPMI,
		CashFlowBreakevenMonths:    cfBreakeven,
		InterestBreakevenMonths:    intBreakeven,
		StayHorizonNetSavingsCents: stayNet,
		LifetimeInterestDeltaCents: lifetimeDelta,
		TotalInterestCents:         newTotalInt,
		EndingBalanceAtStayCents:   refiEndStay,
	}
}

func computeInterestBreakevenMonths(
	bal int64,
	curRate float64, curPI, curPMI int64, curMonths int,
	newRate float64, newPI, newPMI int64, newMonths int,
	closingCosts int64,
) int {
	if closingCosts <= 0 {
		return 1
	}
	maxM := maxInt(curMonths, newMonths)
	if maxM > 600 {
		maxM = 600
	}
	rCur := math.Max(0, curRate/100.0) / 12.0
	rNew := math.Max(0, newRate/100.0) / 12.0
	bCur := float64(bal)
	bNew := float64(bal)
	cumSavings := 0.0
	target := float64(closingCosts)

	for m := 1; m <= maxM; m++ {
		var cCost, nCost float64
		if bCur > 0.5 {
			cInt := bCur * rCur
			cPaid := math.Min(bCur+cInt, float64(curPI))
			bCur = math.Max(0, bCur+cInt-cPaid)
			cCost = cInt + float64(curPMI)
		}
		if bNew > 0.5 {
			nInt := bNew * rNew
			nPaid := math.Min(bNew+nInt, float64(newPI))
			bNew = math.Max(0, bNew+nInt-nPaid)
			nCost = nInt + float64(newPMI)
		}
		cumSavings += cCost - nCost
		if cumSavings >= target {
			return m
		}
	}
	return 0
}

func solveTargetRefi30Rate(
	bal, propVal int64, ltvPct float64, closingCosts int64, stayMonths int,
	curRate float64, curPI, curPMI int64, curMonths int, curTotalInt int64,
) float64 {
	if curRate <= 0.5 {
		return 0
	}
	targetBE := minInt(36, stayMonths)
	if targetBE <= 0 {
		targetBE = 36
	}
	qualifies := func(rate float64) bool {
		sc := buildRefiScenario(
			"30-Year Fixed Refi", 360, rate, false,
			bal, propVal, ltvPct, closingCosts, stayMonths,
			curRate, curPI, curPMI, curMonths, curTotalInt,
		)
		return sc.StayHorizonNetSavingsCents > 0 && sc.InterestBreakevenMonths > 0 && sc.InterestBreakevenMonths <= targetBE
	}
	if !qualifies(0.5) {
		return 0
	}
	lo, hi := 0.5, curRate
	for range 25 {
		mid := (lo + hi) / 2.0
		if qualifies(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return round2(lo)
}

func evaluatePayoffVsInvest(
	bal int64,
	curRatePct float64,
	curPI int64,
	baseMonths int,
	baseTotalInt int64,
	stayMonths int,
	profile Profile,
) PayoffVsInvest {
	extra := maxInt64(0, profile.ExtraMonthlyCents)
	taxRate := math.Max(0, math.Min(60, profile.MarginalTaxRatePct))
	effAPR := round2(curRatePct * (1.0 - taxRate/100.0))
	invReturn := math.Max(0, profile.ExpectedInvestReturnPct)
	if profile.ExpectedInvestReturnPct == 0 {
		invReturn = 0
	}

	accelMonths, accelTotalInt, accelOK := SimulateAmortization(bal, curRatePct, curPI+extra, 600)
	if !accelOK {
		accelMonths = baseMonths
		accelTotalInt = baseTotalInt
	}
	monthsSaved := maxInt(0, baseMonths-accelMonths)
	intSavedFull := maxInt64(0, baseTotalInt-accelTotalInt)

	horizonMonths := minInt(stayMonths, baseMonths)
	if horizonMonths <= 0 {
		horizonMonths = baseMonths
	}

	baseIntHorizon, _, _, _ := SimulateHorizon(bal, curRatePct, curPI, horizonMonths)
	accelIntHorizon, _, _, _ := SimulateHorizon(bal, curRatePct, curPI+extra, horizonMonths)
	savedHorizonRaw := maxInt64(0, baseIntHorizon-accelIntHorizon)
	// Adjust interest savings for tax deductibility if user specified a marginal tax rate.
	savedHorizonAfterTax := int64(math.Round(float64(savedHorizonRaw) * (1.0 - taxRate/100.0)))
	intSavedFullAfterTax := int64(math.Round(float64(intSavedFull) * (1.0 - taxRate/100.0)))

	investGainHorizon := simulateInvestGain(extra, invReturn, horizonMonths)
	investGainFull := simulateInvestGain(extra, invReturn, baseMonths)

	netAdvInvest := investGainHorizon - savedHorizonAfterTax
	diffPct := invReturn - effAPR

	verdict := "balanced"
	summary := ""
	switch {
	case extra <= 0:
		verdict = "balanced"
		summary = "Add an extra monthly amount above to compare guaranteed debt paydown vs. investing."
	case math.Abs(diffPct) <= 0.75:
		verdict = "balanced"
		summary = fmt.Sprintf(
			"Guaranteed %.2f%% effective APR and %.2f%% expected investment return are close — consider splitting extra cash between both.",
			effAPR, invReturn,
		)
	case diffPct > 0.75:
		verdict = "invest"
		summary = fmt.Sprintf(
			"Expected %.2f%% return beats your %.2f%% effective APR by %.2f%%, projecting ~%s ahead over %s.",
			invReturn, effAPR, diffPct, formatDollarsCompact(absInt64(netAdvInvest)), formatMonthsShort(horizonMonths),
		)
	default:
		verdict = "paydown"
		summary = fmt.Sprintf(
			"Paying down your %.2f%% effective APR gives a guaranteed return above %.2f%% expected investing, saving ~%s more over %s.",
			effAPR, invReturn, formatDollarsCompact(absInt64(netAdvInvest)), formatMonthsShort(horizonMonths),
		)
	}

	return PayoffVsInvest{
		ExtraMonthlyCents:                    extra,
		BaseMonths:                           baseMonths,
		BaseTotalInterestCents:               baseTotalInt,
		AccelMonths:                          accelMonths,
		AccelTotalInterestCents:              accelTotalInt,
		MonthsSaved:                          monthsSaved,
		InterestSavedCents:                   intSavedFull,
		EffectiveMortgageAPRPct:              effAPR,
		ExpectedInvestReturnPct:              round2(invReturn),
		HorizonMonths:                        horizonMonths,
		ExtraPrincipalInterestSavedHorizon:   savedHorizonAfterTax,
		InvestProjectedGainHorizonCents:      investGainHorizon,
		NetAdvantageInvestHorizonCents:       netAdvInvest,
		ExtraPrincipalInterestSavedFullCents: intSavedFullAfterTax,
		InvestProjectedGainFullCents:         investGainFull,
		Verdict:                              verdict,
		Summary:                              summary,
	}
}

func simulateInvestGain(monthlyContribCents int64, annualReturnPct float64, months int) int64 {
	if monthlyContribCents <= 0 || months <= 0 || annualReturnPct <= 0 {
		return 0
	}
	r := (annualReturnPct / 100.0) / 12.0
	c := float64(monthlyContribCents)
	fv := 0.0
	for range months {
		fv = (fv + c) * (1.0 + r)
	}
	principal := c * float64(months)
	return int64(math.Round(math.Max(0, fv-principal)))
}

func formatMonthsShort(m int) string {
	y := m / 12
	rem := m % 12
	if y == 0 {
		return fmt.Sprintf("%d mo", rem)
	}
	if rem == 0 {
		return fmt.Sprintf("%d yr", y)
	}
	return fmt.Sprintf("%d yr %d mo", y, rem)
}

func formatDollarsCompact(cents int64) string {
	neg := cents < 0
	abs := float64(absInt64(cents)) / 100.0
	var s string
	switch {
	case abs >= 1_000_000:
		s = fmt.Sprintf("$%.2fM", abs/1_000_000)
	case abs >= 1_000:
		s = fmt.Sprintf("$%.1fk", abs/1_000)
	default:
		s = fmt.Sprintf("$%.0f", abs)
	}
	if neg {
		return "-" + s
	}
	return s
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
