import type {
  Account,
  AccountReconciliationResponse,
  AppLockPrefs,
  AuthStatus,
  BackupInfo,
  BackupsResponse,
  BrokerageCSVImportResult,
  CardProfile,
  CardRewardsCatalog,
  CardRewardsSettings,
  CashFlowReport,
  Category,
  CategoryGroup,
  CFOBriefing,
  CMSIntegrationStatus,
  ConnectionsResponse,
  CSVImportResult,
  DashboardLayout,
  DashboardSummary,
  DeviceLoginRequest,
  DeviceLoginResponse,
  DeviceTokenInfo,
  DocumentMeta,
  ExternalServicesPrefs,
  ExternalServicesStatus,
  Goal,
  HealthcareQuoteResponse,
  HoldingDetail,
  InvestmentActivityResponse,
  LotSalePreview,
  MerchantAlias,
  MerchantInsights,
  MerchantSummary,
  MonthlyBudgetSummary,
  MortgageEvaluation,
  MortgageMarketRates,
  MortgageProfile,
  NetWorthHistory,
  NotificationPrefs,
  NotificationStatusResponse,
  OFXImportResult,
  OnboardingStatus,
  PasskeyAttestation,
  PasskeyAuthenticatorSelection,
  PasskeyInfo,
  PasskeyPubKeyCredParam,
  PasskeyStatusResponse,
  PasskeyUserVerification,
  PortfolioBenchmarkResponse,
  PortfolioSummary,
  ProjectionSummary,
  ProviderConnection,
  PushSubscriptionInfo,
  QuoteLookupResult,
  QuoteRefreshResult,
  RecurringRule,
  RecurringSuggestion,
  ReportsAnalytics,
  RetirementPlanResponse,
  RetirementPlanResult,
  RetirementProfile,
  RetirementSnapshot,
  ReviewQueueResponse,
  RewardsReport,
  Rule,
  RuleApplyResult,
  SavedRetirementScenario,
  ServerMeta,
  SyncRun,
  Tag,
  TaxLot,
  TaxProfile,
  TaxProfileResponse,
  TOTPSetupResponse,
  Transaction,
  TransactionSplit,
  TransferSuggestion,
  User
} from './types';

export class ApiError extends Error {
  status: number;
  totpRequired?: boolean;
  locked?: boolean;
  stepUpRequired?: boolean;
  constructor(
    message: string,
    status = 0,
    totpRequired?: boolean,
    locked?: boolean,
    stepUpRequired?: boolean
  ) {
    super(message);
    this.status = status;
    this.totpRequired = totpRequired;
    this.locked = locked;
    this.stepUpRequired = stepUpRequired;
  }
}

export interface ApiClientOptions {
  /** Base origin or URL prefix. Empty string uses same-origin "/api/v1". */
  baseURL?: string;
  /** Optional Bearer token getter. When provided, requests use Authorization: Bearer instead of cookies. */
  getAuthToken?: () => string | null | undefined | Promise<string | null | undefined>;
  /** Called on HTTP 401 responses for non-credential-check paths. */
  onUnauthorized?: () => void;
  /** Called on HTTP 423 or locked:true responses. */
  onLocked?: () => void;
}

export function buildReportsQuery(
  opts: number | { months?: number; start_date?: string; end_date?: string } = 6
): string {
  if (typeof opts === 'number') return `months=${opts}`;
  const qs = new URLSearchParams();
  if (opts.start_date && opts.end_date) {
    qs.set('start_date', opts.start_date);
    qs.set('end_date', opts.end_date);
  } else {
    qs.set('months', String(opts.months ?? 6));
  }
  return qs.toString();
}

function normalizeApiBase(baseURL?: string): string {
  const trimmed = (baseURL ?? '').trim().replace(/\/+$/, '');
  if (!trimmed) return '/api/v1';
  if (trimmed.endsWith('/api/v1')) return trimmed;
  return `${trimmed}/api/v1`;
}

function isCredentialCheckPath(path: string): boolean {
  return (
    path.startsWith('/auth/login') ||
    path.startsWith('/auth/device/login') ||
    path.startsWith('/auth/setup') ||
    path.startsWith('/auth/status') ||
    path.startsWith('/auth/unlock-password') ||
    path.startsWith('/auth/passkey/') ||
    path.startsWith('/auth/password') ||
    path.startsWith('/auth/totp/')
  );
}

function isCacheableGet(path: string, method: string): boolean {
  if (method !== 'GET') return false;
  if (path.startsWith('/auth/') || path.startsWith('/system/backups') || path === '/meta') {
    return false;
  }
  if (path.includes('refresh=true')) return false;
  return true;
}

const MAX_CACHE_ENTRIES = 100;
const CACHE_TTL_MS = 5 * 60 * 1000;

