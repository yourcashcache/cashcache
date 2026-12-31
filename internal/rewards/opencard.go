package rewards

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"cashcache/internal/netguard"
)

// OpenCardDBURL is the jsDelivr CDN export URL for the community-maintained OpenCard DB catalog.
const OpenCardDBURL = "https://cdn.jsdelivr.net/gh/thedavidweng/opencard-db@main/exports/cards-all.json"

// CatalogAutoSyncConfig controls optional scheduled refreshes of the card rewards catalog.
type CatalogAutoSyncConfig struct {
	Enabled      bool   `json:"enabled"`
	URL          string `json:"url"`
	IntervalDays int    `json:"interval_days"`
	LastSyncAt   string `json:"last_sync_at,omitempty"`
	LastError    string `json:"last_error,omitempty"`
}

// FetchCatalogFromURL fetches and validates a CashCache or OpenCard DB JSON catalog over HTTPS
// using SSRF-safe dialing and an 8 MB response cap.
func FetchCatalogFromURL(ctx context.Context, rawURL string) (CatalogFile, error) {
	parsed, err := netguard.ValidateHTTPSURL(strings.TrimSpace(rawURL), false)
	if err != nil {
		return CatalogFile{}, err
	}
	client := &http.Client{
		Transport: netguard.NewSafeTransport(6 * time.Second),
		Timeout:   15 * time.Second,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return CatalogFile{}, errors.New("invalid catalog URL")
	}
	resp, err := client.Do(req)
	if err != nil {
		return CatalogFile{}, fmt.Errorf("failed to fetch catalog URL: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CatalogFile{}, fmt.Errorf("catalog URL returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return CatalogFile{}, errors.New("failed reading catalog response")
	}
	cat, err := ParseCatalogPayload(body)
	if err != nil {
		return CatalogFile{}, err
	}
	cat.Source = "url"
	cat.SourceURL = parsed.String()
	cat.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if cat.Version == "" {
		cat.Version = time.Now().UTC().Format("2006.01.02")
	}
	return cat, nil
}

type openCardFee struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

type openCardRate struct {
	PointsPerDollar float64 `json:"points_per_dollar"`
	Percent         float64 `json:"percent"`
	CashbackPercent float64 `json:"cashback_percent"`
	Rate            float64 `json:"rate"`
}

func (r openCardRate) value() float64 {
	if r.PointsPerDollar > 0 {
		return r.PointsPerDollar
	}
	if r.Percent > 0 {
		return r.Percent
	}
	if r.CashbackPercent > 0 {
		return r.CashbackPercent
	}
	if r.Rate > 0 {
		return r.Rate
	}
	return 0
}

type openCardCategory struct {
	Label           string  `json:"label"`
	Category        string  `json:"category"`
	PointsPerDollar float64 `json:"points_per_dollar"`
	Percent         float64 `json:"percent"`
	CashbackPercent float64 `json:"cashback_percent"`
	Rate            float64 `json:"rate"`
	CapCents        int64   `json:"cap_cents"`
	CapDollars      float64 `json:"cap_dollars"`
	CapPeriod       string  `json:"cap_period"`
}

func (c openCardCategory) rateValue() float64 {
	if c.PointsPerDollar > 0 {
		return c.PointsPerDollar
	}
	if c.Percent > 0 {
		return c.Percent
	}
	if c.CashbackPercent > 0 {
		return c.CashbackPercent
	}
	if c.Rate > 0 {
		return c.Rate
	}
	return 0
}

type openCardRewards struct {
	CurrencyLabel string             `json:"currency_label"`
	BaseRate      openCardRate       `json:"base_rate"`
	Categories    []openCardCategory `json:"categories"`
}

type openCardEntry struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Country   string          `json:"country"`
	Issuer    string          `json:"issuer"`
	Type      string          `json:"type"`
	Status    string          `json:"status"`
	AnnualFee openCardFee     `json:"annual_fee"`
	Rewards   openCardRewards `json:"rewards"`
}

var supermarketExclusions = []string{"walmart", "target", "costco", "sam's club", "bj's"}

func stripTrademarks(s string) string {
	r := strings.NewReplacer("®", "", "™", "", "℠", "")
	return strings.Join(strings.Fields(r.Replace(strings.TrimSpace(s))), " ")
}

