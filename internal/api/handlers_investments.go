package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/domain"
	"cashcache/internal/investments"
	"cashcache/internal/marketdata"
	"cashcache/internal/networth"
	"cashcache/internal/providers"
	"cashcache/internal/store"
	"cashcache/internal/taxprofile"
)

const (
	allocationTargetsKey  = "allocation_targets"
	costBasisOverridesKey = "holding_cost_basis_overrides_v1"
)

func (s *Server) loadCostBasisOverrides(ctx context.Context) map[string]int64 {
	overrides, ok, err := store.GetSettingJSON[map[string]int64](ctx, s.store, costBasisOverridesKey)
	if err != nil || !ok || overrides == nil {
		return make(map[string]int64)
	}
	return overrides
}

// enrichHoldings normalizes asset classifications, optionally scales market values and cost basis
// by account ownership (when accByID is non-nil), resolves cost basis precedence, computes unrealized
// gains, and optionally attaches expense ratio/annual fee metadata (when expenseOverrides is non-nil).
// Returns a map of securityID -> newly inferred assetClass for best-effort persistence.
func enrichHoldings(holdings []domain.HoldingView, overrides map[string]int64, expenseOverrides, liveERCache map[string]float64, accByID map[string]domain.Account) map[string]string {
	reclassified := make(map[string]string)
	for i := range holdings {
		h := &holdings[i]
		acc, hasAcc := accByID[h.AccountID]
		scale := func(cents int64) int64 {
			if !hasAcc {
				return cents
			}
			return acc.ApplyOwnership(cents)
		}

		if hasAcc {
			h.MarketValueCents = scale(h.MarketValueCents)
		}

		// Automatically reclassify previously unclassified securities when smarter rules match.
		if h.AssetClass == "" || h.AssetClass == "unclassified" {
			if cls := providers.ClassifyAssetClass(h.Ticker, h.SecurityName, h.SecurityType); cls != "" && cls != "unclassified" {
				h.AssetClass = cls
				reclassified[h.SecurityID] = cls
			}
		}

		// Cost basis precedence: manual override > provider/manual snapshot > cash par > missing
		ovKey := h.AccountID + ":" + h.SecurityID
		if ovCents, ok := overrides[ovKey]; ok && ovCents >= 0 {
			cb := scale(ovCents)
			h.CostBasisCents = &cb
			h.CostBasisSource = "manual_override"
		} else if h.CostBasisCents != nil && (*h.CostBasisCents > 0 || (h.Source != "provider" && *h.CostBasisCents == 0)) {
			cb := scale(*h.CostBasisCents)
			h.CostBasisCents = &cb
			if h.Source == "provider" {
				h.CostBasisSource = "plaid"
			} else {
				h.CostBasisSource = "manual"
			}
		} else if h.SecurityType == "cash" || h.AssetClass == "cash" {
			cb := h.MarketValueCents
			h.CostBasisCents = &cb
			h.CostBasisSource = "cash_par"
		} else {
			h.CostBasisCents = nil
			h.CostBasisSource = "missing"
		}

		if h.CostBasisCents != nil {
			gain := h.MarketValueCents - *h.CostBasisCents
			h.UnrealizedGainCents = &gain
			if *h.CostBasisCents > 0 {
				pct := math.Round((float64(gain)/float64(*h.CostBasisCents))*1000) / 10
				h.UnrealizedGainPct = &pct
			}
		}

		if expenseOverrides != nil || liveERCache != nil {
			tickerStr := ""
			if h.Ticker != nil {
				tickerStr = strings.ToUpper(strings.TrimSpace(*h.Ticker))
			}
			if erPct, erSrc, erKnown := resolveExpenseRatio(h.SecurityID, tickerStr, h.SecurityType, h.AssetClass, expenseOverrides, liveERCache); erKnown {
				v := erPct
				h.ExpenseRatioPct = &v
				h.ExpenseRatioSource = erSrc
				if h.MarketValueCents > 0 {
					h.AnnualFeeCents = int64(math.Round(float64(h.MarketValueCents) * (erPct / 100.0)))
				}
			}
		}
	}
	return reclassified
}

