package api

import (
	"context"
	"crypto/ecdsa"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"cashcache/internal/auth"
	"cashcache/internal/crypto"
	"cashcache/internal/healthcare"
	"cashcache/internal/icons"
	"cashcache/internal/marketdata"
	"cashcache/internal/mortgage"
	"cashcache/internal/providers/rentcast"
	"cashcache/internal/push"
	"cashcache/internal/store"
	syncsvc "cashcache/internal/sync"
)

const defaultMaxJSONBodyBytes int64 = 1 << 20 // 1 MiB

// ServerOptions configures optional runtime features on the API server.
type ServerOptions struct {
	Cipher             *crypto.Cipher
	DataDir            string
	CookieSecure       bool
	TrustedProxyCIDRs  []netip.Prefix
	PlaidWebhookSecret crypto.RedactedString
	RentCast           *rentcast.Client
	Push               *push.Service
	Icons              *icons.Service
	Mortgage           *mortgage.Service
	MarketData         *marketdata.Service
	Healthcare         *healthcare.Service
}

type cachedPlaidJWK struct {
	pub       *ecdsa.PublicKey
	expired   bool
	fetchedAt time.Time
}

// Server wires HTTP routes to application services and the embedded Svelte 5 PWA.
type Server struct {
	store              store.Store
	auth               *auth.Service
	sync               *syncsvc.Service
	rentcast           *rentcast.Client
	push               *push.Service
	icons              *icons.Service
	mortgage           *mortgage.Service
	marketData         *marketdata.Service
	healthcare         *healthcare.Service
	cipher             *crypto.Cipher
	dataDir            string
	cookieSecure       bool
	trustedProxyCIDRs  []netip.Prefix
	plaidWebhookSecret crypto.RedactedString
	logger             *slog.Logger
	spaFS              fs.FS

	pendingTOTPMu sync.Mutex
	pendingTOTP   map[string]pendingTOTPEntry

	loginIPLimiter          *rateLimiter
	loginUserLimiter        *rateLimiter
	setupLimiter            *rateLimiter
	totpLimiter             *rateLimiter
	authActionLimiter       *rateLimiter
	passkeyBeginLimiter     *rateLimiter
	quoteLookupLimiter      *rateLimiter
	healthcareLookupLimiter *rateLimiter

	backupMu       sync.Mutex
	lastBackupAt   time.Time
	iconRefreshMu  sync.Mutex
	lastIconRefAt  time.Time
	valRefreshMu   sync.Mutex
	valRefreshAt   map[string]time.Time
	costBasisMu    sync.Mutex
	expenseRatioMu sync.Mutex

	webhookMu       sync.Mutex
	webhookRunning  bool
	webhookLastSync time.Time
	plaidJWKs       map[string]cachedPlaidJWK

	handler http.Handler
}

