package syncsvc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"cashcache/internal/categorizer"
	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/icons"
	"cashcache/internal/providers"
	"cashcache/internal/providers/plaid"
	"cashcache/internal/providers/simplefin"
	"cashcache/internal/push"
	"cashcache/internal/recurring"
	"cashcache/internal/rules"
	"cashcache/internal/store"
)

// ErrSyncInProgress is returned when a sync is already running for the requested connection.
var ErrSyncInProgress = errors.New("sync already in progress for this connection")

// ErrSyncPaused is returned when a sync is requested for a paused connection.
var ErrSyncPaused = errors.New("sync is paused for this connection")

// Service orchestrates provider linking, encrypted credential storage, syncing, and reconciliation.
type Service struct {
	store     store.Store
	cipher    *crypto.Cipher
	simplefin *simplefin.Client
	plaid     *plaid.Client
	push      *push.Service
	icons     *icons.Service
	logger    *slog.Logger

	mu          sync.Mutex
	inFlight    map[string]bool
	lastAttempt map[string]time.Time
}

// NewService constructs a sync Service.
func NewService(st store.Store, cipher *crypto.Cipher, sfin *simplefin.Client, plaidClient *plaid.Client, logger *slog.Logger) *Service {
	return &Service{
		store:       st,
		cipher:      cipher,
		simplefin:   sfin,
		plaid:       plaidClient,
		logger:      logger,
		inFlight:    make(map[string]bool),
		lastAttempt: make(map[string]time.Time),
	}
}

func (s *Service) PlaidConfigured() bool {
	return s.plaid != nil && s.plaid.IsConfigured()
}

func (s *Service) PlaidEnv() string {
	if s.plaid == nil {
		return "sandbox"
	}
	return s.plaid.Env
}

func (s *Service) PlaidRedirectURI() string {
	if s.plaid == nil {
		return ""
	}
	return s.plaid.RedirectURI
}

// SetPushService attaches an optional Web Push notification dispatcher for post-sync alerts.
func (s *Service) SetPushService(p *push.Service) {
	s.push = p
}

// SetIconService attaches an optional server-side institution icon downloader & cache.
func (s *Service) SetIconService(ic *icons.Service) {
	s.icons = ic
}

// RefreshPlaidConnectionIcons fetches official Plaid logos for existing Plaid connections without resyncing transactions.
func (s *Service) RefreshPlaidConnectionIcons(ctx context.Context, force bool) int {
	if s.icons == nil || !s.PlaidConfigured() {
		return 0
	}
	conns, err := s.store.ListConnections(ctx)
	if err != nil {
		return 0
	}
	updated := 0
	for _, c := range conns {
		if c.Provider != "plaid" {
			continue
		}
		if !force && c.IconKey != nil && strings.HasPrefix(*c.IconKey, "plaid_") {
			continue
		}
		creds, err := s.decryptConnectionCreds(ctx, &c)
		if err != nil {
			continue
		}
		inst, err := s.plaid.FetchInstitution(ctx, creds)
		if err != nil || inst == nil {
			continue
		}
		if s.applyInstitutionMetadata(ctx, c.ID, inst, force) {
			updated++
		}
	}
	return updated
}

func (s *Service) applyInstitutionMetadata(ctx context.Context, connID string, inst *providers.ProviderInstitution, force bool) bool {
	if inst == nil || s.icons == nil {
		return false
	}
	normDom := icons.NormalizeDomain(inst.Domain)
	var iconKey string
	if inst.LogoPNG != "" && inst.ID != "" {
		if k, err := s.icons.SavePlaidLogo(ctx, inst.ID, inst.Name, normDom, inst.PrimaryColor, inst.LogoPNG); err == nil {
			iconKey = k
		}
	}
	if iconKey == "" && normDom != "" {
		if k, err := s.icons.EnsureDomainIcon(ctx, normDom, inst.Name, inst.PrimaryColor, force); err == nil {
			iconKey = k
		}
	}
	var idPtr, domPtr, keyPtr, colorPtr *string
	if inst.ID != "" {
		v := inst.ID
		idPtr = &v
	}
	if normDom != "" {
		domPtr = &normDom
	}
	if iconKey != "" {
		keyPtr = &iconKey
	}
	if inst.PrimaryColor != "" {
		v := inst.PrimaryColor
		colorPtr = &v
	}
	if idPtr == nil && domPtr == nil && keyPtr == nil && colorPtr == nil {
		return false
	}
	return s.store.UpdateConnectionInstitution(ctx, connID, idPtr, domPtr, keyPtr, colorPtr) == nil
}

