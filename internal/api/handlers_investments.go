package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"money/internal/domain"
	"money/internal/networth"
	"money/internal/providers"
	"money/internal/store"
)

const (
	allocationTargetsKey  = "allocation_targets"
	costBasisOverridesKey = "holding_cost_basis_overrides_v1"
)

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

	overrides := make(map[string]int64)
	if rawOv, err := s.store.GetAppSetting(ctx, costBasisOverridesKey); err == nil && rawOv != "" {
		_ = json.Unmarshal([]byte(rawOv), &overrides)
	}

	var totalHoldings, totalTrackedMV, totalCost, totalGain int64
	var missingCBCount int
	for _, h := range holdings {
		totalHoldings += h.MarketValueCents
	}

	byAssetClass := make(map[string]int64)
	bySecType := make(map[string]int64)
	byTaxBucket := make(map[string]int64)
	reclassified := make(map[string]string)

	for i := range holdings {
		h := &holdings[i]
		// Automatically reclassify previously unclassified securities when smarter rules match.
		if h.AssetClass == "" || h.AssetClass == "unclassified" {
			if cls := providers.ClassifyAssetClass(h.Ticker, h.SecurityName, h.SecurityType); cls != "" && cls != "unclassified" {
				h.AssetClass = cls
				reclassified[h.SecurityID] = cls
			}
		}

		if totalHoldings > 0 {
			h.WeightPct = math.Round((float64(h.MarketValueCents)/float64(totalHoldings))*1000) / 10
		}

		// Cost basis precedence: manual override > provider/manual snapshot > cash par > missing
		ovKey := h.AccountID + ":" + h.SecurityID
		if ovCents, ok := overrides[ovKey]; ok && ovCents > 0 {
			cb := ovCents
			h.CostBasisCents = &cb
			h.CostBasisSource = "manual_override"
		} else if h.CostBasisCents != nil && *h.CostBasisCents > 0 {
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
			if h.MarketValueCents > 100 {
				missingCBCount++
			}
		}

		if h.CostBasisCents != nil {
			totalTrackedMV += h.MarketValueCents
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

	// Persist improved classifications best-effort so future queries stay clean.
	for secID, cls := range reclassified {
		_ = s.store.UpdateSecurityClassification(ctx, secID, cls, "")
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
	oneYearAgo := time.Now().UTC().AddDate(-1, 0, 0).Format("2006-01-02")
	trailingTxns, _ := s.store.ListInvestmentTransactionsSince(ctx, oneYearAgo)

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
		nwHist := networth.BuildHistory(invAccounts, snaps, histRange, domain.TodayISO())
		portfolioHistory = make([]domain.DailyBalancePoint, 0, len(nwHist.Series))
		for _, pt := range nwHist.Series {
			portfolioHistory = append(portfolioHistory, domain.DailyBalancePoint{
				Date:         pt.Date,
				BalanceCents: pt.InvestmentsCents,
			})
		}
	}

	analytics := buildInvestmentAnalytics(holdings, trailingTxns, totalHoldings, totalTrackedMV, totalCost, totalGain, missingCBCount)

	writeJSON(w, http.StatusOK, domain.PortfolioSummary{
		TotalHoldingsValueCents:      totalHoldings,
		TotalInvestmentAccountsCents: totalInvAccounts,
		TotalCostBasisCents:          totalCost,
		TotalUnrealizedGainCents:     totalGain,
		HistoryRange:                 histRange,
		Holdings:                     holdings,
		AllocationByAssetClass:       buildSlices(byAssetClass, totalHoldings, assetClassLabel),
		AllocationBySecurityType:     buildSlices(bySecType, totalHoldings, secTypeLabel),
		AllocationByTaxBucket:        buildSlices(byTaxBucket, totalHoldings, taxBucketLabel),
		AllocationTargets:            targets,
		PortfolioHistory:             portfolioHistory,
		AccountSummaries:             accountSummaries,
		MonthlyDividends:             divs,
		RecentActivity:               activity,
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
	overrides := make(map[string]int64)
	if rawOv, err := s.store.GetAppSetting(r.Context(), costBasisOverridesKey); err == nil && rawOv != "" {
		_ = json.Unmarshal([]byte(rawOv), &overrides)
	}
	key := req.AccountID + ":" + req.SecurityID
	if req.CostBasisCents == nil || *req.CostBasisCents == 0 {
		delete(overrides, key)
	} else {
		if _, exists := overrides[key]; !exists && len(overrides) >= 500 {
			writeError(w, http.StatusConflict, "cost basis override limit reached")
			return
		}
		overrides[key] = *req.CostBasisCents
	}
	raw, err := json.Marshal(overrides)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed encoding cost basis overrides")
		return
	}
	if err := s.store.SetAppSetting(r.Context(), costBasisOverridesKey, string(raw)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving cost basis override")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": key, "cost_basis_cents": req.CostBasisCents})
}

func buildInvestmentAnalytics(
	holdings []domain.HoldingView,
	trailingTxns []domain.InvestmentTransactionView,
	totalHoldings, totalTrackedMV, totalCost, totalGain int64,
	missingCBCount int,
) domain.InvestmentAnalytics {
	out := domain.InvestmentAnalytics{
		TotalTrackedMarketValueCents: totalTrackedMV,
		MissingCostBasisCount:        missingCBCount,
		PositionsByTicker:            make([]domain.AggregatedPosition, 0),
		TaxLossCandidates:            make([]domain.TaxLossCandidate, 0),
		DividendsByHolding:           make([]domain.HoldingIncomeSummary, 0),
		TaxLocationInsights:          make([]domain.TaxLocationInsight, 0),
		Concentration:                domain.ConcentrationMetrics{Alerts: make([]string, 0)},
	}
	if totalHoldings > 0 {
		out.CostBasisCoveragePct = math.Round((float64(totalTrackedMV)/float64(totalHoldings))*1000) / 10
	}
	if totalCost > 0 {
		out.TotalUnrealizedGainPct = math.Round((float64(totalGain)/float64(totalCost))*1000) / 10
	}

	// Trailing 12M investment transactions: flows, dividends, cap gains, RSUs.
	divBySecKey := make(map[string]*domain.HoldingIncomeSummary)
	divByTickerOnly := make(map[string]int64)
	for _, tx := range trailingTxns {
		descLower := strings.ToLower(tx.Description)
		absAmt := tx.AmountCents
		if absAmt < 0 {
			absAmt = -absAmt
		}
		if strings.Contains(descLower, "restricted stock") && tx.QuantityMicros > 0 {
			out.Trailing12MRSUSharesMicros += tx.QuantityMicros
		}
		if strings.Contains(descLower, "capital gain") {
			out.Trailing12MCapGainsDistCents += absAmt
		}
		switch tx.Subtype {
		case "dividend", "interest":
			out.Trailing12MDividendsCents += absAmt
			ticker := ""
			if tx.Ticker != nil {
				ticker = strings.ToUpper(strings.TrimSpace(*tx.Ticker))
			}
			secName := tx.Description
			if tx.SecurityName != nil && strings.TrimSpace(*tx.SecurityName) != "" {
				secName = strings.TrimSpace(*tx.SecurityName)
			}
			posKey := ticker
			if posKey == "" {
				posKey = strings.ToLower(secName)
			}
			rowKey := tx.AccountID + ":" + posKey
			sm, ok := divBySecKey[rowKey]
			if !ok {
				sm = &domain.HoldingIncomeSummary{
					Key:          rowKey,
					Ticker:       ticker,
					SecurityName: secName,
					AccountName:  tx.AccountName,
					LastPaidDate: tx.Date,
				}
				divBySecKey[rowKey] = sm
			}
			sm.Trailing12MCents += absAmt
			sm.PaymentCount++
			if tx.Date > sm.LastPaidDate {
				sm.LastPaidDate = tx.Date
			}
			if posKey != "" {
				divByTickerOnly[posKey] += absAmt
			}
		case "buy":
			out.Trailing12MBuysCents += absAmt
		case "sell":
			out.Trailing12MSellsCents += absAmt
		case "fee":
			out.Trailing12MFeesCents += absAmt
		}
	}
	out.Trailing12MNetFlowsCents = out.Trailing12MBuysCents - out.Trailing12MSellsCents
	out.ProjectedAnnualIncomeCents = out.Trailing12MDividendsCents
	if totalHoldings > 0 && out.Trailing12MDividendsCents > 0 {
		out.TrailingPortfolioYieldPct = math.Round((float64(out.Trailing12MDividendsCents)/float64(totalHoldings))*10000) / 100
	}
	if totalCost > 0 && out.Trailing12MDividendsCents > 0 {
		out.PortfolioYieldOnCostPct = math.Round((float64(out.Trailing12MDividendsCents)/float64(totalCost))*10000) / 100
	}

	// Aggregate positions by ticker/security across accounts + tax-loss candidates + location checks.
	type posAgg struct {
		pos          domain.AggregatedPosition
		accounts     map[string]bool
		trackedCB    int64
		hasCB        bool
		trackedMVFor int64
	}
	posMap := make(map[string]*posAgg)
	var taxableBondsCents, taxableCashCents, rothEquityCents, totalSingleStockCents, cashCents, unclassCents int64

	for _, h := range holdings {
		ticker := ""
		if h.Ticker != nil {
			ticker = strings.ToUpper(strings.TrimSpace(*h.Ticker))
		}
		key := ticker
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(h.SecurityName))
		}
		pa, ok := posMap[key]
		if !ok {
			pa = &posAgg{
				pos: domain.AggregatedPosition{
					Key:          key,
					Ticker:       ticker,
					SecurityName: h.SecurityName,
					AssetClass:   h.AssetClass,
					SecurityType: h.SecurityType,
				},
				accounts: make(map[string]bool),
			}
			posMap[key] = pa
		}
		pa.accounts[h.AccountID] = true
		pa.pos.QuantityMicros += h.QuantityMicros
		pa.pos.MarketValueCents += h.MarketValueCents
		if h.CostBasisCents != nil && *h.CostBasisCents > 0 {
			pa.hasCB = true
			pa.trackedCB += *h.CostBasisCents
			pa.trackedMVFor += h.MarketValueCents
		}

		// Attach holding MV & cost basis to dividend summaries if matching account/security
		rowKey := h.AccountID + ":" + key
		if sm, ok := divBySecKey[rowKey]; ok {
			sm.MarketValueCents += h.MarketValueCents
			if h.MarketValueCents > 0 {
				sm.TrailingYieldPct = math.Round((float64(sm.Trailing12MCents)/float64(sm.MarketValueCents))*10000) / 100
			}
			if h.CostBasisCents != nil && *h.CostBasisCents > 0 {
				sm.YieldOnCostPct = math.Round((float64(sm.Trailing12MCents)/float64(*h.CostBasisCents))*10000) / 100
			}
		}

		if h.AssetClass == "cash" || h.SecurityType == "cash" {
			cashCents += h.MarketValueCents
		}
		if h.AssetClass == "" || h.AssetClass == "unclassified" {
			unclassCents += h.MarketValueCents
		}
		if h.SecurityType == "equity" {
			totalSingleStockCents += h.MarketValueCents
		}

		tb := classifyTaxBucket(h.AccountSubtype)
		if tb == "taxable" {
			if h.AssetClass == "fixed_income" || h.SecurityType == "bond" {
				taxableBondsCents += h.MarketValueCents
			}
			if h.AssetClass == "cash" || h.SecurityType == "cash" {
				taxableCashCents += h.MarketValueCents
			}
		} else if tb == "roth" && (h.AssetClass == "us_equity" || h.AssetClass == "intl_equity") {
			rothEquityCents += h.MarketValueCents
		}

		// Tax-loss harvesting candidates: unrealized loss > $100
		if h.CostBasisCents != nil && h.UnrealizedGainCents != nil && *h.UnrealizedGainCents < -10000 {
			loss := -*h.UnrealizedGainCents
			lossPct := 0.0
			if *h.CostBasisCents > 0 {
				lossPct = math.Round((float64(loss)/float64(*h.CostBasisCents))*1000) / 10
			}
			taxable := tb == "taxable"
			estSavings := int64(0)
			if taxable {
				estSavings = int64(math.Round(float64(loss) * 0.24))
			}
			out.TaxLossCandidates = append(out.TaxLossCandidates, domain.TaxLossCandidate{
				AccountID:            h.AccountID,
				AccountName:          h.AccountName,
				TaxBucket:            taxBucketLabel(tb),
				SecurityID:           h.SecurityID,
				Ticker:               ticker,
				SecurityName:         h.SecurityName,
				Taxable:              taxable,
				MarketValueCents:     h.MarketValueCents,
				CostBasisCents:       *h.CostBasisCents,
				UnrealizedLossCents:  loss,
				LossPct:              lossPct,
				EstTaxSavings24Cents: estSavings,
			})
		}
	}

	for _, pa := range posMap {
		p := pa.pos
		p.AccountCount = len(pa.accounts)
		if totalHoldings > 0 {
			p.WeightPct = math.Round((float64(p.MarketValueCents)/float64(totalHoldings))*1000) / 10
		}
		if pa.hasCB {
			cb := pa.trackedCB
			gain := pa.trackedMVFor - cb
			p.CostBasisCents = &cb
			p.UnrealizedGainCents = &gain
			if cb > 0 {
				pct := math.Round((float64(gain)/float64(cb))*1000) / 10
				p.UnrealizedGainPct = &pct
			}
		}
		if div := divByTickerOnly[p.Key]; div > 0 {
			p.Trailing12MDividendsCents = div
			if p.MarketValueCents > 0 {
				p.TrailingYieldPct = math.Round((float64(div)/float64(p.MarketValueCents))*10000) / 100
			}
			if p.CostBasisCents != nil && *p.CostBasisCents > 0 {
				p.YieldOnCostPct = math.Round((float64(div)/float64(*p.CostBasisCents))*10000) / 100
			}
		}
		out.PositionsByTicker = append(out.PositionsByTicker, p)
	}
	sort.Slice(out.PositionsByTicker, func(i, j int) bool {
		return out.PositionsByTicker[i].MarketValueCents > out.PositionsByTicker[j].MarketValueCents
	})
	sort.Slice(out.TaxLossCandidates, func(i, j int) bool {
		if out.TaxLossCandidates[i].Taxable != out.TaxLossCandidates[j].Taxable {
			return out.TaxLossCandidates[i].Taxable
		}
		return out.TaxLossCandidates[i].UnrealizedLossCents > out.TaxLossCandidates[j].UnrealizedLossCents
	})
	for _, sm := range divBySecKey {
		out.DividendsByHolding = append(out.DividendsByHolding, *sm)
	}
	sort.Slice(out.DividendsByHolding, func(i, j int) bool {
		return out.DividendsByHolding[i].Trailing12MCents > out.DividendsByHolding[j].Trailing12MCents
	})

	// Concentration metrics & actionable alerts
	cm := domain.ConcentrationMetrics{
		CashDragCents:     cashCents,
		UnclassifiedCents: unclassCents,
		Alerts:            make([]string, 0),
	}
	if totalHoldings > 0 {
		cm.CashDragPct = math.Round((float64(cashCents)/float64(totalHoldings))*1000) / 10
		cm.UnclassifiedPct = math.Round((float64(unclassCents)/float64(totalHoldings))*1000) / 10
		cm.SingleStockWeightPct = math.Round((float64(totalSingleStockCents)/float64(totalHoldings))*1000) / 10
		for i, p := range out.PositionsByTicker {
			if i == 0 {
				lbl := p.SecurityName
				if p.Ticker != "" {
					lbl = p.Ticker
				}
				cm.TopHoldingLabel = lbl
				cm.TopHoldingPct = p.WeightPct
			}
			if i < 3 {
				cm.Top3WeightPct = math.Round((cm.Top3WeightPct+p.WeightPct)*10) / 10
			}
			if i < 5 {
				cm.Top5WeightPct = math.Round((cm.Top5WeightPct+p.WeightPct)*10) / 10
			}
		}
		if cm.SingleStockWeightPct >= 10 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("Single-stock exposure is %.1f%% of your portfolio (consider trimming below 10%% for diversification).", cm.SingleStockWeightPct))
		}
		if cm.CashDragPct >= 10 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("Cash & money market funds make up %.1f%% of investments — confirm if earmarked for near-term goals.", cm.CashDragPct))
		}
		if cm.UnclassifiedPct > 0.5 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("%.1f%% of holdings are unclassified — assign asset classes in the Holdings tab.", cm.UnclassifiedPct))
		}
		if missingCBCount > 0 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("%d holding%s lack provider cost basis (e.g. RSU awards or 401k trusts) — add manual basis in Holdings.", missingCBCount, pluralS(missingCBCount)))
		}
	}
	out.Concentration = cm

	// Tax location insights
	if taxableBondsCents > 0 {
		out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
			Severity: "warning",
			Title:    "Bonds held in taxable brokerage",
			Detail:   fmt.Sprintf("%s in taxable fixed-income funds generate ordinary-income interest; holding bonds inside tax-deferred IRAs/401(k)s is generally more tax-efficient.", formatCompactUSD(taxableBondsCents)),
		})
	}
	if taxableCashCents >= 10000000 { // >= $100k
		out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
			Severity: "info",
			Title:    "Large cash sweep in taxable account",
			Detail:   fmt.Sprintf("%s sits in taxable money market/cash funds; compare state-tax-exempt Treasury ETFs/funds (like SGOV or VUSXX) if you live in a high-tax state.", formatCompactUSD(taxableCashCents)),
		})
	}
	if rothEquityCents > 0 {
		out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
			Severity: "info",
			Title:    "Growth equities placed in Roth",
			Detail:   fmt.Sprintf("%s of equities sit in tax-free Roth space, maximizing long-term tax-free compounding.", formatCompactUSD(rothEquityCents)),
		})
	}
	return out
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func formatCompactUSD(cents int64) string {
	d := float64(cents) / 100.0
	if d >= 1_000_000 {
		return fmt.Sprintf("$%.2fM", d/1_000_000)
	}
	if d >= 1_000 {
		return fmt.Sprintf("$%.1fk", d/1_000)
	}
	return fmt.Sprintf("$%.0f", d)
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
