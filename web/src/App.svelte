<script lang="ts">
  import { onMount } from 'svelte';
  import { registerSW } from 'virtual:pwa-register';
  import {
    BarChart3,
    CalendarClock,
    ChevronLeft,
    ChevronRight,
    ChevronsUpDown,
    CreditCard,
    Eye,
    EyeOff,
    LayoutDashboard,
    LineChart,
    Link2,
    Lock,
    LogOut,
    Monitor,
    Moon,
    MoreHorizontal,
    PieChart,
    Plus,
    Receipt,
    Search,
    Settings as SettingsIcon,
    Sparkles,
    Sun,
    Target,
    TrendingUp,
    Wallet,
    WifiOff
  } from 'lucide-svelte';
  import AppLockScreen from './components/AppLockScreen.svelte';
  import CommandPalette from './components/CommandPalette.svelte';
  import ConfirmDialog from './components/ConfirmDialog.svelte';
  import QuickAddModal from './components/QuickAddModal.svelte';
  import ToastStack from './components/ToastStack.svelte';
  import { api, invalidateApiCache, setAuthHandlers } from './lib/api';
  import { clearDismissedMissing } from './lib/missingInfo';
  import { clearPlaidSession } from './lib/plaid';
  import type { AppLockPrefs, User } from './lib/types';
  import { ui } from './lib/ui.svelte';
  import Dashboard from './views/Dashboard.svelte';
  import SetupOrLogin from './views/SetupOrLogin.svelte';
  import type AccountsComp from './views/Accounts.svelte';
  import type BudgetsComp from './views/Budgets.svelte';
  import type ConnectionsComp from './views/Connections.svelte';
  import type GoalsComp from './views/Goals.svelte';
  import type InvestmentsComp from './views/Investments.svelte';
  import type NetWorthComp from './views/NetWorth.svelte';
  import type RecurringComp from './views/Recurring.svelte';
  import type ReportsComp from './views/Reports.svelte';
  import type RulesComp from './views/Rules.svelte';
  import type SettingsComp from './views/Settings.svelte';
  import type TransactionsComp from './views/Transactions.svelte';

  type LoadedViews = {
    accounts?: typeof AccountsComp;
    budgets?: typeof BudgetsComp;
    connections?: typeof ConnectionsComp;
    goals?: typeof GoalsComp;
    investments?: typeof InvestmentsComp;
    networth?: typeof NetWorthComp;
    recurring?: typeof RecurringComp;
    reports?: typeof ReportsComp;
    rules?: typeof RulesComp;
    settings?: typeof SettingsComp;
    transactions?: typeof TransactionsComp;
  };

  let loadedViews = $state<LoadedViews>({});
  const pendingViewLoads = new Map<string, Promise<void>>();

  function preloadView(tab: string) {
    if (tab === 'dashboard' || tab === 'more-hub') return;
    if (loadedViews[tab as keyof LoadedViews] || pendingViewLoads.has(tab)) return;
    const loader = (async () => {
      switch (tab) {
        case 'accounts':
          loadedViews.accounts = (await import('./views/Accounts.svelte')).default;
          break;
        case 'budgets':
          loadedViews.budgets = (await import('./views/Budgets.svelte')).default;
          break;
        case 'connections':
          loadedViews.connections = (await import('./views/Connections.svelte')).default;
          break;
        case 'goals':
          loadedViews.goals = (await import('./views/Goals.svelte')).default;
          break;
        case 'investments':
          loadedViews.investments = (await import('./views/Investments.svelte')).default;
          break;
        case 'networth':
          loadedViews.networth = (await import('./views/NetWorth.svelte')).default;
          break;
        case 'recurring':
          loadedViews.recurring = (await import('./views/Recurring.svelte')).default;
          break;
        case 'reports':
          loadedViews.reports = (await import('./views/Reports.svelte')).default;
          break;
        case 'rules':
          loadedViews.rules = (await import('./views/Rules.svelte')).default;
          break;
        case 'settings':
          loadedViews.settings = (await import('./views/Settings.svelte')).default;
          break;
        case 'transactions':
          loadedViews.transactions = (await import('./views/Transactions.svelte')).default;
          break;
      }
    })();
    pendingViewLoads.set(tab, loader);
    void loader.finally(() => pendingViewLoads.delete(tab));
  }

  $effect(() => {
    preloadView(activeTab);
  });

  const TAB_TO_PATH: Record<string, string> = {
    dashboard: '/',
    budgets: '/budgets',
    transactions: '/transactions',
    networth: '/net-worth',
    reports: '/reports',
    investments: '/investments',
    accounts: '/accounts',
    goals: '/goals',
    recurring: '/recurring',
    connections: '/connections',
    rules: '/rules',
    settings: '/settings',
    'more-hub': '/more'
  };

  const PATH_TO_TAB: Record<string, string> = {
    '/': 'dashboard',
    '/dashboard': 'dashboard',
    '/budgets': 'budgets',
    '/transactions': 'transactions',
    '/net-worth': 'networth',
    '/networth': 'networth',
    '/reports': 'reports',
    '/investments': 'investments',
    '/accounts': 'accounts',
    '/goals': 'goals',
    '/recurring': 'recurring',
    '/connections': 'connections',
    '/rules': 'rules',
    '/settings': 'settings',
    '/more': 'more-hub'
  };

  const TAB_TITLES: Record<string, string> = {
    dashboard: 'Money — Dashboard',
    budgets: 'Money — Budgets',
    transactions: 'Money — Transactions',
    networth: 'Money — Net Worth',
    reports: 'Money — Reports',
    investments: 'Money — Investments',
    accounts: 'Money — Accounts',
    goals: 'Money — Goals & Planning',
    recurring: 'Money — Recurring',
    connections: 'Money — Connections',
    rules: 'Money — Rules & Tags',
    settings: 'Money — Settings',
    'more-hub': 'Money — More'
  };

  const TAB_SHORT_LABELS: Record<string, string> = {
    dashboard: 'Home',
    budgets: 'Budgets',
    transactions: 'Transactions',
    networth: 'Net Worth',
    reports: 'Reports',
    investments: 'Investments',
    accounts: 'Accounts',
    goals: 'Goals',
    recurring: 'Recurring',
    connections: 'Connections',
    rules: 'Rules',
    settings: 'Settings',
    'more-hub': 'More'
  };

  function parseLocation(loc: Location) {
    let p = loc.pathname.replace(/\/+$/, '');
    if (p === '') p = '/';
    const tab = p.startsWith('/connect/plaid') ? 'connections' : (PATH_TO_TAB[p] ?? 'dashboard');
    const qs = new URLSearchParams(loc.search);
    const rawInvTab = qs.get('tab') ?? '';
    const invTab = (
      tab === 'investments' && ['overview', 'analytics', 'holdings', 'income'].includes(rawInvTab)
        ? rawInvTab
        : 'overview'
    ) as 'overview' | 'analytics' | 'holdings' | 'income';
    const rawInvFilter = qs.get('filter') ?? '';
    const invFilter = (
      tab === 'investments' && ['all', 'missing_basis', 'unclassified'].includes(rawInvFilter)
        ? rawInvFilter
        : 'all'
    ) as 'all' | 'missing_basis' | 'unclassified';
    const rawInvAction = qs.get('action') ?? '';
    const invAction = (
      tab === 'investments' && ['targets', 'fees'].includes(rawInvAction) ? rawInvAction : ''
    ) as '' | 'targets' | 'fees';
    return {
      tab,
      account: tab === 'transactions' ? (qs.get('account') ?? '') : '',
      category: tab === 'transactions' ? (qs.get('category') ?? '') : '',
      month: tab === 'transactions' ? (qs.get('month') ?? '') : '',
      start: tab === 'transactions' ? (qs.get('start') ?? '') : '',
      end: tab === 'transactions' ? (qs.get('end') ?? '') : '',
      search: tab === 'transactions' ? (qs.get('search') ?? '') : '',
      tag: tab === 'transactions' ? (qs.get('tag') ?? '') : '',
      goalsTab: (tab === 'goals' && qs.get('tab') === 'retirement' ? 'retirement' : 'goals') as 'goals' | 'retirement',
      goalsFocus: tab === 'goals' ? (qs.get('focus') ?? '') : '',
      invTab,
      invFilter,
      invAction,
      accAction: tab === 'accounts' ? (qs.get('action') ?? '') : ''
    };
  }

  const initialRoute = parseLocation(window.location);

  const LOCK_PREFS_KEY = 'money.lockPrefs';
  const LOCK_LAST_ACTIVE_KEY = 'money.lastActiveAt';
  const LOCK_FLAG_KEY = 'money.locked';
  const LOCK_USER_KEY = 'money.lockUserId';
  const DEFAULT_LOCK_PREFS: AppLockPrefs = {
    enabled: false,
    timeout_minutes: 5,
    require_on_launch: true,
    privacy_blur_on_background: true
  };

  function readCachedLockPrefs(): AppLockPrefs {
    try {
      const raw = localStorage.getItem(LOCK_PREFS_KEY);
      if (!raw) return { ...DEFAULT_LOCK_PREFS };
      const parsed = JSON.parse(raw) as Partial<AppLockPrefs>;
      return {
        enabled: Boolean(parsed.enabled),
        timeout_minutes: typeof parsed.timeout_minutes === 'number' ? parsed.timeout_minutes : 5,
        require_on_launch: parsed.require_on_launch !== false,
        privacy_blur_on_background: parsed.privacy_blur_on_background !== false
      };
    } catch {
      return { ...DEFAULT_LOCK_PREFS };
    }
  }

  function readCachedLastActive(): number {
    try {
      const v = Number(localStorage.getItem(LOCK_LAST_ACTIVE_KEY));
      return Number.isFinite(v) && v > 0 ? v : Date.now();
    } catch {
      return Date.now();
    }
  }

  function shouldLockOnLoad(prefs: AppLockPrefs): boolean {
    if (!prefs.enabled) return false;
    try {
      if (localStorage.getItem(LOCK_FLAG_KEY) === '1') return true;
      if (prefs.require_on_launch) return true;
      if (prefs.timeout_minutes === 0) return true;
      const last = readCachedLastActive();
      return Date.now() - last >= prefs.timeout_minutes * 60_000;
    } catch {
      return true;
    }
  }

  const initialLockPrefs = readCachedLockPrefs();

  let loadingAuth = $state(true);
  let initialized = $state<boolean | null>(null);
  let passkeyLoginAvailable = $state(false);
  let authError = $state('');
  let user = $state<User | null>(null);
  let lockPrefs = $state<AppLockPrefs>(initialLockPrefs);
  let hasPasskeys = $state(false);
  let isLocked = $state(shouldLockOnLoad(initialLockPrefs));
  let privacyShieldActive = $state(false);
  let lastActiveAt = readCachedLastActive();
  let lastActiveWriteAt = 0;
  let activeTab = $state(initialRoute.tab);
  let navIndex = $state(0);
  let navTrail = $state<Record<number, string>>({
    0: TAB_SHORT_LABELS[initialRoute.tab] ?? 'Back'
  });
  let canGoBack = $derived(navIndex > 0);
  type DrillContext = { parentTab: string; filterLabel?: string; clearable?: boolean };
  const TAB_GROUP_LABELS: Record<string, string> = {
    networth: 'Overview',
    reports: 'Overview',
    budgets: 'Day-to-Day',
    transactions: 'Day-to-Day',
    recurring: 'Day-to-Day',
    accounts: 'Wealth',
    investments: 'Wealth',
    goals: 'Wealth',
    connections: 'System',
    rules: 'System',
    settings: 'System'
  };
  const MOBILE_PRIMARY_TABS = new Set(['dashboard', 'budgets', 'transactions', 'networth', 'more-hub']);
  let drillContext = $state<DrillContext | null>(null);
  let offline = $state(false);
  let needRefresh = $state(false);
  let profileMenuOpen = $state<'mobile' | 'desktop' | null>(null);
  let mainScrollEl = $state<HTMLElement | null>(null);
  let userInitial = $derived((user?.username?.trim()?.[0] ?? 'U').toUpperCase());
  let updateSW: ((reloadPage?: boolean) => Promise<void>) | undefined;

  let txnInitAcc = $state(initialRoute.account);
  let txnInitCat = $state(initialRoute.category);
  let txnInitMonth = $state(initialRoute.month);
  let txnInitStart = $state(initialRoute.start);
  let txnInitEnd = $state(initialRoute.end);
  let txnInitSearch = $state(initialRoute.search);
  let txnInitTag = $state(initialRoute.tag);
  let txnRouteKey = $state(0);
  let goalsInitTab = $state<'goals' | 'retirement'>(initialRoute.goalsTab);
  let goalsInitFocus = $state(initialRoute.goalsFocus);
  let goalsRouteKey = $state(0);
  let invInitTab = $state<'overview' | 'analytics' | 'holdings' | 'income'>(initialRoute.invTab);
  let invInitFilter = $state<'all' | 'missing_basis' | 'unclassified'>(initialRoute.invFilter);
  let invInitAction = $state<'' | 'targets' | 'fees'>(initialRoute.invAction);
  let invRouteKey = $state(0);
  let accInitAction = $state(initialRoute.accAction);
  let accRouteKey = $state(0);
  let rulePrefill = $state('');

  type BreadcrumbItem = { label: string; action?: () => void };

  let desktopBreadcrumbs = $derived.by((): BreadcrumbItem[] => {
    if (activeTab === 'dashboard' || activeTab === 'more-hub') return [];
    if (drillContext) {
      const ctx = drillContext;
      const items: BreadcrumbItem[] = [
        {
          label: TAB_SHORT_LABELS[ctx.parentTab] ?? 'Home',
          action: () => navigate(ctx.parentTab)
        },
        {
          label: TAB_SHORT_LABELS[activeTab] ?? activeTab,
          action: ctx.clearable ? () => navigate(activeTab) : undefined
        }
      ];
      if (ctx.filterLabel) {
        items.push({ label: ctx.filterLabel });
      }
      return items;
    }
    if (activeTab === 'transactions') {
      const filterLabel =
        txnInitCat === 'uncategorized'
          ? 'Uncategorized'
          : txnInitSearch
            ? txnInitSearch
            : txnInitMonth
              ? txnInitMonth
              : '';
      if (filterLabel) {
        return [
          { label: 'Home', action: () => navigate('dashboard') },
          { label: 'Transactions', action: () => navigate('transactions') },
          { label: filterLabel }
        ];
      }
    }
    const items: BreadcrumbItem[] = [{ label: 'Home', action: () => navigate('dashboard') }];
    const groupLabel = TAB_GROUP_LABELS[activeTab];
    if (groupLabel) items.push({ label: groupLabel });
    items.push({ label: TAB_SHORT_LABELS[activeTab] ?? activeTab });
    return items;
  });

  let mobileBackTarget = $derived.by((): { label: string; action: () => void } | null => {
    if (drillContext) {
      const parent = drillContext.parentTab;
      return {
        label: TAB_SHORT_LABELS[parent] ?? 'Back',
        action: () => (canGoBack ? window.history.back() : navigate(parent))
      };
    }
    if (!MOBILE_PRIMARY_TABS.has(activeTab)) {
      return {
        label: 'More',
        action: () =>
          canGoBack && navTrail[navIndex - 1] === 'More'
            ? window.history.back()
            : navigate('more-hub')
      };
    }
    return null;
  });

  function navigate(
    tab: string,
    opts?: { replace?: boolean; query?: Record<string, string>; drill?: DrillContext | null }
  ) {
    profileMenuOpen = null;
    const resolvedTab = tab === 'more' ? 'more-hub' : (TAB_TO_PATH[tab] ? tab : 'dashboard');
    const basePath = TAB_TO_PATH[resolvedTab] ?? '/';
    const qs = new URLSearchParams();
    if (opts?.query) {
      for (const [k, v] of Object.entries(opts.query)) {
        if (v) qs.set(k, v);
      }
    }
    const search = qs.toString() ? `?${qs.toString()}` : '';
    const nextURL = `${basePath}${search}`;
    const nextDrill = opts?.drill ?? null;

    const prevTab = activeTab;
    activeTab = resolvedTab;
    drillContext = nextDrill;
    document.title = TAB_TITLES[resolvedTab] ?? 'Money';

    if (resolvedTab !== prevTab) {
      if (mainScrollEl) mainScrollEl.scrollTop = 0;
      window.scrollTo({ top: 0 });
    }

    if (resolvedTab === 'transactions') {
      txnInitAcc = opts?.query?.account ?? '';
      txnInitCat = opts?.query?.category ?? '';
      txnInitMonth = opts?.query?.month ?? '';
      txnInitStart = opts?.query?.start ?? '';
      txnInitEnd = opts?.query?.end ?? '';
      txnInitSearch = opts?.query?.search ?? '';
      txnInitTag = opts?.query?.tag ?? '';
      txnRouteKey++;
    }
    if (resolvedTab === 'goals') {
      goalsInitTab = opts?.query?.tab === 'retirement' ? 'retirement' : 'goals';
      goalsInitFocus = opts?.query?.focus ?? '';
      goalsRouteKey++;
    }
    if (resolvedTab === 'investments') {
      const qt = opts?.query?.tab ?? '';
      invInitTab = (['overview', 'analytics', 'holdings', 'income'].includes(qt) ? qt : 'overview') as typeof invInitTab;
      const qf = opts?.query?.filter ?? '';
      invInitFilter = (['all', 'missing_basis', 'unclassified'].includes(qf) ? qf : 'all') as typeof invInitFilter;
      const qa = opts?.query?.action ?? '';
      invInitAction = (['targets', 'fees'].includes(qa) ? qa : '') as typeof invInitAction;
      invRouteKey++;
    }
    if (resolvedTab === 'accounts') {
      accInitAction = opts?.query?.action ?? '';
      accRouteKey++;
    }

    const currentURL = `${window.location.pathname}${window.location.search}`;
    if (opts?.replace) {
      navTrail = { ...navTrail, [navIndex]: TAB_SHORT_LABELS[resolvedTab] ?? 'Back' };
      window.history.replaceState({ tab: resolvedTab, navIndex, drill: nextDrill }, '', nextURL);
    } else if (nextURL !== currentURL) {
      const nextIdx = navIndex + 1;
      navIndex = nextIdx;
      navTrail = { ...navTrail, [nextIdx]: TAB_SHORT_LABELS[resolvedTab] ?? 'Back' };
      window.history.pushState({ tab: resolvedTab, navIndex: nextIdx, drill: nextDrill }, '', nextURL);
    }
  }

  const mobileNavItems = [
    { id: 'dashboard', label: 'Home', icon: LayoutDashboard },
    { id: 'budgets', label: 'Budgets', icon: PieChart },
    { id: 'transactions', label: 'Ledger', icon: Receipt },
    { id: 'networth', label: 'Net Worth', icon: LineChart },
    { id: 'more-hub', label: 'More', icon: MoreHorizontal }
  ];

  const desktopNavGroups = [
    {
      label: 'Overview',
      items: [
        { id: 'dashboard', label: 'Dashboard', icon: LayoutDashboard },
        { id: 'networth', label: 'Net Worth', icon: LineChart },
        { id: 'reports', label: 'Reports', icon: BarChart3 }
      ]
    },
    {
      label: 'Day-to-Day',
      items: [
        { id: 'budgets', label: 'Budgets', icon: PieChart },
        { id: 'transactions', label: 'Transactions', icon: Receipt },
        { id: 'recurring', label: 'Recurring', icon: CalendarClock }
      ]
    },
    {
      label: 'Wealth',
      items: [
        { id: 'accounts', label: 'Accounts', icon: CreditCard },
        { id: 'investments', label: 'Investments', icon: TrendingUp },
        { id: 'goals', label: 'Goals & Planning', icon: Target }
      ]
    },
    {
      label: 'System',
      items: [
        { id: 'connections', label: 'Connections', icon: Link2 },
        { id: 'rules', label: 'Rules & Tags', icon: Sparkles },
        { id: 'settings', label: 'Settings', icon: SettingsIcon }
      ]
    }
  ];

  async function refreshBadges() {
    try {
      const d = await api.dashboard();
      ui.setBadges({
        uncategorized: d.uncategorized_count,
        unhealthyConnections: d.unhealthy_connections
      });
    } catch {
      // ignore badge fetch errors
    }
  }

  function persistLockPrefs(prefs: AppLockPrefs) {
    lockPrefs = prefs;
    try {
      localStorage.setItem(LOCK_PREFS_KEY, JSON.stringify(prefs));
    } catch {
      // ignore storage quota errors
    }
  }

  function markActive(force = false) {
    const now = Date.now();
    lastActiveAt = now;
    if (!force && now - lastActiveWriteAt < 5000) return;
    lastActiveWriteAt = now;
    try {
      localStorage.setItem(LOCK_LAST_ACTIVE_KEY, String(now));
    } catch {
      // ignore storage errors
    }
  }

  function lockApp(notifyServer = true) {
    profileMenuOpen = null;
    ui.commandPaletteOpen = false;
    ui.quickAddOpen = false;
    ui.clearToasts();
    if (ui.confirmState) ui.resolveConfirm(false);
    invalidateApiCache();
    isLocked = true;
    try {
      localStorage.setItem(LOCK_FLAG_KEY, '1');
    } catch {
      // ignore storage errors
    }
    if (notifyServer) {
      void api.lockSession().catch(() => {});
    }
  }

  function handleUnlocked() {
    isLocked = false;
    privacyShieldActive = false;
    markActive(true);
    try {
      localStorage.setItem(LOCK_FLAG_KEY, '0');
    } catch {
      // ignore storage errors
    }
  }

  async function loadLockSettings(forUser: User, isFreshLogin = false) {
    try {
      localStorage.setItem(LOCK_USER_KEY, forUser.id);
    } catch {
      // ignore storage errors
    }
    try {
      const res = await api.passkeyStatus();
      hasPasskeys = res.has_passkeys;
      persistLockPrefs(res.lock_prefs);
      if (res.has_passkeys) passkeyLoginAvailable = true;
      if (isFreshLogin || !res.lock_prefs.enabled) {
        handleUnlocked();
      } else if (shouldLockOnLoad(res.lock_prefs)) {
        lockApp(true);
      }
    } catch {
      if (isFreshLogin) {
        handleUnlocked();
      }
    }
  }

  async function checkAuth() {
    loadingAuth = true;
    authError = '';
    const delays = [300, 700];
    let lastErr: unknown = null;
    for (let attempt = 0; attempt <= delays.length; attempt++) {
      try {
        const status = await api.authStatus();
        initialized = status.initialized;
        passkeyLoginAvailable = Boolean(status.passkey_login_available);
        user = status.user;
        authError = '';
        loadingAuth = false;
        if (user) {
          if (status.lock_prefs) {
            try {
              localStorage.setItem(LOCK_USER_KEY, user.id);
            } catch {
              // ignore storage errors
            }
            hasPasskeys = Boolean(status.has_passkeys);
            persistLockPrefs(status.lock_prefs);
            if (hasPasskeys) passkeyLoginAvailable = true;
            if (status.locked) {
              lockApp(false);
            } else if (!status.lock_prefs.enabled) {
              handleUnlocked();
            } else if (shouldLockOnLoad(status.lock_prefs)) {
              lockApp(true);
            }
          } else if (status.locked) {
            lockApp(false);
          } else {
            void loadLockSettings(user, false);
          }
          if (!isLocked && !status.locked && activeTab !== 'dashboard') {
            void refreshBadges();
          }
        } else {
          isLocked = false;
          privacyShieldActive = false;
        }
        return;
      } catch (err) {
        lastErr = err;
        if (attempt < delays.length) {
          await new Promise((resolve) => setTimeout(resolve, delays[attempt]));
        }
      }
    }
    user = null;
    authError = lastErr instanceof Error ? lastErr.message : 'Unable to reach the Money server.';
    loadingAuth = false;
  }

  async function handleLogout() {
    profileMenuOpen = null;
    isLocked = false;
    privacyShieldActive = false;
    ui.clearToasts();
    if (ui.confirmState) ui.resolveConfirm(false);

    // Unsubscribe current device's Web Push subscription before signing out.
    if ('serviceWorker' in navigator) {
      try {
        const reg = await navigator.serviceWorker.getRegistration();
        const sub = await reg?.pushManager.getSubscription();
        if (sub) {
          const ep = sub.endpoint;
          await api.unsubscribePush({ endpoint: ep }).catch(() => {});
          await sub.unsubscribe().catch(() => {});
        }
      } catch {
        // ignore push cleanup errors
      }
    }

    // Clear authenticated institution icons SW cache.
    if ('caches' in window) {
      await caches.delete('money-institution-icons').catch(() => {});
    }

    try {
      localStorage.removeItem(LOCK_FLAG_KEY);
      localStorage.removeItem(LOCK_USER_KEY);
      localStorage.removeItem(LOCK_PREFS_KEY);
      localStorage.removeItem(LOCK_LAST_ACTIVE_KEY);
      localStorage.removeItem('money_dismissed_recurring');
      localStorage.setItem('money.logoutEvent', String(Date.now()));
    } catch {
      // ignore storage errors
    }
    clearDismissedMissing();
    clearPlaidSession();
    try {
      await api.logout();
    } finally {
      invalidateApiCache();
      user = null;
      initialized = true;
    }
  }

  onMount(() => {
    document.title = TAB_TITLES[activeTab] ?? 'Money';
    offline = !navigator.onLine;
    const stopTheme = ui.initThemeListener();

    // Seed history.state with navIndex and drill context so navigation tracks depth accurately
    const initialState = window.history.state as { navIndex?: number; drill?: DrillContext | null } | null;
    if (typeof initialState?.navIndex === 'number' && initialState.navIndex >= 0) {
      navIndex = initialState.navIndex;
      drillContext = initialState.drill ?? null;
    } else {
      window.history.replaceState(
        { ...(initialState ?? {}), tab: activeTab, navIndex, drill: null },
        '',
        `${window.location.pathname}${window.location.search}${window.location.hash}`
      );
    }
    navTrail = { ...navTrail, [navIndex]: TAB_SHORT_LABELS[activeTab] ?? 'Back' };
    let swReg: ServiceWorkerRegistration | undefined;
    let lastUpdateCheck = 0;

    const checkSWUpdate = () => {
      if (!swReg || !navigator.onLine) return;
      const now = Date.now();
      if (now - lastUpdateCheck < 15_000) return;
      lastUpdateCheck = now;
      void swReg.update().catch(() => {});
    };

    const onOnline = () => {
      offline = false;
      checkSWUpdate();
      if (authError && !user) void checkAuth();
    };
    const onOffline = () => (offline = true);
    const onFocus = () => checkSWUpdate();
    const onPageHide = () => {
      if (!user) return;
      if (lockPrefs.enabled || lockPrefs.privacy_blur_on_background) {
        privacyShieldActive = true;
      }
      if (!isLocked) {
        markActive(true);
        if (lockPrefs.enabled && lockPrefs.timeout_minutes === 0) {
          lockApp();
        }
      }
    };
    const onVisibilityChange = () => {
      if (document.visibilityState === 'hidden') {
        onPageHide();
        return;
      }
      if (document.visibilityState === 'visible') {
        checkSWUpdate();
        if (authError && !user) void checkAuth();
        if (user && lockPrefs.enabled && !isLocked) {
          const elapsed = Date.now() - Math.max(lastActiveAt, readCachedLastActive());
          if (lockPrefs.timeout_minutes === 0 || elapsed >= lockPrefs.timeout_minutes * 60_000) {
            lockApp();
          }
        }
        privacyShieldActive = false;
      }
    };
    const onActivity = () => {
      if (user && !isLocked && document.visibilityState === 'visible') {
        markActive(false);
      }
    };
    const onPopState = (e: PopStateEvent) => {
      const next = parseLocation(window.location);
      const st = e.state as { navIndex?: number; drill?: DrillContext | null } | null;
      if (typeof st?.navIndex === 'number' && st.navIndex >= 0) {
        navIndex = st.navIndex;
      } else {
        navIndex = Math.max(0, navIndex - 1);
      }
      drillContext = st?.drill ?? null;
      navTrail = { ...navTrail, [navIndex]: TAB_SHORT_LABELS[next.tab] ?? 'Back' };
      activeTab = next.tab;
      document.title = TAB_TITLES[next.tab] ?? 'Money';
      if (next.tab === 'transactions') {
        txnInitAcc = next.account;
        txnInitCat = next.category;
        txnInitMonth = next.month;
        txnInitStart = next.start;
        txnInitEnd = next.end;
        txnInitSearch = next.search;
        txnInitTag = next.tag;
        txnRouteKey++;
      }
      if (next.tab === 'goals') {
        goalsInitTab = next.goalsTab;
        goalsInitFocus = next.goalsFocus;
        goalsRouteKey++;
      }
      if (next.tab === 'investments') {
        invInitTab = next.invTab;
        invInitFilter = next.invFilter;
        invInitAction = next.invAction;
        invRouteKey++;
      }
      if (next.tab === 'accounts') {
        accInitAction = next.accAction;
        accRouteKey++;
      }
    };
    const onSWMessage = (event: MessageEvent) => {
      if (event.data?.type === 'NAVIGATE' && typeof event.data.url === 'string') {
        try {
          const parsed = new URL(event.data.url, window.location.origin);
          if (parsed.origin !== window.location.origin) return;
          const nextURL = `${parsed.pathname}${parsed.search}${parsed.hash}`;
          const nextLoc = parseLocation({ pathname: parsed.pathname, search: parsed.search } as Location);
          const nextIdx = navIndex + 1;
          navIndex = nextIdx;
          navTrail = { ...navTrail, [nextIdx]: TAB_SHORT_LABELS[nextLoc.tab] ?? 'Back' };
          window.history.pushState({ tab: nextLoc.tab, navIndex: nextIdx, drill: null }, '', nextURL);
          drillContext = null;
          activeTab = nextLoc.tab;
          document.title = TAB_TITLES[nextLoc.tab] ?? 'Money';
          if (nextLoc.tab === 'transactions') {
            txnInitAcc = nextLoc.account;
            txnInitCat = nextLoc.category;
            txnInitMonth = nextLoc.month;
            txnInitStart = nextLoc.start;
            txnInitEnd = nextLoc.end;
            txnInitSearch = nextLoc.search;
            txnInitTag = nextLoc.tag;
            txnRouteKey++;
          }
        } catch {
          // Ignore malformed navigation message
        }
      }
    };
    const onStorage = (e: StorageEvent) => {
      if (e.key === LOCK_FLAG_KEY && e.newValue === '1' && user && !isLocked) {
        lockApp(false);
      } else if (e.key === 'money.logoutEvent' && user) {
        invalidateApiCache();
        ui.clearToasts();
        if (ui.confirmState) ui.resolveConfirm(false);
        isLocked = false;
        privacyShieldActive = false;
        user = null;
      }
    };
    const onKeydown = (e: KeyboardEvent) => {
      if (!user || isLocked) return;
      if (e.key === 'Escape' && profileMenuOpen) {
        profileMenuOpen = null;
        return;
      }
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        ui.commandPaletteOpen = !ui.commandPaletteOpen;
        return;
      }
      const el = document.activeElement as HTMLElement | null;
      const typing =
        el &&
        (el.tagName === 'INPUT' ||
          el.tagName === 'TEXTAREA' ||
          el.tagName === 'SELECT' ||
          el.isContentEditable);
      if (!typing && !e.metaKey && !e.ctrlKey && e.shiftKey && e.key.toLowerCase() === 'p') {
        e.preventDefault();
        const masked = ui.togglePrivacyMask();
        ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
      }
    };

    setAuthHandlers({
      onUnauthorized: () => {
        ui.clearToasts();
        if (ui.confirmState) ui.resolveConfirm(false);
        isLocked = false;
        privacyShieldActive = false;
        user = null;
      },
      onLocked: () => {
        if (user && !isLocked) {
          lockApp(false);
        }
      }
    });
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    window.addEventListener('focus', onFocus);
    window.addEventListener('pagehide', onPageHide);
    window.addEventListener('pointerdown', onActivity, { passive: true });
    window.addEventListener('touchstart', onActivity, { passive: true });
    window.addEventListener('popstate', onPopState);
    window.addEventListener('keydown', onKeydown);
    window.addEventListener('storage', onStorage);
    document.addEventListener('visibilitychange', onVisibilityChange);
    navigator.serviceWorker?.addEventListener('message', onSWMessage);
    const updateTimer = window.setInterval(checkSWUpdate, 5 * 60 * 1000);
    const idleTimer = window.setInterval(() => {
      if (
        user &&
        !isLocked &&
        lockPrefs.enabled &&
        lockPrefs.timeout_minutes > 0 &&
        document.visibilityState === 'visible'
      ) {
        const elapsed = Date.now() - lastActiveAt;
        if (elapsed >= lockPrefs.timeout_minutes * 60_000) {
          lockApp();
        }
      }
    }, 15_000);
    updateSW = registerSW({
      onRegisteredSW(_swUrl, registration) {
        swReg = registration;
        checkSWUpdate();
      },
      onNeedRefresh() {
        needRefresh = true;
      }
    });
    checkAuth();
    return () => {
      stopTheme();
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
      window.removeEventListener('focus', onFocus);
      window.removeEventListener('pagehide', onPageHide);
      window.removeEventListener('pointerdown', onActivity);
      window.removeEventListener('touchstart', onActivity);
      window.removeEventListener('popstate', onPopState);
      window.removeEventListener('keydown', onKeydown);
      window.removeEventListener('storage', onStorage);
      document.removeEventListener('visibilitychange', onVisibilityChange);
      navigator.serviceWorker?.removeEventListener('message', onSWMessage);
      window.clearInterval(updateTimer);
      window.clearInterval(idleTimer);
    };
  });
