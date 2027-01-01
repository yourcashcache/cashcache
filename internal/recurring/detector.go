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

var genericPaymentLabels = map[string]bool{
	"payment":            true,
	"autopay":            true,
	"auto pay":           true,
	"ach payment":        true,
	"online payment":     true,
	"monthly payment":    true,
	"loan payment":       true,
	"bill payment":       true,
	"electronic payment": true,
	"web payment":        true,
	"payment thank you":  true,
	"transfer":           true,
	"auto transfer":      true,
	"recurring transfer": true,
	"direct deposit":     true,
}

// DetectPatterns inspects posted transactions from the last 400 days to suggest recurring
// bills, subscriptions, loan/mortgage payments, transfers, or paychecks not yet tracked.
func DetectPatterns(txns []domain.Transaction, existingRules []domain.RecurringRule, today string) []domain.RecurringSuggestion {
	return DetectPatternsWithAccounts(txns, existingRules, nil, today)
}

// DetectPatternsWithAccounts behaves like DetectPatterns while also using account types
// to classify unpaired transfers on loan/liability accounts as recurring expenses.
func DetectPatternsWithAccounts(txns []domain.Transaction, existingRules []domain.RecurringRule, accounts []domain.Account, today string) []domain.RecurringSuggestion {
	todayTime, err := time.Parse(dateLayout, today)
	if err != nil {
		todayTime = time.Now().UTC()
	}
	cutoff := todayTime.AddDate(0, 0, -400).Format(dateLayout)

	accountTypes := make(map[string]string, len(accounts))
	for _, a := range accounts {
		accountTypes[a.ID] = a.Type
	}

	type groupItem struct {
		accountID   string
		accountName string
		displayName string
		normKey     string
		txns        []domain.Transaction
	}
	groups := make(map[string]*groupItem)

	for _, t := range txns {
		if t.Status != "posted" || t.AmountCents == 0 || t.Date < cutoff {
			continue
		}
		if t.RecurringRuleID != nil && *t.RecurringRuleID != "" {
			continue
		}
		// For paired transfers, keep only the outflow leg so transfers aren't suggested twice.
		// Unpaired transfers (e.g., Plaid/SimpleFIN mortgage or loan payments) are kept.
		if t.Type == "transfer" && t.TransferPairID != nil && *t.TransferPairID != "" && t.AmountCents > 0 {
			continue
		}
		rawName := t.DisplayName
		if t.MerchantName != nil && strings.TrimSpace(*t.MerchantName) != "" {
			rawName = *t.MerchantName
		}
		norm := NormalizeMatchKey(rawName)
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

	// Build normalized lookup of existing active rules (both name and match pattern)
	// so enriched rule names (e.g. "Mortgage 3455 Payment") still suppress duplicates.
	existingByAcc := make(map[string][]string)
	for _, r := range existingRules {
		if !r.IsActive {
			continue
		}
		if n := NormalizeMatchKey(r.Name); n != "" {
			existingByAcc[r.AccountID] = append(existingByAcc[r.AccountID], n)
		}
		if r.MatchMerchantPattern != nil {
			if p := NormalizeMatchKey(*r.MatchMerchantPattern); p != "" {
				existingByAcc[r.AccountID] = append(existingByAcc[r.AccountID], p)
			}
		}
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
		hasPairedTransfer := false
		for i, t := range g.txns {
			sumAmt += t.AmountCents
			if t.AmountCents < minAmt {
				minAmt = t.AmountCents
			}
			if t.AmountCents > maxAmt {
				maxAmt = t.AmountCents
			}
			if t.TransferPairID != nil && *t.TransferPairID != "" {
				hasPairedTransfer = true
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

		// Prefer recent settled amount for step changes (e.g., mortgage escrow adjustments or price hikes).
		latest := g.txns[len(g.txns)-1]
		expectedAmt := avgAmt
		if len(g.txns) >= 2 && g.txns[len(g.txns)-1].AmountCents == g.txns[len(g.txns)-2].AmountCents {
			expectedAmt = latest.AmountCents
		} else {
			tailStart := len(g.txns) - 3
			if tailStart < 0 {
				tailStart = 0
			}
			var tailSum int64
			tailCount := 0
			for i := tailStart; i < len(g.txns); i++ {
				tailSum += g.txns[i].AmountCents
				tailCount++
			}
			if tailCount > 0 {
				expectedAmt = tailSum / int64(tailCount)
			}
		}

		// Most recent category assigned in the group.
		var catID, catName *string
		for i := len(g.txns) - 1; i >= 0; i-- {
			if g.txns[i].CategoryID != nil && *g.txns[i].CategoryID != "" {
				cID := *g.txns[i].CategoryID
				catID = &cID
				if g.txns[i].CategoryName != nil && *g.txns[i].CategoryName != "" {
					cName := *g.txns[i].CategoryName
					catName = &cName
				}
				break
			}
		}

		accType := accountTypes[g.accountID]
		txnType := "expense"
		if hasPairedTransfer {
			txnType = "transfer"
		} else if latest.Type == "expense" || latest.Type == "income" {
			if expectedAmt > 0 {
				txnType = "income"
			} else {
				txnType = "expense"
			}
		} else {
			// Unpaired transfer (e.g. mortgage/loan payment or categorized bill payment).
			if (accType == "loan" || accType == "liability") && expectedAmt < 0 {
				txnType = "expense"
			} else if catID != nil && expectedAmt < 0 {
				txnType = "expense"
			} else {
				txnType = "transfer"
			}
		}

		rawPattern := strings.TrimSpace(latest.DisplayName)
		if latest.MerchantName != nil && strings.TrimSpace(*latest.MerchantName) != "" {
			rawPattern = strings.TrimSpace(*latest.MerchantName)
		}
		if rawPattern == "" {
			rawPattern = g.displayName
		}
		suggestedName := rawPattern
		if genericPaymentLabels[g.normKey] && strings.TrimSpace(g.accountName) != "" {
			suggestedName = strings.TrimSpace(g.accountName) + " " + rawPattern
		}

		lastDate := latest.Date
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
			AccountType:        accType,
			SuggestedName:      suggestedName,
			MatchPattern:       rawPattern,
			CategoryID:         catID,
			CategoryName:       catName,
			AverageAmountCents: expectedAmt,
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
	case days >= 25 && days <= 35:
		return "monthly"
	case days >= 82 && days <= 98:
		return "quarterly"
	case days >= 350 && days <= 380:
		return "yearly"
	default:
		return ""
	}
}

// NormalizeMatchKey lowercases and strips punctuation/numbers so recurring rules
// and transaction descriptions can be matched consistently.
func NormalizeMatchKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonAlphaRegex.ReplaceAllString(s, " ")
	s = multiSpaceRegex.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
