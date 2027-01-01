<script lang="ts">
  import { tick, onMount } from 'svelte';
  import { ChevronRight, Pencil, Plus, Trash2, X } from '@lucide/svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import HoldingDetailModal from '../components/HoldingDetailModal.svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import InvestmentAnalyticsTab from '../components/InvestmentAnalyticsTab.svelte';
  import InvestmentIncomeTab from '../components/InvestmentIncomeTab.svelte';
  import MissingInfoBanner from '../components/MissingInfoBanner.svelte';
  import Modal from '../components/Modal.svelte';
  import MoneyInput from '../components/MoneyInput.svelte';
  import PortfolioBenchmarkCard from '../components/PortfolioBenchmarkCard.svelte';
  import TaxLotsModal from '../components/TaxLotsModal.svelte';
  import SegmentedControl from '../components/SegmentedControl.svelte';
  import TabBar from '../components/TabBar.svelte';
  import TaxProfileModal from '../components/TaxProfileModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import {
    chartTheme,
    chartTooltip,
    compactDollarYAxis,
    dateXAxis,
    dollarTooltip,
    scrollableLegend
  } from '../lib/charts';
  import { dollarsToCents, formatMoney, todayISO, trimInput } from '../lib/format';
  import {
    ASSET_CLASS_OPTIONS,
    cbSourceBadgeClass,
    cbSourceLabel,
    defaultHoldingFieldsForAccount,
    formatPrice,
    formatShares,
    isCryptoAccount,
    isHoldingsAccount,
    isPreciousMetalsAccount
  } from '../lib/investments';
  import {
    dismissMissingItem as persistDismissMissing,
    readDismissedMissing
  } from '../lib/missingInfo';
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

  function dismissMissingItem(id: string) {
    dismissedMissing = persistDismissMissing(dismissedMissing, id);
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
  let showTaxLots = $state(false);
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
    { key: 'crypto', label: 'Crypto' },
    { key: 'alternatives', label: 'Alternatives' }
  ];
  let targetDraft = $state<Record<string, string>>({
    us_equity: '0',
    intl_equity: '0',
    fixed_income: '0',
    cash: '0',
    crypto: '0',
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

  let showAddHolding = $state(false);
  let hAccID = $state('');
  let hTicker = $state('');
  let hName = $state('');
  let hSecType = $state('etf');
  let hAssetClass = $state('us_equity');
  let hShares = $state('10');
  let hValue = $state('1000.00');
  let hCost = $state('');
  let hPriceMicros = $state<number | null>(null);
  let hLookupBusy = $state(false);
  let hLookupInfo = $state<{ price: number; changePct?: number; date: string } | null>(null);
  let hLookupError = $state('');
  let selectedHAccount = $derived(accounts.find((a) => a.id === hAccID) ?? null);
  let isSelectedAccountCrypto = $derived(isCryptoAccount(selectedHAccount));
  let isSelectedAccountMetals = $derived(isPreciousMetalsAccount(selectedHAccount));
  let isSelectedAccountLockedType = $derived(isSelectedAccountCrypto || isSelectedAccountMetals);

  function applyAccountHoldingDefaults(accID: string) {
    const acc = accounts.find((a) => a.id === accID) ?? null;
    const d = defaultHoldingFieldsForAccount(acc);
    hSecType = d.securityType;
    hAssetClass = d.assetClass;
  }

  function openAddHoldingModal() {
    const targetID = hAccID || invAccounts[0]?.id || accounts[0]?.id || '';
    hAccID = targetID;
    applyAccountHoldingDefaults(targetID);
    hLookupInfo = null;
    hLookupError = '';
    hPriceMicros = null;
    showAddHolding = true;
  }

  async function handleLookupTicker() {
    const sym = hTicker.trim().toUpperCase();
    if (!sym) {
      hLookupError = 'Enter a ticker symbol first.';
      return;
    }
    hLookupBusy = true;
    hLookupError = '';
    try {
      const q = await api.lookupQuote(
        sym,
        isSelectedAccountCrypto ? 'crypto' : isSelectedAccountMetals ? 'commodity' : hSecType
      );
      hTicker = q.symbol;
      hName = q.name;
      if (isSelectedAccountCrypto) {
        hSecType = 'crypto';
        hAssetClass = 'crypto';
      } else if (isSelectedAccountMetals) {
        hSecType = 'commodity';
        hAssetClass = 'alternatives';
      } else {
        if (q.security_type) hSecType = q.security_type;
        if (q.asset_class && q.asset_class !== 'unclassified') hAssetClass = q.asset_class;
      }
      hPriceMicros = q.price_micros;
      const unitPrice = q.price_micros / 1_000_000;
      const sh = parseFloat(hShares || '0');
      if (Number.isFinite(sh) && sh > 0) {
        hValue = (sh * unitPrice).toFixed(2);
      }
      hLookupInfo = { price: unitPrice, changePct: q.day_change_pct, date: q.price_date };
    } catch (err) {
      hLookupInfo = null;
      hLookupError = err instanceof Error ? err.message : 'Ticker lookup failed';
    } finally {
      hLookupBusy = false;
    }
  }

  function handleSharesInput() {
    if (hPriceMicros == null || hPriceMicros <= 0) return;
    const sh = parseFloat(hShares || '0');
    if (Number.isFinite(sh) && sh >= 0) {
      hValue = ((sh * hPriceMicros) / 1_000_000).toFixed(2);
    }
  }

  let showAddTxn = $state(false);
  let tAccID = $state('');
  let tDate = $state(todayISO());
  let tSubtype = $state('dividend');
  let tDesc = $state('');
  let tAmount = $state('50.00');

  let invAccounts = $derived(accounts.filter((a) => isHoldingsAccount(a)));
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
      color: ['#10b981', '#38bdf8', '#818cf8', '#f59e0b', '#f97316', '#ec4899', '#64748b'],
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
      tooltip: dollarTooltip(ct, 'axis'),
      grid: { top: 18, right: 12, bottom: 28, left: 52 },
      xAxis: dateXAxis(ct, pts.map((p) => p.month)),
      yAxis: compactDollarYAxis(ct),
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
        crypto: String(saved.crypto ?? 0),
        alternatives: String(saved.alternatives ?? 0)
      };
      const firstInv = accounts.find((a) => isHoldingsAccount(a)) ?? accounts[0];
      if (!hAccID && firstInv) {
        hAccID = firstInv.id;
        applyAccountHoldingDefaults(firstInv.id);
      }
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

  function parseOptionalNonNegativeCents(raw: string): { ok: true; cents: number | null } | { ok: false; error: string } {
    const cleaned = trimInput(raw).replace(/[$,\s]/g, '');
    if (!cleaned) return { ok: true, cents: null };
    if (!/^(?:\d+(?:\.\d{0,2})?|\.\d{1,2})$/.test(cleaned)) {
      return { ok: false, error: 'Enter a non-negative dollar amount (for example 0 or 125000.00).' };
    }
    return { ok: true, cents: dollarsToCents(cleaned) };
  }

  function openCostBasisModal(h: HoldingView) {
    cbHolding = h;
    cbValue = h.cost_basis_cents != null && h.cost_basis_source !== 'cash_par'
      ? (h.cost_basis_cents / 100).toFixed(2)
      : '';
  }

  async function saveCostBasisOverride(clear = false) {
    if (!cbHolding) return;
    error = '';
    let cents: number | null = null;
    if (!clear) {
      const parsed = parseOptionalNonNegativeCents(cbValue);
      if (!parsed.ok) {
        error = parsed.error;
        return;
      }
      cents = parsed.cents;
    }
    cbBusy = true;
    try {
      await api.setCostBasisOverride({
        account_id: cbHolding.account_id,
        security_id: cbHolding.security_id,
        cost_basis_cents: cents
      });
      ui.toast.success(cents === null ? 'Cleared manual cost basis override' : 'Saved cost basis override');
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
    error = '';
    const parsedCB = parseOptionalNonNegativeCents(hCost);
    if (!parsedCB.ok) {
      error = parsedCB.error;
      return;
    }
    try {
      const qtyMicros = Math.round(parseFloat(hShares || '0') * 1_000_000);
      await api.createHolding({
        account_id: hAccID,
        ticker: hTicker.trim() || null,
        security_name: hName.trim(),
        security_type: isSelectedAccountCrypto ? 'crypto' : isSelectedAccountMetals ? 'commodity' : hSecType,
        asset_class: isSelectedAccountCrypto ? 'crypto' : isSelectedAccountMetals ? 'alternatives' : hAssetClass,
        quantity_micros: qtyMicros,
        price_micros: hPriceMicros ?? 0,
        market_value_cents: dollarsToCents(hValue),
        cost_basis_cents: parsedCB.cents
      });
      showAddHolding = false;
      hTicker = '';
      hName = '';
      hCost = '';
      hPriceMicros = null;
      hLookupInfo = null;
      hLookupError = '';
      ui.bumpDataVersion();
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
    ui.bumpDataVersion();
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
    <div class="flex flex-wrap gap-2">
      <button
        onclick={() => (showTaxLots = true)}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
      >
        Tax Lots &amp; CSV
      </button>
      <button
        onclick={() => (showAddTxn = true)}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
      >
        <Plus class="h-3.5 w-3.5" />
        Log Activity
      </button>
      <button
        onclick={() => openAddHoldingModal()}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-4 w-4" />
        Add Holding
      </button>
    </div>
  </div>

  <!-- Instant Sub-tabs -->
  <TabBar
    ariaLabel="Investments sections"
    tabs={[
      { id: 'overview', label: 'Overview' },
      { id: 'analytics', label: 'Analytics & Tax', shortLabel: 'Analytics' },
      { id: 'holdings', label: 'Holdings' },
      { id: 'income', label: 'Income & Activity', shortLabel: 'Income' }
    ]}
    value={subTab}
    onChange={(id) => (subTab = id)}
  />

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
          Yield {data.analytics?.trailing_portfolio_yield_pct.toFixed(2) ?? '0.00'}% · YoC {data.analytics?.portfolio_yield_on_cost_pct.toFixed(2) ?? '0.00'}%{data.portfolio_xirr_pct != null ? ` · XIRR ${data.portfolio_xirr_pct.toFixed(1)}%` : ''}
        </div>
      </div>
    </div>

    <MissingInfoBanner
      items={visibleMissingInfo}
      title="Missing info affecting estimates ({visibleMissingInfo.length})"
      subtitle="Add these for more accurate calculations"
      compactSubtitleOnMobile={true}
      inlineImpactOnDesktop={true}
      onAction={handleMissingAction}
      onDismiss={dismissMissingItem}
    />

    {#if subTab === 'overview'}
      <!-- Charts -->
      <div class="grid gap-6 lg:grid-cols-2">
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-white">Allocation Breakdown</h3>
            <SegmentedControl
              options={[
                { value: 'asset_class', label: 'Asset Class' },
                { value: 'tax_bucket', label: 'Tax Bucket' },
                { value: 'security_type', label: 'Type' }
              ]}
              value={allocMode}
              onChange={(m) => (allocMode = m)}
            />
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

      <!-- Portfolio Performance vs. Benchmark & Value Trend -->
      <PortfolioBenchmarkCard
        portfolioHistory={data.portfolio_history ?? []}
        {historyRange}
        onChangeHistoryRange={changeHistoryRange}
        onQuotesRefreshed={() => void load()}
        onSelectHolding={(opts) => (selectedHolding = opts)}
      />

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
                      accountType={accountByID.get(acc.account_id)?.type ?? 'investment'}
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
                          accountType={accountByID.get(acc.account_id)?.type ?? 'investment'}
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
                      {h.account_name} · {h.snapshot_date}{#if h.expense_ratio_pct != null && h.expense_ratio_source !== 'spot_zero' && h.expense_ratio_source !== 'equity_zero'} · ER {h.expense_ratio_pct.toFixed(2)}%{/if}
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
                    {#if isCryptoAccount(accountByID.get(h.account_id))}
                      <span class="rounded border border-orange-500/30 bg-orange-500/10 px-2 py-1 text-xs font-medium text-orange-300">Crypto</span>
                    {:else if isPreciousMetalsAccount(accountByID.get(h.account_id))}
                      <span class="rounded border border-amber-500/30 bg-amber-500/10 px-2 py-1 text-xs font-medium text-amber-300">Alternatives</span>
                    {:else}
                      <select
                        value={h.asset_class}
                        aria-label="Asset class for {h.ticker || h.security_name}"
                        onclick={(e) => e.stopPropagation()}
                        onchange={(e) => handleUpdateClass(h.security_id, (e.currentTarget as HTMLSelectElement).value)}
                        class="w-32 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200"
                      >
                        {#each ASSET_CLASS_OPTIONS as opt}
                          <option value={opt.value}>{opt.label}</option>
                        {/each}
                      </select>
                    {/if}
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
                          {h.account_name} · {h.snapshot_date}{#if h.expense_ratio_pct != null && h.expense_ratio_source !== 'spot_zero' && h.expense_ratio_source !== 'equity_zero'} · ER {h.expense_ratio_pct.toFixed(2)}%{/if}
                        </div>
                      </div>
                    </td>
                    <td class="px-4 py-3 whitespace-nowrap">
                      {#if isCryptoAccount(accountByID.get(h.account_id))}
                        <span class="rounded border border-orange-500/30 bg-orange-500/10 px-2 py-1 text-xs font-medium text-orange-300">Crypto</span>
                      {:else if isPreciousMetalsAccount(accountByID.get(h.account_id))}
                        <span class="rounded border border-amber-500/30 bg-amber-500/10 px-2 py-1 text-xs font-medium text-amber-300">Alternatives</span>
                      {:else}
                        <select
                          value={h.asset_class}
                          aria-label="Asset class for {h.ticker || h.security_name}"
                          onclick={(e) => e.stopPropagation()}
                          onchange={(e) => handleUpdateClass(h.security_id, (e.currentTarget as HTMLSelectElement).value)}
                          class="w-36 rounded border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200"
                        >
                          {#each ASSET_CLASS_OPTIONS as opt}
                            <option value={opt.value}>{opt.label}</option>
                          {/each}
                        </select>
                      {/if}
                    </td>
                    <td class="px-4 py-3 text-right text-xs whitespace-nowrap text-slate-300 tabular-nums">
                      <div>{formatShares(h.quantity_micros, h.security_type)}</div>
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
        onSelectHolding={(opts) => (selectedHolding = opts)}
      />
    {/if}
  {/if}
</div>

{#if cbHolding}
  <Modal
    open={true}
    onClose={() => (cbHolding = null)}
    closeDisabled={cbBusy}
    title="Cost Basis Override"
    subtitle="{cbHolding.ticker || cbHolding.security_name} · {cbHolding.account_name}"
    titleClass="text-base font-semibold text-white"
    headerClass="mb-3"
    maxWidth="sm"
    closeLabel="Close cost basis modal"
  >
      <p class="mb-3 text-xs text-slate-400">
        Current value: <strong class="text-white tabular-nums">{formatMoney(cbHolding.market_value_cents)}</strong>.
        Overrides persist across Plaid syncs (enter <strong class="text-slate-200">0</strong> for zero-basis stock grants, or leave blank to clear and revert to provider).
      </p>
      <div class="mb-4">
        <label for="cb-input" class="mb-1 block text-xs text-slate-300">Total Cost Basis ($)</label>
        <input
          id="cb-input"
          type="text"
          inputmode="decimal"
          placeholder="e.g. 0 or 125000.00"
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
  </Modal>
{/if}

{#if showAddHolding}
  <Modal open={true} onClose={() => (showAddHolding = false)} title="Add Manual Holding" maxWidth="md" closeLabel="Close add holding modal">
      <form onsubmit={handleAddHolding} class="space-y-3">
        <div>
          <label for="h-acc" class="mb-1 block text-xs text-slate-300">Account</label>
          <select id="h-acc" required bind:value={hAccID} onchange={() => applyAccountHoldingDefaults(hAccID)} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            {#each (invAccounts.length > 0 ? invAccounts : accounts) as a}
              <option value={a.id}>{a.name}</option>
            {/each}
          </select>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div>
            <label for="h-tick" class="mb-1 block text-xs text-slate-300">Ticker</label>
            <div class="flex gap-1.5">
              <input
                id="h-tick"
                bind:value={hTicker}
                oninput={() => {
                  hPriceMicros = null;
                  hLookupInfo = null;
                  hLookupError = '';
                }}
                placeholder={hSecType === 'crypto' ? 'BTC' : hSecType === 'commodity' ? 'GOLD' : 'VTI'}
                class="w-full min-w-0 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm uppercase text-white"
              />
              <button
                type="button"
                disabled={hLookupBusy}
                onclick={() => void handleLookupTicker()}
                class="shrink-0 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs font-medium text-emerald-300 hover:bg-slate-800 disabled:opacity-60"
              >
                {hLookupBusy ? '...' : 'Lookup'}
              </button>
            </div>
          </div>
          <div class="sm:col-span-2">
            <label for="h-name" class="mb-1 block text-xs text-slate-300">Security Name</label>
            <input id="h-name" required bind:value={hName} placeholder={hSecType === 'crypto' ? 'Bitcoin USD' : hSecType === 'commodity' ? 'Gold Bullion (troy oz)' : 'Vanguard Total Stock Market'} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
        </div>
        {#if hSecType === 'crypto'}
          <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
            <span class="text-slate-500">Quick fill:</span>
            {#each ['BTC', 'ETH', 'SOL', 'USDC'] as coin}
              <button
                type="button"
                onclick={() => {
                  hTicker = coin;
                  hAssetClass = 'crypto';
                  void handleLookupTicker();
                }}
                class="rounded-full border border-orange-500/30 bg-orange-500/10 px-2 py-0.5 font-medium text-orange-300 hover:bg-orange-500/20"
              >
                {coin}
              </button>
            {/each}
          </div>
        {:else if hSecType === 'commodity'}
          <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
            <span class="text-slate-500">Quick fill:</span>
            {#each [{ label: 'Gold (GC=F)', sym: 'GC=F' }, { label: 'Silver (SI=F)', sym: 'SI=F' }, { label: 'Platinum (PL=F)', sym: 'PL=F' }] as m}
              <button
                type="button"
                onclick={() => {
                  hTicker = m.sym;
                  hAssetClass = 'alternatives';
                  void handleLookupTicker();
                }}
                class="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 font-medium text-amber-300 hover:bg-amber-500/20"
              >
                {m.label}
              </button>
            {/each}
          </div>
        {/if}
        {#if hLookupInfo}
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 text-[11px] text-emerald-200 tabular-nums">
            <span>
              Quote: <strong>${hLookupInfo.price.toFixed(2)}</strong>
              {#if hLookupInfo.changePct != null}
                <span class={hLookupInfo.changePct >= 0 ? 'text-emerald-300' : 'text-rose-300'}>
                  ({hLookupInfo.changePct >= 0 ? '+' : ''}{hLookupInfo.changePct.toFixed(2)}%)
                </span>
              {/if}
            </span>
            <span class="text-emerald-300/80">as of {hLookupInfo.date}</span>
          </div>
        {/if}
        {#if hLookupError}
          <div class="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-1.5 text-[11px] text-rose-300">
            {hLookupError}
          </div>
        {/if}
        {#if !isSelectedAccountLockedType}
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="h-class" class="mb-1 block text-xs text-slate-300">Asset Class</label>
            <select id="h-class" bind:value={hAssetClass} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="us_equity">US Equity</option>
              <option value="intl_equity">Intl Equity</option>
              <option value="fixed_income">Fixed Income</option>
              <option value="cash">Cash</option>
              <option value="crypto">Crypto</option>
              <option value="alternatives">Alternatives</option>
            </select>
          </div>
          <div class="min-w-0">
            <label for="h-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select
              id="h-type"
              bind:value={hSecType}
              onchange={() => {
                if (hSecType === 'crypto') hAssetClass = 'crypto';
                else if (hSecType === 'commodity') hAssetClass = 'alternatives';
                else if (hSecType === 'cash') hAssetClass = 'cash';
                else if (hSecType === 'bond') hAssetClass = 'fixed_income';
              }}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              <option value="etf">ETF</option>
              <option value="mutual_fund">Mutual Fund</option>
              <option value="equity">Stock</option>
              <option value="bond">Bond</option>
              <option value="cash">Cash</option>
              <option value="crypto">Crypto</option>
              <option value="commodity">Precious Metal / Commodity</option>
            </select>
          </div>
        </div>
        {/if}
        <div class="grid grid-cols-1 items-end gap-3 sm:grid-cols-3">
          <div class="min-w-0">
            <label for="h-sh" class="mb-1 block text-xs text-slate-300">
              {hSecType === 'crypto' ? 'Coins / Units' : hSecType === 'commodity' ? 'Troy Oz' : 'Shares'}
            </label>
            <input id="h-sh" required bind:value={hShares} oninput={handleSharesInput} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div class="min-w-0">
            <label for="h-mv" class="mb-1 block text-xs text-slate-300">Market Value</label>
            <MoneyInput id="h-mv" required prefix="$" allowCents={true} bind:value={hValue} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="h-cb" class="mb-1 block text-xs text-slate-300">Cost Basis</label>
            <MoneyInput id="h-cb" prefix="$" allowCents={true} bind:value={hCost} placeholder="Optional" class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showAddHolding = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save</button>
        </div>
      </form>
  </Modal>
{/if}

{#if showAddTxn}
  <Modal open={true} onClose={() => (showAddTxn = false)} title="Log Investment Activity" maxWidth="md" closeLabel="Close log activity modal">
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
          <label for="it-amt" class="mb-1 block text-xs text-slate-300">Amount</label>
          <MoneyInput id="it-amt" required prefix="$" allowCents={true} allowNegative={true} bind:value={tAmount} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showAddTxn = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save</button>
        </div>
      </form>
  </Modal>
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

{#if showTaxLots}
  <TaxLotsModal
    investmentAccounts={invAccounts}
    onClose={() => (showTaxLots = false)}
    onImported={() => void load()}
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
