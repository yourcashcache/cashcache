package api

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/taxprofile"
)

func buildInvestmentAnalytics(
	holdings []domain.HoldingView,
	allRecentTxns []domain.InvestmentTransactionView,
	totalHoldings, totalTrackedMV, totalCost, totalGain int64,
	missingCBCount int,
	taxProfile taxprofile.Profile,
	resolved taxprofile.ResolvedRates,
	taxSaved bool,
	targets map[string]float64,
	expenseOverrides map[string]float64,
	liveERCache map[string]float64,
	now time.Time,
) domain.InvestmentAnalytics {
	now = now.UTC()
	oneYearAgo := now.AddDate(-1, 0, 0).Format("2006-01-02")
	yearStart := fmt.Sprintf("%04d-01-01", now.Year())

	out := domain.InvestmentAnalytics{
		TotalTrackedMarketValueCents: totalTrackedMV,
		MissingCostBasisCount:        missingCBCount,
		PositionsByTicker:            make([]domain.AggregatedPosition, 0),
		TaxLossCandidates:            make([]domain.TaxLossCandidate, 0),
		DividendsByHolding:           make([]domain.HoldingIncomeSummary, 0),
		TaxLocationInsights:          make([]domain.TaxLocationInsight, 0),
		Concentration:                domain.ConcentrationMetrics{Alerts: make([]string, 0)},
		TaxProfile: &domain.TaxProfileSummary{
			StateCode:             resolved.StateCode,
			StateName:             resolved.StateName,
			StateConfigured:       resolved.StateConfigured,
			FilingStatus:          taxProfile.FilingStatus,
			FederalMarginalPct:    resolved.FederalMarginalPct,
			EffectiveStateRatePct: resolved.EffectiveStateRatePct,
			LongTermCapGainsPct:   resolved.LongTermCapGainsPct,
			CombinedOrdinaryPct:   resolved.CombinedOrdinaryPct,
			HasStateIncomeTax:     resolved.HasStateIncomeTax,
			Saved:                 taxSaved,
		},
	}
	if totalHoldings > 0 {
		out.CostBasisCoveragePct = math.Round((float64(totalTrackedMV)/float64(totalHoldings))*1000) / 10
	}
	if totalCost > 0 {
		out.TotalUnrealizedGainPct = math.Round((float64(totalGain)/float64(totalCost))*1000) / 10
	}

	// Build account -> tax bucket map and holding lookup maps
	accBucketByID := make(map[string]string, len(holdings))
	holdingMetaByAccSec := make(map[string]domain.HoldingView, len(holdings))
	holdingMetaByAccTick := make(map[string]domain.HoldingView, len(holdings))
	for _, h := range holdings {
		accBucketByID[h.AccountID] = classifyTaxBucket(h.AccountSubtype)
		holdingMetaByAccSec[h.AccountID+":"+h.SecurityID] = h
		if h.Ticker != nil && strings.TrimSpace(*h.Ticker) != "" {
			holdingMetaByAccTick[h.AccountID+":"+strings.ToUpper(strings.TrimSpace(*h.Ticker))] = h
		}
	}

	// Also infer tax bucket for any tx whose account wasn't in holdings (fallback to account name heuristic)
	for _, tx := range allRecentTxns {
		if _, ok := accBucketByID[tx.AccountID]; !ok {
			accBucketByID[tx.AccountID] = classifyTaxBucket(tx.AccountName)
		}
	}

	// Filter trailing 12M transactions once for income, flows, and dividend forecast
	divBySecKey := make(map[string]*domain.HoldingIncomeSummary)
	divByTickerOnly := make(map[string]int64)
	var taxableCashDivInterest12M, taxableBondDivInterest12M int64
	var ytdQualDiv, ytdOrdDiv, ytdInterest, ytdCapGainsDist, ytdSellProceeds int64

	type divForecastAcc struct {
		label      string
		totalCents int64
		count      int
		lastMonth  time.Time
	}
	forecastByHolding := make(map[string]*divForecastAcc)

	for _, tx := range allRecentTxns {
		descLower := strings.ToLower(tx.Description)
		absAmt := tx.AmountCents
		if absAmt < 0 {
			absAmt = -absAmt
		}
		tb := accBucketByID[tx.AccountID]
		isTaxable := tb == "taxable"

		txTicker := ""
		if tx.Ticker != nil {
			txTicker = strings.ToUpper(strings.TrimSpace(*tx.Ticker))
		}
		secName := tx.Description
		if tx.SecurityName != nil && strings.TrimSpace(*tx.SecurityName) != "" {
			secName = strings.TrimSpace(*tx.SecurityName)
		}
		var hMeta domain.HoldingView
		hasMeta := false
		if tx.SecurityID != nil {
			hMeta, hasMeta = holdingMetaByAccSec[tx.AccountID+":"+*tx.SecurityID]
		}
		if !hasMeta && txTicker != "" {
			hMeta, hasMeta = holdingMetaByAccTick[tx.AccountID+":"+txTicker]
		}
		if !hasMeta {
			hMeta = domain.HoldingView{SecurityName: secName}
		}

		// YTD taxable income aggregation
		if isTaxable && tx.Date >= yearStart {
			isCapGainDist := strings.Contains(descLower, "capital gain")
			switch {
			case isCapGainDist:
				ytdCapGainsDist += absAmt
			case tx.Subtype == "interest":
				ytdInterest += absAmt
			case tx.Subtype == "dividend":
				if isOrdinaryDividendSecurity(txTicker, hMeta.SecurityName, hMeta.AssetClass, hMeta.SecurityType) {
					ytdOrdDiv += absAmt
				} else {
					ytdQualDiv += absAmt
				}
			case tx.Subtype == "sell":
				ytdSellProceeds += absAmt
			}
		}

		if tx.Date < oneYearAgo {
			continue
		}

		if strings.Contains(descLower, "restricted stock") && tx.QuantityMicros > 0 {
			out.Trailing12MRSUSharesMicros += tx.QuantityMicros
		}
		if strings.Contains(descLower, "capital gain") {
			out.Trailing12MCapGainsDistCents += absAmt
		}
		switch tx.Subtype {
		case "dividend", "interest":
			out.Trailing12MDividendsCents += absAmt
			posKey := txTicker
			if posKey == "" {
				posKey = strings.ToLower(secName)
			}
			rowKey := tx.AccountID + ":" + posKey
			sm, ok := divBySecKey[rowKey]
			if !ok {
				sm = &domain.HoldingIncomeSummary{
					Key:          rowKey,
					Ticker:       txTicker,
					SecurityName: secName,
					AccountName:  tx.AccountName,
					LastPaidDate: tx.Date,
				}
				divBySecKey[rowKey] = sm
			}
			sm.Trailing12MCents += absAmt
			sm.PaymentCount++
			if tx.Date > sm.LastPaidDate {
				sm.LastPaidDate = tx.Date
			}
			if posKey != "" {
				divByTickerOnly[posKey] += absAmt
			}

			// Track actual trailing yields for taxable cash & taxable bonds
			if isTaxable {
				if hMeta.AssetClass == "cash" || hMeta.SecurityType == "cash" || isMoneyMarketHolding(txTicker, secName) {
					taxableCashDivInterest12M += absAmt
				} else if hMeta.AssetClass == "fixed_income" || hMeta.SecurityType == "bond" {
					taxableBondDivInterest12M += absAmt
				}
			}

			// Track for forward 12M forecast
			if len(tx.Date) >= 7 {
				if dt, err := time.Parse("2006-01", tx.Date[:7]); err == nil {
					label := txTicker
					if label == "" {
						label = secName
						if len(label) > 18 {
							label = label[:18]
						}
					}
					fa, ok := forecastByHolding[rowKey]
					if !ok {
						fa = &divForecastAcc{label: label, lastMonth: dt}
						forecastByHolding[rowKey] = fa
					}
					fa.totalCents += absAmt
					fa.count++
					if dt.After(fa.lastMonth) {
						fa.lastMonth = dt
					}
				}
			}
		case "buy":
			out.Trailing12MBuysCents += absAmt
		case "sell":
			out.Trailing12MSellsCents += absAmt
		case "fee":
			out.Trailing12MFeesCents += absAmt
		}
	}

	out.Trailing12MNetFlowsCents = out.Trailing12MBuysCents - out.Trailing12MSellsCents
	out.ProjectedAnnualIncomeCents = out.Trailing12MDividendsCents
	if totalHoldings > 0 && out.Trailing12MDividendsCents > 0 {
		out.TrailingPortfolioYieldPct = math.Round((float64(out.Trailing12MDividendsCents)/float64(totalHoldings))*10000) / 100
	}
	if totalCost > 0 && out.Trailing12MDividendsCents > 0 {
		out.PortfolioYieldOnCostPct = math.Round((float64(out.Trailing12MDividendsCents)/float64(totalCost))*10000) / 100
	}

	// Aggregate positions by ticker/security, tax-loss candidates, charitable lots, fees, and bucket balances
	type posAgg struct {
		pos          domain.AggregatedPosition
		accounts     map[string]bool
		trackedCB    int64
		hasCB        bool
		trackedMVFor int64
	}
	posMap := make(map[string]*posAgg)
	var (
		taxableBondsCents, taxableCashCents, rothEquityCents int64
		taxableCashHasMMF                                    bool
		totalSingleStockCents, cashCents, unclassCents       int64
		weightedFeeNum                                       float64
		totalAnnualFeeCents                                  int64
		highFeeCount                                         int
		unknownERCount                                       int
	)
	taxAdvByClass := make(map[string]int64)
	taxableByClass := make(map[string]int64)
	tlhClasses := make(map[string]bool)
	charitable := make([]domain.CharitableLotCandidate, 0)
	feeBySec := make(map[string]*domain.HoldingFeeItem)

	for _, h := range holdings {
		ticker := ""
		if h.Ticker != nil {
			ticker = strings.ToUpper(strings.TrimSpace(*h.Ticker))
		}
		key := ticker
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(h.SecurityName))
		}
		pa, ok := posMap[key]
		if !ok {
			pa = &posAgg{
				pos: domain.AggregatedPosition{
					Key:               key,
					PrimarySecurityID: h.SecurityID,
					Ticker:            ticker,
					SecurityName:      h.SecurityName,
					AssetClass:        h.AssetClass,
					SecurityType:      h.SecurityType,
				},
				accounts: make(map[string]bool),
			}
			posMap[key] = pa
		}
		pa.accounts[h.AccountID] = true
		pa.pos.QuantityMicros += h.QuantityMicros
		pa.pos.MarketValueCents += h.MarketValueCents
		if h.CostBasisCents != nil && *h.CostBasisCents >= 0 {
			pa.hasCB = true
			pa.trackedCB += *h.CostBasisCents
			pa.trackedMVFor += h.MarketValueCents
		}

		// Expense ratio tracking
		erPct, erSrc, erKnown := resolveExpenseRatio(h.SecurityID, ticker, h.SecurityType, h.AssetClass, expenseOverrides, liveERCache)
		if erKnown && h.MarketValueCents > 0 {
			annFee := int64(math.Round(float64(h.MarketValueCents) * (erPct / 100.0)))
			weightedFeeNum += float64(h.MarketValueCents) * erPct
			totalAnnualFeeCents += annFee
			pa.pos.AnnualFeeCents += annFee
			if pa.pos.ExpenseRatioPct == nil {
				v := erPct
				pa.pos.ExpenseRatioPct = &v
			}

			fiKey := h.SecurityID
			if ticker != "" {
				fiKey = ticker
			}
			fi, exists := feeBySec[fiKey]
			if !exists {
				isHigh := erPct >= 0.25
				var alts []string
				var potSavings int64
				if isHigh {
					highFeeCount++
					alts, _ = lowerCostAlternativesFor(ticker, h.AssetClass)
				}
				fi = &domain.HoldingFeeItem{
					SecurityID:                  h.SecurityID,
					Ticker:                      ticker,
					SecurityName:                h.SecurityName,
					ExpenseRatioPct:             erPct,
					Source:                      erSrc,
					HighFeeFlag:                 isHigh,
					LowerCostAlternatives:       alts,
					PotentialAnnualSavingsCents: potSavings,
				}
				feeBySec[fiKey] = fi
			}
			fi.MarketValueCents += h.MarketValueCents
			fi.AnnualFeeCents += annFee
		} else if !erKnown && h.MarketValueCents > 0 && h.SecurityType != "equity" && h.SecurityType != "cash" && h.AssetClass != "cash" {
			fiKey := h.SecurityID
			if ticker != "" {
				fiKey = ticker
			}
			fi, exists := feeBySec[fiKey]
			if !exists {
				unknownERCount++
				fi = &domain.HoldingFeeItem{
					SecurityID:      h.SecurityID,
					Ticker:          ticker,
					SecurityName:    h.SecurityName,
					ExpenseRatioPct: 0,
					Source:          "unknown",
					UnknownER:       true,
				}
				feeBySec[fiKey] = fi
			}
			fi.MarketValueCents += h.MarketValueCents
		}

		// Attach holding MV & cost basis to dividend summaries
		rowKey := h.AccountID + ":" + key
		if sm, ok := divBySecKey[rowKey]; ok {
			sm.MarketValueCents += h.MarketValueCents
			if h.MarketValueCents > 0 {
				sm.TrailingYieldPct = math.Round((float64(sm.Trailing12MCents)/float64(h.MarketValueCents))*10000) / 100
			}
			if h.CostBasisCents != nil && *h.CostBasisCents > 0 {
				sm.YieldOnCostPct = math.Round((float64(sm.Trailing12MCents)/float64(*h.CostBasisCents))*10000) / 100
			}
		}

		if h.AssetClass == "cash" || h.SecurityType == "cash" {
			cashCents += h.MarketValueCents
		}
		if h.AssetClass == "" || h.AssetClass == "unclassified" {
			unclassCents += h.MarketValueCents
		}
		if h.SecurityType == "equity" {
			totalSingleStockCents += h.MarketValueCents
		}

		tb := classifyTaxBucket(h.AccountSubtype)
		if tb == "taxable" {
			taxableByClass[h.AssetClass] += h.MarketValueCents
			if h.AssetClass == "fixed_income" || h.SecurityType == "bond" {
				taxableBondsCents += h.MarketValueCents
			}
			if h.AssetClass == "cash" || h.SecurityType == "cash" {
				taxableCashCents += h.MarketValueCents
				if isMoneyMarketHolding(ticker, h.SecurityName) {
					taxableCashHasMMF = true
				}
			}
		} else {
			taxAdvByClass[h.AssetClass] += h.MarketValueCents
			if tb == "roth" && (h.AssetClass == "us_equity" || h.AssetClass == "intl_equity") {
				rothEquityCents += h.MarketValueCents
			}
		}

		// Charitable giving candidates (taxable lots with > $500 unrealized gain)
		if tb == "taxable" && h.CostBasisCents != nil && *h.CostBasisCents >= 0 && h.UnrealizedGainCents != nil && *h.UnrealizedGainCents > 50_000 {
			gain := *h.UnrealizedGainCents
			var gainPct float64
			if *h.CostBasisCents > 0 {
				gainPct = math.Round((float64(gain)/float64(*h.CostBasisCents))*1000) / 10
			}
			taxAvoided := int64(math.Round(float64(gain) * (resolved.CombinedLTCGPct / 100.0)))
			charitable = append(charitable, domain.CharitableLotCandidate{
				AccountID:               h.AccountID,
				AccountName:             h.AccountName,
				SecurityID:              h.SecurityID,
				Ticker:                  ticker,
				SecurityName:            h.SecurityName,
				MarketValueCents:        h.MarketValueCents,
				CostBasisCents:          *h.CostBasisCents,
				UnrealizedGainCents:     gain,
				GainPct:                 gainPct,
				CapGainsTaxAvoidedCents: taxAvoided,
			})
		}

		// Tax-loss harvesting candidates: unrealized loss > $100
		if h.CostBasisCents != nil && h.UnrealizedGainCents != nil && *h.UnrealizedGainCents < -10000 {
			loss := -*h.UnrealizedGainCents
			lossPct := 0.0
			if *h.CostBasisCents > 0 {
				lossPct = math.Round((float64(loss)/float64(*h.CostBasisCents))*1000) / 10
			}
			taxable := tb == "taxable"
			period := inferHoldingPeriod(allRecentTxns, h.AccountID, h.SecurityID, ticker, now)
			ws := checkWashSaleRisk(allRecentTxns, accBucketByID, h.SecurityID, ticker, now)
			effRate := 0.0
			estSavings := int64(0)
			var repl []string
			var guidance []string

			if taxable {
				tlhClasses[h.AssetClass] = true
				if period == "short_term" {
					effRate = resolved.CombinedOrdinaryPct
				} else {
					effRate = resolved.CombinedLTCGPct
				}
				estSavings = int64(math.Round(float64(loss) * (effRate / 100.0)))
				repl = suggestReplacements(ticker, h.AssetClass)
				guidance = append(guidance, "Disable automatic dividend reinvestment (DRIP) for this ticker across all accounts for 30 days before and after selling.")
				if ws.Risk {
					if ws.InIRA {
						guidance = append(guidance, "Wait until "+ws.ClearDate+" to avoid permanently disallowing the loss via IRA wash-sale rules.")
					} else {
						guidance = append(guidance, "Wait until "+ws.ClearDate+" before selling to avoid triggering a 30-day wash-sale deferral.")
					}
				} else {
					guidance = append(guidance, "Avoid repurchasing the exact or substantially identical security in any taxable or IRA account for 31 days.")
				}
			}

			out.TaxLossCandidates = append(out.TaxLossCandidates, domain.TaxLossCandidate{
				AccountID:           h.AccountID,
				AccountName:         h.AccountName,
				TaxBucket:           taxBucketLabel(tb),
				SecurityID:          h.SecurityID,
				Ticker:              ticker,
				SecurityName:        h.SecurityName,
				Taxable:             taxable,
				MarketValueCents:    h.MarketValueCents,
				CostBasisCents:      *h.CostBasisCents,
				UnrealizedLossCents: loss,
				LossPct:             lossPct,
				EffectiveTaxRatePct: effRate,
				EstTaxSavingsCents:  estSavings,
				HoldingPeriod:       period,
				WashSaleRisk:        ws.Risk,
				WashSaleInIRA:       ws.InIRA,
				WashSaleDetails:     ws.Details,
				WashSaleClearDate:   ws.ClearDate,
				ReplacementTickers:  repl,
				Guidance:            guidance,
			})
		}
	}

	// Finalize FeeAnalysis
	feeItems := make([]domain.HoldingFeeItem, 0, len(feeBySec))
	for _, fi := range feeBySec {
		if fi.HighFeeFlag {
			_, bestER := lowerCostAlternativesFor(fi.Ticker, "")
			if fi.ExpenseRatioPct > bestER {
				fi.PotentialAnnualSavingsCents = int64(math.Round(float64(fi.MarketValueCents) * ((fi.ExpenseRatioPct - bestER) / 100.0)))
			}
		}
		feeItems = append(feeItems, *fi)
	}
	sort.Slice(feeItems, func(i, j int) bool {
		if feeItems[i].AnnualFeeCents != feeItems[j].AnnualFeeCents {
			return feeItems[i].AnnualFeeCents > feeItems[j].AnnualFeeCents
		}
		return feeItems[i].MarketValueCents > feeItems[j].MarketValueCents
	})
	weightedER := 0.0
	if totalHoldings > 0 {
		weightedER = math.Round((weightedFeeNum/float64(totalHoldings))*1000) / 1000
	}
	tenYearDrag := int64(0)
	if totalHoldings > 0 && weightedER > 0 {
		grossFuture := float64(totalHoldings) * math.Pow(1.07, 10)
		netFuture := float64(totalHoldings) * math.Pow(1.07-(weightedER/100.0), 10)
		if grossFuture > netFuture {
			tenYearDrag = int64(math.Round(grossFuture - netFuture))
		}
	}
	out.FeeAnalysis = &domain.FeeAnalysis{
		WeightedExpenseRatioPct: weightedER,
		TotalAnnualFeeCents:     totalAnnualFeeCents,
		TenYearFeeDragCents:     tenYearDrag,
		HighFeeCount:            highFeeCount,
		UnknownERCount:          unknownERCount,
		Holdings:                feeItems,
	}

	// Finalize positions & dividends
	for _, pa := range posMap {
		p := pa.pos
		p.AccountCount = len(pa.accounts)
		if totalHoldings > 0 {
			p.WeightPct = math.Round((float64(p.MarketValueCents)/float64(totalHoldings))*1000) / 10
		}
		if pa.hasCB {
			cb := pa.trackedCB
			gain := pa.trackedMVFor - cb
			p.CostBasisCents = &cb
			p.UnrealizedGainCents = &gain
			if cb > 0 {
				pct := math.Round((float64(gain)/float64(cb))*1000) / 10
				p.UnrealizedGainPct = &pct
			}
		}
		if div := divByTickerOnly[p.Key]; div > 0 {
			p.Trailing12MDividendsCents = div
			if p.MarketValueCents > 0 {
				p.TrailingYieldPct = math.Round((float64(div)/float64(p.MarketValueCents))*10000) / 100
			}
			if p.CostBasisCents != nil && *p.CostBasisCents > 0 {
				p.YieldOnCostPct = math.Round((float64(div)/float64(*p.CostBasisCents))*10000) / 100
			}
		}
		out.PositionsByTicker = append(out.PositionsByTicker, p)
	}
	sort.Slice(out.PositionsByTicker, func(i, j int) bool {
		return out.PositionsByTicker[i].MarketValueCents > out.PositionsByTicker[j].MarketValueCents
	})
	sort.Slice(out.TaxLossCandidates, func(i, j int) bool {
		if out.TaxLossCandidates[i].Taxable != out.TaxLossCandidates[j].Taxable {
			return out.TaxLossCandidates[i].Taxable
		}
		return out.TaxLossCandidates[i].UnrealizedLossCents > out.TaxLossCandidates[j].UnrealizedLossCents
	})
	for _, sm := range divBySecKey {
		out.DividendsByHolding = append(out.DividendsByHolding, *sm)
	}
	sort.Slice(out.DividendsByHolding, func(i, j int) bool {
		return out.DividendsByHolding[i].Trailing12MCents > out.DividendsByHolding[j].Trailing12MCents
	})

	// Tax Harvesting Summary
	sort.Slice(charitable, func(i, j int) bool {
		return charitable[i].UnrealizedGainCents > charitable[j].UnrealizedGainCents
	})
	if len(charitable) > 3 {
		charitable = charitable[:3]
	}
	var totalHarvestableLoss int64
	for _, c := range out.TaxLossCandidates {
		if c.Taxable {
			totalHarvestableLoss += c.UnrealizedLossCents
		}
	}
	remainingLoss := totalHarvestableLoss
	gainsOffset := min(remainingLoss, ytdCapGainsDist)
	remainingLoss -= gainsOffset
	ordinaryOffset := min(remainingLoss, int64(300_000)) // $3,000 cap
	carryforward := remainingLoss - ordinaryOffset
	estTotalTLHSavings := int64(math.Round(float64(gainsOffset)*(resolved.CombinedLTCGPct/100.0))) +
		int64(math.Round(float64(ordinaryOffset)*(resolved.CombinedOrdinaryPct/100.0)))
	taxGainNote := ""
	if taxProfile.LongTermCapGainsPct == 0 {
		taxGainNote = "Your federal LTCG rate is set to 0%: consider tax-gain harvesting appreciated long-term taxable lots to step up cost basis federal-tax-free (subject to state tax and total income limits)."
	}
	out.TaxHarvesting = &domain.TaxHarvestingSummary{
		TotalHarvestableLossCents:     totalHarvestableLoss,
		YTDRealizedGainsEstCents:      ytdCapGainsDist,
		OrdinaryIncomeOffsetCents:     ordinaryOffset,
		CarryforwardLossCents:         carryforward,
		EstimatedTotalTaxSavingsCents: estTotalTLHSavings,
		EffectiveOrdinaryRatePct:      resolved.CombinedOrdinaryPct,
		EffectiveLTCGRatePct:          resolved.CombinedLTCGPct,
		TaxGainHarvestingNote:         taxGainNote,
		CharitableCandidates:          charitable,
	}

	// Concentration metrics & alerts
	cm := domain.ConcentrationMetrics{
		CashDragCents:     cashCents,
		UnclassifiedCents: unclassCents,
		Alerts:            make([]string, 0),
	}
	if totalHoldings > 0 {
		cm.CashDragPct = math.Round((float64(cashCents)/float64(totalHoldings))*1000) / 10
		cm.UnclassifiedPct = math.Round((float64(unclassCents)/float64(totalHoldings))*1000) / 10
		cm.SingleStockWeightPct = math.Round((float64(totalSingleStockCents)/float64(totalHoldings))*1000) / 10
		for i, p := range out.PositionsByTicker {
			if i == 0 {
				lbl := p.SecurityName
				if p.Ticker != "" {
					lbl = p.Ticker
				}
				cm.TopHoldingLabel = lbl
				cm.TopHoldingPct = p.WeightPct
			}
			if i < 3 {
				cm.Top3WeightPct = math.Round((cm.Top3WeightPct+p.WeightPct)*10) / 10
			}
			if i < 5 {
				cm.Top5WeightPct = math.Round((cm.Top5WeightPct+p.WeightPct)*10) / 10
			}
		}
		if cm.SingleStockWeightPct >= 10 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("Single-stock exposure is %.1f%% of your portfolio (consider trimming below 10%% for diversification).", cm.SingleStockWeightPct))
		}
		if cm.CashDragPct >= 10 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("Cash & money market funds make up %.1f%% of investments — confirm if earmarked for near-term goals.", cm.CashDragPct))
		}
		if cm.UnclassifiedPct > 0.5 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("%.1f%% of holdings are unclassified — assign asset classes in the Holdings tab.", cm.UnclassifiedPct))
		}
		if missingCBCount > 0 {
			cm.Alerts = append(cm.Alerts, fmt.Sprintf("%d holding%s lack provider cost basis (e.g. RSU awards or 401k trusts) — add manual basis in Holdings.", missingCBCount, pluralS(missingCBCount)))
		}
	}
	out.Concentration = cm

	// Quantified Tax Location Insights
	fedRate := resolved.FederalMarginalPct / 100.0
	stateRate := resolved.EffectiveStateRatePct / 100.0
	benchYield := taxProfile.TreasuryYieldBenchmarkPct
	if benchYield <= 0 {
		benchYield = 4.2
	}

	if taxableBondsCents >= 100_000 { // >= $1,000
		actualYield := 0.0
		yieldSource := "estimated"
		if taxableBondDivInterest12M > 0 {
			y := (float64(taxableBondDivInterest12M) / float64(taxableBondsCents)) * 100.0
			if y > 0.05 && y <= 12.0 {
				actualYield = math.Round(y*100) / 100
				yieldSource = "actual_12m"
			}
		}
		if actualYield == 0 {
			actualYield = 4.50
		}
		curGross := int64(math.Round(float64(taxableBondsCents) * (actualYield / 100.0)))
		curFedTax := int64(math.Round(float64(curGross) * fedRate))
		curStateTax := int64(math.Round(float64(curGross) * stateRate))
		curNet := curGross - curFedTax - curStateTax
		taxSavings := curFedTax + curStateTax

		detail := fmt.Sprintf("%s in taxable fixed-income funds generate ordinary-income interest taxed at %.1f%% combined marginal rate.", formatCompactUSD(taxableBondsCents), resolved.CombinedOrdinaryPct)
		if !resolved.StateConfigured {
			detail += " (federal only — set your US state to include state income tax)"
		}
		if resolved.FederalMarginalPct >= 24 && (1.0-(fedRate+stateRate)) > 0.1 {
			muniEq := actualYield * (1.0 - (fedRate + stateRate))
			detail += fmt.Sprintf(" At your bracket, a tax-exempt municipal bond yielding %.2f%% matches a %.2f%% taxable bond.", muniEq, actualYield)
		}
		out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
			Severity: "warning",
			Category: "taxable_bonds",
			Title:    "Bonds held in taxable brokerage",
			Detail:   detail,
			Comparison: &domain.RecommendationComparison{
				CurrentLabel:                "Taxable Bond Funds",
				CurrentYieldPct:             actualYield,
				CurrentYieldSource:          yieldSource,
				CurrentGrossAnnualCents:     curGross,
				CurrentFedTaxCents:          curFedTax,
				CurrentStateTaxCents:        curStateTax,
				CurrentNetAnnualCents:       curNet,
				RecommendedLabel:            "Pre-Tax IRA / 401(k)",
				RecommendedYieldPct:         actualYield,
				RecommendedGrossAnnualCents: curGross,
				RecommendedFedTaxCents:      0,
				RecommendedStateTaxCents:    0,
				RecommendedNetAnnualCents:   curGross,
				StateTaxSavingsCents:        curStateTax,
				AnnualTaxSavingsCents:       taxSavings,
				AnnualExtraNetCents:         taxSavings,
				PrincipalCents:              taxableBondsCents,
			},
		})
	}

	if taxableCashCents >= 1_000_000 { // >= $10,000
		actualYield := 0.0
		yieldSource := "estimated"
		if taxableCashDivInterest12M > 0 {
			y := (float64(taxableCashDivInterest12M) / float64(taxableCashCents)) * 100.0
			if y > 0.05 && y <= 12.0 {
				actualYield = math.Round(y*100) / 100
				yieldSource = "actual_12m"
			}
		}
		if actualYield == 0 {
			if taxableCashHasMMF {
				actualYield = 3.80
			} else {
				actualYield = 0.50
			}
		}

		curGross := int64(math.Round(float64(taxableCashCents) * (actualYield / 100.0)))
		curFedTax := int64(math.Round(float64(curGross) * fedRate))
		curStateTax := int64(math.Round(float64(curGross) * stateRate))
		curNet := curGross - curFedTax - curStateTax

		recGross := int64(math.Round(float64(taxableCashCents) * (benchYield / 100.0)))
		recFedTax := int64(math.Round(float64(recGross) * fedRate))
		recNet := recGross - recFedTax

		if !resolved.StateConfigured {
			yieldLabel := "estimated"
			if yieldSource == "actual_12m" {
				yieldLabel = "actual 12M"
			}
			ins := domain.TaxLocationInsight{
				Severity: "warning",
				Category: "cash_sweep",
				Title:    "Add your state to calculate cash-sweep tax savings",
				Detail:   fmt.Sprintf("You hold %s in taxable cash/money market funds (~%.2f%% %s yield). Add your US state in your Tax Profile so CashCache can calculate exact state income tax savings on U.S. Treasuries (SGOV/VUSXX) vs. taxable cash.", formatCompactUSD(taxableCashCents), actualYield, yieldLabel),
			}
			if actualYield < benchYield-0.75 {
				ins.Comparison = &domain.RecommendationComparison{
					CurrentLabel:                "Current Cash Sweep",
					CurrentYieldPct:             actualYield,
					CurrentYieldSource:          yieldSource,
					CurrentGrossAnnualCents:     curGross,
					CurrentFedTaxCents:          curFedTax,
					CurrentStateTaxCents:        0,
					CurrentNetAnnualCents:       curNet,
					RecommendedLabel:            "Higher-Yield MMF / U.S. Treasuries",
					RecommendedYieldPct:         benchYield,
					RecommendedGrossAnnualCents: recGross,
					RecommendedFedTaxCents:      recFedTax,
					RecommendedStateTaxCents:    0,
					RecommendedNetAnnualCents:   recNet,
					StateTaxSavingsCents:        0,
					AnnualTaxSavingsCents:       0,
					AnnualExtraNetCents:         recNet - curNet,
					PrincipalCents:              taxableCashCents,
				}
			}
			out.TaxLocationInsights = append(out.TaxLocationInsights, ins)
		} else if resolved.HasStateIncomeTax && resolved.EffectiveStateRatePct > 0 {
			stateTaxSavings := int64(math.Round(float64(recGross) * stateRate))
			stateLabel := resolved.StateName
			if stateLabel == "" {
				stateLabel = resolved.StateCode
			}
			if stateLabel == "" {
				stateLabel = "your state"
			}
			out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
				Severity: "warning",
				Category: "cash_sweep",
				Title:    fmt.Sprintf("Cash sweep taxable in %s (%.2f%% state tax)", stateLabel, resolved.EffectiveStateRatePct),
				Detail:   fmt.Sprintf("%s sits in taxable cash/money market funds. Switching to state-tax-exempt U.S. Treasury ETFs/MMFs (like SGOV or VUSXX) eliminates state income tax under 31 U.S.C. § 3124.", formatCompactUSD(taxableCashCents)),
				Comparison: &domain.RecommendationComparison{
					CurrentLabel:                "Current Taxable Cash",
					CurrentYieldPct:             actualYield,
					CurrentYieldSource:          yieldSource,
					CurrentGrossAnnualCents:     curGross,
					CurrentFedTaxCents:          curFedTax,
					CurrentStateTaxCents:        curStateTax,
					CurrentNetAnnualCents:       curNet,
					RecommendedLabel:            "U.S. Treasury ETF/MMF (SGOV/VUSXX)",
					RecommendedYieldPct:         benchYield,
					RecommendedGrossAnnualCents: recGross,
					RecommendedFedTaxCents:      recFedTax,
					RecommendedStateTaxCents:    0,
					RecommendedNetAnnualCents:   recNet,
					StateTaxSavingsCents:        stateTaxSavings,
					AnnualTaxSavingsCents:       stateTaxSavings,
					AnnualExtraNetCents:         recNet - curNet,
					PrincipalCents:              taxableCashCents,
				},
			})
		} else if actualYield < benchYield-0.75 {
			out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
				Severity: "warning",
				Category: "cash_sweep",
				Title:    "Low-yield cash sweep in taxable account",
				Detail:   fmt.Sprintf("%s yields %.2f%% (%s). Because your state rate is 0%%, state-tax exemption isn't needed — focus purely on higher federal-after-tax yield.", formatCompactUSD(taxableCashCents), actualYield, yieldSource),
				Comparison: &domain.RecommendationComparison{
					CurrentLabel:                "Current Cash Sweep",
					CurrentYieldPct:             actualYield,
					CurrentYieldSource:          yieldSource,
					CurrentGrossAnnualCents:     curGross,
					CurrentFedTaxCents:          curFedTax,
					CurrentStateTaxCents:        0,
					CurrentNetAnnualCents:       curNet,
					RecommendedLabel:            "Higher-Yield MMF / T-Bills",
					RecommendedYieldPct:         benchYield,
					RecommendedGrossAnnualCents: recGross,
					RecommendedFedTaxCents:      recFedTax,
					RecommendedStateTaxCents:    0,
					RecommendedNetAnnualCents:   recNet,
					StateTaxSavingsCents:        0,
					AnnualTaxSavingsCents:       0,
					AnnualExtraNetCents:         recNet - curNet,
					PrincipalCents:              taxableCashCents,
				},
			})
		} else {
			out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
				Severity: "info",
				Category: "cash_sweep",
				Title:    "No state income tax drag on cash sweep",
				Detail:   fmt.Sprintf("Your %s cash position faces 0%% state income tax, so you do not need state-exempt Treasuries for tax savings — compare gross yields and expense ratios directly.", formatCompactUSD(taxableCashCents)),
			})
		}
	}

	if rothEquityCents > 0 {
		out.TaxLocationInsights = append(out.TaxLocationInsights, domain.TaxLocationInsight{
			Severity: "info",
			Category: "roth_equity",
			Title:    "Growth equities placed in Roth",
			Detail:   fmt.Sprintf("%s of equities sit in tax-free Roth space, maximizing long-term tax-free compounding.", formatCompactUSD(rothEquityCents)),
		})
	}

	// Tax-Aware Rebalancing Plan
	out.TaxAwareRebalance = buildTaxAwareRebalancePlan(totalHoldings, targets, taxAdvByClass, taxableByClass, taxableCashCents, tlhClasses)

	// Estimated YTD Investment Tax Liability
	ytdFed := int64(math.Round(float64(ytdOrdDiv+ytdInterest)*fedRate)) +
		int64(math.Round(float64(ytdQualDiv+ytdCapGainsDist)*(resolved.LongTermCapGainsPct/100.0)))
	ytdState := int64(math.Round(float64(ytdOrdDiv+ytdInterest+ytdQualDiv+ytdCapGainsDist) * stateRate))
	ytdNote := "Planning estimate based on taxable account distributions and your configured tax rates. Sell proceeds exclude cost basis; verify final amounts against IRS Forms 1099-DIV / 1099-INT / 1099-B."
	if !resolved.StateConfigured {
		ytdNote += " (federal only — set your US state to include state income tax)"
	}
	out.YTDTax = &domain.YTDTaxSummary{
		TaxYear:                  now.Year(),
		TaxableQualifiedDivCents: ytdQualDiv,
		TaxableOrdinaryDivCents:  ytdOrdDiv,
		TaxableInterestCents:     ytdInterest,
		TaxableCapGainsDistCents: ytdCapGainsDist,
		TaxableSellProceedsCents: ytdSellProceeds,
		EstimatedFederalTaxCents: ytdFed,
		EstimatedStateTaxCents:   ytdState,
		EstimatedTotalTaxCents:   ytdFed + ytdState,
		Note:                     ytdNote,
	}

	// Forward 12M Dividend Calendar
	monthKeys := make([]string, 12)
	monthIndex := make(map[string]int, 12)
	monthTotals := make([]int64, 12)
	monthPayers := make([]map[string]int64, 12)
	startMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	for i := 0; i < 12; i++ {
		mk := startMonth.AddDate(0, i, 0).Format("2006-01")
		monthKeys[i] = mk
		monthIndex[mk] = i
		monthPayers[i] = make(map[string]int64)
	}

	var projectedAnnual int64
	for _, fa := range forecastByHolding {
		if fa.totalCents <= 0 || fa.count <= 0 {
			continue
		}
		var stepMonths int
		var perPayout int64
		switch {
		case fa.count >= 10:
			stepMonths = 1
			perPayout = fa.totalCents / 12
		case fa.count >= 6:
			stepMonths = 2
			perPayout = fa.totalCents / 6
		case fa.count >= 3:
			stepMonths = 3
			perPayout = fa.totalCents / 4
		case fa.count == 2:
			stepMonths = 6
			perPayout = fa.totalCents / 2
		default:
			stepMonths = 12
			perPayout = fa.totalCents
		}
		if perPayout <= 0 {
			continue
		}
		projMonth := fa.lastMonth.AddDate(0, stepMonths, 0)
		for projMonth.Before(startMonth) {
			projMonth = projMonth.AddDate(0, stepMonths, 0)
		}
		endLimit := startMonth.AddDate(0, 12, 0)
		for projMonth.Before(endLimit) {
			mk := projMonth.Format("2006-01")
			if idx, ok := monthIndex[mk]; ok {
				monthTotals[idx] += perPayout
				monthPayers[idx][fa.label] += perPayout
				projectedAnnual += perPayout
			}
			projMonth = projMonth.AddDate(0, stepMonths, 0)
		}
	}

	months := make([]domain.DividendForecastMonth, 12)
	for i := 0; i < 12; i++ {
		type kv struct {
			k string
			v int64
		}
		payers := make([]kv, 0, len(monthPayers[i]))
		for k, v := range monthPayers[i] {
			payers = append(payers, kv{k: k, v: v})
		}
		sort.Slice(payers, func(a, b int) bool { return payers[a].v > payers[b].v })
		top := make([]string, 0, 3)
		for j := 0; j < len(payers) && j < 3; j++ {
			top = append(top, payers[j].k)
		}
		months[i] = domain.DividendForecastMonth{
			Month:          monthKeys[i],
			ProjectedCents: monthTotals[i],
			TopPayers:      top,
		}
	}
	out.DividendForecast = &domain.DividendForecast{
		ProjectedAnnualCents: projectedAnnual,
		Months:               months,
	}

	// Missing Info & Profile Completeness checks (high -> medium -> low)
	missing := make([]domain.MissingInfoItem, 0)
	if !resolved.StateConfigured {
		missing = append(missing, domain.MissingInfoItem{
			ID:          "missing_state",
			Severity:    "high",
			Title:       "US state not set",
			Detail:      "Add your US state so CashCache can calculate exact state income tax savings on cash sweeps, taxable bonds, tax-loss harvesting, and YTD investment taxes.",
			Impacts:     "Cash Sweep Savings · Taxable Bonds · TLH · YTD Tax",
			ActionLabel: "Set State",
			ActionKind:  "tax_profile",
		})
	}
	if missingCBCount > 0 {
		missing = append(missing, domain.MissingInfoItem{
			ID:          "missing_cost_basis",
			Severity:    "high",
			Title:       fmt.Sprintf("%d holding%s missing cost basis", missingCBCount, pluralS(missingCBCount)),
			Detail:      "Some positions lack provider cost basis (such as RSU awards or 401(k) trusts). Add manual cost basis for accurate gain/loss and tax-loss harvesting.",
			Impacts:     "Unrealized Gains · TLH · Charitable Lots · YoC",
			ActionLabel: "Fix in Holdings",
			ActionKind:  "investments_holdings",
			Count:       missingCBCount,
		})
	}
	if unclassCents > 10_000 {
		missing = append(missing, domain.MissingInfoItem{
			ID:          "unclassified_holdings",
			Severity:    "medium",
			Title:       fmt.Sprintf("%s in unclassified holdings", formatCompactUSD(unclassCents)),
			Detail:      "Assign asset classes in Holdings so allocation breakdowns, rebalancing trades, and tax-location insights include every position.",
			Impacts:     "Allocation · Rebalancing · Tax Location",
			ActionLabel: "Classify Holdings",
			ActionKind:  "investments_holdings",
		})
	}
	if totalHoldings > 0 && (out.TaxAwareRebalance == nil || !out.TaxAwareRebalance.HasTargets) {
		missing = append(missing, domain.MissingInfoItem{
			ID:          "missing_allocation_targets",
			Severity:    "medium",
			Title:       "Target allocation not set",
			Detail:      "Define your desired asset-class mix (e.g. 70% US / 20% Intl / 10% Bonds) to unlock drift tracking and tax-aware rebalancing steps.",
			Impacts:     "Target Drift · Tax-Aware Rebalancing",
			ActionLabel: "Set Targets",
			ActionKind:  "investments_targets",
		})
	}
	if unknownERCount > 0 {
		missing = append(missing, domain.MissingInfoItem{
			ID:          "unknown_expense_ratios",
			Severity:    "low",
			Title:       fmt.Sprintf("%d fund%s missing expense ratio", unknownERCount, pluralS(unknownERCount)),
			Detail:      "Tickered funds are looked up automatically; tickerless holdings (such as 401(k) trusts) need a manual expense ratio to be included in annual and 10-year fee drag estimates.",
			Impacts:     "Weighted ER · Annual & 10Y Fee Drag",
			ActionLabel: "Add Expense Ratios",
			ActionKind:  "investments_fees",
			Count:       unknownERCount,
		})
	}
	if len(missing) > 0 {
		out.MissingInfo = missing
	}

	return out
}
