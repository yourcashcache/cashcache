package api

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/investments"
	"cashcache/internal/providers"
	"cashcache/internal/store"
)

func (s *Server) handleListTaxLots(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accountID := strings.TrimSpace(r.URL.Query().Get("account_id"))
	securityID := strings.TrimSpace(r.URL.Query().Get("security_id"))
	lots, err := s.store.ListTaxLots(ctx, accountID, securityID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tax lots")
		return
	}
	now := time.Now().UTC()
	// Enrich holding period + current unrealized value if latest holding price exists
	holdings, _ := s.store.ListLatestHoldings(ctx)
	priceBySec := make(map[string]int64)
	for _, h := range holdings {
		if h.PriceMicros > 0 {
			priceBySec[h.SecurityID] = h.PriceMicros
		}
	}
	for i := range lots {
		lots[i].HoldingPeriod = investments.ClassifyHoldingPeriod(lots[i].AcquiredDate, now)
		if px := priceBySec[lots[i].SecurityID]; px > 0 && lots[i].QuantityMicros > 0 {
			mv := int64(math.Round((float64(lots[i].RemainingMicros) / 1e6) * (float64(px) / 1e6) * 100.0))
			basis := int64(math.Round(float64(lots[i].CostBasisCents) * (float64(lots[i].RemainingMicros) / float64(lots[i].QuantityMicros))))
			lots[i].UnrealizedCents = mv - basis
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lots": lots})
}

func (s *Server) handleCreateTaxLot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID      string `json:"account_id"`
		SecurityID     string `json:"security_id"`
		AcquiredDate   string `json:"acquired_date"`
		QuantityMicros int64  `json:"quantity_micros"`
		CostBasisCents int64  `json:"cost_basis_cents"`
		Notes          string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AccountID == "" || req.SecurityID == "" || req.QuantityMicros <= 0 || req.CostBasisCents < 0 {
		writeError(w, http.StatusBadRequest, "account_id, security_id, positive quantity_micros, and non-negative cost_basis_cents are required")
		return
	}
	if err := domain.ValidateDateISO(req.AcquiredDate); err != nil {
		writeError(w, http.StatusBadRequest, "acquired_date must be YYYY-MM-DD")
		return
	}
	lot := &investments.TaxLot{
		AccountID:       req.AccountID,
		SecurityID:      req.SecurityID,
		AcquiredDate:    req.AcquiredDate,
		QuantityMicros:  req.QuantityMicros,
		RemainingMicros: req.QuantityMicros,
		CostBasisCents:  req.CostBasisCents,
		Source:          "manual",
		Notes:           strings.TrimSpace(req.Notes),
	}
	if err := s.store.CreateTaxLot(r.Context(), lot); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create tax lot")
		return
	}
	writeJSON(w, http.StatusCreated, lot)
}

func (s *Server) handleDeleteTaxLot(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteTaxLot(r.Context(), id); err != nil {
		if err == store.ErrNotFound {
			writeError(w, http.StatusNotFound, "tax lot not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete tax lot")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handlePreviewLotSale(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID      string `json:"account_id"`
		SecurityID     string `json:"security_id"`
		SellQtyMicros  int64  `json:"sell_qty_micros"`
		PriceMicros    int64  `json:"price_micros"`
		SaleDate       string `json:"sale_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	saleDate := time.Now().UTC()
	if req.SaleDate != "" {
		if t, err := time.Parse("2006-01-02", req.SaleDate); err == nil {
			saleDate = t
		}
	}
	lots, err := s.store.ListTaxLots(r.Context(), req.AccountID, req.SecurityID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load tax lots")
		return
	}
	allLots, _ := s.store.ListTaxLots(r.Context(), "", "")
	ticker := ""
	if len(lots) > 0 {
		ticker = lots[0].Ticker
	}
	allocs, stGain, ltGain := investments.PreviewFIFO(lots, req.SellQtyMicros, req.PriceMicros, saleDate)
	washRisk, washDate, washAcc := investments.DetectWashSaleWindow(allLots, ticker, saleDate)
	writeJSON(w, http.StatusOK, map[string]any{
		"allocations":        allocs,
		"short_term_cents":   stGain,
		"long_term_cents":    ltGain,
		"wash_sale_risk":     washRisk,
		"wash_sale_date":     washDate,
		"wash_sale_account":  washAcc,
	})
}

func (s *Server) handleImportBrokerageCSV(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "multipart form required (max 10 MB)")
		return
	}
	accountID := strings.TrimSpace(r.FormValue("account_id"))
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "account_id is required")
		return
	}
	if _, err := s.store.GetAccount(r.Context(), accountID); err != nil {
		writeError(w, http.StatusBadRequest, "account not found")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "CSV file field is required")
		return
	}
	defer file.Close()

	trades, broker, err := investments.ParseBrokerageCSV(io.LimitReader(file, 10<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	importedTxns := 0
	createdLots := 0
	for i, tr := range trades {
		var secID *string
		if tr.Ticker != "" {
			tk := tr.Ticker
			id, err := s.store.UpsertSecurity(ctx, providers.ProviderSecurity{
				Ticker:       &tk,
				Name:         firstNonEmpty(tr.Description, tr.Ticker),
				SecurityType: "equity",
				Currency:     "USD",
			})
			if err == nil {
				secID = &id
			}
		}
		extID := fmt.Sprintf("csvtrade:%s:%s:%s:%d:%d", broker, tr.Date, tr.Ticker, tr.QuantityMicros, i)
		pit := providers.ProviderInvestmentTxn{
			ExternalID:     extID,
			Date:           tr.Date,
			Subtype:        tr.Action,
			QuantityMicros: tr.QuantityMicros,
			PriceMicros:    tr.PriceMicros,
			FeesCents:      tr.FeesCents,
			AmountCents:    tr.AmountCents,
			Currency:       "USD",
			Description:    firstNonEmpty(tr.Description, strings.ToUpper(tr.Action)+" "+tr.Ticker),
		}
		if err := s.store.UpsertInvestmentTransaction(ctx, accountID, secID, pit); err == nil {
			importedTxns++
		}
		if tr.Action == "buy" && secID != nil && tr.QuantityMicros > 0 {
			basis := tr.AmountCents
			if basis < 0 {
				basis = -basis
			}
			if basis == 0 && tr.PriceMicros > 0 {
				basis = int64(math.Round((float64(tr.QuantityMicros) / 1e6) * (float64(tr.PriceMicros) / 1e6) * 100.0))
			}
			lot := &investments.TaxLot{
				AccountID:       accountID,
				SecurityID:      *secID,
				AcquiredDate:    tr.Date,
				QuantityMicros:  tr.QuantityMicros,
				RemainingMicros: tr.QuantityMicros,
				CostBasisCents:  basis,
				Source:          "csv_" + broker,
				Notes:           tr.Description,
			}
			if err := s.store.CreateTaxLot(ctx, lot); err == nil {
				createdLots++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"broker_detected": broker,
		"parsed_count":    len(trades),
		"imported_txns":   importedTxns,
		"created_lots":    createdLots,
	})
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}