func (s *Service) ensureUserDEK(ctx context.Context, user *domain.User) (string, error) {
	if user.EncryptedDEK != nil && *user.EncryptedDEK != "" {
		return *user.EncryptedDEK, nil
	}
	dek, err := crypto.GenerateDEK()
	if err != nil {
		return "", err
	}
	defer clear(dek)
	wrapped, err := crypto.WrapUserDEK(s.cipher, user.ID, dek)
	if err != nil {
		return "", err
	}
	if err := s.store.UpdateUserDEK(ctx, user.ID, wrapped, 1); err != nil {
		return "", err
	}
	user.EncryptedDEK = &wrapped
	user.DEKVersion = 1
	return wrapped, nil
}

func (s *Service) encryptConnectionCreds(ctx context.Context, ownerUserID, connID, plaintext string) (string, error) {
	if ownerUserID == "" {
		return s.cipher.Encrypt(plaintext)
	}
	user, err := s.store.GetUserByID(ctx, ownerUserID)
	if err != nil {
		return "", fmt.Errorf("load connection owner: %w", err)
	}
	wrappedDEK, err := s.ensureUserDEK(ctx, user)
	if err != nil {
		return "", fmt.Errorf("ensure owner DEK: %w", err)
	}
	return crypto.EncryptForUser(s.cipher, user.ID, wrappedDEK, crypto.PurposeProviderCredentials, connID, plaintext)
}

func (s *Service) decryptConnectionCreds(ctx context.Context, conn *domain.ProviderConnection) (string, error) {
	if !strings.HasPrefix(conn.EncryptedCredentials, crypto.EnvelopePrefix) {
		return s.cipher.DecryptSystem("provider-credentials", conn.ID, conn.EncryptedCredentials)
	}
	if conn.OwnerUserID == nil || *conn.OwnerUserID == "" {
		return "", errors.New("envelope-encrypted connection missing owner_user_id")
	}
	user, err := s.store.GetUserByID(ctx, *conn.OwnerUserID)
	if err != nil {
		return "", fmt.Errorf("load connection owner: %w", err)
	}
	if user.EncryptedDEK == nil || *user.EncryptedDEK == "" {
		return "", errors.New("connection owner is missing wrapped DEK")
	}
	return crypto.DecryptForUser(s.cipher, user.ID, *user.EncryptedDEK, crypto.PurposeProviderCredentials, conn.ID, conn.EncryptedCredentials)
}

// ConnectSimpleFIN claims a one-time setup token, encrypts the returned Access URL under ownerUserID's DEK, and runs an initial sync.
func (s *Service) ConnectSimpleFIN(ctx context.Context, ownerUserID, setupToken, label string) (*domain.ProviderConnection, *domain.SyncRun, error) {
	accessURL, err := s.simplefin.ClaimSetupToken(ctx, setupToken)
	if err != nil {
		return nil, nil, err
	}
	connID := domain.NewID()
	enc, err := s.encryptConnectionCreds(ctx, ownerUserID, connID, accessURL.Reveal())
	if err != nil {
		return nil, nil, fmt.Errorf("encrypt SimpleFIN credentials: %w", err)
	}
	name := strings.TrimSpace(label)
	if name == "" {
		name = "SimpleFIN Bridge"
	}

	var ownerPtr *string
	if ownerUserID != "" {
		oid := ownerUserID
		ownerPtr = &oid
	}
	conn := &domain.ProviderConnection{
		ID:                   connID,
		OwnerUserID:          ownerPtr,
		Provider:             "simplefin",
		InstitutionName:      name,
		EncryptedCredentials: enc,
		Status:               "healthy",
		CreatedAt:            domain.NowUTC(),
	}
	if err := s.store.CreateConnection(ctx, conn); err != nil {
		return nil, nil, err
	}

	run, _ := s.SyncConnection(ctx, conn.ID)
	updated, err := s.store.GetConnection(ctx, conn.ID)
	if err == nil {
		conn = updated
	}
	return conn, run, nil
}

