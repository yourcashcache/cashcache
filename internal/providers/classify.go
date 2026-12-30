package providers

import "strings"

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
	switch t {
	case "SPAXX", "VMFXX", "SWVXX", "SGOV", "BIL", "SHV", "FDRXX", "SPRXX", "SNVXX", "TTTXX":
		return "cash"
	case "BND", "AGG", "VBTLX", "FXNAX", "TLT", "BSV", "BIV", "IEF", "SHY", "VCIT", "VCSH", "TIP", "SCHZ", "MUB", "BNDX":
		return "fixed_income"
	case "VXUS", "IXUS", "VEA", "VWO", "VTIAX", "FTIHX", "EFA", "EEM", "SCHF", "SCHE", "IEFA", "IEMG", "FSPSX":
		return "intl_equity"
	case "VNQ", "SCHH", "GLD", "IAU", "IBIT", "FBTC", "SLV", "DBC":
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
	if secType == "crypto" || strings.Contains(n, "real estate") || strings.Contains(n, "reit") || strings.Contains(n, "bitcoin") || strings.Contains(n, "gold trust") {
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