func slugifyCard(s string) string {
	s = strings.ToLower(stripTrademarks(s))
	var b strings.Builder
	prevDash := false
	for _, ch := range s {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteRune(ch)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func inferCurrencyAndPointValue(currencyLabel string) (string, float64) {
	l := strings.ToLower(strings.TrimSpace(currencyLabel))
	switch {
	case strings.Contains(l, "membership reward"):
		return "points", 1.5
	case strings.Contains(l, "bilt"):
		return "points", 1.5
	case strings.Contains(l, "ultimate reward"):
		return "points", 1.25
	case strings.Contains(l, "thankyou"):
		return "points", 1.25
	case strings.Contains(l, "mile"):
		if strings.Contains(l, "capital one") || strings.Contains(l, "venture") {
			return "miles", 1.25
		}
		return "miles", 1.0
	case strings.Contains(l, "point"):
		return "points", 1.0
	default:
		return "cashback", 1.0
	}
}

func mapOpenCardCategoryRule(cat openCardCategory, baseRate float64) (RewardRule, bool) {
	rate := cat.rateValue()
	if rate <= baseRate || rate > 50 {
		return RewardRule{}, false
	}
	label := strings.TrimSpace(cat.Label)
	if label == "" {
		label = strings.TrimSpace(cat.Category)
	}
	lower := strings.ToLower(label)
	if lower == "" {
		return RewardRule{}, false
	}

	rule := RewardRule{
		Rate: rate,
		Note: label,
	}
	if cat.CapCents > 0 {
		rule.CapCents = cat.CapCents
	} else if cat.CapDollars > 0 {
		rule.CapCents = int64(math.Round(cat.CapDollars * 100))
	}
	switch strings.ToLower(strings.TrimSpace(cat.CapPeriod)) {
	case "monthly", "quarterly", "annual":
		rule.CapPeriod = strings.ToLower(strings.TrimSpace(cat.CapPeriod))
	}

	switch {
	case strings.Contains(lower, "amazon") && strings.Contains(lower, "whole foods"):
		rule.MerchantContains = []string{"amazon", "whole foods", "wholefds", "amzn"}
	case strings.Contains(lower, "amazon"):
		rule.MerchantContains = []string{"amazon", "amzn"}
	case strings.Contains(lower, "whole foods"):
		rule.MerchantContains = []string{"whole foods", "wholefds"}
	case strings.Contains(lower, "costco"):
		rule.MerchantContains = []string{"costco"}
	case strings.Contains(lower, "target"):
		rule.MerchantContains = []string{"target"}
	case strings.Contains(lower, "grocer") || strings.Contains(lower, "supermarket"):
		rule.Category = "Groceries"
		if !strings.Contains(lower, "walmart") && !strings.Contains(lower, "target") && !strings.Contains(lower, "costco") && !strings.Contains(lower, "wholesale") {
			rule.ExcludeMerchants = append([]string(nil), supermarketExclusions...)
		}
	case strings.Contains(lower, "dining") || strings.Contains(lower, "restaurant") || strings.Contains(lower, "food") || strings.Contains(lower, "delivery"):
		rule.Category = "Dining Out"
	case strings.Contains(lower, "travel") || strings.Contains(lower, "flight") || strings.Contains(lower, "airline") || strings.Contains(lower, "hotel") || strings.Contains(lower, "airfare"):
		rule.Category = "Travel"
	case strings.Contains(lower, "gas") || strings.Contains(lower, "fuel") || strings.Contains(lower, "ev ") || strings.Contains(lower, "transit") || strings.Contains(lower, "rideshare") || strings.Contains(lower, "commut"):
		rule.Category = "Transportation"
	case strings.Contains(lower, "stream") || strings.Contains(lower, "subscription") || strings.Contains(lower, "phone"):
		rule.Category = "Subscriptions"
	case strings.Contains(lower, "drugstore") || strings.Contains(lower, "pharmac") || strings.Contains(lower, "health"):
		rule.Category = "Healthcare"
	case strings.Contains(lower, "utilit") || strings.Contains(lower, "internet") || strings.Contains(lower, "cable"):
		rule.Category = "Utilities"
	case strings.Contains(lower, "entertain") || strings.Contains(lower, "movie") || strings.Contains(lower, "concert"):
		rule.Category = "Entertainment"
	case strings.Contains(lower, "rent") || strings.Contains(lower, "housing"):
		rule.Category = "Housing"
	case strings.Contains(lower, "online retail") || strings.Contains(lower, "shopping") || strings.Contains(lower, "department"):
		rule.Category = "Shopping"
	default:
		return RewardRule{}, false
	}

	return rule, true
}

func isOpenCardPayload(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] == '[' {
		return true
	}
	var probe struct {
		Cards []json.RawMessage `json:"cards"`
		Data  []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return false
	}
	if len(probe.Data) > 0 && len(probe.Cards) == 0 {
		return true
	}
	if len(probe.Cards) > 0 {
		var cardProbe struct {
			Rewards json.RawMessage `json:"rewards"`
		}
		if err := json.Unmarshal(probe.Cards[0], &cardProbe); err == nil && len(cardProbe.Rewards) > 0 {
			return true
		}
	}
	return false
}

// ParseCatalogPayload parses either CashCache's native CatalogFile JSON or an
// OpenCard DB export (cards-all.json array or wrapped object). OpenCard DB cards
// are filtered to active US credit cards and merged onto the curated built-in
// catalog so existing caps, merchant rules, and aliases are preserved.
func ParseCatalogPayload(raw []byte) (CatalogFile, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return CatalogFile{}, errors.New("catalog payload is empty")
	}

	if !isOpenCardPayload(trimmed) {
		var native CatalogFile
		if err := json.Unmarshal(trimmed, &native); err != nil {
			return CatalogFile{}, fmt.Errorf("invalid catalog JSON: %w", err)
		}
		if err := ValidateCatalog(&native); err != nil {
			return CatalogFile{}, err
		}
		return native, nil
	}

	var entries []openCardEntry
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return CatalogFile{}, fmt.Errorf("invalid OpenCard DB array JSON: %w", err)
		}
	} else {
		var wrapped struct {
			Cards []openCardEntry `json:"cards"`
			Data  []openCardEntry `json:"data"`
		}
		if err := json.Unmarshal(trimmed, &wrapped); err != nil {
			return CatalogFile{}, fmt.Errorf("invalid OpenCard DB object JSON: %w", err)
		}
		if len(wrapped.Cards) > 0 {
			entries = wrapped.Cards
		} else {
			entries = wrapped.Data
		}
	}

	merged := BuiltinCatalog()
	seenIDs := make(map[string]bool, len(merged.Cards))
	seenNames := make(map[string]bool, len(merged.Cards))
	for _, c := range merged.Cards {
		seenIDs[strings.ToLower(c.ID)] = true
		seenIDs[strings.TrimPrefix(strings.ToLower(c.ID), "us-")] = true
		seenNames[normCardText(c.Issuer+" "+c.Name)] = true
		seenNames[normCardText(c.Name)] = true
		for _, a := range c.Aliases {
			seenNames[normCardText(a)] = true
		}
	}

	added := 0
	for _, e := range entries {
		if len(merged.Cards) >= 1000 {
			break
		}
		country := strings.ToLower(strings.TrimSpace(e.Country))
		if country != "" && country != "us" {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(e.Type))
		if typ != "" && typ != "credit" {
			continue
		}
		status := strings.ToLower(strings.TrimSpace(e.Status))
		if status != "" && status != "active" {
			continue
		}
		cleanName := stripTrademarks(e.Name)
		cleanIssuer := stripTrademarks(e.Issuer)
		if cleanName == "" {
			continue
		}
		id := strings.TrimSpace(e.ID)
		if id == "" {
			id = slugifyCard(cleanIssuer + " " + cleanName)
		}
		if id == "" {
			continue
		}
		lowerID := strings.ToLower(id)
		strippedID := strings.TrimPrefix(lowerID, "us-")
		nameKey := normCardText(cleanIssuer + " " + cleanName)
		shortKey := normCardText(cleanName)
		if seenIDs[lowerID] || seenIDs[strippedID] || seenNames[nameKey] || (shortKey != "" && seenNames[shortKey]) {
			continue
		}

		currency, ptVal := inferCurrencyAndPointValue(e.Rewards.CurrencyLabel)
		baseRate := e.Rewards.BaseRate.value()
		if baseRate <= 0 {
			baseRate = 1
		}
		if baseRate > 50 {
			baseRate = 50
		}
		feeCents := int64(0)
		feeCur := strings.ToUpper(strings.TrimSpace(e.AnnualFee.Currency))
		if e.AnnualFee.Amount > 0 && (feeCur == "" || feeCur == "USD") {
			feeCents = int64(math.Round(e.AnnualFee.Amount * 100))
		}

		rules := make([]RewardRule, 0, len(e.Rewards.Categories))
		for _, rc := range e.Rewards.Categories {
			if rule, ok := mapOpenCardCategoryRule(rc, baseRate); ok {
				rules = append(rules, rule)
			}
		}

		merged.Cards = append(merged.Cards, CatalogCard{
			ID:                     id,
			Issuer:                 cleanIssuer,
			Name:                   cleanName,
			Currency:               currency,
			DefaultPointValueCents: ptVal,
			AnnualFeeCents:         feeCents,
			BaseRate:               baseRate,
			Rules:                  rules,
		})
		seenIDs[lowerID] = true
		seenIDs[strippedID] = true
		seenNames[nameKey] = true
		added++
	}

	if added == 0 && len(entries) > 0 {
		// All entries were either duplicates or filtered out — still valid (returns built-in catalog).
		merged.Version = "opencard-db"
		return merged, nil
	}
	merged.Version = "opencard-db"
	if err := ValidateCatalog(&merged); err != nil {
		return CatalogFile{}, err
	}
	return merged, nil
}