// CreatePlaidLinkToken requests a Plaid Link token for initial connect or Update Mode (when connectionID != "").
func (s *Service) CreatePlaidLinkToken(ctx context.Context, userID, connectionID string) (string, error) {
	if !s.PlaidConfigured() {
		return "", errors.New("Plaid is not configured on this server")
	}
	var accessToken string
	if connectionID != "" {
		conn, err := s.store.GetConnection(ctx, connectionID)
		if err != nil {
			return "", err
		}
		if conn.Provider != "plaid" {
			return "", errors.New("connection is not a Plaid connection")
		}
		decrypted, err := s.decryptConnectionCreds(ctx, conn)
		if err != nil {
			return "", errors.New("failed decrypting Plaid credentials")
		}
		accessToken = decrypted
	}
	return s.plaid.CreateLinkToken(ctx, userID, accessToken)
}

// ConnectPlaid exchanges a public_token, stores the access_token encrypted under ownerUserID's DEK, and runs an initial sync.
func (s *Service) ConnectPlaid(ctx context.Context, ownerUserID, publicToken, institutionName string) (*domain.ProviderConnection, *domain.SyncRun, error) {
	if !s.PlaidConfigured() {
		return nil, nil, errors.New("Plaid is not configured on this server")
	}
	accessToken, _, err := s.plaid.ExchangePublicToken(ctx, publicToken)
	if err != nil {
		return nil, nil, err
	}
	connID := domain.NewID()
	enc, err := s.encryptConnectionCreds(ctx, ownerUserID, connID, accessToken.Reveal())
	if err != nil {
		return nil, nil, fmt.Errorf("encrypt Plaid credentials: %w", err)
	}
	name := strings.TrimSpace(institutionName)
	if name == "" {
		name = "Plaid Institution"
	}

	var ownerPtr *string
	if ownerUserID != "" {
		oid := ownerUserID
		ownerPtr = &oid
	}
	conn := &domain.ProviderConnection{
		ID:                   connID,
		OwnerUserID:          ownerPtr,
		Provider:             "plaid",
		InstitutionName:      name,
		EncryptedCredentials: enc,
		Status:               "healthy",
		CreatedAt:            domain.NowUTC(),
	}
	if err := s.store.CreateConnection(ctx, conn); err != nil {
		return nil, nil, err
	}

	run, _ := s.SyncConnection(ctx, conn.ID)
	updated, err := s.store.GetConnection(ctx, conn.ID)
	if err == nil {
		conn = updated
	}
	return conn, run, nil
}

// SyncConnection synchronizes a single connection incrementally using its stored cursor.
func (s *Service) SyncConnection(ctx context.Context, connectionID string) (*domain.SyncRun, error) {
	return s.SyncConnectionWithOptions(ctx, connectionID, false)
}

