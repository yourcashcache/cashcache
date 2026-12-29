package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"money/internal/categorizer"
	"money/internal/domain"
	"money/internal/recurring"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := domain.TodayISO()
	month := today[:7]

	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	var assets, liabilities int64
	for _, a := range accounts {
		if !a.IncludeInNetWorth {
			continue
		}
		bal := a.ApplyOwnership(a.CurrentBalanceCents)
		if domain.IsLiabilityAccountType(a.Type) {
			if bal < 0 {
				bal = -bal
			}
			liabilities += bal
		} else {
			assets += bal
		}
	}

	income, expense, err := s.store.MonthlyCashFlow(ctx, month)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute cash flow")
		return
	}
	uncatCount, err := s.store.CountUncategorizedTransactions(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count uncategorized transactions")
		return
	}
	unhealthyConns, _ := s.store.CountUnhealthyConnections(ctx)
	recent, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{Limit: 10})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load recent transactions")
		return
	}

	startTime, _ := time.Parse("2006-01-02", today)
	end30 := startTime.AddDate(0, 0, 30).Format("2006-01-02")
	since35 := startTime.AddDate(0, 0, -35).Format("2006-01-02")
	rules, _ := s.store.ListRecurringRules(ctx)
	occs, _ := s.store.ListRecurringOccurrences(ctx, today, end30)
	proj := recurring.ProjectBalances(accounts, rules, occs, today, 30)
	upcoming := proj.UpcomingEvents
	if len(upcoming) > 5 {
		upcoming = upcoming[:5]
	}

	alertTxns, _, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{StartDate: since35, Limit: 200})
	alerts := computeDashboardAlerts(proj, alertTxns, rules, startTime)

	writeJSON(w, http.StatusOK, domain.DashboardSummary{
		Month:                  month,
		TotalAssetsCents:       assets,
		TotalLiabilitiesCents:  liabilities,
		NetWorthCents:          assets - liabilities,
		Projected30dCashCents:  proj.Projected30dCash,
		MonthlyIncomeCents:     income,
		MonthlyExpenseCents:    expense,
		MonthlyNetCents:        income - expense,
		AccountCount:           len(accounts),
		UncategorizedCount:     uncatCount,
		UnhealthyConnections:   unhealthyConns,
		Accounts:               accounts,
		RecentTransactions:     recent,
		UpcomingRecurringItems: upcoming,
		Alerts:                 alerts,
	})
}

func computeDashboardAlerts(
	proj domain.ProjectionSummary,
	recentTxns []domain.Transaction,
	rules []domain.RecurringRule,
	today time.Time,
) []domain.DashboardAlert {
	alerts := make([]domain.DashboardAlert, 0)

	// 1. Low projected balance warnings (< $500 on depository accounts)
	const lowBalThreshold int64 = 50000
	for _, ap := range proj.AccountProjections {
		if ap.AccountType != "depository" {
			continue
		}
		if ap.LowestBalanceCents < lowBalThreshold && ap.LowestBalanceCents < ap.CurrentBalance {
			alerts = append(alerts, domain.DashboardAlert{
				Severity:  "warning",
				Kind:      "low_balance",
				Title:     fmt.Sprintf("Low balance risk: %s", ap.AccountName),
				Detail:    fmt.Sprintf("Projected to dip to $%.2f on %s", float64(ap.LowestBalanceCents)/100.0, ap.LowestBalanceDate),
				ActionTab: "recurring",
			})
		}
	}

	// 2. Possible duplicate charges within 2 days in the last 14 days
	cutoff14 := today.AddDate(0, 0, -14).Format("2006-01-02")
	dupCount := 0
	type seenDup struct {
		id     string
		date   time.Time
		amount int64
		accID  string
		norm   string
		name   string
	}
	seen := make([]seenDup, 0)
	for _, t := range recentTxns {
		if t.AmountCents >= 0 || t.Type == "transfer" || t.Date < cutoff14 {
			continue
		}
		dt, err := time.Parse("2006-01-02", t.Date)
		if err != nil {
			continue
		}
		merch := ""
		if t.MerchantName != nil {
			merch = *t.MerchantName
		}
		norm := categorizer.NormalizeMerchant(merch, t.OriginalDescription)
		if norm == "" {
			continue
		}
		for _, prev := range seen {
			if prev.accID != t.AccountID || prev.amount != t.AmountCents || prev.norm != norm {
				continue
			}
			diff := prev.date.Sub(dt).Hours() / 24.0
			if diff < 0 {
				diff = -diff
			}
			if diff <= 2 && dupCount < 2 {
				dupCount++
				alerts = append(alerts, domain.DashboardAlert{
					Severity:  "info",
					Kind:      "duplicate",
					Title:     fmt.Sprintf("Possible duplicate: %s", t.DisplayName),
					Detail:    fmt.Sprintf("$%.2f appears twice on %s and %s", float64(-t.AmountCents)/100.0, t.Date, prev.date.Format("2006-01-02")),
					ActionTab: "transactions",
				})
				break
			}
		}
		seen = append(seen, seenDup{id: t.ID, date: dt, amount: t.AmountCents, accID: t.AccountID, norm: norm, name: t.DisplayName})
	}

	// 3. Subscription / recurring bill price increases (>10% and >= $2 above expected)
	hikeCount := 0
	for _, rl := range rules {
		if hikeCount >= 2 || !rl.IsActive || rl.AmountCents >= 0 {
			continue
		}
		pattern := strings.ToLower(strings.TrimSpace(rl.Name))
		if rl.MatchMerchantPattern != nil && strings.TrimSpace(*rl.MatchMerchantPattern) != "" {
			pattern = strings.ToLower(strings.TrimSpace(*rl.MatchMerchantPattern))
		}
		if len(pattern) < 3 {
			continue
		}
		expected := -rl.AmountCents
		for _, t := range recentTxns {
			if t.AccountID != rl.AccountID || t.AmountCents >= 0 || t.Status != "posted" {
				continue
			}
			hay := strings.ToLower(t.OriginalDescription + " " + t.DisplayName)
			if !strings.Contains(hay, pattern) {
				continue
			}
			actual := -t.AmountCents
			diff := actual - expected
			if diff >= 200 && actual*100 > expected*110 {
				hikeCount++
				alerts = append(alerts, domain.DashboardAlert{
					Severity:  "warning",
					Kind:      "price_hike",
					Title:     fmt.Sprintf("Price increase: %s", rl.Name),
					Detail:    fmt.Sprintf("Charged $%.2f on %s (expected ~$%.2f)", float64(actual)/100.0, t.Date, float64(expected)/100.0),
					ActionTab: "recurring",
				})
				break
			}
		}
	}

	return alerts
}
