package store

import (
	"context"
	"errors"

	"cashcache/internal/domain"
	"cashcache/internal/investments"
	"cashcache/internal/providers"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a unique constraint would be violated.
var ErrConflict = errors.New("conflict")

// ErrLimitExceeded is returned when a per-user or system resource limit would be exceeded.
var ErrLimitExceeded = errors.New("limit exceeded")

// KEKRotationUserUpdate updates a user's wrapped DEK and optionally migrates a legacy TOTP ciphertext.
type KEKRotationUserUpdate struct {
	UserID              string
	EncryptedDEK        string
	DEKVersion          int
	TOTPSecretEncrypted *string
}

// KEKRotationConnectionUpdate migrates a legacy provider connection ciphertext.
type KEKRotationConnectionUpdate struct {
	ConnectionID         string
	EncryptedCredentials string
}

// KEKRotationPushUpdate re-encrypts a push subscription's keys under the new master key.
type KEKRotationPushUpdate struct {
	ID              string
	P256DHEncrypted string
	AuthEncrypted   string
}

// KEKRotationPlan collects all ciphertext updates committed atomically during master KEK rotation.
type KEKRotationPlan struct {
	Users         []KEKRotationUserUpdate
	Connections   []KEKRotationConnectionUpdate
	VAPIDJSON     *string
	CMSAPIKeyJSON *string
	PushSubs      []KEKRotationPushUpdate
}

// Store defines the persistence contract shared by SQLite and future PostgreSQL backends.
type Store interface {
	Close() error
	Ping(ctx context.Context) error
	Engine() string
	BackupToFile(ctx context.Context, destPath string) error
	ApplyKEKRotation(ctx context.Context, plan KEKRotationPlan) error
	SeedDefaultCategories(ctx context.Context) error

	// Auth & Household Users
	CountUsers(ctx context.Context) (int, error)
	ListUsers(ctx context.Context) ([]domain.User, error)
	CreateUser(ctx context.Context, user *domain.User) error
	CreateFirstOwnerUser(ctx context.Context, user *domain.User) error
	GetUserByUsername(ctx context.Context, username string) (*domain.User, error)
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
	UpdateUserPassword(ctx context.Context, userID, passwordHash string) error
	UpdateUserTOTP(ctx context.Context, userID string, encryptedSecret *string) error
	ConsumeTOTPStep(ctx context.Context, userID string, step int64) (bool, error)
	UpdateUserDEK(ctx context.Context, userID, encryptedDEK string, version int) error
	DeleteUser(ctx context.Context, userID string) error
	CreateSession(ctx context.Context, session *domain.Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, *domain.User, error)
	ListSessionsByUserID(ctx context.Context, userID string) ([]domain.Session, error)
	TouchSessionLastSeen(ctx context.Context, tokenHash, lastSeenAt string) error
	SetSessionLocked(ctx context.Context, tokenHash string, lockedAt *string, authAt *string) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
	DeleteSessionsByUserID(ctx context.Context, userID string) error
	DeleteSessionsByUserIDExcept(ctx context.Context, userID, keepTokenHash string) error
	DeleteExpiredSessions(ctx context.Context, nowRFC3339 string) error

	// Mobile Device Tokens (Bearer auth)
	CreateDeviceToken(ctx context.Context, dt *domain.DeviceToken) error
	GetDeviceTokenByHash(ctx context.Context, tokenHash string) (*domain.DeviceToken, *domain.User, error)
	ListDeviceTokensByUserID(ctx context.Context, userID string) ([]domain.DeviceToken, error)
	TouchDeviceTokenLastUsed(ctx context.Context, tokenHash, lastUsedAt string) error
	DeleteDeviceTokenByHash(ctx context.Context, tokenHash string) error
	DeleteDeviceTokenByIDForUser(ctx context.Context, userID, id string) error
	DeleteDeviceTokensByUserID(ctx context.Context, userID string) error
	DeleteExpiredDeviceTokens(ctx context.Context, nowRFC3339 string) error

	// WebAuthn Passkeys
	CountPasskeys(ctx context.Context) (int, error)
	ListPasskeysByUser(ctx context.Context, userID string) ([]domain.PasskeyCredential, error)
	GetPasskeyByCredentialID(ctx context.Context, credID string) (*domain.PasskeyCredential, error)
	CreatePasskey(ctx context.Context, cred *domain.PasskeyCredential) error
	UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, lastUsedAt string) error
	DeletePasskey(ctx context.Context, userID, id string) error

	// Accounts & Balance Snapshots
	ListAccounts(ctx context.Context) ([]domain.Account, error)
	GetAccount(ctx context.Context, id string) (*domain.Account, error)
	CreateAccount(ctx context.Context, acc *domain.Account) error
	UpdateAccount(ctx context.Context, acc *domain.Account) error
	DeleteAccount(ctx context.Context, id string) error
	RecordBalanceSnapshot(ctx context.Context, accountID, snapshotDate string, balanceCents int64, source string) (*domain.BalanceSnapshot, error)
	RecordPropertyValuation(ctx context.Context, accountID, snapshotDate string, valueCents int64, lowCents, highCents *int64, provider, evaluatedAt string) (*domain.Account, error)

	// Categories
	ListGroupsWithCategories(ctx context.Context) ([]domain.CategoryGroup, error)
	CreateGroup(ctx context.Context, group *domain.CategoryGroup) error
	CreateCategory(ctx context.Context, cat *domain.Category) error
	UpdateCategory(ctx context.Context, cat *domain.Category) error

	// Transactions
	ListTransactions(ctx context.Context, filter domain.TransactionFilter) ([]domain.Transaction, int, error)
	GetTransaction(ctx context.Context, id string) (*domain.Transaction, error)
	CreateTransaction(ctx context.Context, txn *domain.Transaction) error
	UpdateTransaction(ctx context.Context, txn *domain.Transaction) error
	DeleteTransaction(ctx context.Context, id string) error
	BulkInsertIdempotent(ctx context.Context, txns []domain.Transaction) (imported int, skipped int, err error)
	MarkTransactionsReviewed(ctx context.Context, ids []string, reviewed bool) (int, error)
	SetTransactionsRecurringRule(ctx context.Context, ruleID *string, txnIDs []string) (int, error)
	CountUncategorizedTransactions(ctx context.Context) (int, error)
	MonthlyCashFlow(ctx context.Context, month string) (incomeCents int64, expenseCents int64, err error)

	// Merchant Aliases
	ListMerchantAliases(ctx context.Context) ([]domain.MerchantAlias, error)
	UpsertMerchantAlias(ctx context.Context, alias *domain.MerchantAlias) error
	DeleteMerchantAlias(ctx context.Context, id string) error

	// Tax Lots & Encrypted Document Vault
	ListTaxLots(ctx context.Context, accountID, securityID string) ([]investments.TaxLot, error)
	CreateTaxLot(ctx context.Context, lot *investments.TaxLot) error
	DeleteTaxLot(ctx context.Context, id string) error
	ListDocuments(ctx context.Context, ownerUserID, entityType, entityID string) ([]domain.DocumentMeta, error)
	GetDocument(ctx context.Context, id string) (*domain.DocumentMeta, error)
	CreateDocument(ctx context.Context, doc *domain.DocumentMeta) error
	DeleteDocument(ctx context.Context, id string) error

	// Recurring Rules & Occurrences
	ListRecurringRules(ctx context.Context) ([]domain.RecurringRule, error)
	GetRecurringRule(ctx context.Context, id string) (*domain.RecurringRule, error)
	CreateRecurringRule(ctx context.Context, rule *domain.RecurringRule) error
	UpdateRecurringRule(ctx context.Context, rule *domain.RecurringRule) error
	DeleteRecurringRule(ctx context.Context, id string) error
	ListRecurringOccurrences(ctx context.Context, fromDate, toDate string) ([]domain.RecurringOccurrence, error)
	UpsertRecurringOccurrence(ctx context.Context, occ *domain.RecurringOccurrence) error
	PostRecurringOccurrence(ctx context.Context, rule *domain.RecurringRule, dueDate string, nextDueDate string) (*domain.Transaction, error)

	// Provider Connections & Sync Engine
	ListConnections(ctx context.Context) ([]domain.ProviderConnection, error)
	GetConnection(ctx context.Context, id string) (*domain.ProviderConnection, error)
	CreateConnection(ctx context.Context, conn *domain.ProviderConnection) error
	UpdateConnectionStatus(ctx context.Context, id, status string, lastError, cursor, lastSyncedAt *string) error
	SetConnectionSyncEnabled(ctx context.Context, id string, enabled bool) error
	PurgeConnectionData(ctx context.Context, id string, clearCursor bool) (deletedAccounts int, err error)
	DeleteConnection(ctx context.Context, id string) error
	DeleteConnectionWithData(ctx context.Context, id string) (deletedAccounts int, err error)
	CreateSyncRun(ctx context.Context, run *domain.SyncRun) error
	CompleteSyncRun(ctx context.Context, run *domain.SyncRun) error
	ListSyncRuns(ctx context.Context, connectionID string, limit int) ([]domain.SyncRun, error)
	CountUnhealthyConnections(ctx context.Context) (int, error)

	UpsertSyncedAccount(ctx context.Context, connectionID string, pa providers.ProviderAccount) (accountID string, created bool, err error)
	UpsertSyncedTransaction(ctx context.Context, accountID string, pt providers.ProviderTransaction) (action string, txnID string, err error)
	MarkTransactionRemoved(ctx context.Context, accountID, externalID string) (bool, error)
	UpsertSecurity(ctx context.Context, ps providers.ProviderSecurity) (securityID string, err error)
	UpsertHoldingSnapshot(ctx context.Context, accountID, securityID, snapshotDate string, ph providers.ProviderHolding) error
	UpsertInvestmentTransaction(ctx context.Context, accountID string, securityID *string, pit providers.ProviderInvestmentTxn) error
	LinkTransfers(ctx context.Context) (int, error)
	FindTransferSuggestions(ctx context.Context, lookbackDays int) ([]domain.TransferSuggestion, error)
	LinkTransferPair(ctx context.Context, txnID1, txnID2 string) error
	UnlinkTransferPair(ctx context.Context, txnID string) error
	ReconcileRecurringMatches(ctx context.Context, today string, nextDateFn func(domain.RecurringRule, string) (string, error)) (int, error)

	// Budgets (Phase 3)
	ListBudgetPeriodsUpTo(ctx context.Context, maxMonth string) ([]domain.BudgetPeriod, error)
	UpsertBudgetPeriod(ctx context.Context, period *domain.BudgetPeriod) error
	MonthlyCategorySpendUpTo(ctx context.Context, minMonth, maxMonth string) (spendByMonthCat map[string]map[string]int64, uncategorizedTargetMonth int64, err error)

	// Splits & Tags (Phase 3)
	ReplaceTransactionSplits(ctx context.Context, txnID string, splits []domain.TransactionSplit) error
	ListTags(ctx context.Context) ([]domain.Tag, error)
	CreateTag(ctx context.Context, tag *domain.Tag) error
	DeleteTag(ctx context.Context, id string) error
	ReplaceTransactionTags(ctx context.Context, txnID string, tagIDs []string) error

	// Rules Engine (Phase 3)
	ListRules(ctx context.Context) ([]domain.Rule, error)
	GetRule(ctx context.Context, id string) (*domain.Rule, error)
	CreateRule(ctx context.Context, rule *domain.Rule) error
	UpdateRule(ctx context.Context, rule *domain.Rule) error
	DeleteRule(ctx context.Context, id string) error
	ApplyRuleActionsToTransaction(ctx context.Context, txnID string, actions domain.RuleActions, overwriteUserEdits bool) (bool, error)

	// Investments & Net Worth History (Phase 4)
	ListAllBalanceSnapshots(ctx context.Context) ([]domain.BalanceSnapshot, error)
	BackfillBalanceSnapshots(ctx context.Context, days int) (inserted int, err error)
	ListLatestHoldings(ctx context.Context) ([]domain.HoldingView, error)
	CreateManualHolding(ctx context.Context, h domain.HoldingView) (*domain.HoldingView, error)
	DeleteHoldingSnapshot(ctx context.Context, id string) error
	UpdateSecurityClassification(ctx context.Context, securityID, assetClass, securityType string) error
	ListInvestmentTransactions(ctx context.Context, limit int) ([]domain.InvestmentTransactionView, error)
	ListInvestmentTransactionsSince(ctx context.Context, startDate string) ([]domain.InvestmentTransactionView, error)
	ListHoldingSnapshots(ctx context.Context, securityID, ticker, accountID, startDate string) ([]domain.HoldingSnapshotPoint, error)
	ListFilteredInvestmentTransactions(ctx context.Context, filter domain.InvestmentTxnFilter) ([]domain.InvestmentTransactionView, error)
	MonthlyInvestmentIncome(ctx context.Context, months int) ([]domain.MonthlyAmountPoint, error)
	CreateManualInvestmentTransaction(ctx context.Context, txn *domain.InvestmentTransactionView) error

	// Market Prices Cache & Manual Quote Updates
	UpsertMarketPrices(ctx context.Context, points []domain.MarketPricePoint) error
	ListMarketPrices(ctx context.Context, symbol, startDate string) ([]domain.MarketPricePoint, error)
	GetLatestMarketPrice(ctx context.Context, symbol string) (*domain.MarketPricePoint, error)
	UpdateSecurityPrice(ctx context.Context, ticker string, priceMicros int64, priceDate string) error
	UpsertManualHoldingSnapshot(ctx context.Context, accountID, securityID, snapshotDate string, quantityMicros, priceMicros, marketValueCents int64, costBasisCents *int64) error

	// App Settings & Goals
	GetAppSetting(ctx context.Context, key string) (string, error)
	SetAppSetting(ctx context.Context, key, valueJSON string) error
	SetAppSettingIfAbsent(ctx context.Context, key, valueJSON string) (bool, error)
	ListGoals(ctx context.Context) ([]domain.Goal, error)
	CreateGoal(ctx context.Context, g *domain.Goal) error
	UpdateGoal(ctx context.Context, g *domain.Goal) error
	DeleteGoal(ctx context.Context, id string) error

	// Web Push Subscriptions & Deduplication
	UpsertPushSubscription(ctx context.Context, sub *domain.PushSubscription) error
	ListPushSubscriptionsByUser(ctx context.Context, userID string) ([]domain.PushSubscription, error)
	ListAllPushSubscriptions(ctx context.Context) ([]domain.PushSubscription, error)
	UpdatePushSubscriptionPrivacy(ctx context.Context, userID, id string, privacyMode *bool) (*domain.PushSubscription, error)
	DeletePushSubscriptionByEndpoint(ctx context.Context, userID, endpoint string) error
	DeletePushSubscriptionByID(ctx context.Context, userID, id string) error
	DeletePushSubscriptionGlobalByEndpoint(ctx context.Context, endpoint string) error
	TouchPushSubscriptionUsed(ctx context.Context, id string, usedAt string) error
	HasSentNotification(ctx context.Context, dedupKey string) (bool, error)
	RecordSentNotification(ctx context.Context, dedupKey, kind string) error
	PruneSentNotifications(ctx context.Context, olderThanRFC3339 string) error

	// Institution Icons Cache & Branding
	GetInstitutionIcon(ctx context.Context, cacheKey string) (*domain.InstitutionIcon, error)
	UpsertInstitutionIcon(ctx context.Context, icon *domain.InstitutionIcon) error
	ListStaleInstitutionIcons(ctx context.Context, olderThanRFC3339 string) ([]domain.InstitutionIcon, error)
	UpdateConnectionInstitution(ctx context.Context, id string, institutionID, institutionDomain, iconKey, brandColor *string) error
	UpdateAccountInstitution(ctx context.Context, id string, institutionName, institutionDomain, iconKey, brandColor *string) error
}
