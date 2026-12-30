<script lang="ts">
  import { tick, onMount } from 'svelte';
  import { AlertCircle, ChevronRight, Pencil, Plus, Trash2, X } from 'lucide-svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import HoldingDetailModal from '../components/HoldingDetailModal.svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import InvestmentAnalyticsTab from '../components/InvestmentAnalyticsTab.svelte';
  import InvestmentIncomeTab from '../components/InvestmentIncomeTab.svelte';
  import TaxProfileModal from '../components/TaxProfileModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { chartTheme, chartTooltip, formatAxisDate, scrollableLegend, zoomedValueYAxis } from '../lib/charts';
  import { dollarsToCents, formatCompactDollars, formatMoney, todayISO } from '../lib/format';
  import type { Account, AllocationSlice, HoldingView, MissingInfoItem, PortfolioSummary, TaxProfileResponse } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    initialSubTab,
    initialIssueFilter,
    initialAction = '',
    actionSeq = 0
  }: {
    initialSubTab?: 'overview' | 'analytics' | 'holdings' | 'income';
    initialIssueFilter?: 'all' | 'missing_basis' | 'unclassified';
    initialAction?: '' | 'targets' | 'fees';
    actionSeq?: number;
  } = $props();

  let handledActionSeq = $state(-1);
  let accounts = $state<Account[]>([]);
  let data = $state<PortfolioSummary | null>(null);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');

  let subTab = $state<'overview' | 'analytics' | 'holdings' | 'income'>('overview');
  let historyRange = $state<'3M' | '6M' | '1Y' | 'ALL'>('6M');
  let allocMode = $state<'asset_class' | 'tax_bucket' | 'security_type'>('asset_class');
  let holdingAccountFilter = $state('');
  let holdingIssueFilter = $state<'all' | 'missing_basis' | 'unclassified'>('all');
  let holdingSort = $state<'value_desc' | 'gain_desc' | 'gain_asc' | 'weight_desc' | 'name_asc'>('value_desc');
  let dismissedMissing = $state<string[]>([]);

  function readDismissedMissing(): string[] {
    try {
      const raw = sessionStorage.getItem('money.dismissedMissingInfo');
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === 'string') : [];
    } catch {
      return [];
    }
  }

  function dismissMissingItem(id: string) {
    if (!dismissedMissing.includes(id)) {
      dismissedMissing = [...dismissedMissing, id];
      try {
        sessionStorage.setItem('money.dismissedMissingInfo', JSON.stringify(dismissedMissing));
      } catch {
        // ignore storage errors
      }
    }
  }

  let visibleMissingInfo = $derived(
    (data?.analytics?.missing_info ?? []).filter((m) => !dismissedMissing.includes(m.id))
  );

  async function handleMissingAction(item: MissingInfoItem) {
    switch (item.action_kind) {
      case 'tax_profile':
        await openTaxProfileModal();
        break;
      case 'investments_holdings':
        holdingIssueFilter = item.id === 'unclassified_holdings' ? 'unclassified' : 'missing_basis';
        subTab = 'holdings';
        await tick();
        document.getElementById('holdings-list-section')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        break;
      case 'investments_targets':
        subTab = 'overview';
        showTargetEditor = true;
        await tick();
        document.getElementById('target-allocation-section')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        document.getElementById('tgt-us_equity')?.focus();
        break;
      case 'investments_fees':
        subTab = 'analytics';
        await tick();
        document.getElementById('fee-drag-section')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        break;
      default:
        break;
    }
  }

  $effect(() => {
    const seq = actionSeq;
    const tTab = initialSubTab;
    const tFilter = initialIssueFilter;
    const tAction = initialAction;
    if (!data || handledActionSeq === seq) return;
    if (!tTab && (!tFilter || tFilter === 'all') && !tAction) {
      handledActionSeq = seq;
      return;
    }
    handledActionSeq = seq;
    if (tTab) subTab = tTab;
    if (tFilter) holdingIssueFilter = tFilter;
    if (tAction === 'targets') {
      subTab = 'overview';
      showTargetEditor = true;
      void tick().then(() => {
        document.getElementById('target-allocation-section')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        document.getElementById('tgt-us_equity')?.focus();
      });
    } else if (tAction === 'fees') {
      subTab = 'analytics';
      void tick().then(() => {
        document.getElementById('fee-drag-section')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      });
    } else if (tTab === 'holdings' && tFilter && tFilter !== 'all') {
      void tick().then(() => {
        document.getElementById('holdings-list-section')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      });
    }
  });

  // Cost-basis override modal
  let cbHolding = $state<HoldingView | null>(null);
  let cbValue = $state('');
  let cbBusy = $state(false);

  // Holding detail drill-down modal
  let selectedHolding = $state<{ securityId?: string; ticker?: string; accountId?: string } | null>(null);

  // Quick tax profile modal
  let taxModalOpen = $state(false);
  let taxProfileData = $state<TaxProfileResponse | null>(null);

  async function openTaxProfileModal() {
    try {
      taxProfileData = await api.getTaxProfile();
      taxModalOpen = true;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load tax profile';
    }
  }

  const targetKeys = [
    { key: 'us_equity', label: 'US Equity' },
    { key: 'intl_equity', label: 'International Equity' },
    { key: 'fixed_income', label: 'Fixed Income' },
    { key: 'cash', label: 'Cash' },
    { key: 'alternatives', label: 'Alternatives' }
  ];
  let targetDraft = $state<Record<string, string>>({
    us_equity: '0',
    intl_equity: '0',
    fixed_income: '0',
    cash: '0',
    alternatives: '0'
  });
  let targetBusy = $state(false);
  let showTargetEditor = $state(false);

  let targetSum = $derived(
    targetKeys.reduce((acc, tk) => acc + (Number(targetDraft[tk.key]) || 0), 0)
  );

  let rebalanceRows = $derived.by(() => {
    const total = data?.total_holdings_value_cents ?? 0;
    const byKey = new Map((data?.allocation_by_asset_class ?? []).map((s) => [s.key, s]));
    const saved = data?.allocation_targets ?? {};
    return targetKeys.map((tk) => {
      const slice = byKey.get(tk.key);
      const actualCents = slice?.value_cents ?? 0;
      const actualPct = slice?.pct ?? 0;
      const targetPct = saved[tk.key] ?? 0;
      const targetCents = Math.round((total * targetPct) / 100);
      const driftCents = targetCents - actualCents;
      return { ...tk, actualCents, actualPct, targetPct, targetCents, driftCents };
    });
  });

  let hasSavedTargets = $derived(
    Object.values(data?.allocation_targets ?? {}).some((v) => v > 0)
  );

  let historyOption = $derived.by((): EChartsCoreOption => {
    const pts = data?.portfolio_history ?? [];
    const ct = chartTheme();
    const vals = pts.map((p) => p.balance_cents / 100);
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      grid: { top: 18, right: 12, bottom: 28, left: 8, containLabel: true },
      xAxis: {
        type: 'category',
        data: pts.map((p) => p.date),
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: zoomedValueYAxis(ct, vals),
      series: [
        {
          name: 'Investment Balance',
          type: 'line',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.2 },
          itemStyle: { color: '#10b981' },
          data: vals
        }
      ]
    };
  });

  let showAddHolding = $state(false);
  let hAccID = $state('');
  let hTicker = $state('');
  let hName = $state('');
  let hSecType = $state('etf');
  let hAssetClass = $state('us_equity');
  let hShares = $state('10');
  let hValue = $state('1000.00');
  let hCost = $state('');

  let showAddTxn = $state(false);
  let tAccID = $state('');
  let tDate = $state(todayISO());
  let tSubtype = $state('dividend');
  let tDesc = $state('');
  let tAmount = $state('50.00');

  let invAccounts = $derived(accounts.filter((a) => a.type === 'investment'));
  let accountByID = $derived(new Map(accounts.map((a) => [a.id, a])));

  let holdingAccounts = $derived.by(() => {
    const seen = new Map<string, string>();
    for (const h of data?.holdings ?? []) {
      if (!seen.has(h.account_id)) seen.set(h.account_id, h.account_name);
    }
    return Array.from(seen.entries()).map(([id, name]) => ({ id, name }));
  });

  let filteredHoldings = $derived.by(() => {
    let list = [...(data?.holdings ?? [])];
    if (holdingAccountFilter) {
      list = list.filter((h) => h.account_id === holdingAccountFilter);
    }
    if (holdingIssueFilter === 'missing_basis') {
      list = list.filter((h) => h.cost_basis_source === 'missing');
    } else if (holdingIssueFilter === 'unclassified') {
      list = list.filter((h) => !h.asset_class || h.asset_class === 'unclassified');
    }
    switch (holdingSort) {
      case 'gain_desc':
        list.sort((a, b) => (b.unrealized_gain_cents ?? -1e18) - (a.unrealized_gain_cents ?? -1e18));
        break;
      case 'gain_asc':
        list.sort((a, b) => (a.unrealized_gain_cents ?? 1e18) - (b.unrealized_gain_cents ?? 1e18));
        break;
      case 'weight_desc':
        list.sort((a, b) => b.weight_pct - a.weight_pct);
        break;
      case 'name_asc':
        list.sort((a, b) => (a.ticker || a.security_name).localeCompare(b.ticker || b.security_name));
        break;
      default:
        list.sort((a, b) => b.market_value_cents - a.market_value_cents);
    }
    return list;
  });

  let activeSlices = $derived.by((): AllocationSlice[] => {
    if (!data) return [];
    if (allocMode === 'tax_bucket') return data.allocation_by_tax_bucket;
    if (allocMode === 'security_type') return data.allocation_by_security_type;
    return data.allocation_by_asset_class;
  });

  let allocOption = $derived.by((): EChartsCoreOption => {
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'item', {
        formatter: (p: { name: string; value: number; percent: number }) =>
          `${p.name}: ${formatMoney(Math.round(p.value * 100))} (${p.percent}%)`
      }),
      legend: scrollableLegend(ct),
      color: ['#10b981', '#38bdf8', '#818cf8', '#f59e0b', '#ec4899', '#64748b'],
      series: [
        {
          type: 'pie',
          radius: ['46%', '70%'],
          center: ['50%', '41%'],
          avoidLabelOverlap: true,
          label: { show: false },
          data: activeSlices.map((s) => ({ name: s.label, value: s.value_cents / 100 }))
        }
      ]
    };
  });

  let divOption = $derived.by((): EChartsCoreOption => {
    const pts = data?.monthly_dividends ?? [];
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      grid: { top: 18, right: 12, bottom: 28, left: 52 },
      xAxis: {
        type: 'category',
        data: pts.map((p) => p.month),
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, formatter: (v: number) => formatCompactDollars(v) }
      },
      series: [
        {
          name: 'Dividends & Interest',
          type: 'bar',
          itemStyle: { color: '#10b981', borderRadius: [4, 4, 0, 0] },
          data: pts.map((p) => p.amount_cents / 100)
        }
      ]
    };
  });

  function formatShares(micros: number): string {
    return (micros / 1_000_000).toLocaleString('en-US', { maximumFractionDigits: 4 });
  }

  function formatPrice(micros: number): string {
    return formatMoney(Math.round(micros / 10_000));
  }

  function cbSourceLabel(src?: string): string {
    switch (src) {
      case 'plaid':
        return 'Plaid';
      case 'manual_override':
        return 'Override';
      case 'manual':
        return 'Manual';
      case 'cash_par':
        return 'Par';
      default:
        return 'Missing';
    }
  }

  function cbSourceBadgeClass(src?: string): string {
    switch (src) {
      case 'plaid':
        return 'bg-sky-500/15 text-sky-300';
      case 'manual_override':
      case 'manual':
        return 'bg-indigo-500/15 text-indigo-300';
      case 'cash_par':
        return 'bg-slate-800 text-slate-400';
      default:
        return 'bg-amber-500/15 text-amber-300';
    }
  }

  async function load(nextRange = historyRange) {
    const cachedAccs = getCachedApi<{ accounts: Account[] }>('/accounts');
    const cachedPort = getCachedApi<PortfolioSummary>(`/investments/portfolio?range=${encodeURIComponent(nextRange)}`);
    if (cachedAccs) accounts = cachedAccs.accounts;
    if (cachedPort) {
      data = cachedPort;
      loading = false;
    } else {
      loading = true;
    }
    error = '';
    try {
      const [accRes, portRes] = await Promise.all([api.listAccounts(), api.getPortfolio(nextRange)]);
      accounts = accRes.accounts;
      data = portRes;
      const saved = portRes.allocation_targets ?? {};
      targetDraft = {
        us_equity: String(saved.us_equity ?? 0),
        intl_equity: String(saved.intl_equity ?? 0),
        fixed_income: String(saved.fixed_income ?? 0),
        cash: String(saved.cash ?? 0),
        alternatives: String(saved.alternatives ?? 0)
      };
      const firstInv = accounts.find((a) => a.type === 'investment') ?? accounts[0];
      if (!hAccID && firstInv) hAccID = firstInv.id;
      if (!tAccID && firstInv) tAccID = firstInv.id;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load portfolio';
    } finally {
      loading = false;
    }
  }

  function changeHistoryRange(r: '3M' | '6M' | '1Y' | 'ALL') {
    historyRange = r;
    void load(r);
  }

  function openCostBasisModal(h: HoldingView) {
    cbHolding = h;
    cbValue = h.cost_basis_cents != null && h.cost_basis_source !== 'cash_par'
      ? (h.cost_basis_cents / 100).toFixed(2)
      : '';
  }

  async function saveCostBasisOverride(clear = false) {
    if (!cbHolding) return;
    cbBusy = true;
    error = '';
    try {
      const cents = clear || !cbValue.trim() ? null : Math.max(0, dollarsToCents(cbValue));
      await api.setCostBasisOverride({
        account_id: cbHolding.account_id,
        security_id: cbHolding.security_id,
        cost_basis_cents: cents
      });
      ui.toast.success(clear ? 'Cleared manual cost basis override' : 'Saved cost basis override');
      cbHolding = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save cost basis override';
    } finally {
      cbBusy = false;
    }
  }

  async function handleAddHolding(e: Event) {
    e.preventDefault();
    try {
      const qtyMicros = Math.round(parseFloat(hShares || '0') * 1_000_000);
      await api.createHolding({
        account_id: hAccID,
        ticker: hTicker.trim() || null,
        security_name: hName.trim(),
        security_type: hSecType,
        asset_class: hAssetClass,
        quantity_micros: qtyMicros,
        market_value_cents: dollarsToCents(hValue),
        cost_basis_cents: hCost.trim() ? dollarsToCents(hCost) : null
      });
      showAddHolding = false;
      hTicker = '';
      hName = '';
      hCost = '';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save holding';
    }
  }

  async function handleUpdateClass(secID: string, assetClass: string) {
    try {
      await api.updateSecurity(secID, { asset_class: assetClass });
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update asset class';
    }
  }

  async function handleDeleteHolding(id: string) {
    const ok = await ui.confirmDialog({
      title: 'Remove holding snapshot',
      message: 'Remove this holding snapshot from your portfolio?',
      confirmLabel: 'Remove',
      destructive: true
    });
    if (!ok) return;
    await api.deleteHolding(id);
    ui.toast.success('Holding removed');
    await load();
  }

  async function handleSaveTargets(e: Event) {
    e.preventDefault();
    targetBusy = true;
    error = '';
    notice = '';
    const payload: Record<string, number> = {};
    for (const tk of targetKeys) {
      payload[tk.key] = Math.max(0, Number(targetDraft[tk.key]) || 0);
    }
    try {
      await api.setAllocationTargets(payload);
      showTargetEditor = false;
      notice = 'Saved target asset allocation.';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save targets';
    } finally {
      targetBusy = false;
    }
  }

  async function handleAddTxn(e: Event) {
    e.preventDefault();
    try {
      await api.createInvestmentTxn({
        account_id: tAccID,
        date: tDate,
        subtype: tSubtype,
        description: tDesc,
        amount_cents: dollarsToCents(tAmount)
      });
      showAddTxn = false;
      tDesc = '';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to log activity';
    }
  }

  onMount(() => {
    dismissedMissing = readDismissedMissing();
    void load();
  });
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold tracking-tight text-white">Investments</h2>
      <p class="text-sm text-slate-400">Holdings, cost basis coverage, concentration, tax-loss harvesting &amp; dividend income</p>
    </div>
    <div class="flex gap-2">
      <button
        onclick={() => (showAddTxn = true)}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
      >
        <Plus class="h-3.5 w-3.5" />
        Log Activity
      </button>
      <button
        onclick={() => (showAddHolding = true)}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-4 w-4" />
        Add Holding
      </button>
    </div>
  </div>

  <!-- Instant Sub-tabs -->
  <div class="flex flex-wrap gap-1.5 rounded-xl border border-slate-800 bg-slate-900/70 p-1">
    {#each [
      { id: 'overview', label: 'Overview' },
      { id: 'analytics', label: 'Analytics & Tax' },
      { id: 'holdings', label: 'Holdings' },
      { id: 'income', label: 'Income & Activity' }
    ] as tab}
      <button
        type="button"
        onclick={() => (subTab = tab.id as typeof subTab)}
        class="rounded-lg px-3.5 py-1.5 text-xs font-medium {subTab === tab.id
          ? 'bg-emerald-500 text-slate-950 font-semibold'
          : 'text-slate-400 hover:text-white'}"
      >
        {tab.label}
      </button>
    {/each}
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  {#if loading && !data}
    <div class="h-64 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if data}
    <!-- Enhanced KPI Strip -->
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <div class="min-w-0 rounded-2xl border border-emerald-500/25 bg-gradient-to-br from-emerald-500/[0.07] via-slate-900/90 to-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Total Holdings Value</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight text-white tabular-nums">{formatMoney(data.total_holdings_value_cents)}</div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          Accounts: {formatMoney(data.total_investment_accounts_cents)}
        </div>
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="flex items-center justify-between gap-1 text-xs text-slate-400">
          <span class="truncate">Tracked Cost Basis</span>
          {#if data.analytics}
            <span class="shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-semibold tabular-nums {data.analytics.cost_basis_coverage_pct >= 90 ? 'bg-emerald-500/15 text-emerald-300' : 'bg-amber-500/15 text-amber-300'}">
              {data.analytics.cost_basis_coverage_pct}%
            </span>
          {/if}
        </div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight text-slate-200 tabular-nums">{formatMoney(data.total_cost_basis_cents)}</div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500">
          {#if (data.analytics?.missing_cost_basis_count ?? 0) > 0}
            {data.analytics?.missing_cost_basis_count} missing basis (set in Holdings)
          {:else}
            Full cost-basis coverage
          {/if}
        </div>
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Unrealized Gain / Loss</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight tabular-nums {data.total_unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
          {data.total_unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(data.total_unrealized_gain_cents)}
        </div>
        <div class="mt-0.5 truncate text-[11px] tabular-nums {data.total_unrealized_gain_cents >= 0 ? 'text-emerald-400/80' : 'text-rose-400/80'}">
          {data.analytics ? `${data.analytics.total_unrealized_gain_pct >= 0 ? '+' : ''}${data.analytics.total_unrealized_gain_pct.toFixed(1)}% on tracked basis` : 'Tracked positions'}
        </div>
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Trailing 12M Dividends</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight text-sky-300 tabular-nums">
          {formatMoney(data.analytics?.trailing_12m_dividends_cents ?? 0)}
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          Yield {data.analytics?.trailing_portfolio_yield_pct.toFixed(2) ?? '0.00'}% · YoC {data.analytics?.portfolio_yield_on_cost_pct.toFixed(2) ?? '0.00'}%
        </div>
      </div>
    </div>

    {#if visibleMissingInfo.length > 0}
      <div class="rounded-2xl border border-amber-500/35 bg-amber-500/[0.06] p-4">
        <div class="mb-2.5 flex items-center justify-between gap-2">
          <div class="flex items-center gap-2 text-xs font-semibold text-amber-200">
            <AlertCircle class="h-4 w-4 shrink-0 text-amber-400" />
            <span>Missing info affecting estimates ({visibleMissingInfo.length})</span>
          </div>
          <span class="hidden text-[11px] text-amber-200/70 sm:inline">Add these for more accurate calculations</span>
        </div>
        <div class="space-y-2">
          {#each visibleMissingInfo as item (item.id)}
            <div
              role="button"
              tabindex="0"
              onclick={() => handleMissingAction(item)}
              onkeydown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  void handleMissingAction(item);
                }
              }}
              class="flex cursor-pointer flex-col gap-2 rounded-xl border border-slate-800/80 bg-slate-950/60 px-3 py-2.5 text-xs transition hover:border-amber-500/40 hover:bg-slate-900/80 sm:flex-row sm:items-center sm:justify-between"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-start justify-between gap-2">
                  <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                    <span class="shrink-0 rounded-full px-1.5 py-0.5 text-[9px] font-semibold uppercase {item.severity === 'high' ? 'bg-rose-500/20 text-rose-300' : item.severity === 'medium' ? 'bg-amber-500/20 text-amber-300' : 'bg-sky-500/20 text-sky-300'}">
                      {item.severity}
                    </span>
                    <span class="font-semibold text-slate-100">{item.title}</span>
                    <span class="hidden text-[11px] text-slate-500 md:inline">· {item.impacts}</span>
                  </div>
                  <button
                    type="button"
                    onclick={(e) => {
                      e.stopPropagation();
                      dismissMissingItem(item.id);
                    }}
                    class="shrink-0 rounded p-1 text-slate-500 hover:bg-slate-800 hover:text-slate-300 sm:hidden"
                    aria-label="Dismiss {item.title}"
                  >
                    <X class="h-3.5 w-3.5" />
                  </button>
                </div>
                <div class="mt-0.5 text-[11px] text-slate-400 md:hidden">{item.impacts}</div>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <span class="inline-flex w-full items-center justify-center rounded-lg bg-emerald-500 px-2.5 py-1.5 text-[11px] font-semibold text-slate-950 sm:w-auto sm:py-1">
                  {item.action_label}
                </span>
                <button
                  type="button"
                  onclick={(e) => {
                    e.stopPropagation();
                    dismissMissingItem(item.id);
                  }}
                  class="hidden rounded p-1 text-slate-500 hover:bg-slate-800 hover:text-slate-300 sm:inline-flex"
                  aria-label="Dismiss {item.title}"
                >
                  <X class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    {#if subTab === 'overview'}
      <!-- Charts -->
      <div class="grid gap-6 lg:grid-cols-2">
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-white">Allocation Breakdown</h3>
            <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5 text-[11px]">
              <button onclick={() => (allocMode = 'asset_class')} class="rounded px-2 py-1 {allocMode === 'asset_class' ? 'bg-emerald-500 text-slate-950 font-medium' : 'text-slate-400'}">Asset Class</button>
              <button onclick={() => (allocMode = 'tax_bucket')} class="rounded px-2 py-1 {allocMode === 'tax_bucket' ? 'bg-emerald-500 text-slate-950 font-medium' : 'text-slate-400'}">Tax Bucket</button>
              <button onclick={() => (allocMode = 'security_type')} class="rounded px-2 py-1 {allocMode === 'security_type' ? 'bg-emerald-500 text-slate-950 font-medium' : 'text-slate-400'}">Type</button>
            </div>
          </div>
          {#if activeSlices.length === 0}
            <p class="py-16 text-center text-sm text-slate-500">Add holdings or sync a brokerage account to see allocation.</p>
          {:else}
            <EChart option={allocOption} height="270px" />
          {/if}
        </div>

        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Monthly Dividends &amp; Interest (12M)</h3>
          <EChart option={divOption} height="270px" />
        </div>
      </div>

      <!-- Portfolio Value Trend with Range Selector -->
      {#if (data.portfolio_history?.length ?? 0) > 1}
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-white">Portfolio Value Trend ({historyRange})</h3>
            <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5 text-[11px]">
              {#each ['3M', '6M', '1Y', 'ALL'] as rng}
                <button
                  type="button"
                  onclick={() => changeHistoryRange(rng as '3M' | '6M' | '1Y' | 'ALL')}
                  class="rounded px-2.5 py-1 font-medium {historyRange === rng ? 'bg-emerald-500 text-slate-950' : 'text-slate-400 hover:text-white'}"
                >
                  {rng}
                </button>
              {/each}
            </div>
          </div>
          <EChart option={historyOption} height="240px" />
        </div>
      {/if}

      <!-- Target Allocation & Rebalancing Drift -->
      <div id="target-allocation-section" class="min-w-0 scroll-mt-4 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="text-sm font-semibold text-white">Target Allocation &amp; Rebalancing</h3>
            <p class="text-xs text-slate-500">Compare your holdings against target weights to see buy/trim amounts.</p>
          </div>
          <button
            onclick={() => (showTargetEditor = !showTargetEditor)}
            class="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
          >
            {showTargetEditor ? 'Cancel' : 'Edit Targets'}
          </button>
        </div>

        {#if showTargetEditor}
          <form onsubmit={handleSaveTargets} class="mb-4 space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
            <div class="grid grid-cols-2 gap-3 sm:grid-cols-5">
              {#each targetKeys as tk}
                <div>
                  <label for="tgt-{tk.key}" class="mb-1 block text-[11px] text-slate-400">{tk.label} (%)</label>
                  <input
                    id="tgt-{tk.key}"
                    type="number"
                    min="0"
                    max="100"
                    step="0.5"
                    bind:value={targetDraft[tk.key]}
                    class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-sm text-white tabular-nums"
                  />
                </div>
              {/each}
            </div>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs {Math.abs(targetSum - 100) < 0.2 ? 'text-emerald-400' : 'text-amber-300'} tabular-nums">
                Total: {targetSum.toFixed(1)}%
              </span>
              <button
                type="submit"
                disabled={targetBusy}
                class="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 disabled:opacity-60"
              >
                {targetBusy ? 'Saving...' : 'Save Targets'}
              </button>
            </div>
          </form>
        {/if}

        {#if hasSavedTargets || showTargetEditor}
          <div class="overflow-x-auto">
            <table class="w-full min-w-[520px] text-left text-xs">
              <thead class="border-b border-slate-800 text-slate-400">
                <tr>
                  <th class="pr-4 pb-2 font-medium whitespace-nowrap">Asset Class</th>
                  <th class="px-4 pb-2 text-right font-medium whitespace-nowrap">Actual</th>
                  <th class="px-4 pb-2 text-right font-medium whitespace-nowrap">Target</th>
                  <th class="pl-4 pb-2 text-right font-medium whitespace-nowrap">Action</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/60">
                {#each rebalanceRows as row}
                  <tr>
                    <td class="py-2.5 pr-4 font-medium whitespace-nowrap text-slate-200">{row.label}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-300 tabular-nums">
                      {row.actualPct.toFixed(1)}% · {formatMoney(row.actualCents)}
                    </td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-300 tabular-nums">
                      {row.targetPct.toFixed(1)}%
                    </td>
                    <td class="py-2.5 pl-4 text-right font-medium whitespace-nowrap tabular-nums {row.driftCents > 0 ? 'text-emerald-400' : row.driftCents < 0 ? 'text-rose-400' : 'text-slate-500'}">
                      {#if row.driftCents > 50}
                        Buy {formatMoney(row.driftCents)}
                      {:else if row.driftCents < -50}
                        Trim {formatMoney(-row.driftCents)}
                      {:else}
                        On target
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="text-xs text-slate-500">Click <strong>Edit Targets</strong> to set your desired allocation (e.g. 70% US / 20% Intl / 10% Bonds).</p>
        {/if}

        {#if data.analytics?.tax_aware_rebalance?.has_targets && (data.analytics.tax_aware_rebalance.steps.length ?? 0) > 0}
          <div class="mt-4 border-t border-slate-800 pt-4">
            <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
              <h4 class="text-xs font-semibold text-white">Tax-Aware Rebalancing Plan</h4>
              <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300 tabular-nums">
                {data.analytics.tax_aware_rebalance.tax_advantaged_covered_pct.toFixed(0)}% tax-advantaged coverage
              </span>
            </div>
            <div class="space-y-2">
              {#each data.analytics.tax_aware_rebalance.steps as step}
                <div class="flex flex-wrap items-start justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-xs">
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="rounded px-1.5 py-0.5 text-[10px] font-semibold {step.priority === 1 ? 'bg-emerald-500/20 text-emerald-300' : step.priority === 2 ? 'bg-sky-500/20 text-sky-300' : 'bg-amber-500/20 text-amber-300'}">
                        P{step.priority}
                      </span>
                      <span class="font-semibold text-white capitalize">{step.action} {step.asset_class_label}</span>
                      <span class="text-[11px] text-slate-400">· {step.bucket}</span>
                    </div>
                    <p class="mt-0.5 text-[11px] text-slate-400">{step.rationale}</p>
                  </div>
                  <span class="shrink-0 font-semibold text-white tabular-nums">{formatMoney(step.amount_cents)}</span>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      </div>
    {:else if subTab === 'analytics' && data.analytics}
      <InvestmentAnalyticsTab
        analytics={data.analytics}
        onSelectHolding={(opts) => (selectedHolding = opts)}
        onEditTaxProfile={() => void openTaxProfileModal()}
        onUpdated={() => void load()}
      />
    {:else if subTab === 'holdings'}
      <!-- Accounts & Tax Buckets -->
      {#if (data.account_summaries?.length ?? 0) > 0}
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Accounts &amp; Tax Buckets</h3>
          <!-- Mobile Stacked Cards -->
          <div class="divide-y divide-slate-800/60 md:hidden">
            {#each data.account_summaries ?? [] as acc}
              <div class="space-y-1.5 py-2.5 text-xs">
                <div class="flex items-center justify-between gap-3">
                  <div class="flex min-w-0 items-center gap-2">
                    <InstitutionIcon
                      iconUrl={accountByID.get(acc.account_id)?.icon_url}
                      institutionName={accountByID.get(acc.account_id)?.institution_name}
                      accountName={acc.account_name}
                      provider={accountByID.get(acc.account_id)?.provider}
                      accountType="investment"
                      accountSubtype={acc.account_subtype}
                      brandColor={accountByID.get(acc.account_id)?.brand_color}
                      size="sm"
                    />
                    <span class="truncate font-medium text-slate-200" title={acc.account_name}>{acc.account_name}</span>
                  </div>
                  <span class="shrink-0 font-semibold whitespace-nowrap text-white tabular-nums">{formatMoney(acc.balance_cents)}</span>
                </div>
                <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                  <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">{acc.tax_bucket}</span>
                  <span class="text-slate-400 tabular-nums">
                    Basis {formatMoney(acc.cost_basis_cents)} ·
                    <span class="font-medium {acc.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                      {acc.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(acc.unrealized_gain_cents)}
                    </span>
                  </span>
                </div>
              </div>
            {/each}
          </div>

          <div class="hidden overflow-x-auto md:block">
            <table class="w-full min-w-[700px] text-left text-xs">
              <thead class="border-b border-slate-800 text-slate-400">
                <tr>
                  <th class="pr-4 pb-2.5 font-medium whitespace-nowrap">Account</th>
                  <th class="px-4 pb-2.5 font-medium whitespace-nowrap">Tax Bucket</th>
                  <th class="px-4 pb-2.5 text-right font-medium whitespace-nowrap">Balance</th>
                  <th class="px-4 pb-2.5 text-right font-medium whitespace-nowrap">Tracked Basis</th>
                  <th class="pb-2.5 pl-4 text-right font-medium whitespace-nowrap">Gain / Loss</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/60">
                {#each data.account_summaries ?? [] as acc}
                  <tr>
                    <td class="py-2.5 pr-4 font-medium text-slate-200" title={acc.account_name}>
                      <div class="flex max-w-[240px] items-center gap-2 xl:max-w-[320px]">
                        <InstitutionIcon
                          iconUrl={accountByID.get(acc.account_id)?.icon_url}
                          institutionName={accountByID.get(acc.account_id)?.institution_name}
                          accountName={acc.account_name}
                          provider={accountByID.get(acc.account_id)?.provider}
                          accountType="investment"
                          accountSubtype={acc.account_subtype}
                          brandColor={accountByID.get(acc.account_id)?.brand_color}
                          size="sm"
                        />
                        <span class="truncate">{acc.account_name}</span>
                      </div>
                    </td>
                    <td class="px-4 py-2.5 whitespace-nowrap">
                      <span class="rounded bg-slate-800 px-2 py-0.5 text-[10px] text-slate-300">{acc.tax_bucket}</span>
                    </td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap font-medium text-white tabular-nums">{formatMoney(acc.balance_cents)}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400 tabular-nums">{formatMoney(acc.cost_basis_cents)}</td>
                    <td class="py-2.5 pl-4 text-right whitespace-nowrap font-medium tabular-nums {acc.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                      {acc.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(acc.unrealized_gain_cents)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {/if}

      <!-- Holdings Table with Cost Basis Source & Override -->
      <div id="holdings-list-section" class="min-w-0 scroll-mt-4 rounded-2xl border border-slate-800 bg-slate-900/80">
        <div class="flex flex-wrap items-center justify-between gap-2 px-5 pt-5 pb-3">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="text-sm font-semibold text-white">Holdings</h3>
            <span class="text-xs text-slate-500">{filteredHoldings.length} position{filteredHoldings.length === 1 ? '' : 's'}</span>
            {#if holdingIssueFilter !== 'all'}
              <button
                type="button"
                onclick={() => (holdingIssueFilter = 'all')}
                class="inline-flex items-center gap-1 rounded-full border border-amber-500/40 bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-200 hover:bg-amber-500/25"
              >
                {holdingIssueFilter === 'missing_basis' ? 'Missing Cost Basis' : 'Unclassified'}
                <X class="h-3 w-3" />
              </button>
            {/if}
          </div>
          {#if data.holdings.length > 0}
            <div class="flex w-full min-w-0 flex-wrap items-center gap-2 sm:w-auto">
              <select
                bind:value={holdingIssueFilter}
                aria-label="Filter holdings by data status"
                class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 sm:w-auto"
              >
                <option value="all">All Statuses</option>
                <option value="missing_basis">Missing Cost Basis</option>
                <option value="unclassified">Unclassified</option>
              </select>
              {#if holdingAccounts.length > 1}
                <select
                  bind:value={holdingAccountFilter}
                  aria-label="Filter holdings by account"
                  class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 sm:w-auto sm:max-w-[220px]"
                >
                  <option value="">All Accounts</option>
                  {#each holdingAccounts as ha}
                    <option value={ha.id}>{ha.name}</option>
                  {/each}
                </select>
              {/if}
              <select
                bind:value={holdingSort}
                aria-label="Sort holdings"
                class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 sm:w-auto"
              >
                <option value="value_desc">Sort: Value ↓</option>
                <option value="weight_desc">Sort: Weight ↓</option>
                <option value="gain_desc">Sort: Gain ↓</option>
                <option value="gain_asc">Sort: Loss ↓</option>
                <option value="name_asc">Sort: Name A–Z</option>
              </select>
            </div>
          {/if}
        </div>
        {#if data.holdings.length === 0}
          <p class="px-5 pb-6 text-sm text-slate-500">No holdings snapshots yet.</p>
        {:else}
          <!-- Mobile / Tablet Stacked Cards -->
          <div class="divide-y divide-slate-800/70 px-4 pb-2 lg:hidden">
            {#each filteredHoldings as h}
              <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
              <div
                class="cursor-pointer space-y-2.5 py-3 hover:bg-slate-800/20"
                onclick={() => (selectedHolding = { securityId: h.security_id, ticker: h.ticker, accountId: h.account_id })}
              >
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0 flex-1">
                    <div class="flex min-w-0 items-center gap-1.5">
                      {#if h.ticker}
                        <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[11px] font-medium text-emerald-300">{h.ticker}</span>
                      {/if}
                      <span class="truncate text-sm font-medium text-white" title={h.security_name}>{h.security_name}</span>
                    </div>
                    <div class="mt-0.5 truncate text-xs text-slate-500">
                      {h.account_name} · {h.snapshot_date}{#if h.expense_ratio_pct != null} · ER {h.expense_ratio_pct.toFixed(2)}%{/if}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-start gap-1 text-right tabular-nums">
                    <div>
                      <div class="text-sm font-semibold text-white">{formatMoney(h.market_value_cents)}</div>
                      {#if h.unrealized_gain_cents != null}
                        <div class="text-xs {h.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                          {h.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(h.unrealized_gain_cents)}{#if h.unrealized_gain_pct != null} ({h.unrealized_gain_pct}%){/if}
                        </div>
                      {/if}
                    </div>
                    <ChevronRight class="mt-0.5 h-4 w-4 text-slate-600" />
                  </div>
                </div>
                <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <button
                    type="button"
                    onclick={(e) => {
                      e.stopPropagation();
                      openCostBasisModal(h);
                    }}
                    class="inline-flex items-center gap-1.5 rounded-full border border-slate-700/80 bg-slate-950 px-2.5 py-1 text-[11px] text-slate-200"
                  >
                    <span class="tabular-nums">{h.cost_basis_cents != null ? `Basis ${formatMoney(h.cost_basis_cents)}` : 'Set Basis'}</span>
                    <span class="rounded px-1 py-0.5 text-[9px] font-semibold uppercase {cbSourceBadgeClass(h.cost_basis_source)}">
                      {cbSourceLabel(h.cost_basis_source)}
                    </span>
                  </button>
                  <div class="flex shrink-0 items-center gap-1.5">
                    <select
                      value={h.asset_class}
                      aria-label="Asset class for {h.ticker || h.security_name}"
                      onclick={(e) => e.stopPropagation()}
                      onchange={(e) => handleUpdateClass(h.security_id, (e.currentTarget as HTMLSelectElement).value)}
                      class="w-32 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200"
                    >
                      <option value="us_equity">US Equity</option>
                      <option value="intl_equity">Intl Equity</option>
                      <option value="fixed_income">Fixed Income</option>
                      <option value="cash">Cash</option>
                      <option value="alternatives">Alternatives</option>
                      <option value="unclassified">Unclassified</option>
                    </select>
                    {#if h.source === 'manual'}
                      <button
                        onclick={(e) => {
                          e.stopPropagation();
                          void handleDeleteHolding(h.id);
                        }}
                        class="rounded p-1 text-slate-500 hover:text-rose-400"
                        title="Delete holding"
                      >
                        <Trash2 class="h-3.5 w-3.5" />
                      </button>
                    {/if}
                  </div>
                </div>
              </div>
            {/each}
          </div>

          <!-- Desktop Table -->
          <div class="hidden overflow-x-auto lg:block">
            <table class="w-full min-w-[880px] text-left text-sm">
              <thead class="border-y border-slate-800 text-xs text-slate-400">
                <tr>
                  <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Security</th>
                  <th class="px-4 py-2.5 font-medium whitespace-nowrap">Asset Class</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Shares</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Value</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Cost Basis</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Gain / Loss</th>
                  <th class="w-14 py-2.5 pr-5 pl-2"></th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/70">
                {#each filteredHoldings as h}
                  <tr
                    class="cursor-pointer hover:bg-slate-800/35"
                    onclick={() => (selectedHolding = { securityId: h.security_id, ticker: h.ticker, accountId: h.account_id })}
                  >
                    <td class="py-3 pr-4 pl-5">
                      <div class="max-w-[230px] xl:max-w-[290px]">
                        <div class="flex min-w-0 items-center gap-1.5">
                          {#if h.ticker}
                            <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[11px] font-medium text-emerald-300">{h.ticker}</span>
                          {/if}
                          <span class="truncate font-medium text-white" title={h.security_name}>{h.security_name}</span>
                        </div>
                        <div class="mt-0.5 truncate text-xs text-slate-500" title="{h.account_name} · {h.snapshot_date}">
                          {h.account_name} · {h.snapshot_date}{#if h.expense_ratio_pct != null} · ER {h.expense_ratio_pct.toFixed(2)}%{/if}
                        </div>
                      </div>
                    </td>
                    <td class="px-4 py-3 whitespace-nowrap">
                      <select
                        value={h.asset_class}
                        aria-label="Asset class for {h.ticker || h.security_name}"
                        onclick={(e) => e.stopPropagation()}
                        onchange={(e) => handleUpdateClass(h.security_id, (e.currentTarget as HTMLSelectElement).value)}
                        class="w-36 rounded border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200"
                      >
                        <option value="us_equity">US Equity</option>
                        <option value="intl_equity">Intl Equity</option>
                        <option value="fixed_income">Fixed Income</option>
                        <option value="cash">Cash</option>
                        <option value="alternatives">Alternatives</option>
                        <option value="unclassified">Unclassified</option>
                      </select>
                    </td>
                    <td class="px-4 py-3 text-right text-xs whitespace-nowrap text-slate-300 tabular-nums">
                      <div>{formatShares(h.quantity_micros)}</div>
                      <div class="text-[11px] text-slate-500">@ {formatPrice(h.price_micros)}</div>
                    </td>
                    <td class="px-4 py-3 text-right whitespace-nowrap tabular-nums">
                      <div class="font-semibold text-white">{formatMoney(h.market_value_cents)}</div>
                      <div class="text-[11px] text-slate-500">{h.weight_pct}%</div>
                    </td>
                    <td class="px-4 py-3 text-right text-xs whitespace-nowrap tabular-nums">
                      <button
                        type="button"
                        onclick={(e) => {
                          e.stopPropagation();
                          openCostBasisModal(h);
                        }}
                        class="inline-flex flex-col items-end gap-0.5 rounded px-1.5 py-0.5 hover:bg-slate-800"
                        title="Edit manual cost basis override"
                      >
                        <span class="inline-flex items-center gap-1 text-slate-200">
                          {h.cost_basis_cents != null ? formatMoney(h.cost_basis_cents) : 'Set basis'}
                          <Pencil class="h-3 w-3 text-slate-500" />
                        </span>
                        <span class="rounded px-1.5 py-0.5 text-[9px] font-semibold uppercase {cbSourceBadgeClass(h.cost_basis_source)}">
                          {cbSourceLabel(h.cost_basis_source)}
                        </span>
                      </button>
                    </td>
                    <td class="px-4 py-3 text-right text-xs whitespace-nowrap tabular-nums">
                      {#if h.unrealized_gain_cents != null}
                        <div class={h.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}>
                          {h.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(h.unrealized_gain_cents)}
                        </div>
                        {#if h.unrealized_gain_pct != null}
                          <div class="text-[11px] {h.unrealized_gain_cents >= 0 ? 'text-emerald-400/80' : 'text-rose-400/80'}">
                            {h.unrealized_gain_pct >= 0 ? '+' : ''}{h.unrealized_gain_pct}%
                          </div>
                        {/if}
                      {:else}
                        <span class="text-slate-600">—</span>
                      {/if}
                    </td>
                    <td class="w-14 py-3 pr-5 pl-2 text-right whitespace-nowrap">
                      <div class="inline-flex items-center justify-end gap-1">
                        {#if h.source === 'manual'}
                          <button
                            onclick={(e) => {
                              e.stopPropagation();
                              void handleDeleteHolding(h.id);
                            }}
                            class="rounded p-1 text-slate-500 hover:text-rose-400"
                            title="Delete holding"
                          >
                            <Trash2 class="h-3.5 w-3.5" />
                          </button>
                        {/if}
                        <ChevronRight class="h-3.5 w-3.5 text-slate-600" />
                      </div>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {:else if subTab === 'income'}
      <InvestmentIncomeTab
        dividendsByHolding={data.analytics?.dividends_by_holding ?? []}
        dividendForecast={data.analytics?.dividend_forecast}
        {accounts}
      />
    {/if}
  {/if}
</div>

{#if cbHolding}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4"
    onclick={(e) => {
      if (e.target === e.currentTarget) cbHolding = null;
    }}
  >
    <div class="w-full max-w-sm rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-3 flex items-start justify-between gap-2">
        <div class="min-w-0">
          <h3 class="text-base font-semibold text-white">Cost Basis Override</h3>
          <p class="truncate text-xs text-slate-400">{cbHolding.ticker || cbHolding.security_name} · {cbHolding.account_name}</p>
        </div>
        <button onclick={() => (cbHolding = null)} class="text-slate-400 hover:text-white"><X class="h-5 w-5" /></button>
      </div>
      <p class="mb-3 text-xs text-slate-400">
        Current value: <strong class="text-white tabular-nums">{formatMoney(cbHolding.market_value_cents)}</strong>.
        Overrides persist across Plaid syncs (useful for RSUs/Equity Awards or 401(k) trusts where providers omit tax-lot basis).
      </p>
      <div class="mb-4">
        <label for="cb-input" class="mb-1 block text-xs text-slate-300">Total Cost Basis ($)</label>
        <input
          id="cb-input"
          type="text"
          inputmode="decimal"
          placeholder="e.g. 125000.00"
          bind:value={cbValue}
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
        />
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2">
        {#if cbHolding.cost_basis_source === 'manual_override'}
          <button
            type="button"
            disabled={cbBusy}
            onclick={() => saveCostBasisOverride(true)}
            class="rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800"
          >
            Revert to Provider
          </button>
        {:else}
          <span></span>
        {/if}
        <div class="flex gap-2">
          <button type="button" onclick={() => (cbHolding = null)} class="rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300">Cancel</button>
          <button
            type="button"
            disabled={cbBusy}
            onclick={() => saveCostBasisOverride(false)}
            class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 disabled:opacity-60"
          >
            {cbBusy ? 'Saving...' : 'Save Basis'}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

{#if showAddHolding}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Add Manual Holding</h3>
        <button onclick={() => (showAddHolding = false)} class="text-slate-400 hover:text-white"><X class="h-5 w-5" /></button>
      </div>
      <form onsubmit={handleAddHolding} class="space-y-3">
        <div>
          <label for="h-acc" class="mb-1 block text-xs text-slate-300">Account</label>
          <select id="h-acc" required bind:value={hAccID} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            {#each (invAccounts.length > 0 ? invAccounts : accounts) as a}
              <option value={a.id}>{a.name}</option>
            {/each}
          </select>
        </div>
        <div class="grid grid-cols-3 gap-3">
          <div>
            <label for="h-tick" class="mb-1 block text-xs text-slate-300">Ticker</label>
            <input id="h-tick" bind:value={hTicker} placeholder="VTI" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm uppercase text-white" />
          </div>
          <div class="col-span-2">
            <label for="h-name" class="mb-1 block text-xs text-slate-300">Security Name</label>
            <input id="h-name" required bind:value={hName} placeholder="Vanguard Total Stock Market" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="h-class" class="mb-1 block text-xs text-slate-300">Asset Class</label>
            <select id="h-class" bind:value={hAssetClass} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="us_equity">US Equity</option>
              <option value="intl_equity">Intl Equity</option>
              <option value="fixed_income">Fixed Income</option>
              <option value="cash">Cash</option>
              <option value="alternatives">Alternatives</option>
            </select>
          </div>
          <div class="min-w-0">
            <label for="h-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select id="h-type" bind:value={hSecType} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="etf">ETF</option>
              <option value="mutual_fund">Mutual Fund</option>
              <option value="equity">Stock</option>
              <option value="bond">Bond</option>
              <option value="cash">Cash</option>
              <option value="crypto">Crypto</option>
            </select>
          </div>
        </div>
        <div class="grid grid-cols-1 items-end gap-3 sm:grid-cols-3">
          <div class="min-w-0">
            <label for="h-sh" class="mb-1 block text-xs text-slate-300">Shares</label>
            <input id="h-sh" required bind:value={hShares} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div class="min-w-0">
            <label for="h-mv" class="mb-1 block text-xs text-slate-300">Market Value ($)</label>
            <input id="h-mv" required bind:value={hValue} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div class="min-w-0">
            <label for="h-cb" class="mb-1 block text-xs text-slate-300">Cost Basis ($)</label>
            <input id="h-cb" bind:value={hCost} placeholder="Optional" class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showAddHolding = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save</button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if showAddTxn}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Log Investment Activity</h3>
        <button onclick={() => (showAddTxn = false)} class="text-slate-400 hover:text-white"><X class="h-5 w-5" /></button>
      </div>
      <form onsubmit={handleAddTxn} class="space-y-3">
        <div>
          <label for="it-acc" class="mb-1 block text-xs text-slate-300">Account</label>
          <select id="it-acc" required bind:value={tAccID} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            {#each (invAccounts.length > 0 ? invAccounts : accounts) as a}
              <option value={a.id}>{a.name}</option>
            {/each}
          </select>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="it-date" class="mb-1 block text-xs text-slate-300">Date</label>
            <input id="it-date" type="date" required bind:value={tDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="it-sub" class="mb-1 block text-xs text-slate-300">Type</label>
            <select id="it-sub" bind:value={tSubtype} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="dividend">Dividend</option>
              <option value="interest">Interest</option>
              <option value="buy">Buy</option>
              <option value="sell">Sell</option>
              <option value="fee">Fee</option>
            </select>
          </div>
        </div>
        <div>
          <label for="it-desc" class="mb-1 block text-xs text-slate-300">Description</label>
          <input id="it-desc" required bind:value={tDesc} placeholder="VTI Quarterly Dividend" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div>
          <label for="it-amt" class="mb-1 block text-xs text-slate-300">Amount ($)</label>
          <input id="it-amt" required bind:value={tAmount} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showAddTxn = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save</button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if selectedHolding}
  <HoldingDetailModal
    securityId={selectedHolding.securityId}
    ticker={selectedHolding.ticker}
    accountId={selectedHolding.accountId}
    onClose={() => (selectedHolding = null)}
    onUpdated={() => void load()}
    onEditCostBasis={(h) => {
      selectedHolding = null;
      openCostBasisModal(h);
    }}
  />
{/if}

{#if taxModalOpen && taxProfileData}
  <TaxProfileModal
    profile={taxProfileData.profile}
    states={taxProfileData.states}
    resolved={taxProfileData.resolved}
    onClose={() => (taxModalOpen = false)}
    onSaved={() => {
      taxModalOpen = false;
      void load();
    }}
  />
{/if}
