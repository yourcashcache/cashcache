package api

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/domain"
)

const (
	backupCooldown    = 30 * time.Second
	maxBackupFiles    = 30
	maxExportTxns     = 100000
	exportPageSize    = 500
	maxWebhookBytes   = 64 << 10
	webhookCooldown   = 30 * time.Second
	webhookMaxAgeSecs = 300
)

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"app":                "cashcache",
		"api_version":        "v1",
		"min_mobile_version": "0.1.0",
		"features": []string{
			"device_tokens",
			"passkeys",
			"push",
			"investments",
			"retirement",
			"plaid",
			"simplefin",
		},
	})
}

func setDownloadHeaders(w http.ResponseWriter, contentType, filename string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store, private")
	h.Set("Pragma", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Type", contentType)
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
}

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
	s.backupMu.Lock()
	if !s.lastBackupAt.IsZero() && time.Since(s.lastBackupAt) < backupCooldown {
		s.backupMu.Unlock()
		writeError(w, http.StatusTooManyRequests, "please wait before creating another backup")
		return
	}
	s.lastBackupAt = time.Now().UTC()
	s.backupMu.Unlock()

	dir := s.backupsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create backups directory")
		return
	}
	if entries, err := os.ReadDir(dir); err == nil {
		count := 0
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".db") {
				count++
			}
		}
		if count >= maxBackupFiles {
			writeError(w, http.StatusConflict, "maximum backup file count reached — remove old backups first")
			return
		}
	}
	name := fmt.Sprintf("cashcache-%s.db", time.Now().UTC().Format("2006-01-02T150405Z"))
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
	if user, ok := auth.UserFromContext(r.Context()); ok {
		s.auditLog(r, "backup.created", "actor_id", user.ID, "file", name)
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
	if user, ok := auth.UserFromContext(r.Context()); ok {
		s.auditLog(r, "backup.downloaded", "actor_id", user.ID, "file", name)
	}
	setDownloadHeaders(w, "application/octet-stream", name)
	http.ServeFile(w, r, full)
}

func (s *Server) listAllTransactionsForExport(ctx context.Context) ([]domain.Transaction, error) {
	out := make([]domain.Transaction, 0, exportPageSize)
	for offset := 0; offset < maxExportTxns; offset += exportPageSize {
		page, total, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			Limit:  exportPageSize,
			Offset: offset,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < exportPageSize || len(out) >= total {
			break
		}
	}
	return out, nil
}

// sanitizeCSVCell neutralizes spreadsheet formula injection triggers (=, +, -, @, tab, CR).
func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	check := strings.TrimLeft(s, " \t\r\n")
	if len(s) > 0 {
		switch s[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + s
		}
	}
	if len(check) > 0 {
		switch check[0] {
		case '=', '+', '-', '@':
			return "'" + s
		}
	}
	return s
}

func (s *Server) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export accounts")
		return
	}
	groups, err := s.store.ListGroupsWithCategories(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export categories")
		return
	}
	txns, err := s.listAllTransactionsForExport(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export transactions")
		return
	}
	recurringRules, err := s.store.ListRecurringRules(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export recurring rules")
		return
	}
	tags, err := s.store.ListTags(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export tags")
		return
	}
	rulesList, err := s.store.ListRules(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export rules")
		return
	}
	holdings, err := s.store.ListLatestHoldings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export holdings")
		return
	}
	snaps, err := s.store.ListAllBalanceSnapshots(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export balance snapshots")
		return
	}

	if user, ok := auth.UserFromContext(ctx); ok {
		s.auditLog(r, "export.json", "actor_id", user.ID)
	}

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

	filename := fmt.Sprintf("cashcache-export-%s.json", domain.TodayISO())
	setDownloadHeaders(w, "application/json", filename)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	txns, err := s.listAllTransactionsForExport(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export transactions")
		return
	}
	if user, ok := auth.UserFromContext(r.Context()); ok {
		s.auditLog(r, "export.csv", "actor_id", user.ID)
	}

	filename := fmt.Sprintf("cashcache-transactions-%s.csv", domain.TodayISO())
	setDownloadHeaders(w, "text/csv; charset=utf-8", filename)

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
		_ = cw.Write([]string{
			t.Date,
			sanitizeCSVCell(t.AccountName),
			sanitizeCSVCell(t.DisplayName),
			sanitizeCSVCell(merch),
			sanitizeCSVCell(cat),
			t.Type,
			t.Status,
			amt,
			t.Currency,
			sanitizeCSVCell(notes),
		})
	}
	cw.Flush()
}

