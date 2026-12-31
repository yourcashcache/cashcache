package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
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
	cardRewardsCatalogAutoSyncKey = "card_rewards_catalog_auto_sync"
)

func loadCardRewardsAutoSync(ctx context.Context, st store.Store) rewards.CatalogAutoSyncConfig {
	cfg, ok, err := store.GetSettingJSON[rewards.CatalogAutoSyncConfig](ctx, st, cardRewardsCatalogAutoSyncKey)
	if err != nil || !ok {
		return rewards.CatalogAutoSyncConfig{IntervalDays: 7}
	}
	if cfg.IntervalDays < 1 {
		cfg.IntervalDays = 7
	}
	if cfg.IntervalDays > 90 {
		cfg.IntervalDays = 90
	}
	return cfg
}

func cardRewardsSettingsPayload(enabled bool, cat rewards.CatalogFile, autoSync rewards.CatalogAutoSyncConfig) map[string]any {
	interval := autoSync.IntervalDays
	if interval < 1 {
		interval = 7
	}
	return map[string]any{
		"enabled":                 enabled,
		"catalog_source":          cat.Source,
		"catalog_version":         cat.Version,
		"catalog_updated_at":      cat.UpdatedAt,
		"catalog_url":             cat.SourceURL,
		"card_count":              len(cat.Cards),
		"auto_sync_enabled":       autoSync.Enabled,
		"auto_sync_interval_days": interval,
		"auto_sync_url":           autoSync.URL,
		"last_auto_sync_at":       autoSync.LastSyncAt,
		"last_auto_sync_error":    autoSync.LastError,
	}
}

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

func (s *Server) handleGetCardRewardsSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	settings, _, _ := store.GetSettingJSON[rewards.Settings](r.Context(), s.store, cardRewardsSettingsKeyPrefix+user.ID)
	cat := s.activeRewardsCatalog(r.Context())
	autoSync := loadCardRewardsAutoSync(r.Context(), s.store)
	writeJSON(w, http.StatusOK, cardRewardsSettingsPayload(settings.Enabled, cat, autoSync))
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
	autoSync := loadCardRewardsAutoSync(r.Context(), s.store)
	writeJSON(w, http.StatusOK, cardRewardsSettingsPayload(req.Enabled, cat, autoSync))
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

func rewardsWindowForQuery(q url.Values) (normRange, startDate, endDate string, days int) {
	rawStart := strings.TrimSpace(q.Get("start_date"))
	rawEnd := strings.TrimSpace(q.Get("end_date"))
	if rawStart != "" && rawEnd != "" {
		if domain.ValidateDateISO(rawStart) == nil && domain.ValidateDateISO(rawEnd) == nil && rawStart <= rawEnd {
			startT, errS := time.Parse("2006-01-02", rawStart)
			endT, errE := time.Parse("2006-01-02", rawEnd)
			if errS == nil && errE == nil {
				days = int(endT.Sub(startT).Hours()/24) + 1
				if days < 1 {
					days = 1
				}
				return "custom", rawStart, rawEnd, days
			}
		}
	}
	if rawMonths := strings.TrimSpace(q.Get("months")); rawMonths != "" {
		if m, err := strconv.Atoi(rawMonths); err == nil && m >= 1 && m <= 60 {
			now := time.Now().UTC()
			start := now.AddDate(0, -m, 0)
			days = int(now.Sub(start).Hours()/24) + 1
			if days < 1 {
				days = 1
			}
			return fmt.Sprintf("%dm", m), start.Format("2006-01-02"), now.Format("2006-01-02"), days
		}
	}
	return rewardsWindowForRange(q.Get("range"))
}

