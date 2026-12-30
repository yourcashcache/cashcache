package recurring

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"cashcache/internal/domain"
)

var nonAlphaRegex = regexp.MustCompile(`[^a-z\s]+`)
var multiSpaceRegex = regexp.MustCompile(`\s+`)

// DetectPatterns inspects posted non-transfer transactions from the last 400 days
// to suggest recurring bills, subscriptions, or paychecks not yet tracked by a rule.
func DetectPatterns(txns []domain.Transaction, existingRules []domain.RecurringRule, today string) []domain.RecurringSuggestion {
	todayTime, err := time.Parse(dateLayout, today)
	if err != nil {
		todayTime = time.Now().UTC()
	}
	cutoff := todayTime.AddDate(0, 0, -400).Format(dateLayout)

	type groupItem struct {
		accountID   string
		accountName string
		displayName string
		normKey     string
		txns        []domain.Transaction
	}
	groups := make(map[string]*groupItem)

	for _, t := range txns {
		if t.Status != "posted" || t.Type == "transfer" || t.AmountCents == 0 || t.Date < cutoff {
			continue
		}
		if t.RecurringRuleID != nil && *t.RecurringRuleID != "" {
			continue
		}
		rawName := t.DisplayName
		if t.MerchantName != nil && strings.TrimSpace(*t.MerchantName) != "" {
			rawName = *t.MerchantName
		}
		norm := normalizeMerchant(rawName)
		if len(norm) < 3 {
			continue
		}
		key := t.AccountID + "|" + norm
		g, ok := groups[key]
		if !ok {
			g = &groupItem{
				accountID:   t.AccountID,
				accountName: t.AccountName,
				displayName: strings.TrimSpace(rawName),
				normKey:     norm,
			}
			groups[key] = g
		}
		g.txns = append(g.txns, t)
	}

	// Build normalized lookup of existing active rules to avoid duplicate suggestions.
	existingByAcc := make(map[string][]string)
	for _, r := range existingRules {
		if !r.IsActive {
			continue
		}
		existingByAcc[r.AccountID] = append(existingByAcc[r.AccountID], normalizeMerchant(r.Name))
	}

	suggestions := make([]domain.RecurringSuggestion, 0)
	for _, g := range groups {
		if len(g.txns) < 2 {
			continue
		}
		// Skip if already covered by an existing rule on the same account.
		covered := false
		for _, rNorm := range existingByAcc[g.accountID] {
			if rNorm != "" && (strings.Contains(g.normKey, rNorm) || strings.Contains(rNorm, g.normKey)) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}

		sort.Slice(g.txns, func(i, j int) bool { return g.txns[i].Date < g.txns[j].Date })

		intervals := make([]int, 0, len(g.txns)-1)
		var sumAmt int64
		minAmt, maxAmt := g.txns[0].AmountCents, g.txns[0].AmountCents
		for i, t := range g.txns {
			sumAmt += t.AmountCents
			if t.AmountCents < minAmt {
				minAmt = t.AmountCents
			}
			if t.AmountCents > maxAmt {
				maxAmt = t.AmountCents
			}
			if i > 0 {
				d1, e1 := time.Parse(dateLayout, g.txns[i-1].Date)
				d2, e2 := time.Parse(dateLayout, t.Date)
				if e1 == nil && e2 == nil {
					diff := int(math.Round(d2.Sub(d1).Hours() / 24))
					if diff > 0 {
						intervals = append(intervals, diff)
					}
				}
			}
		}
		if len(intervals) == 0 {
			continue
		}

		sort.Ints(intervals)
		medianDays := intervals[len(intervals)/2]
		freq := classifyInterval(medianDays)
		if freq == "" {
			continue
		}

		// Require cadence consistency when we have multiple intervals.
		if len(intervals) >= 2 {
			matching := 0
			for _, d := range intervals {
				if classifyInterval(d) == freq {
					matching++
				}
			}
			if matching*10 < len(intervals)*7 {
				continue
			}
		}

		avgAmt := sumAmt / int64(len(g.txns))
		absAvg := absInt64(avgAmt)
		spread := maxAmt - minAmt
		var maxAllowedSpread int64
		if len(g.txns) >= 3 {
			// Variable utilities/bills across 3+ occurrences get wider tolerance.
			maxAllowedSpread = int64(float64(absAvg) * 0.30)
			if maxAllowedSpread < 1500 { // at least $15 tolerance
				maxAllowedSpread = 1500
			}
		} else {
			maxAllowedSpread = int64(float64(absAvg) * 0.15)
			if maxAllowedSpread < 1000 { // at least $10 tolerance
				maxAllowedSpread = 1000
			}
		}
		if spread > maxAllowedSpread {
			continue
		}

		txnType := "expense"
		if avgAmt > 0 {
			txnType = "income"
		}
		lastDate := g.txns[len(g.txns)-1].Date
		dummyRule := domain.RecurringRule{Frequency: freq, IntervalCount: 1}
		nextExp, err := NextDate(dummyRule, lastDate)
		if err != nil || nextExp == "" {
			continue
		}

		// Recency filter: skip likely cancelled/stale recurring charges.
		staleDays := medianDays + medianDays/2
		if staleDays < 45 {
			staleDays = 45
		}
		if nextExpTime, pErr := time.Parse(dateLayout, nextExp); pErr == nil {
			overdueDays := int(math.Round(todayTime.Sub(nextExpTime).Hours() / 24))
			if overdueDays > staleDays {
				continue
			}
		}
		// Advance next expected date if recently due so new rules start on an upcoming date.
		for i := 0; i < 4 && nextExp < today; i++ {
			advanced, aErr := NextDate(dummyRule, nextExp)
			if aErr != nil || advanced == "" || advanced <= nextExp {
				break
			}
			nextExp = advanced
		}

		conf := "medium"
		if len(g.txns) >= 3 && (float64(spread) <= float64(absAvg)*0.10 || spread <= 500) {
			conf = "high"
		}

		suggestions = append(suggestions, domain.RecurringSuggestion{
			AccountID:          g.accountID,
			AccountName:        g.accountName,
			SuggestedName:      g.displayName,
			AverageAmountCents: avgAmt,
			Type:               txnType,
			Frequency:          freq,
			LastDate:           lastDate,
			NextExpectedDate:   nextExp,
			Occurrences:        len(g.txns),
			Confidence:         conf,
		})
	}

	sort.Slice(suggestions, func(i, j int) bool {
		if suggestions[i].Confidence != suggestions[j].Confidence {
			return suggestions[i].Confidence == "high"
		}
		return suggestions[i].Occurrences > suggestions[j].Occurrences
	})
	return suggestions
}

func classifyInterval(days int) string {
	switch {
	case days >= 5 && days <= 9:
		return "weekly"
	case days >= 12 && days <= 16:
		return "biweekly"
	case days >= 26 && days <= 34:
		return "monthly"
	case days >= 82 && days <= 98:
		return "quarterly"
	case days >= 350 && days <= 380:
		return "yearly"
	default:
		return ""
	}
}

func normalizeMerchant(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonAlphaRegex.ReplaceAllString(s, " ")
	s = multiSpaceRegex.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
