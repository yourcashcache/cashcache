package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"cashcache/internal/api"
	"cashcache/internal/auth"
	"cashcache/internal/config"
	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/healthcare"
	"cashcache/internal/icons"
	"cashcache/internal/marketdata"
	"cashcache/internal/mortgage"
	"cashcache/internal/providers/plaid"
	"cashcache/internal/providers/rentcast"
	"cashcache/internal/providers/simplefin"
	"cashcache/internal/push"
	"cashcache/internal/recurring"
	"cashcache/internal/store"
	"cashcache/internal/store/postgres"
	"cashcache/internal/store/sqlite"
	syncsvc "cashcache/internal/sync"
	"cashcache/web"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run HTTP healthcheck against local server and exit")
	rotateKEK := flag.Bool("rotate-kek", false, "re-wrap all per-user DEKs from current master key to -new-key-file and exit")
	newKeyFile := flag.String("new-key-file", "", "path to file containing the new 32-byte hex/base64 master key for -rotate-kek")
	syncConnID := flag.String("sync-connection", "", "run a one-shot sync for the specified connection ID and exit")
	syncFullHistory := flag.Bool("full-history", false, "replay full available history when used with -sync-connection")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load(logger)
	if err != nil {
		logger.Error("configuration error", "error", err)
		os.Exit(1)
	}

	cipher, err := crypto.NewCipher(cfg.EncryptionKey)
	clear(cfg.EncryptionKey)
	if err != nil {
		logger.Error("failed initializing encryption cipher", "error", err)
		os.Exit(1)
	}

	var st store.Store
	if strings.HasPrefix(cfg.DatabaseURL, "postgres://") || strings.HasPrefix(cfg.DatabaseURL, "postgresql://") {
		logger.Info("connecting to PostgreSQL database")
		st, err = postgres.Open(cfg.DatabaseURL)
	} else {
		st, err = sqlite.Open(cfg.DatabaseURL)
	}
	if err != nil {
		logger.Error("failed opening database", "error", err)
		os.Exit(1)
	}
	defer func() { _ = st.Close() }()

	if *rotateKEK {
		if strings.TrimSpace(*newKeyFile) == "" {
			logger.Error("-new-key-file is required with -rotate-kek")
			os.Exit(1)
		}
		rawNew, err := os.ReadFile(strings.TrimSpace(*newKeyFile))
		if err != nil {
			logger.Error("failed reading new key file", "error", err)
			os.Exit(1)
		}
		newKey, err := config.ParseKey(strings.TrimSpace(string(rawNew)))
		clear(rawNew)
		if err != nil {
			logger.Error("invalid new master key", "error", err)
			os.Exit(1)
		}
		newCipher, err := crypto.NewCipher(newKey)
		clear(newKey)
		if err != nil {
			logger.Error("failed initializing new cipher", "error", err)
			os.Exit(1)
		}
		rotated, err := rotateMasterKEK(context.Background(), st, cipher, newCipher)
		if err != nil {
			logger.Error("KEK rotation failed", "error", err)
			os.Exit(1)
		}
		logger.Info("master KEK rotation complete", "users_rotated", rotated)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := st.SeedDefaultCategories(ctx); err != nil {
		logger.Error("failed seeding default categories", "error", err)
		os.Exit(1)
	}

	if targetConnID := strings.TrimSpace(*syncConnID); targetConnID != "" {
		sfinClient := simplefin.NewClient()
		plaidClient := plaid.NewClient(cfg.PlaidClientID, cfg.PlaidSecret, cfg.PlaidEnv, cfg.PlaidRedirectURI)
		plaidClient.WebhookURL = cfg.PlaidWebhookURL
		syncSvc := syncsvc.NewService(st, cipher, sfinClient, plaidClient, logger)
		iconSvc := icons.NewService(st, logger)
		syncSvc.SetIconService(iconSvc)
		pushSvc := push.NewService(st, cipher, cfg.VAPIDSubject, logger)
		syncSvc.SetPushService(pushSvc)

		run, err := syncSvc.SyncConnectionWithOptions(ctx, targetConnID, *syncFullHistory)
		if err != nil {
			logger.Error("one-shot connection sync failed", "connection_id", targetConnID, "error", err)
			os.Exit(1)
		}
		errMsg := ""
		if run != nil && run.ErrorMessage != nil {
			errMsg = *run.ErrorMessage
		}
		logger.Info("one-shot connection sync complete",
			"connection_id", targetConnID,
			"status", run.Status,
			"added", run.AddedCount,
			"updated", run.UpdatedCount,
			"removed", run.RemovedCount,
			"error_message", errMsg,
		)
		if run.Status != "success" {
			os.Exit(1)
		}
		return
	}

	// Process any due auto-posting recurring rules at startup and hourly thereafter.
	if posted, err := recurring.ProcessDueAutoPosts(ctx, st, domain.TodayISO(), logger); err != nil {
		logger.Warn("startup recurring auto-post error", "error", err)
	} else if posted > 0 {
		logger.Info("auto-posted recurring transactions", "count", posted)
	}

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if posted, err := recurring.ProcessDueAutoPosts(ctx, st, domain.TodayISO(), logger); err != nil {
					logger.Warn("scheduled recurring auto-post error", "error", err)
				} else if posted > 0 {
					logger.Info("auto-posted recurring transactions", "count", posted)
				}
			}
		}
	}()

	distFS, err := fs.Sub(web.DistFS, "dist")
	if err != nil {
		logger.Error("failed loading embedded frontend assets", "error", err)
		os.Exit(1)
	}

	sfinClient := simplefin.NewClient()
	plaidClient := plaid.NewClient(cfg.PlaidClientID, cfg.PlaidSecret, cfg.PlaidEnv, cfg.PlaidRedirectURI)
	plaidClient.WebhookURL = cfg.PlaidWebhookURL
	syncSvc := syncsvc.NewService(st, cipher, sfinClient, plaidClient, logger)
	iconSvc := icons.NewService(st, logger)
	syncSvc.SetIconService(iconSvc)
	pushSvc := push.NewService(st, cipher, cfg.VAPIDSubject, logger)
	syncSvc.SetPushService(pushSvc)

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		pCount := syncSvc.RefreshPlaidConnectionIcons(ctx, false)
		dCount := iconSvc.BackfillAndRefresh(ctx, false)
		if pCount+dCount > 0 {
			logger.Info("refreshed institution icons", "plaid", pCount, "domain", dCount)
		}
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				syncSvc.RefreshPlaidConnectionIcons(ctx, false)
				iconSvc.BackfillAndRefresh(ctx, false)
			}
		}
	}()

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		pushSvc.RunScheduledChecks(ctx)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pushSvc.RunScheduledChecks(ctx)
			}
		}
	}()

	// Optional scheduled Credit Card Rewards catalog auto-sync (off by default; owner-configured in Settings)
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(45 * time.Second):
		}
		if _, err := api.RunCardRewardsCatalogAutoSyncIfDue(ctx, st, logger); err != nil {
			logger.Warn("startup card rewards catalog auto-sync error", "error", err)
		}
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := api.RunCardRewardsCatalogAutoSyncIfDue(ctx, st, logger); err != nil {
					logger.Warn("scheduled card rewards catalog auto-sync error", "error", err)
				}
			}
		}
	}()

	if cfg.SyncIntervalHours > 0 {
		go func() {
			interval := time.Duration(cfg.SyncIntervalHours) * time.Hour
			select {
			case <-ctx.Done():
				return
			case <-time.After(20 * time.Second):
			}
			if err := syncSvc.SyncAllDueWithInterval(ctx, interval); err != nil {
				logger.Warn("startup provider sync error", "error", err)
			}
			checkInterval := min(30*time.Minute, interval)
			ticker := time.NewTicker(checkInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := syncSvc.SyncAllDueWithInterval(ctx, interval); err != nil {
						logger.Warn("scheduled provider sync error", "error", err)
					}
				}
			}
		}()
	}

	// Scheduled daily SQLite online backup (VACUUM INTO) with retention pruning
	if st.Engine() == "sqlite" && cfg.BackupRetentionDays > 0 {
		go func() {
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					runScheduledBackup(ctx, st, cfg.DataDir, cfg.BackupRetentionDays, logger)
				}
			}
		}()
	}

	// Periodically prune expired sessions from the database.
	go func() {
		_ = st.DeleteExpiredSessions(ctx, domain.NowUTC())
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := st.DeleteExpiredSessions(ctx, domain.NowUTC()); err != nil {
					logger.Warn("expired session cleanup error", "error", err)
				}
			}
		}
	}()

	authSvc := auth.NewService(st, cfg.CookieSecure, cfg.AuthTrustedHeader)
	authSvc.SetCipher(cipher)
	authSvc.SetTrustedProxies(cfg.TrustedProxyCIDRs, cfg.TrustedProxyExplicit)
	authSvc.SetWebAuthnConfig(cfg.WebAuthnRPID, cfg.WebAuthnAllowedOrigins)
	rentcastClient := rentcast.NewClient(cfg.RentCastAPIKey)
	if rentcastClient.IsConfigured() {
		go func() {
			refreshDuePropertyValuations(ctx, st, rentcastClient, logger)
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					refreshDuePropertyValuations(ctx, st, rentcastClient, logger)
				}
			}
		}()
	}
	marketSvc := marketdata.NewService(st, logger, cfg.MarketDataEnabled)
	if cfg.MarketDataEnabled && cfg.MarketDataIntervalHours > 0 {
		go func() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
			if res, err := marketSvc.RefreshPortfolioAndBenchmarks(ctx, false); err != nil {
				logger.Warn("startup market quote refresh failed", "error", err)
			} else if res.RefreshedSymbols > 0 {
				logger.Info("refreshed market quotes",
					"symbols", res.RefreshedSymbols,
					"updated_holdings", res.UpdatedHoldings,
					"updated_accounts", res.UpdatedAccounts,
				)
			}
			ticker := time.NewTicker(time.Duration(cfg.MarketDataIntervalHours) * time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if res, err := marketSvc.RefreshPortfolioAndBenchmarks(ctx, false); err != nil {
						logger.Warn("scheduled market quote refresh failed", "error", err)
					} else if res.RefreshedSymbols > 0 {
						logger.Info("scheduled market quotes refreshed",
							"symbols", res.RefreshedSymbols,
							"updated_holdings", res.UpdatedHoldings,
							"updated_accounts", res.UpdatedAccounts,
						)
					}
				}
			}
		}()
	}

	hcSvc := healthcare.NewService(st, cipher, cfg.CMSMarketplaceAPIKey, logger)
	apiSrv := api.NewServer(st, authSvc, syncSvc, logger, distFS, api.ServerOptions{
		Cipher:             cipher,
		DataDir:            cfg.DataDir,
		CookieSecure:       cfg.CookieSecure,
		TrustedProxyCIDRs:  cfg.TrustedProxyCIDRs,
		PlaidWebhookSecret: cfg.PlaidWebhookSecret,
		RentCast:           rentcastClient,
		Push:               pushSvc,
		Icons:              iconSvc,
		Mortgage:           mortgage.NewService(st, logger),
		MarketData:         marketSvc,
		Healthcare:         hcSvc,
	})

	httpSrv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("server listening", "addr", httpSrv.Addr, "env", cfg.AppEnv)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown error", "error", err)
	}
}

