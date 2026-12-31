package budget

import (
	"math"
	"time"

	"cashcache/internal/domain"
)

const (
	monthLayout     = "2006-01"
	maxLookbackMons = 36
)

// ComputeMonthlyBudget calculates a deterministic Mint/Monarch-style monthly budget
// with template inheritance and optional rollovers (clamping and manual overrides).
func ComputeMonthlyBudget(
	targetMonth string,
	groups []domain.CategoryGroup,
	periods []domain.BudgetPeriod,
	spendByMonthCat map[string]map[string]int64,
	uncategorizedSpentCents int64,
) domain.MonthlyBudgetSummary {
	targetTime, err := time.Parse(monthLayout, targetMonth)
	if err != nil {
		targetTime = time.Now().UTC()
		targetMonth = targetTime.Format(monthLayout)
	}

	// Index budget periods by category_id -> month -> period.
	periodsByCat := make(map[string]map[string]domain.BudgetPeriod)
	earliest := targetMonth
	for _, p := range periods {
		if p.Month > targetMonth {
			continue
		}
		if periodsByCat[p.CategoryID] == nil {
			periodsByCat[p.CategoryID] = make(map[string]domain.BudgetPeriod)
		}
		periodsByCat[p.CategoryID][p.Month] = p
		if p.Month < earliest {
			earliest = p.Month
		}
	}
	for m := range spendByMonthCat {
		if m <= targetMonth && m < earliest {
			earliest = m
		}
	}

	minAllowed := targetTime.AddDate(0, -maxLookbackMons, 0).Format(monthLayout)
	if earliest < minAllowed {
		earliest = minAllowed
	}

	months := enumerateMonths(earliest, targetMonth)

	summary := domain.MonthlyBudgetSummary{
		Month:                   targetMonth,
		UncategorizedSpentCents: uncategorizedSpentCents,
		Groups:                  make([]domain.BudgetGroupView, 0, len(groups)),
	}

	for _, g := range groups {
		if g.Kind == "transfer" {
			continue
		}
		gv := domain.BudgetGroupView{
			ID:         g.ID,
			Name:       g.Name,
			Kind:       g.Kind,
			Categories: make([]domain.BudgetCategoryView, 0, len(g.Categories)),
		}

		for _, cat := range g.Categories {
			if cat.IsArchived {
				continue
			}

			var (
				lastBudgeted int64
				hasBudget    bool
				prevAvail    int64
				active       bool
				view         domain.BudgetCategoryView
			)

			catPeriods := periodsByCat[cat.ID]

			for _, m := range months {
				p, hasExplicit := catPeriods[m]
				var monthSpend int64
				if spendByMonthCat[m] != nil {
					monthSpend = spendByMonthCat[m][cat.ID]
				}

				budgeted := lastBudgeted
				inherited := false
				if hasExplicit {
					budgeted = p.BudgetedCents
					lastBudgeted = p.BudgetedCents
					hasBudget = true
				} else if hasBudget {
					inherited = true
				}

				var carryIn int64
				if hasExplicit && p.RolloverOverrideCents != nil {
					carryIn = *p.RolloverOverrideCents
				} else if cat.RolloverEnabled && active && g.Kind == "expense" {
					carryIn = prevAvail
					if !cat.RolloverAllowNegative && carryIn < 0 {
						carryIn = 0
					}
					if cat.RolloverCapCents != nil && carryIn > *cat.RolloverCapCents {
						carryIn = *cat.RolloverCapCents
					}
				}

				var available int64
				if g.Kind == "income" {
					available = monthSpend - budgeted
				} else {
					available = carryIn + budgeted - monthSpend
				}

				if hasExplicit || monthSpend != 0 {
					active = true
				}
				prevAvail = available

				if m == targetMonth {
					var pct float64
					if g.Kind == "expense" {
						pool := budgeted
						if carryIn > 0 {
							pool += carryIn
						}
						if pool > 0 {
							pct = math.Round((float64(monthSpend)/float64(pool))*1000) / 10
						} else if monthSpend > 0 {
							pct = 100
						}
					} else {
						if budgeted > 0 {
							pct = math.Round((float64(monthSpend)/float64(budgeted))*1000) / 10
						}
					}
					var overridePtr *int64
					if hasExplicit {
						overridePtr = p.RolloverOverrideCents
					}
					suggestedMonthly, sinkPct := computeSinkingMetrics(cat, targetTime, carryIn, available)
					view = domain.BudgetCategoryView{
						Category:              cat,
						BudgetedCents:         budgeted,
						InheritedBudget:       inherited,
						RolloverInCents:       carryIn,
						RolloverOverrideCents: overridePtr,
						SpentCents:            monthSpend,
						AvailableCents:        available,
						ProgressPct:           pct,
						SuggestedMonthlyCents: suggestedMonthly,
						SinkingProgressPct:    sinkPct,
					}
				}
			}

			gv.BudgetedCents += view.BudgetedCents
			gv.RolloverInCents += view.RolloverInCents
			gv.SpentCents += view.SpentCents
			gv.AvailableCents += view.AvailableCents
			gv.Categories = append(gv.Categories, view)
		}

		if g.Kind == "income" {
			summary.PlannedIncomeCents += gv.BudgetedCents
			summary.ActualIncomeCents += gv.SpentCents
		} else {
			summary.TotalBudgetedCents += gv.BudgetedCents
			summary.TotalRolloverInCents += gv.RolloverInCents
			summary.TotalSpentCents += gv.SpentCents
			summary.TotalAvailableCents += gv.AvailableCents
		}
		summary.Groups = append(summary.Groups, gv)
	}

	return summary
}

func computeSinkingMetrics(cat domain.Category, targetMonth time.Time, carryIn, available int64) (suggestedMonthly int64, progressPct float64) {
	if cat.SinkingTargetCents == nil || *cat.SinkingTargetCents <= 0 {
		return 0, 0
	}
	target := *cat.SinkingTargetCents
	if available > 0 {
		progressPct = math.Round(math.Min(100.0, (float64(available)/float64(target))*1000.0)/1.0) / 10.0
	}
	monthsRemaining := 0
	if cat.SinkingTargetDate != nil && *cat.SinkingTargetDate != "" {
		raw := *cat.SinkingTargetDate
		if len(raw) >= 7 {
			if dt, err := time.Parse(monthLayout, raw[:7]); err == nil {
				diff := (dt.Year()-targetMonth.Year())*12 + int(dt.Month()-targetMonth.Month())
				if diff < 0 {
					monthsRemaining = 1
				} else {
					monthsRemaining = diff + 1
				}
			}
		}
	}
	if monthsRemaining > 0 {
		need := target - carryIn
		if need < 0 {
			return 0, progressPct
		}
		return int64(math.Ceil(float64(need) / float64(monthsRemaining))), progressPct
	}
	switch cat.BudgetCadence {
	case "annual":
		return int64(math.Ceil(float64(target) / 12.0)), progressPct
	case "quarterly":
		return int64(math.Ceil(float64(target) / 3.0)), progressPct
	default:
		return target, progressPct
	}
}

func enumerateMonths(startISO, endISO string) []string {
	s, err1 := time.Parse(monthLayout, startISO)
	e, err2 := time.Parse(monthLayout, endISO)
	if err1 != nil || err2 != nil || s.After(e) {
		return []string{endISO}
	}
	out := make([]string, 0)
	for cur := s; !cur.After(e); cur = cur.AddDate(0, 1, 0) {
		out = append(out, cur.Format(monthLayout))
	}
	return out
}
