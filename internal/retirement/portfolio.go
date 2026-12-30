package retirement

import "math"

// ComputeBlendedPortfolio returns expected nominal return %, real return %, volatility %,
// and updated AssetClassShare slice using the live holdings mix (or balanced fallback).
func ComputeBlendedPortfolio(snap *Snapshot, p Profile) (nomPct, realPct, volPct float64) {
	retByClass := map[string]float64{
		"us_equity":    p.USEquityReturnPct,
		"intl_equity":  p.IntlEquityReturnPct,
		"fixed_income": p.FixedIncomeReturnPct,
		"cash":         p.CashReturnPct,
		"alternatives": p.AlternativesReturnPct,
	}
	volByClass := map[string]float64{
		"us_equity":    16.0,
		"intl_equity":  17.5,
		"fixed_income": 6.0,
		"cash":         1.0,
		"alternatives": 14.0,
	}
	labelByClass := map[string]string{
		"us_equity":    "US Equity",
		"intl_equity":  "International Equity",
		"fixed_income": "Fixed Income",
		"cash":         "Cash",
		"alternatives": "Alternatives",
	}
	classOrder := []string{"us_equity", "intl_equity", "fixed_income", "cash", "alternatives"}

	valByClass := make(map[string]int64)
	var totalClassified int64
	if snap != nil {
		for _, ac := range snap.AssetClasses {
			if _, ok := labelByClass[ac.Key]; ok && ac.ValueCents > 0 {
				valByClass[ac.Key] += ac.ValueCents
				totalClassified += ac.ValueCents
			}
		}
	}

	weights := make(map[string]float64, len(classOrder))
	usingDefault := false
	if totalClassified > 0 {
		for _, k := range classOrder {
			weights[k] = float64(valByClass[k]) / float64(totalClassified)
		}
	} else {
		usingDefault = true
		weights["us_equity"] = 0.70
		weights["intl_equity"] = 0.15
		weights["fixed_income"] = 0.15
	}

	if snap != nil {
		snap.UsingDefaultAllocation = usingDefault
		shares := make([]AssetClassShare, 0, len(classOrder))
		for _, k := range classOrder {
			shares = append(shares, AssetClassShare{
				Key:               k,
				Label:             labelByClass[k],
				ValueCents:        valByClass[k],
				WeightPct:         round1(weights[k] * 100),
				ExpectedReturnPct: round2(retByClass[k]),
				VolatilityPct:     round1(volByClass[k]),
			})
		}
		snap.AssetClasses = shares
	}

	if !p.UseHoldingsBlendedReturn {
		nomPct = p.CustomReturnPct
		volPct = p.CustomVolatilityPct
	} else {
		for _, k := range classOrder {
			nomPct += weights[k] * retByClass[k]
		}
		var variance float64
		for _, a := range classOrder {
			wa := weights[a]
			if wa == 0 {
				continue
			}
			sa := volByClass[a] / 100.0
			for _, b := range classOrder {
				wb := weights[b]
				if wb == 0 {
					continue
				}
				sb := volByClass[b] / 100.0
				variance += wa * wb * sa * sb * assetCorrelation(a, b)
			}
		}
		if variance > 0 {
			volPct = math.Sqrt(variance) * 100.0
		}
	}

	infl := p.InflationPct / 100.0
	realPct = (((1.0 + nomPct/100.0) / (1.0 + infl)) - 1.0) * 100.0
	return round2(nomPct), round2(realPct), round2(volPct)
}

func assetCorrelation(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "cash" || b == "cash" {
		return 0.0
	}
	if a > b {
		a, b = b, a
	}
	switch a + ":" + b {
	case "intl_equity:us_equity":
		return 0.78
	case "alternatives:us_equity":
		return 0.55
	case "alternatives:intl_equity":
		return 0.50
	case "fixed_income:us_equity":
		return 0.10
	case "fixed_income:intl_equity":
		return 0.10
	case "alternatives:fixed_income":
		return 0.15
	default:
		return 0.0
	}
}

func yearReturnAndVol(p Profile, age int, workNom, workVol float64) (float64, float64) {
	if !p.EnableGlidePath {
		return workNom, workVol
	}
	span := p.GlideStartYearsBefore
	if span < 1 {
		span = 1
	}
	startAge := p.RetirementAge - span
	retNom := p.RetirementTargetReturnPct / 100.0
	retVol := p.RetirementTargetVolPct / 100.0
	if age <= startAge {
		return workNom, workVol
	}
	if age >= p.RetirementAge {
		return retNom, retVol
	}
	frac := float64(age-startAge) / float64(p.RetirementAge-startAge)
	return workNom + frac*(retNom-workNom), workVol + frac*(retVol-workVol)
}