// SyncConnectionWithOptions synchronizes a single connection, recording an audit SyncRun and running post-sync reconciliation.
// When fullHistory is true, the stored sync cursor is omitted so providers replay full available transaction and investment history.
func (s *Service) SyncConnectionWithOptions(ctx context.Context, connectionID string, fullHistory bool) (*domain.SyncRun, error) {
	if !s.acquire(connectionID) {
		return nil, ErrSyncInProgress
	}
	defer s.release(connectionID)

	conn, err := s.store.GetConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if !conn.SyncEnabled {
		return nil, ErrSyncPaused
	}

	run := &domain.SyncRun{
		ID:           domain.NewID(),
		ConnectionID: conn.ID,
		StartedAt:    domain.NowUTC(),
		Status:       "running",
	}
	if err := s.store.CreateSyncRun(ctx, run); err != nil {
		return nil, err
	}

	failRun := func(status, msg string) (*domain.SyncRun, error) {
		run.Status = "error"
		run.ErrorMessage = &msg
		_ = s.store.CompleteSyncRun(ctx, run)
		_ = s.store.UpdateConnectionStatus(ctx, conn.ID, status, &msg, nil, nil)
		if s.push != nil {
			s.push.NotifyAfterSync(ctx, conn, nil, false, msg, status == "needs_reauth")
		}
		return run, errors.New(msg)
	}

	creds, err := s.decryptConnectionCreds(ctx, conn)
	if err != nil {
		return failRun("error", "failed decrypting stored provider credentials")
	}

	isIncremental := !fullHistory && conn.LastSyncedAt != nil && *conn.LastSyncedAt != ""
	cursor := ""
	if !fullHistory && conn.SyncCursor != nil {
		cursor = *conn.SyncCursor
	}

	var provider providers.Provider
	switch conn.Provider {
	case "simplefin":
		provider = s.simplefin
	case "plaid":
		if !s.PlaidConfigured() {
			return failRun("error", "Plaid credentials are not configured on this server")
		}
		provider = s.plaid
	default:
		return failRun("error", fmt.Sprintf("unsupported provider %q", conn.Provider))
	}

	batch, err := provider.Sync(ctx, creds, cursor)
	if err != nil {
		return failRun("error", err.Error())
	}

	if batch.NeedsReauth {
		msg := "Authentication required — please re-authenticate this connection"
		if len(batch.Warnings) > 0 {
			msg = batch.Warnings[0]
		}
		run.Status = "error"
		run.ErrorMessage = &msg
		_ = s.store.CompleteSyncRun(ctx, run)
		_ = s.store.UpdateConnectionStatus(ctx, conn.ID, "needs_reauth", &msg, nil, nil)
		if s.push != nil {
			s.push.NotifyAfterSync(ctx, conn, nil, false, msg, true)
		}
		return run, nil
	}

	if batch.Institution != nil {
		s.applyInstitutionMetadata(ctx, conn.ID, batch.Institution, false)
	}

	accIDByExt := make(map[string]string, len(batch.Accounts))
	for _, pa := range batch.Accounts {
		accID, _, err := s.store.UpsertSyncedAccount(ctx, conn.ID, pa)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("failed upserting synced account", "connection_id", conn.ID, "error", err)
			}
			continue
		}
		accIDByExt[pa.ExternalID] = accID

		if s.icons != nil && (pa.InstitutionDomain != "" || pa.InstitutionName != "") && conn.Provider != "plaid" {
			dom := icons.NormalizeDomain(pa.InstitutionDomain)
			color := ""
			instName := pa.InstitutionName
			if dom == "" {
				if brand, ok := icons.InferBrand(pa.InstitutionName, pa.Name); ok {
					dom = brand.Domain
					color = brand.Color
					if instName == "" {
						instName = brand.DisplayName
					}
				}
			} else if brand, ok := icons.InferBrand(pa.InstitutionName, pa.Name); ok {
				color = brand.Color
			}
			if dom != "" {
				if key, err := s.icons.EnsureDomainIcon(ctx, dom, instName, color, false); err == nil {
					var nPtr, cPtr *string
					if instName != "" {
						nPtr = &instName
					}
					if color != "" {
						cPtr = &color
					}
					_ = s.store.UpdateAccountInstitution(ctx, accID, nPtr, &dom, &key, cPtr)
				}
			}
		}
	}

	var catIDByName, learnedByMerchant map[string]string
	if catCtx, err := categorizer.LoadContext(ctx, s.store); err == nil {
		catIDByName = catCtx.CategoryIDByName
		learnedByMerchant = catCtx.LearnedByMerchant
	}

	addedTxnIDs := make([]string, 0)
	for _, pt := range batch.Transactions {
		accID, ok := accIDByExt[pt.AccountExternalID]
		if !ok {
			continue
		}
		merchant := ""
		if pt.MerchantName != nil {
			merchant = *pt.MerchantName
		}
		if cid, _, hint := categorizer.ResolveCategory(
			merchant,
			pt.OriginalDescription,
			pt.AmountCents,
			pt.CategoryHint,
			catIDByName,
			learnedByMerchant,
		); cid != nil {
			pt.DefaultCategoryID = cid
			if pt.CategoryHint == "" && hint != "" {
				pt.CategoryHint = hint
			}
		}
		action, txnID, err := s.store.UpsertSyncedTransaction(ctx, accID, pt)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("failed upserting synced transaction", "connection_id", conn.ID, "error", err)
			}
			continue
		}
		switch action {
		case "added":
			run.AddedCount++
			if txnID != "" {
				addedTxnIDs = append(addedTxnIDs, txnID)
			}
		case "updated":
			run.UpdatedCount++
		}
	}

	for _, extID := range batch.RemovedExternalIDs {
		if removed, err := s.store.MarkTransactionRemoved(ctx, "", extID); err == nil && removed {
			run.RemovedCount++
		}
	}

	// Upsert brokerage securities, holdings snapshots, and investment activity
	today := domain.TodayISO()
	secIDByKey := make(map[string]string, len(batch.Securities))
	for k, ps := range batch.Securities {
		secID, err := s.store.UpsertSecurity(ctx, ps)
		if err != nil {
			continue
		}
		secIDByKey[k] = secID
	}
	for _, h := range batch.Holdings {
		accID, ok := accIDByExt[h.AccountExternalID]
		if !ok {
			continue
		}
		secID, ok := secIDByKey[h.SecurityKey]
		if !ok {
			continue
		}
		_ = s.store.UpsertHoldingSnapshot(ctx, accID, secID, today, h)
	}
	for _, it := range batch.InvestmentTxns {
		accID, ok := accIDByExt[it.AccountExternalID]
		if !ok {
			continue
		}
		var secPtr *string
		if sid, ok := secIDByKey[it.SecurityKey]; ok {
			secPtr = &sid
		}
		_ = s.store.UpsertInvestmentTransaction(ctx, accID, secPtr, it)
	}

	// Post-sync reconciliation: cross-account transfers & non-auto-post recurring matches
	if pairs, err := s.store.LinkTransfers(ctx); err == nil && pairs > 0 && s.logger != nil {
		s.logger.Info("linked transfer pairs", "count", pairs)
	}
	if matches, err := s.store.ReconcileRecurringMatches(ctx, today, recurring.NextDate); err == nil && matches > 0 && s.logger != nil {
		s.logger.Info("matched recurring occurrences", "count", matches)
	}

	// Auto-apply enabled rules to newly synced/unmodified transactions.
	if allRules, err := s.store.ListRules(ctx); err == nil && len(allRules) > 0 {
		for _, accID := range accIDByExt {
			for offset := 0; offset < 1000; offset += 500 {
				txns, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{AccountID: accID, Limit: 500, Offset: offset})
				if err != nil || len(txns) == 0 {
					break
				}
				for _, t := range txns {
					if t.UserModifiedAt != nil {
						continue
					}
					if actions, ok := rules.Evaluate(allRules, t); ok {
						_, _ = s.store.ApplyRuleActionsToTransaction(ctx, t.ID, *actions, false)
					}
				}
				if len(txns) < 500 {
					break
				}
			}
		}
	}

	syncedAt := domain.NowUTC()
	var nextCursorPtr *string
	if batch.NextCursor != "" {
		nc := batch.NextCursor
		nextCursorPtr = &nc
	}
	run.Status = "success"
	if len(batch.Warnings) > 0 {
		joined := strings.Join(batch.Warnings, "; ")
		run.ErrorMessage = &joined
	}
	_ = s.store.CompleteSyncRun(ctx, run)
	_ = s.store.UpdateConnectionStatus(ctx, conn.ID, "healthy", nil, nextCursorPtr, &syncedAt)

	if s.push != nil {
		s.push.NotifyAfterSync(ctx, conn, addedTxnIDs, isIncremental, "", false)
	}

	return run, nil
}