func (s *Server) verifyPlaidWebhookJWT(ctx context.Context, jwtStr string, rawBody []byte) error {
	parts := strings.Split(strings.TrimSpace(jwtStr), ".")
	if len(parts) != 3 {
		return errors.New("malformed Plaid-Verification JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return errors.New("invalid JWT header encoding")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "ES256" || hdr.Kid == "" {
		return errors.New("unsupported Plaid-Verification JWT header")
	}

	pub, err := s.getPlaidJWK(ctx, hdr.Kid)
	if err != nil {
		return err
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return errors.New("invalid JWT signature")
	}
	signed := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signed))
	rInt := new(big.Int).SetBytes(sig[0:32])
	sInt := new(big.Int).SetBytes(sig[32:64])
	if !ecdsa.Verify(pub, digest[:], rInt, sInt) {
		return errors.New("invalid JWT signature")
	}

	claimBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return errors.New("invalid JWT payload encoding")
	}
	var claims struct {
		IAT               int64  `json:"iat"`
		RequestBodySHA256 string `json:"request_body_sha256"`
	}
	if err := json.Unmarshal(claimBytes, &claims); err != nil {
		return errors.New("invalid JWT claims")
	}
	if claims.IAT <= 0 || time.Now().UTC().Unix()-claims.IAT > webhookMaxAgeSecs || claims.IAT-time.Now().UTC().Unix() > 60 {
		return errors.New("webhook JWT expired")
	}
	bodySum := sha256.Sum256(rawBody)
	expectedHex := hex.EncodeToString(bodySum[:])
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(claims.RequestBodySHA256)), []byte(expectedHex)) != 1 {
		return errors.New("webhook body hash mismatch")
	}
	return nil
}

func (s *Server) getPlaidJWK(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	s.webhookMu.Lock()
	if cached, ok := s.plaidJWKs[kid]; ok && time.Since(cached.fetchedAt) < 24*time.Hour && !cached.expired {
		pub := cached.pub
		s.webhookMu.Unlock()
		return pub, nil
	}
	s.webhookMu.Unlock()

	jwk, err := s.sync.GetPlaidWebhookVerificationKey(ctx, kid)
	if err != nil || jwk == nil {
		return nil, errors.New("failed fetching Plaid webhook verification key")
	}
	if jwk.ExpiredAt != nil && *jwk.ExpiredAt <= time.Now().UTC().Unix() {
		return nil, errors.New("Plaid webhook verification key expired")
	}
	if jwk.Alg != "ES256" || jwk.Crv != "P-256" || jwk.Kty != "EC" {
		return nil, errors.New("unexpected Plaid JWK algorithm")
	}
	xb, errX := base64.RawURLEncoding.DecodeString(jwk.X)
	yb, errY := base64.RawURLEncoding.DecodeString(jwk.Y)
	if errX != nil || errY != nil || len(xb) == 0 || len(xb) > 32 || len(yb) == 0 || len(yb) > 32 {
		return nil, errors.New("invalid Plaid JWK coordinates")
	}
	uncompressed := make([]byte, 65)
	uncompressed[0] = 0x04
	copy(uncompressed[33-len(xb):33], xb)
	copy(uncompressed[65-len(yb):65], yb)
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
	if err != nil {
		return nil, errors.New("invalid Plaid JWK public key point")
	}

	s.webhookMu.Lock()
	if s.plaidJWKs == nil {
		s.plaidJWKs = make(map[string]cachedPlaidJWK)
	}
	if len(s.plaidJWKs) > 32 {
		clear(s.plaidJWKs)
	}
	s.plaidJWKs[kid] = cachedPlaidJWK{pub: pub, fetchedAt: time.Now().UTC()}
	s.webhookMu.Unlock()
	return pub, nil
}

func (s *Server) handlePlaidWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "webhook payload too large")
		return
	}

	expectedSecret := s.plaidWebhookSecret.Reveal()
	switch {
	case expectedSecret != "":
		// Header-only shared secret (query parameter removed to prevent access-log leakage).
		provided := strings.TrimSpace(r.Header.Get("X-Webhook-Secret"))
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expectedSecret)) != 1 {
			s.auditLog(r, "webhook.plaid_rejected", "reason", "bad_secret")
			writeError(w, http.StatusUnauthorized, "invalid webhook secret")
			return
		}
	case s.sync != nil && s.sync.PlaidConfigured():
		jwtHeader := strings.TrimSpace(r.Header.Get("Plaid-Verification"))
		if jwtHeader == "" {
			writeError(w, http.StatusUnauthorized, "missing Plaid-Verification header")
			return
		}
		if err := s.verifyPlaidWebhookJWT(r.Context(), jwtHeader, rawBody); err != nil {
			s.auditLog(r, "webhook.plaid_rejected", "reason", "jwt_invalid")
			writeError(w, http.StatusUnauthorized, "invalid Plaid webhook signature")
			return
		}
	default:
		// Fail closed when neither webhook secret nor Plaid credentials are configured.
		writeError(w, http.StatusServiceUnavailable, "webhook authentication not configured")
		return
	}

	var body struct {
		WebhookType string `json:"webhook_type"`
		WebhookCode string `json:"webhook_code"`
		ItemID      string `json:"item_id"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook JSON")
		return
	}

	switch strings.ToUpper(body.WebhookType) {
	case "TRANSACTIONS", "HOLDINGS", "INVESTMENTS_TRANSACTIONS", "ITEM":
		if s.sync != nil {
			s.webhookMu.Lock()
			shouldRun := !s.webhookRunning && (s.webhookLastSync.IsZero() || time.Since(s.webhookLastSync) >= webhookCooldown)
			if shouldRun {
				s.webhookRunning = true
				s.webhookLastSync = time.Now().UTC()
			}
			s.webhookMu.Unlock()
			if shouldRun {
				go func() {
					defer func() {
						s.webhookMu.Lock()
						s.webhookRunning = false
						s.webhookMu.Unlock()
					}()
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					defer cancel()
					_ = s.sync.SyncAllPlaidActive(ctx)
				}()
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]bool{"received": true})
}
