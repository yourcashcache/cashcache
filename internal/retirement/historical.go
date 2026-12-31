package retirement

import (
	"math"
)

// HistoricalYear holds annual nominal total returns (%) for US stocks (S&P 500),
// 10-year US Treasuries, and US CPI inflation.
type HistoricalYear struct {
	Year      int
	StockPct  float64
	BondPct   float64
	InflPct   float64
}

// HistoricalCohortResult summarizes one historical retirement start year's survival.
type HistoricalCohortResult struct {
	StartYear            int     `json:"start_year"`
	Label                string  `json:"label"`
	Survived             bool    `json:"survived"`
	EndingRealCents      int64   `json:"ending_real_cents"`
	MinBalanceRealCents  int64   `json:"min_balance_real_cents"`
	DepletionAge         int     `json:"depletion_age"`
}

// HistoricalBacktestSummary summarizes rolling historical sequence-of-returns stress tests.
type HistoricalBacktestSummary struct {
	CohortsTested        int                      `json:"cohorts_tested"`
	SuccessRatePct       float64                  `json:"success_rate_pct"`
	WorstStartYear       int                      `json:"worst_start_year"`
	WorstEndingRealCents int64                    `json:"worst_ending_real_cents"`
	MedianEndingRealCents int64                   `json:"median_ending_real_cents"`
	StockWeightUsedPct   float64                  `json:"stock_weight_used_pct"`
	NamedCohorts         []HistoricalCohortResult `json:"named_cohorts"`
}

