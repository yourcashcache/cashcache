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

type accountReconciliationItem struct {
	AccountID            string  `json:"account_id"`
	AccountName          string  `json:"account_name"`
	AccountType          string  `json:"account_type"`
	InstitutionName      string  `json:"institution_name,omitempty"`
	Provider             string  `json:"provider,omitempty"`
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
	connByID := make(map[string]domain.ProviderConnection, len(conns))
	for _, c := range conns {
		connByID[c.ID] = c
	}

	now := time.Now().UTC()
	items := make([]accountReconciliationItem, 0, len(accounts))
	totalDrift := int64(0)
	staleCount := 0
	for _, a := range accounts {
		txns, _, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{AccountID: a.ID, Limit: 500})
		var sum int64
		posted, pending := 0, 0
		for _, t := range txns {
			if t.Status == "pending" {
				pending++
			} else if t.Status == "posted" {
				posted++
				sum += t.AmountCents
			}
		}
		drift := a.CurrentBalanceCents - sum
		item := accountReconciliationItem{
			AccountID:            a.ID,
			AccountName:          a.Name,
			AccountType:          a.Type,
			ReportedBalanceCents: a.CurrentBalanceCents,
			LedgerSumCents:       sum,
			DriftCents:           drift,
			PostedCount:          posted,
			PendingCount:         pending,
		}
		if a.InstitutionName != nil {
			item.InstitutionName = *a.InstitutionName
		}
		if a.Provider != nil {
			item.Provider = *a.Provider
		}
		if a.ConnectionID != nil {
			if c, ok := connByID[*a.ConnectionID]; ok {
				item.ConnectionStatus = c.Status
				item.LastSyncedAt = c.LastSyncedAt
				if c.LastSyncedAt != nil {
					if ts, err := time.Parse(time.RFC3339, *c.LastSyncedAt); err == nil {
						hrs := math.Round(now.Sub(ts).Hours()*10) / 10
						item.StaleHours = hrs
						if hrs > 48 || c.Status != "healthy" {
							item.NeedsAttention = true
							staleCount++
						}
					}
				}
			}
		}
		absDrift := drift
		if absDrift < 0 {
			absDrift = -absDrift
		}
		if (a.Type == "depository" || a.Type == "credit") && absDrift >= 100 && posted > 0 {
			totalDrift += absDrift
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].NeedsAttention != items[j].NeedsAttention {
			return items[i].NeedsAttention
		}
		ai, aj := items[i].DriftCents, items[j].DriftCents
		if ai < 0 {
			ai = -ai
		}
		if aj < 0 {
			aj = -aj
		}
		return ai > aj
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":               items,
		"stale_connection_count": staleCount,
		"total_abs_drift_cents":  totalDrift,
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