// SyncAllDue syncs all healthy/error connections that haven't synced in the last hour.
func (s *Service) SyncAllDue(ctx context.Context) error {
	return s.SyncAllDueWithInterval(ctx, time.Hour)
}

// SyncAllDueWithInterval syncs all enabled, non-reauth connections whose last successful sync
// is older than minAge (or missing), applying an in-memory retry backoff to avoid spamming failing links.
func (s *Service) SyncAllDueWithInterval(ctx context.Context, minAge time.Duration) error {
	if minAge <= 0 {
		minAge = time.Hour
	}
	conns, err := s.store.ListConnections(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	cutoff := now.Add(-minAge)
	retryBackoff := min(minAge, 2*time.Hour)
	retryCutoff := now.Add(-retryBackoff)

	var syncedCount, errCount, added, updated, removed int
	for _, c := range conns {
		if !c.SyncEnabled || c.Status == "needs_reauth" {
			continue
		}
		if c.LastSyncedAt != nil {
			if t, err := time.Parse(time.RFC3339, *c.LastSyncedAt); err == nil && t.After(cutoff) {
				continue
			} else if t, err := time.Parse(time.RFC3339Nano, *c.LastSyncedAt); err == nil && t.After(cutoff) {
				continue
			}
		}
		s.mu.Lock()
		if last, ok := s.lastAttempt[c.ID]; ok && last.After(retryCutoff) {
			s.mu.Unlock()
			continue
		}
		s.lastAttempt[c.ID] = now
		s.mu.Unlock()

		run, err := s.SyncConnection(ctx, c.ID)
		if err != nil {
			if errors.Is(err, ErrSyncInProgress) || errors.Is(err, ErrSyncPaused) {
				continue
			}
			errCount++
			if s.logger != nil {
				s.logger.Warn("scheduled sync failed", "connection_id", c.ID, "provider", c.Provider, "error", err)
			}
			continue
		}
		syncedCount++
		if run != nil {
			added += run.AddedCount
			updated += run.UpdatedCount
			removed += run.RemovedCount
		}
	}
	if s.logger != nil && (syncedCount > 0 || errCount > 0) {
		s.logger.Info("scheduled provider sync completed",
			"synced", syncedCount,
			"errors", errCount,
			"added", added,
			"updated", updated,
			"removed", removed,
		)
	}
	return nil
}

// GetPlaidWebhookVerificationKey fetches the public JWK for verifying a Plaid-Verification webhook JWT.
func (s *Service) GetPlaidWebhookVerificationKey(ctx context.Context, keyID string) (*plaid.WebhookJWK, error) {
	if !s.PlaidConfigured() {
		return nil, errors.New("Plaid is not configured")
	}
	return s.plaid.GetWebhookVerificationKey(ctx, keyID)
}

// SyncAllPlaidActive immediately syncs all enabled Plaid connections that don't require re-authentication.
func (s *Service) SyncAllPlaidActive(ctx context.Context) error {
	conns, err := s.store.ListConnections(ctx)
	if err != nil {
		return err
	}
	for _, c := range conns {
		if c.Provider != "plaid" || !c.SyncEnabled || c.Status == "needs_reauth" {
			continue
		}
		if _, err := s.SyncConnection(ctx, c.ID); err != nil && !errors.Is(err, ErrSyncInProgress) && !errors.Is(err, ErrSyncPaused) && s.logger != nil {
			s.logger.Warn("webhook sync failed", "connection_id", c.ID, "error", err)
		}
	}
	return nil
}

// SetSyncEnabled pauses or resumes syncing for a connection. When pausing with purgeData=true,
// all linked accounts and cascading history are deleted and sync_cursor is cleared while credentials remain saved.
func (s *Service) SetSyncEnabled(ctx context.Context, connectionID string, enabled bool, purgeData bool) (int, error) {
	if err := s.store.SetConnectionSyncEnabled(ctx, connectionID, enabled); err != nil {
		return 0, err
	}
	if !enabled && purgeData {
		return s.store.PurgeConnectionData(ctx, connectionID, true)
	}
	return 0, nil
}

// PurgeConnectionData removes all linked accounts and cascading history for a connection and clears its sync cursor.
func (s *Service) PurgeConnectionData(ctx context.Context, connectionID string) (int, error) {
	return s.store.PurgeConnectionData(ctx, connectionID, true)
}

// DisconnectConnection optionally revokes the provider Item (Plaid /item/remove) before deleting locally.
// If provider revocation fails, the local connection is left intact.
func (s *Service) DisconnectConnection(ctx context.Context, connectionID string, deleteData bool, revokeProvider bool) (int, bool, error) {
	conn, err := s.store.GetConnection(ctx, connectionID)
	if err != nil {
		return 0, false, err
	}
	providerRevoked := false
	if revokeProvider && conn.Provider == "plaid" {
		if !s.PlaidConfigured() {
			return 0, false, errors.New("Plaid is not configured on this server; cannot revoke Item in Plaid")
		}
		creds, err := s.decryptConnectionCreds(ctx, conn)
		if err != nil {
			return 0, false, errors.New("failed decrypting stored Plaid credentials")
		}
		if err := s.plaid.RemoveItem(ctx, creds); err != nil {
			return 0, false, err
		}
		providerRevoked = true
	}
	if deleteData {
		deletedAccounts, err := s.store.DeleteConnectionWithData(ctx, connectionID)
		return deletedAccounts, providerRevoked, err
	}
	if err := s.store.DeleteConnection(ctx, connectionID); err != nil {
		return 0, providerRevoked, err
	}
	return 0, providerRevoked, nil
}

func (s *Service) acquire(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inFlight[id] {
		return false
	}
	s.inFlight[id] = true
	return true
}

func (s *Service) release(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.inFlight, id)
}
