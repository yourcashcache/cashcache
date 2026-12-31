package api

import (
	"net/http"
	"strings"

	"cashcache/internal/auth"
	"cashcache/internal/store"
)

const dashboardLayoutKeyPrefix = "dashboard_layout:"

var defaultDashboardWidgetOrder = []string{
	"kpis",
	"cashflow",
	"upcoming_recurring",
	"accounts",
	"recent_transactions",
	"cfo_briefing",
	"attention",
}

var allowedDashboardWidgets = func() map[string]bool {
	m := make(map[string]bool, len(defaultDashboardWidgetOrder))
	for _, id := range defaultDashboardWidgetOrder {
		m[id] = true
	}
	return m
}()

// DashboardWidgetPref stores per-widget visibility, order position, and width preference.
type DashboardWidgetPref struct {
	ID      string `json:"id"`
	Visible bool   `json:"visible"`
	Width   string `json:"width,omitempty"` // "auto" | "half" | "full"
}

// DashboardLayout stores a user's ordered Dashboard widget preferences.
type DashboardLayout struct {
	Widgets []DashboardWidgetPref `json:"widgets"`
}

func defaultDashboardLayout() DashboardLayout {
	widgets := make([]DashboardWidgetPref, len(defaultDashboardWidgetOrder))
	for i, id := range defaultDashboardWidgetOrder {
		widgets[i] = DashboardWidgetPref{ID: id, Visible: true, Width: "auto"}
	}
	return DashboardLayout{Widgets: widgets}
}

func normalizeDashboardLayout(in DashboardLayout) DashboardLayout {
	seen := make(map[string]bool, len(defaultDashboardWidgetOrder))
	out := make([]DashboardWidgetPref, 0, len(defaultDashboardWidgetOrder))
	for _, w := range in.Widgets {
		id := strings.TrimSpace(w.ID)
		if !allowedDashboardWidgets[id] || seen[id] {
			continue
		}
		seen[id] = true
		width := strings.ToLower(strings.TrimSpace(w.Width))
		if width != "half" && width != "full" {
			width = "auto"
		}
		out = append(out, DashboardWidgetPref{
			ID:      id,
			Visible: w.Visible,
			Width:   width,
		})
	}
	for _, id := range defaultDashboardWidgetOrder {
		if !seen[id] {
			out = append(out, DashboardWidgetPref{ID: id, Visible: true, Width: "auto"})
		}
	}
	return DashboardLayout{Widgets: out}
}

func (s *Server) handleGetDashboardLayout(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	def := defaultDashboardLayout()
	loaded, saved, err := store.LoadSettingJSON(r.Context(), s.store, dashboardLayoutKeyPrefix+user.ID, def)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"layout": def, "saved": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"layout": normalizeDashboardLayout(loaded),
		"saved":  saved,
	})
}

func (s *Server) handleSaveDashboardLayout(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req DashboardLayout
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	norm := normalizeDashboardLayout(req)
	visibleCount := 0
	for _, w := range norm.Widgets {
		if w.Visible {
			visibleCount++
		}
	}
	if visibleCount == 0 {
		writeError(w, http.StatusBadRequest, "at least one dashboard widget must remain visible")
		return
	}
	if err := store.SetSettingJSON(r.Context(), s.store, dashboardLayoutKeyPrefix+user.ID, norm); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save dashboard layout")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"layout": norm,
		"saved":  true,
	})
}
