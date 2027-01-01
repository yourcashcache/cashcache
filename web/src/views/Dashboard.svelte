<script lang="ts">
  import { onMount } from 'svelte';
  import {
    AlertTriangle,
    ArrowDown,
    ArrowDownRight,
    ArrowUp,
    ArrowUpRight,
    CalendarClock,
    Eye,
    EyeOff,
    GripVertical,
    LayoutGrid,
    RotateCcw,
    TrendingUp,
    X
  } from '@lucide/svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import MissingInfoBanner from '../components/MissingInfoBanner.svelte';
  import QuickCategorizeModal from '../components/QuickCategorizeModal.svelte';
  import Sparkline from '../components/Sparkline.svelte';
  import TaxProfileModal from '../components/TaxProfileModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { formatMoney, formatMoneyParts } from '../lib/format';
  import { dismissMissingItem as persistDismissMissing, readDismissedMissing } from '../lib/missingInfo';
  import {
    DASHBOARD_WIDGET_LABELS,
    DEFAULT_DASHBOARD_WIDGETS,
    normalizeDashboardLayout
  } from '@cashcache/core';
  import type {
    CategoryGroup,
    CFOBriefing,
    DashboardSummary,
    DashboardWidgetID,
    DashboardWidgetPref,
    DashboardWidgetWidth,
    MissingInfoItem,
    MonthlyBudgetSummary,
    NetWorthHistory,
    OnboardingStatus,
    TaxProfileResponse,
    Transaction
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    onNavigate,
    onFilterAccount,
    onFilterUncategorized,
    onOpenRetirement,
    onOpenInvestments,
    onOpenAccounts
  }: {
    onNavigate: (tab: string) => void;
    onFilterAccount?: (accountID: string, accountName?: string) => void;
    onFilterUncategorized?: () => void;
    onOpenRetirement?: (focus?: string) => void;
    onOpenInvestments?: (opts: Record<string, string>) => void;
    onOpenAccounts?: (opts: Record<string, string>) => void;
  } = $props();

  let data = $state<DashboardSummary | null>(null);
  let groups = $state<CategoryGroup[]>([]);
  let nwHistory = $state<NetWorthHistory | null>(null);
  let budgetData = $state<MonthlyBudgetSummary | null>(null);
  let loading = $state(true);
  let error = $state('');
  let dismissedAlerts = $state<string[]>([]);
  let updatingAlertRuleID = $state<string | null>(null);
  let dismissedMissing = $state<string[]>([]);
  let taxModalOpen = $state(false);
  let taxProfileData = $state<TaxProfileResponse | null>(null);
  let cfoBriefing = $state<CFOBriefing | null>(null);
  let cfoExpanded = $state(false);
  let onboarding = $state<OnboardingStatus | null>(null);
  let demoBusy = $state(false);
  let lastDataVer = ui.dataVersion;

  const LAYOUT_STORAGE_KEY = 'cashcache_dashboard_layout_v1';
  let layoutWidgets = $state<DashboardWidgetPref[]>(DEFAULT_DASHBOARD_WIDGETS.map((w) => ({ ...w })));
  let editingLayout = $state(false);
  let draggedWidgetID = $state<DashboardWidgetID | null>(null);
  let dragOverWidgetID = $state<DashboardWidgetID | null>(null);

  let visibleWidgets = $derived(layoutWidgets.filter((w) => w.visible));
  let hiddenWidgets = $derived(layoutWidgets.filter((w) => !w.visible));

  function readCachedLayout(): DashboardWidgetPref[] | null {
    try {
      const raw = localStorage.getItem(LAYOUT_STORAGE_KEY);
      if (!raw) return null;
      return normalizeDashboardLayout(JSON.parse(raw));
    } catch {
      return null;
    }
  }

  function persistLayout(next: DashboardWidgetPref[]) {
    layoutWidgets = next;
    try {
      localStorage.setItem(LAYOUT_STORAGE_KEY, JSON.stringify({ widgets: next }));
    } catch {
      // Ignore storage quota errors
    }
    void api.saveDashboardLayout({ widgets: next }).catch(() => {
      ui.toast.error('Failed to sync dashboard layout');
    });
  }

  function moveWidget(id: DashboardWidgetID, delta: -1 | 1) {
    const idx = layoutWidgets.findIndex((w) => w.id === id);
    if (idx < 0) return;
    const target = idx + delta;
    if (target < 0 || target >= layoutWidgets.length) return;
    const next = [...layoutWidgets];
    const [item] = next.splice(idx, 1);
    next.splice(target, 0, item);
    persistLayout(next);
  }

  function reorderWidget(fromID: DashboardWidgetID, toID: DashboardWidgetID) {
    if (fromID === toID) return;
    const fromIdx = layoutWidgets.findIndex((w) => w.id === fromID);
    const toIdx = layoutWidgets.findIndex((w) => w.id === toID);
    if (fromIdx < 0 || toIdx < 0) return;
    const next = [...layoutWidgets];
    const [item] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, item);
    persistLayout(next);
  }

  function setWidgetVisible(id: DashboardWidgetID, visible: boolean) {
    if (!visible && visibleWidgets.length <= 1) return;
    persistLayout(layoutWidgets.map((w) => (w.id === id ? { ...w, visible } : w)));
  }

  function cycleWidgetWidth(id: DashboardWidgetID) {
    const order: DashboardWidgetWidth[] = ['auto', 'half', 'full'];
    const next = layoutWidgets.map((w) => {
      if (w.id !== id) return w;
      const cur = order.indexOf(w.width ?? 'auto');
      return { ...w, width: order[(cur + 1) % order.length] };
    });
    persistLayout(next);
  }

  function resetLayout() {
    persistLayout(DEFAULT_DASHBOARD_WIDGETS.map((w) => ({ ...w })));
    ui.toast.success('Dashboard layout reset to default');
  }

  function widgetColSpan(pref: DashboardWidgetPref): string {
    if (pref.width === 'full') return 'lg:col-span-12';
    if (pref.width === 'half') return 'lg:col-span-6';
    switch (pref.id) {
      case 'cashflow':
      case 'upcoming_recurring':
        return 'lg:col-span-6';
      case 'accounts':
        return 'lg:col-span-4';
      case 'recent_transactions':
        return 'lg:col-span-8';
      default:
        return 'lg:col-span-12';
    }
  }

  function widgetHasContent(id: DashboardWidgetID): boolean {
    if (!data) return false;
    if (id === 'cfo_briefing') return Boolean(cfoBriefing && cfoBriefing.highlights.length > 0);
    if (id === 'attention') return visibleAlerts.length > 0 || visibleMissingInfo.length > 0;
    return true;
  }

  function dismissMissingItem(id: string) {
    dismissedMissing = persistDismissMissing(dismissedMissing, id);
  }

  let visibleMissingInfo = $derived(
    (data?.missing_info ?? []).filter((m) => !dismissedMissing.includes(m.id))
  );

  async function openTaxProfileModal() {
    try {
      taxProfileData = await api.getTaxProfile();
      taxModalOpen = true;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load tax profile';
    }
  }

  function handleMissingAction(item: MissingInfoItem) {
    switch (item.action_kind) {
      case 'tax_profile':
        void openTaxProfileModal();
        break;
      case 'investments_holdings':
        if (onOpenInvestments) {
          onOpenInvestments({
            tab: 'holdings',
            filter: item.id === 'unclassified_holdings' ? 'unclassified' : 'missing_basis'
          });
        } else {
          onNavigate('investments');
        }
        break;
      case 'investments_targets':
        if (onOpenInvestments) {
          onOpenInvestments({ tab: 'overview', action: 'targets' });
        } else {
          onNavigate('investments');
        }
        break;
      case 'investments_fees':
        if (onOpenInvestments) {
          onOpenInvestments({ tab: 'analytics', action: 'fees' });
        } else {
          onNavigate('investments');
        }
        break;
      case 'accounts':
        if (onOpenAccounts) {
          onOpenAccounts({ action: 'mortgage_terms' });
        } else {
          onNavigate('accounts');
        }
        break;
      case 'goals_retirement':
        if (onOpenRetirement) {
          onOpenRetirement(item.id === 'missing_birth_date' ? 'dob' : undefined);
        } else {
          onNavigate('goals');
        }
        break;
      case 'settings':
        onNavigate('settings');
        break;
      default:
        onNavigate('settings');
        break;
    }
  }

  let visibleAlerts = $derived(
    (data?.alerts ?? [])
      .map((a) => ({ ...a, key: `${a.kind}:${a.title}` }))
      .filter((a) => !dismissedAlerts.includes(a.key))
  );

  async function handleAcceptPriceHike(alert: (typeof visibleAlerts)[number]) {
    if (!alert.rule_id || alert.suggested_amount_cents == null) return;
    updatingAlertRuleID = alert.rule_id;
    try {
      const nextAmt = alert.suggested_amount_cents;
      await api.updateRecurring(alert.rule_id, {
        amount_cents: nextAmt,
        match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(nextAmt) * 0.15))
      });
      ui.toast.success(`Updated recurring rule to ${formatMoney(nextAmt)}`);
      await load();
    } catch (err) {
      ui.toast.error(err instanceof Error ? err.message : 'Failed to update recurring rule');
    } finally {
      updatingAlertRuleID = null;
    }
  }

  let nwSeriesValues = $derived((nwHistory?.series ?? []).map((p) => p.net_worth_cents / 100));
  let nwParts = $derived(formatMoneyParts(data?.net_worth_cents ?? 0));
  let assetsParts = $derived(formatMoneyParts(data?.total_assets_cents ?? 0));
  let liabParts = $derived(formatMoneyParts(data?.total_liabilities_cents ?? 0));
  let projParts = $derived(formatMoneyParts(data?.projected_30d_cash_cents ?? 0));

  let savingsRatePct = $derived.by(() => {
    if (!data || data.monthly_income_cents <= 0) return null;
    return Math.round((data.monthly_net_cents / data.monthly_income_cents) * 1000) / 10;
  });

  let cashFlowBar = $derived.by(() => {
    if (!data) return { incPct: 0, expPct: 0 };
    const maxVal = Math.max(data.monthly_income_cents, data.monthly_expense_cents, 1);
    return {
      incPct: Math.min(100, Math.round((data.monthly_income_cents / maxVal) * 100)),
      expPct: Math.min(100, Math.round((data.monthly_expense_cents / maxVal) * 100))
    };
  });

  let budgetPace = $derived.by(() => {
    if (!budgetData || budgetData.total_budgeted_cents <= 0) return null;
    const now = new Date();
    const day = now.getUTCDate();
    const totalDays = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 0)).getUTCDate();
    const dayPct = Math.round((day / totalDays) * 100);
    const spentPct = Math.round((budgetData.total_spent_cents / budgetData.total_budgeted_cents) * 100);
    return { day, totalDays, dayPct, spentPct, clampedSpentPct: Math.min(100, spentPct) };
  });

  let catTxn = $state<Transaction | null>(null);
  let catBusy = $state(false);
  let catError = $state('');

  async function load() {
    const curMonth = new Date().toISOString().slice(0, 7);
    const cachedDash = getCachedApi<DashboardSummary>('/dashboard');
    const cachedCats = getCachedApi<{ groups: CategoryGroup[] }>('/categories');
    const cachedNW = getCachedApi<NetWorthHistory>('/net-worth?range=1M');
    const cachedBud = getCachedApi<MonthlyBudgetSummary>(`/budgets?month=${encodeURIComponent(curMonth)}`);
    if (cachedDash) {
      data = cachedDash;
      loading = false;
    } else {
      loading = true;
    }
    if (cachedCats) groups = cachedCats.groups;
    if (cachedNW) nwHistory = cachedNW;
    if (cachedBud) budgetData = cachedBud;
    error = '';
    const [dashRes, catRes, nwRes, budRes] = await Promise.allSettled([
      api.dashboard(),
      api.listCategories(),
      api.getNetWorth('1M'),
      api.getBudgets(curMonth)
    ]);

    if (dashRes.status === 'fulfilled') {
      data = dashRes.value;
      ui.setBadges({
        uncategorized: dashRes.value.uncategorized_count,
        unhealthyConnections: dashRes.value.unhealthy_connections
      });
    } else {
      error = dashRes.reason instanceof Error ? dashRes.reason.message : 'Failed to load dashboard';
    }
    if (catRes.status === 'fulfilled') groups = catRes.value.groups;
    if (nwRes.status === 'fulfilled') nwHistory = nwRes.value;
    if (budRes.status === 'fulfilled') budgetData = budRes.value;
    loading = false;
  }

  $effect(() => {
    const ver = ui.dataVersion;
    if (ver !== lastDataVer) {
      lastDataVer = ver;
      void load();
    }
  });

  function openCategorize(txn: Transaction) {
    catTxn = txn;
    catError = '';
  }

  function closeCategorize() {
    if (catBusy) return;
    catTxn = null;
    catError = '';
  }

  async function selectCategory(
    categoryID: string,
    opts: { applySimilar: boolean; createRule: boolean }
  ) {
    if (!catTxn || catBusy) return;
    const target = catTxn;
    const prevCategoryID = target.category_id ?? '';
    const applySimilar = categoryID !== '' && opts.applySimilar;
    const createRule = categoryID !== '' && opts.createRule;
    catBusy = true;
    catError = '';
    try {
      const updated = await api.updateTransaction(target.id, {
        category_id: categoryID,
        clear_category: categoryID === '',
        apply_to_similar: applySimilar,
        create_rule: createRule
      });
      if (data) {
        data = {
          ...data,
          recent_transactions: data.recent_transactions.map((t) => (t.id === target.id ? updated : t))
        };
      }
      const extras: string[] = [];
      if (updated.similar_updated && updated.similar_updated > 0) {
        extras.push(`updated ${updated.similar_updated} similar`);
      }
      if (updated.rule_created) {
        extras.push('created auto-rule');
      }
      const label = updated.category_name || 'Uncategorized';
      if (extras.length > 0) {
        ui.toast.success(`${target.display_name} → ${label} (${extras.join(' & ')})`);
      } else {
        ui.toast.success(`${target.display_name} → ${label}`, {
          actionLabel: 'Undo',
          onAction: () => {
            api
              .updateTransaction(target.id, {
                category_id: prevCategoryID,
                clear_category: prevCategoryID === ''
              })
              .then(() => {
                ui.toast.info('Category change undone');
                void load();
              })
              .catch(() => {});
          }
        });
      }
      catTxn = null;
      try {
        const refreshed = await api.dashboard();
        data = refreshed;
        ui.setBadges({
          uncategorized: refreshed.uncategorized_count,
          unhealthyConnections: refreshed.unhealthy_connections
        });
      } catch {
        // keep optimistic local update
      }
    } catch (err) {
      catError = err instanceof Error ? err.message : 'Failed to update category';
    } finally {
      catBusy = false;
    }
  }

  async function loadFlagshipCards() {
    try {
      const [ob, cfo] = await Promise.all([
        api.getOnboardingStatus().catch(() => null),
        api.getCFOBriefing().catch(() => null)
      ]);
      onboarding = ob;
      cfoBriefing = cfo;
    } catch {
      // Non-fatal
    }
  }

  async function handleSeedDemo() {
    demoBusy = true;
    try {
      await api.seedDemoData();
      ui.toast.success('Demo household created — explore freely!');
      ui.bumpDataVersion();
      await Promise.all([load(), loadFlagshipCards()]);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create demo data';
    } finally {
      demoBusy = false;
    }
  }

  async function handleClearDemo() {
    demoBusy = true;
    try {
      await api.clearDemoData();
      ui.toast.success('Demo data removed');
      ui.bumpDataVersion();
      await Promise.all([load(), loadFlagshipCards()]);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to clear demo data';
    } finally {
      demoBusy = false;
    }
  }

  onMount(() => {
    dismissedMissing = readDismissedMissing();
    const cachedLayout = readCachedLayout();
    if (cachedLayout) layoutWidgets = cachedLayout;
    void api
      .getDashboardLayout()
      .then((res) => {
        if (res?.layout) {
          layoutWidgets = normalizeDashboardLayout(res.layout);
          try {
            localStorage.setItem(LAYOUT_STORAGE_KEY, JSON.stringify({ widgets: layoutWidgets }));
          } catch {
            // ignore
          }
        }
      })
      .catch(() => {});
    void load();
    void loadFlagshipCards();
  });
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-end justify-between gap-2">
    <div>
      <h2 class="text-2xl font-semibold text-white">Dashboard</h2>
      <p class="text-sm text-slate-400">
        {data ? `Overview for ${data.month}` : 'Loading financial snapshot...'}
      </p>
    </div>
    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={() => (editingLayout = !editingLayout)}
        class="inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition {editingLayout
          ? 'border-emerald-500/50 bg-emerald-500/15 text-emerald-200'
          : 'border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800'}"
      >
        <LayoutGrid class="h-3.5 w-3.5" />
        {editingLayout ? 'Done' : 'Customize'}
      </button>
      <button
        onclick={load}
        class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
      >
        Refresh
      </button>
    </div>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-300">{error}</div>
  {:else if loading && !data}
    <div class="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
      {#each [1, 2, 3, 4] as _}
        <div class="h-32 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
      {/each}
    </div>
    <div class="grid gap-6 lg:grid-cols-2">
      <div class="h-48 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
      <div class="h-48 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
    </div>
  {:else if data}
    {#if data.unhealthy_connections > 0}
      <button
        onclick={() => onNavigate('connections')}
        class="flex w-full items-center justify-between gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-left text-sm text-amber-200 hover:bg-amber-500/15"
      >
        <span class="inline-flex min-w-0 items-center gap-2">
          <AlertTriangle class="h-4 w-4 shrink-0 text-amber-400" />
          <span class="min-w-0">{data.unhealthy_connections} bank connection{data.unhealthy_connections === 1 ? '' : 's'} need attention</span>
        </span>
        <span class="shrink-0 whitespace-nowrap text-xs font-medium underline">Review →</span>
      </button>
    {/if}

    <!-- First-Run Onboarding / Demo Mode -->
    {#if onboarding?.has_demo_data}
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-indigo-500/40 bg-indigo-500/10 px-4 py-2.5 text-xs text-indigo-200">
        <span><strong>Demo Household Active</strong> — exploring synthetic sample accounts &amp; transactions.</span>
        <button type="button" disabled={demoBusy} onclick={handleClearDemo} class="rounded-lg bg-indigo-500 px-3 py-1 text-[11px] font-semibold text-white hover:bg-indigo-400 disabled:opacity-50">
          {demoBusy ? 'Clearing…' : 'Clear Demo Data'}
        </button>
      </div>
    {:else if onboarding && !onboarding.completed}
      <div class="rounded-2xl border border-emerald-500/35 bg-emerald-500/[0.06] p-4 text-xs">
        <div class="mb-2 text-sm font-semibold text-emerald-200">Welcome to CashCache — Get Started in 3 Steps</div>
        <div class="flex flex-wrap gap-2">
          <button type="button" onclick={openTaxProfileModal} class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 font-medium text-slate-200 hover:bg-slate-800">1. Set State &amp; Tax Profile</button>
          <button type="button" onclick={() => onNavigate('budgets')} class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 font-medium text-slate-200 hover:bg-slate-800">2. Pick Starter Categories</button>
          <button type="button" onclick={() => onNavigate('connections')} class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 font-medium text-slate-200 hover:bg-slate-800">3. Connect Bank</button>
          <button type="button" disabled={demoBusy} onclick={handleSeedDemo} class="ml-auto rounded-lg bg-emerald-500 px-3 py-1.5 font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50">
            {demoBusy ? 'Seeding…' : 'Try Demo Household'}
          </button>
        </div>
      </div>
    {/if}

    {#if editingLayout}
      <div class="space-y-2.5 rounded-2xl border border-emerald-500/35 bg-emerald-500/[0.06] p-4 text-xs">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="font-medium text-emerald-200">
            Drag cards or use the arrows to rearrange your dashboard. Changes save to your account automatically.
          </span>
          <div class="flex items-center gap-2">
            <button
              type="button"
              onclick={resetLayout}
              class="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800"
            >
              <RotateCcw class="h-3 w-3" /> Reset Default
            </button>
            <button
              type="button"
              onclick={() => (editingLayout = false)}
              class="rounded-lg bg-emerald-500 px-3 py-1 text-[11px] font-semibold text-slate-950 hover:bg-emerald-400"
            >
              Done
            </button>
          </div>
        </div>
        {#if hiddenWidgets.length > 0}
          <div class="flex flex-wrap items-center gap-1.5 pt-1">
            <span class="text-[11px] text-slate-400">Hidden:</span>
            {#each hiddenWidgets as hw (hw.id)}
              <button
                type="button"
                onclick={() => setWidgetVisible(hw.id, true)}
                class="inline-flex items-center gap-1 rounded-full border border-slate-700 bg-slate-900 px-2.5 py-0.5 text-[11px] text-slate-200 hover:border-emerald-500/50 hover:text-emerald-200"
              >
                <Eye class="h-3 w-3" /> Show {DASHBOARD_WIDGET_LABELS[hw.id]}
              </button>
            {/each}
          </div>
        {/if}
      </div>
    {/if}

    <div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
      {#each visibleWidgets as pref, idx (pref.id)}
        {#if editingLayout || widgetHasContent(pref.id)}
          <div
            role="region"
            aria-label={DASHBOARD_WIDGET_LABELS[pref.id]}
            draggable={editingLayout}
            ondragstart={(e) => {
              if (!editingLayout) return;
              draggedWidgetID = pref.id;
              e.dataTransfer?.setData('text/plain', pref.id);
              if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
            }}
            ondragover={(e) => {
              if (!editingLayout || !draggedWidgetID || draggedWidgetID === pref.id) return;
              e.preventDefault();
              dragOverWidgetID = pref.id;
            }}
            ondragleave={() => {
              if (dragOverWidgetID === pref.id) dragOverWidgetID = null;
            }}
            ondrop={(e) => {
              if (!editingLayout) return;
              e.preventDefault();
              const fromID = (e.dataTransfer?.getData('text/plain') || draggedWidgetID) as DashboardWidgetID | null;
              if (fromID && fromID !== pref.id) {
                reorderWidget(fromID, pref.id);
              }
              draggedWidgetID = null;
              dragOverWidgetID = null;
            }}
            ondragend={() => {
              draggedWidgetID = null;
              dragOverWidgetID = null;
            }}
            class="min-w-0 {widgetColSpan(pref)} {editingLayout
              ? 'rounded-2xl border border-dashed p-2 transition ' +
                (dragOverWidgetID === pref.id
                  ? 'border-emerald-400 bg-emerald-500/[0.06] ring-2 ring-emerald-500/40'
                  : 'border-slate-700 bg-slate-900/30')
              : ''} {draggedWidgetID === pref.id ? 'opacity-60' : ''}"
          >
            {#if editingLayout}
              <div class="mb-2 flex flex-wrap items-center justify-between gap-2 rounded-lg bg-slate-900 px-2.5 py-1.5 text-[11px]">
                <div class="flex min-w-0 items-center gap-1.5 font-semibold text-slate-200">
                  <GripVertical class="h-3.5 w-3.5 shrink-0 cursor-grab text-slate-400" />
                  <span class="truncate">{DASHBOARD_WIDGET_LABELS[pref.id]}</span>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    disabled={idx === 0}
                    onclick={() => moveWidget(pref.id, -1)}
                    class="rounded border border-slate-700 p-1 text-slate-300 hover:bg-slate-800 disabled:opacity-35"
                    aria-label="Move {DASHBOARD_WIDGET_LABELS[pref.id]} up"
                    title="Move up"
                  >
                    <ArrowUp class="h-3 w-3" />
                  </button>
                  <button
                    type="button"
                    disabled={idx === visibleWidgets.length - 1}
                    onclick={() => moveWidget(pref.id, 1)}
                    class="rounded border border-slate-700 p-1 text-slate-300 hover:bg-slate-800 disabled:opacity-35"
                    aria-label="Move {DASHBOARD_WIDGET_LABELS[pref.id]} down"
                    title="Move down"
                  >
                    <ArrowDown class="h-3 w-3" />
                  </button>
                  <button
                    type="button"
                    onclick={() => cycleWidgetWidth(pref.id)}
                    class="hidden rounded border border-slate-700 px-2 py-0.5 text-[10px] font-medium capitalize text-slate-300 hover:bg-slate-800 lg:inline-flex"
                    title="Cycle desktop width (Auto / Half / Full)"
                  >
                    {pref.width ?? 'auto'}
                  </button>
                  <button
                    type="button"
                    disabled={visibleWidgets.length <= 1}
                    onclick={() => setWidgetVisible(pref.id, false)}
                    class="rounded border border-slate-700 p-1 text-slate-400 hover:bg-rose-500/10 hover:text-rose-300 disabled:opacity-35"
                    aria-label="Hide {DASHBOARD_WIDGET_LABELS[pref.id]}"
                    title="Hide widget"
                  >
                    <EyeOff class="h-3 w-3" />
                  </button>
                </div>
              </div>
            {/if}

            {#if pref.id === 'kpis'}
              <div class="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
                <button
                  type="button"
                  onclick={() => onNavigate('networth')}
                  class="min-w-0 rounded-2xl border border-emerald-500/30 bg-gradient-to-br from-emerald-500/[0.09] via-slate-900/90 to-slate-900/80 p-4 text-left transition hover:border-emerald-500/50 active:scale-[0.99] sm:p-5"
                >
                  <div class="flex items-center justify-between gap-2 text-xs font-medium text-slate-400">
                    <span>Net Worth</span>
                    <TrendingUp class="h-4 w-4 shrink-0 text-emerald-400" />
                  </div>
                  <div class="mt-2 truncate text-lg font-semibold tracking-tight text-white tabular-nums sm:text-2xl">
                    <span>{nwParts.whole}</span>{#if !nwParts.masked}<span class="text-sm font-medium text-slate-400 sm:text-base">{nwParts.frac}</span>{/if}
                  </div>
                  {#if nwHistory}
                    <div class="mt-1 flex flex-wrap items-center gap-1.5">
                      <span
                        class="rounded-full px-1.5 py-0.5 text-[10px] font-semibold tabular-nums {nwHistory.change_cents >= 0
                          ? 'bg-emerald-500/15 text-emerald-300'
                          : 'bg-rose-500/15 text-rose-300'}"
                      >
                        {nwHistory.change_cents >= 0 ? '+' : ''}{formatMoney(nwHistory.change_cents)}
                        {#if !ui.privacyMask}
                          ({nwHistory.change_pct >= 0 ? '+' : ''}{nwHistory.change_pct.toFixed(1)}%)
                        {/if}
                      </span>
                      <span class="text-[10px] text-slate-500">30d</span>
                    </div>
                    <div class="mt-2">
                      <Sparkline values={nwSeriesValues} positive={nwHistory.change_cents >= 0} height={28} />
                    </div>
                  {:else}
                    <div class="mt-1 truncate text-xs text-slate-500">{data.account_count} accounts tracked</div>
                  {/if}
                </button>

                <button
                  type="button"
                  onclick={() => onNavigate('accounts')}
                  class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4 text-left transition hover:border-emerald-500/40 active:scale-[0.99] sm:p-5"
                >
                  <div class="flex items-center justify-between text-xs font-medium text-slate-400">
                    <span>Total Assets</span>
                    <ArrowUpRight class="h-4 w-4 shrink-0 text-emerald-400" />
                  </div>
                  <div class="mt-2 truncate text-lg font-semibold tracking-tight text-emerald-400 tabular-nums sm:text-2xl">
                    <span>{assetsParts.whole}</span>{#if !assetsParts.masked}<span class="text-sm font-medium text-emerald-400/65 sm:text-base">{assetsParts.frac}</span>{/if}
                  </div>
                  <div class="mt-1 truncate text-xs text-slate-500">Cash, investments &amp; property</div>
                </button>

                <button
                  type="button"
                  onclick={() => onNavigate('accounts')}
                  class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4 text-left transition hover:border-rose-500/40 active:scale-[0.99] sm:p-5"
                >
                  <div class="flex items-center justify-between text-xs font-medium text-slate-400">
                    <span>Total Liabilities</span>
                    <ArrowDownRight class="h-4 w-4 shrink-0 text-rose-400" />
                  </div>
                  <div class="mt-2 truncate text-lg font-semibold tracking-tight text-rose-400 tabular-nums sm:text-2xl">
                    <span>{liabParts.whole}</span>{#if !liabParts.masked}<span class="text-sm font-medium text-rose-400/65 sm:text-base">{liabParts.frac}</span>{/if}
                  </div>
                  <div class="mt-1 truncate text-xs text-slate-500">Cards, loans &amp; mortgages</div>
                </button>

                <button
                  type="button"
                  onclick={() => onNavigate('recurring')}
                  class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4 text-left transition hover:border-sky-500/40 active:scale-[0.99] sm:p-5"
                >
                  <div class="flex items-center justify-between text-xs font-medium text-slate-400">
                    <span class="truncate">Projected Cash (30d)</span>
                    <CalendarClock class="h-4 w-4 shrink-0 text-sky-400" />
                  </div>
                  <div class="mt-2 truncate text-lg font-semibold tracking-tight text-sky-300 tabular-nums sm:text-2xl">
                    <span>{projParts.whole}</span>{#if !projParts.masked}<span class="text-sm font-medium text-sky-300/65 sm:text-base">{projParts.frac}</span>{/if}
                  </div>
                  <div class="mt-1 truncate text-xs text-slate-500">Includes recurring bills &amp; income</div>
                </button>
              </div>
            {:else if pref.id === 'cashflow'}
              <div class="h-full min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
                <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <h3 class="text-sm font-semibold text-white">Monthly Cash Flow ({data.month})</h3>
                    {#if savingsRatePct !== null && !ui.privacyMask}
                      <span
                        class="whitespace-nowrap rounded-full px-2 py-0.5 text-[10px] font-semibold tabular-nums {savingsRatePct >= 0
                          ? 'bg-emerald-500/15 text-emerald-300'
                          : 'bg-rose-500/15 text-rose-300'}"
                      >
                        {savingsRatePct}% saved
                      </span>
                    {/if}
                  </div>
                </div>
                <div class="grid grid-cols-3 gap-2 text-center sm:gap-3">
                  <div class="min-w-0 rounded-xl bg-slate-950/70 px-2 py-2.5 sm:p-3">
                    <div class="text-xs text-slate-400">Income</div>
                    <div class="mt-1 truncate text-xs font-semibold text-emerald-400 tabular-nums sm:text-sm">
                      {formatMoney(data.monthly_income_cents)}
                    </div>
                  </div>
                  <div class="min-w-0 rounded-xl bg-slate-950/70 px-2 py-2.5 sm:p-3">
                    <div class="text-xs text-slate-400">Expenses</div>
                    <div class="mt-1 truncate text-xs font-semibold text-rose-400 tabular-nums sm:text-sm">
                      {formatMoney(data.monthly_expense_cents)}
                    </div>
                  </div>
                  <div class="min-w-0 rounded-xl bg-slate-950/70 px-2 py-2.5 sm:p-3">
                    <div class="text-xs text-slate-400">Net</div>
                    <div
                      class="mt-1 truncate text-xs font-semibold tabular-nums sm:text-sm {data.monthly_net_cents >= 0
                        ? 'text-emerald-300'
                        : 'text-rose-300'}"
                    >
                      {formatMoney(data.monthly_net_cents)}
                    </div>
                  </div>
                </div>

                <!-- Visual Income vs. Expense Bars -->
                <div class="mt-4 space-y-2 text-[11px]">
                  <div class="flex items-center gap-2">
                    <span class="w-16 shrink-0 text-slate-400">Income</span>
                    <div class="h-2 flex-1 overflow-hidden rounded-full bg-slate-800">
                      <div class="h-full rounded-full bg-emerald-500 transition-all duration-300" style="width: {cashFlowBar.incPct}%"></div>
                    </div>
                  </div>
                  <div class="flex items-center gap-2">
                    <span class="w-16 shrink-0 text-slate-400">Expenses</span>
                    <div class="h-2 flex-1 overflow-hidden rounded-full bg-slate-800">
                      <div class="h-full rounded-full bg-rose-500 transition-all duration-300" style="width: {cashFlowBar.expPct}%"></div>
                    </div>
                  </div>
                </div>

                <!-- Monthly Budget Pace -->
                {#if budgetPace && budgetData}
                  <button
                    type="button"
                    onclick={() => onNavigate('budgets')}
                    class="mt-4 block w-full rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-left transition hover:border-emerald-500/40"
                  >
                    <div class="mb-1.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                      <span class="font-medium text-slate-200">
                        Budget Pace · <span class="text-slate-400">Day {budgetPace.day}/{budgetPace.totalDays}</span>
                      </span>
                      <span class="tabular-nums {budgetPace.spentPct > 100 ? 'text-rose-400' : budgetPace.spentPct > budgetPace.dayPct + 10 ? 'text-amber-300' : 'text-emerald-300'}">
                        {formatMoney(budgetData.total_spent_cents)} / {formatMoney(budgetData.total_budgeted_cents)}
                      </span>
                    </div>
                    <div class="relative h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        class="h-full rounded-full transition-all duration-300 {budgetPace.spentPct > 100 ? 'bg-rose-500' : budgetPace.spentPct >= 85 ? 'bg-amber-400' : 'bg-emerald-500'}"
                        style="width: {budgetPace.clampedSpentPct}%"
                      ></div>
                      <div
                        class="absolute top-0 bottom-0 w-0.5 bg-sky-300 shadow"
                        style="left: {budgetPace.dayPct}%"
                        title="Today ({budgetPace.dayPct}% of month)"
                      ></div>
                    </div>
                  </button>
                {/if}
              </div>
            {:else if pref.id === 'upcoming_recurring'}
              <div class="h-full min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
                <div class="mb-3 flex items-center justify-between gap-2">
                  <h3 class="text-sm font-semibold text-white">Upcoming Recurring (30d)</h3>
                  <button
                    onclick={() => onNavigate('recurring')}
                    class="shrink-0 text-xs font-medium text-emerald-400 hover:text-emerald-300"
                  >
                    View all →
                  </button>
                </div>
                {#if data.upcoming_recurring.length === 0}
                  <p class="py-4 text-sm text-slate-500">
                    No upcoming recurring items scheduled. Add bills or paychecks in Recurring.
                  </p>
                {:else}
                  <div class="divide-y divide-slate-800/80">
                    {#each data.upcoming_recurring as item}
                      <div class="flex items-center justify-between gap-2 py-2.5 text-sm">
                        <div class="min-w-0 flex-1">
                          <div class="truncate font-medium text-slate-100">{item.rule_name}</div>
                          <div class="truncate text-xs text-slate-500">{item.due_date} · {item.account_name}</div>
                        </div>
                        <div
                          class="shrink-0 pl-2 font-medium whitespace-nowrap tabular-nums {item.amount_cents >= 0
                            ? 'text-emerald-400'
                            : 'text-slate-200'}"
                        >
                          {formatMoney(item.amount_cents)}
                        </div>
                      </div>
                    {/each}
                  </div>
                {/if}
              </div>
            {:else if pref.id === 'accounts'}
              <div class="h-full min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
                <div class="mb-3 flex items-center justify-between gap-2">
                  <h3 class="text-sm font-semibold text-white">Accounts</h3>
                  <button
                    onclick={() => onNavigate('accounts')}
                    class="shrink-0 text-xs font-medium text-emerald-400 hover:text-emerald-300"
                  >
                    Manage →
                  </button>
                </div>
                {#if data.accounts.length === 0}
                  <p class="py-4 text-sm text-slate-500">No accounts yet. Add your first account to begin.</p>
                {:else}
                  <div class="divide-y divide-slate-800/80">
                    {#each data.accounts as acc}
                      <div class="flex items-center justify-between gap-2 py-2.5 text-sm">
                        <button
                          onclick={() => onFilterAccount?.(acc.id, acc.custom_name || acc.name)}
                          class="flex min-w-0 flex-1 items-center gap-2.5 text-left hover:text-emerald-300"
                        >
                          <InstitutionIcon
                            iconUrl={acc.icon_url}
                            institutionName={acc.institution_name}
                            accountName={acc.name}
                            provider={acc.provider}
                            accountType={acc.type}
                            accountSubtype={acc.subtype}
                            brandColor={acc.brand_color}
                            size="sm"
                          />
                          <div class="min-w-0 flex-1">
                            <div class="truncate font-medium text-slate-100">{acc.name}</div>
                            <div class="flex flex-wrap items-center gap-1 text-xs capitalize text-slate-500">
                              <span class="truncate">{acc.subtype}</span>
                              {#if (acc.ownership_pct ?? 100) < 100}
                                <span class="rounded bg-indigo-500/15 px-1.5 py-0.5 text-[10px] font-medium normal-case text-indigo-300">
                                  {acc.ownership_pct}%
                                </span>
                              {/if}
                            </div>
                          </div>
                        </button>
                        <div class="shrink-0 pl-2 font-medium whitespace-nowrap text-slate-200 tabular-nums">
                          {formatMoney(acc.effective_balance_cents ?? acc.current_balance_cents, acc.currency)}
                        </div>
                      </div>
                    {/each}
                  </div>
                {/if}
              </div>
            {:else if pref.id === 'recent_transactions'}
              <div class="h-full min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
                <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <h3 class="text-sm font-semibold text-white">Recent Transactions</h3>
                    {#if data.uncategorized_count > 0}
                      <button
                        type="button"
                        onclick={() => (onFilterUncategorized ? onFilterUncategorized() : onNavigate('transactions'))}
                        class="rounded-full border border-sky-500/35 bg-sky-500/10 px-2.5 py-0.5 text-[11px] font-medium text-sky-200 hover:bg-sky-500/20"
                      >
                        {data.uncategorized_count} waiting for review →
                      </button>
                    {/if}
                  </div>
                  <button
                    onclick={() => onNavigate('transactions')}
                    class="shrink-0 text-xs font-medium text-emerald-400 hover:text-emerald-300"
                  >
                    View ledger →
                  </button>
                </div>

                {#if data.recent_transactions.length === 0}
                  <p class="py-6 text-sm text-slate-500">
                    No transactions yet. Add one manually or import a bank CSV.
                  </p>
                {:else}
                  <!-- Mobile Stacked List -->
                  <div class="divide-y divide-slate-800/70 sm:hidden">
                    {#each data.recent_transactions as txn}
                      <button
                        type="button"
                        onclick={() => openCategorize(txn)}
                        class="block w-full min-w-0 rounded-lg px-1 py-2.5 text-left transition hover:bg-slate-800/40 active:bg-slate-800/70"
                      >
                        <div class="flex min-w-0 items-start justify-between gap-3">
                          <div class="min-w-0 flex-1 truncate text-sm font-medium text-slate-100" title={txn.display_name}>
                            {txn.display_name}
                          </div>
                          <div
                            class="shrink-0 text-sm font-medium whitespace-nowrap tabular-nums {txn.amount_cents >= 0
                              ? 'text-emerald-400'
                              : 'text-slate-100'}"
                          >
                            {formatMoney(txn.amount_cents, txn.currency)}
                          </div>
                        </div>
                        <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
                          <span class="whitespace-nowrap">{txn.date}</span>
                          <span>·</span>
                          <span class="truncate">{txn.account_name}</span>
                          {#if txn.category_name}
                            <span class="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] whitespace-nowrap text-slate-200">{txn.category_name}</span>
                          {:else}
                            <span class="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[10px] text-amber-300">Uncategorized</span>
                          {/if}
                        </div>
                      </button>
                    {/each}
                  </div>

                  <!-- Tablet / Desktop Table -->
                  <div class="hidden overflow-x-auto sm:block">
                    <table class="w-full min-w-[520px] text-left text-sm">
                      <thead class="border-b border-slate-800 text-xs text-slate-400">
                        <tr>
                          <th class="pr-3 pb-2 font-medium whitespace-nowrap">Date</th>
                          <th class="px-3 pb-2 font-medium whitespace-nowrap">Description</th>
                          <th class="px-3 pb-2 font-medium whitespace-nowrap">Category</th>
                          <th class="pb-2 pl-3 text-right font-medium whitespace-nowrap">Amount</th>
                        </tr>
                      </thead>
                      <tbody class="divide-y divide-slate-800/70">
                        {#each data.recent_transactions as txn}
                          <tr class="transition hover:bg-slate-800/40">
                            <td class="py-2.5 pr-3 whitespace-nowrap text-xs text-slate-400">{txn.date}</td>
                            <td class="px-3 py-2.5">
                              <div class="max-w-[180px] xl:max-w-[200px] 2xl:max-w-[280px]">
                                <button
                                  type="button"
                                  onclick={() => openCategorize(txn)}
                                  class="block max-w-full text-left hover:text-emerald-300"
                                  title="Click to categorize {txn.display_name}"
                                >
                                  <div class="truncate font-medium text-slate-100">{txn.display_name}</div>
                                  <div class="mt-0.5 truncate text-xs text-slate-500">{txn.account_name}</div>
                                </button>
                              </div>
                            </td>
                            <td class="px-3 py-2.5 text-xs whitespace-nowrap">
                              <button
                                type="button"
                                onclick={() => openCategorize(txn)}
                                class="transition hover:opacity-85"
                                title="Change category"
                              >
                                {#if txn.category_name}
                                  <span class="inline-block max-w-[125px] truncate rounded-full bg-slate-800 px-2 py-0.5 align-middle text-slate-200 hover:bg-slate-700">
                                    {txn.category_name}
                                  </span>
                                {:else}
                                  <span class="inline-block rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 align-middle text-amber-300 hover:bg-amber-500/20">
                                    Uncategorized
                                  </span>
                                {/if}
                              </button>
                            </td>
                            <td
                              class="py-2.5 pl-3 text-right font-medium whitespace-nowrap tabular-nums {txn.amount_cents >= 0
                                ? 'text-emerald-400'
                                : 'text-slate-100'}"
                            >
                              {formatMoney(txn.amount_cents, txn.currency)}
                            </td>
                          </tr>
                        {/each}
                      </tbody>
                    </table>
                  </div>
                {/if}
              </div>
            {:else if pref.id === 'cfo_briefing'}
              {#if cfoBriefing && cfoBriefing.highlights.length > 0}
                <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-4 text-xs">
                  <button type="button" onclick={() => (cfoExpanded = !cfoExpanded)} class="flex w-full flex-wrap items-center justify-between gap-2 text-left">
                    <span class="font-semibold text-white">Monthly CFO Briefing ({cfoBriefing.month})</span>
                    <span class="text-[11px] text-slate-400 tabular-nums">
                      Savings {cfoBriefing.savings_rate_pct.toFixed(1)}% · Retire Success {cfoBriefing.retirement_success_pct.toFixed(0)}% · {cfoExpanded ? 'Hide' : 'Show highlights'}
                    </span>
                  </button>
                  {#if cfoExpanded}
                    <ul class="mt-2.5 list-disc space-y-1 pl-4 text-slate-300">
                      {#each cfoBriefing.highlights as h}
                        <li>{h}</li>
                      {/each}
                    </ul>
                  {/if}
                </div>
              {:else if editingLayout}
                <div class="rounded-2xl border border-slate-800 bg-slate-900/60 p-4 text-xs text-slate-500">
                  Monthly CFO Briefing (appears automatically once monthly data is available).
                </div>
              {/if}
            {:else if pref.id === 'attention'}
              {#if visibleAlerts.length > 0 || visibleMissingInfo.length > 0}
                <div class="space-y-3">
                  {#if visibleAlerts.length > 0}
                    <div class="space-y-2">
                      {#each visibleAlerts as alert}
                        <div
                          class="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border px-4 py-2.5 text-xs {alert.severity === 'warning'
                            ? 'border-amber-500/40 bg-amber-500/10 text-amber-200'
                            : 'border-sky-500/40 bg-sky-500/10 text-sky-200'}"
                        >
                          <button
                            type="button"
                            onclick={() => alert.action_tab && onNavigate(alert.action_tab)}
                            class="min-w-0 flex-1 text-left hover:underline"
                          >
                            <span class="font-semibold">{alert.title}</span>
                            <span class="ml-1.5 opacity-85">{alert.detail}</span>
                          </button>
                          <div class="flex shrink-0 items-center gap-2">
                            {#if alert.kind === 'price_hike' && alert.rule_id && alert.suggested_amount_cents != null}
                              <button
                                type="button"
                                disabled={updatingAlertRuleID === alert.rule_id}
                                onclick={() => void handleAcceptPriceHike(alert)}
                                class="rounded-lg border border-amber-400/40 bg-amber-500/20 px-2.5 py-1 text-[11px] font-semibold text-amber-100 hover:bg-amber-500/30 disabled:opacity-60"
                              >
                                {updatingAlertRuleID === alert.rule_id
                                  ? 'Updating...'
                                  : `Update rule to ${formatMoney(alert.suggested_amount_cents)}`}
                              </button>
                            {/if}
                            <button
                              type="button"
                              onclick={() => (dismissedAlerts = [...dismissedAlerts, alert.key])}
                              class="shrink-0 opacity-70 hover:opacity-100"
                              aria-label="Dismiss alert"
                            >
                              <X class="h-3.5 w-3.5" />
                            </button>
                          </div>
                        </div>
                      {/each}
                    </div>
                  {/if}
                  <MissingInfoBanner
                    items={visibleMissingInfo}
                    title="Complete your profile ({visibleMissingInfo.length} item{visibleMissingInfo.length === 1 ? '' : 's'})"
                    subtitle="Used for tax savings, fee drag & retirement estimates"
                    onAction={handleMissingAction}
                    onDismiss={dismissMissingItem}
                  />
                </div>
              {:else if editingLayout}
                <div class="rounded-2xl border border-slate-800 bg-slate-900/60 p-4 text-xs text-slate-500">
                  Alerts &amp; Profile Setup (hidden automatically when everything is complete).
                </div>
              {/if}
            {/if}
          </div>
        {/if}
      {/each}
    </div>
  {/if}
</div>

<QuickCategorizeModal
  txn={catTxn}
  {groups}
  busy={catBusy}
  error={catError}
  onClose={closeCategorize}
  onSelect={selectCategory}
/>

{#if taxModalOpen && taxProfileData}
  <TaxProfileModal
    profile={taxProfileData.profile}
    states={taxProfileData.states}
    resolved={taxProfileData.resolved}
    onClose={() => (taxModalOpen = false)}
    onSaved={(profile, resolved) => {
      taxProfileData = taxProfileData ? { ...taxProfileData, profile, resolved, saved: true } : null;
      void load();
    }}
  />
{/if}
