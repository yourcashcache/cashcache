package api

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"money/internal/domain"
)

func (s *Server) handleCashFlowReport(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	months := 6
	startParam := strings.TrimSpace(r.URL.Query().Get("start_date"))
	endParam := strings.TrimSpace(r.URL.Query().Get("end_date"))

	var periodStart, endDate string
	var startMonth time.Time
	monthOrder := make([]string, 0)

	if startParam != "" || endParam != "" {
		if startParam == "" || endParam == "" {
			writeError(w, http.StatusBadRequest, "both start_date and end_date are required for custom range")
			return
		}
		if err := domain.ValidateDateISO(startParam); err != nil {
			writeError(w, http.StatusBadRequest, "invalid start_date")
			return
		}
		if err := domain.ValidateDateISO(endParam); err != nil {
			writeError(w, http.StatusBadRequest, "invalid end_date")
			return
		}
		if startParam > endParam {
			writeError(w, http.StatusBadRequest, "start_date must be on or before end_date")
			return
		}
		stDate, _ := time.Parse("2006-01-02", startParam)
		enDate, _ := time.Parse("2006-01-02", endParam)
		startMonth = time.Date(stDate.Year(), stDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		endMonth := time.Date(enDate.Year(), enDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		for cur := startMonth; !cur.After(endMonth); cur = cur.AddDate(0, 1, 0) {
			monthOrder = append(monthOrder, cur.Format("2006-01"))
			if len(monthOrder) > 60 {
				writeError(w, http.StatusBadRequest, "custom date range cannot exceed 60 months")
				return
			}
		}
		if len(monthOrder) == 0 {
			monthOrder = append(monthOrder, startMonth.Format("2006-01"))
		}
		months = len(monthOrder)
		periodStart = startParam
		endDate = endParam
	} else {
		if raw := strings.TrimSpace(r.URL.Query().Get("months")); raw != "" {
			if v, err := strconv.Atoi(raw); err == nil && (v == 1 || v == 3 || v == 6 || v == 12) {
				months = v
			}
		}
		endDate = now.Format("2006-01-02")
		curMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		startMonth = curMonthStart.AddDate(0, -(months - 1), 0)
		periodStart = startMonth.Format("2006-01-02")
		for i := 0; i < months; i++ {
			monthOrder = append(monthOrder, startMonth.AddDate(0, i, 0).Format("2006-01"))
		}
	}

	ctx := r.Context()

	// Build color lookup for categories (since splits carry category_id/name).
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

	// Paginate posted transactions in the report window (up to 5,000 rows).
	const pageSize = 500
	const maxPages = 10
	txns := make([]domain.Transaction, 0)
	for page := 0; page < maxPages; page++ {
		batch, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			StartDate: periodStart,
			EndDate:   endDate,
			Status:    "posted",
			Limit:     pageSize,
			Offset:    page * pageSize,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load transactions for report")
			return
		}
		txns = append(txns, batch...)
		if len(batch) < pageSize {
			break
		}
	}

	monthlyMap := make(map[string]*domain.MonthlyCashFlowPoint, len(monthOrder))
	for _, m := range monthOrder {
		monthlyMap[m] = &domain.MonthlyCashFlowPoint{Month: m}
	}

	type catAgg struct {
		id    string
		name  string
		color string
		cents int64
	}
	catMap := make(map[string]*catAgg)
	type merchAgg struct {
		name  string
		count int
		cents int64
	}
	merchMap := make(map[string]*merchAgg)

	var totalIncome, totalExpense int64

	addCatSpend := func(catID, catName, catColor string, absCents int64) {
		if absCents <= 0 {
			return
		}
		key := catID
		if key == "" {
			key = "uncategorized"
			catName = "Uncategorized"
			catColor = "#64748b"
		} else {
			if catName == "" {
				catName = catNameByID[catID]
			}
			if catName == "" {
				catName = "Other"
			}
			if catColor == "" {
				catColor = catColorByID[catID]
			}
			if catColor == "" {
				catColor = "#64748b"
			}
		}
		a, ok := catMap[key]
		if !ok {
			a = &catAgg{id: key, name: catName, color: catColor}
			catMap[key] = a
		}
		a.cents += absCents
	}

	for _, t := range txns {
		if t.Type == "transfer" || t.Type == "investment" || t.IsExcludedFromBudget {
			continue
		}
		if len(t.Date) < 7 {
			continue
		}
		mp, ok := monthlyMap[t.Date[:7]]
		if !ok {
			continue
		}

		if t.AmountCents > 0 {
			mp.IncomeCents += t.AmountCents
			totalIncome += t.AmountCents
		} else if t.AmountCents < 0 {
			absAmt := -t.AmountCents
			mp.ExpenseCents += absAmt
			totalExpense += absAmt

			if len(t.Splits) > 0 {
				for _, sp := range t.Splits {
					if sp.AmountCents < 0 {
						cid, cname := "", ""
						if sp.CategoryID != nil {
							cid = *sp.CategoryID
						}
						if sp.CategoryName != nil {
							cname = *sp.CategoryName
						}
						addCatSpend(cid, cname, "", -sp.AmountCents)
					}
				}
			} else {
				cid, cname, ccolor := "", "", ""
				if t.CategoryID != nil {
					cid = *t.CategoryID
				}
				if t.CategoryName != nil {
					cname = *t.CategoryName
				}
				if t.CategoryColor != nil {
					ccolor = *t.CategoryColor
				}
				addCatSpend(cid, cname, ccolor, absAmt)
			}

			mName := strings.TrimSpace(t.DisplayName)
			if t.MerchantName != nil && strings.TrimSpace(*t.MerchantName) != "" {
				mName = strings.TrimSpace(*t.MerchantName)
			}
			if mName != "" {
				mKey := strings.ToLower(mName)
				ma, ok := merchMap[mKey]
				if !ok {
					ma = &merchAgg{name: mName}
					merchMap[mKey] = ma
				}
				ma.count++
				ma.cents += absAmt
			}
		}
	}

	series := make([]domain.MonthlyCashFlowPoint, 0, months)
	for _, m := range monthOrder {
		pt := monthlyMap[m]
		pt.NetCents = pt.IncomeCents - pt.ExpenseCents
		if pt.IncomeCents > 0 {
			pt.SavingsRatePct = math.Round((float64(pt.NetCents)/float64(pt.IncomeCents))*1000) / 10
		}
		series = append(series, *pt)
	}

	catList := make([]domain.CategorySpendSummary, 0, len(catMap))
	for _, a := range catMap {
		pct := 0.0
		if totalExpense > 0 {
			pct = math.Round((float64(a.cents)/float64(totalExpense))*1000) / 10
		}
		catList = append(catList, domain.CategorySpendSummary{
			CategoryID:      a.id,
			CategoryName:    a.name,
			CategoryColor:   a.color,
			AmountCents:     a.cents,
			AvgMonthlyCents: a.cents / int64(months),
			Pct:             pct,
		})
	}
	sort.Slice(catList, func(i, j int) bool { return catList[i].AmountCents > catList[j].AmountCents })

	merchList := make([]domain.MerchantSpendSummary, 0, len(merchMap))
	for _, ma := range merchMap {
		merchList = append(merchList, domain.MerchantSpendSummary{
			Merchant:    ma.name,
			Count:       ma.count,
			AmountCents: ma.cents,
		})
	}
	sort.Slice(merchList, func(i, j int) bool { return merchList[i].AmountCents > merchList[j].AmountCents })
	if len(merchList) > 12 {
		merchList = merchList[:12]
	}

	totalNet := totalIncome - totalExpense
	avgSavings := 0.0
	if totalIncome > 0 {
		avgSavings = math.Round((float64(totalNet)/float64(totalIncome))*1000) / 10
	}

	writeJSON(w, http.StatusOK, domain.CashFlowReport{
		Months:             months,
		PeriodStart:        periodStart,
		PeriodEnd:          endDate,
		TotalIncomeCents:   totalIncome,
		TotalExpenseCents:  totalExpense,
		TotalNetCents:      totalNet,
		AvgSavingsRatePct:  avgSavings,
		MonthlySeries:      series,
		SpendingByCategory: catList,
		TopMerchants:       merchList,
	})
}