// Representative historical annual nominal return series (1928–2025, Damodaran/Shiller rounded series).
var historicalReturns = []HistoricalYear{
	{1928, 43.8, 0.8, -1.2}, {1929, -8.3, 4.2, 0.6}, {1930, -25.1, 4.5, -6.4},
	{1931, -43.8, -2.6, -9.3}, {1932, -8.6, 8.8, -10.3}, {1933, 50.0, 1.9, 0.8},
	{1934, -1.2, 8.0, 1.5}, {1935, 46.7, 4.5, 3.0}, {1936, 31.9, 5.0, 1.4},
	{1937, -35.3, 1.4, 2.9}, {1938, 29.3, 4.2, -2.8}, {1939, -1.1, 4.4, 0.0},
	{1940, -10.7, 5.4, 0.7}, {1941, -12.8, -2.0, 9.9}, {1942, 19.2, 2.3, 9.0},
	{1943, 25.1, 2.5, 3.0}, {1944, 19.0, 2.6, 2.3}, {1945, 35.8, 3.8, 2.2},
	{1946, -8.4, 3.1, 18.1}, {1947, 5.2, 0.9, 8.8}, {1948, 5.7, 2.0, 3.0},
	{1949, 18.3, 4.7, -2.1}, {1950, 30.8, 0.4, 5.9}, {1951, 23.7, -0.3, 6.0},
	{1952, 18.2, 2.3, 0.8}, {1953, -1.2, 4.1, 0.7}, {1954, 52.6, 3.3, -0.7},
	{1955, 32.6, -1.3, 0.4}, {1956, 7.4, -2.3, 3.0}, {1957, -10.5, 6.8, 2.9},
	{1958, 43.7, -2.1, 1.8}, {1959, 12.1, -2.6, 1.7}, {1960, 0.3, 11.6, 1.4},
	{1961, 26.6, 2.1, 0.7}, {1962, -8.8, 5.7, 1.3}, {1963, 22.6, 1.7, 1.6},
	{1964, 16.4, 3.7, 1.0}, {1965, 12.4, 0.7, 1.9}, {1966, -10.0, 2.9, 3.5},
	{1967, 23.8, -1.6, 3.0}, {1968, 10.8, 3.3, 4.7}, {1969, -8.2, -5.0, 6.2},
	{1970, 3.6, 16.8, 5.6}, {1971, 14.2, 9.8, 3.3}, {1972, 18.8, 2.8, 3.4},
	{1973, -14.3, 3.7, 8.7}, {1974, -25.9, 2.0, 12.3}, {1975, 37.0, 3.6, 6.9},
	{1976, 23.8, 16.0, 4.9}, {1977, -7.0, 1.3, 6.7}, {1978, 6.5, -0.8, 9.0},
	{1979, 18.5, 0.7, 13.3}, {1980, 31.7, -3.0, 12.5}, {1981, -4.7, 8.2, 8.9},
	{1982, 20.4, 32.8, 3.8}, {1983, 22.3, 3.2, 3.8}, {1984, 6.1, 13.7, 3.9},
	{1985, 31.2, 25.7, 3.8}, {1986, 18.5, 24.3, 1.1}, {1987, 5.8, -5.0, 4.4},
	{1988, 16.5, 8.2, 4.4}, {1989, 31.5, 17.7, 4.6}, {1990, -3.1, 6.2, 6.1},
	{1991, 30.2, 15.0, 3.1}, {1992, 7.5, 9.4, 2.9}, {1993, 10.0, 14.2, 2.7},
	{1994, 1.3, -8.0, 2.7}, {1995, 37.2, 23.5, 2.5}, {1996, 22.7, 1.4, 3.3},
	{1997, 33.1, 9.9, 1.7}, {1998, 28.3, 14.9, 1.6}, {1999, 20.9, -8.3, 2.7},
	{2000, -9.0, 16.7, 3.4}, {2001, -11.9, 5.6, 1.6}, {2002, -22.0, 15.1, 2.4},
	{2003, 28.4, 0.4, 1.9}, {2004, 10.7, 4.5, 3.3}, {2005, 4.8, 2.9, 3.4},
	{2006, 15.6, 2.0, 2.5}, {2007, 5.5, 10.2, 4.1}, {2008, -36.6, 20.1, 0.1},
	{2009, 25.9, -11.1, 2.7}, {2010, 14.8, 8.5, 1.5}, {2011, 2.1, 16.0, 3.0},
	{2012, 15.9, 3.0, 1.7}, {2013, 32.2, -9.1, 1.5}, {2014, 13.5, 10.8, 0.8},
	{2015, 1.4, 1.3, 0.7}, {2016, 11.8, 0.7, 2.1}, {2017, 21.6, 2.8, 2.1},
	{2018, -4.2, -0.0, 1.9}, {2019, 31.2, 9.6, 2.3}, {2020, 18.0, 11.3, 1.4},
	{2021, 28.5, -4.4, 7.0}, {2022, -18.0, -17.8, 6.5}, {2023, 26.1, 3.9, 3.4},
	{2024, 24.9, 1.4, 2.9}, {2025, 16.4, 4.2, 2.7},
}

func inferStockWeight(snap Snapshot) float64 {
	var eq, total int64
	for _, ac := range snap.AssetClasses {
		total += ac.ValueCents
		if ac.Key == "us_equity" || ac.Key == "intl_equity" {
			eq += ac.ValueCents
		}
	}
	if total <= 0 {
		return 0.75
	}
	return clampFloat(float64(eq)/float64(total), 0.2, 1.0)
}

