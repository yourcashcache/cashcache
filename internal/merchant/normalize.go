package merchant

import (
	"regexp"
	"strings"
	"unicode"

	"cashcache/internal/domain"
)

var (
	prefixPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(pos\s+debit(\s+purchase)?|debit\s+card\s+purchase|checkcard|ach\s+debit|ach\s+credit|recurring\s+debit|recurring\s+payment|visa\s+purchase|purchase\s+authorized\s+on\s+\d{1,2}/\d{1,2})\s+`),
		regexp.MustCompile(`(?i)^(sq\s*\*|tst\s*\*|sp\s+|pp\s*\*|paypal\s*\*|google\s*\*|apl\s*\*|dd\s*\*|ic\s*\*|uep\s*\*|wpy\s*\*|ckt\s*\*|intuit\s*\*)\s*`),
	}
	suffixPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\s+(store|str|unit|loc|#)\s*#?\d+[a-z0-9-]*$`),
		regexp.MustCompile(`(?i)\s*#\d+[a-z0-9-]*$`),
		regexp.MustCompile(`(?i)\s+x{2,}\d{3,6}$`),
		regexp.MustCompile(`(?i)\s*\*[a-z0-9]{4,}$`),
		regexp.MustCompile(`(?i)\s+\d{3,}-\d{3,}-\d{4}$`),
		regexp.MustCompile(`(?i)\s+[0-9]{5,}$`),
		regexp.MustCompile(`(?i)\s+(al|ak|az|ar|ca|co|ct|de|dc|fl|ga|hi|id|il|in|ia|ks|ky|la|me|md|ma|mi|mn|ms|mo|mt|ne|nv|nh|nj|nm|ny|nc|nd|oh|ok|or|pa|ri|sc|sd|tn|tx|ut|vt|va|wa|wv|wi|wy)$`),
	}
	multiSpaceRe = regexp.MustCompile(`\s+`)
	nonAlnumRe   = regexp.MustCompile(`[^a-z0-9]+`)
)

type brandRule struct {
	substr    string
	canonical string
}

var knownBrands = []brandRule{
	{"amzn mktp", "Amazon"},
	{"amazon.com", "Amazon"},
	{"amazon mktpl", "Amazon"},
	{"amazon prime", "Amazon Prime"},
	{"prime video", "Amazon Prime Video"},
	{"wholefds", "Whole Foods Market"},
	{"whole foods", "Whole Foods Market"},
	{"trader joe", "Trader Joe's"},
	{"costco whse", "Costco"},
	{"costco gas", "Costco Gas"},
	{"target t-", "Target"},
	{"wal-mart", "Walmart"},
	{"wm supercenter", "Walmart"},
	{"uber *eats", "Uber Eats"},
	{"uber eats", "Uber Eats"},
	{"uber *trip", "Uber"},
	{"uber trip", "Uber"},
	{"dd *doordash", "DoorDash"},
	{"doordash", "DoorDash"},
	{"apple.com/bill", "Apple"},
	{"netflix.com", "Netflix"},
	{"spotify usa", "Spotify"},
	{"starbucks", "Starbucks"},
	{"chipotle", "Chipotle"},
	{"panera bread", "Panera Bread"},
	{"cvs/pharmacy", "CVS"},
	{"walgreens", "Walgreens"},
	{"the home depot", "Home Depot"},
	{"home depot", "Home Depot"},
	{"lowe's", "Lowe's"},
	{"lowes #", "Lowe's"},
	{"best buy", "Best Buy"},
	{"delta air", "Delta Air Lines"},
	{"united air", "United Airlines"},
	{"american air", "American Airlines"},
	{"southwest air", "Southwest Airlines"},
	{"airbnb", "Airbnb"},
	{"github", "GitHub"},
	{"openai", "OpenAI"},
	{"anthropic", "Anthropic"},
	{"comcast", "Xfinity"},
	{"xfinity", "Xfinity"},
	{"verizon wireless", "Verizon"},
	{"t-mobile", "T-Mobile"},
	{"at&t", "AT&T"},
}

