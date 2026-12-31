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

// InferCategoryHint maps merchant/description text (and sign of amountCents) to the
// highest-priority matching category name, returning "" if no confident match is found.
func InferCategoryHint(merchant, description string, amountCents int64) string {
	cands := InferCategoryCandidates(merchant, description, amountCents)
	if len(cands) == 0 {
		return ""
	}
	return cands[0]
}

// ExpandCategoryCandidates returns an ordered list of category names (aliases and safe
// fallbacks to default seeded categories) for a canonical category hint.
func ExpandCategoryCandidates(hint string) []string {
	h := strings.TrimSpace(hint)
	if h == "" {
		return nil
	}
	switch strings.ToLower(h) {
	case "childcare", "child care", "daycare":
		return []string{"Childcare", "Child Care", "Daycare", "Family & Kids"}
	case "education":
		return []string{"Education", "Education & Tuition", "Childcare"}
	case "kids activities":
		return []string{"Kids Activities", "Childcare", "Entertainment"}
	case "baby & supplies":
		return []string{"Baby & Supplies", "Childcare", "Shopping"}
	case "pets", "pet care":
		return []string{"Pets", "Pet Care", "Shopping"}
	case "home maintenance", "home improvement":
		return []string{"Home Maintenance", "Home Improvement", "Housing"}
	case "fitness", "gym":
		return []string{"Fitness", "Gym", "Subscriptions"}
	case "personal care":
		return []string{"Personal Care", "Shopping"}
	case "gifts & charity", "charity", "donations", "gifts":
		return []string{"Gifts & Charity", "Charity", "Donations", "Gifts"}
	case "taxes", "tax":
		return []string{"Taxes", "Tax"}
	case "cash back & rewards", "cash back", "cashback", "rewards", "cash back & rebates":
		return []string{"Cash Back & Rewards", "Cash Back", "Cashback", "Rewards", "Other Income"}
	case "professional services":
		return []string{"Professional Services"}
	default:
		return []string{h}
	}
}

func isCashBackOrRewards(combined string) bool {
	return hasAnyPhrase(combined,
		"cashback", "cash back", "cash-back", "daily cash",
		"reward redemption", "rewards redemption", "rewards credit", "reward credit",
		"reward bonus", "rewards bonus", "cash rewards", "cash reward",
		"point redemption", "points redemption", "points credit",
		"statement credit", "amex offer", "chase offer", "boa cash rewards",
		"citi thankyou", "thankyou points", "discover cashback", "capital one rewards",
		"fidelity rewards", "freedom cash", "sapphire credit",
		"rakuten", "ibotta", "honey gold", "topcashback", "rebate",
	)
}

