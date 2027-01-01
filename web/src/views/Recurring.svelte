<script lang="ts">
  import { onMount } from 'svelte';
  import {
    AlertTriangle,
    ArrowDownRight,
    ArrowUpRight,
    CalendarClock,
    Check,
    Pause,
    Pencil,
    Play,
    Plus,
    SkipForward,
    Sparkles,
    Trash2,
    TrendingDown,
    TrendingUp,
    X
  } from '@lucide/svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import RecurringRuleModal from '../components/RecurringRuleModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { chartTheme, dateXAxis, zoomedValueYAxis } from '../lib/charts';
  import { formatMoney, todayISO } from '../lib/format';
  import type {
    Account,
    AccountProjection,
    CategoryGroup,
    DailyBalancePoint,
    ProjectedEvent,
    ProjectionSummary,
    RecurringRule,
    RecurringSuggestion
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  const DISMISSED_KEY = 'money_dismissed_recurring';
  const HORIZONS = [
    { days: 30, label: '30D' },
    { days: 60, label: '60D' },
    { days: 90, label: '90D' },
    { days: 180, label: '6M' },
    { days: 365, label: '1Y' }
  ] as const;

  let horizonDays = $state(90);
  let accounts = $state<Account[]>([]);
  let accountByID = $derived(new Map(accounts.map((a) => [a.id, a])));
  let groups = $state<CategoryGroup[]>([]);
  let rules = $state<RecurringRule[]>([]);
  let suggestions = $state<RecurringSuggestion[]>([]);
  let scannedCount = $state(0);
  let lookbackDays = $state(400);
  let scanning = $state(false);
  let dismissedKeys = $state<string[]>([]);
  let notice = $state('');
  let projections = $state<ProjectionSummary | null>(null);
  let chartScope = $state<string>('__liquid_cash__');
  let chartScopeInitialized = $state(false);
  let showAllAccounts = $state(false);
  let loading = $state(true);
  let error = $state('');

  let modalOpen = $state(false);
  let editingRule = $state<RecurringRule | null>(null);
  let updatingRuleAmountID = $state<string | null>(null);

  function suggestionKey(s: RecurringSuggestion): string {
    return `${s.account_id}|${(s.match_pattern || s.suggested_name).toLowerCase().trim()}`;
  }

  let visibleSuggestions = $derived(
    suggestions.filter((s) => !dismissedKeys.includes(suggestionKey(s)))
  );
  let highConfidenceSuggestions = $derived(
    visibleSuggestions.filter((s) => s.confidence === 'high')
  );
  let dismissedCount = $derived(suggestions.length - visibleSuggestions.length);

  function loadDismissed() {
    try {
      const raw = localStorage.getItem(DISMISSED_KEY);
      dismissedKeys = raw ? (JSON.parse(raw) as string[]) : [];
    } catch {
      dismissedKeys = [];
    }
  }

  function saveDismissed(keys: string[]) {
    dismissedKeys = keys;
    try {
      localStorage.setItem(DISMISSED_KEY, JSON.stringify(keys));
    } catch {
      // ignore storage quota errors
    }
  }

  function dismissSuggestion(s: RecurringSuggestion) {
    const k = suggestionKey(s);
    if (!dismissedKeys.includes(k)) {
      saveDismissed([...dismissedKeys, k]);
    }
  }

  function resetDismissed() {
    saveDismissed([]);
  }

  function normalizeMonthlyCents(r: RecurringRule): number {
    const interval = Math.max(1, r.interval_count || 1);
    const amt = r.amount_cents / interval;
    switch (r.frequency) {
      case 'daily':
        return Math.round(amt * 30.4375);
      case 'weekly':
        return Math.round((amt * 52) / 12);
      case 'biweekly':
        return Math.round((amt * 26) / 12);
      case 'semimonthly':
        return Math.round(amt * 2);
      case 'quarterly':
        return Math.round(amt / 3);
      case 'yearly':
        return Math.round(amt / 12);
      default:
        return Math.round(amt);
    }
  }

  let kpiSummary = $derived.by(() => {
    let monthlyBills = 0;
    let monthlyIncome = 0;
    for (const r of rules) {
      if (!r.is_active || r.type === 'transfer') continue;
      const m = normalizeMonthlyCents(r);
      if (m < 0 || r.type === 'expense') monthlyBills += Math.abs(m);
      else if (m > 0 || r.type === 'income') monthlyIncome += Math.abs(m);
    }
    const netMonthly = monthlyIncome - monthlyBills;

    const depProjs = (projections?.accounts ?? []).filter((a) => a.account_type === 'depository');
    let currentCash = 0;
    let lowWater: { cents: number; date: string; accountName: string } | null = null;
    for (const a of depProjs) {
      currentCash += a.current_balance_cents;
      if (!lowWater || a.lowest_balance_cents < lowWater.cents) {
        lowWater = {
          cents: a.lowest_balance_cents,
          date: a.lowest_balance_date,
          accountName: a.account_name
        };
      }
    }
    const projected30dCash = projections?.projected_30d_cash_cents ?? currentCash;
    const cash30dDelta = projected30dCash - currentCash;
    return {
      monthlyBills,
      annualBills: monthlyBills * 12,
      monthlyIncome,
      netMonthly,
      currentCash,
      projected30dCash,
      cash30dDelta,
      lowWater
    };
  });

  let accountsWithRules = $derived.by(() => {
    const s = new Set<string>();
    for (const r of rules) {
      if (!r.is_active) continue;
      s.add(r.account_id);
      if (r.transfer_account_id) s.add(r.transfer_account_id);
    }
    return s;
  });

  let liquidCashSeries = $derived.by((): DailyBalancePoint[] => {
    if (!projections) return [];
    const depProjs = projections.accounts.filter((a) => a.account_type === 'depository');
    if (depProjs.length === 0) return [];
    const len = depProjs[0].points.length;
    const out: DailyBalancePoint[] = [];
    for (let i = 0; i < len; i++) {
      let sum = 0;
      for (const a of depProjs) sum += a.points[i]?.balance_cents ?? 0;
      out.push({ date: depProjs[0].points[i].date, balance_cents: sum });
    }
    return out;
  });

  function isActiveRunwayAccount(acc: AccountProjection): boolean {
    if (acc.account_type === 'depository') return true;
    if (accountsWithRules.has(acc.account_id)) return true;
    const endBal = acc.points[acc.points.length - 1]?.balance_cents ?? acc.current_balance_cents;
    return endBal !== acc.current_balance_cents || acc.lowest_balance_cents !== acc.current_balance_cents;
  }

  let activeRunwayAccounts = $derived(
    (projections?.accounts ?? []).filter(isActiveRunwayAccount)
  );
  let visibleRunwayAccounts = $derived(
    showAllAccounts || activeRunwayAccounts.length === 0
      ? (projections?.accounts ?? [])
      : activeRunwayAccounts
  );
  let visibleRunwayRows = $derived(
    visibleRunwayAccounts.map((acc) => {
      const endCents = acc.points[acc.points.length - 1]?.balance_cents ?? acc.current_balance_cents;
      return {
        acc,
        meta: accountByID.get(acc.account_id),
        endCents,
        netDelta: endCents - acc.current_balance_cents,
        isLowCashAlert: acc.account_type === 'depository' && acc.lowest_balance_cents < 0,
        isSelected: chartScope === acc.account_id,
        spark: sparklinePath(acc.points)
      };
    })
  );
  let hiddenAccountsCount = $derived(
    Math.max(0, (projections?.accounts ?? []).length - activeRunwayAccounts.length)
  );

  let selectedChartAccount = $derived(
    chartScope !== '__liquid_cash__' && chartScope !== '__net_worth__'
      ? (projections?.accounts.find((a) => a.account_id === chartScope) ?? null)
      : null
  );

  let activeScopeLabel = $derived(
    chartScope === '__liquid_cash__'
      ? 'Liquid Cash'
      : chartScope === '__net_worth__'
        ? 'Total Net Worth'
        : (selectedChartAccount?.account_name ?? 'Account Balance')
  );

  let eventsByDateForScope = $derived.by(() => {
    const map = new Map<string, ProjectedEvent[]>();
    if (!projections) return map;
    const depIDs = new Set(
      projections.accounts.filter((a) => a.account_type === 'depository').map((a) => a.account_id)
    );
    for (const evt of projections.upcoming_events) {
      let relevant = false;
      if (chartScope === '__net_worth__') {
        relevant = true;
      } else if (chartScope === '__liquid_cash__') {
        relevant =
          depIDs.has(evt.account_id) ||
          (evt.transfer_account_id != null && depIDs.has(evt.transfer_account_id));
      } else {
        relevant = evt.account_id === chartScope || evt.transfer_account_id === chartScope;
      }
      if (!relevant) continue;
      let list = map.get(evt.due_date);
      if (!list) {
        list = [];
        map.set(evt.due_date, list);
      }
      list.push(evt);
    }
    return map;
  });

  let projChartOption = $derived.by((): EChartsCoreOption => {
    if (!projections) return {};
    const seriesPoints =
      chartScope === '__liquid_cash__'
        ? liquidCashSeries
        : chartScope === '__net_worth__'
          ? projections.net_worth_series
          : (selectedChartAccount?.points ?? []);
    if (seriesPoints.length === 0) return {};

    const ct = chartTheme();
    const vals = seriesPoints.map((p) => p.balance_cents / 100);
    const minVal = Math.min(...vals);
    const maxVal = Math.max(...vals);
    const span = maxVal - minVal;
    const showZeroLine = minVal < 0 || (minVal > 0 && minVal < Math.max(500, span * 0.25));
    const accent =
      chartScope === '__liquid_cash__'
        ? '#10b981'
        : chartScope === '__net_worth__'
          ? '#38bdf8'
          : '#a78bfa';
    const areaColor =
      chartScope === '__liquid_cash__'
        ? 'rgba(16, 185, 129, 0.14)'
        : chartScope === '__net_worth__'
          ? 'rgba(56, 189, 248, 0.14)'
          : 'rgba(167, 139, 250, 0.14)';

    const evMap = eventsByDateForScope;
    const pointData = seriesPoints.map((p) => {
      const hasEvents = evMap.has(p.date);
      return {
        value: p.balance_cents / 100,
        symbol: 'circle',
        symbolSize: hasEvents ? 6 : 0,
        itemStyle: hasEvents
          ? { color: accent, borderColor: ct.tooltipBg, borderWidth: 1.5 }
          : undefined
      };
    });

    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        renderMode: 'richText',
        confine: true,
        backgroundColor: ct.tooltipBg,
        borderColor: ct.tooltipBorder,
        textStyle: { color: ct.tooltipText, fontSize: 12 },
        formatter: (params: unknown) => {
          const arr = Array.isArray(params) ? params : [params];
          const first = (arr[0] ?? {}) as { dataIndex?: number; axisValue?: string };
          const idx = first.dataIndex ?? 0;
          const pt = seriesPoints[idx];
          if (!pt) return '';
          const lines: string[] = [
            pt.date,
            `${activeScopeLabel}: ${formatMoney(pt.balance_cents)}`
          ];
          const evts = evMap.get(pt.date);
          if (evts && evts.length > 0) {
            lines.push('');
            for (const e of evts.slice(0, 4)) {
              const sign = e.amount_cents > 0 ? '+' : '';
              lines.push(`• ${e.rule_name}: ${sign}${formatMoney(e.amount_cents)}`);
            }
            if (evts.length > 4) {
              lines.push(`• +${evts.length - 4} more`);
            }
          }
          return lines.join('\n');
        }
      },
      grid: { top: 18, right: 14, bottom: 28, left: 8, containLabel: true },
      xAxis: dateXAxis(ct, seriesPoints.map((p) => p.date)),
      yAxis: zoomedValueYAxis(ct, showZeroLine && minVal < 0 ? [...vals, 0] : vals),
      series: [
        {
          name: activeScopeLabel,
          type: 'line',
          smooth: false,
          showSymbol: true,
          symbol: 'circle',
          lineStyle: { width: 2.5, color: accent },
          areaStyle: { color: areaColor },
          data: pointData,
          markLine: showZeroLine
            ? {
                silent: true,
                symbol: 'none',
                lineStyle: { type: 'dashed', color: minVal < 0 ? '#f43f5e' : '#64748b', width: 1 },
                label: { formatter: '$0', color: minVal < 0 ? '#fda4af' : ct.axisLabel, fontSize: 10 },
                data: [{ yAxis: 0 }]
              }
            : undefined
        }
      ]
    };
  });

  function daysBetween(fromISO: string, toISO: string): number {
    const a = Date.parse(`${fromISO}T00:00:00Z`);
    const b = Date.parse(`${toISO}T00:00:00Z`);
    if (!Number.isFinite(a) || !Number.isFinite(b)) return 999;
    return Math.round((b - a) / 86400000);
  }

  let groupedUpcoming = $derived.by(() => {
    const today = todayISO();
    const week: ProjectedEvent[] = [];
    const month: ProjectedEvent[] = [];
    const later: ProjectedEvent[] = [];
    for (const evt of projections?.upcoming_events ?? []) {
      const d = daysBetween(today, evt.due_date);
      if (d <= 7) week.push(evt);
      else if (d <= 30) month.push(evt);
      else later.push(evt);
    }
    const sum = (list: ProjectedEvent[]) => list.reduce((acc, e) => acc + e.amount_cents, 0);
    return [
      { id: 'week', title: 'Due This Week (≤7d)', items: week, netCents: sum(week) },
      { id: 'month', title: 'Next 30 Days', items: month, netCents: sum(month) },
      { id: 'later', title: 'Later', items: later, netCents: sum(later) }
    ].filter((g) => g.items.length > 0);
  });

  function sparklinePath(points: DailyBalancePoint[], width = 64, height = 20): { d: string; stroke: string } {
    if (!points || points.length === 0) return { d: '', stroke: '#64748b' };
    const vals = points.map((p) => p.balance_cents);
    const min = Math.min(...vals);
    const max = Math.max(...vals);
    const range = max - min;
    const step = points.length > 1 ? width / (points.length - 1) : 0;
    const coords = vals.map((v, i) => {
      const x = i * step;
      const y = range === 0 ? height / 2 : height - 2 - ((v - min) / range) * (height - 4);
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    });
    const delta = vals[vals.length - 1] - vals[0];
    const stroke = delta > 0 ? '#10b981' : delta < 0 ? '#f43f5e' : '#64748b';
    return { d: `M${coords.join(' L')}`, stroke };
  }

  function horizonLabel(days: number): string {
    return HORIZONS.find((h) => h.days === days)?.label ?? `${days}D`;
  }

  function chooseInitialChartScope(proj: ProjectionSummary) {
    if (chartScopeInitialized) return;
    chartScopeInitialized = true;
    const depIDs = new Set(
      proj.accounts.filter((a) => a.account_type === 'depository').map((a) => a.account_id)
    );
    const depHasActivity = proj.upcoming_events.some(
      (e) => depIDs.has(e.account_id) || (e.transfer_account_id != null && depIDs.has(e.transfer_account_id))
    );
    if (depIDs.size > 0 && depHasActivity) {
      chartScope = '__liquid_cash__';
    } else {
      chartScope = '__net_worth__';
    }
  }

  async function load(days = horizonDays) {
    const cachedAccs = getCachedApi<{ accounts: Account[] }>('/accounts');
    const cachedCats = getCachedApi<{ groups: CategoryGroup[] }>('/categories');
    const cachedRec = getCachedApi<{ rules: RecurringRule[] }>('/recurring');
    const cachedProj = getCachedApi<ProjectionSummary>(`/projections?days=${days}`);
    const cachedSug = getCachedApi<{
      suggestions: RecurringSuggestion[];
      scanned_count?: number;
      lookback_days?: number;
    }>('/recurring/suggestions');
    if (cachedAccs) accounts = cachedAccs.accounts;
    if (cachedCats) groups = cachedCats.groups;
    if (cachedRec) rules = cachedRec.rules;
    if (cachedProj) {
      projections = cachedProj;
      chooseInitialChartScope(cachedProj);
    }
    if (cachedSug) {
      suggestions = cachedSug.suggestions;
      scannedCount = cachedSug.scanned_count ?? 0;
      lookbackDays = cachedSug.lookback_days ?? 400;
    }
    loading = !(cachedRec && cachedProj);
    error = '';
    try {
      const [accRes, catRes, recRes, projRes, sugRes] = await Promise.all([
        api.listAccounts(),
        api.listCategories(),
        api.listRecurring(),
        api.projections(days),
        api.recurringSuggestions()
      ]);
      accounts = accRes.accounts;
      groups = catRes.groups;
      rules = recRes.rules;
      projections = projRes;
      chooseInitialChartScope(projRes);
      suggestions = sugRes.suggestions;
      scannedCount = sugRes.scanned_count ?? 0;
      lookbackDays = sugRes.lookback_days ?? 400;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load recurring data';
    } finally {
      loading = false;
    }
  }

  async function selectHorizon(days: number) {
    if (days === horizonDays) return;
    horizonDays = days;
    try {
      projections = await api.projections(days);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update projection horizon';
    }
  }

  function openNewRule() {
    editingRule = null;
    modalOpen = true;
  }

  function openEditRule(rule: RecurringRule) {
    editingRule = rule;
    modalOpen = true;
  }

  async function handleToggleActive(rule: RecurringRule) {
    try {
      await api.updateRecurring(rule.id, { is_active: !rule.is_active });
      notice = `${rule.is_active ? 'Paused' : 'Resumed'} "${rule.name}".`;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update rule status';
    }
  }

  async function handleAcceptLatestAmount(rule: RecurringRule) {
    if (rule.latest_actual_amount_cents == null) return;
    updatingRuleAmountID = rule.id;
    error = '';
    try {
      const nextAmt = rule.latest_actual_amount_cents;
      await api.updateRecurring(rule.id, {
        amount_cents: nextAmt,
        match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(nextAmt) * 0.15))
      });
      notice = `Updated "${rule.name}" to ${formatMoney(nextAmt)}.`;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update rule amount';
    } finally {
      updatingRuleAmountID = null;
    }
  }

  async function handlePost(evt: ProjectedEvent) {
    try {
      await api.postRecurring(evt.rule_id, evt.due_date);
      notice = `Posted "${evt.rule_name}" for ${evt.due_date}.`;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to post occurrence';
    }
  }

  async function handleSkip(evt: ProjectedEvent) {
    try {
      await api.skipRecurring(evt.rule_id, evt.due_date);
      notice = `Skipped "${evt.rule_name}" for ${evt.due_date}.`;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to skip occurrence';
    }
  }

  async function handleDelete(ruleId: string, ruleName?: string) {
    const label = ruleName || rules.find((r) => r.id === ruleId)?.name || 'this rule';
    const ok = await ui.confirmDialog({
      title: 'Delete recurring rule',
      message: `Delete recurring rule "${label}"?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteRecurring(ruleId);
      modalOpen = false;
      editingRule = null;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete rule';
    }
  }

  async function scanHistory() {
    scanning = true;
    error = '';
    notice = '';
    try {
      const res = await api.recurringSuggestions();
      suggestions = res.suggestions;
      scannedCount = res.scanned_count ?? 0;
      lookbackDays = res.lookback_days ?? 400;
      const found = res.suggestions.filter((s) => !dismissedKeys.includes(suggestionKey(s))).length;
      notice = `Scanned ${scannedCount} transactions across the last ${lookbackDays} days — found ${found} recurring candidate${found === 1 ? '' : 's'}.`;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to scan transaction history';
    } finally {
      scanning = false;
    }
  }

  function buildRuleFromSuggestion(s: RecurringSuggestion) {
    return {
      name: s.suggested_name,
      account_id: s.account_id,
      category_id: s.category_id ?? null,
      amount_cents: s.average_amount_cents,
      type: s.type,
      frequency: s.frequency,
      start_date: s.next_expected_date,
      auto_post: false,
      match_merchant_pattern: s.match_pattern || s.suggested_name,
      match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(s.average_amount_cents) * 0.15))
    };
  }

  async function acceptSuggestion(s: RecurringSuggestion) {
    error = '';
    notice = '';
    try {
      await api.createRecurring(buildRuleFromSuggestion(s));
      notice = `Added recurring rule for "${s.suggested_name}".`;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to track suggested recurring bill';
    }
  }

  async function trackAllHighConfidence() {
    if (highConfidenceSuggestions.length === 0) return;
    scanning = true;
    error = '';
    notice = '';
    try {
      let count = 0;
      for (const s of highConfidenceSuggestions) {
        await api.createRecurring(buildRuleFromSuggestion(s));
        count++;
      }
      notice = `Added ${count} high-confidence recurring rule${count === 1 ? '' : 's'}.`;
      await load(horizonDays);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed tracking recurring rules';
    } finally {
      scanning = false;
    }
  }

  onMount(() => {
    loadDismissed();
    void load(horizonDays);
  });
</script>

<div class="space-y-5">
  <!-- Header + Horizon Selector -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Recurring &amp; Projected Balances</h2>
      <p class="text-sm text-slate-400">Cash flow runway, upcoming bills, and low-balance alerts</p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <div class="no-scrollbar inline-flex max-w-full flex-nowrap overflow-x-auto rounded-lg border border-slate-800 bg-slate-900/90 p-0.5" role="tablist" aria-label="Projection horizon">
        {#each HORIZONS as h}
          <button
            type="button"
            onclick={() => void selectHorizon(h.days)}
            class="shrink-0 whitespace-nowrap rounded-md px-2.5 py-1 text-xs font-medium transition {horizonDays === h.days
              ? 'bg-emerald-500 text-slate-950'
              : 'text-slate-400 hover:text-white'}"
          >
            {h.label}
          </button>
        {/each}
      </div>
      <button
        onclick={scanHistory}
        disabled={scanning}
        class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-1.5 text-xs font-medium text-sky-200 hover:bg-sky-500/20 disabled:opacity-60"
      >
        <Sparkles class="h-3.5 w-3.5 {scanning ? 'animate-pulse' : ''}" />
        {scanning ? 'Scanning...' : 'Scan History'}
      </button>
      <button
        onclick={openNewRule}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-3.5 w-3.5" />
        New Rule
      </button>
    </div>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="flex items-center justify-between gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-200">
      <span>{notice}</span>
      <button type="button" onclick={() => (notice = '')} class="text-emerald-300 hover:text-white" aria-label="Dismiss notice">
        <X class="h-3.5 w-3.5" />
      </button>
    </div>
  {/if}

  <!-- 4-Card KPI Summary Strip -->
  <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
      <div class="flex items-center justify-between text-xs text-slate-400">
        <span>Monthly Recurring Bills</span>
        <ArrowDownRight class="h-3.5 w-3.5 text-rose-400" />
      </div>
      <div class="mt-1.5 text-xl font-semibold text-white tabular-nums">
        {formatMoney(kpiSummary.monthlyBills)}
      </div>
      <div class="mt-0.5 text-[11px] text-slate-500 tabular-nums">
        {formatMoney(kpiSummary.annualBills)} / yr annualized
      </div>
    </div>

    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
      <div class="flex items-center justify-between text-xs text-slate-400">
        <span>Monthly Recurring Income</span>
        <ArrowUpRight class="h-3.5 w-3.5 text-emerald-400" />
      </div>
      <div class="mt-1.5 text-xl font-semibold text-emerald-400 tabular-nums">
        {formatMoney(kpiSummary.monthlyIncome)}
      </div>
      <div class="mt-0.5 text-[11px] tabular-nums {kpiSummary.netMonthly >= 0 ? 'text-emerald-400/80' : 'text-rose-300'}">
        Net flow: {kpiSummary.netMonthly > 0 ? '+' : ''}{formatMoney(kpiSummary.netMonthly)} / mo
      </div>
    </div>

    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
      <div class="flex items-center justify-between text-xs text-slate-400">
        <span>Projected Cash (30d)</span>
        <CalendarClock class="h-3.5 w-3.5 text-sky-400" />
      </div>
      <div class="mt-1.5 text-xl font-semibold text-sky-300 tabular-nums">
        {formatMoney(kpiSummary.projected30dCash)}
      </div>
      <div class="mt-0.5 flex items-center gap-1 text-[11px] tabular-nums {kpiSummary.cash30dDelta >= 0 ? 'text-emerald-400/80' : 'text-rose-300'}">
        {#if kpiSummary.cash30dDelta >= 0}
          <TrendingUp class="h-3 w-3" />
        {:else}
          <TrendingDown class="h-3 w-3" />
        {/if}
        {kpiSummary.cash30dDelta > 0 ? '+' : ''}{formatMoney(kpiSummary.cash30dDelta)} vs current cash
      </div>
    </div>

    <div class="rounded-2xl border {kpiSummary.lowWater && kpiSummary.lowWater.cents < 0 ? 'border-rose-500/40 bg-rose-500/5' : 'border-slate-800 bg-slate-900/80'} p-4">
      <div class="flex items-center justify-between text-xs text-slate-400">
        <span>Cash Low-Water ({horizonLabel(horizonDays)})</span>
        {#if kpiSummary.lowWater && kpiSummary.lowWater.cents < 0}
          <AlertTriangle class="h-3.5 w-3.5 text-rose-400" />
        {:else}
          <Check class="h-3.5 w-3.5 text-emerald-400" />
        {/if}
      </div>
      <div class="mt-1.5 text-xl font-semibold tabular-nums {kpiSummary.lowWater && kpiSummary.lowWater.cents < 0 ? 'text-rose-400' : 'text-white'}">
        {kpiSummary.lowWater ? formatMoney(kpiSummary.lowWater.cents) : '—'}
      </div>
      <div class="mt-0.5 truncate text-[11px] text-slate-500">
        {#if kpiSummary.lowWater}
          {kpiSummary.lowWater.accountName} · {kpiSummary.lowWater.date}
        {:else}
          No depository accounts
        {/if}
      </div>
    </div>
  </div>

  <!-- Interactive Projected Balance Curve -->
  {#if projections && (projections.net_worth_series.length > 0 || liquidCashSeries.length > 0)}
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="min-w-0">
          <h3 class="text-sm font-semibold text-white">{horizonLabel(horizonDays)} Projected Balance — {activeScopeLabel}</h3>
          <p class="text-[11px] text-slate-500">Dots mark dates with scheduled recurring activity. Click any account row below to inspect its curve.</p>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          {#if liquidCashSeries.length > 0}
            <button
              type="button"
              onclick={() => (chartScope = '__liquid_cash__')}
              class="rounded-full border px-2.5 py-1 text-xs font-medium transition {chartScope === '__liquid_cash__'
                ? 'border-emerald-500/50 bg-emerald-500/15 text-emerald-300'
                : 'border-slate-700 bg-slate-950 text-slate-400 hover:text-white'}"
            >
              Liquid Cash
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (chartScope = '__net_worth__')}
            class="rounded-full border px-2.5 py-1 text-xs font-medium transition {chartScope === '__net_worth__'
              ? 'border-sky-500/50 bg-sky-500/15 text-sky-300'
              : 'border-slate-700 bg-slate-950 text-slate-400 hover:text-white'}"
          >
            Net Worth
          </button>
          <select
            value={selectedChartAccount ? chartScope : ''}
            onchange={(e) => {
              const v = (e.currentTarget as HTMLSelectElement).value;
              chartScope = v || (liquidCashSeries.length > 0 ? '__liquid_cash__' : '__net_worth__');
            }}
            aria-label="Inspect specific account projection"
            class="max-w-[180px] rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200"
          >
            <option value="">Account...</option>
            {#each projections.accounts as a}
              <option value={a.account_id}>{a.account_name}</option>
            {/each}
          </select>
        </div>
      </div>
      <EChart option={projChartOption} height="250px" />
    </div>
  {/if}

  <!-- Compact Account Cash-Flow Runway Table -->
  {#if projections && projections.accounts.length > 0}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 px-5 py-3.5">
        <div>
          <h3 class="text-sm font-semibold text-white">Account Runway</h3>
          <p class="text-[11px] text-slate-500">
            Showing {visibleRunwayAccounts.length} of {projections.accounts.length} accounts · click a row to chart
          </p>
        </div>
        {#if hiddenAccountsCount > 0}
          <button
            type="button"
            onclick={() => (showAllAccounts = !showAllAccounts)}
            class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs font-medium text-slate-300 hover:bg-slate-800 hover:text-white"
          >
            {showAllAccounts
              ? `Hide unchanged accounts (${hiddenAccountsCount})`
              : `Show all accounts (${projections.accounts.length})`}
          </button>
        {/if}
      </div>

      <div class="overflow-x-auto">
        <table class="w-full min-w-[640px] text-left text-xs">
          <thead class="border-b border-slate-800/80 text-[11px] text-slate-500">
            <tr>
              <th class="px-5 py-2.5 font-medium">Account</th>
              <th class="px-3 py-2.5 text-right font-medium">Current</th>
              <th class="px-3 py-2.5 text-right font-medium">{horizonLabel(horizonDays)} End</th>
              <th class="px-3 py-2.5 text-right font-medium">Net Change</th>
              <th class="px-3 py-2.5 text-right font-medium">Low-Water</th>
              <th class="px-5 py-2.5 text-right font-medium">Trend</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/60">
            {#each visibleRunwayRows as { acc, meta, endCents, netDelta, isLowCashAlert, isSelected, spark } (acc.account_id)}
              <tr
                onclick={() => (chartScope = acc.account_id)}
                class="cursor-pointer transition {isSelected
                  ? 'bg-violet-500/10 ring-1 ring-inset ring-violet-500/40'
                  : 'hover:bg-slate-800/40'}"
              >
                <td class="px-5 py-3">
                  <div class="flex min-w-0 items-center gap-2.5">
                    <InstitutionIcon
                      iconUrl={meta?.icon_url}
                      institutionName={meta?.institution_name}
                      accountName={acc.account_name}
                      provider={meta?.provider}
                      accountType={acc.account_type}
                      accountSubtype={meta?.subtype}
                      brandColor={meta?.brand_color}
                      size="sm"
                    />
                    <div class="min-w-0">
                      <div class="flex flex-wrap items-center gap-1.5">
                        <span class="truncate font-medium text-white" title={acc.account_name}>{acc.account_name}</span>
                        <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] capitalize text-slate-400">
                          {acc.account_type}
                        </span>
                        {#if isLowCashAlert}
                          <span class="inline-flex items-center gap-0.5 rounded-full bg-rose-500/15 px-1.5 py-0.5 text-[10px] font-medium text-rose-300">
                            <AlertTriangle class="h-2.5 w-2.5" /> Low balance
                          </span>
                        {/if}
                      </div>
                    </div>
                  </div>
                </td>
                <td class="px-3 py-3 text-right font-medium text-slate-200 tabular-nums whitespace-nowrap">
                  {formatMoney(acc.current_balance_cents, acc.currency)}
                </td>
                <td class="px-3 py-3 text-right font-semibold text-white tabular-nums whitespace-nowrap">
                  {formatMoney(endCents, acc.currency)}
                </td>
                <td class="px-3 py-3 text-right font-medium tabular-nums whitespace-nowrap {netDelta > 0 ? 'text-emerald-400' : netDelta < 0 ? 'text-rose-300' : 'text-slate-500'}">
                  {netDelta === 0 ? '—' : `${netDelta > 0 ? '+' : ''}${formatMoney(netDelta, acc.currency)}`}
                </td>
                <td class="px-3 py-3 text-right tabular-nums whitespace-nowrap">
                  <div class="font-medium {isLowCashAlert ? 'text-rose-400' : 'text-slate-300'}">
                    {formatMoney(acc.lowest_balance_cents, acc.currency)}
                  </div>
                  <div class="text-[10px] text-slate-500">{acc.lowest_balance_date}</div>
                </td>
                <td class="px-5 py-3 text-right">
                  {#if spark.d}
                    <svg width="64" height="20" viewBox="0 0 64 20" class="ml-auto overflow-visible" aria-hidden="true">
                      <path d={spark.d} fill="none" stroke={spark.stroke} stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" />
                    </svg>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  <!-- Auto-Detected Recurring Banner -->
  {#if !loading}
    {#if visibleSuggestions.length === 0}
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-900/60 px-4 py-2.5 text-xs text-slate-400">
        <div class="flex items-center gap-2">
          <Sparkles class="h-3.5 w-3.5 text-sky-400" />
          <span>
            Scanned <strong class="text-slate-200">{scannedCount}</strong> transaction{scannedCount === 1 ? '' : 's'} ({lookbackDays}d) — no new recurring candidates found.
          </span>
        </div>
        {#if dismissedCount > 0}
          <button onclick={resetDismissed} class="text-sky-300 underline hover:text-sky-200">
            Reset {dismissedCount} dismissed
          </button>
        {/if}
      </div>
    {:else}
      <div class="rounded-2xl border border-sky-500/30 bg-sky-500/5 p-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2 text-sm font-semibold text-sky-200">
            <Sparkles class="h-4 w-4 text-sky-400" />
            Auto-Detected Recurring ({visibleSuggestions.length})
          </div>
          <div class="flex flex-wrap items-center gap-2 text-xs">
            {#if dismissedCount > 0}
              <button onclick={resetDismissed} class="text-slate-400 underline hover:text-slate-200">
                Reset {dismissedCount} dismissed
              </button>
            {/if}
            {#if highConfidenceSuggestions.length > 0}
              <button
                onclick={trackAllHighConfidence}
                disabled={scanning}
                class="rounded-lg bg-emerald-500/20 px-2.5 py-1 font-medium text-emerald-200 hover:bg-emerald-500/30 disabled:opacity-60"
              >
                Track All High-Confidence ({highConfidenceSuggestions.length})
              </button>
            {/if}
          </div>
        </div>
        <div class="grid gap-3 md:grid-cols-2">
          {#each visibleSuggestions as s}
            <div class="flex min-w-0 items-start justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/90 px-4 py-3 text-xs">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="truncate font-medium text-white" title={s.suggested_name}>{s.suggested_name}</span>
                  <span class="rounded-full px-1.5 py-0.5 text-[10px] font-medium capitalize {s.confidence === 'high' ? 'bg-emerald-500/15 text-emerald-300' : 'bg-amber-500/15 text-amber-300'}">
                    {s.confidence}
                  </span>
                  {#if s.category_name}
                    <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                      {s.category_name}
                    </span>
                  {/if}
                </div>
                <div class="mt-0.5 text-slate-400">
                  {s.account_name} · <span class="capitalize">{s.frequency}</span> · {s.occurrences} hits
                </div>
                <div class="mt-0.5 text-slate-500">
                  Next expected: {s.next_expected_date}{#if s.match_pattern && s.match_pattern !== s.suggested_name} · matches "{s.match_pattern}"{/if}
                </div>
              </div>
              <div class="flex shrink-0 flex-col items-end gap-1.5">
                <span class="font-semibold whitespace-nowrap tabular-nums {s.average_amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-100'}">
                  {formatMoney(s.average_amount_cents)}
                </span>
                <div class="flex items-center gap-1">
                  <button
                    onclick={() => acceptSuggestion(s)}
                    class="rounded-lg bg-sky-500/20 px-2.5 py-1 font-medium text-sky-200 hover:bg-sky-500/30"
                  >
                    Track
                  </button>
                  <button
                    onclick={() => dismissSuggestion(s)}
                    class="rounded-lg p-1 text-slate-500 hover:bg-slate-800 hover:text-slate-300"
                    title="Dismiss suggestion"
                  >
                    <X class="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  {/if}

  <!-- Bottom 2-Column Workspace: Upcoming Timeline & Configured Rules -->
  <div class="grid gap-5 lg:grid-cols-2">
    <!-- Upcoming Occurrences (Grouped) -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex items-center justify-between gap-2">
        <h3 class="text-sm font-semibold text-white">Upcoming Timeline ({horizonLabel(horizonDays)})</h3>
        <span class="text-xs text-slate-500">{projections?.upcoming_events.length ?? 0} scheduled</span>
      </div>
      {#if !loading && groupedUpcoming.length === 0}
        <p class="py-6 text-sm text-slate-500">No upcoming recurring transactions in this horizon.</p>
      {:else}
        <div class="space-y-4">
          {#each groupedUpcoming as grp (grp.id)}
            <div>
              <div class="mb-1.5 flex items-center justify-between border-b border-slate-800/80 pb-1 text-[11px] font-semibold">
                <span class="text-slate-400">{grp.title} ({grp.items.length})</span>
                <span class="tabular-nums {grp.netCents >= 0 ? 'text-emerald-400' : 'text-slate-300'}">
                  {grp.netCents > 0 ? '+' : ''}{formatMoney(grp.netCents)}
                </span>
              </div>
              <div class="divide-y divide-slate-800/60">
                {#each grp.items.slice(0, 15) as evt (`${evt.rule_id}-${evt.due_date}`)}
                  <div class="flex items-center justify-between gap-2 py-2 text-sm">
                    <div class="flex min-w-0 flex-1 items-center gap-2.5">
                      <span class="w-12 shrink-0 rounded-md bg-slate-800/80 py-1 text-center text-[10px] font-medium text-slate-300 tabular-nums">
                        {evt.due_date.slice(5)}
                      </span>
                      <div class="min-w-0 flex-1">
                        <div class="truncate text-sm font-medium text-slate-100">
                          {evt.rule_name}
                          {#if evt.auto_post}
                            <span class="ml-1 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">Auto</span>
                          {/if}
                        </div>
                        <div class="truncate text-[11px] text-slate-500">
                          {evt.account_name}{#if evt.transfer_account_name} → {evt.transfer_account_name}{/if}
                        </div>
                      </div>
                    </div>
                    <div class="flex shrink-0 items-center gap-1.5">
                      <span class="font-medium whitespace-nowrap tabular-nums {evt.amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-100'}">
                        {formatMoney(evt.amount_cents)}
                      </span>
                      <button
                        onclick={() => handlePost(evt)}
                        class="rounded border border-slate-700 p-1 text-emerald-400 hover:bg-emerald-500/10"
                        title="Post now"
                      >
                        <Check class="h-3.5 w-3.5" />
                      </button>
                      <button
                        onclick={() => handleSkip(evt)}
                        class="rounded border border-slate-700 p-1 text-slate-400 hover:bg-slate-800"
                        title="Skip this occurrence"
                      >
                        <SkipForward class="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                {/each}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Configured Rules -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 class="text-sm font-semibold text-white">Recurring Rules ({rules.length})</h3>
        <span class="text-xs tabular-nums {kpiSummary.netMonthly >= 0 ? 'text-emerald-400' : 'text-slate-400'}">
          {kpiSummary.netMonthly > 0 ? '+' : ''}{formatMoney(kpiSummary.netMonthly)}/mo net
        </span>
      </div>
      {#if !loading && rules.length === 0}
        <p class="py-6 text-sm text-slate-500">Add paychecks, mortgage, rent, subscriptions, or scheduled transfers — or click Repeat on any transaction.</p>
      {:else}
        <div class="divide-y divide-slate-800/70">
          {#each rules as rule (rule.id)}
            <div class="py-2.5 text-sm {rule.is_active ? '' : 'opacity-55'}">
              <div class="flex items-center justify-between gap-3">
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="truncate font-medium text-white">{rule.name}</span>
                    {#if !rule.is_active}
                      <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">Paused</span>
                    {/if}
                    {#if rule.category_name}
                      <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">{rule.category_name}</span>
                    {/if}
                  </div>
                  <div class="mt-0.5 truncate text-xs text-slate-500">
                    <span class="capitalize">{rule.frequency}</span> · Next: {rule.next_due_date} · {rule.account_name}
                    {#if rule.auto_post}
                      <span class="text-emerald-400">· Auto-post</span>
                    {/if}
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <span class="mr-1 font-medium whitespace-nowrap tabular-nums {rule.amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-100'}">
                    {formatMoney(rule.amount_cents)}
                  </span>
                  <button
                    onclick={() => openEditRule(rule)}
                    class="rounded p-1 text-slate-500 hover:bg-slate-800 hover:text-white"
                    title="Edit rule"
                  >
                    <Pencil class="h-3.5 w-3.5" />
                  </button>
                  <button
                    onclick={() => void handleToggleActive(rule)}
                    class="rounded p-1 text-slate-500 hover:bg-slate-800 hover:text-sky-300"
                    title={rule.is_active ? 'Pause rule' : 'Resume rule'}
                  >
                    {#if rule.is_active}
                      <Pause class="h-3.5 w-3.5" />
                    {:else}
                      <Play class="h-3.5 w-3.5" />
                    {/if}
                  </button>
                  <button
                    onclick={() => void handleDelete(rule.id, rule.name)}
                    class="rounded p-1 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                    title="Delete rule"
                  >
                    <Trash2 class="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
              {#if rule.is_active && rule.latest_actual_amount_cents != null && rule.latest_actual_amount_cents !== rule.amount_cents}
                <div class="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-200">
                  <span class="tabular-nums">
                    Latest charge <strong>{formatMoney(rule.latest_actual_amount_cents)}</strong>{#if rule.latest_actual_date} on {rule.latest_actual_date}{/if}
                  </span>
                  <button
                    type="button"
                    disabled={updatingRuleAmountID === rule.id}
                    onclick={() => void handleAcceptLatestAmount(rule)}
                    class="rounded-md bg-amber-500/20 px-2 py-0.5 font-semibold text-amber-100 hover:bg-amber-500/30 disabled:opacity-60"
                  >
                    {updatingRuleAmountID === rule.id
                      ? 'Updating...'
                      : `Update to ${formatMoney(rule.latest_actual_amount_cents)}`}
                  </button>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

<RecurringRuleModal
  open={modalOpen}
  {accounts}
  {groups}
  rule={editingRule}
  onClose={() => {
    modalOpen = false;
    editingRule = null;
  }}
  onSaved={async (saved, mode) => {
    notice = mode === 'create'
      ? `Created recurring rule "${saved.name}".`
      : `Updated recurring rule "${saved.name}".`;
    await load(horizonDays);
  }}
  onDeleted={async (id) => {
    await handleDelete(id);
  }}
/>
