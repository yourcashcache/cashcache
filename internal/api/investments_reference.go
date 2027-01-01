package api

import (
	"math"
	"strings"
)

const expenseRatioOverridesKey = "expense_ratio_overrides_v1"

// builtinExpenseRatios maps major ETFs and mutual funds to annual expense ratio percentages.
var builtinExpenseRatios = map[string]float64{
	// US Total Market & S&P 500
	"VTI":   0.03,
	"VTSAX": 0.04,
	"VOO":   0.03,
	"VFIAX": 0.04,
	"SPY":   0.09,
	"SPLG":  0.02,
	"IVV":   0.03,
	"ITOT":  0.03,
	"SCHB":  0.03,
	"SCHX":  0.03,
	"SPTM":  0.03,
	"FXAIX": 0.015,
	"FSKAX": 0.015,
	"FZROX": 0.00,
	"FNILX": 0.00,
	"SWPPX": 0.02,
	"SWTSX": 0.03,
	"VV":    0.04,
	"IWB":   0.15,
	"IWM":   0.19,
	"VTWO":  0.10,
	// Growth / Value / Size / Factor
	"QQQ":   0.20,
	"QQQM":  0.15,
	"VUG":   0.04,
	"VTV":   0.04,
	"VB":    0.05,
	"VSMAX": 0.05,
	"VO":    0.04,
	"VIMAX": 0.05,
	"SCHG":  0.04,
	"SCHV":  0.06,
	"SCHD":  0.06,
	"VIG":   0.06,
	"VYM":   0.06,
	"DGRO":  0.08,
	"JEPI":  0.35,
	"JEPQ":  0.35,
	"ARKK":  0.75,
	"XLK":   0.09,
	"XLF":   0.09,
	"XLV":   0.09,
	"XLE":   0.09,
	"VGT":   0.09,
	"VFTAX": 0.11,
	"VWIGX": 0.36,
	"VWILX": 0.26,
	"VUSTX": 0.20,
	"VUSUX": 0.10,
	"VFIDX": 0.10,
	"VFIJX": 0.11,
	"VGHAX": 0.29,
	"VGHCX": 0.34,
	"VWUSX": 0.32,
	"VWUAX": 0.22,
	"VPMAX": 0.31,
	"VPMCX": 0.38,
	"VWINX": 0.23,
	"VWIAX": 0.16,
	"VWELX": 0.25,
	"VWENX": 0.18,
	"VBINX": 0.18,
	"VBIAX": 0.07,
	"VFINX": 0.14,
	"VTSMX": 0.14,
	"VGTSX": 0.17,
	"VBMFX": 0.15,
	"VTTHX": 0.08,
	"VFIFX": 0.08,
	"VFFVX": 0.08,
	"VTIVX": 0.08,
	"VTHRX": 0.08,
	"VTTSX": 0.08,
	"VLXVX": 0.08,
	"VSVNX": 0.08,
	"FSPSX": 0.035,
	"FSMDX": 0.025,
	"FSSNX": 0.025,
	"FBGRX": 0.69,
	"FCNTX": 0.39,
	"SMH":   0.35,
	"SOXX":  0.35,
	"AVUV":  0.25,
	"AVDV":  0.36,
	"MTUM":  0.15,
	"QUAL":  0.15,
	"IWF":   0.19,
	"IWD":   0.19,
	// International
	"VXUS":  0.07,
	"VTIAX": 0.11,
	"IXUS":  0.07,
	"VEU":   0.07,
	"VEA":   0.06,
	"VWO":   0.08,
	"IEMG":  0.09,
	"IEFA":  0.07,
	"EFA":   0.32,
	"EEM":   0.70,
	"FTIHX": 0.06,
	"FZILX": 0.00,
	"SWISX": 0.06,
	"SCHF":  0.06,
	"SCHE":  0.11,
	"VT":    0.07,
	// Fixed Income / Bonds
	"BND":   0.03,
	"VBTLX": 0.05,
	"AGG":   0.03,
	"SCHZ":  0.03,
	"BNDX":  0.07,
	"VTABX": 0.11,
	"FXNAX": 0.025,
	"SWAGX": 0.04,
	"BSV":   0.04,
	"BIV":   0.04,
	"BLV":   0.04,
	"TLT":   0.15,
	"IEF":   0.15,
	"SHY":   0.15,
	"TIP":   0.19,
	"VTIP":  0.04,
	"MUB":   0.07,
	"VTEB":  0.05,
	"LQD":   0.14,
	"HYG":   0.49,
	"VCIT":  0.04,
	"VCSH":  0.04,
	"VGIT":  0.04,
	"VGSH":  0.04,
	"VGLT":  0.04,
	// Cash / Money Market / Short Treasury
	"SGOV":  0.09,
	"BIL":   0.14,
	"USFR":  0.15,
	"TFLO":  0.15,
	"VUSXX": 0.09,
	"VMFXX": 0.11,
	"VMRXX": 0.10,
	"SPAXX": 0.42,
	"FDRXX": 0.34,
	"SPRXX": 0.42,
	"SWVXX": 0.34,
	"TTTXX": 0.18,
	"SNSXX": 0.34,
	"FDLXX": 0.42,
	// REITs / Alternatives / Target Date
	"VNQ":   0.12,
	"VGSLX": 0.12,
	"SCHH":  0.07,
	"GLD":   0.40,
	"GLDM":  0.10,
	"IAU":   0.25,
	"SLV":   0.50,
	"PHYS":  0.39,
	"PSLV":  0.58,
	"IBIT":  0.25,
	"FBTC":  0.25,
	"BITB":  0.20,
	"ARKB":  0.21,
	"ETHA":  0.25,
	"FETH":  0.25,
	"GBTC":  1.50,
}