func refreshDuePropertyValuations(ctx context.Context, st store.Store, rc *rentcast.Client, logger *slog.Logger) {
	if rc == nil || !rc.IsConfigured() {
		return
	}
	accounts, err := st.ListAccounts(ctx)
	if err != nil {
		logger.Warn("failed listing accounts for property valuation refresh", "error", err)
		return
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -30)
	for _, a := range accounts {
		if a.ValuationProvider == nil || *a.ValuationProvider != "rentcast" {
			continue
		}
		if a.PropertyAddress == nil || strings.TrimSpace(*a.PropertyAddress) == "" {
			continue
		}
		if a.LastValuationAt != nil && *a.LastValuationAt != "" {
			if t, err := time.Parse(time.RFC3339, *a.LastValuationAt); err == nil && t.After(cutoff) {
				continue
			}
		}
		val, err := rc.GetValuation(ctx, *a.PropertyAddress)
		if err != nil {
			logger.Warn("scheduled RentCast valuation refresh failed", "account_id", a.ID, "error", err)
			continue
		}
		if _, err := st.RecordPropertyValuation(ctx, a.ID, domain.TodayISO(), val.PriceCents, val.PriceLowCents, val.PriceHighCents, "rentcast", val.EvaluatedAt); err != nil {
			logger.Warn("failed saving scheduled property valuation", "account_id", a.ID, "error", err)
		} else {
			logger.Info("refreshed property valuation", "account_id", a.ID, "value_cents", val.PriceCents)
		}
	}
}

