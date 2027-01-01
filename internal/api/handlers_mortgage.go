package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/mortgage"
	"cashcache/internal/store"
)

func (s *Server) handleGetMortgageMarketRates(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "true" || r.URL.Query().Get("refresh") == "1"
	rates, err := s.mortgage.GetMarketRates(r.Context(), refresh)
	if err != nil {
		if errors.Is(err, mortgage.ErrMarketRatesDisabled) {
			writeError(w, http.StatusServiceUnavailable, "live mortgage rate lookups are disabled in Settings")
			return
		}
		if s.logger != nil {
			s.logger.Warn("failed loading mortgage market rates", "error", err)
		}
		writeError(w, http.StatusBadGateway, "failed to load market mortgage rates")
		return
	}
	writeJSON(w, http.StatusOK, rates)
}

func (s *Server) handleListMortgageProfiles(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	loanIDs := make([]string, 0)
	for _, a := range accounts {
		if a.Type == "loan" || a.Type == "liability" {
			loanIDs = append(loanIDs, a.ID)
		}
	}
	profiles := s.mortgage.ListSavedProfiles(r.Context(), loanIDs)
	writeJSON(w, http.StatusOK, map[string]any{
		"profiles": profiles,
	})
}

func (s *Server) handleGetMortgageProfile(w http.ResponseWriter, r *http.Request) {
	accountID := strings.TrimSpace(chi.URLParam(r, "account_id"))
	if accountID == "" {
		accountID = "manual"
	}
	profile, saved, err := s.mortgage.GetProfile(r.Context(), accountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load mortgage profile")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profile": profile,
		"saved":   saved,
	})
}

func (s *Server) handleSaveMortgageProfile(w http.ResponseWriter, r *http.Request) {
	accountID := strings.TrimSpace(chi.URLParam(r, "account_id"))
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "account_id is required")
		return
	}
	if accountID != "manual" {
		if _, err := s.store.GetAccount(r.Context(), accountID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "account not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to verify account")
			return
		}
	}

	var req mortgage.Profile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := validateMortgageProfile(req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	saved, err := s.mortgage.SaveProfile(r.Context(), accountID, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save mortgage profile")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profile": saved,
		"saved":   true,
	})
}

func (s *Server) handleEvaluateMortgage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		AccountID          string           `json:"account_id"`
		BalanceCents       int64            `json:"balance_cents"`
		PropertyValueCents int64            `json:"property_value_cents"`
		Profile            mortgage.Profile `json:"profile"`
		RefreshMarket      bool             `json:"refresh_market"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := validateMortgageProfile(req.Profile); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	balanceCents := req.BalanceCents
	if balanceCents < 0 {
		balanceCents = -balanceCents
	}
	propValCents := req.PropertyValueCents
	if propValCents < 0 {
		propValCents = -propValCents
	}

	var loanOwnPct = 100.0
	var propOwnPct = 100.0
	var linkedPropName, linkedMortgageName string

	accountID := strings.TrimSpace(req.AccountID)
	if accountID != "" && accountID != "manual" {
		if accounts, err := s.store.ListAccounts(ctx); err == nil {
			var loanAcc *domain.Account
			for i := range accounts {
				if accounts[i].ID == accountID {
					c := accounts[i]
					loanAcc = &c
					break
				}
			}
			if loanAcc != nil {
				linkedMortgageName = loanAcc.Name
				loanOwnPct = loanAcc.NormalizedOwnershipPct()
				if balanceCents == 0 {
					if loanAcc.CurrentBalanceCents < 0 {
						balanceCents = -loanAcc.CurrentBalanceCents
					} else {
						balanceCents = loanAcc.CurrentBalanceCents
					}
				}
			}
			_, _, linkedProps := collectMortgageAccounts(accounts)
			if a, ok := linkedProps[accountID]; ok {
				linkedPropName = a.Name
				propOwnPct = a.NormalizedOwnershipPct()
				if propValCents == 0 {
					if a.CurrentBalanceCents < 0 {
						propValCents = -a.CurrentBalanceCents
					} else {
						propValCents = a.CurrentBalanceCents
					}
				}
			}
		}
	}

	market, err := s.mortgage.GetMarketRates(ctx, req.RefreshMarket)
	if err != nil && s.logger != nil {
		s.logger.Warn("mortgage evaluation continuing without live market rates", "error", err)
	}

	ev := mortgage.Evaluate(balanceCents, propValCents, req.Profile, market)
	ev.LoanOwnershipPct = loanOwnPct
	ev.PropertyOwnershipPct = propOwnPct
	ev.LinkedPropertyName = linkedPropName
	ev.LinkedMortgageName = linkedMortgageName
	if err != nil && ev.Market == nil {
		ev.Market = &mortgage.MarketRates{
			Stale:   true,
			Warning: "Live market rates are currently unavailable. Enter custom lender quotes to compare.",
		}
	}

	writeJSON(w, http.StatusOK, ev)
}

func validateMortgageProfile(p mortgage.Profile) string {
	if p.InterestRatePct < 0 || p.InterestRatePct > 30 {
		return "interest_rate_pct must be between 0 and 30"
	}
	if p.StayYears < 0 || p.StayYears > 40 {
		return "stay_years must be between 0 and 40"
	}
	if p.ClosingCostPct < 0 || p.ClosingCostPct > 15 {
		return "closing_cost_pct must be between 0 and 15"
	}
	if p.ExpectedInvestReturnPct < 0 || p.ExpectedInvestReturnPct > 30 {
		return "expected_invest_return_pct must be between 0 and 30"
	}
	if p.MarginalTaxRatePct < 0 || p.MarginalTaxRatePct > 60 {
		return "marginal_tax_rate_pct must be between 0 and 60"
	}
	if p.CustomRefi30Pct < 0 || p.CustomRefi30Pct > 30 {
		return "custom_refi_30_pct must be between 0 and 30"
	}
	if p.CustomRefi15Pct < 0 || p.CustomRefi15Pct > 30 {
		return "custom_refi_15_pct must be between 0 and 30"
	}
	if p.MonthlyEscrowCents < 0 {
		return "monthly_escrow_cents cannot be negative"
	}
	if s := strings.TrimSpace(p.OriginationDate); s != "" {
		if err := domain.ValidateDateISO(s); err != nil {
			return "origination_date must be a valid YYYY-MM-DD date"
		}
	}
	if s := strings.TrimSpace(p.MaturityDate); s != "" {
		if err := domain.ValidateDateISO(s); err != nil {
			return "maturity_date must be a valid YYYY-MM-DD date"
		}
	}
	switch strings.ToLower(strings.TrimSpace(p.LoanType)) {
	case "", "fixed", "arm":
	default:
		return "loan_type must be fixed or arm"
	}
	if len(p.LenderName) > 120 {
		return "lender_name must be 120 characters or fewer"
	}
	return ""
}