func (s *Server) handleGetCardRewardsReport(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	normRange, startDate, endDate, days := rewardsWindowForQuery(r.URL.Query())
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
		URL     string          `json:"url"`
		Catalog json.RawMessage `json:"catalog"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	var cat rewards.CatalogFile
	var err error

	switch {
	case rawURL != "":
		cat, err = rewards.FetchCatalogFromURL(r.Context(), rawURL)
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "failed to fetch") || strings.Contains(err.Error(), "returned HTTP") || strings.Contains(err.Error(), "failed reading") {
				status = http.StatusBadGateway
			}
			writeError(w, status, err.Error())
			return
		}

	case len(req.Catalog) > 0 && string(req.Catalog) != "null":
		cat, err = rewards.ParseCatalogPayload(req.Catalog)
		if err != nil {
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
	autoSync := loadCardRewardsAutoSync(r.Context(), s.store)
	if autoSync.Enabled && rawURL != "" {
		autoSync.LastSyncAt = cat.UpdatedAt
		autoSync.LastError = ""
		_ = store.SetSettingJSON(r.Context(), s.store, cardRewardsCatalogAutoSyncKey, autoSync)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog_source":          cat.Source,
		"catalog_version":         cat.Version,
		"catalog_updated_at":      cat.UpdatedAt,
		"catalog_url":             cat.SourceURL,
		"card_count":              len(cat.Cards),
		"auto_sync_enabled":       autoSync.Enabled,
		"auto_sync_interval_days": autoSync.IntervalDays,
		"auto_sync_url":           autoSync.URL,
		"last_auto_sync_at":       autoSync.LastSyncAt,
		"last_auto_sync_error":    autoSync.LastError,
	})
}

func (s *Server) handleSaveCardRewardsAutoSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled      bool   `json:"enabled"`
		IntervalDays int    `json:"interval_days"`
		URL          string `json:"url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cfg := loadCardRewardsAutoSync(r.Context(), s.store)
	cfg.Enabled = req.Enabled
	if req.IntervalDays > 0 {
		cfg.IntervalDays = req.IntervalDays
	}
	if cfg.IntervalDays < 1 {
		cfg.IntervalDays = 7
	}
	if cfg.IntervalDays > 90 {
		cfg.IntervalDays = 90
	}
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		cat := s.activeRewardsCatalog(r.Context())
		if cat.SourceURL != "" {
			rawURL = cat.SourceURL
		} else {
			rawURL = rewards.OpenCardDBURL
		}
	}
	if cfg.Enabled {
		parsed, err := netguard.ValidateHTTPSURL(rawURL, false)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		cfg.URL = parsed.String()
	} else {
		cfg.URL = rawURL
	}
	cfg.LastError = ""
	if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsCatalogAutoSyncKey, cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save auto-sync settings")
		return
	}
	cat := s.activeRewardsCatalog(r.Context())
	user, _ := auth.UserFromContext(r.Context())
	var userSettings rewards.Settings
	if user != nil {
		userSettings, _, _ = store.GetSettingJSON[rewards.Settings](r.Context(), s.store, cardRewardsSettingsKeyPrefix+user.ID)
	}
	writeJSON(w, http.StatusOK, cardRewardsSettingsPayload(userSettings.Enabled, cat, cfg))
}

func (s *Server) handleResetCardRewardsCatalog(w http.ResponseWriter, r *http.Request) {
	if err := store.SetSettingJSON(r.Context(), s.store, cardRewardsCatalogOverrideKey, rewards.CatalogFile{}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reset rewards catalog")
		return
	}
	cfg := loadCardRewardsAutoSync(r.Context(), s.store)
	cfg.Enabled = false
	cfg.LastError = ""
	_ = store.SetSettingJSON(r.Context(), s.store, cardRewardsCatalogAutoSyncKey, cfg)
	cat := rewards.BuiltinCatalog()
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog_source":          cat.Source,
		"catalog_version":         cat.Version,
		"catalog_updated_at":      cat.UpdatedAt,
		"catalog_url":             "",
		"card_count":              len(cat.Cards),
		"auto_sync_enabled":       cfg.Enabled,
		"auto_sync_interval_days": cfg.IntervalDays,
		"auto_sync_url":           cfg.URL,
		"last_auto_sync_at":       cfg.LastSyncAt,
		"last_auto_sync_error":    cfg.LastError,
	})
}

// RunCardRewardsCatalogAutoSyncIfDue refreshes the credit card rewards catalog
// if owner-configured auto-sync is enabled and the interval has elapsed.
func RunCardRewardsCatalogAutoSyncIfDue(ctx context.Context, st store.Store, logger *slog.Logger) (bool, error) {
	cfg := loadCardRewardsAutoSync(ctx, st)
	if !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		return false, nil
	}
	if cfg.LastSyncAt != "" {
		if last, err := time.Parse(time.RFC3339, cfg.LastSyncAt); err == nil {
			if time.Since(last) < time.Duration(cfg.IntervalDays)*24*time.Hour {
				return false, nil
			}
		}
	}
	cat, err := rewards.FetchCatalogFromURL(ctx, cfg.URL)
	if err != nil {
		cfg.LastError = err.Error()
		_ = store.SetSettingJSON(ctx, st, cardRewardsCatalogAutoSyncKey, cfg)
		return false, err
	}
	if err := store.SetSettingJSON(ctx, st, cardRewardsCatalogOverrideKey, cat); err != nil {
		cfg.LastError = "failed saving updated catalog"
		_ = store.SetSettingJSON(ctx, st, cardRewardsCatalogAutoSyncKey, cfg)
		return false, err
	}
	cfg.LastSyncAt = cat.UpdatedAt
	cfg.LastError = ""
	_ = store.SetSettingJSON(ctx, st, cardRewardsCatalogAutoSyncKey, cfg)
	if logger != nil {
		logger.Info("auto-synced credit card rewards catalog", "version", cat.Version, "cards", len(cat.Cards), "url", cfg.URL)
	}
	return true, nil
}
