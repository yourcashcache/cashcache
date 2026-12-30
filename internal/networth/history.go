package networth

import (
	"math"
	"strings"
	"time"

	"cashcache/internal/domain"
)

const dateLayout = "2006-01-02"

// BuildHistory produces a daily net worth series carrying forward the latest balance snapshot
// on or before each date, bucketed into cash, investments, other assets, and liabilities.
func BuildHistory(
	accounts []domain.Account,
	snapshots []domain.BalanceSnapshot,
	rangeKey string,
	today string,
) domain.NetWorthHistory {
	rangeKey = strings.ToUpper(strings.TrimSpace(rangeKey))
	if rangeKey == "" {
		rangeKey = "6M"
	}

	todayTime, err := time.Parse(dateLayout, today)
	if err != nil {
		todayTime = time.Now().UTC().Truncate(24 * time.Hour)
		today = todayTime.Format(dateLayout)
	}

	// Filter to accounts included in net worth.
	nwAccounts := make([]domain.Account, 0, len(accounts))
	snapsByAcc := make(map[string][]domain.BalanceSnapshot)
	earliestSnap := today
	for _, a := range accounts {
		if a.IncludeInNetWorth {
			nwAccounts = append(nwAccounts, a)
		}
	}
	for _, s := range snapshots {
		snapsByAcc[s.AccountID] = append(snapsByAcc[s.AccountID], s)
		if s.SnapshotDate != "" && s.SnapshotDate < earliestSnap {
			earliestSnap = s.SnapshotDate
		}
	}

	var startTime time.Time
	switch rangeKey {
	case "1M":
		startTime = todayTime.AddDate(0, 0, -30)
	case "3M":
		startTime = todayTime.AddDate(0, 0, -90)
	case "6M":
		startTime = todayTime.AddDate(0, 0, -180)
	case "YTD":
		startTime = time.Date(todayTime.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "1Y":
		startTime = todayTime.AddDate(-1, 0, 0)
	case "ALL":
		if e, err := time.Parse(dateLayout, earliestSnap); err == nil {
			startTime = e
		} else {
			startTime = todayTime.AddDate(0, 0, -30)
		}
		// Cap maximum daily span to 15 years to prevent DoS from ancient snapshot dates.
		maxStart := todayTime.AddDate(-15, 0, 0)
		if startTime.Before(maxStart) {
			startTime = maxStart
		}
		if todayTime.Sub(startTime) < 7*24*time.Hour {
			startTime = todayTime.AddDate(0, 0, -7)
		}
	default:
		rangeKey = "6M"
		startTime = todayTime.AddDate(0, 0, -180)
	}
	startDate := startTime.Format(dateLayout)

	// Maintain per-account pointer into sorted snapshot slices.
	cursors := make(map[string]int, len(nwAccounts))
	currentVals := make(map[string]int64, len(nwAccounts))
	for _, a := range nwAccounts {
		list := snapsByAcc[a.ID]
		if len(list) == 0 {
			currentVals[a.ID] = a.CurrentBalanceCents
			continue
		}
		// Seed with earliest snapshot if all snapshots are after startDate, or advance to <= startDate.
		val := list[0].BalanceCents
		idx := 0
		for idx < len(list) && list[idx].SnapshotDate <= startDate {
			val = list[idx].BalanceCents
			idx++
		}
		cursors[a.ID] = idx
		currentVals[a.ID] = val
	}

	series := make([]domain.NetWorthPoint, 0)
	for cur := startTime; !cur.After(todayTime); cur = cur.AddDate(0, 0, 1) {
		dayISO := cur.Format(dateLayout)
		var pt domain.NetWorthPoint
		pt.Date = dayISO

		for _, a := range nwAccounts {
			list := snapsByAcc[a.ID]
			idx := cursors[a.ID]
			for idx < len(list) && list[idx].SnapshotDate <= dayISO {
				currentVals[a.ID] = list[idx].BalanceCents
				idx++
			}
			cursors[a.ID] = idx

			bal := currentVals[a.ID]
			if dayISO == today {
				bal = a.CurrentBalanceCents
			}
			bal = a.ApplyOwnership(bal)

			switch a.Type {
			case "depository":
				pt.CashCents += bal
			case "investment":
				pt.InvestmentsCents += bal
			case "asset":
				pt.OtherAssetsCents += bal
			case "credit", "loan", "liability":
				if bal < 0 {
					bal = -bal
				}
				pt.LiabilitiesCents += bal
			}
		}
		pt.NetWorthCents = pt.CashCents + pt.InvestmentsCents + pt.OtherAssetsCents - pt.LiabilitiesCents
		series = append(series, pt)
	}

	var curNW, firstNW, cash, inv, other, liab int64
	if len(series) > 0 {
		firstNW = series[0].NetWorthCents
		last := series[len(series)-1]
		curNW = last.NetWorthCents
		cash = last.CashCents
		inv = last.InvestmentsCents
		other = last.OtherAssetsCents
		liab = last.LiabilitiesCents
	}
	change := curNW - firstNW
	var changePct float64
	if firstNW != 0 {
		changePct = math.Round((float64(change)/math.Abs(float64(firstNW)))*10000) / 100
	}

	return domain.NetWorthHistory{
		Range:                rangeKey,
		StartDate:            startDate,
		EndDate:              today,
		CurrentNetWorthCents: curNW,
		ChangeCents:          change,
		ChangePct:            changePct,
		CashCents:            cash,
		InvestmentsCents:     inv,
		OtherAssetsCents:     other,
		LiabilitiesCents:     liab,
		Series:               series,
		Accounts:             nwAccounts,
	}
}
