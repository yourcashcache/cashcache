package api

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cashcache/internal/domain"
)

type reportRange struct {
	months      int
	periodStart string
	endDate     string
	monthOrder  []string
}

func parseReportRange(r *http.Request) (reportRange, int, string) {
	now := time.Now().UTC()
	startParam := strings.TrimSpace(r.URL.Query().Get("start_date"))
	endParam := strings.TrimSpace(r.URL.Query().Get("end_date"))
	monthOrder := make([]string, 0)

	if startParam != "" || endParam != "" {
		if startParam == "" || endParam == "" {
			return reportRange{}, http.StatusBadRequest, "both start_date and end_date are required for custom range"
		}
		if err := domain.ValidateDateISO(startParam); err != nil {
			return reportRange{}, http.StatusBadRequest, "invalid start_date"
		}
		if err := domain.ValidateDateISO(endParam); err != nil {
			return reportRange{}, http.StatusBadRequest, "invalid end_date"
		}
		if startParam > endParam {
			return reportRange{}, http.StatusBadRequest, "start_date must be on or before end_date"
		}
		stDate, _ := time.Parse("2006-01-02", startParam)
		enDate, _ := time.Parse("2006-01-02", endParam)
		startMonth := time.Date(stDate.Year(), stDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		endMonth := time.Date(enDate.Year(), enDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		for cur := startMonth; !cur.After(endMonth); cur = cur.AddDate(0, 1, 0) {
			monthOrder = append(monthOrder, cur.Format("2006-01"))
			if len(monthOrder) > 60 {
				return reportRange{}, http.StatusBadRequest, "custom date range cannot exceed 60 months"
			}
		}
		if len(monthOrder) == 0 {
			monthOrder = append(monthOrder, startMonth.Format("2006-01"))
		}
		return reportRange{
			months:      len(monthOrder),
			periodStart: startParam,
			endDate:     endParam,
			monthOrder:  monthOrder,
		}, 0, ""
	}

	months := 6
	if raw := strings.TrimSpace(r.URL.Query().Get("months")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && (v == 1 || v == 3 || v == 6 || v == 12) {
			months = v
		}
	}
	endDate := now.Format("2006-01-02")
	curMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	startMonth := curMonthStart.AddDate(0, -(months - 1), 0)
	periodStart := startMonth.Format("2006-01-02")
	for i := 0; i < months; i++ {
		monthOrder = append(monthOrder, startMonth.AddDate(0, i, 0).Format("2006-01"))
	}
	return reportRange{
		months:      months,
		periodStart: periodStart,
		endDate:     endDate,
		monthOrder:  monthOrder,
	}, 0, ""
}

func (s *Server) loadPostedTxnsInRange(ctx context.Context, startDate, endDate string) ([]domain.Transaction, error) {
	const pageSize = 500
	const maxPages = 10
	txns := make([]domain.Transaction, 0)
	for page := 0; page < maxPages; page++ {
		batch, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			StartDate: startDate,
			EndDate:   endDate,
			Status:    "posted",
			Limit:     pageSize,
			Offset:    page * pageSize,
		})
		if err != nil {
			return nil, err
		}
		txns = append(txns, batch...)
		if len(batch) < pageSize {
			break
		}
	}
	return txns, nil
}

func (s *Server) handleCashFlowReport(w http.ResponseWriter, r *http.Request) {
	rng, errCode, errMsg := parseReportRange(r)
	if errCode != 0 {
		writeError(w, errCode, errMsg)
		return
	}
	ctx := r.Context()

	catColorByID := make(map[string]string)
	catNameByID := make(map[string]string)
	if groups, err := s.store.ListGroupsWithCategories(ctx); err == nil {
		for _, g := range groups {
			for _, c := range g.Categories {
				catColorByID[c.ID] = c.Color
				catNameByID[c.ID] = c.Name
			}
		}
	}

	txns, err := s.loadPostedTxnsInRange(ctx, rng.periodStart, rng.endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions for report")
		return
	}
	writeJSON(w, http.StatusOK, computeCashFlowReport(rng, txns, catColorByID, catNameByID))
}

