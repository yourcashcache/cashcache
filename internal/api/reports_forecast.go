package api

import (
	"context"
	"math"
	"sort"
	"time"

	"cashcache/internal/budget"
	"cashcache/internal/domain"
	"cashcache/internal/recurring"
)

func (s *Server) buildBudgetForecast(ctx context.Context, groups []domain.CategoryGroup, accounts []domain.Account, rules []domain.RecurringRule) domain.BudgetForecastSummary {
	now := time.Now().UTC()
	curMonth := now.Format("2006-01")
	daysInMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	daysElapsed := now.Day()
	if daysElapsed < 1 {
		daysElapsed = 1
	}
	daysRemaining := daysInMonth - daysElapsed

	out := domain.BudgetForecastSummary{
		Month:       curMonth,
		DaysElapsed: daysElapsed,
		DaysInMonth: daysInMonth,
		Categories:  make([]domain.BudgetForecastRow, 0),
	}

	if groups == nil {
		var err error
		groups, err = s.store.ListGroupsWithCategories(ctx)
		if err != nil {
			return out
		}
	}
	periods, err := s.store.ListBudgetPeriodsUpTo(ctx, curMonth)
	if err != nil {
		return out
	}
	minMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -36, 0).Format("2006-01")
	spend, uncat, err := s.store.MonthlyCategorySpendUpTo(ctx, minMonth, curMonth)
	if err != nil {
		return out
	}
	bSum := budget.ComputeMonthlyBudget(curMonth, groups, periods, spend, uncat)

	upcomingByCat := make(map[string]int64)
	if daysRemaining > 0 && len(rules) > 0 {
		today := domain.TodayISO()
		endMonthISO := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		occs, _ := s.store.ListRecurringOccurrences(ctx, today, endMonthISO)
		proj := recurring.ProjectBalances(accounts, rules, occs, today, daysRemaining)
		catByRule := make(map[string]string)
		for _, rl := range rules {
			if rl.CategoryID != nil && *rl.CategoryID != "" {
				catByRule[rl.ID] = *rl.CategoryID
			}
		}
		for _, ev := range proj.UpcomingEvents {
			if ev.Type == "expense" && ev.AmountCents < 0 {
				if cid := catByRule[ev.RuleID]; cid != "" {
					upcomingByCat[cid] += -ev.AmountCents
				}
			}
		}
	}

	for _, g := range bSum.Groups {
		if g.Kind != "expense" {
			continue
		}
		for _, c := range g.Categories {
			if c.BudgetedCents <= 0 && c.SpentCents <= 0 {
				continue
			}
			upcoming := upcomingByCat[c.Category.ID]
			paceProj := int64(math.Round((float64(c.SpentCents) / float64(daysElapsed)) * float64(daysInMonth)))
			committedProj := c.SpentCents + upcoming
			projected := paceProj
			if committedProj > projected {
				projected = committedProj
			}
			variance := c.BudgetedCents - projected
			status := "on_track"
			if c.BudgetedCents > 0 {
				if projected > c.BudgetedCents {
					status = "over"
				} else if float64(projected) >= float64(c.BudgetedCents)*0.90 {
					status = "at_risk"
				}
			}
			out.TotalBudgetedCents += c.BudgetedCents
			out.TotalSpentCents += c.SpentCents
			out.TotalProjectedCents += projected
			out.Categories = append(out.Categories, domain.BudgetForecastRow{
				CategoryID:             c.Category.ID,
				CategoryName:           c.Category.Name,
				CategoryColor:          c.Category.Color,
				BudgetedCents:          c.BudgetedCents,
				SpentCents:             c.SpentCents,
				UpcomingRecurringCents: upcoming,
				ProjectedCents:         projected,
				VarianceCents:          variance,
				Status:                 status,
			})
		}
	}
	out.TotalVarianceCents = out.TotalBudgetedCents - out.TotalProjectedCents
	sort.Slice(out.Categories, func(i, j int) bool {
		return out.Categories[i].VarianceCents < out.Categories[j].VarianceCents
	})
	return out
}
