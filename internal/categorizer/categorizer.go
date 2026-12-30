package categorizer

import (
	"regexp"
	"strings"

	"cashcache/internal/domain"
)

var (
	rePrefixDate = regexp.MustCompile(`^(?i)(purchase authorized on \d{2}/\d{2}|checkcard \d+|debit card purchase|pos debit|pos purchase|recurring payment|ach debit|ach credit|direct dep|direct deposit|tst\*|sq \*|sp |paypal \*|dd \*|uber \*)\s*`)
	reHashNum    = regexp.MustCompile(`#\s*[a-z0-9-]+`)
	reStarRef    = regexp.MustCompile(`\*[a-z0-9]+`)
	reLongDigits = regexp.MustCompile(`\b\d{4,}\b`)
	reNonAlpha   = regexp.MustCompile(`[^a-z0-9]+`)
	reSpaces     = regexp.MustCompile(`\s+`)
)

// NormalizeMerchant returns a stable lowercase merchant key suitable for history matching.
// Returns an empty string if the resulting key is shorter than 3 characters.
func NormalizeMerchant(merchant, description string) string {
	raw := strings.TrimSpace(merchant)
	if raw == "" {
		raw = strings.TrimSpace(description)
	}
	if raw == "" {
		return ""
	}
	s := strings.ToLower(raw)
	for i := 0; i < 3; i++ {
		next := strings.TrimSpace(rePrefixDate.ReplaceAllString(s, ""))
		if next == s {
			break
		}
		s = next
	}
	s = reHashNum.ReplaceAllString(s, " ")
	s = reStarRef.ReplaceAllString(s, " ")
	s = reLongDigits.ReplaceAllString(s, " ")
	s = reNonAlpha.ReplaceAllString(s, " ")
	s = strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
	if len(s) < 3 {
		return ""
	}
	return s
}

// BuildMerchantHistory builds a normalized-merchant -> categoryID lookup from previously categorized transactions.
// User-modified transactions carry weight 3; auto-categorized transactions carry weight 1.
func BuildMerchantHistory(txns []domain.Transaction) map[string]string {
	type tally map[string]int
	votes := make(map[string]tally)

	addVote := func(key, catID string, weight int) {
		if key == "" || catID == "" {
			return
		}
		m := votes[key]
		if m == nil {
			m = make(tally)
			votes[key] = m
		}
		m[catID] += weight
	}

	for _, t := range txns {
		if t.CategoryID == nil || *t.CategoryID == "" {
			continue
		}
		catID := *t.CategoryID
		weight := 1
		if t.UserModifiedAt != nil {
			weight = 3
		}
		seen := make(map[string]bool, 3)
		for _, candidate := range []string{
			ptrStr(t.MerchantName),
			t.OriginalDescription,
			t.DisplayName,
		} {
			if k := NormalizeMerchant(candidate, ""); k != "" && !seen[k] {
				seen[k] = true
				addVote(k, catID, weight)
			}
		}
	}

	out := make(map[string]string, len(votes))
	for key, catVotes := range votes {
		var bestCat string
		bestScore := -1
		for cid, score := range catVotes {
			if score > bestScore || (score == bestScore && cid < bestCat) {
				bestScore = score
				bestCat = cid
			}
		}
		if bestCat != "" {
			out[key] = bestCat
		}
	}
	return out
}

func ptrStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func hasPhrase(hay, phrase string) bool {
	return strings.Contains(hay, phrase)
}

func hasToken(spacedHay, token string) bool {
	return strings.Contains(spacedHay, " "+token+" ")
}

func hasAnyPhrase(hay string, phrases ...string) bool {
	for _, p := range phrases {
		if hasPhrase(hay, p) {
			return true
		}
	}
	return false
}

func hasAnyToken(spacedHay string, tokens ...string) bool {
	for _, tok := range tokens {
		if hasToken(spacedHay, tok) {
			return true
		}
	}
	return false
}