export function createApiClient(options: ApiClientOptions = {}) {
  const apiBase = normalizeApiBase(options.baseURL);
  const useBearerMode = typeof options.getAuthToken === 'function';
  const getAuthToken = options.getAuthToken;

  const getCache = new Map<string, { data: unknown; ts: number }>();
  const inFlightGets = new Map<string, Promise<unknown>>();
  let cacheEpoch = 0;

  let onUnauthorizedHandler: (() => void) | null = options.onUnauthorized ?? null;
  let onLockedHandler: (() => void) | null = options.onLocked ?? null;

  function setAuthHandlers(handlers: { onUnauthorized?: () => void; onLocked?: () => void }) {
    onUnauthorizedHandler = handlers.onUnauthorized ?? null;
    onLockedHandler = handlers.onLocked ?? null;
  }

  function getCachedApi<T>(path: string): T | undefined {
    const hit = getCache.get(path);
    if (!hit) return undefined;
    if (Date.now() - hit.ts > CACHE_TTL_MS) {
      getCache.delete(path);
      return undefined;
    }
    return hit.data as T;
  }

  function invalidateApiCache(): void {
    cacheEpoch++;
    getCache.clear();
    inFlightGets.clear();
  }

  async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
    const method = (init.method ?? 'GET').toUpperCase();
    const cacheable = isCacheableGet(path, method);

    if (cacheable) {
      const existing = inFlightGets.get(path);
      if (existing) return existing as Promise<T>;
    }

    const startEpoch = cacheEpoch;
    const headers = new Headers(init.headers);
    headers.set('X-Requested-With', 'fetch');
    if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }

    const exec = (async () => {
      if (useBearerMode && getAuthToken && !headers.has('Authorization')) {
        const token = await getAuthToken();
        if (token) {
          headers.set('Authorization', `Bearer ${token}`);
        }
      }

      const fetchInit: RequestInit = {
        ...init,
        headers,
        credentials: useBearerMode ? 'omit' : 'same-origin'
      };

      const res = await fetch(`${apiBase}${path}`, fetchInit);

      if (!res.ok) {
        let msg = `Request failed (${res.status})`;
        let totpRequired = false;
        let locked = res.status === 423;
        let stepUpRequired = false;
        try {
          const data = (await res.json()) as {
            error?: string;
            totp_required?: boolean;
            locked?: boolean;
            step_up_required?: boolean;
          };
          if (data.error) msg = data.error;
          if (data.totp_required) totpRequired = true;
          if (data.locked) locked = true;
          if (data.step_up_required) stepUpRequired = true;
        } catch {
          // ignore non-JSON errors
        }
        if (res.status === 401 && !isCredentialCheckPath(path)) {
          invalidateApiCache();
          onUnauthorizedHandler?.();
        } else if (res.status === 423 || locked) {
          invalidateApiCache();
          onLockedHandler?.();
        }
        throw new ApiError(msg, res.status, totpRequired, locked, stepUpRequired);
      }

      const data = (await res.json()) as T;
      if (cacheable) {
        if (cacheEpoch === startEpoch) {
          if (getCache.size >= MAX_CACHE_ENTRIES) {
            const oldestKey = getCache.keys().next().value;
            if (oldestKey !== undefined) getCache.delete(oldestKey);
          }
          getCache.set(path, { data, ts: Date.now() });
        }
      } else if (method !== 'GET') {
        invalidateApiCache();
      }
      return data;
    })();

    if (cacheable) {
      inFlightGets.set(path, exec);
      void exec.finally(() => {
        if (inFlightGets.get(path) === exec) {
          inFlightGets.delete(path);
        }
      });
    }
    return exec;
  }

  return {
    setAuthHandlers,
    getCachedApi,
    invalidateApiCache,

    getMeta: () => request<ServerMeta>('/meta'),

    authStatus: () => request<AuthStatus>('/auth/status'),
    setup: (username: string, password: string) =>
      request<User>('/auth/setup', { method: 'POST', body: JSON.stringify({ username, password }) }),
    login: (username: string, password: string, totp_code = '') =>
      request<User>('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password, totp_code })
      }),
    logout: () => request<{ ok: boolean }>('/auth/logout', { method: 'POST' }),
    deviceLogin: (body: DeviceLoginRequest) =>
      request<DeviceLoginResponse>('/auth/device/login', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    deviceLogout: () => request<{ ok: boolean }>('/auth/device/logout', { method: 'POST' }),
    listDevices: () => request<{ devices: DeviceTokenInfo[] }>('/auth/devices'),
    revokeDevice: (id: string) =>
      request<{ ok: boolean }>(`/auth/devices/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    lockSession: () => request<{ locked: boolean }>('/auth/lock', { method: 'POST' }),
    revokeOtherSessions: () =>
      request<{ ok: boolean }>('/auth/sessions/revoke-others', { method: 'POST' }),
    changePassword: (current_password: string, new_password: string) =>
      request<{ ok: boolean }>('/auth/password', {
        method: 'POST',
        body: JSON.stringify({ current_password, new_password })
      }),
    setupTOTP: () => request<TOTPSetupResponse>('/auth/totp/setup', { method: 'POST' }),
    enableTOTP: (password: string, code: string) =>
      request<{ totp_enabled: boolean }>('/auth/totp/enable', {
        method: 'POST',
        body: JSON.stringify({ password, code })
      }),
    disableTOTP: (password: string, code: string) =>
      request<{ totp_enabled: boolean }>('/auth/totp/disable', {
        method: 'POST',
        body: JSON.stringify({ password, code })
      }),

    passkeyStatus: () => request<PasskeyStatusResponse>('/auth/passkey/status'),
    updateLockPrefs: (
      prefs: AppLockPrefs & { scope?: 'device' | 'default'; reset_to_default?: boolean }
    ) =>
      request<AppLockPrefs & { scope?: 'device' | 'default'; default_lock_prefs?: AppLockPrefs }>(
        '/auth/lock-prefs',
        {
          method: 'PUT',
          body: JSON.stringify(prefs)
        }
      ),
    passkeyRegisterBegin: () =>
      request<{
        challenge: string;
        rp: { id: string; name: string };
        user: { id: string; name: string; displayName: string };
        pubKeyCredParams: PasskeyPubKeyCredParam[];
        timeout: number;
        attestation: PasskeyAttestation;
        authenticatorSelection: PasskeyAuthenticatorSelection;
        excludeCredentials?: { type: 'public-key'; id: string }[];
      }>('/auth/passkey/register/begin', { method: 'POST', body: JSON.stringify({}) }),
    passkeyRegisterFinish: (body: {
      label: string;
      id: string;
      rawId: string;
      response: { clientDataJSON: string; attestationObject: string };
    }) =>
      request<PasskeyInfo>('/auth/passkey/register/finish', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    deletePasskey: (id: string) =>
      request<{ ok: boolean }>(`/auth/passkey/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    passkeyUnlockBegin: () =>
      request<{
        challenge: string;
        rpId: string;
        timeout: number;
        userVerification: PasskeyUserVerification;
        allowCredentials: { type: 'public-key'; id: string }[];
      }>('/auth/passkey/unlock/begin', { method: 'POST', body: JSON.stringify({}) }),
    passkeyUnlockFinish: (body: {
      id: string;
      rawId: string;
      response: { clientDataJSON: string; authenticatorData: string; signature: string };
    }) =>
      request<{ ok: boolean }>('/auth/passkey/unlock/finish', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    unlockWithPassword: (password: string) =>
      request<{ ok: boolean }>('/auth/unlock-password', {
        method: 'POST',
        body: JSON.stringify({ password })
      }),
    passkeyLoginBegin: (username?: string) =>
      request<{
        challenge: string;
        rpId: string;
        timeout: number;
        userVerification: PasskeyUserVerification;
        allowCredentials: { type: 'public-key'; id: string }[];
      }>('/auth/passkey/login/begin', {
        method: 'POST',
        body: JSON.stringify({ username: username ?? '' })
      }),
    passkeyLoginFinish: (body: {
      id: string;
      rawId: string;
      response: {
        clientDataJSON: string;
        authenticatorData: string;
        signature: string;
        userHandle?: string;
      };
    }) =>
      request<User>('/auth/passkey/login/finish', {
        method: 'POST',
        body: JSON.stringify(body)
      }),

    listUsers: () => request<{ users: User[] }>('/users'),
    createUser: (username: string, password: string, role: string) =>
      request<User>('/users', { method: 'POST', body: JSON.stringify({ username, password, role }) }),
    deleteUser: (id: string) =>
      request<{ ok: boolean }>(`/users/${encodeURIComponent(id)}`, { method: 'DELETE' }),

    listBackups: () => request<BackupsResponse>('/system/backups'),
    createBackup: () => request<BackupInfo>('/system/backups', { method: 'POST' }),

    dashboard: () => request<DashboardSummary>('/dashboard'),

    listAccounts: () =>
      request<{ accounts: Account[]; rentcast_configured?: boolean }>('/accounts'),
    createAccount: (body: {
      name: string;
      type: Account['type'];
      subtype: string;
      current_balance_cents: number;
      mask?: string;
      institution_name?: string;
      institution_domain?: string;
      ownership_pct?: number;
      property_address?: string;
      valuation_provider?: 'manual' | 'rentcast';
      linked_liability_account_id?: string;
      auto_fetch_valuation?: boolean;
      include_in_net_worth: boolean;
      include_in_budget: boolean;
    }) => request<Account>('/accounts', { method: 'POST', body: JSON.stringify(body) }),
    updateAccount: (id: string, body: Record<string, unknown>) =>
      request<Account>(`/accounts/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify(body)
      }),
    refreshAccountValuation: (id: string) =>
      request<{
        account: Account;
        valuation: {
          price_cents: number;
          price_low_cents?: number;
          price_high_cents?: number;
          evaluated_at: string;
        };
      }>(`/accounts/${encodeURIComponent(id)}/valuation/refresh`, { method: 'POST' }),
    updateBalance: (id: string, balance_cents: number, snapshot_date: string) =>
      request(`/accounts/${encodeURIComponent(id)}/balance`, {
        method: 'POST',
        body: JSON.stringify({ balance_cents, snapshot_date })
      }),
    deleteAccount: (id: string) =>
      request<{ ok: boolean }>(`/accounts/${encodeURIComponent(id)}`, { method: 'DELETE' }),

    listCategories: () => request<{ groups: CategoryGroup[] }>('/categories'),

    listTransactions: (params: Record<string, string>) => {
      const qs = new URLSearchParams();
      for (const [k, v] of Object.entries(params)) {
        if (v) qs.set(k, v);
      }
      return request<{ transactions: Transaction[]; total: number }>(`/transactions?${qs.toString()}`);
    },
    createTransaction: (body: {
      account_id: string;
      date: string;
      amount_cents: number;
      display_name: string;
      category_id?: string;
      type: Transaction['type'];
      notes?: string;
    }) => request<Transaction>('/transactions', { method: 'POST', body: JSON.stringify(body) }),
    updateTransaction: (id: string, body: Record<string, unknown>) =>
      request<Transaction & { similar_updated?: number; rule_created?: boolean }>(
        `/transactions/${encodeURIComponent(id)}`,
        { method: 'PATCH', body: JSON.stringify(body) }
      ),
    deleteTransaction: (id: string) =>
      request<{ ok: boolean }>(`/transactions/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    bulkUpdateTransactions: (body: {
      ids: string[];
      category_id?: string | null;
      clear_category?: boolean;
      add_tag_id?: string;
      type?: Transaction['type'];
      is_excluded_from_budget?: boolean;
    }) =>
      request<{ updated: number }>('/transactions/bulk', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    autoCategorizeTransactions: () =>
      request<{
        scanned: number;
        categorized: number;
        by_rules: number;
        by_history: number;
        by_heuristic: number;
      }>('/transactions/auto-categorize', { method: 'POST' }),
    cashFlowReport: (
      opts: number | { months?: number; start_date?: string; end_date?: string } = 6
    ) => request<CashFlowReport>(`/reports/cashflow?${buildReportsQuery(opts)}`),
    reportsAnalytics: (
      opts: number | { months?: number; start_date?: string; end_date?: string } = 6
    ) => request<ReportsAnalytics>(`/reports/analytics?${buildReportsQuery(opts)}`),
    importCSV: (form: FormData) =>
      request<CSVImportResult>('/transactions/import/csv', { method: 'POST', body: form }),
    importOFX: (form: FormData) =>
      request<OFXImportResult>('/transactions/import/ofx', { method: 'POST', body: form }),

    listRecurring: () => request<{ rules: RecurringRule[] }>('/recurring'),
    createRecurring: (body: Record<string, unknown>) =>
      request<RecurringRule>('/recurring', { method: 'POST', body: JSON.stringify(body) }),
    updateRecurring: (id: string, body: Record<string, unknown>) =>
      request<RecurringRule>(`/recurring/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify(body)
      }),
    deleteRecurring: (id: string) =>
      request<{ ok: boolean }>(`/recurring/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    skipRecurring: (id: string, due_date: string) =>
      request(`/recurring/${encodeURIComponent(id)}/skip`, {
        method: 'POST',
        body: JSON.stringify({ due_date })
      }),
    postRecurring: (id: string, due_date: string) =>
      request(`/recurring/${encodeURIComponent(id)}/post`, {
        method: 'POST',
        body: JSON.stringify({ due_date })
      }),
    projections: (days = 90) => request<ProjectionSummary>(`/projections?days=${days}`),

    listConnections: () => request<ConnectionsResponse>('/connections'),
    connectSimpleFIN: (setup_token: string, label: string) =>
      request<{ connection: ProviderConnection; sync_run: SyncRun | null }>('/connections/simplefin', {
        method: 'POST',
        body: JSON.stringify({ setup_token, label })
      }),
    createPlaidLinkToken: (connection_id = '') =>
      request<{ link_token: string }>('/connections/plaid/link-token', {
        method: 'POST',
        body: JSON.stringify({ connection_id })
      }),
    exchangePlaidToken: (public_token: string, institution_name: string) =>
      request<{ connection: ProviderConnection; sync_run: SyncRun | null }>(
        '/connections/plaid/exchange',
        {
          method: 'POST',
          body: JSON.stringify({ public_token, institution_name })
        }
      ),
    syncConnection: (id: string, fullHistory = false) =>
      request<SyncRun>(
        `/connections/${encodeURIComponent(id)}/sync${fullHistory ? '?full_history=true' : ''}`,
        { method: 'POST' }
      ),
    listSyncRuns: (id: string) =>
      request<{ runs: SyncRun[] }>(`/connections/${encodeURIComponent(id)}/runs`),
    updateConnection: (
      id: string,
      body: { sync_enabled: boolean; delete_data?: boolean; sync_now?: boolean }
    ) =>
      request<{
        connection: ProviderConnection;
        deleted_accounts: number;
        sync_run?: SyncRun | null;
        sync_error?: string;
      }>(`/connections/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify(body) }),
    purgeConnectionData: (id: string) =>
      request<{ ok: boolean; deleted_accounts: number }>(
        `/connections/${encodeURIComponent(id)}/purge-data`,
        { method: 'POST' }
      ),
    deleteConnection: (id: string, opts: { deleteData?: boolean; revokeProvider?: boolean } = {}) => {
      const qs = new URLSearchParams();
      if (opts.deleteData) qs.set('delete_data', 'true');
      if (opts.revokeProvider) qs.set('revoke_provider', 'true');
      const suffix = qs.toString() ? `?${qs.toString()}` : '';
      return request<{
        ok: boolean;
        deleted_data?: boolean;
        deleted_accounts?: number;
        provider_revoked?: boolean;
      }>(`/connections/${encodeURIComponent(id)}${suffix}`, { method: 'DELETE' });
    },

    getBudgets: (month: string) =>
      request<MonthlyBudgetSummary>(`/budgets?month=${encodeURIComponent(month)}`),
    autofillBudgets: (month: string, lookback_months = 3, overwrite_existing = false) =>
      request<{ month: string; updated: number }>('/budgets/autofill', {
        method: 'POST',
        body: JSON.stringify({ month, lookback_months, overwrite_existing })
      }),
    createCategoryGroup: (body: { name: string; kind: 'income' | 'expense' | 'transfer' }) =>
      request<CategoryGroup>('/category-groups', { method: 'POST', body: JSON.stringify(body) }),
    listGoals: () => request<{ goals: Goal[] }>('/goals'),
    createGoal: (body: Record<string, unknown>) =>
      request<Goal>('/goals', { method: 'POST', body: JSON.stringify(body) }),
    updateGoal: (id: string, body: Record<string, unknown>) =>
      request<Goal>(`/goals/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify(body)
      }),
    deleteGoal: (id: string) =>
      request<{ ok: boolean }>(`/goals/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    upsertBudget: (
      category_id: string,
      month: string,
      body: {
        budgeted_cents: number;
        rollover_override_cents?: number | null;
        clear_rollover_override?: boolean;
        notes?: string;
      }
    ) =>
      request(`/budgets/${encodeURIComponent(category_id)}/${encodeURIComponent(month)}`, {
        method: 'PUT',
        body: JSON.stringify(body)
      }),
    createCategory: (body: {
      group_id: string;
      name: string;
      color?: string;
      rollover_enabled?: boolean;
      rollover_allow_negative?: boolean;
      rollover_cap_cents?: number | null;
    }) => request<Category>('/categories', { method: 'POST', body: JSON.stringify(body) }),
    updateCategory: (id: string, body: Record<string, unknown>) =>
      request<Category>(`/categories/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify(body)
      }),

    listTags: () => request<{ tags: Tag[] }>('/tags'),
    createTag: (name: string, color: string) =>
      request<Tag>('/tags', { method: 'POST', body: JSON.stringify({ name, color }) }),
    deleteTag: (id: string) =>
      request<{ ok: boolean }>(`/tags/${encodeURIComponent(id)}`, { method: 'DELETE' }),

    replaceSplits: (txnID: string, splits: TransactionSplit[]) =>
      request<Transaction>(`/transactions/${encodeURIComponent(txnID)}/splits`, {
        method: 'PUT',
        body: JSON.stringify({ splits })
      }),
    replaceTransactionTags: (txnID: string, tag_ids: string[]) =>
      request<Transaction>(`/transactions/${encodeURIComponent(txnID)}/tags`, {
        method: 'PUT',
        body: JSON.stringify({ tag_ids })
      }),

    listRules: () => request<{ rules: Rule[] }>('/rules'),
    createRule: (body: Record<string, unknown>) =>
      request<Rule>('/rules', { method: 'POST', body: JSON.stringify(body) }),
    updateRule: (id: string, body: Record<string, unknown>) =>
      request<Rule>(`/rules/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify(body)
      }),
    deleteRule: (id: string) =>
      request<{ ok: boolean }>(`/rules/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    applyRules: (body: { rule_id?: string; dry_run: boolean; overwrite_existing?: boolean }) =>
      request<RuleApplyResult>('/rules/apply', { method: 'POST', body: JSON.stringify(body) }),

    recurringSuggestions: () =>
      request<{ suggestions: RecurringSuggestion[]; scanned_count?: number; lookback_days?: number }>(
        '/recurring/suggestions'
      ),

    getPortfolio: (range = '6M') =>
      request<PortfolioSummary>(`/investments/portfolio?range=${encodeURIComponent(range)}`),
    lookupQuote: (symbol: string, securityType?: string) => {
      const qs = new URLSearchParams({ symbol });
      if (securityType) qs.set('type', securityType);
      return request<QuoteLookupResult>(`/investments/quotes/lookup?${qs.toString()}`);
    },
    refreshMarketQuotes: () =>
      request<QuoteRefreshResult>('/investments/quotes/refresh', {
        method: 'POST'
      }),
    getPortfolioBenchmark: (params: { benchmark?: string; range?: string } = {}) => {
      const qs = new URLSearchParams();
      if (params.benchmark) qs.set('benchmark', params.benchmark);
      if (params.range) qs.set('range', params.range);
      const suffix = qs.toString() ? `?${qs.toString()}` : '';
      return request<PortfolioBenchmarkResponse>(`/investments/benchmark${suffix}`);
    },
    getHoldingDetail: (params: {
      security_id?: string;
      ticker?: string;
      account_id?: string;
      range?: string;
    }) => {
      const qs = new URLSearchParams();
      if (params.security_id) qs.set('security_id', params.security_id);
      if (params.ticker) qs.set('ticker', params.ticker);
      if (params.account_id) qs.set('account_id', params.account_id);
      if (params.range) qs.set('range', params.range);
      return request<HoldingDetail>(`/investments/holding-detail?${qs.toString()}`);
    },
    getInvestmentActivity: (params: {
      range?: string;
      start_date?: string;
      end_date?: string;
      account_id?: string;
      subtype?: string;
      security_id?: string;
      limit?: number;
    }) => {
      const qs = new URLSearchParams();
      if (params.range) qs.set('range', params.range);
      if (params.start_date) qs.set('start_date', params.start_date);
      if (params.end_date) qs.set('end_date', params.end_date);
      if (params.account_id) qs.set('account_id', params.account_id);
      if (params.subtype) qs.set('subtype', params.subtype);
      if (params.security_id) qs.set('security_id', params.security_id);
      if (params.limit) qs.set('limit', String(params.limit));
      return request<InvestmentActivityResponse>(`/investments/activity?${qs.toString()}`);
    },
    setExpenseRatioOverride: (body: {
      security_id?: string;
      ticker?: string;
      expense_ratio_pct: number | null;
    }) =>
      request<{ ok: boolean; key: string; expense_ratio_pct: number | null }>(
        '/investments/expense-ratio',
        { method: 'PUT', body: JSON.stringify(body) }
      ),
    getTaxProfile: () => request<TaxProfileResponse>('/tax-profile'),
    saveTaxProfile: (body: TaxProfile & { sync_retirement?: boolean }) =>
      request<Omit<TaxProfileResponse, 'states'>>('/tax-profile', {
        method: 'PUT',
        body: JSON.stringify(body)
      }),
    setCostBasisOverride: (body: {
      account_id: string;
      security_id: string;
      cost_basis_cents: number | null;
    }) =>
      request<{ ok: boolean; key: string; cost_basis_cents: number | null }>(
        '/investments/cost-basis',
        { method: 'PUT', body: JSON.stringify(body) }
      ),
    setAllocationTargets: (targets: Record<string, number>) =>
      request<{ targets: Record<string, number> }>('/investments/targets', {
        method: 'PUT',
        body: JSON.stringify({ targets })
      }),
    createHolding: (body: Record<string, unknown>) =>
      request('/investments/holdings', { method: 'POST', body: JSON.stringify(body) }),
    deleteHolding: (id: string) =>
      request<{ ok: boolean }>(`/investments/holdings/${encodeURIComponent(id)}`, {
        method: 'DELETE'
      }),
    updateSecurity: (id: string, body: { asset_class?: string; security_type?: string }) =>
      request<{ ok: boolean }>(`/investments/securities/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify(body)
      }),
    createInvestmentTxn: (body: Record<string, unknown>) =>
      request('/investments/transactions', { method: 'POST', body: JSON.stringify(body) }),

    getNetWorth: (range = '6M') =>
      request<NetWorthHistory>(`/net-worth?range=${encodeURIComponent(range)}`),
    backfillNetWorth: () =>
      request<{ inserted: number }>('/net-worth/backfill', { method: 'POST' }),

    notificationStatus: () => request<NotificationStatusResponse>('/notifications/status'),
    updateNotificationPrefs: (prefs: NotificationPrefs) =>
      request<NotificationPrefs>('/notifications/prefs', {
        method: 'PUT',
        body: JSON.stringify(prefs)
      }),
    subscribePush: (body: {
      endpoint: string;
      keys: { p256dh: string; auth: string };
      device_label: string;
    }) =>
      request<PushSubscriptionInfo>('/notifications/subscribe', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    unsubscribePush: (body: { id?: string; endpoint?: string }) =>
      request<{ ok: boolean }>('/notifications/unsubscribe', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    updatePushSubscriptionPrivacy: (id: string, privacy_mode: boolean | null) =>
      request<PushSubscriptionInfo>(`/notifications/subscriptions/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify({ privacy_mode })
      }),
    sendTestNotification: () =>
      request<{ sent: number; failed: number; detail?: string }>('/notifications/test', {
        method: 'POST',
        body: JSON.stringify({})
      }),

    refreshIcons: () =>
      request<{ refreshed: number }>('/icons/refresh', {
        method: 'POST'
      }),

    getMortgageMarketRates: (refresh = false) =>
      request<MortgageMarketRates>(`/mortgage/market-rates${refresh ? '?refresh=true' : ''}`),
    listMortgageProfiles: () =>
      request<{ profiles: Record<string, MortgageProfile> }>('/mortgage/profiles'),
    getMortgageProfile: (accountID: string) =>
      request<{ profile: MortgageProfile; saved: boolean }>(
        `/mortgage/profile/${encodeURIComponent(accountID)}`
      ),
    saveMortgageProfile: (accountID: string, profile: MortgageProfile) =>
      request<{ profile: MortgageProfile; saved: boolean }>(
        `/mortgage/profile/${encodeURIComponent(accountID)}`,
        { method: 'PUT', body: JSON.stringify(profile) }
      ),
    evaluateMortgage: (body: {
      account_id?: string;
      balance_cents?: number;
      property_value_cents?: number;
      profile: MortgageProfile;
      refresh_market?: boolean;
    }) =>
      request<MortgageEvaluation>('/mortgage/evaluate', {
        method: 'POST',
        body: JSON.stringify(body)
      }),

    getRetirementPlan: () => request<RetirementPlanResponse>('/retirement/plan'),
    saveRetirementProfile: (profile: RetirementProfile) =>
      request<{ profile: RetirementProfile; saved: boolean }>('/retirement/profile', {
        method: 'PUT',
        body: JSON.stringify(profile)
      }),
    evaluateRetirement: (profile: RetirementProfile) =>
      request<{ snapshot: RetirementSnapshot; plan: RetirementPlanResult }>('/retirement/evaluate', {
        method: 'POST',
        body: JSON.stringify(profile)
      }),
    lookupHealthcareQuote: (zipCode: string, forceRefresh = true) =>
      request<HealthcareQuoteResponse>('/retirement/healthcare-quote', {
        method: 'POST',
        body: JSON.stringify({ zip_code: zipCode, force_refresh: forceRefresh })
      }),
    getCMSIntegration: () => request<CMSIntegrationStatus>('/system/integrations/cms-marketplace'),
    saveCMSIntegration: (apiKey: string) =>
      request<CMSIntegrationStatus>('/system/integrations/cms-marketplace', {
        method: 'PUT',
        body: JSON.stringify({ api_key: apiKey })
      }),
    deleteCMSIntegration: () =>
      request<CMSIntegrationStatus>('/system/integrations/cms-marketplace', {
        method: 'DELETE'
      }),
    testCMSIntegration: (apiKey?: string) =>
      request<{ ok: boolean; sample_county: string }>('/system/integrations/cms-marketplace/test', {
        method: 'POST',
        body: JSON.stringify(apiKey ? { api_key: apiKey } : {})
      }),
    getExternalServices: () =>
      request<ExternalServicesStatus>('/system/integrations/external-services'),
    saveExternalServices: (body: ExternalServicesPrefs) =>
      request<ExternalServicesStatus>('/system/integrations/external-services', {
        method: 'PUT',
        body: JSON.stringify(body)
      }),
    clearExpenseRatioCache: () =>
      request<{ ok: boolean }>('/system/integrations/external-services/expense-ratio-cache', {
        method: 'DELETE'
      }),

    // Phase 1: Review Queue, Transfer Pairing & Merchant Insights
    getReviewQueue: (includeAll = false) =>
      request<ReviewQueueResponse>(
        `/transactions/review-queue${includeAll ? '?include_all=true' : ''}`
      ),
    markTransactionsReviewed: (ids: string[], reviewed = true) =>
      request<{ updated: number }>('/transactions/review', {
        method: 'POST',
        body: JSON.stringify({ ids, reviewed })
      }),
    getTransferSuggestions: (days = 60) =>
      request<{ suggestions: TransferSuggestion[] }>(
        `/transactions/transfer-suggestions?days=${encodeURIComponent(String(days))}`
      ),
    linkTransferPair: (transaction_id_1: string, transaction_id_2: string) =>
      request<{ linked: boolean }>('/transactions/link-transfer', {
        method: 'POST',
        body: JSON.stringify({ transaction_id_1, transaction_id_2 })
      }),
    unlinkTransferPair: (transactionID: string) =>
      request<{ unlinked: boolean }>(
        `/transactions/${encodeURIComponent(transactionID)}/transfer-link`,
        { method: 'DELETE' }
      ),
    listMerchants: (search = '', limit = 100) => {
      const qs = new URLSearchParams();
      if (search) qs.set('search', search);
      if (limit) qs.set('limit', String(limit));
      return request<{ merchants: MerchantSummary[]; aliases: MerchantAlias[] }>(
        `/merchants?${qs.toString()}`
      );
    },
    getMerchantInsights: (name: string) =>
      request<MerchantInsights>(`/merchants/insights?name=${encodeURIComponent(name)}`),
    upsertMerchantAlias: (body: {
      pattern: string;
      canonical_name: string;
      category_id?: string | null;
      apply_to_existing?: boolean;
    }) =>
      request<{ alias: MerchantAlias; updated: number }>('/merchants/aliases', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    deleteMerchantAlias: (id: string) =>
      request<{ deleted: boolean }>(`/merchants/aliases/${encodeURIComponent(id)}`, {
        method: 'DELETE'
      }),

    // Phase 2: Retirement Scenarios
    listRetirementScenarios: () =>
      request<{ scenarios: SavedRetirementScenario[] }>('/retirement/scenarios'),
    saveRetirementScenario: (body: { id?: string; name: string; profile: RetirementProfile }) =>
      request<{ scenario: SavedRetirementScenario; scenarios: SavedRetirementScenario[] }>(
        '/retirement/scenarios',
        { method: 'POST', body: JSON.stringify(body) }
      ),
    deleteRetirementScenario: (id: string) =>
      request<{ scenarios: SavedRetirementScenario[] }>(
        `/retirement/scenarios/${encodeURIComponent(id)}`,
        { method: 'DELETE' }
      ),
    compareRetirementScenarios: (
      scenarios: Array<{ id: string; name: string; profile: RetirementProfile }>
    ) =>
      request<{ results: Array<{ id: string; name: string; plan: RetirementPlanResult }> }>(
        '/retirement/compare',
        { method: 'POST', body: JSON.stringify({ scenarios }) }
      ),

    // Phase 2: Tax Lots & Brokerage CSV Import
    listTaxLots: (accountID = '', securityID = '') => {
      const qs = new URLSearchParams();
      if (accountID) qs.set('account_id', accountID);
      if (securityID) qs.set('security_id', securityID);
      const q = qs.toString();
      return request<{ lots: TaxLot[] }>(`/investments/lots${q ? `?${q}` : ''}`);
    },
    createTaxLot: (body: {
      account_id: string;
      security_id: string;
      acquired_date: string;
      quantity_micros: number;
      cost_basis_cents: number;
      notes?: string;
    }) => request<TaxLot>('/investments/lots', { method: 'POST', body: JSON.stringify(body) }),
    deleteTaxLot: (id: string) =>
      request<{ deleted: boolean }>(`/investments/lots/${encodeURIComponent(id)}`, {
        method: 'DELETE'
      }),
    previewLotSale: (body: {
      account_id: string;
      security_id: string;
      sell_qty_micros: number;
      price_micros: number;
      sale_date?: string;
    }) =>
      request<LotSalePreview>('/investments/lots/preview-sale', {
        method: 'POST',
        body: JSON.stringify(body)
      }),
    importBrokerageCSV: (accountID: string, file: File) => {
      const fd = new FormData();
      fd.append('account_id', accountID);
      fd.append('file', file);
      return request<BrokerageCSVImportResult>('/investments/import/csv', {
        method: 'POST',
        body: fd
      });
    },

    // Phase 3: Reconciliation & Encrypted Document Vault
    getAccountReconciliation: () =>
      request<AccountReconciliationResponse>('/accounts/reconciliation'),
    reconcileAccount: (
      id: string,
      body: { target_balance_cents: number; notes?: string; create_adjustment?: boolean }
    ) =>
      request<{ account: Account; delta_cents: number; adjustment?: Transaction }>(
        `/accounts/${encodeURIComponent(id)}/reconcile`,
        { method: 'POST', body: JSON.stringify(body) }
      ),
    listDocuments: (entityType = '', entityID = '') => {
      const qs = new URLSearchParams();
      if (entityType) qs.set('entity_type', entityType);
      if (entityID) qs.set('entity_id', entityID);
      const q = qs.toString();
      return request<{ documents: DocumentMeta[] }>(`/documents${q ? `?${q}` : ''}`);
    },
    uploadDocument: (body: {
      entity_type: 'transaction' | 'account' | 'mortgage' | 'general';
      entity_id: string;
      file: File;
      notes?: string;
    }) => {
      const fd = new FormData();
      fd.append('entity_type', body.entity_type);
      fd.append('entity_id', body.entity_id);
      if (body.notes) fd.append('notes', body.notes);
      fd.append('file', body.file);
      return request<DocumentMeta>('/documents', { method: 'POST', body: fd });
    },
    deleteDocument: (id: string) =>
      request<{ deleted: boolean }>(`/documents/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    documentDownloadUrl: (id: string) =>
      `${apiBase}/documents/${encodeURIComponent(id)}/download`,

    // Phase 4: CFO Briefing, Onboarding & Demo Mode
    getCFOBriefing: () => request<CFOBriefing>('/reports/cfo-briefing'),
    getOnboardingStatus: () => request<OnboardingStatus>('/onboarding/status'),
    completeOnboarding: () =>
      request<{ completed: boolean }>('/onboarding/complete', { method: 'POST' }),
    seedDemoData: () =>
      request<{ seeded: boolean; already_present?: boolean; accounts_created: number }>(
        '/onboarding/seed-demo',
        { method: 'POST' }
      ),
    clearDemoData: () =>
      request<{ cleared: boolean; accounts_removed: number }>('/onboarding/clear-demo', {
        method: 'POST'
      }),
    getDashboardLayout: () =>
      request<{ layout: DashboardLayout; saved: boolean }>('/dashboard/layout'),
    saveDashboardLayout: (layout: DashboardLayout) =>
      request<{ layout: DashboardLayout; saved: boolean }>('/dashboard/layout', {
        method: 'PUT',
        body: JSON.stringify(layout)
      }),

    // Opt-in Credit Card Rewards Optimizer
    getCardRewardsSettings: () =>
      request<CardRewardsSettings>('/card-rewards/settings'),
    saveCardRewardsSettings: (enabled: boolean) =>
      request<CardRewardsSettings>('/card-rewards/settings', {
        method: 'PUT',
        body: JSON.stringify({ enabled })
      }),
    getCardRewardsCatalog: () =>
      request<CardRewardsCatalog>('/card-rewards/catalog'),
    getCardRewardsReport: (
      params:
        | '90d'
        | 'ytd'
        | '12m'
        | { range?: '90d' | 'ytd' | '12m'; months?: number; start_date?: string; end_date?: string } = '90d'
    ) => {
      const qs = new URLSearchParams();
      if (typeof params === 'string') {
        qs.set('range', params);
      } else {
        if (params.start_date && params.end_date) {
          qs.set('start_date', params.start_date);
          qs.set('end_date', params.end_date);
        } else if (params.months && params.months > 0) {
          qs.set('months', String(params.months));
        } else if (params.range) {
          qs.set('range', params.range);
        }
      }
      const q = qs.toString();
      return request<RewardsReport>(`/card-rewards/report${q ? `?${q}` : ''}`);
    },
    saveCardRewardsProfile: (accountId: string, profile: Partial<CardProfile>) =>
      request<CardProfile>(`/card-rewards/cards/${encodeURIComponent(accountId)}`, {
        method: 'PUT',
        body: JSON.stringify(profile)
      }),
    resetCardRewardsProfile: (accountId: string) =>
      request<{ reset: boolean; account_id: string }>(
        `/card-rewards/cards/${encodeURIComponent(accountId)}`,
        { method: 'DELETE' }
      ),
    refreshCardRewardsCatalog: (body: { url?: string; catalog?: Partial<CardRewardsCatalog> }) =>
      request<Omit<CardRewardsSettings, 'enabled'>>(
        '/system/integrations/card-rewards-catalog/refresh',
        {
          method: 'POST',
          body: JSON.stringify(body)
        }
      ),
    resetCardRewardsCatalog: () =>
      request<Omit<CardRewardsSettings, 'enabled'>>(
        '/system/integrations/card-rewards-catalog',
        { method: 'DELETE' }
      ),
    saveCardRewardsAutoSync: (body: { enabled: boolean; interval_days?: number; url?: string }) =>
      request<CardRewardsSettings>(
        '/system/integrations/card-rewards-catalog/auto-sync',
        {
          method: 'PUT',
          body: JSON.stringify(body)
        }
      )
  };
}

export type ApiClient = ReturnType<typeof createApiClient>;