var replacementPairs = map[string][]string{
	"VTI":   {"ITOT", "SCHB", "SPTM"},
	"VTSAX": {"VTI", "ITOT", "SCHB"},
	"VOO":   {"IVV", "SPLG", "SCHX"},
	"VFIAX": {"VOO", "IVV", "SPLG"},
	"SPY":   {"VOO", "IVV", "SPLG"},
	"IVV":   {"VOO", "SPLG", "SCHX"},
	"VXUS":  {"IXUS", "VEU", "SCHF"},
	"VTIAX": {"VXUS", "IXUS", "VEU"},
	"BND":   {"AGG", "SCHZ"},
	"VBTLX": {"BND", "AGG", "SCHZ"},
	"AGG":   {"BND", "SCHZ"},
	"QQQ":   {"QQQM", "SCHG", "VUG"},
	"QQQM":  {"VUG", "SCHG"},
	"VUG":   {"SCHG", "VOO"},
	"VTV":   {"SCHV", "IWD"},
	"VNQ":   {"SCHH", "USRT"},
	"SCHD":  {"VYM", "DGRO"},
	"SCHB":  {"VTI", "ITOT"},
	"SCHX":  {"VOO", "IVV"},
	"ITOT":  {"VTI", "SCHB"},
	"IXUS":  {"VXUS", "VEU"},
	"VEU":   {"VXUS", "IXUS"},
	"FXAIX": {"VOO", "IVV", "SPLG"},
	"FSKAX": {"VTI", "ITOT", "SCHB"},
	"FTIHX": {"VXUS", "IXUS"},
	"VIG":   {"DGRO", "SCHD"},
	"VB":    {"VTWO", "IJR"},
	"VO":    {"IJH", "SCHM"},
}

var reitTickers = map[string]bool{
	"VNQ": true, "VGSLX": true, "SCHH": true, "IYR": true, "USRT": true,
	"O": true, "AMT": true, "PLD": true, "EQIX": true, "SPG": true,
}

func resolveExpenseRatio(securityID, ticker, secType, assetClass string, overrides, liveCache map[string]float64) (pct float64, source string, known bool) {
	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	if overrides != nil {
		if v, ok := overrides[securityID]; ok {
			return math.Round(v*1000) / 1000, "override", true
		}
		if tUpper != "" {
			if v, ok := overrides[tUpper]; ok {
				return math.Round(v*1000) / 1000, "override", true
			}
		}
	}
	if liveCache != nil && tUpper != "" {
		if v, ok := liveCache[tUpper]; ok {
			return math.Round(v*1000) / 1000, "yahoo", true
		}
	}
	if tUpper != "" {
		if v, ok := builtinExpenseRatios[tUpper]; ok {
			return v, "builtin", true
		}
	}
	if secType == "equity" {
		return 0, "equity_zero", true
	}
	if secType == "cash" || assetClass == "cash" {
		return 0, "cash_zero", true
	}
	if secType == "crypto" || secType == "commodity" {
		return 0, "spot_zero", true
	}
	return 0, "", false
}

func lowerCostAlternativesFor(ticker, assetClass string) ([]string, float64) {
	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	if pairs, ok := replacementPairs[tUpper]; ok {
		alts := make([]string, 0, len(pairs))
		bestER := -1.0
		for _, p := range pairs {
			if p == tUpper {
				continue
			}
			alts = append(alts, p)
			if er, ok := builtinExpenseRatios[p]; ok {
				if bestER < 0 || er < bestER {
					bestER = er
				}
			}
		}
		if len(alts) > 0 {
			if bestER < 0 {
				bestER = 0.03
			}
			return alts, bestER
		}
	}
	switch assetClass {
	case "us_equity":
		return []string{"VTI", "VOO", "ITOT"}, 0.03
	case "intl_equity":
		return []string{"VXUS", "IXUS"}, 0.07
	case "fixed_income":
		return []string{"BND", "AGG", "SCHZ"}, 0.03
	case "cash":
		return []string{"SGOV", "VUSXX"}, 0.09
	case "crypto":
		return []string{"IBIT", "FBTC", "BITB"}, 0.20
	case "alternatives":
		return []string{"SCHH", "IAU"}, 0.12
	default:
		return []string{"VTI", "VXUS", "BND"}, 0.03
	}
}

func suggestReplacements(ticker, assetClass string) []string {
	tUpper := strings.ToUpper(strings.TrimSpace(ticker))
	out := make([]string, 0, 3)
	seen := map[string]bool{tUpper: true}
	add := func(cand string) {
		c := strings.ToUpper(strings.TrimSpace(cand))
		if c == "" || seen[c] {
			return
		}
		seen[c] = true
		out = append(out, c)
	}
	if pairs, ok := replacementPairs[tUpper]; ok {
		for _, p := range pairs {
			add(p)
		}
	}
	if len(out) == 0 {
		switch assetClass {
		case "us_equity":
			add("VTI")
			add("ITOT")
			add("SCHB")
		case "intl_equity":
			add("VXUS")
			add("IXUS")
			add("VEU")
		case "fixed_income":
			add("BND")
			add("AGG")
			add("SCHZ")
		}
	}
	if len(out) > 3 {
		return out[:3]
	}
	return out
}