// InferCategoryHint maps merchant/description text (and sign of amountCents) to one of the
// seeded default category names, returning "" if no confident match is found.
func InferCategoryHint(merchant, description string, amountCents int64) string {
	combined := strings.ToLower(strings.TrimSpace(merchant + " " + description))
	if combined == "" {
		return ""
	}
	spaced := " " + strings.TrimSpace(reSpaces.ReplaceAllString(reNonAlpha.ReplaceAllString(combined, " "), " ")) + " "

	// 1. Credit Card Payments
	if hasAnyPhrase(combined,
		"credit card payment", "autopay", "payment thank you", "chase card",
		"amex epayment", "citi card", "discover e-payment", "capital one mobile pmt",
		"applecard gsbank", "cardmember serv", "ba electronic payment", "barclaycard",
	) {
		return "Credit Card Payment"
	}

	// 2. Account Transfers
	if hasAnyPhrase(combined,
		"online transfer", "internal transfer", "external transfer", "ach transfer",
		"wire transfer", "transfer to", "transfer from", "zelle", "venmo",
		"cash app", "ally transfer", "brokerage transfer", "fidelity transfer",
		"schwab transfer", "vanguard buy",
	) {
		return "Account Transfer"
	}

	// 3. Inflows
	if amountCents > 0 {
		if hasAnyPhrase(combined,
			"payroll", "direct dep", "direct deposit", "salary", "wages",
			"gusto", "workday", "paychex", "trinet", "rippling",
		) || hasAnyToken(spaced, "adp") {
			return "Salary"
		}
		if hasAnyPhrase(combined,
			"interest paid", "interest payment", "interest credit", "savings interest",
			"apy interest", "dividend", "cash div", "div reinvest", "capital gain",
		) {
			return "Dividends & Interest"
		}
		if hasAnyPhrase(combined,
			"tax refund", "irs treas", "cashback", "cash back", "rebate", "reward redemption",
		) {
			return "Other Income"
		}
	}

	// 4. High-specificity overrides BEFORE parent brands
	if hasAnyPhrase(combined, "costco gas", "sam's gas", "sams gas", "kroger fuel", "safeway fuel") {
		return "Transportation"
	}
	if hasAnyPhrase(combined, "walmart pharmacy", "cvs pharmacy", "target pharmacy") {
		return "Healthcare"
	}
	if hasAnyPhrase(combined, "uber eats", "ubereats", "doordash", "grubhub", "postmates", "seamless", "caviar") {
		return "Dining Out"
	}
	if hasAnyPhrase(combined, "amazon fresh", "whole foods", "wholefds") {
		return "Groceries"
	}
	if hasAnyPhrase(combined,
		"amazon prime", "prime video", "apple.com/bill", "apple one",
		"icloud", "youtube tv", "youtube premium", "google one", "google storage", "simplefin",
	) {
		return "Subscriptions"
	}
	if hasPhrase(combined, "delta dental") {
		return "Insurance"
	}

	// 5. Groceries
	if hasAnyPhrase(combined,
		"trader joe", "kroger", "safeway", "albertsons", "publix", "wegmans",
		"aldi", "lidl", "sprouts", "h-e-b", "meijer", "ralphs", "vons",
		"king soopers", "fred meyer", "giant food", "stop & shop", "food lion",
		"shoprite", "harris teeter", "winco", "fresh market", "market basket",
		"hy-vee", "piggly wiggly", "instacart", "costco", "sam's club", "sams club",
		"bj's wholesale", "supermarket", "grocery", "groceries",
	) || hasAnyToken(spaced, "heb") {
		return "Groceries"
	}

	// 6. Subscriptions
	if hasAnyPhrase(combined,
		"netflix", "spotify", "hulu", "disney+", "disney plus", "hbo max", "max.com",
		"audible", "kindle unlim", "paramount+", "peacock", "apple tv", "siriusxm",
		"new york times", "wall street journal", "washington post", "substack", "patreon",
		"dropbox", "1password", "bitwarden", "proton", "nordvpn", "mullvad",
		"chatgpt", "openai", "claude.ai", "anthropic", "github", "vercel",
		"cloudflare", "digitalocean", "microsoft 365", "adobe", "figma", "notion",
		"linkedin", "playstation", "xbox", "nintendo", "steam", "peloton",
		"planet fitness", "equinox", "la fitness", "24 hour fitness", "ymca",
	) || hasAnyToken(spaced, "nyt", "wsj", "aws", "gym") {
		return "Subscriptions"
	}

	// 7. Insurance
	if hasAnyPhrase(combined,
		"geico", "progressive", "state farm", "allstate", "usaa", "liberty mutual",
		"farmers ins", "nationwide", "travelers", "american family", "lemonade ins",
		"metlife", "prudential", "aetna", "cigna", "unitedhealth", "blue cross",
		"bluecross", "anthem", "humana", "aflac", "chubb", "erie ins",
		"auto-owners", "mercury ins", "insurance",
	) || hasAnyToken(spaced, "vsp") {
		return "Insurance"
	}

	// 8. Healthcare
	if hasAnyPhrase(combined,
		"walgreens", "rite aid", "pharmacy", "hospital", "medical", "clinic",
		"urgent care", "quest diagnostics", "labcorp", "kaiser", "optum",
		"dental", "dentist", "orthodont", "optometry", "vision", "warby parker",
		"zocdoc", "one medical", "mychart", "copay", "therapy", "chiropractic",
		"pediatric", "dermatology", "radiology", "doctor", "physician",
		"health center", "goodrx",
	) || hasAnyToken(spaced, "cvs") {
		return "Healthcare"
	}

	// 9. Transportation
	if hasAnyPhrase(combined,
		"lyft", "chevron", "exxon", "marathon petro", "sunoco", "valero", "citgo",
		"phillips 66", "conoco", "sinclair", "arco", "circle k", "7-eleven",
		"wawa", "sheetz", "quiktrip", "racetrac", "casey's", "pilot flying",
		"love's", "buc-ee", "tesla supercharger", "chargepoint", "electrify america",
		"evgo", "fastrak", "e-zpass", "ezpass", "sunpass", "ipass", "txtag",
		"parking", "spothero", "parkmobile", "parkwhiz", "wmata", "mbta", "septa",
		"metro transit", "clipper", "omny", "amtrak", "jiffy lube", "valvoline",
		"firestone", "discount tire", "autozone", "o'reilly", "advance auto",
		"napa auto", "car wash", "gas station",
	) || hasAnyToken(spaced, "uber", "shell", "mobil", "bp", "toll", "mta", "bart", "cta", "dmv", "fuel") {
		return "Transportation"
	}

	// 10. Dining Out
	if hasAnyPhrase(combined,
		"starbucks", "dunkin", "peet's", "blue bottle", "philz", "chipotle",
		"mcdonald", "chick-fil-a", "panera", "subway", "wendy's", "wendys",
		"burger king", "taco bell", "in-n-out", "five guys", "shake shack",
		"sweetgreen", "cava", "panda express", "domino's", "dominos", "pizza hut",
		"papa john", "little caesars", "olive garden", "chili's", "applebee",
		"outback", "cheesecake factory", "buffalo wild wings", "jersey mike",
		"jimmy john", "firehouse subs", "wingstop", "popeyes", "sonic drive",
		"arby's", "arbys", "culver", "whataburger", "tst*", "cafe", "coffee",
		"bakery", "bistro", "grill", "tavern", "brewery", "sushi", "ramen",
		"taqueria", "pizzeria", "diner", "steakhouse", "restaurant", "ice cream",
		"boba", "gelato", "pizza",
	) || hasAnyToken(spaced, "kfc") {
		return "Dining Out"
	}

	// 11. Utilities
	if hasAnyPhrase(combined,
		"comcast", "xfinity", "verizon", "at&t", "t-mobile", "tmobile",
		"mint mobile", "google fi", "spectrum", "cox comm", "frontier comm",
		"centurylink", "optimum", "starlink", "pg&e", "con edison", "coned",
		"duke energy", "southern california edison", "ladwp", "fpl", "florida power",
		"pacific power", "xcel energy", "dominion energy", "national grid",
		"eversource", "pepco", "dte energy", "consumers energy", "ameren",
		"entergy", "pse&g", "pseg", "georgia power", "centerpoint", "atmos energy",
		"piedmont natural gas", "nicor gas", "socalgas", "water utility",
		"water dept", "municipal water", "sewer", "waste management",
		"republic services", "recology", "electric", "power & light", "internet",
		"broadband", "utility", "utilities",
	) || hasAnyToken(spaced, "att", "pge", "bge") {
		return "Utilities"
	}

	// 12. Housing
	if hasAnyPhrase(combined,
		"apartments", "property management", "landlord", "homeowners assoc",
		"mortgage", "rocket mortgage", "quicken loans", "pennymac", "mr cooper",
		"freedom mortgage", "loancare", "shellpoint", "newrez", "guild mortgage",
		"caliber home", "home depot", "lowe's", "lowes", "ace hardware", "menards",
		"true value", "ikea", "wayfair", "sherwin-williams", "rentpayment",
		"bilt rewards", "appfolio", "buildium", "yardi",
	) || hasAnyToken(spaced, "rent", "hoa") {
		return "Housing"
	}

	// 13. Travel
	if hasAnyPhrase(combined,
		"delta air", "united air", "american air", "southwest air", "jetblue",
		"alaska air", "spirit air", "frontier air", "air canada", "british airways",
		"lufthansa", "airbnb", "vrbo", "marriott", "hilton", "hyatt",
		"holiday inn", "hampton inn", "courtyard", "sheraton", "westin",
		"fairfield inn", "best western", "wyndham", "booking.com", "expedia",
		"hotels.com", "priceline", "kayak", "tripadvisor", "hertz",
		"enterprise rent", "budget rent", "national car", "alamo rent", "turo",
		"tsa precheck", "global entry", "airport", "airline", "hotel", "resort", "cruise",
	) || hasAnyToken(spaced, "ihg", "avis") {
		return "Travel"
	}

	// 14. Entertainment
	if hasAnyPhrase(combined,
		"regal cinema", "cinemark", "alamo drafthouse", "fandango", "ticketmaster",
		"stubhub", "seatgeek", "live nation", "eventbrite", "bowling", "arcade",
		"museum", "aquarium", "concert", "theater", "theatre", "cinema",
		"golf", "ski resort", "epic pass", "ikon pass", "mini golf",
		"dave & buster", "topgolf",
	) || hasAnyToken(spaced, "amc", "zoo", "axs") {
		return "Entertainment"
	}

	// 15. Shopping
	if hasAnyPhrase(combined,
		"amazon", "amzn", "target", "walmart", "best buy", "apple store",
		"ebay", "etsy", "nordstrom", "macy's", "macys", "kohl's", "kohls",
		"tj maxx", "tjmaxx", "marshalls", "ross stores", "homegoods", "old navy",
		"banana republic", "uniqlo", "zara", "h&m", "nike", "adidas", "lululemon",
		"dick's sporting", "sephora", "ulta", "bath & body", "bed bath",
		"crate & barrel", "williams-sonoma", "pottery barn", "container store",
		"staples", "office depot", "micro center", "b&h photo", "chewy", "petco",
		"petsmart", "barnes & noble", "michaels", "joann", "hobby lobby",
		"dollar tree", "dollar general", "five below",
	) || hasAnyToken(spaced, "gap", "rei") {
		return "Shopping"
	}

	return ""
}

// ResolveCategory chooses a category ID using precedence:
//  1. Learned merchant history
//  2. Provider category hint (e.g. Plaid)
//  3. Built-in merchant heuristic
func ResolveCategory(
	merchant, description string,
	amountCents int64,
	providerHint string,
	catIDByName map[string]string,
	learnedByMerchant map[string]string,
) (catID *string, source string, hint string) {
	if len(learnedByMerchant) > 0 {
		for _, candidate := range []string{merchant, description} {
			key := NormalizeMerchant(candidate, "")
			if key == "" {
				continue
			}
			if cid, ok := learnedByMerchant[key]; ok && cid != "" {
				c := cid
				return &c, "history", ""
			}
		}
	}

	if h := strings.TrimSpace(providerHint); h != "" {
		if cid, ok := catIDByName[strings.ToLower(h)]; ok && cid != "" {
			c := cid
			return &c, "provider", h
		}
	}

	if h := InferCategoryHint(merchant, description, amountCents); h != "" {
		if cid, ok := catIDByName[strings.ToLower(h)]; ok && cid != "" {
			c := cid
			return &c, "heuristic", h
		}
	}

	return nil, "", ""
}
