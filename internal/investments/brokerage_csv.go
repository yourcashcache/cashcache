package investments

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// ParsedTrade represents a normalized brokerage trade imported from Fidelity, Vanguard, Schwab, or IBKR CSV.
type ParsedTrade struct {
	Date           string `json:"date"`   // YYYY-MM-DD
	Action         string `json:"action"` // buy | sell | dividend
	Ticker         string `json:"ticker"`
	Description    string `json:"description"`
	QuantityMicros int64  `json:"quantity_micros"`
	PriceMicros    int64  `json:"price_micros"`
	AmountCents    int64  `json:"amount_cents"`
	FeesCents      int64  `json:"fees_cents"`
}

// ParseBrokerageCSV auto-detects Fidelity, Vanguard, Schwab, or IBKR CSV layouts and returns normalized trades.
func ParseBrokerageCSV(r io.Reader) ([]ParsedTrade, string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	var header []string
	var headerMap map[string]int
	broker := "generic"

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil, broker, fmt.Errorf("no valid header row found in CSV")
		}
		if err != nil {
			continue
		}
		hm := indexHeader(rec)
		if hasAny(hm, "run date", "settlement date") && hasAny(hm, "symbol", "ticker") && hasAny(hm, "action", "transaction type") {
			header = rec
			headerMap = hm
			broker = "fidelity"
			break
		}
		if hasAny(hm, "trade date", "date") && hasAny(hm, "symbol", "ticker") && hasAny(hm, "action", "transaction type", "buy/sell") {
			header = rec
			headerMap = hm
			if hasAny(hm, "trade price", "t. price", "comm/fee") {
				broker = "ibkr"
			} else if hasAny(hm, "share price") {
				broker = "vanguard"
			} else {
				broker = "schwab"
			}
			break
		}
	}
	_ = header

	trades := make([]ParsedTrade, 0)
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < 3 {
			continue
		}
		rawDate := firstCol(rec, headerMap, "trade date", "run date", "date", "settlement date")
		dateISO, ok := parseFlexDate(rawDate)
		if !ok {
			continue
		}
		ticker := strings.ToUpper(strings.TrimSpace(firstCol(rec, headerMap, "symbol", "ticker")))
		actionRaw := strings.ToLower(strings.TrimSpace(firstCol(rec, headerMap, "action", "transaction type", "buy/sell")))
		desc := strings.TrimSpace(firstCol(rec, headerMap, "description", "investment name", "security description"))

		action := classifyTradeAction(actionRaw, desc)
		if action == "" || (ticker == "" && action != "dividend") {
			continue
		}

		qty := parseFlexFloat(firstCol(rec, headerMap, "quantity", "shares"))
		price := parseFlexFloat(firstCol(rec, headerMap, "price", "price ($)", "share price", "trade price", "t. price"))
		amt := parseFlexFloat(firstCol(rec, headerMap, "amount", "amount ($)", "net amount", "proceeds"))
		fee := math.Abs(parseFlexFloat(firstCol(rec, headerMap, "commission", "fees", "fees ($)", "comm/fee")))

		if amt == 0 && qty != 0 && price != 0 {
			amt = qty * price
		}
		if action == "buy" && qty < 0 {
			qty = -qty
		}
		if action == "sell" && qty < 0 {
			qty = -qty
		}

		trades = append(trades, ParsedTrade{
			Date:           dateISO,
			Action:         action,
			Ticker:         ticker,
			Description:    desc,
			QuantityMicros: int64(math.Round(qty * 1e6)),
			PriceMicros:    int64(math.Round(math.Abs(price) * 1e6)),
			AmountCents:    int64(math.Round(amt * 100.0)),
			FeesCents:      int64(math.Round(fee * 100.0)),
		})
	}
	return trades, broker, nil
}

func indexHeader(rec []string) map[string]int {
	m := make(map[string]int, len(rec))
	for i, col := range rec {
		clean := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(col, "\ufeff")))
		if clean != "" {
			m[clean] = i
		}
	}
	return m
}

func hasAny(m map[string]int, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

func firstCol(rec []string, m map[string]int, keys ...string) string {
	for _, k := range keys {
		if idx, ok := m[k]; ok && idx < len(rec) {
			return rec[idx]
		}
	}
	return ""
}

func classifyTradeAction(actionRaw, desc string) string {
	s := actionRaw + " " + strings.ToLower(desc)
	switch {
	case strings.Contains(s, "dividend") || strings.Contains(s, "reinvestment") && !strings.Contains(s, "buy"):
		return "dividend"
	case strings.Contains(s, "bought") || strings.Contains(s, "buy") || strings.Contains(s, "purchase") || strings.Contains(s, "reinvest"):
		return "buy"
	case strings.Contains(s, "sold") || strings.Contains(s, "sell") || strings.Contains(s, "redemption"):
		return "sell"
	default:
		return ""
	}
}

func parseFlexDate(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	for _, layout := range []string{"01/02/2006", "1/2/2006", "01-02-2006", "2006/01/02", "2006-01-02, 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func parseFlexFloat(raw string) float64 {
	s := strings.TrimSpace(raw)
	if s == "" || s == "--" {
		return 0
	}
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		neg = true
		s = s[1 : len(s)-1]
	}
	s = strings.NewReplacer("$", "", ",", "", " ", "").Replace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	if neg {
		v = -v
	}
	return v
}