// InferCategoryCandidates maps merchant/description text (and sign of amountCents) to an
// ordered candidate list of category names (aliases + safe fallbacks), returning nil if no
// confident match is found.
func InferCategoryCandidates(merchant, description string, amountCents int64) []string {
	combined := strings.ToLower(strings.TrimSpace(merchant + " " + description))
	if combined == "" {
		return nil
	}
	spaced := " " + strings.TrimSpace(reSpaces.ReplaceAllString(reNonAlpha.ReplaceAllString(combined, " "), " ")) + " "

	// 1. Credit Card Payments
	if hasAnyPhrase(combined,
		"credit card payment", "autopay", "payment thank you", "chase card",
		"amex epayment", "citi card", "discover e-payment", "capital one mobile pmt",
		"applecard gsbank", "cardmember serv", "ba electronic payment", "barclaycard",
	) {
		return []string{"Credit Card Payment"}
	}

	// 2. Account Transfers
	if hasAnyPhrase(combined,
		"online transfer", "internal transfer", "external transfer", "ach transfer",
		"wire transfer", "transfer to", "transfer from", "zelle", "venmo",
		"cash app", "ally transfer", "brokerage transfer", "fidelity transfer",
		"schwab transfer", "vanguard buy",
	) {
		return []string{"Account Transfer"}
	}

	// 3. Inflows
	if amountCents > 0 {
		if hasAnyPhrase(combined,
			"payroll", "direct dep", "direct deposit", "salary", "wages",
			"gusto", "workday", "paychex", "trinet", "rippling",
		) || hasAnyToken(spaced, "adp") {
			return []string{"Salary"}
		}
		if isCashBackOrRewards(combined) {
			return ExpandCategoryCandidates("Cash Back & Rewards")
		}
		if hasAnyPhrase(combined,
			"interest paid", "interest payment", "interest credit", "savings interest",
			"apy interest", "dividend", "cash div", "div reinvest", "capital gain",
		) {
			return []string{"Dividends & Interest"}
		}
		if hasAnyPhrase(combined,
			"tax refund", "irs treas",
		) {
			return []string{"Other Income"}
		}
	}

	// 4. High-specificity overrides BEFORE parent brands
	if hasAnyPhrase(combined, "costco gas", "sam's gas", "sams gas", "kroger fuel", "safeway fuel") {
		return []string{"Transportation"}
	}
	if hasAnyPhrase(combined, "walmart pharmacy", "cvs pharmacy", "target pharmacy") {
		return []string{"Healthcare"}
	}
	if hasAnyPhrase(combined, "uber eats", "ubereats", "doordash", "grubhub", "postmates", "seamless", "caviar") {
		return []string{"Dining Out"}
	}
	if hasAnyPhrase(combined, "amazon fresh", "whole foods", "wholefds") {
		return []string{"Groceries"}
	}
	if hasAnyPhrase(combined,
		"amazon prime", "prime video", "apple.com/bill", "apple one",
		"icloud", "youtube tv", "youtube premium", "google one", "google storage", "simplefin",
	) {
		return []string{"Subscriptions"}
	}
	if hasPhrase(combined, "delta dental") {
		return []string{"Insurance"}
	}

	// 4b. Pets (checked BEFORE Childcare so "doggy daycare" routes to Pets, not Childcare)
	if hasAnyPhrase(combined,
		"doggy daycare", "dog daycare", "chewy", "petco", "petsmart",
		"veterinar", "vet clinic", "animal hospital", "banfield",
		"rover.com", "pet grooming", "pet supplies", "pet food",
	) {
		return ExpandCategoryCandidates("Pets")
	}

	// 4c. Childcare & Family
	if hasAnyPhrase(combined,
		"daycare", "childcare", "child care", "preschool", "montessori",
		"kindercare", "bright horizons", "primrose school", "goddard school",
		"kiddie academy", "learning experience", "brightwheel", "procare",
		"tadpoles", "himama", "lillio", "care.com", "urbansitter", "bambino",
		"aftercare", "after school", "before care", "summer camp", "day camp",
		"nanny", "au pair", "babysit",
	) {
		return ExpandCategoryCandidates("Childcare")
	}

	// 4d. Kids Activities
	if hasAnyPhrase(combined,
		"swim school", "gymnastics", "soccer shots", "little league",
		"music lessons", "piano lessons", "ballet", "martial arts",
		"karate", "taekwondo", "youth sports",
	) {
		return ExpandCategoryCandidates("Kids Activities")
	}

	// 4e. Education
	if hasAnyPhrase(combined,
		"tuition", "kumon", "mathnasium", "scholastic", "university",
		"college", "school district", "529 plan",
	) {
		return ExpandCategoryCandidates("Education")
	}

	// 4f. Taxes (outflows only so tax refunds remain Other Income)
	if amountCents <= 0 && hasAnyPhrase(combined,
		"usataxpymt", "eftps", "turbotax", "h&r block", "hrblock",
		"property tax", "county tax", "state tax", "tax payment",
		"payusatax", "irs payment",
	) {
		return ExpandCategoryCandidates("Taxes")
	}

	// 4g. Gifts & Charity
	if hasAnyPhrase(combined,
		"gofundme", "red cross", "goodwill", "salvation army", "united way",
		"donation", "charity", "charitable", "1-800-flowers", "hallmark", "teleflora",
	) {
		return ExpandCategoryCandidates("Gifts & Charity")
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
		return []string{"Groceries"}
	}

	// 5b. Fitness (falls back to Subscriptions when Fitness category does not exist)
	if hasAnyPhrase(combined,
		"peloton", "planet fitness", "equinox", "la fitness", "24 hour fitness", "ymca",
		"orangetheory", "crossfit", "pilates", "yoga", "soulcycle", "barry's",
	) || hasAnyToken(spaced, "gym") {
		return ExpandCategoryCandidates("Fitness")
	}

	// 6. Subscriptions
	if hasAnyPhrase(combined,
		"netflix", "spotify", "hulu", "disney+", "disney plus", "hbo max", "max.com",
		"audible", "kindle unlim", "paramount+", "peacock", "apple tv", "siriusxm",
		"new york times", "wall street journal", "washington post", "substack", "patreon",
		"dropbox", "1password", "bitwarden", "proton", "nordvpn", "mullvad",
		"chatgpt", "openai", "claude.ai", "anthropic", "github", "vercel",
		"cloudflare", "digitalocean", "microsoft 365", "adobe", "figma", "notion",
		"linkedin", "playstation", "xbox", "nintendo", "steam",
	) || hasAnyToken(spaced, "nyt", "wsj", "aws") {
		return []string{"Subscriptions"}
	}

	// 7. Insurance
	if hasAnyPhrase(combined,
		"geico", "progressive", "state farm", "allstate", "usaa", "liberty mutual",
		"farmers ins", "nationwide", "travelers", "american family", "lemonade ins",
		"metlife", "prudential", "aetna", "cigna", "unitedhealth", "blue cross",
		"bluecross", "anthem", "humana", "aflac", "chubb", "erie ins",
		"auto-owners", "mercury ins", "insurance",
	) || hasAnyToken(spaced, "vsp") {
		return []string{"Insurance"}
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
		return []string{"Healthcare"}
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
		return []string{"Transportation"}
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
		return []string{"Dining Out"}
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
		return []string{"Utilities"}
	}

	// 11b. Home Maintenance (falls back to Housing when Home Maintenance does not exist)
	if hasAnyPhrase(combined,
		"home depot", "lowe's", "lowes", "ace hardware", "menards", "true value",
		"sherwin-williams", "plumber", "plumbing", "hvac", "roofing",
		"landscaping", "lawn care", "pest control", "orkin", "terminix", "handyman",
	) {
		return ExpandCategoryCandidates("Home Maintenance")
	}

	// 12. Housing
	if hasAnyPhrase(combined,
		"apartments", "property management", "landlord", "homeowners assoc",
		"mortgage", "rocket mortgage", "quicken loans", "pennymac", "mr cooper",
		"freedom mortgage", "loancare", "shellpoint", "newrez", "guild mortgage",
		"caliber home", "ikea", "wayfair", "rentpayment",
		"bilt rewards", "appfolio", "buildium", "yardi",
	) || hasAnyToken(spaced, "rent", "hoa") {
		return []string{"Housing"}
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
		return []string{"Travel"}
	}

	// 14. Entertainment
	if hasAnyPhrase(combined,
		"regal cinema", "cinemark", "alamo drafthouse", "fandango", "ticketmaster",
		"stubhub", "seatgeek", "live nation", "eventbrite", "bowling", "arcade",
		"museum", "aquarium", "concert", "theater", "theatre", "cinema",
		"golf", "ski resort", "epic pass", "ikon pass", "mini golf",
		"dave & buster", "topgolf",
	) || hasAnyToken(spaced, "amc", "zoo", "axs") {
		return []string{"Entertainment"}
	}

	// 14b. Personal Care (falls back to Shopping when Personal Care does not exist)
	if hasAnyPhrase(combined,
		"sephora", "ulta", "barber", "hair salon", "supercuts", "great clips",
		"sport clips", "drybar", "nail salon", "day spa", "massage",
	) {
		return ExpandCategoryCandidates("Personal Care")
	}

	// 15. Shopping
	if hasAnyPhrase(combined,
		"amazon", "amzn", "target", "walmart", "best buy", "apple store",
		"ebay", "etsy", "nordstrom", "macy's", "macys", "kohl's", "kohls",
		"tj maxx", "tjmaxx", "marshalls", "ross stores", "homegoods", "old navy",
		"banana republic", "uniqlo", "zara", "h&m", "nike", "adidas", "lululemon",
		"dick's sporting", "bath & body", "bed bath",
		"crate & barrel", "williams-sonoma", "pottery barn", "container store",
		"staples", "office depot", "micro center", "b&h photo",
		"barnes & noble", "michaels", "joann", "hobby lobby",
		"dollar tree", "dollar general", "five below",
	) || hasAnyToken(spaced, "gap", "rei") {
		return []string{"Shopping"}
	}

	return nil
}

