package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"money/internal/auth"
	"money/internal/domain"
	"money/internal/mortgage"
	"money/internal/providers"
	"money/internal/retirement"
	"money/internal/store"
	"money/internal/taxprofile"
)

const retirementProfileKeyPrefix = "retirement_profile:"

func (s *Server) handleGetRetirementPlan(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	snap, err := s.buildRetirementSnapshot(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load financial snapshot for retirement plan")
		return
	}

	profile, saved := s.loadRetirementProfile(ctx, user.ID, snap)
	plan := retirement.Evaluate(snap, profile)

	writeJSON(w, http.StatusOK, map[string]any{
		"profile":  profile,
		"saved":    saved,
		"snapshot": snap,
		"plan":     plan,
	})
}

func (s *Server) handleSaveRetirementProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req retirement.Profile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := retirement.ValidateProfile(req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	req.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encode retirement profile")
		return
	}
	if err := s.store.SetAppSetting(r.Context(), retirementProfileKeyPrefix+user.ID, string(raw)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save retirement profile")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile": req,
		"saved":   true,
	})
}

func (s *Server) handleEvaluateRetirement(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserFromContext(r.Context()); !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req retirement.Profile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := retirement.ValidateProfile(req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	snap, err := s.buildRetirementSnapshot(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load financial snapshot for retirement evaluation")
		return
	}

	plan := retirement.Evaluate(snap, req)
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot": snap,
		"plan":     plan,
	})
}

func (s *Server) loadRetirementProfile(ctx context.Context, userID string, snap retirement.Snapshot) (retirement.Profile, bool) {
	def := retirement.DefaultProfile(snap)
	raw, err := s.store.GetAppSetting(ctx, retirementProfileKeyPrefix+userID)
	if err != nil || strings.TrimSpace(raw) == "" {
		if err != nil && !errors.Is(err, store.ErrNotFound) && s.logger != nil {
			s.logger.Warn("failed loading retirement profile", "error", err)
		}
		if tp, ok := s.loadTaxProfile(ctx, userID); ok {
			res := taxprofile.Resolve(tp)
			if res.EffectiveStateRatePct > 0 || tp.StateTaxRateOverridePct != nil {
				def.StateTaxRatePct = res.EffectiveStateRatePct
			}
			if tp.FilingStatus != "" {
				def.FilingStatus = tp.FilingStatus
			}
		}
		return def, false
	}
	p := def
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return def, false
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
	if p.PartnerSocialSecurityStartAge < 62 || p.PartnerSocialSecurityStartAge > 70 {
		p.PartnerSocialSecurityStartAge = 67
	}
	if p.PartnerRetirementAge <= 0 {
		p.PartnerRetirementAge = p.RetirementAge
	}
	if retirement.ValidateProfile(p) != "" {
		return def, false
	}
	return p, true
}