func (s *Server) handleReportsAnalytics(w http.ResponseWriter, r *http.Request) {
	rng, errCode, errMsg := parseReportRange(r)
	if errCode != 0 {
		writeError(w, errCode, errMsg)
		return
	}
	ctx := r.Context()

	// Preceding equal-length window for period-over-period comparison.
	stDate, _ := time.Parse("2006-01-02", rng.periodStart)
	enDate, _ := time.Parse("2006-01-02", rng.endDate)
	spanDays := int(enDate.Sub(stDate).Hours()/24.0) + 1
	if spanDays < 1 {
		spanDays = 1
	}
	prevEnd := stDate.AddDate(0, 0, -1)
	prevStart := prevEnd.AddDate(0, 0, -(spanDays - 1))
	prevStartISO := prevStart.Format("2006-01-02")
	prevEndISO := prevEnd.Format("2006-01-02")

	var (
		groups   []domain.CategoryGroup
		txns     []domain.Transaction
		txnErr   error
		prevTxns []domain.Transaction
		rules    []domain.RecurringRule
		accounts []domain.Account
		holdings []domain.HoldingView
	)

	var wg sync.WaitGroup
	wg.Add(6)
	go func() {
		defer wg.Done()
		groups, _ = s.store.ListGroupsWithCategories(ctx)
	}()
	go func() {
		defer wg.Done()
		txns, txnErr = s.loadPostedTxnsInRange(ctx, rng.periodStart, rng.endDate)
	}()
	go func() {
		defer wg.Done()
		prevTxns, _ = s.loadPostedTxnsInRange(ctx, prevStartISO, prevEndISO)
	}()
	go func() {
		defer wg.Done()
		rules, _ = s.store.ListRecurringRules(ctx)
	}()
	go func() {
		defer wg.Done()
		accounts, _ = s.store.ListAccounts(ctx)
	}()
	go func() {
		defer wg.Done()
		holdings, _ = s.store.ListLatestHoldings(ctx)
	}()
	wg.Wait()

	if txnErr != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions for analytics")
		return
	}

	catColorByID := make(map[string]string)
	catNameByID := make(map[string]string)
	catGroupByID := make(map[string]string)
	for _, g := range groups {
		for _, c := range g.Categories {
			catColorByID[c.ID] = c.Color
			catNameByID[c.ID] = c.Name
			catGroupByID[c.ID] = g.Name
		}
	}

	// Helpers to resolve category info.
	resolveCat := func(cid, cname, ccolor *string) (string, string, string, string) {
		id := ""
		if cid != nil {
			id = *cid
		}
		if id == "" {
			return "uncategorized", "Uncategorized", "#64748b", "Other"
		}
		name := catNameByID[id]
		if name == "" && cname != nil && *cname != "" {
			name = *cname
		}
		if name == "" {
			name = "Other"
		}
		color := catColorByID[id]
		if color == "" && ccolor != nil && *ccolor != "" {
			color = *ccolor
		}
		if color == "" {
			color = "#64748b"
		}
		grp := catGroupByID[id]
		if grp == "" {
			grp = "Expenses"
		}
		return id, name, color, grp
	}

	// Build active expense recurring lookup & subscription audit.
	fixedNameTokens := make([]string, 0)
	subs := make([]domain.SubscriptionItem, 0)
	var monthlyRecTotal int64
	for _, rl := range rules {
		if !rl.IsActive || rl.Type != "expense" || rl.AmountCents >= 0 {
			continue
		}
		absAmt := -rl.AmountCents
		monthlyEq := recurringMonthlyEquiv(absAmt, rl.Frequency, rl.IntervalCount)
		annual := monthlyEq * 12
		monthlyRecTotal += monthlyEq
		if n := strings.ToLower(strings.TrimSpace(rl.Name)); n != "" {
			fixedNameTokens = append(fixedNameTokens, n)
		}
		subs = append(subs, domain.SubscriptionItem{
			RuleID:            rl.ID,
			Name:              rl.Name,
			AccountName:       rl.AccountName,
			Frequency:         rl.Frequency,
			AmountCents:       absAmt,
			MonthlyEquivCents: monthlyEq,
			AnnualizedCents:   annual,
			NextDueDate:       rl.NextDueDate,
		})
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i].MonthlyEquivCents > subs[j].MonthlyEquivCents })

	fixedCatNames := map[string]bool{
		"housing": true, "utilities": true, "insurance": true, "subscriptions": true,
		"internet": true, "phone": true, "mortgage": true, "rent": true, "debt": true,
	}

	// Unified single pass over current-window transactions for cash flow + analytics aggregates.
	cfAcc := newCashFlowAccumulator(rng, catColorByID, catNameByID)
	var curIncome, curExpense, fixedCents, discretionaryCents, housingCents int64
	incByCat := make(map[string]int64)
	expByCat := make(map[string]int64)
	expByCatName := make(map[string]string)
	expByCatColor := make(map[string]string)
	expByCatGroup := make(map[string]string)
	expByMonthCat := make(map[string]map[string]int64)
	dailyMap := make(map[string]*domain.DailySpendPoint)
	wdTotals := make([]int64, 7)
	wdCounts := make([]int, 7)
	catTxnAmts := make(map[string][]int64)
	var allExpAmts []int64
	tagMap := make(map[string]*domain.TagRollupRow)

	for _, t := range txns {
		if t.Type == "transfer" || t.Type == "investment" || t.IsExcludedFromBudget {
			continue
		}
		if len(t.Date) < 7 {
			continue
		}
		cfAcc.add(t)
		monthKey := t.Date[:7]

		// Tag rollups include both income & expense tagged items.
		for _, tg := range t.Tags {
			row, ok := tagMap[tg.ID]
			if !ok {
				row = &domain.TagRollupRow{TagID: tg.ID, TagName: tg.Name, TagColor: tg.Color}
				tagMap[tg.ID] = row
			}
			row.TxCount++
			if t.AmountCents > 0 {
				row.IncomeCents += t.AmountCents
			} else if t.AmountCents < 0 {
				row.ExpenseCents += -t.AmountCents
			}
			row.NetCents = row.IncomeCents - row.ExpenseCents
		}

		if t.AmountCents > 0 {
			curIncome += t.AmountCents
			_, cname, _, _ := resolveCat(t.CategoryID, t.CategoryName, t.CategoryColor)
			if cname == "Uncategorized" {
				cname = "Other Income"
			}
			incByCat[cname] += t.AmountCents
		} else if t.AmountCents < 0 {
			absAmt := -t.AmountCents
			curExpense += absAmt
			allExpAmts = append(allExpAmts, absAmt)

			dp, ok := dailyMap[t.Date]
			if !ok {
				dp = &domain.DailySpendPoint{Date: t.Date}
				dailyMap[t.Date] = dp
			}
			dp.AmountCents += absAmt
			dp.Count++

			if dt, err := time.Parse("2006-01-02", t.Date); err == nil {
				wd := int(dt.Weekday()) // 0=Sun..6=Sat
				wdTotals[wd] += absAmt
				wdCounts[wd]++
			}

			isFixed := t.RecurringRuleID != nil && *t.RecurringRuleID != ""
			if !isFixed {
				dnLower := strings.ToLower(t.DisplayName)
				for _, tok := range fixedNameTokens {
					if len(tok) >= 4 && strings.Contains(dnLower, tok) {
						isFixed = true
						break
					}
				}
			}

			recordSplit := func(cid, cname, ccolor, grp string, amt int64) {
				if amt <= 0 {
					return
				}
				expByCat[cid] += amt
				expByCatName[cid] = cname
				expByCatColor[cid] = ccolor
				expByCatGroup[cid] = grp
				if expByMonthCat[monthKey] == nil {
					expByMonthCat[monthKey] = make(map[string]int64)
				}
				expByMonthCat[monthKey][cid] += amt
				catTxnAmts[cid] = append(catTxnAmts[cid], amt)
				cnLow := strings.ToLower(cname)
				if cnLow == "housing" || strings.Contains(cnLow, "mortgage") || strings.Contains(cnLow, "rent") {
					housingCents += amt
				}
			}

			if len(t.Splits) > 0 {
				for _, sp := range t.Splits {
					if sp.AmountCents < 0 {
						cid, cname, ccolor, grp := resolveCat(sp.CategoryID, sp.CategoryName, nil)
						recordSplit(cid, cname, ccolor, grp, -sp.AmountCents)
						if !isFixed && fixedCatNames[strings.ToLower(cname)] {
							fixedCents += -sp.AmountCents
						} else if isFixed {
							fixedCents += -sp.AmountCents
						} else {
							discretionaryCents += -sp.AmountCents
						}
					}
				}
			} else {
				cid, cname, ccolor, grp := resolveCat(t.CategoryID, t.CategoryName, t.CategoryColor)
				recordSplit(cid, cname, ccolor, grp, absAmt)
				if isFixed || fixedCatNames[strings.ToLower(cname)] {
					fixedCents += absAmt
				} else {
					discretionaryCents += absAmt
				}
			}
		}
	}
	cashFlow := cfAcc.build()

	// Preceding window aggregation for Period Comparison
	var prevIncome, prevExpense int64
	prevExpByCat := make(map[string]int64)
	for _, t := range prevTxns {
		if t.Type == "transfer" || t.Type == "investment" || t.IsExcludedFromBudget {
			continue
		}
		if t.AmountCents > 0 {
			prevIncome += t.AmountCents
		} else if t.AmountCents < 0 {
			absAmt := -t.AmountCents
			prevExpense += absAmt
			if len(t.Splits) > 0 {
				for _, sp := range t.Splits {
					if sp.AmountCents < 0 {
						cid, cname, ccolor, _ := resolveCat(sp.CategoryID, sp.CategoryName, nil)
						prevExpByCat[cid] += -sp.AmountCents
						if _, ok := expByCatName[cid]; !ok {
							expByCatName[cid] = cname
							expByCatColor[cid] = ccolor
						}
					}
				}
			} else {
				cid, cname, ccolor, _ := resolveCat(t.CategoryID, t.CategoryName, t.CategoryColor)
				prevExpByCat[cid] += absAmt
				if _, ok := expByCatName[cid]; !ok {
					expByCatName[cid] = cname
					expByCatColor[cid] = ccolor
				}
			}
		}
	}

	// 1. Sankey DAG (unique node names guaranteed by prefix/suffix)
	sankey := buildSankeyFlow(incByCat, expByCat, expByCatName, expByCatColor, expByCatGroup, curIncome, curExpense)

	// 2. Period-over-Period Comparison & Movers
	seenCats := make(map[string]bool)
	for k := range expByCat {
		seenCats[k] = true
	}
	for k := range prevExpByCat {
		seenCats[k] = true
	}
	movers := make([]domain.CategoryMover, 0, len(seenCats))
	for cid := range seenCats {
		c := expByCat[cid]
		p := prevExpByCat[cid]
		d := c - p
		if c == 0 && p == 0 {
			continue
		}
		movers = append(movers, domain.CategoryMover{
			CategoryID:    cid,
			CategoryName:  expByCatName[cid],
			CategoryColor: expByCatColor[cid],
			CurrentCents:  c,
			PreviousCents: p,
			DeltaCents:    d,
			DeltaPct:      pctDelta(c, p),
		})
	}
	sort.Slice(movers, func(i, j int) bool {
		ai := movers[i].DeltaCents
		if ai < 0 {
			ai = -ai
		}
		aj := movers[j].DeltaCents
		if aj < 0 {
			aj = -aj
		}
		return ai > aj
	})
	if len(movers) > 10 {
		movers = movers[:10]
	}
	periodComp := domain.PeriodComparison{
		PreviousStart:        prevStartISO,
		PreviousEnd:          prevEndISO,
		CurrentIncomeCents:   curIncome,
		PreviousIncomeCents:  prevIncome,
		IncomeDeltaCents:     curIncome - prevIncome,
		IncomeDeltaPct:       pctDelta(curIncome, prevIncome),
		CurrentExpenseCents:  curExpense,
		PreviousExpenseCents: prevExpense,
		ExpenseDeltaCents:    curExpense - prevExpense,
		ExpenseDeltaPct:      pctDelta(curExpense, prevExpense),
		CurrentNetCents:      curIncome - curExpense,
		PreviousNetCents:     prevIncome - prevExpense,
		NetDeltaCents:        (curIncome - curExpense) - (prevIncome - prevExpense),
		CategoryMovers:       movers,
	}

	// 3. Top 8 Category Trendlines
	type kv struct {
		id  string
		amt int64
	}
	ranked := make([]kv, 0, len(expByCat))
	for k, v := range expByCat {
		ranked = append(ranked, kv{id: k, amt: v})
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].amt > ranked[j].amt })
	if len(ranked) > 8 {
		ranked = ranked[:8]
	}
	trends := make([]domain.CategoryTrendSeries, 0, len(ranked))
	for _, rkv := range ranked {
		vals := make([]int64, 0, len(rng.monthOrder))
		for _, m := range rng.monthOrder {
			vals = append(vals, expByMonthCat[m][rkv.id])
		}
		trends = append(trends, domain.CategoryTrendSeries{
			CategoryID:    rkv.id,
			CategoryName:  expByCatName[rkv.id],
			CategoryColor: expByCatColor[rkv.id],
			ValuesCents:   vals,
			TotalCents:    rkv.amt,
		})
	}

	// 4. Spending Mix
	mixTotal := fixedCents + discretionaryCents
	fixedPct, discPct := 0.0, 0.0
	if mixTotal > 0 {
		fixedPct = math.Round((float64(fixedCents)/float64(mixTotal))*1000) / 10
		discPct = math.Round((100.0-fixedPct)*10) / 10
	}
	spendingMix := domain.SpendingMixSummary{
		FixedCents:               fixedCents,
		DiscretionaryCents:       discretionaryCents,
		FixedPct:                 fixedPct,
		DiscretionaryPct:         discPct,
		MonthlyRecurringCents:    monthlyRecTotal,
		AnnualizedRecurringCents: monthlyRecTotal * 12,
		Subscriptions:            subs,
	}

	// 5. Budget Variance & Month-End Forecast (current UTC month)
	forecast := s.buildBudgetForecast(ctx, groups, accounts, rules)

	// 6. Financial Health, Runway & FIRE
	health := buildFinancialHealth(accounts, holdings, curIncome, curExpense, housingCents, rng.months)

	// 7. Daily Spending Heatmap
	dailyPoints := make([]domain.DailySpendPoint, 0, len(dailyMap))
	for _, dp := range dailyMap {
		dailyPoints = append(dailyPoints, *dp)
	}
	sort.Slice(dailyPoints, func(i, j int) bool { return dailyPoints[i].Date < dailyPoints[j].Date })

	// 8. Weekday Averages (Mon..Sun order)
	dayLabels := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	wdOrder := []int{1, 2, 3, 4, 5, 6, 0}
	wdAverages := make([]domain.WeekdaySpendPoint, 0, 7)
	for _, wd := range wdOrder {
		var avg int64
		if wdCounts[wd] > 0 {
			avg = wdTotals[wd] / int64(wdCounts[wd])
		}
		wdAverages = append(wdAverages, domain.WeekdaySpendPoint{
			Weekday:    wd,
			Label:      dayLabels[wd],
			AvgCents:   avg,
			TotalCents: wdTotals[wd],
			Count:      wdCounts[wd],
		})
	}

	// 9. Outlier / Unusual Transaction Detection
	overallAvg := int64(0)
	if len(allExpAmts) > 0 {
		var s int64
		for _, a := range allExpAmts {
			s += a
		}
		overallAvg = s / int64(len(allExpAmts))
	}
	catAvgs := make(map[string]int64, len(catTxnAmts))
	for cid, list := range catTxnAmts {
		if len(list) >= 3 {
			var s int64
			for _, a := range list {
				s += a
			}
			catAvgs[cid] = s / int64(len(list))
		}
	}
	outliers := make([]domain.SpendOutlier, 0)
	for _, t := range txns {
		if t.Type == "transfer" || t.Type == "investment" || t.IsExcludedFromBudget || t.AmountCents >= 0 {
			continue
		}
		absAmt := -t.AmountCents
		if absAmt < 10000 { // ignore < $100
			continue
		}
		cid, cname, _, _ := resolveCat(t.CategoryID, t.CategoryName, t.CategoryColor)
		base := overallAvg
		mult := 2.5
		if ca, ok := catAvgs[cid]; ok && ca > 0 {
			base = ca
			mult = 2.2
		}
		if base > 0 && float64(absAmt) >= float64(base)*mult {
			outliers = append(outliers, domain.SpendOutlier{
				TransactionID:    t.ID,
				Date:             t.Date,
				DisplayName:      t.DisplayName,
				AccountName:      t.AccountName,
				CategoryName:     cname,
				AmountCents:      absAmt,
				BaselineAvgCents: base,
				Ratio:            math.Round((float64(absAmt)/float64(base))*10) / 10,
			})
		}
	}
	sort.Slice(outliers, func(i, j int) bool { return outliers[i].AmountCents > outliers[j].AmountCents })
	if len(outliers) > 10 {
		outliers = outliers[:10]
	}

	// 10. Tag & Tax-Prep Rollup
	tagRows := make([]domain.TagRollupRow, 0, len(tagMap))
	for _, row := range tagMap {
		tagRows = append(tagRows, *row)
	}
	sort.Slice(tagRows, func(i, j int) bool {
		return tagRows[i].ExpenseCents+tagRows[i].IncomeCents > tagRows[j].ExpenseCents+tagRows[j].IncomeCents
	})

	writeJSON(w, http.StatusOK, domain.ReportsAnalytics{
		Months:           rng.months,
		PeriodStart:      rng.periodStart,
		PeriodEnd:        rng.endDate,
		MonthOrder:       rng.monthOrder,
		Sankey:           sankey,
		PeriodComparison: periodComp,
		CategoryTrends:   trends,
		SpendingMix:      spendingMix,
		BudgetForecast:   forecast,
		FinancialHealth:  health,
		DailySpending:    dailyPoints,
		WeekdayAverages:  wdAverages,
		Outliers:         outliers,
		TagRollup:        tagRows,
		CashFlow:         &cashFlow,
	})
}
