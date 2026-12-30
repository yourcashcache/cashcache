package api

import (
	"math"
	"sort"
	"strings"

	"cashcache/internal/domain"
)

type cfCatAgg struct {
	id    string
	name  string
	color string
	cents int64
}

type cfMerchAgg struct {
	name  string
	count int
	cents int64
}

type cashFlowAccumulator struct {
	rng          reportRange
	catColorByID map[string]string
	catNameByID  map[string]string
	monthlyMap   map[string]*domain.MonthlyCashFlowPoint
	catMap       map[string]*cfCatAgg
	merchMap     map[string]*cfMerchAgg
	totalIncome  int64
	totalExpense int64
}

func newCashFlowAccumulator(rng reportRange, catColorByID, catNameByID map[string]string) *cashFlowAccumulator {
	monthlyMap := make(map[string]*domain.MonthlyCashFlowPoint, len(rng.monthOrder))
	for _, m := range rng.monthOrder {
		monthlyMap[m] = &domain.MonthlyCashFlowPoint{Month: m}
	}
	return &cashFlowAccumulator{
		rng:          rng,
		catColorByID: catColorByID,
		catNameByID:  catNameByID,
		monthlyMap:   monthlyMap,
		catMap:       make(map[string]*cfCatAgg),
		merchMap:     make(map[string]*cfMerchAgg),
	}
}

func (a *cashFlowAccumulator) addCatSpend(catID, catName, catColor string, absCents int64) {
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
			catName = a.catNameByID[catID]
		}
		if catName == "" {
			catName = "Other"
		}
		if catColor == "" {
			catColor = a.catColorByID[catID]
		}
		if catColor == "" {
			catColor = "#64748b"
		}
	}
	agg, ok := a.catMap[key]
	if !ok {
		agg = &cfCatAgg{id: key, name: catName, color: catColor}
		a.catMap[key] = agg
	}
	agg.cents += absCents
}

func (a *cashFlowAccumulator) add(t domain.Transaction) {
	if t.Type == "transfer" || t.Type == "investment" || t.IsExcludedFromBudget {
		return
	}
	if len(t.Date) < 7 {
		return
	}
	mp, ok := a.monthlyMap[t.Date[:7]]
	if !ok {
		return
	}

	if t.AmountCents > 0 {
		mp.IncomeCents += t.AmountCents
		a.totalIncome += t.AmountCents
	} else if t.AmountCents < 0 {
		absAmt := -t.AmountCents
		mp.ExpenseCents += absAmt
		a.totalExpense += absAmt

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
					a.addCatSpend(cid, cname, "", -sp.AmountCents)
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
			a.addCatSpend(cid, cname, ccolor, absAmt)
		}

		mName := strings.TrimSpace(t.DisplayName)
		if t.MerchantName != nil && strings.TrimSpace(*t.MerchantName) != "" {
			mName = strings.TrimSpace(*t.MerchantName)
		}
		if mName != "" {
			mKey := strings.ToLower(mName)
			ma, ok := a.merchMap[mKey]
			if !ok {
				ma = &cfMerchAgg{name: mName}
				a.merchMap[mKey] = ma
			}
			ma.count++
			ma.cents += absAmt
		}
	}
}

func (a *cashFlowAccumulator) build() domain.CashFlowReport {
	months := a.rng.months
	series := make([]domain.MonthlyCashFlowPoint, 0, months)
	for _, m := range a.rng.monthOrder {
		pt := a.monthlyMap[m]
		pt.NetCents = pt.IncomeCents - pt.ExpenseCents
		if pt.IncomeCents > 0 {
			pt.SavingsRatePct = math.Round((float64(pt.NetCents)/float64(pt.IncomeCents))*1000) / 10
		}
		series = append(series, *pt)
	}

	catList := make([]domain.CategorySpendSummary, 0, len(a.catMap))
	for _, agg := range a.catMap {
		pct := 0.0
		if a.totalExpense > 0 {
			pct = math.Round((float64(agg.cents)/float64(a.totalExpense))*1000) / 10
		}
		catList = append(catList, domain.CategorySpendSummary{
			CategoryID:      agg.id,
			CategoryName:    agg.name,
			CategoryColor:   agg.color,
			AmountCents:     agg.cents,
			AvgMonthlyCents: agg.cents / int64(months),
			Pct:             pct,
		})
	}
	sort.Slice(catList, func(i, j int) bool { return catList[i].AmountCents > catList[j].AmountCents })

	merchList := make([]domain.MerchantSpendSummary, 0, len(a.merchMap))
	for _, ma := range a.merchMap {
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

	totalNet := a.totalIncome - a.totalExpense
	avgSavings := 0.0
	if a.totalIncome > 0 {
		avgSavings = math.Round((float64(totalNet)/float64(a.totalIncome))*1000) / 10
	}

	return domain.CashFlowReport{
		Months:             months,
		PeriodStart:        a.rng.periodStart,
		PeriodEnd:          a.rng.endDate,
		TotalIncomeCents:   a.totalIncome,
		TotalExpenseCents:  a.totalExpense,
		TotalNetCents:      totalNet,
		AvgSavingsRatePct:  avgSavings,
		MonthlySeries:      series,
		SpendingByCategory: catList,
		TopMerchants:       merchList,
	}
}

func computeCashFlowReport(rng reportRange, txns []domain.Transaction, catColorByID, catNameByID map[string]string) domain.CashFlowReport {
	acc := newCashFlowAccumulator(rng, catColorByID, catNameByID)
	for _, t := range txns {
		acc.add(t)
	}
	return acc.build()
}

func recurringMonthlyEquiv(amountCents int64, freq string, interval int) int64 {
	if interval < 1 {
		interval = 1
	}
	f := float64(amountCents)
	switch freq {
	case "daily":
		return int64(math.Round((f * 30.4375) / float64(interval)))
	case "weekly":
		return int64(math.Round((f * 4.3333) / float64(interval)))
	case "biweekly":
		return int64(math.Round((f * 2.1667) / float64(interval)))
	case "semimonthly":
		return int64(math.Round(f * 2.0))
	case "quarterly":
		return int64(math.Round(f / (3.0 * float64(interval))))
	case "yearly":
		return int64(math.Round(f / (12.0 * float64(interval))))
	default:
		return int64(math.Round(f / float64(interval)))
	}
}

func pctDelta(cur, prev int64) float64 {
	if prev == 0 {
		if cur == 0 {
			return 0
		}
		return 100
	}
	return math.Round((float64(cur-prev)/float64(prev))*1000) / 10
}
