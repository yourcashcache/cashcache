<script lang="ts">
  import { onMount } from 'svelte';
  import { registerSW } from 'virtual:pwa-register';
  import { ChevronRight, WifiOff } from '@lucide/svelte';
  import AppLockScreen from './components/AppLockScreen.svelte';
  import BrandLogo from './components/BrandLogo.svelte';
  import CommandPalette from './components/CommandPalette.svelte';
  import ConfirmDialog from './components/ConfirmDialog.svelte';
  import MobileNavDrawer from './components/MobileNavDrawer.svelte';
  import MobileNavHeader from './components/MobileNavHeader.svelte';
  import QuickAddModal from './components/QuickAddModal.svelte';
  import SidebarNav from './components/SidebarNav.svelte';
  import ToastStack from './components/ToastStack.svelte';
  import { api, invalidateApiCache, setAuthHandlers } from './lib/api';
  import { clearDismissedMissing } from './lib/missingInfo';
  import {
    PATH_TO_TAB,
    TAB_GROUP_LABELS,
    TAB_SHORT_LABELS,
    TAB_TITLES,
    TAB_TO_PATH
  } from './lib/nav';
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
    if (tab === 'dashboard') return;
    const key = tab === 'assets' ? 'accounts' : tab;
    if (loadedViews[key as keyof LoadedViews] || pendingViewLoads.has(key)) return;
    const loader = (async () => {
      switch (key) {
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
    pendingViewLoads.set(key, loader);
    void loader.finally(() => pendingViewLoads.delete(key));
  }

  $effect(() => {
    preloadView(activeTab);
  });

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
  let drillContext = $state<DrillContext | null>(null);
  let offline = $state(false);
  let needRefresh = $state(false);
  let profileMenuOpen = $state<'mobile' | 'desktop' | null>(null);
  let mobileDrawerOpen = $state(false);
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
    if (activeTab === 'dashboard') return [];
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
    return null;
  });

  function navigate(
    tab: string,
    opts?: { replace?: boolean; query?: Record<string, string>; drill?: DrillContext | null }
  ) {
    profileMenuOpen = null;
    mobileDrawerOpen = false;
    const resolvedTab = tab === 'more' || tab === 'more-hub' ? 'dashboard' : (TAB_TO_PATH[tab] ? tab : 'dashboard');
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
    document.title = TAB_TITLES[resolvedTab] ?? 'CashCache';

    if (resolvedTab !== prevTab) {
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
    mobileDrawerOpen = false;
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
    authError = lastErr instanceof Error ? lastErr.message : 'Unable to reach the CashCache server.';
    loadingAuth = false;
  }

  async function handleLogout() {
    profileMenuOpen = null;
    mobileDrawerOpen = false;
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

    // Clear authenticated institution icons SW cache (both current and legacy names).
    if ('caches' in window) {
      await caches.delete('cashcache-institution-icons').catch(() => {});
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
    document.title = TAB_TITLES[activeTab] ?? 'CashCache';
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
      document.title = TAB_TITLES[next.tab] ?? 'CashCache';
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
          document.title = TAB_TITLES[nextLoc.tab] ?? 'CashCache';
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
      if (!typing && (e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'b') {
        e.preventDefault();
        ui.toggleSidebarCollapsed();
        return;
      }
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
  <div class="flex min-h-screen bg-slate-950 text-slate-100">
    <SidebarNav
      {activeTab}
      {user}
      {userInitial}
      lockEnabled={lockPrefs.enabled}
      profileMenuOpen={profileMenuOpen === 'desktop'}
      onToggleProfileMenu={() => (profileMenuOpen = profileMenuOpen === 'desktop' ? null : 'desktop')}
      onCloseProfileMenu={() => (profileMenuOpen = null)}
      onNavigate={(t) => navigate(t)}
      onPreload={(t) => preloadView(t)}
      onLock={() => lockApp()}
      onLogout={handleLogout}
    />

    <MobileNavDrawer
      open={mobileDrawerOpen}
      {activeTab}
      {user}
      {userInitial}
      lockEnabled={lockPrefs.enabled}
      onClose={() => (mobileDrawerOpen = false)}
      onNavigate={(t) => navigate(t)}
      onPreload={(t) => preloadView(t)}
      onLock={() => lockApp()}
      onLogout={handleLogout}
    />

    <div class="flex min-w-0 flex-1 flex-col">
      <MobileNavHeader
        {activeTab}
        {mobileBackTarget}
        {user}
        {userInitial}
        lockEnabled={lockPrefs.enabled}
        profileMenuOpen={profileMenuOpen === 'mobile'}
        drawerOpen={mobileDrawerOpen}
        onOpenDrawer={() => {
          profileMenuOpen = null;
          mobileDrawerOpen = true;
        }}
        onToggleProfileMenu={() => (profileMenuOpen = profileMenuOpen === 'mobile' ? null : 'mobile')}
        onCloseProfileMenu={() => (profileMenuOpen = null)}
        onNavigate={(t) => navigate(t)}
        onLock={() => lockApp()}
        onLogout={handleLogout}
      />

      <!-- Main Content -->
      <main class="min-w-0 flex-1 overflow-x-clip px-4 pt-4 pb-[calc(2rem+env(safe-area-inset-bottom,0px))] sm:px-6 md:pt-5 md:pb-8 lg:px-8">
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
        {:else if activeTab === 'accounts' || activeTab === 'assets'}
          {#if loadedViews.accounts}
            <loadedViews.accounts
              mode={activeTab === 'assets' ? 'assets' : 'accounts'}
              initialAction={activeTab === 'accounts' ? accInitAction : ''}
              actionSeq={accRouteKey}
              onNavigate={(tab) => navigate(tab)}
              onFilterAccount={(accID, accName) => {
                navigate('transactions', {
                  query: { account: accID },
                  drill: { parentTab: activeTab, filterLabel: accName || 'Account', clearable: true }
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
    </div>
  </div>

  <CommandPalette onNavigate={(t, q) => navigate(t, q ? { query: q } : undefined)} />
  <QuickAddModal />
{/if}

{#if privacyShieldActive && user && !isLocked}
  <div class="fixed inset-0 z-[110] flex flex-col items-center justify-center gap-3 bg-slate-950">
    <div class="flex h-14 w-14 items-center justify-center rounded-2xl bg-emerald-500/15 text-emerald-400">
      <BrandLogo class="h-8 w-8" />
    </div>
    <div class="text-base font-semibold tracking-tight text-white">CashCache</div>
  </div>
{/if}

{#if !isLocked}
  <ToastStack />
  <ConfirmDialog />
{/if}

{#if needRefresh}
  <div class="fixed right-3 left-3 bottom-[calc(1rem+env(safe-area-inset-bottom,0px))] z-50 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-500/40 bg-slate-900 px-4 py-3 text-xs text-slate-100 shadow-2xl sm:left-auto sm:right-4 md:bottom-4">
    <span>A new version of CashCache is available.</span>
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
