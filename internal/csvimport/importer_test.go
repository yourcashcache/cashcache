package csvimport

import (
	"strings"
	"testing"
)

func TestParseSingleAmountAndFormats(t *testing.T) {
	data := `Date,Description,Amount
12/01/2026,Morning Coffee,"(4.75)"
2026-12-02,Grocery Store,"-$123.45"
"Dec 3, 2026",Payroll,"$2,500.00"
12/01/2026,Morning Coffee,"(4.75)"
bad-date,Broken Row,10.00
`
	txns, total, errRows, err := Parse(strings.NewReader(data), "acc-1", Mapping{
		DateCol:        0,
		DescriptionCol: 1,
		AmountCol:      2,
		DebitCol:       -1,
		CreditCol:      -1,
		MerchantCol:    -1,
		HasHeader:      true,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if total != 5 || errRows != 1 || len(txns) != 4 {
		t.Fatalf("got total=%d errRows=%d len=%d, want 5/1/4", total, errRows, len(txns))
	}
	if txns[0].AmountCents != -475 || txns[0].Date != "2026-12-01" || txns[0].Type != "expense" {
		t.Fatalf("unexpected row 0: %+v", txns[0])
	}
	if txns[1].AmountCents != -12345 || txns[1].Date != "2026-12-02" {
		t.Fatalf("unexpected row 1: %+v", txns[1])
	}
	if txns[2].AmountCents != 250000 || txns[2].Date != "2026-12-03" || txns[2].Type != "income" {
		t.Fatalf("unexpected row 2: %+v", txns[2])
	}
	// Duplicate identical rows in the SAME CSV must get distinct external IDs.
	if *txns[0].ExternalID == *txns[3].ExternalID {
		t.Fatalf("expected distinct external IDs for duplicate rows within same file")
	}

	// Re-parsing the same CSV must produce deterministic identical ExternalIDs.
	txns2, _, _, err := Parse(strings.NewReader(data), "acc-1", Mapping{
		DateCol:        0,
		DescriptionCol: 1,
		AmountCol:      2,
		DebitCol:       -1,
		CreditCol:      -1,
		MerchantCol:    -1,
		HasHeader:      true,
	})
	if err != nil {
		t.Fatalf("second Parse: %v", err)
	}
	if *txns[0].ExternalID != *txns2[0].ExternalID || *txns[3].ExternalID != *txns2[3].ExternalID {
		t.Fatalf("expected deterministic external IDs across re-imports")
	}
}

func TestParseDebitCreditSplit(t *testing.T) {
	data := `Date,Desc,Debit,Credit
01/15/2026,Rent,1800.00,
01/16/2026,Refund,,45.50
`
	txns, total, errRows, err := Parse(strings.NewReader(data), "acc-2", Mapping{
		DateCol:        0,
		DescriptionCol: 1,
		AmountCol:      -1,
		DebitCol:       2,
		CreditCol:      3,
		MerchantCol:    -1,
		HasHeader:      true,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if total != 2 || errRows != 0 || len(txns) != 2 {
		t.Fatalf("got total=%d errRows=%d len=%d, want 2/0/2", total, errRows, len(txns))
	}
	if txns[0].AmountCents != -180000 || txns[0].Type != "expense" {
		t.Fatalf("unexpected debit row: %+v", txns[0])
	}
	if txns[1].AmountCents != 4550 || txns[1].Type != "income" {
		t.Fatalf("unexpected credit row: %+v", txns[1])
	}
}