func (s *Server) buildRetirementSnapshot(ctx context.Context) (retirement.Snapshot, error) {
	now := time.Now().UTC()
	oneYearAgo := now.AddDate(-1, 0, 0).Format("2006-01-02")
	today := now.Format("2006-01-02")

	var (
		accounts     []domain.Account
		accErr       error
		holdings     []domain.HoldingView
		rawOverrides string
		invTxns      []domain.InvestmentTransactionView
		postedTxns   []domain.Transaction
	)

	var wg sync.WaitGroup
	wg.Add(5)
	go func() {
		defer wg.Done()
		accounts, accErr = s.store.ListAccounts(ctx)
	}()
	go func() {
		defer wg.Done()
		holdings, _ = s.store.ListLatestHoldings(ctx)
	}()
	go func() {
		defer wg.Done()
		rawOverrides, _ = s.store.GetAppSetting(ctx, costBasisOverridesKey)
	}()
	go func() {
		defer wg.Done()
		invTxns, _ = s.store.ListInvestmentTransactionsSince(ctx, oneYearAgo)
	}()
	go func() {
		defer wg.Done()
		postedTxns, _ = s.loadPostedTxnsInRange(ctx, oneYearAgo, today)
	}()
	wg.Wait()

	if accErr != nil {
		return retirement.Snapshot{}, accErr
	}

	overrides := make(map[string]int64)
	if rawOverrides != "" {
		_ = json.Unmarshal([]byte(rawOverrides), &overrides)
	}

	var snap retirement.Snapshot
	var realEstateAssets, realEstateLoans int64
	accBucketByID := make(map[string]string, len(accounts))
	accOwnByID := make(map[string]float64, len(accounts))
	loanAccounts := make([]domain.Account, 0)
	linkedLoanIDs := make(map[string]bool)

	for _, a := range accounts {
		if a.Type == "asset" && a.LinkedLiabilityAccountID != nil && *a.LinkedLiabilityAccountID != "" {
			linkedLoanIDs[*a.LinkedLiabilityAccountID] = true
		}
	}

	for _, a := range accounts {
		if !a.IncludeInNetWorth {
			continue
		}
		eff := a.ApplyOwnership(a.CurrentBalanceCents)
		ownPct := a.OwnershipPct
		if ownPct <= 0 || ownPct > 100 {
			ownPct = 100
		}
		accOwnByID[a.ID] = ownPct

		subLower := strings.ToLower(a.Subtype)
		switch a.Type {
		case "depository":
			if eff > 0 {
				snap.CashCents += eff
			}
		case "investment":
			bucket := classifyTaxBucket(a.Subtype)
			accBucketByID[a.ID] = bucket
			switch bucket {
			case "roth":
				snap.RothCents += eff
				if strings.Contains(subLower, "ira") {
					snap.HasRothIRAAccount = true
				}
			case "hsa":
				snap.HSACents += eff
				snap.HasHSAAccount = true
			case "tax_deferred":
				snap.TaxDeferredCents += eff
				if strings.Contains(subLower, "401k") || strings.Contains(subLower, "403b") {
					snap.Has401kAccount = true
				}
				if strings.Contains(subLower, "ira") || strings.Contains(subLower, "sep") || strings.Contains(subLower, "rollover") {
					snap.HasTraditionalIRAAccount = true
					if eff > 0 {
						snap.TraditionalIRACents += eff
					}
				}
			default:
				snap.TaxableInvestmentCents += eff
				snap.HasTaxableBrokerage = true
			}
		case "asset":
			if a.LinkedLiabilityAccountID != nil && *a.LinkedLiabilityAccountID != "" || strings.Contains(subLower, "real") || strings.Contains(subLower, "home") || strings.Contains(subLower, "property") {
				realEstateAssets += eff
			}
		case "loan", "liability":
			loanAccounts = append(loanAccounts, a)
			absEff := eff
			if absEff < 0 {
				absEff = -absEff
			}
			if linkedLoanIDs[a.ID] || strings.Contains(subLower, "mortgage") {
				realEstateLoans += absEff
			}
		}
	}

	snap.InvestableTotalCents = snap.TaxableInvestmentCents + snap.TaxDeferredCents + snap.RothCents + snap.HSACents
	snap.HomeEquityCents = realEstateAssets - realEstateLoans

	// Process holdings for asset-class weights, tax location breakdown, cost basis, and TLH candidates
	assetClassTotals := make(map[string]int64)
	for _, h := range holdings {
		if h.MarketValueCents <= 0 {
			continue
		}
		ownPct := accOwnByID[h.AccountID]
		if ownPct <= 0 {
			ownPct = 100
		}
		mv := int64(math.Round(float64(h.MarketValueCents) * (ownPct / 100.0)))

		cls := h.AssetClass
		if cls == "" || cls == "unclassified" {
			if guessed := providers.ClassifyAssetClass(h.Ticker, h.SecurityName, h.SecurityType); guessed != "" && guessed != "unclassified" {
				cls = guessed
			}
		}
		if cls != "" && cls != "unclassified" {
			assetClassTotals[cls] += mv
		}

		bucket := accBucketByID[h.AccountID]
		if bucket == "" {
			bucket = classifyTaxBucket(h.AccountSubtype)
		}

		isBond := cls == "fixed_income" || h.SecurityType == "bond"
		isCash := cls == "cash" || h.SecurityType == "cash"
		isEquity := cls == "us_equity" || cls == "intl_equity"

		switch bucket {
		case "taxable":
			if isBond {
				snap.TaxableFixedIncomeCents += mv
			} else if isCash {
				snap.TaxableCashSweepCents += mv
			} else if cls == "intl_equity" {
				snap.TaxableIntlEquityCents += mv
			} else if cls == "us_equity" {
				snap.TaxableUSEquityCents += mv
			}

			// Cost basis override > provider > cash par
			var cb int64
			hasCB := false
			ovKey := h.AccountID + ":" + h.SecurityID
			if ovCents, ok := overrides[ovKey]; ok && ovCents > 0 {
				cb = int64(math.Round(float64(ovCents) * (ownPct / 100.0)))
				hasCB = true
			} else if h.CostBasisCents != nil && *h.CostBasisCents > 0 {
				cb = int64(math.Round(float64(*h.CostBasisCents) * (ownPct / 100.0)))
				hasCB = true
			} else if isCash {
				cb = mv
				hasCB = true
			}
			if hasCB {
				snap.TaxableTrackedMVCents += mv
				snap.TaxableCostBasisCents += cb
				gain := mv - cb
				if gain >= 0 {
					snap.TaxableUnrealizedGainCents += gain
				} else {
					loss := -gain
					if loss > 10_000 { // > $100 harvestable candidate
						snap.TaxableUnrealizedLossCents += loss
						snap.TaxLossCandidateCount++
					}
				}
			}
		case "roth":
			if isBond || isCash {
				snap.RothFixedIncomeCents += mv
			} else if isEquity {
				snap.RothEquityCents += mv
			}
		case "tax_deferred":
			if isBond || isCash {
				snap.TaxDeferredFixedIncomeCents += mv
			} else if isEquity {
				snap.TaxDeferredEquityCents += mv
			}
		}
	}

	assetOrder := []string{"us_equity", "intl_equity", "fixed_income", "cash", "alternatives"}
	snap.AssetClasses = make([]retirement.AssetClassShare, 0, len(assetOrder))
	for _, k := range assetOrder {
		if assetClassTotals[k] > 0 {
			snap.AssetClasses = append(snap.AssetClasses, retirement.AssetClassShare{
				Key:        k,
				Label:      assetClassLabel(k),
				ValueCents: assetClassTotals[k],
			})
		}
	}

	// Trailing 12M taxable dividends
	for _, tx := range invTxns {
		if (tx.Subtype == "dividend" || tx.Subtype == "interest") && accBucketByID[tx.AccountID] == "taxable" {
			amt := tx.AmountCents
			if amt < 0 {
				amt = -amt
			}
			snap.Trailing12MTaxableDividendsCents += amt
		}
	}

	// Trailing cash flow annualized from active months (1..12)
	var totalInc, totalExp int64
	activeMonths := make(map[string]bool)
	for _, t := range postedTxns {
		if t.Type == "transfer" || t.Type == "investment" || t.IsExcludedFromBudget {
			continue
		}
		if len(t.Date) >= 7 {
			activeMonths[t.Date[:7]] = true
		}
		if t.AmountCents > 0 {
			totalInc += t.AmountCents
		} else if t.AmountCents < 0 {
			totalExp += -t.AmountCents
		}
	}
	monthCount := len(activeMonths)
	if monthCount > 12 {
		monthCount = 12
	}
	snap.ActiveHistoryMonths = monthCount
	if monthCount > 0 {
		scale := 12.0 / float64(monthCount)
		snap.AnnualizedIncomeCents = int64(math.Round(float64(totalInc) * scale))
		snap.AnnualizedExpenseCents = int64(math.Round(float64(totalExp) * scale))
		snap.AnnualizedSavingsCents = snap.AnnualizedIncomeCents - snap.AnnualizedExpenseCents
		if snap.AnnualizedIncomeCents > 0 {
			snap.SavingsRatePct = math.Round((float64(snap.AnnualizedSavingsCents)/float64(snap.AnnualizedIncomeCents))*1000) / 10
		}
	}

	// Collect all tracked mortgages/loans (including accounts without saved terms so UI can prompt "Add APR")
	var bestLoanBal int64
	snap.Mortgages = make([]retirement.MortgageSummary, 0)
	for _, ln := range loanAccounts {
		subLower := strings.ToLower(ln.Subtype)
		if !linkedLoanIDs[ln.ID] && !strings.Contains(subLower, "mortgage") && !strings.Contains(subLower, "loan") {
			continue
		}
		absBal := ln.CurrentBalanceCents
		if absBal < 0 {
			absBal = -absBal
		}
		if absBal <= 0 {
			continue
		}
		ownPct := ln.OwnershipPct
		if ownPct <= 0 || ownPct > 100 {
			ownPct = 100
		}
		scaleOwn := ownPct / 100.0
		ms := retirement.MortgageSummary{
			AccountID:        ln.ID,
			Name:             ln.Name,
			BalanceCents:     int64(math.Round(float64(absBal) * scaleOwn)),
			FullBalanceCents: absBal,
			OwnershipPct:     ownPct,
		}

		prof, saved, err := s.mortgage.GetProfile(ctx, ln.ID)
		if err == nil && saved {
			ms.HasSavedTerms = true
			ms.InterestRatePct = prof.InterestRatePct
			ms.OriginationDate = prof.OriginationDate
			ms.MaturityDate = prof.MaturityDate
			remMonths := prof.EffectiveRemainingMonths(now)
			if remMonths <= 0 && prof.RemainingMonths > 0 {
				remMonths = prof.RemainingMonths
			}
			ms.RemainingMonths = remMonths

			pmt := prof.MonthlyPICents
			if pmt <= 0 && prof.InterestRatePct > 0 && remMonths > 0 {
				pmt = standardAmortPaymentCents(absBal, prof.InterestRatePct, remMonths)
			}
			effMonths := remMonths
			if prof.ExtraMonthlyCents > 0 && pmt > 0 {
				if m, _, ok := mortgage.SimulateAmortization(absBal, prof.InterestRatePct, pmt+prof.ExtraMonthlyCents, max(remMonths, 600)); ok && m > 0 {
					effMonths = m
				}
			}
			effYears := 0
			if effMonths > 0 {
				effYears = int(math.Ceil(float64(effMonths) / 12.0))
			}
			ms.MonthlyPICents = int64(math.Round(float64(pmt) * scaleOwn))
			ms.MonthlyPMICents = int64(math.Round(float64(prof.MonthlyPMICents) * scaleOwn))
			ms.MonthlyEscrowCents = int64(math.Round(float64(prof.MonthlyEscrowCents) * scaleOwn))
			ms.ExtraMonthlyCents = int64(math.Round(float64(prof.ExtraMonthlyCents) * scaleOwn))
			ms.EffectivePayoffYears = effYears
			if effYears > 0 {
				ms.PayoffYear = now.Year() + effYears
			}

			if absBal > bestLoanBal && effYears > 0 {
				bestLoanBal = absBal
				snap.MortgageMonthlyPICents = ms.MonthlyPICents
				snap.MortgagePayoffYears = effYears
				snap.MortgageAccountName = ln.Name
			}
		}
		snap.Mortgages = append(snap.Mortgages, ms)
	}

	return snap, nil
}

func standardAmortPaymentCents(principalCents int64, annualRatePct float64, months int) int64 {
	if principalCents <= 0 || months <= 0 {
		return 0
	}
	r := (annualRatePct / 100.0) / 12.0
	if r <= 0 {
		return int64(math.Round(float64(principalCents) / float64(months)))
	}
	pow := math.Pow(1.0+r, float64(months))
	return int64(math.Round(float64(principalCents) * (r * pow) / (pow - 1.0)))
}
