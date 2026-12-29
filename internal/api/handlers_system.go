package api

import (
	"context"
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"money/internal/domain"
)

func (s *Server) backupsDir() string {
	base := s.dataDir
	if base == "" {
		base = "./data"
	}
	return filepath.Join(base, "backups")
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	engine := s.store.Engine()
	dir := s.backupsDir()
	entries, err := os.ReadDir(dir)
	backups := make([]domain.BackupInfo, 0)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
				continue
			}
			info, iErr := e.Info()
			if iErr != nil {
				continue
			}
			backups = append(backups, domain.BackupInfo{
				Name:      e.Name(),
				SizeBytes: info.Size(),
				CreatedAt: info.ModTime().UTC().Format(time.RFC3339),
			})
		}
		sort.Slice(backups, func(i, j int) bool { return backups[i].Name > backups[j].Name })
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"engine":  engine,
		"backups": backups,
	})
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	if s.store.Engine() != "sqlite" {
		writeError(w, http.StatusBadRequest, "in-app file backups are only supported for SQLite; use pg_dump for PostgreSQL")
		return
	}
	dir := s.backupsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create backups directory")
		return
	}
	name := fmt.Sprintf("money-%s.db", time.Now().UTC().Format("2006-01-02T150405Z"))
	dest := filepath.Join(dir, name)
	if err := s.store.BackupToFile(r.Context(), dest); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create backup")
		return
	}
	info, err := os.Stat(dest)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to stat backup file")
		return
	}
	writeJSON(w, http.StatusCreated, domain.BackupInfo{
		Name:      name,
		SizeBytes: info.Size(),
		CreatedAt: info.ModTime().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if name == "" || filepath.Base(name) != name || !strings.HasSuffix(name, ".db") || strings.Contains(name, "..") {
		writeError(w, http.StatusBadRequest, "invalid backup filename")
		return
	}
	full := filepath.Join(s.backupsDir(), name)
	if _, err := os.Stat(full); err != nil {
		writeError(w, http.StatusNotFound, "backup not found")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, full)
}

func (s *Server) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, _ := s.store.ListAccounts(ctx)
	groups, _ := s.store.ListGroupsWithCategories(ctx)
	txns, _, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{Limit: 100000})
	recurringRules, _ := s.store.ListRecurringRules(ctx)
	tags, _ := s.store.ListTags(ctx)
	rulesList, _ := s.store.ListRules(ctx)
	holdings, _ := s.store.ListLatestHoldings(ctx)
	snaps, _ := s.store.ListAllBalanceSnapshots(ctx)

	payload := map[string]any{
		"exported_at":       domain.NowUTC(),
		"engine":            s.store.Engine(),
		"accounts":          accounts,
		"category_groups":   groups,
		"transactions":      txns,
		"recurring_rules":   recurringRules,
		"tags":              tags,
		"rules":             rulesList,
		"holdings":          holdings,
		"balance_snapshots": snaps,
	}

	filename := fmt.Sprintf("money-export-%s.json", domain.TodayISO())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	txns, _, err := s.store.ListTransactions(r.Context(), domain.TransactionFilter{Limit: 100000})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export transactions")
		return
	}

	filename := fmt.Sprintf("money-transactions-%s.csv", domain.TodayISO())
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Date", "Account", "Description", "Merchant", "Category", "Type", "Status", "Amount", "Currency", "Notes"})
	for _, t := range txns {
		merch, cat, notes := "", "", ""
		if t.MerchantName != nil {
			merch = *t.MerchantName
		}
		if t.CategoryName != nil {
			cat = *t.CategoryName
		}
		if t.Notes != nil {
			notes = *t.Notes
		}
		amt := fmt.Sprintf("%.2f", float64(t.AmountCents)/100.0)
		_ = cw.Write([]string{t.Date, t.AccountName, t.DisplayName, merch, cat, t.Type, t.Status, amt, t.Currency, notes})
	}
	cw.Flush()
}

func (s *Server) handlePlaidWebhook(w http.ResponseWriter, r *http.Request) {
	if expected := s.plaidWebhookSecret.Reveal(); expected != "" {
		provided := strings.TrimSpace(r.Header.Get("X-Webhook-Secret"))
		if provided == "" {
			provided = strings.TrimSpace(r.URL.Query().Get("secret"))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid webhook secret")
			return
		}
	}

	var body struct {
		WebhookType string `json:"webhook_type"`
		WebhookCode string `json:"webhook_code"`
		ItemID      string `json:"item_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch strings.ToUpper(body.WebhookType) {
	case "TRANSACTIONS", "HOLDINGS", "INVESTMENTS_TRANSACTIONS", "ITEM":
		if s.sync != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				_ = s.sync.SyncAllActive(ctx)
			}()
		}
	}

	writeJSON(w, http.StatusOK, map[string]bool{"received": true})
}