// runHistoricalBacktest stress-tests the user's retirement portfolio (starting at RetirementAge
// with ProjectedAtRetireRealCents) against every rolling historical start year in 1928..2025.
func runHistoricalBacktest(
	snap Snapshot,
	p Profile,
	projectedAtRetireReal float64,
	retireSpendReal float64,
	ssFactor float64,
	retEffTax float64,
	healthcareByYear []float64,
	childByYear []int64,
) *HistoricalBacktestSummary {
	retYears := p.LifeExpectancyAge - p.RetirementAge
	if retYears <= 0 || projectedAtRetireReal <= 0 {
		return nil
	}
	stockW := inferStockWeight(snap)
	bondW := 1.0 - stockW
	grossUp := 1.0 / math.Max(0.55, 1.0-retEffTax*0.65)
	retIdx := p.RetirementAge - p.CurrentAge
	if retIdx < 0 {
		retIdx = 0
	}

	simulateCohort := func(startIdx int, label string) HistoricalCohortResult {
		bal := projectedAtRetireReal
		minBal := bal
		depletionAge := 0
		for y := 0; y < retYears; y++ {
			idx := (startIdx + y) % len(historicalReturns)
			h := historicalReturns[idx]
			nomRet := (stockW*h.StockPct + bondW*h.BondPct) / 100.0
			infl := h.InflPct / 100.0
			realRet := (1.0+nomRet)/math.Max(0.5, 1.0+infl) - 1.0
			if realRet < -0.60 {
				realRet = -0.60
			}

			age := p.RetirementAge + y
			yrIdx := retIdx + y
			spend := retireSpendReal
			if yrIdx < len(healthcareByYear) {
				spend += healthcareByYear[yrIdx]
			}
			if yrIdx < len(childByYear) {
				spend += float64(childByYear[yrIdx])
			}
			inc := float64(p.OtherRetirementIncomeMonthlyCents * 12)
			if age >= p.SocialSecurityStartAge {
				inc += float64(p.SocialSecurityMonthlyCents*12) * ssFactor
			}
			if p.HasPartner {
				pAge := p.PartnerCurrentAge + yrIdx
				if pAge >= p.PartnerSocialSecurityStartAge {
					inc += float64(p.PartnerSocialSecurityMonthlyCents*12) * ssFactor
				}
			}
			need := math.Max(0, spend-inc) * grossUp
			bal = bal*(1.0+realRet) - need
			if bal <= 0 {
				bal = 0
				if depletionAge == 0 {
					depletionAge = age
				}
				minBal = 0
				break
			}
			if bal < minBal {
				minBal = bal
			}
		}
		return HistoricalCohortResult{
			StartYear:           historicalReturns[startIdx].Year,
			Label:               label,
			Survived:            depletionAge == 0,
			EndingRealCents:     safeInt64(bal),
			MinBalanceRealCents: safeInt64(minBal),
			DepletionAge:        depletionAge,
		}
	}

	// Only use cohorts with at least min(retYears, 20) years of forward data without heavy wrap
	maxStart := len(historicalReturns) - min(retYears, 20)
	if maxStart < 10 {
		maxStart = len(historicalReturns)
	}

	endings := make([]float64, 0, maxStart)
	survived := 0
	worst := HistoricalCohortResult{EndingRealCents: math.MaxInt64}
	for i := 0; i < maxStart; i++ {
		res := simulateCohort(i, "")
		if res.Survived {
			survived++
		}
		endings = append(endings, float64(res.EndingRealCents))
		if res.EndingRealCents < worst.EndingRealCents {
			worst = res
		}
	}

	// Simple median
	for i := 0; i < len(endings)-1; i++ {
		for j := i + 1; j < len(endings); j++ {
			if endings[j] < endings[i] {
				endings[i], endings[j] = endings[j], endings[i]
			}
		}
	}
	medianEnd := int64(0)
	if len(endings) > 0 {
		medianEnd = safeInt64(endings[len(endings)/2])
	}

	namedDefs := []struct {
		year  int
		label string
	}{
		{1929, "1929 Great Depression"},
		{1966, "1966 Stagflation"},
		{1973, "1973 Oil Shock"},
		{2000, "2000 Dot-Com Crash"},
		{2008, "2008 Global Financial Crisis"},
	}
	named := make([]HistoricalCohortResult, 0, len(namedDefs))
	for _, nd := range namedDefs {
		for i, h := range historicalReturns {
			if h.Year == nd.year {
				named = append(named, simulateCohort(i, nd.label))
				break
			}
		}
	}

	return &HistoricalBacktestSummary{
		CohortsTested:         maxStart,
		SuccessRatePct:        round1((float64(survived) / float64(maxStart)) * 100.0),
		WorstStartYear:        worst.StartYear,
		WorstEndingRealCents:  worst.EndingRealCents,
		MedianEndingRealCents: medianEnd,
		StockWeightUsedPct:    round1(stockW * 100.0),
		NamedCohorts:          named,
	}
}