func trigrams(s string) map[string]struct{} {
	out := make(map[string]struct{})
	if len(s) < 3 {
		return out
	}
	for i := 0; i <= len(s)-3; i++ {
		out[s[i:i+3]] = struct{}{}
	}
	return out
}

func trigramDice(a, b map[string]struct{}) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	if len(a) > len(b) {
		a, b = b, a
	}
	for g := range a {
		if _, ok := b[g]; ok {
			inter++
		}
	}
	return float64(2*inter) / float64(len(a)+len(b))
}

func fuzzyMatchHistory(key string, learned map[string]string) (string, bool) {
	if len(key) < 5 || len(learned) == 0 {
		return "", false
	}
	qGrams := trigrams(key)
	var bestCat, bestKey string
	bestScore := 0.72 // inclusive threshold
	for cand, cid := range learned {
		if len(cand) < 5 || cid == "" {
			continue
		}
		score := trigramDice(qGrams, trigrams(cand))
		if score < 0.72 {
			continue
		}
		if score > bestScore || (score == bestScore && (bestKey == "" || cand < bestKey)) {
			bestScore = score
			bestKey = cand
			bestCat = cid
		}
	}
	if bestCat == "" {
		return "", false
	}
	return bestCat, true
}

func firstMatchingCategory(candidates []string, catIDByName map[string]string) (*string, string) {
	for _, h := range candidates {
		if cid, ok := catIDByName[strings.ToLower(strings.TrimSpace(h))]; ok && cid != "" {
			c := cid
			return &c, h
		}
	}
	return nil, ""
}

