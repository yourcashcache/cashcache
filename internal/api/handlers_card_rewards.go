package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/domain"
	"cashcache/internal/netguard"
	"cashcache/internal/rewards"
	"cashcache/internal/store"
)

const (
	cardRewardsSettingsKeyPrefix  = "card_rewards_settings:"
	cardRewardsProfilesKeyPrefix  = "card_rewards_profiles:"
	cardRewardsCatalogOverrideKey = "card_rewards_catalog_override"
)

func (s *Server) activeRewardsCatalog(ctx context.Context) rewards.CatalogFile {
	override, ok, err := store.GetSettingJSON[rewards.CatalogFile](ctx, s.store, cardRewardsCatalogOverrideKey)
	if err == nil && ok && len(override.Cards) > 0 {
		if err := rewards.ValidateCatalog(&override); err == nil {
			if override.Source == "" {
				override.Source = "import"
			}
			return override
		}
	}
	return rewards.BuiltinCatalog()
}

func cardRewardsSettingsPayload(enabled bool, cat rewards.CatalogFile) map[string]any {
	return map[string]any{
		"enabled":            enabled,
		"catalog_source":     cat.Source,
		"catalog_version":    cat.Version,
		"catalog_updated_at": cat.UpdatedAt,
		"catalog_url":        cat.SourceURL,
		"card_count":         len(cat.Cards),
	}
}

func (s *Server) handleGetCardRewardsSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	settings, _, _ := store.GetSettingJSON[rewards.Settings](r.Context(), s.store, cardRewardsSettingsKeyPrefix+user.ID)
	cat := s.activeRewardsCatalog(r.Context())
	writeJSON(w, http.StatusOK, cardRewardsSettingsPayload(settings.Enabled, cat))
}

func (s *Server) handleSaveCardRewardsSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req rewards.Settings
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsSettingsKeyPrefix+user.ID, req); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save card rewards settings")
		return
	}
	cat := s.activeRewardsCatalog(r.Context())
	writeJSON(w, http.StatusOK, cardRewardsSettingsPayload(req.Enabled, cat))
}

func (s *Server) handleGetCardRewardsCatalog(w http.ResponseWriter, r *http.Request) {
	cat := s.activeRewardsCatalog(r.Context())
	writeJSON(w, http.StatusOK, cat)
}

func rewardsWindowForRange(rng string) (normRange, startDate, endDate string, days int) {
	now := time.Now().UTC()
	endDate = now.Format("2006-01-02")
	switch strings.ToLower(strings.TrimSpace(rng)) {
	case "ytd":
		start := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		days = int(now.Sub(start).Hours()/24) + 1
		if days < 1 {
			days = 1
		}
		return "ytd", start.Format("2006-01-02"), endDate, days
	case "12m":
		start := now.AddDate(0, -12, 0)
		return "12m", start.Format("2006-01-02"), endDate, 365
	default:
		start := now.AddDate(0, 0, -90)
		return "90d", start.Format("2006-01-02"), endDate, 90
	}
}

func (s *Server) handleGetCardRewardsReport(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	normRange, startDate, endDate, days := rewardsWindowForRange(r.URL.Query().Get("range"))
	settings, _, _ := store.GetSettingJSON[rewards.Settings](r.Context(), s.store, cardRewardsSettingsKeyPrefix+user.ID)
	if !settings.Enabled {
		writeJSON(w, http.StatusOK, rewards.RewardsReport{
			Enabled:               false,
			Range:                 normRange,
			Cards:                 []rewards.CardSummary{},
			CapProgress:           []rewards.CapProgressItem{},
			BestCardByCategory:    []rewards.CategoryBestCard{},
			MissedByCategory:      []rewards.MissedCategoryItem{},
			TopMissedTransactions: []rewards.MissedTxnItem{},
		})
		return
	}

	ctx := r.Context()
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	txns, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
		StartDate: startDate,
		EndDate:   endDate,
		Limit:     10000,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions")
		return
	}
	profiles, _, _ := store.GetSettingJSON[map[string]rewards.CardProfile](ctx, s.store, cardRewardsProfilesKeyPrefix+user.ID)
	if profiles == nil {
		profiles = map[string]rewards.CardProfile{}
	}
	cat := s.activeRewardsCatalog(ctx)

	report := rewards.Evaluate(rewards.EvalInput{
		Accounts:     accounts,
		Transactions: txns,
		Catalog:      cat,
		Profiles:     profiles,
		Range:        normRange,
		PeriodStart:  startDate,
		PeriodEnd:    endDate,
		PeriodDays:   days,
	})
	writeJSON(w, http.StatusOK, report)
}

