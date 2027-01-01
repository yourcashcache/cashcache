package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/icons"
	"cashcache/internal/store"
)

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list accounts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":            accounts,
		"rentcast_configured": s.rentcast != nil && s.rentcast.IsConfigured(),
	})
}

func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	acc, err := s.store.GetAccount(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get account")
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name                     string   `json:"name"`
		CustomName               *string  `json:"custom_name"`
		Mask                     *string  `json:"mask"`
		Type                     string   `json:"type"`
		Subtype                  string   `json:"subtype"`
		Currency                 string   `json:"currency"`
		InstitutionName          *string  `json:"institution_name"`
		InstitutionDomain        *string  `json:"institution_domain"`
		CurrentBalanceCents      int64    `json:"current_balance_cents"`
		OwnershipPct             *float64 `json:"ownership_pct"`
		PropertyAddress          *string  `json:"property_address"`
		ValuationProvider        *string  `json:"valuation_provider"`
		LinkedLiabilityAccountID *string  `json:"linked_liability_account_id"`
		AutoFetchValuation       bool     `json:"auto_fetch_valuation"`
		IncludeInNetWorth        *bool    `json:"include_in_net_worth"`
		IncludeInBudget          *bool    `json:"include_in_budget"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !domain.IsValidAccountType(req.Type) {
		writeError(w, http.StatusBadRequest, "invalid account type")
		return
	}
	ownershipPct := 100.0
	if req.OwnershipPct != nil {
		if *req.OwnershipPct < 0.01 || *req.OwnershipPct > 100 {
			writeError(w, http.StatusBadRequest, "ownership_pct must be between 0.01 and 100")
			return
		}
		ownershipPct = *req.OwnershipPct
	}
	var propAddr *string
	if req.PropertyAddress != nil {
		if trimmed := strings.TrimSpace(*req.PropertyAddress); trimmed != "" {
			propAddr = &trimmed
		}
	}
	var valProvider *string
	if req.ValuationProvider != nil {
		vp := strings.ToLower(strings.TrimSpace(*req.ValuationProvider))
		if vp != "" {
			if vp != "manual" && vp != "rentcast" {
				writeError(w, http.StatusBadRequest, "valuation_provider must be 'manual' or 'rentcast'")
				return
			}
			valProvider = &vp
		}
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	if req.Subtype == "" {
		req.Subtype = "other"
	}
	incNW := true
	if req.IncludeInNetWorth != nil {
		incNW = *req.IncludeInNetWorth
	}
	incBudget := req.Type == "depository" || req.Type == "credit"
	if req.IncludeInBudget != nil {
		incBudget = *req.IncludeInBudget
	}

	var linkedLiabID *string
	if req.LinkedLiabilityAccountID != nil {
		if trimmed := strings.TrimSpace(*req.LinkedLiabilityAccountID); trimmed != "" {
			linkedLiabID = &trimmed
		}
	}
	var instNamePtr, instDomPtr *string
	if req.InstitutionName != nil {
		if trimmed := strings.TrimSpace(*req.InstitutionName); trimmed != "" {
			instNamePtr = &trimmed
		}
	}
	if req.InstitutionDomain != nil {
		if norm := icons.NormalizeDomain(*req.InstitutionDomain); norm != "" {
			instDomPtr = &norm
		}
	}
	acc := &domain.Account{
		Name:                     req.Name,
		CustomName:               req.CustomName,
		Mask:                     req.Mask,
		Type:                     req.Type,
		Subtype:                  req.Subtype,
		Currency:                 strings.ToUpper(req.Currency),
		InstitutionName:          instNamePtr,
		InstitutionDomain:        instDomPtr,
		CurrentBalanceCents:      req.CurrentBalanceCents,
		OwnershipPct:             ownershipPct,
		PropertyAddress:          propAddr,
		ValuationProvider:        valProvider,
		LinkedLiabilityAccountID: linkedLiabID,
		IncludeInNetWorth:        incNW,
		IncludeInBudget:          incBudget,
	}
	if err := s.store.CreateAccount(r.Context(), acc); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}
	if s.icons != nil && (acc.InstitutionDomain != nil || acc.InstitutionName != nil) {
		s.resolveAccountIconBestEffort(r.Context(), acc)
	}
	if valProvider != nil && *valProvider == "rentcast" && propAddr != nil &&
		(req.AutoFetchValuation || req.CurrentBalanceCents == 0) &&
		s.rentcast != nil && s.rentcast.IsConfigured() {
		val, err := s.rentcast.GetValuation(r.Context(), *propAddr)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("initial RentCast valuation fetch failed", "account_id", acc.ID, "error", err)
			}
		} else if updated, uErr := s.store.RecordPropertyValuation(r.Context(), acc.ID, domain.TodayISO(), val.PriceCents, val.PriceLowCents, val.PriceHighCents, "rentcast", val.EvaluatedAt); uErr == nil {
			acc = updated
		}
	}
	writeJSON(w, http.StatusCreated, acc)
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load account")
		return
	}

	var req struct {
		Name                     *string  `json:"name"`
		CustomName               *string  `json:"custom_name"`
		Mask                     *string  `json:"mask"`
		Type                     *string  `json:"type"`
		Subtype                  *string  `json:"subtype"`
		Currency                 *string  `json:"currency"`
		InstitutionName          *string  `json:"institution_name"`
		InstitutionDomain        *string  `json:"institution_domain"`
		OwnershipPct             *float64 `json:"ownership_pct"`
		PropertyAddress          *string  `json:"property_address"`
		ValuationProvider        *string  `json:"valuation_provider"`
		LinkedLiabilityAccountID *string  `json:"linked_liability_account_id"`
		IncludeInNetWorth        *bool    `json:"include_in_net_worth"`
		IncludeInBudget          *bool    `json:"include_in_budget"`
		IsHidden                 *bool    `json:"is_hidden"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.CustomName != nil {
		existing.CustomName = req.CustomName
	}
	if req.Mask != nil {
		existing.Mask = req.Mask
	}
	if req.Type != nil {
		if !domain.IsValidAccountType(*req.Type) {
			writeError(w, http.StatusBadRequest, "invalid account type")
			return
		}
		existing.Type = *req.Type
	}
	if req.Subtype != nil && strings.TrimSpace(*req.Subtype) != "" {
		existing.Subtype = strings.TrimSpace(*req.Subtype)
	}
	if req.Currency != nil && strings.TrimSpace(*req.Currency) != "" {
		existing.Currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	iconNeedsRefresh := false
	if req.InstitutionName != nil {
		if trimmed := strings.TrimSpace(*req.InstitutionName); trimmed == "" {
			existing.InstitutionName = nil
		} else {
			existing.InstitutionName = &trimmed
			iconNeedsRefresh = true
		}
	}
	if req.InstitutionDomain != nil {
		if strings.TrimSpace(*req.InstitutionDomain) == "" {
			existing.InstitutionDomain = nil
			existing.IconKey = nil
			existing.IconURL = nil
		} else if norm := icons.NormalizeDomain(*req.InstitutionDomain); norm != "" {
			existing.InstitutionDomain = &norm
			iconNeedsRefresh = true
		}
	}
	if req.OwnershipPct != nil {
		if *req.OwnershipPct < 0.01 || *req.OwnershipPct > 100 {
			writeError(w, http.StatusBadRequest, "ownership_pct must be between 0.01 and 100")
			return
		}
		existing.OwnershipPct = *req.OwnershipPct
	}
	if req.PropertyAddress != nil {
		if trimmed := strings.TrimSpace(*req.PropertyAddress); trimmed == "" {
			existing.PropertyAddress = nil
		} else {
			existing.PropertyAddress = &trimmed
		}
	}
	if req.ValuationProvider != nil {
		vp := strings.ToLower(strings.TrimSpace(*req.ValuationProvider))
		if vp == "" {
			existing.ValuationProvider = nil
		} else if vp != "manual" && vp != "rentcast" {
			writeError(w, http.StatusBadRequest, "valuation_provider must be 'manual' or 'rentcast'")
			return
		} else {
			existing.ValuationProvider = &vp
		}
	}
	if req.LinkedLiabilityAccountID != nil {
		if trimmed := strings.TrimSpace(*req.LinkedLiabilityAccountID); trimmed == "" {
			existing.LinkedLiabilityAccountID = nil
		} else {
			existing.LinkedLiabilityAccountID = &trimmed
		}
	}
	if req.IncludeInNetWorth != nil {
		existing.IncludeInNetWorth = *req.IncludeInNetWorth
	}
	if req.IncludeInBudget != nil {
		existing.IncludeInBudget = *req.IncludeInBudget
	}
	if req.IsHidden != nil {
		existing.IsHidden = *req.IsHidden
	}

	if err := s.store.UpdateAccount(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update account")
		return
	}
	if iconNeedsRefresh && s.icons != nil {
		s.resolveAccountIconBestEffort(r.Context(), existing)
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) resolveAccountIconBestEffort(parentCtx context.Context, acc *domain.Account) {
	ctx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
	defer cancel()
	dom := ""
	if acc.InstitutionDomain != nil {
		dom = *acc.InstitutionDomain
	}
	name := acc.Name
	if acc.InstitutionName != nil && *acc.InstitutionName != "" {
		name = *acc.InstitutionName
	}
	color := ""
	if brand, ok := icons.InferBrand(name, acc.Name); ok {
		if dom == "" {
			dom = brand.Domain
		}
		color = brand.Color
	}
	if dom == "" {
		return
	}
	key, err := s.icons.EnsureDomainIcon(ctx, dom, name, color, false)
	if err != nil {
		return
	}
	var colorPtr *string
	if color != "" {
		colorPtr = &color
	}
	_ = s.store.UpdateAccountInstitution(ctx, acc.ID, acc.InstitutionName, &dom, &key, colorPtr)
	acc.InstitutionDomain = &dom
	acc.IconKey = &key
	u := "/api/v1/icons/" + key
	acc.IconURL = &u
	acc.BrandColor = colorPtr
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteAccount(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUpdateAccountBalance(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		BalanceCents int64  `json:"balance_cents"`
		SnapshotDate string `json:"snapshot_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.SnapshotDate == "" {
		req.SnapshotDate = domain.TodayISO()
	} else if err := domain.ValidateDateISO(req.SnapshotDate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.store.RecordBalanceSnapshot(r.Context(), id, req.SnapshotDate, req.BalanceCents, "manual")
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update balance")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRefreshAccountValuation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	acc, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load account")
		return
	}
	if s.rentcast == nil || !s.rentcast.IsConfigured() {
		writeError(w, http.StatusBadRequest, "RentCast is not configured (set RENTCAST_API_KEY or RENTCAST_API_KEY_FILE)")
		return
	}
	if acc.PropertyAddress == nil || strings.TrimSpace(*acc.PropertyAddress) == "" {
		writeError(w, http.StatusBadRequest, "property_address is required to refresh valuation")
		return
	}

	s.valRefreshMu.Lock()
	if last, ok := s.valRefreshAt[id]; ok && time.Since(last) < 5*time.Minute {
		s.valRefreshMu.Unlock()
		writeError(w, http.StatusTooManyRequests, "please wait before refreshing this property valuation again")
		return
	}
	s.valRefreshAt[id] = time.Now().UTC()
	s.valRefreshMu.Unlock()

	val, err := s.rentcast.GetValuation(r.Context(), *acc.PropertyAddress)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("RentCast valuation refresh failed", "account_id", id, "error", err)
		}
		writeError(w, http.StatusBadGateway, "failed to refresh property valuation")
		return
	}
	updated, err := s.store.RecordPropertyValuation(
		r.Context(),
		acc.ID,
		domain.TodayISO(),
		val.PriceCents,
		val.PriceLowCents,
		val.PriceHighCents,
		"rentcast",
		val.EvaluatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save property valuation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account":   updated,
		"valuation": val,
	})
}
