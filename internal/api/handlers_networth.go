package api

import (
	"net/http"

	"cashcache/internal/domain"
	"cashcache/internal/networth"
)

func (s *Server) handleGetNetWorth(w http.ResponseWriter, r *http.Request) {
	rangeKey := r.URL.Query().Get("range")
	ctx := r.Context()

	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	snaps, err := s.store.ListAllBalanceSnapshots(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load balance snapshots")
		return
	}

	hist := networth.BuildHistory(accounts, snaps, rangeKey, domain.TodayISO())
	writeJSON(w, http.StatusOK, hist)
}

func (s *Server) handleBackfillNetWorth(w http.ResponseWriter, r *http.Request) {
	inserted, err := s.store.BackfillBalanceSnapshots(r.Context(), 180)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to backfill snapshots")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"inserted": inserted})
}
