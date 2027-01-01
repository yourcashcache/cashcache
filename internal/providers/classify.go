package providers

import "strings"

var knownCryptoTickers = map[string]bool{
	"BTC": true, "ETH": true, "SOL": true, "USDC": true, "USDT": true,
	"ADA": true, "XRP": true, "DOGE": true, "AVAX": true, "LINK": true,
	"DOT": true, "POL": true, "MATIC": true, "LTC": true, "BCH": true,
	"UNI": true, "ATOM": true, "XLM": true, "SUI": true, "NEAR": true,
	"APT": true, "HBAR": true, "ARB": true, "OP": true, "SHIB": true,
	"TON": true, "WBTC": true, "STETH": true, "XMR": true, "ALGO": true,
	"AAVE": true, "MKR": true,
}

var knownCryptoETFs = map[string]bool{
	"IBIT": true, "FBTC": true, "BITB": true, "ARKB": true,
	"GBTC": true, "ETHA": true, "FETH": true, "ETHE": true,
}

// ClassifyAssetClass infers an asset class from ticker symbol, security name, and normalized security type.
func ClassifyAssetClass(ticker *string, name, secType string) string {
	t := ""
	if ticker != nil {
		t = strings.ToUpper(strings.TrimSpace(*ticker))
	}
	n := strings.ToLower(strings.TrimSpace(name))

	if secType == "cash" {
		return "cash"
	}
	if secType == "crypto" {
		return "crypto"
	}
	if secType == "commodity" {
		return "alternatives"
	}

	if knownCryptoETFs[t] {
		return "crypto"
	}
	if base, ok := strings.CutSuffix(t, "-USD"); ok && knownCryptoTickers[base] {
		return "crypto"
	}
	if knownCryptoTickers[t] && (secType == "" || secType == "other" || secType == "crypto") {
		return "crypto"
	}

	switch t {
	case "SPAXX", "VMFXX", "SWVXX", "SGOV", "BIL", "SHV", "FDRXX", "SPRXX", "SNVXX", "TTTXX":
		return "cash"
	case "BND", "AGG", "VBTLX", "FXNAX", "TLT", "BSV", "BIV", "IEF", "SHY", "VCIT", "VCSH", "TIP", "SCHZ", "MUB", "BNDX":
		return "fixed_income"
	case "VXUS", "IXUS", "VEA", "VWO", "VTIAX", "FTIHX", "EFA", "EEM", "SCHF", "SCHE", "IEFA", "IEMG", "FSPSX":
		return "intl_equity"
	case "GC=F", "SI=F", "PL=F", "PA=F",
		"VNQ", "SCHH", "GLD", "IAU", "GLDM", "SLV", "PPLT", "PALL", "SGOL", "PHYS", "PSLV", "DBC":
		return "alternatives"
	case "VTI", "VOO", "SPY", "IVV", "QQQ", "QQQM", "VTSAX", "VFIAX", "FXAIX", "FSKAX", "SCHB", "SCHD", "SCHX", "IWM", "DIA", "VT", "VUG", "VTV", "VO", "VB",
		"VGT", "VFTAX", "VIG", "VYM", "VXF", "VBK", "VBR", "SCHG", "MGK", "VONG", "VONV", "SPLG", "ITOT", "SWTSX", "SWPPX",
		"XLK", "XLF", "XLV", "XLE", "XLY", "XLP", "XLI", "XLU", "XLB":
		return "us_equity"
	}

	if strings.Contains(n, "money market") || strings.Contains(n, "treasury cash") || strings.Contains(n, "cash sweep") {
		return "cash"
	}
	if secType == "bond" || strings.Contains(n, "bond") || strings.Contains(n, "fixed income") || strings.Contains(n, "treasury") {
		return "fixed_income"
	}
	if strings.Contains(n, "international") || strings.Contains(n, "emerging market") || strings.Contains(n, "non-us") || strings.Contains(n, "ex-us") || strings.Contains(n, "developed markets") {
		return "intl_equity"
	}
	if strings.Contains(n, "bitcoin") || strings.Contains(n, "ethereum") || strings.Contains(n, "solana") || strings.Contains(n, "crypto") {
		return "crypto"
	}
	if strings.Contains(n, "real estate") || strings.Contains(n, "reit") ||
		strings.Contains(n, "gold") || strings.Contains(n, "silver") ||
		strings.Contains(n, "platinum") || strings.Contains(n, "palladium") ||
		strings.Contains(n, "bullion") {
		return "alternatives"
	}
	if secType == "equity" ||
		strings.Contains(n, "s&p 500") ||
		strings.Contains(n, "500 index") ||
		strings.Contains(n, "index trust") ||
		strings.Contains(n, "social index") ||
		strings.Contains(n, "information technology") ||
		strings.Contains(n, "large cap") ||
		strings.Contains(n, "mid cap") ||
		strings.Contains(n, "small cap") ||
		strings.Contains(n, "total market") ||
		strings.Contains(n, "total stock") ||
		strings.Contains(n, "us equity") ||
		strings.Contains(n, "u.s. equity") {
		return "us_equity"
	}
	return "unclassified"
}
