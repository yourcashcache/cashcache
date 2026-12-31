package investments

import (
	"math"
	"sort"
	"time"
)

// TaxLot represents an individual purchase lot.
type TaxLot struct {
	ID              string `json:"id"`
	AccountID       string `json:"account_id"`
	SecurityID      string `json:"security_id"`
	Ticker          string `json:"ticker,omitempty"`
	SecurityName    string `json:"security_name,omitempty"`
	AccountName     string `json:"account_name,omitempty"`
	AcquiredDate    string `json:"acquired_date"` // YYYY-MM-DD
	QuantityMicros  int64  `json:"quantity_micros"`
	RemainingMicros int64  `json:"remaining_micros"`
	CostBasisCents  int64  `json:"cost_basis_cents"`
	Source          string `json:"source"`
	Notes           string `json:"notes,omitempty"`
	HoldingPeriod   string `json:"holding_period,omitempty"` // short_term | long_term
	UnrealizedCents int64  `json:"unrealized_cents,omitempty"`
	CreatedAt       string `json:"created_at,omitempty"`
	UpdatedAt       string `json:"updated_at,omitempty"`
}

// LotSalePreview describes estimated realized STCG/LTCG for a hypothetical or FIFO/SpecID sale.
type LotSalePreview struct {
	LotID               string `json:"lot_id"`
	AcquiredDate        string `json:"acquired_date"`
	SoldQuantityMicros  int64  `json:"sold_quantity_micros"`
	BasisAllocatedCents int64  `json:"basis_allocated_cents"`
	ProceedsCents       int64  `json:"proceeds_cents"`
	GainLossCents       int64  `json:"gain_loss_cents"`
	Term                string `json:"term"` // short_term | long_term
}

// ClassifyHoldingPeriod returns "long_term" if held strictly more than 365 days, else "short_term".
func ClassifyHoldingPeriod(acquiredDate string, asOf time.Time) string {
	t, err := time.Parse("2006-01-02", acquiredDate)
	if err != nil {
		return "unknown"
	}
	if asOf.Sub(t).Hours() > 365*24 {
		return "long_term"
	}
	return "short_term"
}

// PreviewFIFO allocates a sale across open lots oldest-first (FIFO) and splits STCG vs LTCG.
func PreviewFIFO(lots []TaxLot, sellQtyMicros int64, priceMicros int64, saleDate time.Time) (allocations []LotSalePreview, stGainCents, ltGainCents int64) {
	sorted := append([]TaxLot(nil), lots...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].AcquiredDate < sorted[j].AcquiredDate
	})

	rem := sellQtyMicros
	for _, lot := range sorted {
		if rem <= 0 || lot.RemainingMicros <= 0 || lot.QuantityMicros <= 0 {
			continue
		}
		take := lot.RemainingMicros
		if take > rem {
			take = rem
		}
		basisFrac := float64(take) / float64(lot.QuantityMicros)
		basisCents := int64(math.Round(float64(lot.CostBasisCents) * basisFrac))
		proceedsCents := int64(math.Round((float64(take) / 1e6) * (float64(priceMicros) / 1e6) * 100.0))
		gain := proceedsCents - basisCents
		term := ClassifyHoldingPeriod(lot.AcquiredDate, saleDate)
		if term == "long_term" {
			ltGainCents += gain
		} else {
			stGainCents += gain
		}
		allocations = append(allocations, LotSalePreview{
			LotID:               lot.ID,
			AcquiredDate:        lot.AcquiredDate,
			SoldQuantityMicros:  take,
			BasisAllocatedCents: basisCents,
			ProceedsCents:       proceedsCents,
			GainLossCents:       gain,
			Term:                term,
		})
		rem -= take
	}
	return allocations, stGainCents, ltGainCents
}

// DetectWashSaleWindow reports whether any buy/acquisition of the same ticker occurred within ±30 days
// across any account (including IRAs).
func DetectWashSaleWindow(lots []TaxLot, targetTicker string, saleDate time.Time) (risk bool, matchingLotDate string, matchingAccount string) {
	if targetTicker == "" {
		return false, "", ""
	}
	for _, l := range lots {
		if l.Ticker != targetTicker {
			continue
		}
		dt, err := time.Parse("2006-01-02", l.AcquiredDate)
		if err != nil {
			continue
		}
		diff := dt.Sub(saleDate).Hours() / 24.0
		if diff < 0 {
			diff = -diff
		}
		if diff <= 30.0 {
			return true, l.AcquiredDate, l.AccountName
		}
	}
	return false, "", ""
}
