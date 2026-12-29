package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"money/internal/domain"
	"money/internal/networth"
	"money/internal/store"
)

const allocationTargetsKey = "allocation_targets"

func (s *Server) handleGetPortfolio(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	var totalInvAccounts int64
	for _, a := range accounts {
		if a.Type == "investment" {
			totalInvAccounts += a.CurrentBalanceCents
		}
	}

	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load holdings")
		return
	}

	var totalHoldings, totalCost, totalGain int64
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
		if h.CostBasisCents != nil {
			totalCost += *h.CostBasisCents
			gain := h.MarketValueCents - *h.CostBasisCents
			totalGain += gain
			h.UnrealizedGainCents = &gain
			if *h.CostBasisCents > 0 {
				pct := math.Round((float64(gain)/float64(*h.CostBasisCents))*1000) / 10
				h.UnrealizedGainPct = &pct
			}
		}
		byAssetClass[h.AssetClass] += h.MarketValueCents
		bySecType[h.SecurityType] += h.MarketValueCents
		byTaxBucket[classifyTaxBucket(h.AccountSubtype)] += h.MarketValueCents
	}

	divs, err := s.store.MonthlyInvestmentIncome(ctx, 12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load dividend income")
		return
	}
	activity, err := s.store.ListInvestmentTransactions(ctx, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load investment activity")
		return
	}

	targets := make(map[string]float64)
	if rawTargets, err := s.store.GetAppSetting(ctx, allocationTargetsKey); err == nil && rawTargets != "" {
		_ = json.Unmarshal([]byte(rawTargets), &targets)
	}

	invAccounts := make([]domain.Account, 0)
	sumByAcc := make(map[string]*domain.InvestmentAccountSummary)
	for _, a := range accounts {
		if a.Type != "investment" {
			continue
		}
		invAccounts = append(invAccounts, a)
		tb := taxBucketLabel(classifyTaxBucket(a.Subtype))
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
	accountSummaries := make([]domain.InvestmentAccountSummary, 0, len(sumByAcc))
	for _, a := range invAccounts {
		if sm, ok := sumByAcc[a.ID]; ok {
			accountSummaries = append(accountSummaries, *sm)
		}
	}

	portfolioHistory := make([]domain.DailyBalancePoint, 0)
	if snaps, err := s.store.ListAllBalanceSnapshots(ctx); err == nil && len(invAccounts) > 0 {
		nwHist := networth.BuildHistory(invAccounts, snaps, "6M", domain.TodayISO())
		portfolioHistory = make([]domain.DailyBalancePoint, 0, len(nwHist.Series))
		for _, pt := range nwHist.Series {
			portfolioHistory = append(portfolioHistory, domain.DailyBalancePoint{
				Date:         pt.Date,
				BalanceCents: pt.InvestmentsCents,
			})
		}
	}

	writeJSON(w, http.StatusOK, domain.PortfolioSummary{
		TotalHoldingsValueCents:      totalHoldings,
		TotalInvestmentAccountsCents: totalInvAccounts,
		TotalCostBasisCents:          totalCost,
		TotalUnrealizedGainCents:     totalGain,
		Holdings:                     holdings,
		AllocationByAssetClass:       buildSlices(byAssetClass, totalHoldings, assetClassLabel),
		AllocationBySecurityType:     buildSlices(bySecType, totalHoldings, secTypeLabel),
		AllocationByTaxBucket:        buildSlices(byTaxBucket, totalHoldings, taxBucketLabel),
		AllocationTargets:            targets,
		PortfolioHistory:             portfolioHistory,
		AccountSummaries:             accountSummaries,
		MonthlyDividends:             divs,
		RecentActivity:               activity,
	})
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
	raw, err := json.Marshal(clean)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed encoding targets")
		return
	}
	if err := s.store.SetAppSetting(r.Context(), allocationTargetsKey, string(raw)); err != nil {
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
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) handleDeleteHolding(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteHoldingSnapshot(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "holding not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete holding")
		return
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
	default:
		return "Other"
	}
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