func rotateMasterKEK(ctx context.Context, st store.Store, oldMaster, newMaster *crypto.Cipher) (int, error) {
	users, err := st.ListUsers(ctx)
	if err != nil {
		return 0, fmt.Errorf("list users: %w", err)
	}
	var plan store.KEKRotationPlan
	userByID := make(map[string]domain.User, len(users))
	rewrappedDEKByUser := make(map[string]string, len(users))

	for _, u := range users {
		userByID[u.ID] = u
		if u.EncryptedDEK == nil || *u.EncryptedDEK == "" {
			continue
		}
		rewrapped, err := crypto.RewrapUserDEK(oldMaster, newMaster, u.ID, *u.EncryptedDEK)
		if err != nil {
			return 0, fmt.Errorf("rewrap DEK for user %q: %w", u.Username, err)
		}
		nextVer := u.DEKVersion + 1
		if nextVer <= 1 {
			nextVer = 2
		}
		rewrappedDEKByUser[u.ID] = rewrapped
		upd := store.KEKRotationUserUpdate{
			UserID:       u.ID,
			EncryptedDEK: rewrapped,
			DEKVersion:   nextVer,
		}
		// Migrate any legacy non-envelope TOTP ciphertext under the user's DEK.
		if u.TOTPSecretEncrypted != nil && *u.TOTPSecretEncrypted != "" && !strings.HasPrefix(*u.TOTPSecretEncrypted, crypto.EnvelopePrefix) {
			plain, err := oldMaster.Decrypt(*u.TOTPSecretEncrypted)
			if err != nil {
				return 0, fmt.Errorf("decrypt legacy TOTP for user %q: %w", u.Username, err)
			}
			enc, err := crypto.EncryptForUser(newMaster, u.ID, rewrapped, crypto.PurposeTOTP, u.ID, plain)
			if err != nil {
				return 0, fmt.Errorf("re-encrypt legacy TOTP for user %q: %w", u.Username, err)
			}
			upd.TOTPSecretEncrypted = &enc
		}
		plan.Users = append(plan.Users, upd)
	}

	// Migrate any legacy non-envelope provider connection credentials.
	conns, err := st.ListConnections(ctx)
	if err != nil {
		return 0, fmt.Errorf("list connections: %w", err)
	}
	for _, c := range conns {
		if c.EncryptedCredentials == "" || strings.HasPrefix(c.EncryptedCredentials, crypto.EnvelopePrefix) {
			continue
		}
		plain, err := oldMaster.DecryptSystem("provider-credentials", c.ID, c.EncryptedCredentials)
		if err != nil {
			return 0, fmt.Errorf("decrypt legacy credentials for connection %s: %w", c.ID, err)
		}
		var newEnc string
		if c.OwnerUserID != nil && rewrappedDEKByUser[*c.OwnerUserID] != "" {
			newEnc, err = crypto.EncryptForUser(newMaster, *c.OwnerUserID, rewrappedDEKByUser[*c.OwnerUserID], crypto.PurposeProviderCredentials, c.ID, plain)
		} else {
			newEnc, err = newMaster.EncryptSystem("provider-credentials", c.ID, plain)
		}
		if err != nil {
			return 0, fmt.Errorf("re-encrypt legacy credentials for connection %s: %w", c.ID, err)
		}
		plan.Connections = append(plan.Connections, store.KEKRotationConnectionUpdate{
			ConnectionID:         c.ID,
			EncryptedCredentials: newEnc,
		})
	}

	// Re-encrypt VAPID keys under the new system subkey.
	if rawVAPID, err := st.GetAppSetting(ctx, "vapid_keys"); err == nil && strings.TrimSpace(rawVAPID) != "" {
		rotatedVAPID, err := push.ReencryptVAPIDSetting(oldMaster, newMaster, rawVAPID)
		if err != nil {
			return 0, fmt.Errorf("rotate vapid_keys: %w", err)
		}
		plan.VAPIDJSON = &rotatedVAPID
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return 0, fmt.Errorf("load vapid_keys: %w", err)
	}

	// Re-encrypt UI-saved CMS Marketplace API key under the new system subkey.
	if rawCMS, err := st.GetAppSetting(ctx, healthcare.SettingCMSAPIKey); err == nil && strings.TrimSpace(rawCMS) != "" {
		rotatedCMS, err := healthcare.ReencryptAPIKeySetting(oldMaster, newMaster, rawCMS)
		if err != nil {
			return 0, fmt.Errorf("rotate %s: %w", healthcare.SettingCMSAPIKey, err)
		}
		plan.CMSAPIKeyJSON = &rotatedCMS
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return 0, fmt.Errorf("load %s: %w", healthcare.SettingCMSAPIKey, err)
	}

	// Re-encrypt all Web Push subscription keys under the new system subkey.
	subs, err := st.ListAllPushSubscriptions(ctx)
	if err != nil {
		return 0, fmt.Errorf("list push subscriptions: %w", err)
	}
	for _, sub := range subs {
		recID := push.PushRecordID(sub.UserID, sub.Endpoint)
		p256dh, err := oldMaster.DecryptSystem("push-p256dh", recID, sub.P256DHEncrypted)
		if err != nil {
			return 0, fmt.Errorf("decrypt push p256dh for %s: %w", sub.ID, err)
		}
		authSecret, err := oldMaster.DecryptSystem("push-auth", recID, sub.AuthEncrypted)
		if err != nil {
			return 0, fmt.Errorf("decrypt push auth for %s: %w", sub.ID, err)
		}
		newP256, err := newMaster.EncryptSystem("push-p256dh", recID, p256dh)
		if err != nil {
			return 0, fmt.Errorf("re-encrypt push p256dh for %s: %w", sub.ID, err)
		}
		newAuth, err := newMaster.EncryptSystem("push-auth", recID, authSecret)
		if err != nil {
			return 0, fmt.Errorf("re-encrypt push auth for %s: %w", sub.ID, err)
		}
		plan.PushSubs = append(plan.PushSubs, store.KEKRotationPushUpdate{
			ID:              sub.ID,
			P256DHEncrypted: newP256,
			AuthEncrypted:   newAuth,
		})
	}

	if err := st.ApplyKEKRotation(ctx, plan); err != nil {
		return 0, fmt.Errorf("commit KEK rotation: %w", err)
	}
	return len(plan.Users), nil
}

func runHealthcheck() int {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/api/v1/health", port))
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck returned status %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

func runScheduledBackup(ctx context.Context, st store.Store, dataDir string, retentionDays int, logger *slog.Logger) {
	dir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		logger.Warn("failed creating backup dir", "error", err)
		return
	}
	name := fmt.Sprintf("cashcache-%s.db", time.Now().UTC().Format("2006-01-02"))
	dest := filepath.Join(dir, name)
	if err := st.BackupToFile(ctx, dest); err != nil {
		logger.Warn("scheduled backup failed", "error", err)
		return
	}
	logger.Info("created scheduled SQLite backup", "file", name)

	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().UTC().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