// ResolveCategory chooses a category ID using precedence:
//  1. Learned merchant history (exact normalized key, then fuzzy 3-gram Dice >= 0.72)
//  2. Provider category hint (e.g. Plaid) with alias/fallback candidate expansion
//  3. Built-in merchant heuristic with alias/fallback candidate expansion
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
		for _, candidate := range []string{merchant, description} {
			key := NormalizeMerchant(candidate, "")
			if key == "" {
				continue
			}
			if cid, ok := fuzzyMatchHistory(key, learnedByMerchant); ok {
				c := cid
				return &c, "history", ""
			}
		}
	}

	if amountCents > 0 {
		combined := strings.ToLower(strings.TrimSpace(merchant + " " + description))
		lowerHint := strings.ToLower(strings.TrimSpace(providerHint))
		if isCashBackOrRewards(combined) && (lowerHint == "" || lowerHint == "dividends & interest" || lowerHint == "other income") {
			if cid, matched := firstMatchingCategory(ExpandCategoryCandidates("Cash Back & Rewards"), catIDByName); cid != nil {
				return cid, "heuristic", matched
			}
		}
	}

	if h := strings.TrimSpace(providerHint); h != "" {
		if cid, matched := firstMatchingCategory(ExpandCategoryCandidates(h), catIDByName); cid != nil {
			return cid, "provider", matched
		}
	}

	if cands := InferCategoryCandidates(merchant, description, amountCents); len(cands) > 0 {
		if cid, matched := firstMatchingCategory(cands, catIDByName); cid != nil {
			return cid, "heuristic", matched
		}
	}

	return nil, "", ""
}
