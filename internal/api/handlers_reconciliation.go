package api

import (
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

type connectionHealthItem struct {
	ConnectionID    string  `json:"connection_id"`
	InstitutionName string  `json:"institution_name"`
	Provider        string  `json:"provider"`
	Status          string  `json:"status"`
	SyncEnabled     bool    `json:"sync_enabled"`
	LastError       *string `json:"last_error,omitempty"`
	LastSyncedAt    *string `json:"last_synced_at,omitempty"`
	StaleHours      float64 `json:"stale_hours,omitempty"`
	AccountCount    int     `json:"account_count"`
	NeedsAttention  bool    `json:"needs_attention"`
}

type accountReconciliationItem struct {
	AccountID            string  `json:"account_id"`
	AccountName          string  `json:"account_name"`
	AccountType          string  `json:"account_type"`
	InstitutionName      string  `json:"institution_name,omitempty"`
	Provider             string  `json:"provider,omitempty"`
	ConnectionID         string  `json:"connection_id,omitempty"`
	ConnectionStatus     string  `json:"connection_status,omitempty"`
	LastSyncedAt         *string `json:"last_synced_at,omitempty"`
	StaleHours           float64 `json:"stale_hours,omitempty"`
	ReportedBalanceCents int64   `json:"reported_balance_cents"`
	LedgerSumCents       int64   `json:"ledger_sum_cents"`
	DriftCents           int64   `json:"drift_cents"`
	PostedCount          int     `json:"posted_count"`
	PendingCount         int     `json:"pending_count"`
	NeedsAttention       bool    `json:"needs_attention"`
}

func (s *Server) handleAccountReconciliation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list accounts")
		return
	}
	conns, _ := s.store.ListConnections(ctx)

	accCountByConn := make(map[string]int, len(conns))
	for _, a := range accounts {
		if a.IsHidden || a.ConnectionID == nil {
			continue
		}
		accCountByConn[*a.ConnectionID]++
	}

	now := time.Now().UTC()
	connHealth := make([]connectionHealthItem, 0, len(conns))
	connHealthByID := make(map[string]connectionHealthItem, len(conns))
	staleCount := 0
	for _, c := range conns {
		ch := connectionHealthItem{
			ConnectionID:    c.ID,
			InstitutionName: c.InstitutionName,
			Provider:        c.Provider,
			Status:          c.Status,
			SyncEnabled:     c.SyncEnabled,
			LastError:       c.LastError,
			LastSyncedAt:    c.LastSyncedAt,
			AccountCount:    c.AccountCount,
		}
		if cnt := accCountByConn[c.ID]; cnt > 0 {
			ch.AccountCount = cnt
		}
		if c.LastSyncedAt != nil {
			if ts, err := time.Parse(time.RFC3339, *c.LastSyncedAt); err == nil {
				ch.StaleHours = math.Round(now.Sub(ts).Hours()*10) / 10
			}
		}
		if c.SyncEnabled {
			if c.Status != "healthy" {
				ch.NeedsAttention = true
			} else if c.LastSyncedAt == nil {
				if created, err := time.Parse(time.RFC3339, c.CreatedAt); err == nil && now.Sub(created).Hours() > 48 {
					ch.NeedsAttention = true
				}
			} else if ch.StaleHours > 48 {
				ch.NeedsAttention = true
			}
		}
		if ch.NeedsAttention {
			staleCount++
		}
		connHealth = append(connHealth, ch)
		connHealthByID[c.ID] = ch
	}
	sort.Slice(connHealth, func(i, j int) bool {
		if connHealth[i].NeedsAttention != connHealth[j].NeedsAttention {
			return connHealth[i].NeedsAttention
		}
		unhealthyI := connHealth[i].Status != "healthy"
		unhealthyJ := connHealth[j].Status != "healthy"
		if unhealthyI != unhealthyJ {
			return unhealthyI
		}
		if connHealth[i].StaleHours != connHealth[j].StaleHours {
			return connHealth[i].StaleHours > connHealth[j].StaleHours
		}
		return connHealth[i].InstitutionName < connHealth[j].InstitutionName
	})

	items := make([]accountReconciliationItem, 0, len(accounts))
	for _, a := range accounts {
		if a.IsHidden {
			continue
		}
		item := accountReconciliationItem{
			AccountID:            a.ID,
			AccountName:          a.Name,
			AccountType:          a.Type,
			ReportedBalanceCents: a.CurrentBalanceCents,
			LedgerSumCents:       a.CurrentBalanceCents,
			DriftCents:           0,
		}
		if a.InstitutionName != nil {
			item.InstitutionName = *a.InstitutionName
		}
		if a.Provider != nil {
			item.Provider = *a.Provider
		}
		if a.ConnectionID != nil {
			item.ConnectionID = *a.ConnectionID
			if ch, ok := connHealthByID[*a.ConnectionID]; ok {
				item.ConnectionStatus = ch.Status
				item.LastSyncedAt = ch.LastSyncedAt
				item.StaleHours = ch.StaleHours
				item.NeedsAttention = ch.NeedsAttention
			}
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].NeedsAttention != items[j].NeedsAttention {
			return items[i].NeedsAttention
		}
		if items[i].StaleHours != items[j].StaleHours {
			return items[i].StaleHours > items[j].StaleHours
		}
		return items[i].AccountName < items[j].AccountName
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":               items,
		"connections":            connHealth,
		"stale_connection_count": staleCount,
		"total_abs_drift_cents":  int64(0),
	})
}

func (s *Server) handleReconcileAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		TargetBalanceCents int64  `json:"target_balance_cents"`
		Notes              string `json:"notes"`
		CreateAdjustment   bool   `json:"create_adjustment"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ctx := r.Context()
	acc, err := s.store.GetAccount(ctx, id)
	if err != nil {
		if err == store.ErrNotFound {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load account")
		return
	}

	delta := req.TargetBalanceCents - acc.CurrentBalanceCents
	var adjTxn *domain.Transaction
	if req.CreateAdjustment && delta != 0 {
		note := req.Notes
		if note == "" {
			note = "Manual balance reconciliation adjustment"
		}
		tType := "income"
		if delta < 0 {
			tType = "expense"
		}
		now := domain.NowUTC()
		tx := &domain.Transaction{
			AccountID:            acc.ID,
			Date:                 domain.TodayISO(),
			AmountCents:          delta,
			Currency:             acc.Currency,
			OriginalDescription:  "Balance Reconciliation Adjustment",
			DisplayName:          "Balance Reconciliation Adjustment",
			Status:               "posted",
			Type:                 tType,
			Notes:                &note,
			IsExcludedFromBudget: true,
			IsManual:             true,
			ReviewedAt:           &now,
		}
		if err := s.store.CreateTransaction(ctx, tx); err == nil {
			adjTxn = tx
		}
	}

	acc.CurrentBalanceCents = req.TargetBalanceCents
	if err := s.store.UpdateAccount(ctx, acc); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update account balance")
		return
	}
	_, _ = s.store.RecordBalanceSnapshot(ctx, acc.ID, domain.TodayISO(), req.TargetBalanceCents, "manual")

	writeJSON(w, http.StatusOK, map[string]any{
		"account":     acc,
		"delta_cents": delta,
		"adjustment":  adjTxn,
	})
}