func (s *Server) handleGetPortfolio(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	histRange := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("range")))
	switch histRange {
	case "3M", "6M", "1Y", "ALL":
	default:
		histRange = "6M"
	}

	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	var totalInvAccounts int64
	invAccByID := make(map[string]domain.Account)
	for _, a := range accounts {
		if domain.IsHoldingsAccount(a) {
			totalInvAccounts += a.ApplyOwnership(a.CurrentBalanceCents)
			invAccByID[a.ID] = a
		}
	}

	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load holdings")
		return
	}

	overrides := s.loadCostBasisOverrides(ctx)
	expenseOverrides := s.loadExpenseRatioOverrides(ctx)
	liveERCache := s.loadExpenseRatiosForHoldings(ctx, holdings, expenseOverrides, true)
	reclassified := enrichHoldings(holdings, overrides, expenseOverrides, liveERCache, invAccByID)

	var totalHoldings, totalTrackedMV, totalCost, totalGain int64
	var missingCBCount int
	for _, h := range holdings {
		totalHoldings += h.MarketValueCents
	}

	byAssetClass := make(map[string]int64)
	bySecType := make(map[string]int64)
	byTaxBucket := make(map[string]int64)

	for i := range holdings {
		h := &holdings[i]
		if totalHoldings > 0 {
			h.WeightPct = math.Round((float64(h.MarketValueCents)/float64(totalHoldings))*1000) / 10
		}
		if h.CostBasisSource == "missing" && h.MarketValueCents > 100 {
			missingCBCount++
		}
		if h.CostBasisCents != nil {
			totalTrackedMV += h.MarketValueCents
			totalCost += *h.CostBasisCents
			totalGain += h.MarketValueCents - *h.CostBasisCents
		}
		byAssetClass[h.AssetClass] += h.MarketValueCents
		bySecType[h.SecurityType] += h.MarketValueCents
		byTaxBucket[classifyTaxBucket(h.AccountSubtype)] += h.MarketValueCents
	}

	// Persist improved classifications best-effort so future queries stay clean.
	for secID, cls := range reclassified {
		_ = s.store.UpdateSecurityClassification(ctx, secID, cls, "")
	}

	divs, err := s.store.MonthlyInvestmentIncome(ctx, 12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load dividend income")
		return
	}
	now := time.Now().UTC()
	fifteenMonthsAgo := now.AddDate(0, -15, 0).Format("2006-01-02")
	prevYearStart := fmt.Sprintf("%04d-01-01", now.Year()-1)
	txnSince := fifteenMonthsAgo
	if prevYearStart < txnSince {
		txnSince = prevYearStart
	}
	allRecentTxns, _ := s.store.ListInvestmentTransactionsSince(ctx, txnSince)

	targets, okTargets, _ := store.GetSettingJSON[map[string]float64](ctx, s.store, allocationTargetsKey)
	if !okTargets || targets == nil {
		targets = make(map[string]float64)
	}

	var tp taxprofile.Profile
	var tpSaved bool
	if user, ok := auth.UserFromContext(ctx); ok {
		tp, tpSaved = s.loadTaxProfile(ctx, user.ID)
	} else {
		tp = taxprofile.DefaultProfile()
	}
	resolvedTax := taxprofile.Resolve(tp)

	holdingAccIDs := make(map[string]bool)
	for _, h := range holdings {
		holdingAccIDs[h.AccountID] = true
	}
	invAccounts := make([]domain.Account, 0)
	sumByAcc := make(map[string]*domain.InvestmentAccountSummary)
	for _, a := range accounts {
		if !domain.IsHoldingsAccount(a) && !holdingAccIDs[a.ID] {
			continue
		}
		invAccounts = append(invAccounts, a)
		tb := accountSummaryBucketLabel(a)
		sumByAcc[a.ID] = &domain.InvestmentAccountSummary{
			AccountID:      a.ID,
			AccountName:    a.Name,
			AccountSubtype: a.Subtype,
			TaxBucket:      tb,
			BalanceCents:   a.ApplyOwnership(a.CurrentBalanceCents),
		}
	}
	for _, h := range holdings {
		if sm, ok := sumByAcc[h.AccountID]; ok {
			sm.HoldingsValueCents += h.MarketValueCents
			if h.CostBasisCents != nil {
				sm.CostBasisCents += *h.CostBasisCents
				sm.UnrealizedGainCents += h.MarketValueCents - *h.CostBasisCents
			}
		}
	}
	for i := range invAccounts {
		a := &invAccounts[i]
		sm := sumByAcc[a.ID]
		if sm != nil && a.ConnectionID == nil && a.CurrentBalanceCents == 0 && sm.HoldingsValueCents > 0 {
			_, _ = s.store.RecordBalanceSnapshot(ctx, a.ID, domain.TodayISO(), sm.HoldingsValueCents, "manual")
			a.CurrentBalanceCents = sm.HoldingsValueCents
			ownedBal := a.ApplyOwnership(sm.HoldingsValueCents)
			sm.BalanceCents = ownedBal
			totalInvAccounts += ownedBal
		}
	}
	accountSummaries := make([]domain.InvestmentAccountSummary, 0, len(sumByAcc))
	for _, a := range invAccounts {
		if sm, ok := sumByAcc[a.ID]; ok {
			accountSummaries = append(accountSummaries, *sm)
		}
	}

	portfolioHistory := make([]domain.DailyBalancePoint, 0)
	if snaps, err := s.store.ListAllBalanceSnapshots(ctx); err == nil && len(invAccounts) > 0 {
		nwHist := networth.BuildHistory(invAccounts, snaps, histRange, domain.TodayISO())
		portfolioHistory = make([]domain.DailyBalancePoint, 0, len(nwHist.Series))
		for _, pt := range nwHist.Series {
			portfolioHistory = append(portfolioHistory, domain.DailyBalancePoint{
				Date:         pt.Date,
				BalanceCents: pt.InvestmentsCents + pt.OtherAssetsCents,
			})
		}
	}

	analytics := buildInvestmentAnalytics(
		holdings,
		allRecentTxns,
		totalHoldings,
		totalTrackedMV,
		totalCost,
		totalGain,
		missingCBCount,
		tp,
		resolvedTax,
		tpSaved,
		targets,
		expenseOverrides,
		liveERCache,
		now,
	)

	var portfolioXIRR *float64
	if totalHoldings > 0 && len(allRecentTxns) > 0 {
		flows := make([]investments.CashFlowPoint, 0, len(allRecentTxns)+1)
		for _, tx := range allRecentTxns {
			dt, err := time.Parse("2006-01-02", tx.Date)
			if err != nil {
				continue
			}
			amt := tx.AmountCents
			if amt == 0 {
				continue
			}
			sub := strings.ToLower(tx.Subtype)
			switch sub {
			case "buy", "contribution":
				if amt > 0 {
					amt = -amt
				}
				flows = append(flows, investments.CashFlowPoint{Date: dt, AmountCents: amt})
			case "sell", "dividend", "interest", "distribution":
				if amt < 0 {
					amt = -amt
				}
				flows = append(flows, investments.CashFlowPoint{Date: dt, AmountCents: amt})
			}
		}
		if len(flows) > 0 {
			flows = append(flows, investments.CashFlowPoint{Date: now, AmountCents: totalHoldings})
			if x, ok := investments.ComputeXIRR(flows); ok && x > -95 && x < 500 {
				portfolioXIRR = &x
			}
		}
	}

	writeJSON(w, http.StatusOK, domain.PortfolioSummary{
		TotalHoldingsValueCents:      totalHoldings,
		TotalInvestmentAccountsCents: totalInvAccounts,
		TotalCostBasisCents:          totalCost,
		TotalUnrealizedGainCents:     totalGain,
		PortfolioXIRRPct:             portfolioXIRR,
		HistoryRange:                 histRange,
		Holdings:                     holdings,
		AllocationByAssetClass:       buildSlices(byAssetClass, totalHoldings, assetClassLabel),
		AllocationBySecurityType:     buildSlices(bySecType, totalHoldings, secTypeLabel),
		AllocationByTaxBucket:        buildSlices(byTaxBucket, totalHoldings, taxBucketLabel),
		AllocationTargets:            targets,
		PortfolioHistory:             portfolioHistory,
		AccountSummaries:             accountSummaries,
		MonthlyDividends:             divs,
		Analytics:                    &analytics,
	})
}