</script>

{#if offline}
  <div class="safe-top fixed inset-x-0 top-0 z-[60] flex items-center justify-center gap-2 bg-amber-500 px-3 py-1.5 text-xs font-semibold text-slate-950">
    <WifiOff class="h-3.5 w-3.5" />
    Offline — financial data requires connectivity
  </div>
{/if}

{#if loadingAuth}
  <div class="flex min-h-screen items-center justify-center bg-slate-950 text-sm text-slate-400">
    Loading...
  </div>
{:else if authError && !user}
  <div class="flex min-h-screen items-center justify-center bg-slate-950 px-4 py-12">
    <div class="w-full max-w-sm rounded-2xl border border-slate-800 bg-slate-900/90 p-6 text-center shadow-2xl">
      <div class="mx-auto mb-4 flex h-11 w-11 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400">
        <WifiOff class="h-5 w-5" />
      </div>
      <h1 class="text-lg font-semibold tracking-tight text-white">Unable to reach server</h1>
      <p class="mt-2 text-xs text-slate-400">{authError}</p>
      <button
        type="button"
        onclick={() => void checkAuth()}
        class="mt-5 w-full rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400"
      >
        Retry
      </button>
    </div>
  </div>
{:else if !user}
  <SetupOrLogin
    initialized={initialized === true}
    {passkeyLoginAvailable}
    onAuthenticated={(u) => {
      initialized = true;
      user = u;
      authError = '';
      handleUnlocked();
      void loadLockSettings(u, true);
      if (activeTab !== 'dashboard') void refreshBadges();
    }}
  />
{:else if isLocked}
  <AppLockScreen {user} {hasPasskeys} onUnlocked={handleUnlocked} onLogout={handleLogout} />
{:else}
  <div class="fixed inset-0 flex flex-col overflow-hidden bg-slate-950 text-slate-100 md:static md:inset-auto md:min-h-screen md:flex-row md:overflow-visible">
    <!-- Desktop Sidebar -->
    <aside class="sticky top-0 z-30 hidden h-dvh w-56 shrink-0 flex-col border-r border-slate-800 bg-slate-900/70 p-3.5 md:flex xl:w-60">
      <div class="mb-4 flex items-center gap-2.5 px-2">
        <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
          <Wallet class="h-5 w-5" />
        </div>
        <div>
          <div class="text-sm font-semibold text-white">Money</div>
          <div class="text-[11px] text-slate-500">Personal Finance</div>
        </div>
      </div>

      <!-- Sidebar Quick Actions -->
      <div class="mb-4 flex gap-1.5 px-1">
        <button
          type="button"
          onclick={() => (ui.commandPaletteOpen = true)}
          class="flex flex-1 items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/70 px-2.5 py-1.5 text-xs text-slate-400 transition hover:border-slate-700 hover:text-slate-200"
          title="Command Palette (⌘K)"
        >
          <Search class="h-3.5 w-3.5 shrink-0" />
          <span class="truncate">Search</span>
          <kbd class="ml-auto hidden rounded border border-slate-700 px-1 text-[10px] text-slate-500 lg:inline">⌘K</kbd>
        </button>
        <button
          type="button"
          onclick={() => (ui.quickAddOpen = true)}
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-500 text-slate-950 transition hover:bg-emerald-400"
          title="Quick Add Transaction"
          aria-label="Quick Add Transaction"
        >
          <Plus class="h-4 w-4" />
        </button>
      </div>

      <nav class="min-h-0 flex-1 space-y-4 overflow-y-auto px-1">
        {#each desktopNavGroups as group}
          <div>
            <div class="mb-1 px-2 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
              {group.label}
            </div>
            <div class="space-y-0.5">
              {#each group.items as item}
                <button
                  onclick={() => navigate(item.id)}
                  onmouseenter={() => preloadView(item.id)}
                  onfocus={() => preloadView(item.id)}
                  class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-sm font-medium transition {activeTab === item.id
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'text-slate-400 hover:bg-slate-800/70 hover:text-slate-100'}"
                >
                  <item.icon class="h-4 w-4 shrink-0" />
                  <span class="truncate">{item.label}</span>
                  {#if item.id === 'transactions' && ui.badges.uncategorized > 0}
                    <span class="ml-auto rounded-full bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-amber-300 tabular-nums">
                      {ui.badges.uncategorized > 99 ? '99+' : ui.badges.uncategorized}
                    </span>
                  {:else if item.id === 'connections' && ui.badges.unhealthyConnections > 0}
                    <span class="ml-auto h-2 w-2 rounded-full bg-amber-400" title="Connection needs attention"></span>
                  {/if}
                </button>
              {/each}
            </div>
          </div>
        {/each}
      </nav>

      <div class="relative mt-4 shrink-0 border-t border-slate-800 pt-3">
        {#if profileMenuOpen === 'desktop'}
          <button
            type="button"
            aria-label="Close profile menu"
            class="fixed inset-0 z-40 cursor-default"
            onclick={() => (profileMenuOpen = null)}
          ></button>
          <div
            role="menu"
            aria-label="Profile menu"
            class="absolute right-0 bottom-full left-0 z-50 mb-2 rounded-2xl border border-slate-800 bg-slate-900 p-1.5 shadow-2xl"
          >
            <div class="flex items-center justify-between gap-2 px-2.5 py-2">
              <div class="min-w-0">
                <div class="truncate text-xs font-semibold text-white">{user.username}</div>
                <div class="truncate text-[10px] capitalize text-slate-400">{user.role}</div>
              </div>
            </div>
            <div class="my-1 border-t border-slate-800"></div>
            <button
              type="button"
              role="menuitem"
              onclick={() => navigate('settings')}
              class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
            >
              <SettingsIcon class="h-3.5 w-3.5 text-slate-400" />
              Settings
            </button>
            <button
              type="button"
              role="menuitem"
              onclick={() => {
                const masked = ui.togglePrivacyMask();
                ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
                profileMenuOpen = null;
              }}
              class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
            >
              <span class="flex items-center gap-2">
                {#if ui.privacyMask}
                  <EyeOff class="h-3.5 w-3.5 text-amber-300" />
                  Show Balances
                {:else}
                  <Eye class="h-3.5 w-3.5 text-slate-400" />
                  Hide Balances
                {/if}
              </span>
              <kbd class="rounded border border-slate-700 px-1 text-[10px] text-slate-500">⇧P</kbd>
            </button>
            <button
              type="button"
              role="menuitem"
              onclick={() => {
                ui.cycleTheme();
                ui.toast.info(`Theme: ${ui.themeMode}`);
              }}
              class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
            >
              <span class="flex items-center gap-2">
                {#if ui.themeMode === 'system'}
                  <Monitor class="h-3.5 w-3.5 text-slate-400" />
                {:else if ui.resolvedTheme === 'light'}
                  <Sun class="h-3.5 w-3.5 text-slate-400" />
                {:else}
                  <Moon class="h-3.5 w-3.5 text-slate-400" />
                {/if}
                Theme
              </span>
              <span class="text-[11px] capitalize text-slate-400">{ui.themeMode}</span>
            </button>
            <div class="my-1 border-t border-slate-800"></div>
            {#if lockPrefs.enabled}
              <button
                type="button"
                role="menuitem"
                onclick={() => lockApp()}
                class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/10"
              >
                <Lock class="h-3.5 w-3.5" />
                Lock Now
              </button>
            {/if}
            <button
              type="button"
              role="menuitem"
              onclick={handleLogout}
              class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-rose-300 transition hover:bg-rose-500/10"
            >
              <LogOut class="h-3.5 w-3.5" />
              Sign Out
            </button>
          </div>
        {/if}

        <button
          type="button"
          aria-haspopup="menu"
          aria-expanded={profileMenuOpen === 'desktop'}
          onclick={() => (profileMenuOpen = profileMenuOpen === 'desktop' ? null : 'desktop')}
          class="flex w-full items-center gap-2.5 rounded-xl px-2 py-1.5 text-left transition hover:bg-slate-800/70"
        >
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-emerald-500/35 bg-emerald-500/15 text-xs font-semibold text-emerald-300">
            {userInitial}
          </span>
          <span class="min-w-0 flex-1">
            <span class="block truncate text-xs font-semibold text-slate-100">{user.username}</span>
            <span class="block truncate text-[10px] capitalize text-slate-500">{user.role}</span>
          </span>
          <ChevronsUpDown class="h-3.5 w-3.5 shrink-0 text-slate-500" />
        </button>
      </div>
    </aside>

    {#if profileMenuOpen === 'mobile'}
      <button
        type="button"
        aria-label="Close profile menu"
        class="fixed inset-0 z-30 cursor-default md:hidden"
        onclick={() => (profileMenuOpen = null)}
      ></button>
    {/if}

    <!-- Mobile Fixed Top Header (flex-column sibling so iOS WebKit never detaches header/footer) -->
    <header class="safe-top-bar relative z-40 flex shrink-0 items-center justify-between gap-2 border-b border-slate-800/80 bg-slate-950/90 px-4 pb-2.5 backdrop-blur-md sm:px-6 md:hidden">
      {#if mobileBackTarget}
        <button
          type="button"
          onclick={mobileBackTarget.action}
          class="-ml-1.5 inline-flex min-h-[36px] items-center gap-0.5 rounded-lg px-1.5 py-1 text-sm font-medium text-emerald-400 active:bg-slate-800/70"
          aria-label="Go back to {mobileBackTarget.label}"
        >
          <ChevronLeft class="h-5 w-5 shrink-0" />
          <span class="truncate max-w-[140px]">{mobileBackTarget.label}</span>
        </button>
      {:else}
        <div class="flex min-h-[36px] items-center gap-2">
          <Wallet class="h-5 w-5 text-emerald-400" />
          <span class="font-semibold text-white">Money</span>
        </div>
      {/if}
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          onclick={() => (ui.commandPaletteOpen = true)}
          class="rounded-lg border border-slate-800 p-1.5 text-slate-400 hover:text-white"
          aria-label="Search"
        >
          <Search class="h-4 w-4" />
        </button>
        <button
          type="button"
          onclick={() => {
            const masked = ui.togglePrivacyMask();
            ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
          }}
          class="rounded-lg border border-slate-800 p-1.5 {ui.privacyMask ? 'text-amber-300' : 'text-slate-400'}"
          aria-label="Toggle privacy mask"
        >
          {#if ui.privacyMask}
            <EyeOff class="h-4 w-4" />
          {:else}
            <Eye class="h-4 w-4" />
          {/if}
        </button>
        <button
          type="button"
          onclick={() => (ui.quickAddOpen = true)}
          class="rounded-lg bg-emerald-500 p-1.5 text-slate-950"
          aria-label="Quick add transaction"
        >
          <Plus class="h-4 w-4" />
        </button>
        <div class="relative">
          <button
            type="button"
            aria-label="Open profile menu"
            aria-haspopup="menu"
            aria-expanded={profileMenuOpen === 'mobile'}
            onclick={() => (profileMenuOpen = profileMenuOpen === 'mobile' ? null : 'mobile')}
            class="flex h-8 w-8 items-center justify-center rounded-full border border-emerald-500/35 bg-emerald-500/15 text-xs font-semibold text-emerald-300 transition active:scale-95"
          >
            {userInitial}
          </button>
          {#if profileMenuOpen === 'mobile'}
            <div
              role="menu"
              aria-label="Profile menu"
              class="absolute top-full right-0 z-50 mt-2 w-56 rounded-2xl border border-slate-800 bg-slate-900 p-1.5 shadow-2xl"
            >
              <div class="px-2.5 py-2">
                <div class="truncate text-xs font-semibold text-white">{user.username}</div>
                <div class="truncate text-[10px] capitalize text-slate-400">{user.role}</div>
              </div>
              <div class="my-1 border-t border-slate-800"></div>
              <button
                type="button"
                role="menuitem"
                onclick={() => navigate('settings')}
                class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
              >
                <SettingsIcon class="h-3.5 w-3.5 text-slate-400" />
                Settings
              </button>
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  const masked = ui.togglePrivacyMask();
                  ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
                  profileMenuOpen = null;
                }}
                class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
              >
                {#if ui.privacyMask}
                  <EyeOff class="h-3.5 w-3.5 text-amber-300" />
                  Show Balances
                {:else}
                  <Eye class="h-3.5 w-3.5 text-slate-400" />
                  Hide Balances
                {/if}
              </button>
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  ui.cycleTheme();
                  ui.toast.info(`Theme: ${ui.themeMode}`);
                }}
                class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
              >
                <span class="flex items-center gap-2">
                  {#if ui.themeMode === 'system'}
                    <Monitor class="h-3.5 w-3.5 text-slate-400" />
                  {:else if ui.resolvedTheme === 'light'}
                    <Sun class="h-3.5 w-3.5 text-slate-400" />
                  {:else}
                    <Moon class="h-3.5 w-3.5 text-slate-400" />
                  {/if}
                  Theme
                </span>
                <span class="text-[11px] capitalize text-slate-400">{ui.themeMode}</span>
              </button>
              <div class="my-1 border-t border-slate-800"></div>
              {#if lockPrefs.enabled}
                <button
                  type="button"
                  role="menuitem"
                  onclick={() => lockApp()}
                  class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/10"
                >
                  <Lock class="h-3.5 w-3.5" />
                  Lock Now
                </button>
              {/if}
              <button
                type="button"
                role="menuitem"
                onclick={handleLogout}
                class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-rose-300 transition hover:bg-rose-500/10"
              >
                <LogOut class="h-3.5 w-3.5" />
                Sign Out
              </button>
            </div>
          {/if}
        </div>
      </div>
    </header>

    <!-- Main Content -->
    <main
      bind:this={mainScrollEl}
      class="mobile-scroll min-h-0 min-w-0 flex-1 overflow-y-auto overflow-x-clip overscroll-y-contain px-4 pt-4 pb-6 sm:px-6 md:overflow-visible md:pt-5 md:pb-8 lg:px-8"
    >
      <div class="mx-auto max-w-7xl">

        {#if desktopBreadcrumbs.length > 0}
          <nav aria-label="Breadcrumb" class="mb-3 hidden items-center gap-1.5 text-xs text-slate-400 md:flex">
            {#each desktopBreadcrumbs as crumb, idx}
              {#if idx > 0}
                <ChevronRight class="h-3.5 w-3.5 shrink-0 text-slate-600" />
              {/if}
              {#if crumb.action}
                <button
                  type="button"
                  onclick={crumb.action}
                  class="truncate max-w-[200px] rounded px-1 py-0.5 transition hover:bg-slate-800/70 hover:text-emerald-300"
                >
                  {crumb.label}
                </button>
              {:else if idx === desktopBreadcrumbs.length - 1}
                <span class="truncate max-w-[240px] px-1 font-medium text-slate-200" aria-current="page">
                  {crumb.label}
                </span>
              {:else}
                <span class="truncate max-w-[160px] px-1 text-slate-500">{crumb.label}</span>
              {/if}
            {/each}
          </nav>
        {/if}

        {#if activeTab === 'dashboard'}
          <Dashboard
            onNavigate={(t) => navigate(t)}
            onFilterAccount={(accID, accName) => {
              navigate('transactions', {
                query: { account: accID },
                drill: { parentTab: 'dashboard', filterLabel: accName || 'Account', clearable: true }
              });
            }}
            onFilterUncategorized={() => {
              navigate('transactions', {
                query: { category: 'uncategorized' },
                drill: { parentTab: 'dashboard', filterLabel: 'Uncategorized', clearable: true }
              });
            }}
            onOpenRetirement={(focus) => {
              navigate('goals', {
                query: focus ? { tab: 'retirement', focus } : { tab: 'retirement' },
                drill: { parentTab: 'dashboard', filterLabel: 'Retirement & Tax', clearable: false }
              });
            }}
            onOpenInvestments={(opts) => {
              navigate('investments', {
                query: opts,
                drill: {
                  parentTab: 'dashboard',
                  filterLabel:
                    opts.filter === 'missing_basis'
                      ? 'Missing Cost Basis'
                      : opts.action === 'targets'
                        ? 'Target Allocation'
                        : opts.action === 'fees'
                          ? 'Fee Drag'
                          : 'Investments',
                  clearable: false
                }
              });
            }}
            onOpenAccounts={(opts) => {
              navigate('accounts', {
                query: opts,
                drill: { parentTab: 'dashboard', filterLabel: 'Loan Terms', clearable: false }
              });
            }}
          />
        {:else if activeTab === 'budgets'}
          {#if loadedViews.budgets}
            <loadedViews.budgets
              onFilterTransactions={(catID, month, catName) => {
                navigate('transactions', {
                  query: { category: catID, month },
                  drill: {
                    parentTab: 'budgets',
                    filterLabel: catName ? `${catName} · ${month}` : month,
                    clearable: true
                  }
                });
              }}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'networth'}
          {#if loadedViews.networth}
            <loadedViews.networth />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'reports'}
          {#if loadedViews.reports}
            <loadedViews.reports
              onFilterCategory={(catID, startDate, endDate, catName) => {
                navigate('transactions', {
                  query: { category: catID, start: startDate, end: endDate },
                  drill: { parentTab: 'reports', filterLabel: catName || 'Category', clearable: true }
                });
              }}
              onFilterMerchant={(merchant, startDate, endDate) => {
                navigate('transactions', {
                  query: { search: merchant, start: startDate, end: endDate },
                  drill: { parentTab: 'reports', filterLabel: merchant, clearable: true }
                });
              }}
              onFilterTag={(tagID, startDate, endDate, tagName) => {
                navigate('transactions', {
                  query: { tag: tagID, start: startDate, end: endDate },
                  drill: { parentTab: 'reports', filterLabel: tagName ? `#${tagName}` : 'Tag', clearable: true }
                });
              }}
              onOpenRetirementPlanner={() => {
                navigate('goals', {
                  query: { tab: 'retirement' },
                  drill: { parentTab: 'reports', filterLabel: 'Retirement & Tax', clearable: false }
                });
              }}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'investments'}
          {#if loadedViews.investments}
            <loadedViews.investments
              initialSubTab={invInitTab}
              initialIssueFilter={invInitFilter}
              initialAction={invInitAction}
              actionSeq={invRouteKey}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'accounts'}
          {#if loadedViews.accounts}
            <loadedViews.accounts
              initialAction={accInitAction}
              actionSeq={accRouteKey}
              onFilterAccount={(accID, accName) => {
                navigate('transactions', {
                  query: { account: accID },
                  drill: { parentTab: 'accounts', filterLabel: accName || 'Account', clearable: true }
                });
              }}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'goals'}
          {#if loadedViews.goals}
            <loadedViews.goals
              initialTab={goalsInitTab}
              initialFocus={goalsInitFocus}
              focusSeq={goalsRouteKey}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'transactions'}
          {#if loadedViews.transactions}
            {#key txnRouteKey}
              <loadedViews.transactions
                initialAccountID={txnInitAcc}
                initialCategoryID={txnInitCat}
                initialMonth={txnInitMonth}
                initialStartDate={txnInitStart}
                initialEndDate={txnInitEnd}
                initialSearch={txnInitSearch}
                initialTagID={txnInitTag}
                onClearInitialFilters={() => {
                  txnInitAcc = '';
                  txnInitCat = '';
                  txnInitMonth = '';
                  txnInitStart = '';
                  txnInitEnd = '';
                  txnInitSearch = '';
                  txnInitTag = '';
                  drillContext = null;
                }}
                onCreateRuleFromTxn={(pattern) => {
                  rulePrefill = pattern;
                  navigate('rules', {
                    drill: {
                      parentTab: 'transactions',
                      filterLabel: pattern ? `"${pattern}"` : 'New Rule',
                      clearable: false
                    }
                  });
                }}
              />
            {/key}
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'recurring'}
          {#if loadedViews.recurring}
            <loadedViews.recurring />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'connections'}
          {#if loadedViews.connections}
            <loadedViews.connections onNavigate={(t) => navigate(t)} />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'rules'}
          {#if loadedViews.rules}
            <loadedViews.rules
              prefillPattern={rulePrefill}
              onClearPrefill={() => {
                rulePrefill = '';
                drillContext = null;
              }}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {:else if activeTab === 'more-hub'}
          <div class="space-y-4">
            <h2 class="text-2xl font-semibold text-white">More</h2>
            <div class="grid gap-3 sm:grid-cols-2">
              <button onclick={() => navigate('reports')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <BarChart3 class="h-5 w-5 text-sky-400" />
                <div>
                  <div class="font-medium text-white">Reports</div>
                  <div class="text-xs text-slate-400">Cash flow, savings rate &amp; merchants</div>
                </div>
              </button>
              <button onclick={() => navigate('investments')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <TrendingUp class="h-5 w-5 text-emerald-400" />
                <div>
                  <div class="font-medium text-white">Investments</div>
                  <div class="text-xs text-slate-400">Holdings, allocation &amp; dividends</div>
                </div>
              </button>
              <button onclick={() => navigate('recurring')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <CalendarClock class="h-5 w-5 text-sky-400" />
                <div>
                  <div class="font-medium text-white">Recurring</div>
                  <div class="text-xs text-slate-400">Bills &amp; 90-day projections</div>
                </div>
              </button>
              <button onclick={() => navigate('accounts')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <CreditCard class="h-5 w-5 text-indigo-400" />
                <div>
                  <div class="font-medium text-white">Accounts</div>
                  <div class="text-xs text-slate-400">Balances &amp; snapshots</div>
                </div>
              </button>
              <button onclick={() => navigate('goals')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <Target class="h-5 w-5 text-emerald-400" />
                <div>
                  <div class="font-medium text-white">Goals &amp; Planning</div>
                  <div class="text-xs text-slate-400">Savings targets, mortgage &amp; retirement</div>
                </div>
              </button>
              <button onclick={() => navigate('connections')} class="flex items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <div class="flex items-center gap-3">
                  <Link2 class="h-5 w-5 text-cyan-400" />
                  <div>
                    <div class="font-medium text-white">Connections</div>
                    <div class="text-xs text-slate-400">SimpleFIN &amp; Plaid sync</div>
                  </div>
                </div>
                {#if ui.badges.unhealthyConnections > 0}
                  <span class="h-2.5 w-2.5 rounded-full bg-amber-400"></span>
                {/if}
              </button>
              <button onclick={() => navigate('rules')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <Sparkles class="h-5 w-5 text-amber-400" />
                <div>
                  <div class="font-medium text-white">Rules &amp; Tags</div>
                  <div class="text-xs text-slate-400">Auto-categorization engine</div>
                </div>
              </button>
              <button onclick={() => navigate('settings')} class="flex items-center gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-4 text-left hover:border-emerald-500/40">
                <SettingsIcon class="h-5 w-5 text-slate-300" />
                <div>
                  <div class="font-medium text-white">Settings</div>
                  <div class="text-xs text-slate-400">Appearance, push, 2FA &amp; backups</div>
                </div>
              </button>
            </div>
          </div>
        {:else if activeTab === 'settings'}
          {#if loadedViews.settings}
            <loadedViews.settings
              {user}
              onUserUpdate={(u) => (user = u)}
              onLockPrefsChange={(nextPrefs, nextHasPasskeys) => {
                persistLockPrefs(nextPrefs);
                hasPasskeys = nextHasPasskeys;
                if (nextHasPasskeys) passkeyLoginAvailable = true;
                if (!nextPrefs.enabled) {
                  isLocked = false;
                  try {
                    localStorage.setItem(LOCK_FLAG_KEY, '0');
                  } catch {
                    // ignore
                  }
                }
              }}
              onTestLock={() => lockApp()}
            />
          {:else}
            <div class="h-48 animate-pulse rounded-2xl bg-slate-900/60"></div>
          {/if}
        {/if}
      </div>
    </main>

    <!-- Mobile Fixed Bottom Navigation (shrink-0 flex footer so iOS WebKit never detaches it) -->
    <nav class="safe-bottom relative z-30 shrink-0 border-t border-slate-800 bg-slate-900/95 backdrop-blur md:hidden">
      <div class="grid grid-cols-5">
        {#each mobileNavItems as item}
          <button
            onclick={() => navigate(item.id)}
            onpointerdown={() => preloadView(item.id)}
            class="relative flex flex-col items-center justify-center gap-0.5 py-2 text-[10px] font-medium transition active:scale-95 {activeTab === item.id
              ? 'text-emerald-400'
              : 'text-slate-400'}"
          >
            <span class="relative rounded-full px-3 py-0.5 {activeTab === item.id ? 'bg-emerald-500/15' : ''}">
              <item.icon class="h-5 w-5" />
              {#if item.id === 'transactions' && ui.badges.uncategorized > 0}
                <span class="absolute top-0 right-1.5 h-2 w-2 rounded-full bg-amber-400"></span>
              {:else if item.id === 'more-hub' && ui.badges.unhealthyConnections > 0}
                <span class="absolute top-0 right-1.5 h-2 w-2 rounded-full bg-amber-400"></span>
              {/if}
            </span>
            {item.label}
          </button>
        {/each}
      </div>
    </nav>
  </div>

  <CommandPalette onNavigate={(t, q) => navigate(t, q ? { query: q } : undefined)} />
  <QuickAddModal />
{/if}

{#if privacyShieldActive && user && !isLocked}
  <div class="fixed inset-0 z-[110] flex flex-col items-center justify-center gap-3 bg-slate-950">
    <div class="flex h-14 w-14 items-center justify-center rounded-2xl bg-emerald-500/15 text-emerald-400">
      <Wallet class="h-7 w-7" />
    </div>
    <div class="text-base font-semibold tracking-tight text-white">Money</div>
  </div>
{/if}

{#if !isLocked}
  <ToastStack />
  <ConfirmDialog />
{/if}

{#if needRefresh}
  <div class="fixed right-3 left-3 bottom-[calc(4.5rem+env(safe-area-inset-bottom,0px))] z-50 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-500/40 bg-slate-900 px-4 py-3 text-xs text-slate-100 shadow-2xl sm:left-auto sm:right-4 md:bottom-4">
    <span>A new version of Money is available.</span>
    <div class="flex items-center gap-2">
      <button
        onclick={() => updateSW?.(true)}
        class="rounded-lg bg-emerald-500 px-3 py-1 font-semibold text-slate-950 hover:bg-emerald-400"
      >
        Reload
      </button>
      <button onclick={() => (needRefresh = false)} class="text-slate-400 hover:text-white">Later</button>
    </div>
  </div>
{/if}
