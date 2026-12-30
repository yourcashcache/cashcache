package recurring

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const dateLayout = "2006-01-02"

// maxAutoPostPerRun prevents a misconfigured old start_date from inserting thousands of rows at once.
const maxAutoPostPerRun = 60

// daysInMonth returns the number of calendar days in the given year/month.
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func clampedDay(year int, month time.Month, targetDay int) time.Time {
	if targetDay < 1 {
		targetDay = 1
	}
	dim := daysInMonth(year, month)
	if targetDay > dim {
		targetDay = dim
	}
	return time.Date(year, month, targetDay, 0, 0, 0, 0, time.UTC)
}

func semimonthlyDays(rule domain.RecurringRule) (int, int) {
	d1, d2 := 1, 15
	if rule.DayOfMonth != nil && *rule.DayOfMonth >= 1 && *rule.DayOfMonth <= 31 {
		d1 = *rule.DayOfMonth
	}
	if rule.SecondDayOfMonth != nil && *rule.SecondDayOfMonth >= 1 && *rule.SecondDayOfMonth <= 31 {
		d2 = *rule.SecondDayOfMonth
	}
	if d1 > d2 {
		d1, d2 = d2, d1
	}
	if d1 == d2 {
		if d2 < 28 {
			d2 = d1 + 14
			if d2 > 28 {
				d2 = 28
			}
		} else {
			d1 = 1
		}
	}
	return d1, d2
}

// NextDate computes the next scheduled date strictly after afterDateISO according to rule.
func NextDate(rule domain.RecurringRule, afterDateISO string) (string, error) {
	cur, err := time.Parse(dateLayout, afterDateISO)
	if err != nil {
		return "", fmt.Errorf("invalid date %q: %w", afterDateISO, err)
	}
	step := rule.IntervalCount
	if step <= 0 {
		step = 1
	}

	var next time.Time
	switch rule.Frequency {
	case "daily":
		next = cur.AddDate(0, 0, step)
	case "weekly":
		next = cur.AddDate(0, 0, 7*step)
	case "biweekly":
		next = cur.AddDate(0, 0, 14*step)
	case "semimonthly":
		d1, d2 := semimonthlyDays(rule)
		y, m, d := cur.Year(), cur.Month(), cur.Day()
		c1 := clampedDay(y, m, d1)
		c2 := clampedDay(y, m, d2)
		if d < c1.Day() {
			next = c1
		} else if d < c2.Day() {
			next = c2
		} else {
			ny, nm := y, m+1
			if nm > 12 {
				nm = 1
				ny++
			}
			next = clampedDay(ny, nm, d1)
		}
	case "monthly":
		anchor := cur.Day()
		if rule.DayOfMonth != nil && *rule.DayOfMonth >= 1 && *rule.DayOfMonth <= 31 {
			anchor = *rule.DayOfMonth
		}
		target := time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, step, 0)
		next = clampedDay(target.Year(), target.Month(), anchor)
	case "quarterly":
		anchor := cur.Day()
		if rule.DayOfMonth != nil && *rule.DayOfMonth >= 1 && *rule.DayOfMonth <= 31 {
			anchor = *rule.DayOfMonth
		}
		target := time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 3*step, 0)
		next = clampedDay(target.Year(), target.Month(), anchor)
	case "yearly":
		anchor := cur.Day()
		if rule.DayOfMonth != nil && *rule.DayOfMonth >= 1 && *rule.DayOfMonth <= 31 {
			anchor = *rule.DayOfMonth
		}
		target := time.Date(cur.Year()+step, cur.Month(), 1, 0, 0, 0, 0, time.UTC)
		next = clampedDay(target.Year(), target.Month(), anchor)
	default:
		return "", fmt.Errorf("unsupported recurring frequency %q", rule.Frequency)
	}

	nextISO := next.Format(dateLayout)
	if rule.EndDate != nil && *rule.EndDate != "" && nextISO > *rule.EndDate {
		return "", nil
	}
	return nextISO, nil
}