func (s *Server) handleSetCostBasisOverride(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID      string `json:"account_id"`
		SecurityID     string `json:"security_id"`
		CostBasisCents *int64 `json:"cost_basis_cents"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.AccountID = strings.TrimSpace(req.AccountID)
	req.SecurityID = strings.TrimSpace(req.SecurityID)
	if req.AccountID == "" || req.SecurityID == "" {
		writeError(w, http.StatusBadRequest, "account_id and security_id are required")
		return
	}
	if req.CostBasisCents != nil && *req.CostBasisCents < 0 {
		writeError(w, http.StatusBadRequest, "cost_basis_cents cannot be negative")
		return
	}
	if _, err := s.store.GetAccount(r.Context(), req.AccountID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify account")
		return
	}

	s.costBasisMu.Lock()
	defer s.costBasisMu.Unlock()
	overrides := s.loadCostBasisOverrides(r.Context())
	key := req.AccountID + ":" + req.SecurityID
	if req.CostBasisCents == nil {
		delete(overrides, key)
	} else {
		if _, exists := overrides[key]; !exists && len(overrides) >= 500 {
			writeError(w, http.StatusConflict, "cost basis override limit reached")
			return
		}
		overrides[key] = *req.CostBasisCents
	}
	if err := store.SetSettingJSON(r.Context(), s.store, costBasisOverridesKey, overrides); err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving cost basis override")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": key, "cost_basis_cents": req.CostBasisCents})
}

func (s *Server) loadExpenseRatioOverrides(ctx context.Context) map[string]float64 {
	overrides, ok, err := store.GetSettingJSON[map[string]float64](ctx, s.store, expenseRatioOverridesKey)
	if err != nil || !ok || overrides == nil {
		return make(map[string]float64)
	}
	return overrides
}

func (s *Server) loadExpenseRatiosForHoldings(ctx context.Context, holdings []domain.HoldingView, overrides map[string]float64, allowLiveFetch bool) map[string]float64 {
	if s.marketData == nil {
		return map[string]float64{}
	}
	if !s.loadExternalServicesPrefs(ctx).ExpenseRatiosEnabled {
		return map[string]float64{}
	}
	liveCache := s.marketData.LoadExpenseRatioCache(ctx)
	if !allowLiveFetch || !s.marketData.Enabled() || len(holdings) == 0 {
		return liveCache
	}
	missing := make([]string, 0)
	seen := make(map[string]bool)
	for _, h := range holdings {
		if h.SecurityType == "cash" || h.AssetClass == "cash" || h.SecurityType == "equity" || h.SecurityType == "crypto" || h.SecurityType == "commodity" || h.Ticker == nil {
			continue
		}
		tUpper := strings.ToUpper(strings.TrimSpace(*h.Ticker))
		if tUpper == "" || seen[tUpper] {
			continue
		}
		if _, ok := overrides[h.SecurityID]; ok {
			continue
		}
		if _, ok := overrides[tUpper]; ok {
			continue
		}
		if _, ok := liveCache[tUpper]; ok {
			continue
		}
		if _, ok := builtinExpenseRatios[tUpper]; ok {
			continue
		}
		seen[tUpper] = true
		missing = append(missing, tUpper)
	}
	if len(missing) == 0 {
		return liveCache
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.marketData.EnsureExpenseRatios(fetchCtx, missing, false)
}

func (s *Server) handleSetExpenseRatioOverride(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SecurityID      string   `json:"security_id"`
		Ticker          string   `json:"ticker"`
		ExpenseRatioPct *float64 `json:"expense_ratio_pct"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	secID := strings.TrimSpace(req.SecurityID)
	tUpper := strings.ToUpper(strings.TrimSpace(req.Ticker))
	if secID == "" && tUpper == "" {
		writeError(w, http.StatusBadRequest, "security_id or ticker is required")
		return
	}
	if req.ExpenseRatioPct != nil {
		v := *req.ExpenseRatioPct
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 5.0 {
			writeError(w, http.StatusBadRequest, "expense_ratio_pct must be between 0 and 5.0")
			return
		}
	}

	s.expenseRatioMu.Lock()
	defer s.expenseRatioMu.Unlock()

	overrides := s.loadExpenseRatioOverrides(r.Context())
	key := tUpper
	if secID != "" {
		key = secID
	}
	if req.ExpenseRatioPct == nil {
		if secID != "" {
			delete(overrides, secID)
		}
		if tUpper != "" {
			delete(overrides, tUpper)
		}
	} else {
		val := math.Round(*req.ExpenseRatioPct*1000) / 1000
		if _, exists := overrides[key]; !exists && len(overrides) >= 500 {
			writeError(w, http.StatusConflict, "expense ratio override limit reached")
			return
		}
		overrides[key] = val
		if tUpper != "" && secID != "" {
			delete(overrides, tUpper)
		}
	}

	if err := store.SetSettingJSON(r.Context(), s.store, expenseRatioOverridesKey, overrides); err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving expense ratio override")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": key, "expense_ratio_pct": req.ExpenseRatioPct})
}

