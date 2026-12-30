package api

import (
	"math"

	"cashcache/internal/domain"
)

func buildFinancialHealth(
	accounts []domain.Account,
	holdings []domain.HoldingView,
	curIncome, curExpense, housingCents int64,
	months int,
) domain.FinancialHealthSummary {
	if months < 1 {
		months = 1
	}
	var liquidCash, investable, totalAssets, totalLiab int64
	for _, a := range accounts {
		if !a.IncludeInNetWorth {
			continue
		}
		eff := a.ApplyOwnership(a.CurrentBalanceCents)
		switch a.Type {
		case "depository":
			if eff > 0 {
				liquidCash += eff
			}
			totalAssets += eff
		case "investment":
			investable += eff
			totalAssets += eff
		case "asset":
			totalAssets += eff
		case "credit", "loan", "liability":
			if eff < 0 {
				totalLiab += -eff
			} else {
				totalLiab += eff
			}
		}
	}
	// Include money market / cash sweep funds inside investments in liquid cash count.
	for _, h := range holdings {
		if h.AssetClass == "cash" || h.SecurityType == "cash" {
			liquidCash += h.MarketValueCents
		}
	}

	nw := totalAssets - totalLiab
	avgInc := curIncome / int64(months)
	avgExp := curExpense / int64(months)
	avgSav := avgInc - avgExp

	savRate := 0.0
	if avgInc > 0 {
		savRate = math.Round((float64(avgSav)/float64(avgInc))*1000) / 10
	}
	runway := 0.0
	if avgExp > 0 {
		runway = math.Round((float64(liquidCash)/float64(avgExp))*10) / 10
	}
	debtToAsset := 0.0
	if totalAssets > 0 {
		debtToAsset = math.Round((float64(totalLiab)/float64(totalAssets))*1000) / 10
	}
	housingRatio := 0.0
	if curIncome > 0 {
		housingRatio = math.Round((float64(housingCents)/float64(curIncome))*1000) / 10
	}

	fireTarget := avgExp * 12 * 25
	firePct := 0.0
	var yearsPtr *float64
	if fireTarget > 0 {
		firePct = math.Round((float64(investable)/float64(fireTarget))*1000) / 10
		if investable >= fireTarget {
			z := 0.0
			yearsPtr = &z
		} else if avgSav > 0 {
			bal := float64(investable)
			target := float64(fireTarget)
			annualContrib := float64(avgSav * 12)
			for y := 1; y <= 60; y++ {
				bal = bal*1.05 + annualContrib
				if bal >= target {
					yf := float64(y)
					yearsPtr = &yf
					break
				}
			}
		}
	}

	return domain.FinancialHealthSummary{
		LiquidCashCents:        liquidCash,
		InvestableAssetsCents:  investable,
		TotalAssetsCents:       totalAssets,
		TotalLiabilitiesCents:  totalLiab,
		NetWorthCents:          nw,
		AvgMonthlyIncomeCents:  avgInc,
		AvgMonthlyExpenseCents: avgExp,
		AvgMonthlySavingsCents: avgSav,
		SavingsRatePct:         savRate,
		EmergencyRunwayMonths:  runway,
		DebtToAssetPct:         debtToAsset,
		HousingRatioPct:        housingRatio,
		FIRETargetCents:        fireTarget,
		FIREProgressPct:        firePct,
		EstimatedYearsToFIRE:   yearsPtr,
	}
}
