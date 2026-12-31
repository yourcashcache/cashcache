package rewards

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"cashcache/internal/domain"
)

var cheatSheetCategories = []string{
	"Groceries",
	"Dining Out",
	"Travel",
	"Transportation",
	"Subscriptions",
	"Utilities",
	"Shopping",
	"Entertainment",
	"Healthcare",
	"Everything Else",
}

func isCashbackCategoryName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "cash back & rewards", "cash back", "cashback", "rewards", "cash back & rebates":
		return true
	default:
		return false
	}
}

func periodKeyForDate(dateStr, capPeriod string) string {
	if len(dateStr) < 7 {
		return dateStr
	}
	switch capPeriod {
	case "monthly":
		return dateStr[:7]
	case "quarterly":
		yr := dateStr[:4]
		m, err := strconv.Atoi(dateStr[5:7])
		if err != nil || m < 1 || m > 12 {
			return yr
		}
		q := ((m - 1) / 3) + 1
		return fmt.Sprintf("%s-Q%d", yr, q)
	case "annual":
		return dateStr[:4]
	default:
		return ""
	}
}

func txnMerchantText(t domain.Transaction) string {
	m := ""
	if t.MerchantName != nil {
		m = *t.MerchantName
	}
	return strings.ToLower(strings.TrimSpace(m + " " + t.DisplayName + " " + t.OriginalDescription))
}

func ruleMatches(r RewardRule, categoryLower, merchantLower string) bool {
	for _, ex := range r.ExcludeMerchants {
		ex = strings.ToLower(strings.TrimSpace(ex))
		if ex != "" && strings.Contains(merchantLower, ex) {
			return false
		}
	}
	ruleCat := strings.ToLower(strings.TrimSpace(r.Category))
	hasMerchants := len(r.MerchantContains) > 0
	if hasMerchants {
		matchedMerchant := false
		for _, sub := range r.MerchantContains {
			sub = strings.ToLower(strings.TrimSpace(sub))
			if sub != "" && strings.Contains(merchantLower, sub) {
				matchedMerchant = true
				break
			}
		}
		if !matchedMerchant {
			return false
		}
		if ruleCat != "" && ruleCat != categoryLower {
			return false
		}
		return true
	}
	return ruleCat != "" && ruleCat == categoryLower
}