func resolveInvestmentDateRange(rng, startParam, endParam string, now time.Time) (normRange, startDate, endDate string) {
	now = now.UTC()
	rUpper := strings.ToUpper(strings.TrimSpace(rng))
	switch rUpper {
	case "1M":
		return "1M", now.AddDate(0, -1, 0).Format("2006-01-02"), ""
	case "3M":
		return "3M", now.AddDate(0, -3, 0).Format("2006-01-02"), ""
	case "6M":
		return "6M", now.AddDate(0, -6, 0).Format("2006-01-02"), ""
	case "YTD":
		return "YTD", fmt.Sprintf("%04d-01-01", now.Year()), ""
	case "1Y":
		return "1Y", now.AddDate(-1, 0, 0).Format("2006-01-02"), ""
	case "ALL":
		return "ALL", "", ""
	case "CUSTOM":
		return "CUSTOM", strings.TrimSpace(startParam), strings.TrimSpace(endParam)
	default:
		if strings.TrimSpace(startParam) != "" || strings.TrimSpace(endParam) != "" {
			return "CUSTOM", strings.TrimSpace(startParam), strings.TrimSpace(endParam)
		}
		return "1Y", now.AddDate(-1, 0, 0).Format("2006-01-02"), ""
	}
}

func summarizeInvestmentActivity(txns []domain.InvestmentTransactionView) domain.InvestmentActivitySummary {
	var sum domain.InvestmentActivitySummary
	sum.Count = len(txns)
	for _, tx := range txns {
		absAmt := tx.AmountCents
		if absAmt < 0 {
			absAmt = -absAmt
		}
		switch tx.Subtype {
		case "buy":
			sum.BuysCents += absAmt
		case "sell":
			sum.SellsCents += absAmt
		case "dividend":
			sum.DividendsCents += absAmt
		case "interest":
			sum.InterestCents += absAmt
		case "fee":
			sum.FeesCents += absAmt
		}
	}
	sum.NetFlowsCents = sum.BuysCents - sum.SellsCents
	return sum
}

func (s *Server) handleGetInvestmentActivity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now().UTC()
	_, startDate, endDate := resolveInvestmentDateRange(q.Get("range"), q.Get("start_date"), q.Get("end_date"), now)
	if startDate != "" {
		if err := domain.ValidateDateISO(startDate); err != nil {
			writeError(w, http.StatusBadRequest, "invalid start_date")
			return
		}
	}
	if endDate != "" {
		if err := domain.ValidateDateISO(endDate); err != nil {
			writeError(w, http.StatusBadRequest, "invalid end_date")
			return
		}
	}
	subtype := strings.ToLower(strings.TrimSpace(q.Get("subtype")))
	if subtype != "" && subtype != "all" {
		switch subtype {
		case "buy", "sell", "dividend", "interest", "fee", "tax", "transfer", "split", "other":
		default:
			writeError(w, http.StatusBadRequest, "invalid subtype")
			return
		}
	} else {
		subtype = ""
	}

	limit := 250
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		var parsed int
		if _, err := fmt.Sscanf(rawLimit, "%d", &parsed); err == nil && parsed > 0 {
			if parsed > 1000 {
				parsed = 1000
			}
			limit = parsed
		}
	}

	txns, err := s.store.ListFilteredInvestmentTransactions(r.Context(), domain.InvestmentTxnFilter{
		StartDate:  startDate,
		EndDate:    endDate,
		AccountID:  strings.TrimSpace(q.Get("account_id")),
		SecurityID: strings.TrimSpace(q.Get("security_id")),
		Ticker:     strings.TrimSpace(q.Get("ticker")),
		Subtype:    subtype,
		Limit:      limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load investment activity")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": txns,
		"summary":      summarizeInvestmentActivity(txns),
		"start_date":   startDate,
		"end_date":     endDate,
	})
}