// ExpandRule expands an active recurring rule into upcoming dates within [fromDate, toDate],
// skipping occurrences already marked posted, matched, or skipped.
func ExpandRule(
	rule domain.RecurringRule,
	fromDate, toDate string,
	occStatusByKey map[string]string,
	accountNames map[string]string,
) []domain.ProjectedEvent {
	if !rule.IsActive || rule.NextDueDate == "" {
		return nil
	}
	cursor := rule.NextDueDate
	if rule.StartDate != "" && cursor < rule.StartDate {
		cursor = rule.StartDate
	}

	events := make([]domain.ProjectedEvent, 0)
	for i := 0; i < 400 && cursor != "" && cursor <= toDate; i++ {
		if rule.EndDate != nil && *rule.EndDate != "" && cursor > *rule.EndDate {
			break
		}
		if cursor >= fromDate {
			key := rule.ID + "|" + cursor
			status := occStatusByKey[key]
			if status != "posted" && status != "matched" && status != "skipped" {
				var transferName *string
				if rule.TransferAccountID != nil && *rule.TransferAccountID != "" {
					if tn, ok := accountNames[*rule.TransferAccountID]; ok {
						transferName = &tn
					}
				}
				events = append(events, domain.ProjectedEvent{
					RuleID:              rule.ID,
					RuleName:            rule.Name,
					AccountID:           rule.AccountID,
					AccountName:         accountNames[rule.AccountID],
					TransferAccountID:   rule.TransferAccountID,
					TransferAccountName: transferName,
					DueDate:             cursor,
					AmountCents:         rule.AmountCents,
					Type:                rule.Type,
					AutoPost:            rule.AutoPost,
					Status:              "upcoming",
				})
			}
		}
		next, err := NextDate(rule, cursor)
		if err != nil || next == "" || next <= cursor {
			break
		}
		cursor = next
	}
	return events
}