func validateCardProfile(p *rewards.CardProfile) string {
	p.CardName = strings.TrimSpace(p.CardName)
	p.Issuer = strings.TrimSpace(p.Issuer)
	p.CatalogID = strings.TrimSpace(p.CatalogID)
	p.Currency = strings.ToLower(strings.TrimSpace(p.Currency))
	if p.Currency == "" {
		p.Currency = "cashback"
	}
	if p.Currency != "cashback" && p.Currency != "points" && p.Currency != "miles" {
		return "currency must be cashback, points, or miles"
	}
	if p.PointValueCents <= 0 {
		p.PointValueCents = 1
	}
	if p.PointValueCents > 25 {
		return "point_value_cents must be between 0 and 25"
	}
	if p.AnnualFeeCents < 0 {
		return "annual_fee_cents must be >= 0"
	}
	if p.BaseRate < 0 || p.BaseRate > 50 {
		return "base_rate must be between 0 and 50"
	}
	for i := range p.Rules {
		rl := &p.Rules[i]
		rl.Category = strings.TrimSpace(rl.Category)
		rl.CapPeriod = strings.ToLower(strings.TrimSpace(rl.CapPeriod))
		rl.Note = strings.TrimSpace(rl.Note)
		if rl.Rate < 0 || rl.Rate > 50 {
			return "rule rate must be between 0 and 50"
		}
		if rl.CapCents < 0 {
			return "rule cap_cents must be >= 0"
		}
		switch rl.CapPeriod {
		case "", "monthly", "quarterly", "annual":
		default:
			return "rule cap_period must be empty, monthly, quarterly, or annual"
		}
	}
	return ""
}

func (s *Server) handleSaveCardRewardsProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	accountID := chi.URLParam(r, "account_id")
	acc, err := s.store.GetAccount(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load account")
		return
	}

	var req rewards.CardProfile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.AccountID = accountID
	if req.CardName == "" {
		req.CardName = acc.Name
	}
	if msg := validateCardProfile(&req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	req.Customized = true
	req.AutoMatched = false

	profiles, _, _ := store.GetSettingJSON[map[string]rewards.CardProfile](r.Context(), s.store, cardRewardsProfilesKeyPrefix+user.ID)
	if profiles == nil {
		profiles = map[string]rewards.CardProfile{}
	}
	profiles[accountID] = req
	if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsProfilesKeyPrefix+user.ID, profiles); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save card profile")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) handleResetCardRewardsProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	accountID := chi.URLParam(r, "account_id")
	profiles, _, _ := store.GetSettingJSON[map[string]rewards.CardProfile](r.Context(), s.store, cardRewardsProfilesKeyPrefix+user.ID)
	if profiles != nil {
		delete(profiles, accountID)
		if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsProfilesKeyPrefix+user.ID, profiles); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to reset card profile")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"reset": true, "account_id": accountID})
}

func (s *Server) handleRefreshCardRewardsCatalog(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL     string               `json:"url"`
		Catalog *rewards.CatalogFile `json:"catalog"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	var cat rewards.CatalogFile

	switch {
	case rawURL != "":
		parsed, err := netguard.ValidateHTTPSURL(rawURL, false)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		client := &http.Client{
			Transport: netguard.NewSafeTransport(6 * time.Second),
			Timeout:   10 * time.Second,
		}
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, parsed.String(), nil)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid catalog URL")
			return
		}
		resp, err := client.Do(httpReq)
		if err != nil {
			writeError(w, http.StatusBadGateway, "failed to fetch catalog URL")
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			writeError(w, http.StatusBadGateway, "catalog URL returned non-2xx status")
			return
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			writeError(w, http.StatusBadGateway, "failed reading catalog response")
			return
		}
		if err := json.Unmarshal(body, &cat); err != nil {
			writeError(w, http.StatusBadRequest, "catalog response is not valid JSON")
			return
		}
		if err := rewards.ValidateCatalog(&cat); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		cat.Source = "url"
		cat.SourceURL = parsed.String()
		cat.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	case req.Catalog != nil:
		cat = *req.Catalog
		if err := rewards.ValidateCatalog(&cat); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		cat.Source = "import"
		cat.SourceURL = ""
		cat.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	default:
		writeError(w, http.StatusBadRequest, "provide either url or catalog JSON")
		return
	}

	if cat.Version == "" {
		cat.Version = time.Now().UTC().Format("2006.01.02")
	}
	if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsCatalogOverrideKey, cat); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save rewards catalog")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog_source":     cat.Source,
		"catalog_version":    cat.Version,
		"catalog_updated_at": cat.UpdatedAt,
		"catalog_url":        cat.SourceURL,
		"card_count":         len(cat.Cards),
	})
}

func (s *Server) handleResetCardRewardsCatalog(w http.ResponseWriter, r *http.Request) {
	if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsCatalogOverrideKey, rewards.CatalogFile{}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reset rewards catalog")
		return
	}
	cat := rewards.BuiltinCatalog()
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog_source":     cat.Source,
		"catalog_version":    cat.Version,
		"catalog_updated_at": cat.UpdatedAt,
		"catalog_url":        "",
		"card_count":         len(cat.Cards),
	})
}
