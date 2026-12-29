package ofximport

import (
	"strings"
	"testing"
)

func TestParseAllySGMLBankStatement(t *testing.T) {
	sample := `OFXHEADER:100
DATA:OFXSGML
VERSION:102
SECURITY:NONE
ENCODING:USASCII
CHARSET:1252
COMPRESSION:NONE
OLDFILEUID:NONE
NEWFILEUID:NONE

<OFX>
<SIGNONMSGSRSV1>
<SONRS>
<STATUS><CODE>0<SEVERITY>INFO</STATUS>
<DTSERVER>20261227120000[-5:EST]
<LANGUAGE>ENG
</SONRS>
</SIGNONMSGSRSV1>
<BANKMSGSRSV1>
<STMTTRNRS>
<TRNUID>1001
<STMTRS>
<CURDEF>USD
<BANKACCTFROM>
<BANKID>124003116
<ACCTID>1234567890
<ACCTTYPE>CHECKING
</BANKACCTFROM>
<BANKTRANLIST>
<DTSTART>20261201000000[-5:EST]
<DTEND>20261227000000[-5:EST]
<STMTTRN>
<TRNTYPE>DEBIT
<DTPOSTED>20261215120000[-5:EST]
<TRNAMT>-64.52
<FITID>ALLY-001
<NAME>TRADER JOE&apos;S &amp; CO
<MEMO>Weekly groceries
</STMTTRN>
<STMTTRN>
<TRNTYPE>INT
<DTPOSTED>20261220000000.000[-5:EST]
<TRNAMT>18.75
<FITID>ALLY-002
<NAME>Interest Paid
</STMTTRN>
<STMTTRN>
<TRNTYPE>XFER
<DTPOSTED>20261222
<TRNAMT>-500.00
<FITID>ALLY-003
<NAME>Transfer to Savings
</STMTTRN>
</BANKTRANLIST>
<LEDGERBAL>
<BALAMT>4321.09
<DTASOF>20261227120000[-5:EST]
</LEDGERBAL>
</STMTRS>
</STMTTRNRS>
</BANKMSGSRSV1>
</OFX>`

	stmt, err := Parse(strings.NewReader(sample), "acc-ally", "USD")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if stmt.Currency != "USD" || stmt.AccountNumber != "1234567890" || stmt.AccountType != "CHECKING" || stmt.IsCreditCard {
		t.Fatalf("unexpected statement metadata: %+v", stmt)
	}
	if stmt.LedgerBalanceCents == nil || *stmt.LedgerBalanceCents != 432109 || stmt.LedgerBalanceDate != "2026-12-27" {
		t.Fatalf("unexpected ledger balance: %v %q", stmt.LedgerBalanceCents, stmt.LedgerBalanceDate)
	}
	if len(stmt.Transactions) != 3 || stmt.ErrorRows != 0 {
		t.Fatalf("expected 3 txns / 0 errors, got %d / %d", len(stmt.Transactions), stmt.ErrorRows)
	}

	t0 := stmt.Transactions[0]
	if t0.DisplayName != "TRADER JOE'S & CO" || t0.AmountCents != -6452 || t0.Date != "2026-12-15" || t0.ExternalID == nil || *t0.ExternalID != "ofx:ALLY-001" {
		t.Fatalf("unexpected txn 0: %+v", t0)
	}
	if t0.Notes == nil || *t0.Notes != "Weekly groceries" {
		t.Fatalf("expected memo in notes, got %v", t0.Notes)
	}
	if stmt.Transactions[1].Type != "income" || stmt.Transactions[1].AmountCents != 1875 {
		t.Fatalf("unexpected txn 1: %+v", stmt.Transactions[1])
	}
	if stmt.Transactions[2].Type != "transfer" || stmt.Transactions[2].AmountCents != -50000 {
		t.Fatalf("unexpected txn 2: %+v", stmt.Transactions[2])
	}
}

func TestParseOFX2XMLCreditCardAndFallbackHash(t *testing.T) {
	sample := `<?xml version="1.0" encoding="UTF-8"?>
<?OFX OFXHEADER="200" VERSION="220"?>
<OFX>
  <CREDITCARDMSGSRSV1>
    <CCSTMTTRNRS>
      <CCSTMTRS>
        <CURDEF>USD</CURDEF>
        <CCACCTFROM><ACCTID>9988</ACCTID></CCACCTFROM>
        <BANKTRANLIST>
          <STMTTRN>
            <TRNTYPE>DEBIT</TRNTYPE>
            <DTPOSTED>20261210</DTPOSTED>
            <TRNAMT>-12.00</TRNAMT>
            <NAME>Coffee Shop</NAME>
          </STMTTRN>
          <STMTTRN>
            <TRNTYPE>DEBIT</TRNTYPE>
            <DTPOSTED>20261210</DTPOSTED>
            <TRNAMT>-12.00</TRNAMT>
            <NAME>Coffee Shop</NAME>
          </STMTTRN>
        </BANKTRANLIST>
        <LEDGERBAL>
          <BALAMT>-245.50</BALAMT>
          <DTASOF>20261227</DTASOF>
        </LEDGERBAL>
      </CCSTMTRS>
    </CCSTMTTRNRS>
  </CREDITCARDMSGSRSV1>
</OFX>`

	s1, err := Parse(strings.NewReader(sample), "acc-cc", "USD")
	if err != nil {
		t.Fatalf("Parse 1: %v", err)
	}
	s2, err := Parse(strings.NewReader(sample), "acc-cc", "USD")
	if err != nil {
		t.Fatalf("Parse 2: %v", err)
	}
	if !s1.IsCreditCard || s1.LedgerBalanceCents == nil || *s1.LedgerBalanceCents != -24550 {
		t.Fatalf("unexpected credit card statement: %+v", s1)
	}
	if len(s1.Transactions) != 2 {
		t.Fatalf("expected 2 txns, got %d", len(s1.Transactions))
	}
	id0, id1 := *s1.Transactions[0].ExternalID, *s1.Transactions[1].ExternalID
	if !strings.HasPrefix(id0, "ofx-hash:") || id0 == id1 {
		t.Fatalf("expected distinct ofx-hash external IDs for duplicate rows, got %q and %q", id0, id1)
	}
	if id0 != *s2.Transactions[0].ExternalID || id1 != *s2.Transactions[1].ExternalID {
		t.Fatal("expected deterministic fallback hashes across re-imports")
	}
}

func TestParseInvalidOFX(t *testing.T) {
	if _, err := Parse(strings.NewReader("not an ofx file"), "acc-1", "USD"); err == nil {
		t.Fatal("expected error for missing <OFX> root tag")
	}
}