// ProjectBalances computes day-by-day projected account balances and net worth curves.
func ProjectBalances(
	accounts []domain.Account,
	rules []domain.RecurringRule,
	occurrences []domain.RecurringOccurrence,
	startDate string,
	days int,
) domain.ProjectionSummary {
	if days <= 0 {
		days = 90
	}
	if days > 365 {
		days = 365
	}
	start, err := time.Parse(dateLayout, startDate)
	if err != nil {
		start = time.Now().UTC().Truncate(24 * time.Hour)
		startDate = start.Format(dateLayout)
	}
	endDate := start.AddDate(0, 0, days).Format(dateLayout)

	occStatus := make(map[string]string, len(occurrences))
	for _, o := range occurrences {
		occStatus[o.RuleID+"|"+o.DueDate] = o.Status
	}

	accountNames := make(map[string]string, len(accounts))
	accountMap := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		accountNames[a.ID] = a.Name
		accountMap[a.ID] = a
	}

	// Collect all upcoming events sorted chronologically.
	events := make([]domain.ProjectedEvent, 0)
	// Map date -> accountID -> deltaCents
	deltas := make(map[string]map[string]int64)
	addDelta := func(date, accID string, delta int64) {
		if deltas[date] == nil {
			deltas[date] = make(map[string]int64)
		}
		deltas[date][accID] += delta
	}

	for _, rule := range rules {
		evts := ExpandRule(rule, startDate, endDate, occStatus, accountNames)
		for _, e := range evts {
			events = append(events, e)
			addDelta(e.DueDate, e.AccountID, e.AmountCents)
			if e.TransferAccountID != nil && *e.TransferAccountID != "" {
				addDelta(e.DueDate, *e.TransferAccountID, -e.AmountCents)
			}
		}
	}

	sort.Slice(events, func(i, j int) bool {
		if events[i].DueDate != events[j].DueDate {
			return events[i].DueDate < events[j].DueDate
		}
		return events[i].RuleName < events[j].RuleName
	})

	running := make(map[string]int64, len(accounts))
	accProjs := make([]domain.AccountProjection, len(accounts))
	var currentNW int64
	for i, a := range accounts {
		running[a.ID] = a.CurrentBalanceCents
		accProjs[i] = domain.AccountProjection{
			AccountID:          a.ID,
			AccountName:        a.Name,
			AccountType:        a.Type,
			Currency:           a.Currency,
			CurrentBalance:     a.CurrentBalanceCents,
			LowestBalanceCents: a.CurrentBalanceCents,
			LowestBalanceDate:  startDate,
			Points:             make([]domain.DailyBalancePoint, 0, days+1),
		}
		if a.IncludeInNetWorth {
			eff := a.ApplyOwnership(a.CurrentBalanceCents)
			if domain.IsLiabilityAccountType(a.Type) {
				currentNW -= absInt64(eff)
			} else {
				currentNW += eff
			}
		}
	}

	nwSeries := make([]domain.DailyBalancePoint, 0, days+1)
	var projected30dCash int64
	for d := 0; d <= days; d++ {
		dateISO := start.AddDate(0, 0, d).Format(dateLayout)
		dayDeltas := deltas[dateISO]

		var nw int64
		var cash30 int64
		for i, a := range accounts {
			if dayDeltas != nil {
				running[a.ID] += dayDeltas[a.ID]
			}
			bal := running[a.ID]
			accProjs[i].Points = append(accProjs[i].Points, domain.DailyBalancePoint{
				Date:         dateISO,
				BalanceCents: bal,
			})
			if bal < accProjs[i].LowestBalanceCents {
				accProjs[i].LowestBalanceCents = bal
				accProjs[i].LowestBalanceDate = dateISO
			}
			if d == 30 || (days < 30 && d == days) {
				accProjs[i].Projected30dCents = bal
			}
			if d == 60 || (days < 60 && d == days) {
				accProjs[i].Projected60dCents = bal
			}
			if d == 90 || (days < 90 && d == days) {
				accProjs[i].Projected90dCents = bal
			}
			if a.IncludeInNetWorth {
				eff := a.ApplyOwnership(bal)
				if domain.IsLiabilityAccountType(a.Type) {
					nw -= absInt64(eff)
				} else {
					nw += eff
				}
			}
			if a.Type == "depository" {
				cash30 += a.ApplyOwnership(bal)
			}
		}
		if d == 30 || (days < 30 && d == days) {
			projected30dCash = cash30
		}
		nwSeries = append(nwSeries, domain.DailyBalancePoint{
			Date:         dateISO,
			BalanceCents: nw,
		})
	}

	projectedNW := currentNW
	if len(nwSeries) > 0 {
		projectedNW = nwSeries[len(nwSeries)-1].BalanceCents
	}

	return domain.ProjectionSummary{
		StartDate:           startDate,
		Days:                days,
		CurrentNetWorth:     currentNW,
		ProjectedNetWorth:   projectedNW,
		Projected30dCash:    projected30dCash,
		AccountProjections:  accProjs,
		UpcomingEvents:      events,
		NetWorthDailySeries: nwSeries,
	}
}

// ProcessDueAutoPosts executes all active auto_post recurring rules whose next_due_date <= today.
func ProcessDueAutoPosts(ctx context.Context, st store.Store, today string, logger *slog.Logger) (int, error) {
	rules, err := st.ListRecurringRules(ctx)
	if err != nil {
		return 0, fmt.Errorf("list recurring rules: %w", err)
	}

	postedCount := 0
	for _, rule := range rules {
		if !rule.IsActive || !rule.AutoPost {
			continue
		}
		current := rule
		for i := 0; i < maxAutoPostPerRun; i++ {
			if current.NextDueDate == "" || current.NextDueDate > today {
				break
			}
			if current.EndDate != nil && *current.EndDate != "" && current.NextDueDate > *current.EndDate {
				break
			}
			dueDate := current.NextDueDate
			nextDue, err := NextDate(current, dueDate)
			if err != nil {
				if logger != nil {
					logger.Warn("failed computing next recurring date", "rule_id", current.ID, "error", err)
				}
				break
			}
			txn, err := st.PostRecurringOccurrence(ctx, &current, dueDate, nextDue)
			if err != nil {
				if logger != nil {
					logger.Warn("failed auto-posting recurring rule", "rule_id", current.ID, "due_date", dueDate, "error", err)
				}
				break
			}
			if txn != nil {
				postedCount++
			}
			if nextDue == "" || nextDue <= dueDate {
				break
			}
			current.NextDueDate = nextDue
		}
	}
	return postedCount, nil
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