// NewServer constructs the API + SPA router.
func NewServer(st store.Store, authSvc *auth.Service, syncSvc *syncsvc.Service, logger *slog.Logger, spaFS fs.FS, opts ...ServerOptions) *Server {
	s := &Server{
		store:                   st,
		auth:                    authSvc,
		sync:                    syncSvc,
		logger:                  logger,
		spaFS:                   spaFS,
		pendingTOTP:             make(map[string]pendingTOTPEntry),
		valRefreshAt:            make(map[string]time.Time),
		plaidJWKs:               make(map[string]cachedPlaidJWK),
		loginIPLimiter:          newRateLimiter(20, 5*time.Minute, 4096),
		loginUserLimiter:        newRateLimiter(10, 5*time.Minute, 4096),
		setupLimiter:            newRateLimiter(10, 10*time.Minute, 1024),
		totpLimiter:             newRateLimiter(10, 5*time.Minute, 2048),
		authActionLimiter:       newRateLimiter(15, 5*time.Minute, 2048),
		passkeyBeginLimiter:     newRateLimiter(30, time.Minute, 4096),
		quoteLookupLimiter:      newRateLimiter(30, time.Minute, 4096),
		healthcareLookupLimiter: newRateLimiter(15, time.Minute, 2048),
	}
	if len(opts) > 0 {
		s.cipher = opts[0].Cipher
		s.dataDir = opts[0].DataDir
		s.cookieSecure = opts[0].CookieSecure
		s.trustedProxyCIDRs = opts[0].TrustedProxyCIDRs
		s.plaidWebhookSecret = opts[0].PlaidWebhookSecret
		s.rentcast = opts[0].RentCast
		s.push = opts[0].Push
		s.icons = opts[0].Icons
		s.mortgage = opts[0].Mortgage
		s.marketData = opts[0].MarketData
		s.healthcare = opts[0].Healthcare
	} else if authSvc != nil {
		s.cookieSecure = authSvc.CookieSecure()
	}
	if s.mortgage == nil {
		s.mortgage = mortgage.NewService(st, logger)
	}
	if s.marketData == nil {
		s.marketData = marketdata.NewService(st, logger, true)
	}
	if s.healthcare == nil {
		s.healthcare = healthcare.NewService(st, s.cipher, "", logger)
	}
	if s.auth != nil {
		s.auth.SetLockPrefsLoader(s.loadAppLockPrefs)
	}
	if s.marketData != nil {
		s.marketData.SetPrefsLoader(func(ctx context.Context) (bool, bool) {
			p := s.loadExternalServicesPrefs(ctx)
			return p.MarketQuotesEnabled, p.ExpenseRatiosEnabled
		})
	}
	if s.mortgage != nil {
		s.mortgage.SetEnabledChecker(func(ctx context.Context) bool {
			return s.loadExternalServicesPrefs(ctx).MortgageRatesEnabled
		})
	}
	if s.icons != nil {
		s.icons.SetEnabledChecker(func(ctx context.Context) bool {
			return s.loadExternalServicesPrefs(ctx).InstitutionIconsEnabled
		})
	}
	s.migrateLegacyPasskeys(context.Background())
	s.handler = s.buildRouter()
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	plaidEnabled := s.sync != nil && s.sync.PlaidConfigured()
	scriptSrc := "'self'"
	frameSrc := "'none'"
	connectSrc := "'self'"
	if plaidEnabled {
		scriptSrc = "'self' https://cdn.plaid.com"
		frameSrc = "'self' https://cdn.plaid.com https://*.plaid.com"
		connectSrc = "'self' https://cdn.plaid.com https://*.plaid.com"
	}
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src " + scriptSrc,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"font-src 'self'",
		"connect-src " + connectSrc,
		"frame-src " + frameSrc,
		"worker-src 'self'",
		"manifest-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		if s.cookieSecure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func apiNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, private")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func limitBodyBytes(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && r.URL.Path != "/api/v1/transactions/import/csv" && r.URL.Path != "/api/v1/transactions/import/ofx" && r.URL.Path != "/api/v1/webhooks/plaid" {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) buildRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(TrustedProxyRealIP(s.trustedProxyCIDRs))
	r.Use(middleware.Recoverer)
	r.Use(s.securityHeaders)
	r.Use(s.requestLogger)
	r.Use(middleware.Compress(5))

	r.Route("/api/v1", func(api chi.Router) {
		api.Use(apiNoStore)
		api.Use(limitBodyBytes(defaultMaxJSONBodyBytes))

		// Public healthcheck (used by distroless /money -healthcheck)
		api.Get("/health", s.handleHealth)
		// Public server metadata for mobile/client discovery
		api.Get("/meta", s.handleMeta)
		// Public mobile device-token login (JSON-only, rate-limited, no browser cookies)
		api.Post("/auth/device/login", s.handleDeviceLogin)
		// Public Plaid webhook (outside CSRF/session cookies; verified by shared secret header or Plaid-Verification ES256 JWT)
		api.Post("/webhooks/plaid", s.handlePlaidWebhook)

		// All API endpoints below enforce CSRF header + Sec-Fetch-Site on mutating methods
		api.Group(func(csrf chi.Router) {
			csrf.Use(auth.RequireCSRF)
			csrf.Get("/auth/status", s.handleAuthStatus)
			csrf.Post("/auth/setup", s.handleAuthSetup)
			csrf.Post("/auth/login", s.handleAuthLogin)
			csrf.Post("/auth/logout", s.handleAuthLogout)
			csrf.Post("/auth/passkey/login/begin", s.handlePasskeyLoginBegin)
			csrf.Post("/auth/passkey/login/finish", s.handlePasskeyLoginFinish)

			// Authenticated endpoints accessible even while session is locked (unlock / profile status / lock)
			csrf.Group(func(unlock chi.Router) {
				unlock.Use(s.auth.RequireAuthAllowLocked)
				unlock.Get("/auth/me", s.handleAuthMe)
				unlock.Post("/auth/lock", s.handleLockSession)
				unlock.Post("/auth/passkey/unlock/begin", s.handlePasskeyUnlockBegin)
				unlock.Post("/auth/passkey/unlock/finish", s.handlePasskeyUnlockFinish)
				unlock.Post("/auth/unlock-password", s.handleUnlockWithPassword)
			})

			// Protected endpoints (reject locked sessions with 423 Locked)
			csrf.Group(func(priv chi.Router) {
				priv.Use(s.auth.RequireAuth)
				priv.Post("/auth/password", s.handleChangePassword)
				priv.Get("/auth/sessions", s.handleListSessions)
				priv.Post("/auth/sessions/revoke-others", s.handleRevokeOtherSessions)
				priv.Post("/auth/device/logout", s.handleDeviceLogout)
				priv.Get("/auth/devices", s.handleListDevices)
				priv.Delete("/auth/devices/{id}", s.handleDeleteDevice)
				priv.Post("/auth/totp/setup", s.handleTOTPSetup)
				priv.Post("/auth/totp/enable", s.handleTOTPEnable)
				priv.Post("/auth/totp/disable", s.handleTOTPDisable)
				priv.Get("/auth/passkey/status", s.handlePasskeyStatus)
				priv.Put("/auth/lock-prefs", s.handleUpdateLockPrefs)
				priv.Post("/auth/passkey/register/begin", s.handlePasskeyRegisterBegin)
				priv.Post("/auth/passkey/register/finish", s.handlePasskeyRegisterFinish)
				priv.Delete("/auth/passkey/{id}", s.handleDeletePasskey)

				// Owner-only system administration routes
				priv.Group(func(admin chi.Router) {
					admin.Use(auth.RequireOwner)
					admin.Get("/users", s.handleListUsers)
					admin.Post("/users", s.handleCreateUser)
					admin.Delete("/users/{id}", s.handleDeleteUser)

					admin.Get("/system/backups", s.handleListBackups)
					admin.Post("/system/backups", s.handleCreateBackup)
					admin.With(auth.RequireSameOriginNavigation).Get("/system/backups/{name}/download", s.handleDownloadBackup)

					admin.Post("/icons/refresh", s.handleRefreshIcons)
					admin.Post("/accounts/{id}/valuation/refresh", s.handleRefreshAccountValuation)

					admin.Get("/system/integrations/cms-marketplace", s.handleGetCMSIntegration)
					admin.Put("/system/integrations/cms-marketplace", s.handleSaveCMSIntegration)
					admin.Delete("/system/integrations/cms-marketplace", s.handleDeleteCMSIntegration)
					admin.Post("/system/integrations/cms-marketplace/test", s.handleTestCMSIntegration)

					admin.Post("/system/integrations/card-rewards-catalog/refresh", s.handleRefreshCardRewardsCatalog)
					admin.Put("/system/integrations/card-rewards-catalog/auto-sync", s.handleSaveCardRewardsAutoSync)
					admin.Delete("/system/integrations/card-rewards-catalog", s.handleResetCardRewardsCatalog)

					admin.Get("/system/integrations/external-services", s.handleGetExternalServices)
					admin.Put("/system/integrations/external-services", s.handleSaveExternalServices)
					admin.Delete("/system/integrations/external-services/expense-ratio-cache", s.handleClearExpenseRatioCache)
				})

				priv.With(auth.RequireSameOriginNavigation).Get("/export/json", s.handleExportJSON)
				priv.With(auth.RequireSameOriginNavigation).Get("/export/transactions.csv", s.handleExportCSV)

				priv.Get("/dashboard", s.handleDashboard)
				priv.Get("/dashboard/layout", s.handleGetDashboardLayout)
				priv.Put("/dashboard/layout", s.handleSaveDashboardLayout)

				priv.Get("/card-rewards/settings", s.handleGetCardRewardsSettings)
				priv.Put("/card-rewards/settings", s.handleSaveCardRewardsSettings)
				priv.Get("/card-rewards/catalog", s.handleGetCardRewardsCatalog)
				priv.Get("/card-rewards/report", s.handleGetCardRewardsReport)
				priv.Put("/card-rewards/cards/{account_id}", s.handleSaveCardRewardsProfile)
				priv.Delete("/card-rewards/cards/{account_id}", s.handleResetCardRewardsProfile)

				priv.Get("/accounts", s.handleListAccounts)
				priv.Post("/accounts", s.handleCreateAccount)
				priv.Get("/accounts/reconciliation", s.handleAccountReconciliation)
				priv.Get("/accounts/{id}", s.handleGetAccount)
				priv.Patch("/accounts/{id}", s.handleUpdateAccount)
				priv.Delete("/accounts/{id}", s.handleDeleteAccount)
				priv.Post("/accounts/{id}/balance", s.handleUpdateAccountBalance)
				priv.Post("/accounts/{id}/reconcile", s.handleReconcileAccount)

				priv.Get("/transactions", s.handleListTransactions)
				priv.Post("/transactions", s.handleCreateTransaction)
				priv.Post("/transactions/bulk", s.handleBulkUpdateTransactions)
				priv.Post("/transactions/auto-categorize", s.handleAutoCategorizeTransactions)
				priv.Get("/transactions/review-queue", s.handleReviewQueue)
				priv.Post("/transactions/review", s.handleMarkReviewed)
				priv.Get("/transactions/transfer-suggestions", s.handleTransferSuggestions)
				priv.Post("/transactions/link-transfer", s.handleLinkTransfer)
				priv.Delete("/transactions/{id}/transfer-link", s.handleUnlinkTransfer)
				priv.Patch("/transactions/{id}", s.handleUpdateTransaction)
				priv.Delete("/transactions/{id}", s.handleDeleteTransaction)
				priv.Post("/transactions/import/csv", s.handleImportCSV)
				priv.Post("/transactions/import/ofx", s.handleImportOFX)

				priv.Get("/merchants", s.handleListMerchants)
				priv.Get("/merchants/insights", s.handleMerchantInsights)
				priv.Post("/merchants/aliases", s.handleUpsertMerchantAlias)
				priv.Delete("/merchants/aliases/{id}", s.handleDeleteMerchantAlias)

				priv.Get("/reports/cashflow", s.handleCashFlowReport)
				priv.Get("/reports/analytics", s.handleReportsAnalytics)
				priv.Get("/reports/cfo-briefing", s.handleCFOBriefing)

				priv.Get("/onboarding/status", s.handleOnboardingStatus)
				priv.Post("/onboarding/complete", s.handleOnboardingComplete)
				priv.Post("/onboarding/seed-demo", s.handleSeedDemo)
				priv.Post("/onboarding/clear-demo", s.handleClearDemo)

				priv.Get("/documents", s.handleListDocuments)
				priv.Post("/documents", s.handleUploadDocument)
				priv.Get("/documents/{id}/download", s.handleDownloadDocument)
				priv.Delete("/documents/{id}", s.handleDeleteDocument)

				priv.Get("/categories", s.handleListCategories)
				priv.Post("/categories", s.handleCreateCategory)
				priv.Patch("/categories/{id}", s.handleUpdateCategory)
				priv.Post("/category-groups", s.handleCreateCategoryGroup)

				priv.Get("/budgets", s.handleGetBudgets)
				priv.Post("/budgets/autofill", s.handleAutofillBudgets)
				priv.Put("/budgets/{category_id}/{month}", s.handleUpsertBudgetPeriod)

				priv.Get("/goals", s.handleListGoals)
				priv.Post("/goals", s.handleCreateGoal)
				priv.Patch("/goals/{id}", s.handleUpdateGoal)
				priv.Delete("/goals/{id}", s.handleDeleteGoal)

				priv.Get("/tags", s.handleListTags)
				priv.Post("/tags", s.handleCreateTag)
				priv.Delete("/tags/{id}", s.handleDeleteTag)

				priv.Put("/transactions/{id}/splits", s.handleReplaceSplits)
				priv.Put("/transactions/{id}/tags", s.handleReplaceTransactionTags)

				priv.Get("/rules", s.handleListRules)
				priv.Post("/rules", s.handleCreateRule)
				priv.Patch("/rules/{id}", s.handleUpdateRule)
				priv.Delete("/rules/{id}", s.handleDeleteRule)
				priv.Post("/rules/apply", s.handleApplyRules)

				priv.Get("/recurring", s.handleListRecurring)
				priv.Get("/recurring/suggestions", s.handleRecurringSuggestions)
				priv.Post("/recurring", s.handleCreateRecurring)
				priv.Patch("/recurring/{id}", s.handleUpdateRecurring)
				priv.Delete("/recurring/{id}", s.handleDeleteRecurring)
				priv.Post("/recurring/{id}/skip", s.handleSkipRecurring)
				priv.Post("/recurring/{id}/post", s.handlePostRecurring)
				priv.Get("/projections", s.handleProjections)

				priv.Get("/connections", s.handleListConnections)
				priv.Post("/connections/simplefin", s.handleConnectSimpleFIN)
				priv.Post("/connections/plaid/link-token", s.handlePlaidLinkToken)
				priv.Post("/connections/plaid/exchange", s.handlePlaidExchange)
				priv.Patch("/connections/{id}", s.handleUpdateConnection)
				priv.Post("/connections/{id}/purge-data", s.handlePurgeConnectionData)
				priv.Post("/connections/{id}/sync", s.handleSyncConnection)
				priv.Get("/connections/{id}/runs", s.handleListSyncRuns)
				priv.Delete("/connections/{id}", s.handleDeleteConnection)

				priv.Get("/investments/portfolio", s.handleGetPortfolio)
				priv.Get("/investments/holding-detail", s.handleGetHoldingDetail)
				priv.Get("/investments/activity", s.handleGetInvestmentActivity)
				priv.Get("/investments/quotes/lookup", s.handleLookupQuote)
				priv.Post("/investments/quotes/refresh", s.handleRefreshQuotes)
				priv.Get("/investments/benchmark", s.handleGetPortfolioBenchmark)
				priv.Put("/investments/targets", s.handleSetAllocationTargets)
				priv.Put("/investments/cost-basis", s.handleSetCostBasisOverride)
				priv.Put("/investments/expense-ratio", s.handleSetExpenseRatioOverride)
				priv.Post("/investments/holdings", s.handleCreateHolding)
				priv.Delete("/investments/holdings/{id}", s.handleDeleteHolding)
				priv.Patch("/investments/securities/{id}", s.handleUpdateSecurity)
				priv.Post("/investments/transactions", s.handleCreateInvestmentTxn)
				priv.Get("/investments/lots", s.handleListTaxLots)
				priv.Post("/investments/lots", s.handleCreateTaxLot)
				priv.Delete("/investments/lots/{id}", s.handleDeleteTaxLot)
				priv.Post("/investments/lots/preview-sale", s.handlePreviewLotSale)
				priv.Post("/investments/import/csv", s.handleImportBrokerageCSV)

				priv.Get("/tax-profile", s.handleGetTaxProfile)
				priv.Put("/tax-profile", s.handleSaveTaxProfile)

				priv.Get("/net-worth", s.handleGetNetWorth)
				priv.Post("/net-worth/backfill", s.handleBackfillNetWorth)

				priv.Get("/notifications/status", s.handleNotificationStatus)
				priv.Put("/notifications/prefs", s.handleUpdateNotificationPrefs)
				priv.Post("/notifications/subscribe", s.handleSubscribePush)
				priv.Patch("/notifications/subscriptions/{id}", s.handleUpdatePushSubscription)
				priv.Post("/notifications/unsubscribe", s.handleUnsubscribePush)
				priv.Post("/notifications/test", s.handleTestNotification)

				priv.Get("/icons/{key}", s.handleGetIcon)

				priv.Get("/mortgage/market-rates", s.handleGetMortgageMarketRates)
				priv.Get("/mortgage/profiles", s.handleListMortgageProfiles)
				priv.Get("/mortgage/profile/{account_id}", s.handleGetMortgageProfile)
				priv.Put("/mortgage/profile/{account_id}", s.handleSaveMortgageProfile)
				priv.Post("/mortgage/evaluate", s.handleEvaluateMortgage)

				priv.Get("/retirement/plan", s.handleGetRetirementPlan)
				priv.Put("/retirement/profile", s.handleSaveRetirementProfile)
				priv.Post("/retirement/evaluate", s.handleEvaluateRetirement)
				priv.Post("/retirement/healthcare-quote", s.handleLookupHealthcareQuote)
				priv.Get("/retirement/scenarios", s.handleListRetirementScenarios)
				priv.Post("/retirement/scenarios", s.handleSaveRetirementScenario)
				priv.Delete("/retirement/scenarios/{id}", s.handleDeleteRetirementScenario)
				priv.Post("/retirement/compare", s.handleCompareRetirementScenarios)
			})
		})
	})

	if s.spaFS != nil {
		r.NotFound(s.handleSPA)
	}
	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}

	reqPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if reqPath == "" {
		reqPath = "index.html"
	}

	// Serve static file if present; otherwise fall back to index.html for SPA routes.
	if info, err := fs.Stat(s.spaFS, reqPath); err == nil && !info.IsDir() {
		s.setStaticCacheHeader(w, reqPath)
		http.FileServer(http.FS(s.spaFS)).ServeHTTP(w, r)
		return
	}

	indexBytes, err := fs.ReadFile(s.spaFS, "index.html")
	if err != nil {
		http.Error(w, "frontend bundle unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexBytes)
}

func (s *Server) setStaticCacheHeader(w http.ResponseWriter, reqPath string) {
	switch {
	case reqPath == "index.html" || reqPath == "sw.js" || reqPath == "registerSW.js" || reqPath == "manifest.webmanifest" || reqPath == "theme-init.js":
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	case strings.HasPrefix(reqPath, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if s.logger != nil && r.URL.Path != "/api/v1/health" {
			s.logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}
	})
}
