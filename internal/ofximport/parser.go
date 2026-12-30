package ofximport

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"cashcache/internal/domain"
	"cashcache/internal/providers"
)

const (
	maxOFXBytes = 10 << 20 // 10 MiB
	maxOFXTxns  = 25000
)

// Statement holds the parsed summary and normalized transactions from an OFX/QFX file.
type Statement struct {
	Currency           string
	AccountNumber      string
	AccountType        string
	IsCreditCard       bool
	LedgerBalanceCents *int64
	LedgerBalanceDate  string
	Transactions       []domain.Transaction
	TotalRows          int
	ErrorRows          int
}

type rawTxn struct {
	trnType  string
	dtPosted string
	trnAmt   string
	fitID    string
	name     string
	memo     string
	checkNum string
}

// Parse parses an OFX 1.x (SGML) or OFX 2.x (XML) bank or credit-card statement stream.
func Parse(r io.Reader, accountID, fallbackCurrency string) (*Statement, error) {
	rawBytes, err := io.ReadAll(io.LimitReader(r, maxOFXBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read OFX file: %w", err)
	}
	if len(rawBytes) > maxOFXBytes {
		return nil, errors.New("OFX file exceeds 10 MB limit")
	}

	content := string(rawBytes)
	upper := strings.ToUpper(content)
	start := strings.Index(upper, "<OFX>")
	if start < 0 {
		return nil, errors.New("invalid OFX/QFX file: missing <OFX> root tag")
	}
	body := content[start:]

	curr := strings.ToUpper(strings.TrimSpace(fallbackCurrency))
	if curr == "" {
		curr = "USD"
	}
	stmt := &Statement{
		Currency:     curr,
		Transactions: make([]domain.Transaction, 0),
	}

	inCCStmt := false
	inAcctFrom := false
	inLedgerBal := false
	inTxn := false
	var curTxn rawTxn
	occurrences := make(map[string]int)

	flushTxn := func() {
		if stmt.TotalRows >= maxOFXTxns {
			stmt.ErrorRows++
			return
		}
		stmt.TotalRows++
		dateStr, dErr := parseOFXDate(curTxn.dtPosted)
		if dErr != nil {
			stmt.ErrorRows++
			return
		}
		amtCents, aErr := providers.ParseDecimalToCents(curTxn.trnAmt)
		if aErr != nil {
			stmt.ErrorRows++
			return
		}

		name := strings.TrimSpace(curTxn.name)
		memo := strings.TrimSpace(curTxn.memo)
		displayName := name
		if displayName == "" {
			displayName = memo
		}
		if displayName == "" {
			if curTxn.checkNum != "" {
				displayName = "Check #" + strings.TrimSpace(curTxn.checkNum)
			} else if curTxn.trnType != "" {
				displayName = strings.ToUpper(strings.TrimSpace(curTxn.trnType))
			} else {
				stmt.ErrorRows++
				return
			}
		}

		origDesc := displayName
		var notesPtr *string
		if name != "" && memo != "" && !strings.EqualFold(name, memo) {
			origDesc = name + " — " + memo
			m := memo
			notesPtr = &m
		} else if name == "" && memo != "" {
			origDesc = memo
		}

		fitID := strings.TrimSpace(curTxn.fitID)
		var extID string
		if fitID != "" {
			extID = "ofx:" + fitID
		} else {
			baseKey := fmt.Sprintf("%s|%s|%d|%s", accountID, dateStr, amtCents, origDesc)
			idx := occurrences[baseKey]
			occurrences[baseKey] = idx + 1
			h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", baseKey, idx)))
			extID = "ofx-hash:" + hex.EncodeToString(h[:16])
		}

		txnType := classifyOFXType(curTxn.trnType, amtCents)

		var merchPtr *string
		if name != "" {
			m := name
			merchPtr = &m
		}

		stmt.Transactions = append(stmt.Transactions, domain.Transaction{
			ID:                  domain.NewID(),
			AccountID:           accountID,
			ExternalID:          &extID,
			Date:                dateStr,
			AmountCents:         amtCents,
			Currency:            stmt.Currency,
			MerchantName:        merchPtr,
			OriginalDescription: origDesc,
			DisplayName:         displayName,
			Status:              "posted",
			Type:                txnType,
			Notes:               notesPtr,
			IsManual:            true,
		})
	}

	// Tokenize <TAG> / </TAG> and leaf text (handles both OFX 1.x unclosed SGML and OFX 2.x XML).
	i := 0
	for i < len(body) {
		lt := strings.IndexByte(body[i:], '<')
		if lt < 0 {
			break
		}
		tagStart := i + lt + 1
		gt := strings.IndexByte(body[tagStart:], '>')
		if gt < 0 {
			break
		}
		rawTag := strings.TrimSpace(body[tagStart : tagStart+gt])
		i = tagStart + gt + 1

		if rawTag == "" || strings.HasPrefix(rawTag, "?") || strings.HasPrefix(rawTag, "!") {
			continue
		}

		isClose := strings.HasPrefix(rawTag, "/")
		if isClose {
			tag := strings.ToUpper(strings.TrimSpace(rawTag[1:]))
			switch tag {
			case "STMTTRN":
				if inTxn {
					flushTxn()
					curTxn = rawTxn{}
					inTxn = false
				}
			case "LEDGERBAL":
				inLedgerBal = false
			case "BANKACCTFROM", "CCACCTFROM":
				inAcctFrom = false
			case "CCSTMTRS":
				inCCStmt = false
			}
			continue
		}

		// Handle self-closing XML tags like <NAME/>
		if strings.HasSuffix(rawTag, "/") {
			continue
		}

		tag := strings.ToUpper(rawTag)
		// If another unclosed <STMTTRN> begins without explicit </STMTTRN>, flush the previous one.
		switch tag {
		case "STMTTRN":
			if inTxn {
				flushTxn()
			}
			curTxn = rawTxn{}
			inTxn = true
			continue
		case "LEDGERBAL":
			if inTxn {
				flushTxn()
				curTxn = rawTxn{}
				inTxn = false
			}
			inLedgerBal = true
			continue
		case "BANKACCTFROM":
			inAcctFrom = true
			continue
		case "CCACCTFROM":
			inAcctFrom = true
			inCCStmt = true
			continue
		case "CCSTMTRS":
			inCCStmt = true
			stmt.IsCreditCard = true
			continue
		}

		// Read leaf value up to the next '<'
		nextLT := strings.IndexByte(body[i:], '<')
		var val string
		if nextLT < 0 {
			val = body[i:]
			i = len(body)
		} else {
			val = body[i : i+nextLT]
			i += nextLT
		}
		val = strings.TrimSpace(html.UnescapeString(val))
		if val == "" {
			continue
		}

		if inTxn {
			switch tag {
			case "TRNTYPE":
				curTxn.trnType = val
			case "DTPOSTED":
				curTxn.dtPosted = val
			case "TRNAMT":
				curTxn.trnAmt = val
			case "FITID":
				curTxn.fitID = val
			case "NAME":
				curTxn.name = val
			case "MEMO":
				curTxn.memo = val
			case "CHECKNUM":
				curTxn.checkNum = val
			}
		} else if inLedgerBal {
			switch tag {
			case "BALAMT":
				if cents, err := providers.ParseDecimalToCents(val); err == nil {
					c := cents
					stmt.LedgerBalanceCents = &c
				}
			case "DTASOF":
				if d, err := parseOFXDate(val); err == nil {
					stmt.LedgerBalanceDate = d
				}
			}
		} else if inAcctFrom {
			switch tag {
			case "ACCTID":
				stmt.AccountNumber = val
			case "ACCTTYPE":
				stmt.AccountType = strings.ToUpper(val)
			}
		} else {
			switch tag {
			case "CURDEF":
				if len(val) == 3 {
					stmt.Currency = strings.ToUpper(val)
				}
			}
		}
	}

	if inTxn {
		flushTxn()
	}
	if inCCStmt {
		stmt.IsCreditCard = true
	}

	return stmt, nil
}

func parseOFXDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) < 8 {
		return "", fmt.Errorf("invalid OFX date %q", raw)
	}
	prefix := s[:8]
	t, err := time.Parse("20060102", prefix)
	if err != nil {
		return "", fmt.Errorf("parse OFX date %q: %w", raw, err)
	}
	return t.Format("2006-01-02"), nil
}

func classifyOFXType(trnType string, amtCents int64) string {
	switch strings.ToUpper(strings.TrimSpace(trnType)) {
	case "XFER":
		return "transfer"
	case "INT", "DIV", "DEP", "DIRECTDEP", "CREDIT":
		return "income"
	}
	if amtCents > 0 {
		return "income"
	}
	return "expense"
}