func (s *Server) handleGetHoldingDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	secID := strings.TrimSpace(q.Get("security_id"))
	ticker := strings.ToUpper(strings.TrimSpace(q.Get("ticker")))
	accID := strings.TrimSpace(q.Get("account_id"))
	if secID == "" && ticker == "" {
		writeError(w, http.StatusBadRequest, "security_id or ticker is required")
		return
	}

	now := time.Now().UTC()
	rng, startDate, _ := resolveInvestmentDateRange(q.Get("range"), "", "", now)

	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load holdings")
		return
	}
	overrides := s.loadCostBasisOverrides(ctx)
	expenseOverrides := s.loadExpenseRatioOverrides(ctx)
	liveERCache := s.loadExpenseRatiosForHoldings(ctx, holdings, expenseOverrides, true)
	enrichHoldings(holdings, overrides, expenseOverrides, liveERCache, nil)

	var totalPortfolioMV int64
	matched := make([]domain.HoldingView, 0)
	accBucketByID := make(map[string]string, len(holdings))

	for i := range holdings {
		h := holdings[i]
		totalPortfolioMV += h.MarketValueCents
		accBucketByID[h.AccountID] = classifyTaxBucket(h.AccountSubtype)

		hTicker := ""
		if h.Ticker != nil {
			hTicker = strings.ToUpper(strings.TrimSpace(*h.Ticker))
		}
		if accID != "" && h.AccountID != accID {
			continue
		}
		match := false
		if ticker != "" && accID == "" {
			match = hTicker == ticker
		} else if secID != "" {
			match = h.SecurityID == secID
		} else if ticker != "" {
			match = hTicker == ticker
		}
		if match {
			matched = append(matched, h)
		}
	}

	if len(matched) == 0 {
		writeError(w, http.StatusNotFound, "holding not found")
		return
	}

	for i := range matched {
		if totalPortfolioMV > 0 {
			matched[i].WeightPct = math.Round((float64(matched[i].MarketValueCents)/float64(totalPortfolioMV))*1000) / 10
		}
	}

	primary := matched[0]
	primaryTicker := ""
	if primary.Ticker != nil {
		primaryTicker = strings.ToUpper(strings.TrimSpace(*primary.Ticker))
	}
	if secID == "" {
		secID = primary.SecurityID
	}
	if ticker == "" {
		ticker = primaryTicker
	}

	var totalQty, totalMV, totalCB, totalCBTrackedMV, totalAnnFee int64
	hasCB := false
	for _, h := range matched {
		totalQty += h.QuantityMicros
		totalMV += h.MarketValueCents
		totalAnnFee += h.AnnualFeeCents
		if h.CostBasisCents != nil && *h.CostBasisCents >= 0 {
			hasCB = true
			totalCB += *h.CostBasisCents
			totalCBTrackedMV += h.MarketValueCents
		}
	}

	var priceMicros, avgCostMicros int64
	if totalQty > 0 {
		priceMicros = (totalMV * 10_000_000_000) / totalQty
		if hasCB {
			avgCostMicros = (totalCB * 10_000_000_000) / totalQty
		}
	} else {
		priceMicros = primary.PriceMicros
	}

	detail := domain.HoldingDetail{
		SecurityID:            secID,
		Ticker:                ticker,
		SecurityName:          primary.SecurityName,
		SecurityType:          primary.SecurityType,
		AssetClass:            primary.AssetClass,
		Range:                 rng,
		ExpenseRatioPct:       primary.ExpenseRatioPct,
		ExpenseRatioSource:    primary.ExpenseRatioSource,
		AnnualFeeCents:        totalAnnFee,
		QuantityMicros:        totalQty,
		PriceMicros:           priceMicros,
		AvgCostPerShareMicros: avgCostMicros,
		MarketValueCents:      totalMV,
		AccountBreakdown:      matched,
	}
	if totalPortfolioMV > 0 {
		detail.PortfolioWeightPct = math.Round((float64(totalMV)/float64(totalPortfolioMV))*1000) / 10
	}
	if hasCB {
		cb := totalCB
		gain := totalCBTrackedMV - totalCB
		detail.CostBasisCents = &cb
		detail.UnrealizedGainCents = &gain
		if totalCB > 0 {
			pct := math.Round((float64(gain)/float64(totalCB))*1000) / 10
			detail.UnrealizedGainPct = &pct
		}
	}

	snaps, err := s.store.ListHoldingSnapshots(ctx, secID, ticker, accID, startDate)
	if err != nil {
		snaps = []domain.HoldingSnapshotPoint{}
	}
	detail.Snapshots = snaps
	if len(snaps) >= 2 {
		detail.PeriodStartValueCents = snaps[0].MarketValueCents
		detail.PeriodChangeCents = snaps[len(snaps)-1].MarketValueCents - snaps[0].MarketValueCents
		if snaps[0].MarketValueCents > 0 {
			detail.PeriodChangePct = math.Round((float64(detail.PeriodChangeCents)/float64(snaps[0].MarketValueCents))*1000) / 10
		}
	}

	allHoldingTxns, err := s.store.ListFilteredInvestmentTransactions(ctx, domain.InvestmentTxnFilter{
		AccountID:  accID,
		SecurityID: secID,
		Ticker:     ticker,
		Limit:      1000,
	})
	if err != nil {
		allHoldingTxns = []domain.InvestmentTransactionView{}
	}

	oneYearAgo := now.AddDate(-1, 0, 0).Format("2006-01-02")
	var allDivs, allFees, div12M int64
	divDates := make([]string, 0)
	periodActivity := make([]domain.InvestmentTransactionView, 0)
	for _, tx := range allHoldingTxns {
		absAmt := tx.AmountCents
		if absAmt < 0 {
			absAmt = -absAmt
		}
		if tx.Subtype == "dividend" || tx.Subtype == "interest" {
			allDivs += absAmt
			divDates = append(divDates, tx.Date)
			if tx.Date >= oneYearAgo {
				div12M += absAmt
			}
		}
		if tx.Subtype == "fee" {
			allFees += absAmt
		}
		if startDate == "" || tx.Date >= startDate {
			periodActivity = append(periodActivity, tx)
		}
	}
	detail.AllTimeDividendsCents = allDivs
	detail.AllTimeFeesCents = allFees
	detail.Trailing12MDivCents = div12M
	if detail.UnrealizedGainCents != nil {
		tot := *detail.UnrealizedGainCents + allDivs - allFees
		detail.TotalReturnCents = &tot
	}
	if totalMV > 0 && div12M > 0 {
		detail.TrailingYieldPct = math.Round((float64(div12M)/float64(totalMV))*10000) / 100
	}
	if hasCB && totalCB > 0 && div12M > 0 {
		detail.YieldOnCostPct = math.Round((float64(div12M)/float64(totalCB))*10000) / 100
	}
	detail.PaymentCadence, detail.NextEstPayDate = detectCadenceAndNextPay(divDates, now)
	detail.Activity = periodActivity
	detail.PeriodSummary = summarizeInvestmentActivity(periodActivity)

	thirtyDaysAgo := now.AddDate(0, 0, -30).Format("2006-01-02")
	if recentAll, err := s.store.ListInvestmentTransactionsSince(ctx, thirtyDaysAgo); err == nil {
		ws := checkWashSaleRisk(recentAll, accBucketByID, secID, ticker, now)
		detail.WashSaleRisk = ws.Risk
		detail.WashSaleInIRA = ws.InIRA
		detail.WashSaleDetails = ws.Details
		detail.WashSaleClearDate = ws.ClearDate
	}

	if ticker != "" {
		if px, err := s.store.ListMarketPrices(ctx, ticker, startDate); err == nil && len(px) > 0 {
			detail.PriceHistory = px
		}
	}

	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleLookupQuote(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFromRequest(r)
	if !s.quoteLookupLimiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many quote lookups; try again shortly")
		return
	}
	sym := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "symbol query parameter is required")
		return
	}
	secType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	if _, ok := marketdata.NormalizeMarketSymbol(sym, secType); !ok {
		writeError(w, http.StatusBadRequest, "invalid ticker symbol")
		return
	}
	q, err := s.marketData.LookupQuoteWithType(r.Context(), sym, secType)
	if err != nil {
		if errors.Is(err, marketdata.ErrSymbolNotFound) {
			writeError(w, http.StatusNotFound, "ticker symbol not found")
			return
		}
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleRefreshQuotes(w http.ResponseWriter, r *http.Request) {
	res, err := s.marketData.RefreshPortfolioAndBenchmarks(r.Context(), true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed refreshing market quotes")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetPortfolioBenchmark(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	benchSym := strings.TrimSpace(q.Get("benchmark"))
	rng := strings.TrimSpace(q.Get("range"))

	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	invAccByID := make(map[string]domain.Account)
	for _, a := range accounts {
		if a.Type == "investment" {
			invAccByID[a.ID] = a
		}
	}

	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load holdings")
		return
	}
	overrides := s.loadCostBasisOverrides(ctx)
	enrichHoldings(holdings, overrides, nil, nil, invAccByID)

	res, err := s.marketData.ComputeBenchmark(ctx, holdings, benchSym, rng)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed computing benchmark comparison")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func formatCompactUSD(cents int64) string {
	neg := cents < 0
	abs := math.Abs(float64(cents) / 100.0)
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

func (s *Server) handleSetAllocationTargets(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Targets map[string]float64 `json:"targets"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	allowed := map[string]bool{
		"us_equity":    true,
		"intl_equity":  true,
		"fixed_income": true,
		"cash":         true,
		"crypto":       true,
		"alternatives": true,
	}
	clean := make(map[string]float64)
	var sum float64
	for k, v := range req.Targets {
		if !allowed[k] {
			writeError(w, http.StatusBadRequest, "unsupported asset class target: "+k)
			return
		}
		if v < 0 || v > 100 {
			writeError(w, http.StatusBadRequest, "target percentages must be between 0 and 100")
			return
		}
		clean[k] = math.Round(v*10) / 10
		sum += clean[k]
	}
	if sum > 100.1 {
		writeError(w, http.StatusBadRequest, "target percentages cannot exceed 100%")
		return
	}
	if err := store.SetSettingJSON(r.Context(), s.store, allocationTargetsKey, clean); err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving targets")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": clean})
}

func (s *Server) handleCreateHolding(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID        string  `json:"account_id"`
		Ticker           *string `json:"ticker"`
		SecurityName     string  `json:"security_name"`
		SecurityType     string  `json:"security_type"`
		AssetClass       string  `json:"asset_class"`
		SnapshotDate     string  `json:"snapshot_date"`
		QuantityMicros   int64   `json:"quantity_micros"`
		PriceMicros      int64   `json:"price_micros"`
		MarketValueCents int64   `json:"market_value_cents"`
		CostBasisCents   *int64  `json:"cost_basis_cents"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.SecurityName = strings.TrimSpace(req.SecurityName)
	if req.AccountID == "" || req.SecurityName == "" {
		writeError(w, http.StatusBadRequest, "account_id and security_name are required")
		return
	}
	if req.SecurityType != "" && !domain.IsValidSecurityType(req.SecurityType) {
		writeError(w, http.StatusBadRequest, "invalid security_type")
		return
	}
	if req.AssetClass != "" && !domain.IsValidAssetClass(req.AssetClass) {
		writeError(w, http.StatusBadRequest, "invalid asset_class")
		return
	}
	if req.SnapshotDate != "" {
		if err := domain.ValidateDateISO(req.SnapshotDate); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.CostBasisCents != nil && *req.CostBasisCents < 0 {
		writeError(w, http.StatusBadRequest, "cost_basis_cents cannot be negative")
		return
	}
	acc, err := s.store.GetAccount(r.Context(), req.AccountID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify account")
		return
	}
	if domain.IsCryptoAccount(*acc) {
		req.SecurityType = "crypto"
		req.AssetClass = "crypto"
	} else {
		sub := strings.ToLower(strings.TrimSpace(acc.Subtype))
		if sub == "precious_metals" || sub == "metals" {
			if req.SecurityType == "" {
				req.SecurityType = "commodity"
			}
			if req.AssetClass == "" {
				req.AssetClass = "alternatives"
			}
		}
	}
	if req.MarketValueCents == 0 && req.PriceMicros > 0 && req.QuantityMicros > 0 {
		req.MarketValueCents = int64(math.Round((float64(req.QuantityMicros) * float64(req.PriceMicros)) / 1e10))
	}
	if req.Ticker != nil && (req.SecurityType == "crypto" || req.SecurityType == "commodity") {
		if norm, ok := marketdata.NormalizeMarketSymbol(*req.Ticker, req.SecurityType); ok {
			req.Ticker = &norm
		}
	}

	h, err := s.store.CreateManualHolding(r.Context(), domain.HoldingView{
		AccountID:        req.AccountID,
		Ticker:           req.Ticker,
		SecurityName:     req.SecurityName,
		SecurityType:     req.SecurityType,
		AssetClass:       req.AssetClass,
		SnapshotDate:     req.SnapshotDate,
		QuantityMicros:   req.QuantityMicros,
		PriceMicros:      req.PriceMicros,
		MarketValueCents: req.MarketValueCents,
		CostBasisCents:   req.CostBasisCents,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save holding")
		return
	}
	s.syncManualAccountBalanceFromHoldings(r.Context(), req.AccountID, h.SnapshotDate)
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) syncManualAccountBalanceFromHoldings(ctx context.Context, accountID, snapshotDate string) {
	acc, err := s.store.GetAccount(ctx, accountID)
	if err != nil || acc == nil || acc.ConnectionID != nil || !domain.IsHoldingsAccount(*acc) {
		return
	}
	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		return
	}
	var totalMV int64
	for _, h := range holdings {
		if h.AccountID == accountID {
			totalMV += h.MarketValueCents
		}
	}
	if snapshotDate == "" {
		snapshotDate = domain.TodayISO()
	}
	_, _ = s.store.RecordBalanceSnapshot(ctx, accountID, snapshotDate, totalMV, "manual")
}

func (s *Server) handleDeleteHolding(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var accountID string
	if holdings, err := s.store.ListLatestHoldings(r.Context()); err == nil {
		for _, h := range holdings {
			if h.ID == id {
				accountID = h.AccountID
				break
			}
		}
	}
	if err := s.store.DeleteHoldingSnapshot(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "holding not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete holding")
		return
	}
	if accountID != "" {
		s.syncManualAccountBalanceFromHoldings(r.Context(), accountID, domain.TodayISO())
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUpdateSecurity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		AssetClass   string `json:"asset_class"`
		SecurityType string `json:"security_type"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AssetClass != "" && !domain.IsValidAssetClass(req.AssetClass) {
		writeError(w, http.StatusBadRequest, "invalid asset_class")
		return
	}
	if req.SecurityType != "" && !domain.IsValidSecurityType(req.SecurityType) {
		writeError(w, http.StatusBadRequest, "invalid security_type")
		return
	}
	if err := s.store.UpdateSecurityClassification(r.Context(), id, req.AssetClass, req.SecurityType); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "security not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update security")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCreateInvestmentTxn(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID      string  `json:"account_id"`
		SecurityID     *string `json:"security_id"`
		Date           string  `json:"date"`
		Subtype        string  `json:"subtype"`
		QuantityMicros int64   `json:"quantity_micros"`
		PriceMicros    int64   `json:"price_micros"`
		FeesCents      int64   `json:"fees_cents"`
		AmountCents    int64   `json:"amount_cents"`
		Description    string  `json:"description"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Description = strings.TrimSpace(req.Description)
	if req.AccountID == "" || req.Description == "" {
		writeError(w, http.StatusBadRequest, "account_id and description are required")
		return
	}
	if req.Subtype == "" {
		req.Subtype = "dividend"
	}
	switch strings.ToLower(req.Subtype) {
	case "buy", "sell", "dividend", "interest", "fee", "tax", "transfer", "split", "other":
		req.Subtype = strings.ToLower(req.Subtype)
	default:
		writeError(w, http.StatusBadRequest, "invalid investment transaction subtype")
		return
	}
	if req.SecurityID != nil && *req.SecurityID == "" {
		req.SecurityID = nil
	}
	if req.Date != "" {
		if err := domain.ValidateDateISO(req.Date); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	txn := &domain.InvestmentTransactionView{
		AccountID:      req.AccountID,
		SecurityID:     req.SecurityID,
		Date:           req.Date,
		Subtype:        req.Subtype,
		QuantityMicros: req.QuantityMicros,
		PriceMicros:    req.PriceMicros,
		FeesCents:      req.FeesCents,
		AmountCents:    req.AmountCents,
		Currency:       "USD",
		Description:    req.Description,
	}
	if err := s.store.CreateManualInvestmentTransaction(r.Context(), txn); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create investment activity")
		return
	}
	writeJSON(w, http.StatusCreated, txn)
}

func buildSlices(m map[string]int64, total int64, labelFn func(string) string) []domain.AllocationSlice {
	out := make([]domain.AllocationSlice, 0, len(m))
	for k, v := range m {
		if v <= 0 {
			continue
		}
		var pct float64
		if total > 0 {
			pct = math.Round((float64(v)/float64(total))*1000) / 10
		}
		out = append(out, domain.AllocationSlice{
			Key:        k,
			Label:      labelFn(k),
			ValueCents: v,
			Pct:        pct,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ValueCents > out[j].ValueCents })
	return out
}

func classifyTaxBucket(subtype string) string {
	s := strings.ToLower(subtype)
	switch {
	case strings.Contains(s, "roth"):
		return "roth"
	case strings.Contains(s, "hsa"):
		return "hsa"
	case strings.Contains(s, "401k") || strings.Contains(s, "403b") || strings.Contains(s, "ira") || strings.Contains(s, "sep"):
		return "tax_deferred"
	default:
		return "taxable"
	}
}

func assetClassLabel(k string) string {
	switch k {
	case "us_equity":
		return "US Equity"
	case "intl_equity":
		return "International Equity"
	case "fixed_income":
		return "Fixed Income"
	case "cash":
		return "Cash"
	case "crypto":
		return "Crypto"
	case "alternatives":
		return "Alternatives"
	default:
		return "Unclassified"
	}
}

func secTypeLabel(k string) string {
	switch k {
	case "equity":
		return "Stock / Equity"
	case "etf":
		return "ETF"
	case "mutual_fund":
		return "Mutual Fund"
	case "bond":
		return "Bond"
	case "cash":
		return "Cash"
	case "crypto":
		return "Crypto"
	case "commodity":
		return "Precious Metal / Commodity"
	default:
		return "Other"
	}
}

func accountSummaryBucketLabel(a domain.Account) string {
	if domain.IsCryptoAccount(a) {
		return "Crypto · Taxable"
	}
	sub := strings.ToLower(strings.TrimSpace(a.Subtype))
	if sub == "precious_metals" || sub == "metals" {
		return "Precious Metals · Taxable"
	}
	return taxBucketLabel(classifyTaxBucket(a.Subtype))
}

func taxBucketLabel(k string) string {
	switch k {
	case "roth":
		return "Roth (Tax-Free)"
	case "hsa":
		return "HSA"
	case "tax_deferred":
		return "401(k) / Traditional IRA"
	default:
		return "Taxable Brokerage"
	}
}
