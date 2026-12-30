<script lang="ts">
  import { onMount } from 'svelte';
  import { History, Home, RefreshCw, X } from 'lucide-svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import { api, getCachedApi } from '../lib/api';
  import {
    chartTheme,
    chartTooltip,
    formatAxisDate,
    formatZoomedAxisDollars,
    scrollableLegend,
    zoomedValueYAxis
  } from '../lib/charts';
  import { dollarsToCents, formatAccountType, formatMoney, todayISO } from '../lib/format';
  import type { Account, NetWorthHistory } from '../lib/types';

  const ranges = ['1M', '3M', '6M', 'YTD', '1Y', 'ALL'];

  let range = $state('6M');
  let chartMode = $state<'networth' | 'breakdown'>('networth');
  let data = $state<NetWorthHistory | null>(null);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let backfilling = $state(false);

  let valAccount = $state<Account | null>(null);
  let valBalance = $state('');
  let valDate = $state(todayISO());

  let homeEquityPairs = $derived.by(() => {
    const list = data?.accounts ?? [];
    const byID = new Map(list.map((a) => [a.id, a]));
    return list
      .filter((a) => a.type === 'asset' && a.linked_liability_account_id && byID.has(a.linked_liability_account_id))
      .map((asset) => {
        const loan = byID.get(asset.linked_liability_account_id!)!;
        const assetEff = asset.effective_balance_cents ?? asset.current_balance_cents;
        const loanEff = Math.abs(loan.effective_balance_cents ?? loan.current_balance_cents);
        const equity = assetEff - loanEff;
        const rawEquityPct = assetEff > 0 ? Math.round((equity / assetEff) * 1000) / 10 : 0;
        const equityPct = Math.max(0, Math.min(100, rawEquityPct));
        const ltvPct = assetEff > 0 ? Math.round((loanEff / assetEff) * 1000) / 10 : 0;
        const ownershipMismatch = (asset.ownership_pct ?? 100) !== (loan.ownership_pct ?? 100);
        return { asset, loan, assetEff, loanEff, equity, rawEquityPct, equityPct, ltvPct, ownershipMismatch };
      });
  });

  let chartOption = $derived.by((): EChartsCoreOption => {
    const pts = data?.series ?? [];
    const dates = pts.map((p) => p.date);
    const ct = chartTheme();

    if (chartMode === 'networth') {
      const nwVals = pts.map((p) => p.net_worth_cents / 100);
      const isPositive = (data?.change_cents ?? 0) >= 0;
      const lineColor = isPositive ? '#10b981' : '#fb7185';
      return {
        backgroundColor: 'transparent',
        tooltip: chartTooltip(ct, 'axis', {
          valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
        }),
        grid: { top: 20, right: 12, bottom: 28, left: 8, containLabel: true },
        xAxis: {
          type: 'category',
          data: dates,
          axisLine: { lineStyle: { color: ct.axisLine } },
          axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
        },
        yAxis: zoomedValueYAxis(ct, nwVals),
        series: [
          {
            name: 'Net Worth',
            type: 'line',
            smooth: true,
            showSymbol: false,
            lineStyle: { width: 2.5, color: lineColor },
            areaStyle: { opacity: 0.16, color: lineColor },
            itemStyle: { color: lineColor },
            data: nwVals
          }
        ]
      };
    }

    const stackedAssets = pts.map((p) => (p.cash_cents + p.investments_cents + p.other_assets_cents) / 100);
    const negLiabs = pts.map((p) => -p.liabilities_cents / 100);
    const allBreakdown = [...stackedAssets, ...negLiabs, ...pts.map((p) => p.net_worth_cents / 100)];
    const breakdownSpan = allBreakdown.length > 0 ? Math.max(...allBreakdown) - Math.min(...allBreakdown) : 0;

    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      legend: scrollableLegend(ct),
      grid: { top: 20, right: 12, bottom: 56, left: 8, containLabel: true },
      xAxis: {
        type: 'category',
        data: dates,
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: {
        type: 'value',
        scale: true,
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: {
          color: ct.axisLabel,
          fontSize: 10,
          formatter: (v: number) => formatZoomedAxisDollars(v, breakdownSpan)
        }
      },
      series: [
        {
          name: 'Cash',
          type: 'line',
          stack: 'assets',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.25 },
          itemStyle: { color: '#38bdf8' },
          data: pts.map((p) => p.cash_cents / 100)
        },
        {
          name: 'Investments',
          type: 'line',
          stack: 'assets',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.25 },
          itemStyle: { color: '#10b981' },
          data: pts.map((p) => p.investments_cents / 100)
        },
        {
          name: 'Other Assets',
          type: 'line',
          stack: 'assets',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.2 },
          itemStyle: { color: '#818cf8' },
          data: pts.map((p) => p.other_assets_cents / 100)
        },
        {
          name: 'Liabilities',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { type: 'dashed', width: 2 },
          itemStyle: { color: '#fb7185' },
          data: negLiabs
        },
        {
          name: 'Net Worth',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 3 },
          itemStyle: { color: ct.netWorthLine },
          data: pts.map((p) => p.net_worth_cents / 100)
        }
      ]
    };
  });

  async function load() {
    const cached = getCachedApi<NetWorthHistory>(`/net-worth?range=${encodeURIComponent(range)}`);
    if (cached) {
      data = cached;
      loading = false;
    } else {
      loading = true;
    }
    error = '';
    try {
      data = await api.getNetWorth(range);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load net worth history';
    } finally {
      loading = false;
    }
  }

  function selectRange(r: string) {
    range = r;
    void load();
  }

  async function handleBackfill() {
    backfilling = true;
    error = '';
    notice = '';
    try {
      const res = await api.backfillNetWorth();
      notice = `Backfilled ${res.inserted} missing daily balance snapshot(s) from posted transactions.`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Backfill failed';
    } finally {
      backfilling = false;
    }
  }

  function openValuation(acc: Account) {
    valAccount = acc;
    valBalance = (acc.current_balance_cents / 100).toFixed(2);
    valDate = todayISO();
  }

  async function saveValuation(e: Event) {
    e.preventDefault();
    if (!valAccount) return;
    await api.updateBalance(valAccount.id, dollarsToCents(valBalance), valDate);
    valAccount = null;
    await load();
  }

  onMount(load);
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Net Worth</h2>
      <p class="text-sm text-slate-400">Historical assets, liabilities &amp; daily balance snapshots</p>
    </div>
    <button
      onclick={handleBackfill}
      disabled={backfilling}
      class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800 disabled:opacity-60"
    >
      <History class="h-3.5 w-3.5" />
      {backfilling ? 'Backfilling...' : 'Backfill History'}
    </button>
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
    <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
      <div class="col-span-2 min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4 sm:col-span-1">
        <div class="text-xs text-slate-400">Net Worth</div>
        <div class="mt-1 truncate text-lg font-semibold text-white tabular-nums sm:text-xl">{formatMoney(data.current_net_worth_cents)}</div>
        <div class="mt-0.5 truncate text-[11px] tabular-nums {data.change_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
          {data.change_cents >= 0 ? '+' : ''}{formatMoney(data.change_cents)} ({data.change_pct >= 0 ? '+' : ''}{data.change_pct}%) · {data.range}
        </div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Cash</div>
        <div class="mt-1 truncate text-base font-semibold text-sky-300 tabular-nums sm:text-lg">{formatMoney(data.cash_cents)}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Investments</div>
        <div class="mt-1 truncate text-base font-semibold text-emerald-400 tabular-nums sm:text-lg">{formatMoney(data.investments_cents)}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Other Assets</div>
        <div class="mt-1 truncate text-base font-semibold text-indigo-300 tabular-nums sm:text-lg">{formatMoney(data.other_assets_cents)}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Liabilities</div>
        <div class="mt-1 truncate text-base font-semibold text-rose-400 tabular-nums sm:text-lg">{formatMoney(data.liabilities_cents)}</div>
      </div>
    </div>

    <!-- Chart Card -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
        <div class="text-sm font-semibold text-white">Net Worth Trend ({data.start_date} → {data.end_date})</div>
        <div class="flex flex-wrap items-center gap-2">
          <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5">
            <button
              type="button"
              onclick={() => (chartMode = 'networth')}
              class="rounded-md px-2.5 py-1 text-xs font-medium transition {chartMode === 'networth'
                ? 'bg-emerald-500 text-slate-950'
                : 'text-slate-400 hover:text-white'}"
            >
              Net Worth
            </button>
            <button
              type="button"
              onclick={() => (chartMode = 'breakdown')}
              class="rounded-md px-2.5 py-1 text-xs font-medium transition {chartMode === 'breakdown'
                ? 'bg-emerald-500 text-slate-950'
                : 'text-slate-400 hover:text-white'}"
            >
              Breakdown
            </button>
          </div>
          <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5">
            {#each ranges as r}
              <button
                type="button"
                onclick={() => selectRange(r)}
                class="rounded-md px-2.5 py-1 text-xs font-medium transition {range === r
                  ? 'bg-emerald-500 text-slate-950'
                  : 'text-slate-400 hover:text-white'}"
              >
                {r}
              </button>
            {/each}
          </div>
        </div>
      </div>
      <EChart option={chartOption} height="340px" />
    </div>

    {#if homeEquityPairs.length > 0}
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <h3 class="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
          <Home class="h-4 w-4 text-emerald-400" />
          Property &amp; Home Equity
        </h3>
        <div class="grid gap-3 md:grid-cols-2">
          {#each homeEquityPairs as pair}
            <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex min-w-0 items-center gap-2.5">
                  <InstitutionIcon
                    iconUrl={pair.asset.icon_url}
                    institutionName={pair.asset.institution_name}
                    accountName={pair.asset.name}
                    accountType={pair.asset.type}
                    accountSubtype={pair.asset.subtype}
                    size="sm"
                  />
                  <div class="min-w-0">
                    <div class="truncate text-sm font-semibold text-white">{pair.asset.name}</div>
                    <div class="truncate text-[11px] text-slate-500">
                      {pair.asset.ownership_pct ?? 100}% owned · {pair.loan.name} ({pair.loan.ownership_pct ?? 100}%)
                    </div>
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1 text-[10px] font-semibold">
                  <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-emerald-300 tabular-nums">
                    {pair.rawEquityPct}% Eq
                  </span>
                  <span class="rounded-full bg-rose-500/15 px-2 py-0.5 text-rose-300 tabular-nums">
                    {pair.ltvPct}% LTV
                  </span>
                </div>
              </div>

              <div class="mt-3 h-2 w-full overflow-hidden rounded-full bg-rose-500/35">
                <div
                  class="h-full rounded-full bg-emerald-500 transition-all"
                  style="width: {pair.equityPct}%"
                ></div>
              </div>

              <div class="mt-3 grid grid-cols-3 gap-2 text-xs">
                <div class="min-w-0">
                  <div class="truncate text-slate-500">Your Value</div>
                  <div class="truncate font-semibold text-slate-200 tabular-nums">{formatMoney(pair.assetEff, pair.asset.currency)}</div>
                </div>
                <div class="min-w-0">
                  <div class="truncate text-slate-500">Your Mortgage</div>
                  <div class="truncate font-semibold text-rose-300 tabular-nums">{formatMoney(pair.loanEff, pair.loan.currency)}</div>
                </div>
                <div class="min-w-0">
                  <div class="truncate text-slate-500">Net Equity</div>
                  <div class="truncate font-semibold {pair.equity >= 0 ? 'text-emerald-400' : 'text-rose-400'} tabular-nums">
                    {formatMoney(pair.equity, pair.asset.currency)}
                  </div>
                </div>
              </div>

              {#if pair.ownershipMismatch}
                <div class="mt-2.5 rounded-lg border border-amber-500/30 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-200">
                  Ownership % differs between {pair.asset.name} ({pair.asset.ownership_pct ?? 100}%) and {pair.loan.name} ({pair.loan.ownership_pct ?? 100}%). Edit either account in Accounts to align.
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <!-- Account Valuation Breakdown -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <h3 class="mb-3 text-sm font-semibold text-white">Included Accounts</h3>
      {#if data.accounts.length === 0}
        <p class="py-4 text-sm text-slate-500">No accounts are currently included in net worth.</p>
      {:else}
        <!-- Mobile Stacked Accounts -->
        <div class="divide-y divide-slate-800/70 sm:hidden">
          {#each data.accounts as acc}
            <div class="flex flex-wrap items-center justify-between gap-2 py-3">
              <div class="flex min-w-0 flex-1 items-center gap-2.5">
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
                  <div class="flex items-center gap-1.5">
                    <span class="truncate text-sm font-medium text-slate-100" title={acc.name}>{acc.name}</span>
                    {#if (acc.ownership_pct ?? 100) < 100}
                      <span class="shrink-0 rounded bg-indigo-500/15 px-1.5 py-0.5 text-[10px] font-medium text-indigo-300">
                        {acc.ownership_pct}%
                      </span>
                    {/if}
                  </div>
                  <div class="text-xs text-slate-500">{formatAccountType(acc.type)}</div>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <div class="text-right">
                  <div class="text-sm font-medium whitespace-nowrap text-white tabular-nums">
                    {formatMoney(acc.effective_balance_cents ?? acc.current_balance_cents, acc.currency)}
                  </div>
                  {#if (acc.ownership_pct ?? 100) < 100}
                    <div class="text-[10px] text-slate-500 tabular-nums">
                      of {formatMoney(acc.current_balance_cents, acc.currency)}
                    </div>
                  {/if}
                </div>
                <button
                  onclick={() => openValuation(acc)}
                  class="inline-flex items-center gap-1 rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-slate-800"
                >
                  <RefreshCw class="h-3 w-3" /> Update
                </button>
              </div>
            </div>
          {/each}
        </div>

        <div class="hidden overflow-x-auto sm:block">
          <table class="w-full min-w-[620px] text-left text-sm">
            <thead class="border-b border-slate-800 text-xs text-slate-400">
              <tr>
                <th class="pr-4 pb-2.5 pl-0 font-medium whitespace-nowrap">Account</th>
                <th class="px-4 pb-2.5 font-medium whitespace-nowrap">Category</th>
                <th class="px-4 pb-2.5 text-right font-medium whitespace-nowrap">Balance</th>
                <th class="pb-2.5 pr-0 pl-4 text-right font-medium"></th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-800/70">
              {#each data.accounts as acc}
                <tr>
                  <td class="py-2.5 pr-4 pl-0 font-medium text-slate-100" title={acc.name}>
                    <div class="flex max-w-[220px] items-center gap-2.5 sm:max-w-[300px] lg:max-w-[380px]">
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
                      <span class="truncate">{acc.name}</span>
                      {#if (acc.ownership_pct ?? 100) < 100}
                        <span class="shrink-0 rounded bg-indigo-500/15 px-1.5 py-0.5 text-[10px] font-medium text-indigo-300">
                          {acc.ownership_pct}%
                        </span>
                      {/if}
                    </div>
                  </td>
                  <td class="px-4 py-2.5 text-xs whitespace-nowrap text-slate-400">{formatAccountType(acc.type)}</td>
                  <td class="px-4 py-2.5 text-right font-medium whitespace-nowrap text-white tabular-nums">
                    {formatMoney(acc.effective_balance_cents ?? acc.current_balance_cents, acc.currency)}
                    {#if (acc.ownership_pct ?? 100) < 100}
                      <div class="text-[10px] font-normal text-slate-500">
                        of {formatMoney(acc.current_balance_cents, acc.currency)}
                      </div>
                    {/if}
                  </td>
                  <td class="py-2.5 pr-0 pl-4 text-right whitespace-nowrap">
                    <button
                      onclick={() => openValuation(acc)}
                      class="inline-flex items-center gap-1 rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-slate-800"
                    >
                      <RefreshCw class="h-3 w-3" /> Update
                    </button>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {/if}
</div>

{#if valAccount}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-sm rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-3 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Record Valuation</h3>
        <button onclick={() => (valAccount = null)} class="text-slate-400 hover:text-white"><X class="h-5 w-5" /></button>
      </div>
      <p class="mb-3 text-xs text-slate-400">{valAccount.name}</p>
      <form onsubmit={saveValuation} class="space-y-4">
        <div>
          <label for="val-bal" class="mb-1 block text-xs text-slate-300">
            {(valAccount.ownership_pct ?? 100) < 100
              ? `Full (100%) Value / Balance ($)`
              : 'Balance / Value ($)'}
          </label>
          <input id="val-bal" required bind:value={valBalance} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          {#if (valAccount.ownership_pct ?? 100) < 100}
            <p class="mt-1 text-[11px] text-indigo-300">
              Your {valAccount.ownership_pct}% share: {formatMoney(Math.round(dollarsToCents(valBalance) * ((valAccount.ownership_pct ?? 100) / 100)), valAccount.currency)}
            </p>
          {/if}
        </div>
        <div>
          <label for="val-date" class="mb-1 block text-xs text-slate-300">Date</label>
          <input id="val-date" type="date" required bind:value={valDate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="flex justify-end gap-2">
          <button type="button" onclick={() => (valAccount = null)} class="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-1.5 text-xs font-semibold text-slate-950">Save</button>
        </div>
      </form>
    </div>
  </div>
{/if}
