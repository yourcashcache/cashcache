package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"money/internal/auth"
	"money/internal/crypto"
	"money/internal/icons"
	"money/internal/mortgage"
	"money/internal/providers/rentcast"
	"money/internal/push"
	"money/internal/store"
	syncsvc "money/internal/sync"
)

// ServerOptions configures optional runtime features on the API server.
type ServerOptions struct {
	Cipher             *crypto.Cipher
	DataDir            string
	PlaidWebhookSecret crypto.RedactedString
	RentCast           *rentcast.Client
	Push               *push.Service
	Icons              *icons.Service
	Mortgage           *mortgage.Service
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
	cipher             *crypto.Cipher
	dataDir            string
	plaidWebhookSecret crypto.RedactedString
	logger             *slog.Logger
	spaFS              fs.FS
	passkeyMu          sync.Mutex
	handler            http.Handler
}

// NewServer constructs the API + SPA router.
func NewServer(st store.Store, authSvc *auth.Service, syncSvc *syncsvc.Service, logger *slog.Logger, spaFS fs.FS, opts ...ServerOptions) *Server {
	s := &Server{
		store:  st,
		auth:   authSvc,
		sync:   syncSvc,
		logger: logger,
		spaFS:  spaFS,
	}
	if len(opts) > 0 {
		s.cipher = opts[0].Cipher
		s.dataDir = opts[0].DataDir
		s.plaidWebhookSecret = opts[0].PlaidWebhookSecret
		s.rentcast = opts[0].RentCast
		s.push = opts[0].Push
		s.icons = opts[0].Icons
		s.mortgage = opts[0].Mortgage
	}
	if s.mortgage == nil {
		s.mortgage = mortgage.NewService(st, logger)
	}
	s.handler = s.buildRouter()
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) buildRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(s.requestLogger)
	r.Use(middleware.Compress(5))

	r.Route("/api/v1", func(api chi.Router) {
		// Public healthcheck (used by distroless /money -healthcheck)
		api.Get("/health", s.handleHealth)
		// Public Plaid webhook (outside CSRF/session cookies; optional shared secret)
		api.Post("/webhooks/plaid", s.handlePlaidWebhook)

		// All API endpoints below enforce CSRF header on mutating methods
		api.Group(func(csrf chi.Router) {
			csrf.Use(auth.RequireCSRF)
			csrf.Get("/auth/status", s.handleAuthStatus)
			csrf.Post("/auth/setup", s.handleAuthSetup)
			csrf.Post("/auth/login", s.handleAuthLogin)
			csrf.Post("/auth/logout", s.handleAuthLogout)
			csrf.Post("/auth/passkey/login/begin", s.handlePasskeyLoginBegin)
			csrf.Post("/auth/passkey/login/finish", s.handlePasskeyLoginFinish)

			// Protected endpoints
			csrf.Group(func(priv chi.Router) {
				priv.Use(s.auth.RequireAuth)
				priv.Get("/auth/me", s.handleAuthMe)
				priv.Post("/auth/password", s.handleChangePassword)
				priv.Post("/auth/totp/setup", s.handleTOTPSetup)
				priv.Post("/auth/totp/enable", s.handleTOTPEnable)
				priv.Post("/auth/totp/disable", s.handleTOTPDisable)
				priv.Get("/auth/passkey/status", s.handlePasskeyStatus)
				priv.Put("/auth/lock-prefs", s.handleUpdateLockPrefs)
				priv.Post("/auth/passkey/register/begin", s.handlePasskeyRegisterBegin)
				priv.Post("/auth/passkey/register/finish", s.handlePasskeyRegisterFinish)
				priv.Delete("/auth/passkey/{id}", s.handleDeletePasskey)
				priv.Post("/auth/passkey/unlock/begin", s.handlePasskeyUnlockBegin)
				priv.Post("/auth/passkey/unlock/finish", s.handlePasskeyUnlockFinish)
				priv.Post("/auth/unlock-password", s.handleUnlockWithPassword)

				priv.Get("/users", s.handleListUsers)
				priv.Post("/users", s.handleCreateUser)
				priv.Delete("/users/{id}", s.handleDeleteUser)

				priv.Get("/system/backups", s.handleListBackups)
				priv.Post("/system/backups", s.handleCreateBackup)
				priv.Get("/system/backups/{name}/download", s.handleDownloadBackup)
				priv.Get("/export/json", s.handleExportJSON)
				priv.Get("/export/transactions.csv", s.handleExportCSV)

				priv.Get("/dashboard", s.handleDashboard)

				priv.Get("/accounts", s.handleListAccounts)
				priv.Post("/accounts", s.handleCreateAccount)
				priv.Get("/accounts/{id}", s.handleGetAccount)
				priv.Patch("/accounts/{id}", s.handleUpdateAccount)
				priv.Delete("/accounts/{id}", s.handleDeleteAccount)
				priv.Post("/accounts/{id}/balance", s.handleUpdateAccountBalance)
				priv.Post("/accounts/{id}/valuation/refresh", s.handleRefreshAccountValuation)

				priv.Get("/transactions", s.handleListTransactions)
				priv.Post("/transactions", s.handleCreateTransaction)
				priv.Post("/transactions/bulk", s.handleBulkUpdateTransactions)
				priv.Post("/transactions/auto-categorize", s.handleAutoCategorizeTransactions)
				priv.Patch("/transactions/{id}", s.handleUpdateTransaction)
				priv.Delete("/transactions/{id}", s.handleDeleteTransaction)
				priv.Post("/transactions/import/csv", s.handleImportCSV)
				priv.Post("/transactions/import/ofx", s.handleImportOFX)

				priv.Get("/reports/cashflow", s.handleCashFlowReport)
				priv.Get("/reports/analytics", s.handleReportsAnalytics)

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
				priv.Put("/investments/targets", s.handleSetAllocationTargets)
				priv.Put("/investments/cost-basis", s.handleSetCostBasisOverride)
				priv.Post("/investments/holdings", s.handleCreateHolding)
				priv.Delete("/investments/holdings/{id}", s.handleDeleteHolding)
				priv.Patch("/investments/securities/{id}", s.handleUpdateSecurity)
				priv.Post("/investments/transactions", s.handleCreateInvestmentTxn)

				priv.Get("/net-worth", s.handleGetNetWorth)
				priv.Post("/net-worth/backfill", s.handleBackfillNetWorth)

				priv.Get("/notifications/status", s.handleNotificationStatus)
				priv.Put("/notifications/prefs", s.handleUpdateNotificationPrefs)
				priv.Post("/notifications/subscribe", s.handleSubscribePush)
				priv.Post("/notifications/unsubscribe", s.handleUnsubscribePush)
				priv.Post("/notifications/test", s.handleTestNotification)

				priv.Get("/icons/{key}", s.handleGetIcon)
				priv.Post("/icons/refresh", s.handleRefreshIcons)

				priv.Get("/mortgage/market-rates", s.handleGetMortgageMarketRates)
				priv.Get("/mortgage/profile/{account_id}", s.handleGetMortgageProfile)
				priv.Put("/mortgage/profile/{account_id}", s.handleSaveMortgageProfile)
				priv.Post("/mortgage/evaluate", s.handleEvaluateMortgage)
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
	case reqPath == "index.html" || reqPath == "sw.js" || reqPath == "registerSW.js" || reqPath == "manifest.webmanifest":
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