func ruleLabel(r RewardRule) string {
	if len(r.MerchantContains) > 0 && r.Category == "" {
		return strings.Join(r.MerchantContains[:min(2, len(r.MerchantContains))], ", ")
	}
	if r.Category != "" {
		return r.Category
	}
	return "Bonus"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func resolveCreditProfiles(accounts []domain.Account, catalog CatalogFile, profiles map[string]CardProfile) (order []string, cardByID map[string]*CardSummary, activeIDs []string) {
	cardByID = make(map[string]*CardSummary)
	order = make([]string, 0)
	activeIDs = make([]string, 0)

	for _, acc := range accounts {
		if acc.IsHidden || strings.ToLower(acc.Type) != "credit" {
			continue
		}
		var profile CardProfile
		var conf float64
		if saved, ok := profiles[acc.ID]; ok {
			profile = saved
			profile.AccountID = acc.ID
			profile.Customized = true
			if profile.Currency == "" {
				profile.Currency = "cashback"
			}
			if profile.PointValueCents <= 0 {
				profile.PointValueCents = 1
			}
			if profile.CardName == "" {
				profile.CardName = acc.Name
			}
			conf = 1.0
		} else if matched, score := MatchCard(acc, catalog.Cards); matched != nil {
			profile = ProfileFromCatalog(acc.ID, *matched, true)
			conf = score
		} else {
			inst := ""
			if acc.InstitutionName != nil {
				inst = *acc.InstitutionName
			}
			name := acc.Name
			if acc.CustomName != nil && strings.TrimSpace(*acc.CustomName) != "" {
				name = *acc.CustomName
			}
			profile = CardProfile{
				AccountID:       acc.ID,
				CardName:        name,
				Issuer:          inst,
				Currency:        "cashback",
				PointValueCents: 1,
				AnnualFeeCents:  0,
				BaseRate:        1,
				AutoMatched:     false,
			}
			conf = 0
		}
		inst := ""
		if acc.InstitutionName != nil {
			inst = *acc.InstitutionName
		}
		mask := ""
		if acc.Mask != nil {
			mask = *acc.Mask
		}
		cs := &CardSummary{
			AccountID:       acc.ID,
			AccountName:     acc.Name,
			InstitutionName: inst,
			Mask:            mask,
			Profile:         profile,
			MatchConfidence: math.Round(conf*100) / 100,
		}
		cardByID[acc.ID] = cs
		order = append(order, acc.ID)
		if !profile.Excluded {
			activeIDs = append(activeIDs, acc.ID)
		}
	}
	return order, cardByID, activeIDs
}

func bestUncappedRate(p CardProfile, catLower, merchantLower string) (rate float64, effPct float64) {
	rate = p.BaseRate
	for _, r := range p.Rules {
		if ruleMatches(r, catLower, merchantLower) && r.Rate > rate {
			rate = r.Rate
		}
	}
	effPct = math.Round(rate*p.PointValueCents*100) / 100
	return rate, effPct
}

// AnnotateTransactions attaches per-transaction EstimatedReward estimates onto
// credit card expense transactions in-place (ignoring caps for fast list annotation).
func AnnotateTransactions(txns []domain.Transaction, accounts []domain.Account, catalog CatalogFile, profiles map[string]CardProfile) {
	_, cardByID, activeIDs := resolveCreditProfiles(accounts, catalog, profiles)
	if len(activeIDs) == 0 {
		return
	}
	for i := range txns {
		t := &txns[i]
		if t.Status == "removed" || t.Type != "expense" || t.AmountCents >= 0 {
			continue
		}
		usedCS, ok := cardByID[t.AccountID]
		if !ok || usedCS.Profile.Excluded {
			continue
		}
		spend := -t.AmountCents
		catLower := ""
		if t.CategoryName != nil {
			catLower = strings.ToLower(strings.TrimSpace(*t.CategoryName))
		}
		merchantLower := txnMerchantText(*t)

		usedRate, usedEff := bestUncappedRate(usedCS.Profile, catLower, merchantLower)
		estCents := int64(math.Round(float64(spend) * usedEff / 100.0))

		bestCents := estCents
		bestEff := usedEff
		bestName := ""
		for _, aid := range activeIDs {
			if aid == usedCS.AccountID {
				continue
			}
			candCS := cardByID[aid]
			_, candEff := bestUncappedRate(candCS.Profile, catLower, merchantLower)
			candCents := int64(math.Round(float64(spend) * candEff / 100.0))
			if candCents > bestCents {
				bestCents = candCents
				bestEff = candEff
				bestName = candCS.Profile.CardName
			}
		}

		est := &domain.TransactionRewardEstimate{
			EstimatedCents: estCents,
			EffectivePct:   usedEff,
			Rate:           usedRate,
			Currency:       usedCS.Profile.Currency,
		}
		if missed := bestCents - estCents; missed > 0 {
			est.BestCardName = bestName
			est.BestEffectivePct = bestEff
			est.MissedCents = missed
		}
		t.EstimatedReward = est
	}
}

// Evaluate computes card summaries, spend-cap progress, missed-rewards audit,
// and Best Card to Use cheat sheet across all non-hidden credit card accounts.
func Evaluate(in EvalInput) RewardsReport {
	report := RewardsReport{
		Enabled:               true,
		Range:                 in.Range,
		PeriodStart:           in.PeriodStart,
		PeriodEnd:             in.PeriodEnd,
		CatalogVersion:        in.Catalog.Version,
		CatalogSource:         in.Catalog.Source,
		Cards:                 []CardSummary{},
		CapProgress:           []CapProgressItem{},
		BestCardByCategory:    []CategoryBestCard{},
		MissedByCategory:      []MissedCategoryItem{},
		TopMissedTransactions: []MissedTxnItem{},
	}

	if in.PeriodDays <= 0 {
		in.PeriodDays = 90
	}

	// Build card summaries & active profiles.
	order, cardByID, activeIDs := resolveCreditProfiles(in.Accounts, in.Catalog, in.Profiles)
	for _, aid := range order {
		cs := cardByID[aid]
		report.Cards = append(report.Cards, *cs) // placeholder; replaced from cardByID below
		if !cs.Profile.Excluded {
			report.Summary.ActiveCardCount++
			report.Summary.TotalAnnualFeesCents += cs.Profile.AnnualFeeCents
		}
	}

	// Tally actual cash back inflows across all non-hidden accounts in the window.
	for _, t := range in.Transactions {
		if t.Status == "removed" {
			continue
		}
		if t.Date < in.PeriodStart || t.Date > in.PeriodEnd {
			continue
		}
		if t.AmountCents > 0 && t.CategoryName != nil && isCashbackCategoryName(*t.CategoryName) {
			report.Summary.ActualCashbackInflowsCents += t.AmountCents
		}
	}

	// Filter & sort credit card expense transactions chronologically for accurate cap splitting.
	txns := make([]domain.Transaction, 0)
	for _, t := range in.Transactions {
		if t.Status == "removed" || t.Type != "expense" || t.AmountCents >= 0 {
			continue
		}
		if t.Date < in.PeriodStart || t.Date > in.PeriodEnd {
			continue
		}
		cs, ok := cardByID[t.AccountID]
		if !ok || cs.Profile.Excluded {
			continue
		}
		txns = append(txns, t)
	}
	sort.Slice(txns, func(i, j int) bool {
		if txns[i].Date != txns[j].Date {
			return txns[i].Date < txns[j].Date
		}
		return txns[i].ID < txns[j].ID
	})

	type capKey struct {
		accountID string
		ruleIdx   int
		periodKey string
	}
	capUsed := make(map[capKey]int64)

	// calcForCard evaluates one transaction against a card profile.
	// If consume is true, capUsed is updated for capped rules matched.
	calcForCard := func(cs *CardSummary, amountCents int64, dateStr, catLower, merchantLower string, consume bool) (rewardCents int64, effPct float64) {
		p := cs.Profile
		remaining := amountCents
		var totalRewardFloat float64

		// Gather matching rules ordered by descending rate.
		type indexedRule struct {
			idx  int
			rule RewardRule
		}
		matches := make([]indexedRule, 0, len(p.Rules))
		for ri, r := range p.Rules {
			if ruleMatches(r, catLower, merchantLower) && r.Rate > p.BaseRate {
				matches = append(matches, indexedRule{idx: ri, rule: r})
			}
		}
		sort.SliceStable(matches, func(i, j int) bool {
			return matches[i].rule.Rate > matches[j].rule.Rate
		})

		for _, mr := range matches {
			if remaining <= 0 {
				break
			}
			chunk := remaining
			if mr.rule.CapCents > 0 && mr.rule.CapPeriod != "" {
				pk := periodKeyForDate(dateStr, mr.rule.CapPeriod)
				ck := capKey{accountID: cs.AccountID, ruleIdx: mr.idx, periodKey: pk}
				used := capUsed[ck]
				headroom := mr.rule.CapCents - used
				if headroom <= 0 {
					continue
				}
				if chunk > headroom {
					chunk = headroom
				}
				if consume {
					capUsed[ck] = used + chunk
				}
			}
			totalRewardFloat += float64(chunk) * (mr.rule.Rate * p.PointValueCents / 100.0)
			remaining -= chunk
		}
		if remaining > 0 {
			totalRewardFloat += float64(remaining) * (p.BaseRate * p.PointValueCents / 100.0)
		}
		rewardCents = int64(math.Round(totalRewardFloat))
		if amountCents > 0 {
			effPct = math.Round((totalRewardFloat/float64(amountCents))*10000) / 100
		}
		return rewardCents, effPct
	}

	type catAgg struct {
		spend   int64
		actual  int64
		optimal int64
		missed  int64
		bestMap map[string]int64 // cardName -> missed attributed
		bestID  map[string]string
	}
	catStats := make(map[string]*catAgg)
	missedList := make([]MissedTxnItem, 0)

	for _, t := range txns {
		spend := -t.AmountCents
		catName := "Uncategorized"
		if t.CategoryName != nil && strings.TrimSpace(*t.CategoryName) != "" {
			catName = strings.TrimSpace(*t.CategoryName)
		}
		catLower := strings.ToLower(catName)
		merchantLower := txnMerchantText(t)
		usedCS := cardByID[t.AccountID]

		// Determine optimal card BEFORE consuming cap on the used card, without consuming other cards' caps.
		// Check actual on used card first (consuming cap so subsequent txns see accurate remaining headroom).
		actualCents, usedEffPct := calcForCard(usedCS, spend, t.Date, catLower, merchantLower, true)

		bestCents := actualCents
		bestEffPct := usedEffPct
		bestCS := usedCS
		for _, aid := range activeIDs {
			if aid == usedCS.AccountID {
				continue
			}
			candCS := cardByID[aid]
			candCents, candEff := calcForCard(candCS, spend, t.Date, catLower, merchantLower, false)
			if candCents > bestCents {
				bestCents = candCents
				bestEffPct = candEff
				bestCS = candCS
			}
		}

		missed := bestCents - actualCents
		if missed < 0 {
			missed = 0
		}

		usedCS.SpendCents += spend
		usedCS.EstimatedRewardsCents += actualCents
		report.Summary.TotalSpendCents += spend
		report.Summary.EstimatedRewardsCents += actualCents
		report.Summary.OptimalRewardsCents += bestCents
		report.Summary.MissedRewardsCents += missed

		agg := catStats[catName]
		if agg == nil {
			agg = &catAgg{bestMap: make(map[string]int64), bestID: make(map[string]string)}
			catStats[catName] = agg
		}
		agg.spend += spend
		agg.actual += actualCents
		agg.optimal += bestCents
		agg.missed += missed
		if missed > 0 {
			agg.bestMap[bestCS.Profile.CardName] += missed
			agg.bestID[bestCS.Profile.CardName] = bestCS.AccountID
			displayMerchant := t.DisplayName
			if strings.TrimSpace(displayMerchant) == "" {
				displayMerchant = t.OriginalDescription
			}
			missedList = append(missedList, MissedTxnItem{
				TransactionID:      t.ID,
				Date:               t.Date,
				Merchant:           displayMerchant,
				Category:           catName,
				AmountCents:        spend,
				UsedAccountID:      usedCS.AccountID,
				UsedCardName:       usedCS.Profile.CardName,
				UsedEffectivePct:   usedEffPct,
				ActualRewardsCents: actualCents,
				BestAccountID:      bestCS.AccountID,
				BestCardName:       bestCS.Profile.CardName,
				BestEffectivePct:   bestEffPct,
				BestRewardsCents:   bestCents,
				MissedCents:        missed,
			})
		}
	}

	if report.Summary.TotalSpendCents > 0 {
		report.Summary.AvgEffectiveReturnPct = math.Round((float64(report.Summary.EstimatedRewardsCents)/float64(report.Summary.TotalSpendCents))*10000) / 100
	}

	// Finalize CardSummaries with annualized rewards and net annual value.
	finalCards := make([]CardSummary, 0, len(report.Cards))
	for _, placeholder := range report.Cards {
		cs := cardByID[placeholder.AccountID]
		if cs.SpendCents > 0 {
			cs.EffectiveReturnPct = math.Round((float64(cs.EstimatedRewardsCents)/float64(cs.SpendCents))*10000) / 100
		}
		cs.AnnualizedRewardsCents = int64(math.Round(float64(cs.EstimatedRewardsCents) * 365.0 / float64(in.PeriodDays)))
		cs.NetAnnualValueCents = cs.AnnualizedRewardsCents - cs.Profile.AnnualFeeCents
		finalCards = append(finalCards, *cs)
	}
	sort.Slice(finalCards, func(i, j int) bool {
		if finalCards[i].Profile.Excluded != finalCards[j].Profile.Excluded {
			return !finalCards[i].Profile.Excluded
		}
		if finalCards[i].SpendCents != finalCards[j].SpendCents {
			return finalCards[i].SpendCents > finalCards[j].SpendCents
		}
		return finalCards[i].Profile.CardName < finalCards[j].Profile.CardName
	})
	report.Cards = finalCards

	// Build CapProgress for every capped rule on active cards for the current period ending in PeriodEnd.
	for _, aid := range activeIDs {
		cs := cardByID[aid]
		for ri, r := range cs.Profile.Rules {
			if r.CapCents <= 0 || r.CapPeriod == "" {
				continue
			}
			pk := periodKeyForDate(in.PeriodEnd, r.CapPeriod)
			spent := capUsed[capKey{accountID: aid, ruleIdx: ri, periodKey: pk}]
			pct := 0.0
			if r.CapCents > 0 {
				pct = math.Round((float64(spent)/float64(r.CapCents))*1000) / 10
				if pct > 100 {
					pct = 100
				}
			}
			report.CapProgress = append(report.CapProgress, CapProgressItem{
				AccountID:    aid,
				AccountName:  cs.AccountName,
				CardName:     cs.Profile.CardName,
				Label:        ruleLabel(r),
				CapPeriod:    r.CapPeriod,
				PeriodKey:    pk,
				SpentCents:   spent,
				CapCents:     r.CapCents,
				UsedPct:      pct,
				Rate:         r.Rate,
				EffectivePct: math.Round(r.Rate*cs.Profile.PointValueCents*100) / 100,
				Note:         r.Note,
			})
		}
	}
	sort.Slice(report.CapProgress, func(i, j int) bool {
		if report.CapProgress[i].UsedPct != report.CapProgress[j].UsedPct {
			return report.CapProgress[i].UsedPct > report.CapProgress[j].UsedPct
		}
		return report.CapProgress[i].CardName < report.CapProgress[j].CardName
	})

	// Build "Best Card to Use" cheat sheet.
	for _, cat := range cheatSheetCategories {
		catLower := strings.ToLower(cat)
		var best *CategoryBestCard
		for _, aid := range activeIDs {
			cs := cardByID[aid]
			p := cs.Profile
			rate := p.BaseRate
			note := "Base rate"
			if cat != "Everything Else" {
				for _, r := range p.Rules {
					if len(r.MerchantContains) > 0 {
						continue
					}
					if strings.ToLower(strings.TrimSpace(r.Category)) == catLower && r.Rate > rate {
						rate = r.Rate
						note = r.Note
					}
				}
			}
			eff := math.Round(rate*p.PointValueCents*100) / 100
			if best == nil || eff > best.EffectivePct || (eff == best.EffectivePct && p.AnnualFeeCents < cardByID[best.AccountID].Profile.AnnualFeeCents) {
				best = &CategoryBestCard{
					Category:     cat,
					AccountID:    aid,
					AccountName:  cs.AccountName,
					CardName:     p.CardName,
					Rate:         rate,
					Currency:     p.Currency,
					EffectivePct: eff,
					Note:         note,
				}
			}
		}
		if best != nil {
			report.BestCardByCategory = append(report.BestCardByCategory, *best)
		}
	}

	// Build MissedByCategory sorted by missed value descending.
	for cat, agg := range catStats {
		if agg.missed <= 0 {
			continue
		}
		var topName string
		var topMissed int64
		for name, m := range agg.bestMap {
			if m > topMissed {
				topMissed = m
				topName = name
			}
		}
		report.MissedByCategory = append(report.MissedByCategory, MissedCategoryItem{
			Category:            cat,
			SpendCents:          agg.spend,
			ActualRewardsCents:  agg.actual,
			OptimalRewardsCents: agg.optimal,
			MissedCents:         agg.missed,
			BestCardName:        topName,
			BestAccountID:       agg.bestID[topName],
		})
	}
	sort.Slice(report.MissedByCategory, func(i, j int) bool {
		return report.MissedByCategory[i].MissedCents > report.MissedByCategory[j].MissedCents
	})

	// Top 15 missed transactions.
	sort.Slice(missedList, func(i, j int) bool {
		if missedList[i].MissedCents != missedList[j].MissedCents {
			return missedList[i].MissedCents > missedList[j].MissedCents
		}
		return missedList[i].Date > missedList[j].Date
	})
	if len(missedList) > 15 {
		missedList = missedList[:15]
	}
	report.TopMissedTransactions = missedList

	return report
}
