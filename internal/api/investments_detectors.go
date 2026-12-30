package api

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"cashcache/internal/domain"
)

func isReinvestDividend(tx domain.InvestmentTransactionView) bool {
	if tx.Subtype != "dividend" {
		return false
	}
	if tx.QuantityMicros <= 0 {
		return false
	}
	d := strings.ToLower(tx.Description)
	return strings.Contains(d, "reinvest") || strings.Contains(d, "drip") || strings.Contains(d, "buy")
}

type washSaleStatus struct {
	Risk      bool
	InIRA     bool
	Details   string
	ClearDate string
}

func checkWashSaleRisk(
	allTxns []domain.InvestmentTransactionView,
	accBucketByID map[string]string,
	securityID, ticker string,
	now time.Time,
) washSaleStatus {
	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	todayStr := now.UTC().Format("2006-01-02")
	cutoffStr := now.UTC().AddDate(0, 0, -30).Format("2006-01-02")

	var matchCount int
	var inIRA bool
	var latestDate string
	var latestAcc string
	var latestReason string

	for _, tx := range allTxns {
		if tx.Date < cutoffStr || tx.Date > todayStr {
			continue
		}
		txTicker := ""
		if tx.Ticker != nil {
			txTicker = strings.ToUpper(strings.TrimSpace(*tx.Ticker))
		}
		matches := false
		if tUpper != "" && txTicker == tUpper {
			matches = true
		} else if securityID != "" && tx.SecurityID != nil && *tx.SecurityID == securityID {
			matches = true
		}
		if !matches {
			continue
		}

		isPurchase := tx.Subtype == "buy" || isReinvestDividend(tx)
		if !isPurchase {
			continue
		}

		matchCount++
		bucket := accBucketByID[tx.AccountID]
		if bucket == "roth" || bucket == "tax_deferred" || bucket == "hsa" {
			inIRA = true
		}
		if tx.Date >= latestDate {
			latestDate = tx.Date
			latestAcc = tx.AccountName
			if tx.Subtype == "buy" {
				latestReason = "buy"
			} else {
				latestReason = "DRIP dividend reinvestment"
			}
		}
	}

	if matchCount == 0 {
		return washSaleStatus{}
	}

	clearDate := ""
	if dt, err := time.Parse("2006-01-02", latestDate); err == nil {
		clearDate = dt.AddDate(0, 0, 31).Format("2006-01-02")
	}

	details := fmt.Sprintf("Recent %s in %s on %s (%d purchase%s in last 30d).", latestReason, latestAcc, latestDate, matchCount, pluralS(matchCount))
	if inIRA {
		details = fmt.Sprintf("IRA/tax-advantaged %s in %s on %s — wash sale inside an IRA can permanently disallow the loss.", latestReason, latestAcc, latestDate)
	}

	return washSaleStatus{
		Risk:      true,
		InIRA:     inIRA,
		Details:   details,
		ClearDate: clearDate,
	}
}

func inferHoldingPeriod(allTxns []domain.InvestmentTransactionView, accountID, securityID, ticker string, now time.Time) string {
	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	cutoff := now.UTC().AddDate(-1, 0, 0).Format("2006-01-02")
	var hasShort, hasLong bool
	for _, tx := range allTxns {
		if tx.AccountID != accountID {
			continue
		}
		if tx.Subtype != "buy" && !isReinvestDividend(tx) {
			continue
		}
		txTicker := ""
		if tx.Ticker != nil {
			txTicker = strings.ToUpper(strings.TrimSpace(*tx.Ticker))
		}
		if (securityID != "" && tx.SecurityID != nil && *tx.SecurityID == securityID) || (tUpper != "" && txTicker == tUpper) {
			if tx.Date > cutoff {
				hasShort = true
			} else {
				hasLong = true
			}
		}
	}
	switch {
	case hasShort && hasLong:
		return "mixed"
	case hasShort:
		return "short_term"
	case hasLong:
		return "long_term"
	default:
		return "unknown"
	}
}

func isMoneyMarketHolding(ticker, name string) bool {
	u := strings.ToUpper(ticker + " " + name)
	tokens := []string{
		"VMFXX", "SPAXX", "SWVXX", "FDRXX", "VMRXX", "SPRXX", "VUSXX", "TTTXX",
		"SNSXX", "FDLXX", "SGOV", "BIL", "USFR", "TFLO", "MONEY MARKET",
		"MMKT", "MMF", "TREASURY", "CASH RESERVES", "FEDERAL MONEY",
	}
	for _, tok := range tokens {
		if strings.Contains(u, tok) {
			return true
		}
	}
	return false
}

func isOrdinaryDividendSecurity(ticker, name, assetClass, secType string) bool {
	if assetClass == "fixed_income" || assetClass == "cash" || secType == "bond" || secType == "cash" {
		return true
	}
	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	if reitTickers[tUpper] {
		return true
	}
	lower := strings.ToLower(name)
	for _, tok := range []string{"reit", "real estate", "bond", "treasury", "money market", "cash reserve"} {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

func detectCadenceAndNextPay(dates []string, now time.Time) (string, string) {
	if len(dates) == 0 {
		return "", ""
	}
	sort.Strings(dates)
	latest := dates[len(dates)-1]
	oneYearAgo := now.UTC().AddDate(-1, 0, 0).Format("2006-01-02")
	count12M := 0
	for _, d := range dates {
		if d >= oneYearAgo {
			count12M++
		}
	}
	if count12M == 0 {
		count12M = len(dates)
	}

	var cadence string
	var stepMonths int
	switch {
	case count12M >= 10:
		cadence = "Monthly"
		stepMonths = 1
	case count12M >= 6:
		cadence = "Bi-Monthly"
		stepMonths = 2
	case count12M >= 3:
		cadence = "Quarterly"
		stepMonths = 3
	case count12M == 2:
		cadence = "Semi-Annual"
		stepMonths = 6
	default:
		cadence = "Annual"
		stepMonths = 12
	}

	nextPay := ""
	if dt, err := time.Parse("2006-01-02", latest); err == nil {
		cand := dt.AddDate(0, stepMonths, 0)
		today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
		for cand.Before(today) {
			cand = cand.AddDate(0, stepMonths, 0)
		}
		nextPay = cand.Format("2006-01-02")
	}
	return cadence, nextPay
}