var acronyms = map[string]string{
	"cvs":  "CVS",
	"ups":  "UPS",
	"usps": "USPS",
	"at&t": "AT&T",
	"att":  "AT&T",
	"rei":  "REI",
	"ikea": "IKEA",
	"hbo":  "HBO",
	"aws":  "AWS",
	"aaa":  "AAA",
	"ymca": "YMCA",
	"bp":   "BP",
	"kfc":  "KFC",
	"dq":   "DQ",
	"tj":   "TJ",
	"llc":  "LLC",
	"inc":  "Inc",
	"irs":  "IRS",
	"dmv":  "DMV",
	"hsa":  "HSA",
}

// CanonicalKey produces a stable lowercase alphanumeric key for alias lookup and merchant grouping.
func CanonicalKey(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	s = nonAlnumRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(multiSpaceRe.ReplaceAllString(s, " "))
	return s
}

// NormalizeMerchantName cleans messy card/ACH processor strings into readable merchant names.
func NormalizeMerchantName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = multiSpaceRe.ReplaceAllString(s, " ")
	low := strings.ToLower(s)
	for _, b := range knownBrands {
		if strings.Contains(low, b.substr) {
			return b.canonical
		}
	}

	cleaned := s
	for pass := 0; pass < 2; pass++ {
		for _, re := range prefixPatterns {
			cleaned = re.ReplaceAllString(cleaned, "")
		}
	}
	cleaned = strings.TrimSpace(cleaned)
	for pass := 0; pass < 3; pass++ {
		prev := cleaned
		for _, re := range suffixPatterns {
			cleaned = re.ReplaceAllString(cleaned, "")
		}
		cleaned = strings.TrimSpace(strings.TrimRight(cleaned, "-*/.,"))
		if cleaned == prev {
			break
		}
	}
	if cleaned == "" {
		cleaned = s
	}

	return titleCasePreservingAcronyms(cleaned)
}

func titleCasePreservingAcronyms(s string) string {
	// If already mixed-case (not ALL CAPS and not all lower), preserve casing unless noisy.
	hasUpper, hasLower := false, false
	for _, r := range s {
		if unicode.IsUpper(r) {
			hasUpper = true
		} else if unicode.IsLower(r) {
			hasLower = true
		}
	}
	if hasUpper && hasLower {
		return strings.TrimSpace(multiSpaceRe.ReplaceAllString(s, " "))
	}

	words := strings.Fields(s)
	for i, w := range words {
		wl := strings.ToLower(w)
		if acr, ok := acronyms[wl]; ok {
			words[i] = acr
			continue
		}
		runes := []rune(wl)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

// ApplyAliases resolves a raw bank description/merchant name using user-saved aliases first,
// falling back to deterministic processor normalization.
func ApplyAliases(raw string, aliases []domain.MerchantAlias) (string, *domain.MerchantAlias) {
	norm := NormalizeMerchantName(raw)
	rawKey := CanonicalKey(raw)
	normKey := CanonicalKey(norm)

	// 1. Exact canonical key match (highest priority)
	for i := range aliases {
		pat := CanonicalKey(aliases[i].Pattern)
		if pat == "" {
			continue
		}
		if pat == rawKey || pat == normKey {
			return aliases[i].CanonicalName, &aliases[i]
		}
	}
	// 2. Substring match on normalized or raw key (prefer longer patterns)
	bestIdx := -1
	bestLen := 0
	for i := range aliases {
		pat := CanonicalKey(aliases[i].Pattern)
		if len(pat) < 3 {
			continue
		}
		if (strings.Contains(rawKey, pat) || strings.Contains(normKey, pat)) && len(pat) > bestLen {
			bestIdx = i
			bestLen = len(pat)
		}
	}
	if bestIdx >= 0 {
		return aliases[bestIdx].CanonicalName, &aliases[bestIdx]
	}
	return norm, nil
}
