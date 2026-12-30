package csvimport

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"cashcache/internal/domain"
)

// Mapping describes which zero-based CSV columns map to transaction fields.
type Mapping struct {
	DateCol        int
	DescriptionCol int
	AmountCol      int // -1 when using DebitCol/CreditCol
	DebitCol       int // -1 when unused
	CreditCol      int // -1 when unused
	MerchantCol    int // -1 when unused
	InvertSign     bool
	HasHeader      bool
	Currency       string
}

var dateLayouts = []string{
	"2006-01-02",
	"01/02/2006",
	"1/2/2006",
	"2006/01/02",
	"01-02-2006",
	"1-2-2006",
	"Jan 2, 2006",
	"Jan 02, 2006",
	"02 Jan 2006",
}

const (
	maxCSVBytes = 10 << 20 // 10 MiB
	maxCSVRows  = 25000
)

// Parse parses a CSV stream into normalized transactions with deterministic idempotent ExternalIDs.
func Parse(r io.Reader, accountID string, m Mapping) ([]domain.Transaction, int, int, error) {
	if m.DateCol < 0 || m.DescriptionCol < 0 {
		return nil, 0, 0, errors.New("date_col and description_col are required")
	}
	if m.AmountCol < 0 && m.DebitCol < 0 && m.CreditCol < 0 {
		return nil, 0, 0, errors.New("amount_col or debit_col/credit_col must be specified")
	}
	currency := m.Currency
	if currency == "" {
		currency = "USD"
	}

	rawBytes, err := io.ReadAll(io.LimitReader(r, maxCSVBytes+1))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("read CSV: %w", err)
	}
	if len(rawBytes) > maxCSVBytes {
		return nil, 0, 0, errors.New("CSV file exceeds 10 MB limit")
	}
	reader := csv.NewReader(strings.NewReader(string(rawBytes)))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	if m.HasHeader {
		if _, err := reader.Read(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, 0, 0, nil
			}
			return nil, 0, 0, fmt.Errorf("read header: %w", err)
		}
	}

	txns := make([]domain.Transaction, 0)
	occurrences := make(map[string]int)
	totalRows := 0
	errorRows := 0

	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			errorRows++
			continue
		}
		totalRows++
		if totalRows > maxCSVRows {
			return nil, 0, 0, fmt.Errorf("CSV file exceeds maximum of %d rows", maxCSVRows)
		}

		dateStr, err := parseDate(getField(rec, m.DateCol))
		if err != nil {
			errorRows++
			continue
		}
		desc := strings.TrimSpace(getField(rec, m.DescriptionCol))
		if desc == "" {
			errorRows++
			continue
		}

		var amountCents int64
		if m.AmountCol >= 0 {
			amountCents, err = parseMoneyCents(getField(rec, m.AmountCol))
			if err != nil {
				errorRows++
				continue
			}
			if m.InvertSign {
				amountCents = -amountCents
			}
		} else {
			debitRaw := strings.TrimSpace(getField(rec, m.DebitCol))
			creditRaw := strings.TrimSpace(getField(rec, m.CreditCol))
			if debitRaw == "" && creditRaw == "" {
				errorRows++
				continue
			}
			var debitCents, creditCents int64
			if debitRaw != "" {
				debitCents, err = parseMoneyCents(debitRaw)
				if err != nil {
					errorRows++
					continue
				}
			}
			if creditRaw != "" {
				creditCents, err = parseMoneyCents(creditRaw)
				if err != nil {
					errorRows++
					continue
				}
			}
			// Outflows are negative, inflows are positive.
			amountCents = absInt64(creditCents) - absInt64(debitCents)
			if m.InvertSign {
				amountCents = -amountCents
			}
		}

		merchant := strings.TrimSpace(getField(rec, m.MerchantCol))
		var merchantPtr *string
		displayName := desc
		if merchant != "" {
			merchantPtr = &merchant
			displayName = merchant
		}

		baseKey := fmt.Sprintf("%s|%s|%d|%s", accountID, dateStr, amountCents, desc)
		occIdx := occurrences[baseKey]
		occurrences[baseKey] = occIdx + 1
		extID := computeExternalID(baseKey, occIdx)

		txnType := "expense"
		if amountCents > 0 {
			txnType = "income"
		}

		txns = append(txns, domain.Transaction{
			ID:                  domain.NewID(),
			AccountID:           accountID,
			ExternalID:          &extID,
			Date:                dateStr,
			AmountCents:         amountCents,
			Currency:            currency,
			MerchantName:        merchantPtr,
			OriginalDescription: desc,
			DisplayName:         displayName,
			Status:              "posted",
			Type:                txnType,
			IsManual:            true,
		})
	}

	return txns, totalRows, errorRows, nil
}

func computeExternalID(baseKey string, occurrenceIdx int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", baseKey, occurrenceIdx)))
	return "csv:" + hex.EncodeToString(h[:16])
}

func getField(rec []string, idx int) string {
	if idx < 0 || idx >= len(rec) {
		return ""
	}
	return rec[idx]
}

func parseDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("empty date")
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("unrecognized date format %q", raw)
}

func parseMoneyCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("empty amount")
	}

	negative := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if strings.HasSuffix(s, "-") {
		negative = true
		s = strings.TrimSpace(s[:len(s)-1])
	}
	s = strings.ReplaceAll(s, "$", "")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	if strings.HasPrefix(s, "-") {
		negative = !negative
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("invalid money value %q", raw)
	}

	// Parse exact decimal cents without float drift.
	parts := strings.SplitN(s, ".", 2)
	dollars, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid dollars %q: %w", raw, err)
	}
	var cents int64
	if len(parts) == 2 {
		frac := parts[1]
		switch len(frac) {
		case 0:
			cents = 0
		case 1:
			d, err := strconv.ParseInt(frac, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid cents %q: %w", raw, err)
			}
			cents = d * 10
		default:
			two, err := strconv.ParseInt(frac[:2], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid cents %q: %w", raw, err)
			}
			cents = two
			if len(frac) >= 3 && frac[2] >= '5' && frac[2] <= '9' {
				cents++
			}
		}
	}

	total := dollars*100 + cents
	if negative {
		total = -total
	}
	return total, nil
}

func absInt64(v int64) int64 {
	if v == math.MinInt64 {
		return v
	}
	if v < 0 {
		return -v
	}
	return v
}
