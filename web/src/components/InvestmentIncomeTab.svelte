<script lang="ts">
  import { onMount } from 'svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from './EChart.svelte';
  import SegmentedControl from './SegmentedControl.svelte';
  import { api } from '../lib/api';
  import {
    chartTheme,
    chartTooltip,
    compactDollarYAxis,
    dateXAxis,
    formatAxisDate
  } from '../lib/charts';
  import { formatMoney, todayISO } from '../lib/format';
  import { formatPrice, formatShares, isHoldingsAccount } from '../lib/investments';
  import type {
    Account,
    DividendForecast,
    HoldingIncomeSummary,
    InvestmentActivitySummary,
    InvestmentTransactionView
  } from '../lib/types';

  let {
    dividendsByHolding,
    dividendForecast,
    accounts,
    onSelectHolding
  }: {
    dividendsByHolding: HoldingIncomeSummary[];
    dividendForecast?: DividendForecast;
    accounts: Account[];
    onSelectHolding?: (opts: { securityId?: string; ticker?: string; accountId?: string }) => void;
  } = $props();

  function subtypeBadgeClass(sub: string): string {
    switch (sub.toLowerCase()) {
      case 'buy':
        return 'bg-emerald-500/15 text-emerald-300';
      case 'sell':
        return 'bg-rose-500/15 text-rose-300';
      case 'dividend':
      case 'interest':
        return 'bg-sky-500/15 text-sky-300';
      case 'fee':
      case 'tax':
        return 'bg-amber-500/15 text-amber-300';
      default:
        return 'bg-slate-700/60 text-slate-300';
    }
  }

  function amountClass(sub: string): string {
    switch (sub.toLowerCase()) {
      case 'dividend':
      case 'interest':
      case 'sell':
        return 'text-emerald-400';
      case 'fee':
      case 'tax':
        return 'text-rose-300';
      default:
        return 'text-slate-100';
    }
  }

  function formatTradeMeta(act: InvestmentTransactionView): string {
    const parts: string[] = [];
    if (act.quantity_micros !== 0) {
      parts.push(`${formatShares(Math.abs(act.quantity_micros))} sh`);
    }
    if (act.price_micros > 0) {
      parts.push(`@ ${formatPrice(act.price_micros)}`);
    }
    if (act.fees_cents > 0) {
      parts.push(`Fee ${formatMoney(act.fees_cents)}`);
    }
    return parts.join(' ');
  }

  function hasDifferentDescription(act: InvestmentTransactionView): boolean {
    if (!act.security_name) return false;
    const desc = act.description.trim().toLowerCase();
    const secName = act.security_name.trim().toLowerCase();
    return Boolean(desc) && desc !== secName;
  }

  function canOpenHolding(act: InvestmentTransactionView): boolean {
    return Boolean(onSelectHolding && (act.security_id || act.ticker));
  }

  function openActivityHolding(act: InvestmentTransactionView) {
    if (!onSelectHolding) return;
    if (act.security_id || act.ticker) {
      onSelectHolding({
        securityId: act.security_id || undefined,
        ticker: act.ticker || undefined,
        accountId: act.account_id
      });
    }
  }

  let range = $state<'1M' | '3M' | '6M' | 'YTD' | '1Y' | 'ALL' | 'CUSTOM'>('1Y');
  let customStart = $state(new Date(Date.now() - 90 * 86_400_000).toISOString().slice(0, 10));
  let customEnd = $state(todayISO());
  let subtype = $state('');
  let accountId = $state('');

  let txns = $state<InvestmentTransactionView[]>([]);
  let summary = $state<InvestmentActivitySummary>({
    buys_cents: 0,
    sells_cents: 0,
    dividends_cents: 0,
    interest_cents: 0,
    fees_cents: 0,
    net_flows_cents: 0,
    count: 0
  });
  let loading = $state(false);
  let error = $state('');

  let invAccounts = $derived(accounts.filter((a) => isHoldingsAccount(a)));

  let forecastOption = $derived.by((): EChartsCoreOption => {
    const months = dividendForecast?.months ?? [];
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        formatter: (params: unknown) => {
          const arr = Array.isArray(params) ? params : [params];
          const p = arr[0] as { dataIndex?: number; name?: string; value?: number } | undefined;
          if (!p) return '';
          const m = months[p.dataIndex ?? 0];
          const amt = formatMoney(Math.round((Number(p.value) || 0) * 100));
          const payers = m?.top_payers?.length ? `\nTop: ${m.top_payers.join(', ')}` : '';
          return `${p.name ?? ''}: ${amt}${payers}`;
        }
      }),
      grid: { top: 18, right: 12, bottom: 28, left: 52 },
      xAxis: dateXAxis(ct, months.map((m) => m.month)),
      yAxis: compactDollarYAxis(ct),
      series: [
        {
          name: 'Projected Dividends',
          type: 'bar',
          itemStyle: { color: '#38bdf8', borderRadius: [4, 4, 0, 0] },
          data: months.map((m) => m.projected_cents / 100)
        }
      ]
    };
  });

  async function loadActivity() {
    loading = true;
    error = '';
    try {
      const res = await api.getInvestmentActivity({
        range,
        start_date: range === 'CUSTOM' ? customStart : undefined,
        end_date: range === 'CUSTOM' ? customEnd : undefined,
        account_id: accountId || undefined,
        subtype: subtype || undefined,
        limit: 500
      });
      txns = res.transactions;
      summary = res.summary;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load activity';
    } finally {
      loading = false;
    }
  }

  function selectRange(r: typeof range) {
    range = r;
    void loadActivity();
  }

  onMount(() => {
    void loadActivity();
  });
</script>

<!-- Forward 12M Dividend Forecast -->
{#if dividendForecast && dividendForecast.projected_annual_cents > 0}
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <div>
        <h3 class="text-sm font-semibold text-white">Forward 12M Dividend Forecast</h3>
        <p class="text-xs text-slate-500">Projected from trailing payment cadence &amp; amounts (planning estimate).</p>
      </div>
      <span class="rounded-full bg-sky-500/15 px-3 py-1 text-xs font-semibold text-sky-300 tabular-nums">
        Est. {formatMoney(dividendForecast.projected_annual_cents)}/yr
      </span>
    </div>
    <EChart option={forecastOption} height="220px" />
    <div class="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
      {#each dividendForecast.months.slice(0, 6) as m}
        <div class="rounded-lg border border-slate-800 bg-slate-950/60 p-2 text-xs">
          <div class="text-[10px] text-slate-400">{formatAxisDate(m.month)}</div>
          <div class="font-semibold text-white tabular-nums">{formatMoney(m.projected_cents)}</div>
          {#if m.top_payers && m.top_payers.length > 0}
            <div class="truncate text-[10px] text-slate-500">{m.top_payers.join(', ')}</div>
          {/if}
        </div>
      {/each}
    </div>
  </div>
{/if}

<!-- Dividends by Holding -->
<div class="rounded-2xl border border-slate-800 bg-slate-900/80">
  <div class="px-5 pt-5 pb-3">
    <h3 class="text-sm font-semibold text-white">Trailing 12M Dividends by Holding</h3>
    <p class="text-xs text-slate-500">Projected annual income based on trailing payouts, with yield and yield-on-cost.</p>
  </div>
  {#if dividendsByHolding.length === 0}
    <p class="px-5 pb-6 text-sm text-slate-500">No dividend or interest payouts found in the last 12 months.</p>
  {:else}
    <!-- Mobile Stacked Cards -->
    <div class="divide-y divide-slate-800/70 px-4 pb-2 md:hidden">
      {#each dividendsByHolding as d}
        <div class="space-y-1 py-2.5 text-xs">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
              <div class="flex min-w-0 items-center gap-1.5">
                {#if d.ticker}
                  <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300">{d.ticker}</span>
                {/if}
                <span class="truncate font-medium text-slate-100">{d.security_name}</span>
              </div>
              <div class="truncate text-[11px] text-slate-500">{d.account_name} · {d.last_paid_date}</div>
            </div>
            <span class="shrink-0 font-semibold whitespace-nowrap text-emerald-400 tabular-nums">{formatMoney(d.trailing_12m_cents)}</span>
          </div>
          <div class="text-[11px] text-slate-400 tabular-nums">
            {d.payment_count} payout{d.payment_count === 1 ? '' : 's'}
            {#if d.trailing_yield_pct > 0} · Yield {d.trailing_yield_pct.toFixed(2)}%{/if}
            {#if d.yield_on_cost_pct > 0} · YoC {d.yield_on_cost_pct.toFixed(2)}%{/if}
          </div>
        </div>
      {/each}
    </div>

    <div class="hidden overflow-x-auto md:block">
      <table class="w-full min-w-[700px] text-left text-xs">
        <thead class="border-y border-slate-800 text-slate-400">
          <tr>
            <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Holding</th>
            <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Payouts</th>
            <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Yield</th>
            <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Yield on Cost</th>
            <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Last Paid</th>
            <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">12M Total</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/70">
          {#each dividendsByHolding as d}
            <tr class="hover:bg-slate-800/25">
              <td class="py-2.5 pr-4 pl-5">
                <div class="max-w-[220px] xl:max-w-[280px]">
                  <div class="flex min-w-0 items-center gap-1.5">
                    {#if d.ticker}
                      <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300">{d.ticker}</span>
                    {/if}
                    <span class="truncate font-medium text-slate-100" title={d.security_name}>{d.security_name}</span>
                  </div>
                  <div class="truncate text-[11px] text-slate-500" title={d.account_name}>{d.account_name}</div>
                </div>
              </td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400 tabular-nums">{d.payment_count}</td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap text-sky-300 tabular-nums">{d.trailing_yield_pct > 0 ? `${d.trailing_yield_pct.toFixed(2)}%` : '—'}</td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap text-emerald-300 tabular-nums">{d.yield_on_cost_pct > 0 ? `${d.yield_on_cost_pct.toFixed(2)}%` : '—'}</td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400">{d.last_paid_date}</td>
              <td class="py-2.5 pr-5 pl-4 text-right font-semibold whitespace-nowrap text-emerald-400 tabular-nums">{formatMoney(d.trailing_12m_cents)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

<!-- Time-Filtered Investment Activity -->
<div class="rounded-2xl border border-slate-800 bg-slate-900/80">
  <div class="space-y-3 px-5 pt-5 pb-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-white">Investment Activity</h3>
      <SegmentedControl
        options={[
          { value: '1M', label: '1M' },
          { value: '3M', label: '3M' },
          { value: '6M', label: '6M' },
          { value: 'YTD', label: 'YTD' },
          { value: '1Y', label: '1Y' },
          { value: 'ALL', label: 'ALL' },
          { value: 'CUSTOM', label: 'Custom' }
        ]}
        value={range}
        onChange={selectRange}
      />
    </div>

    <div class="flex flex-wrap items-end gap-2">
      {#if range === 'CUSTOM'}
        <div>
          <label for="act-start" class="mb-1 block text-[10px] text-slate-400">Start Date</label>
          <input
            id="act-start"
            type="date"
            bind:value={customStart}
            onchange={() => void loadActivity()}
            class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white"
          />
        </div>
        <div>
          <label for="act-end" class="mb-1 block text-[10px] text-slate-400">End Date</label>
          <input
            id="act-end"
            type="date"
            bind:value={customEnd}
            onchange={() => void loadActivity()}
            class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white"
          />
        </div>
      {/if}

      <div>
        <label for="act-subtype" class="mb-1 block text-[10px] text-slate-400">Type</label>
        <select
          id="act-subtype"
          bind:value={subtype}
          onchange={() => void loadActivity()}
          class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200"
        >
          <option value="">All Types</option>
          <option value="buy">Buy</option>
          <option value="sell">Sell</option>
          <option value="dividend">Dividend</option>
          <option value="interest">Interest</option>
          <option value="fee">Fee</option>
          <option value="tax">Tax</option>
          <option value="transfer">Transfer</option>
          <option value="split">Split</option>
          <option value="other">Other</option>
        </select>
      </div>

      {#if invAccounts.length > 0}
        <div class="min-w-0 max-w-full">
          <label for="act-account" class="mb-1 block text-[10px] text-slate-400">Account</label>
          <select
            id="act-account"
            bind:value={accountId}
            onchange={() => void loadActivity()}
            class="max-w-[220px] rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200"
          >
            <option value="">All Accounts</option>
            {#each invAccounts as a}
              <option value={a.id}>{a.name}</option>
            {/each}
          </select>
        </div>
      {/if}
    </div>

    <!-- Period Summary Bar -->
    <div class="grid grid-cols-2 gap-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-xs sm:grid-cols-3 lg:grid-cols-6 tabular-nums">
      <div>
        <div class="text-[10px] text-slate-400">Buys</div>
        <div class="font-semibold text-emerald-400">{formatMoney(summary.buys_cents)}</div>
      </div>
      <div>
        <div class="text-[10px] text-slate-400">Sells</div>
        <div class="font-semibold text-rose-300">{formatMoney(summary.sells_cents)}</div>
      </div>
      <div>
        <div class="text-[10px] text-slate-400">Net Flows</div>
        <div class="font-semibold text-white">{formatMoney(summary.net_flows_cents)}</div>
      </div>
      <div>
        <div class="text-[10px] text-slate-400">Dividends &amp; Interest</div>
        <div class="font-semibold text-sky-300">{formatMoney(summary.dividends_cents + summary.interest_cents)}</div>
      </div>
      <div>
        <div class="text-[10px] text-slate-400">Fees</div>
        <div class="font-semibold text-slate-300">{formatMoney(summary.fees_cents)}</div>
      </div>
      <div>
        <div class="text-[10px] text-slate-400">Count</div>
        <div class="font-semibold text-white">{summary.count}</div>
      </div>
    </div>
  </div>

  {#if error}
    <div class="mx-5 mb-3 rounded-lg border border-rose-500/40 bg-rose-500/10 p-2.5 text-xs text-rose-300">{error}</div>
  {/if}

  {#if loading}
    <div class="px-5 pb-6 text-xs text-slate-500">Loading activity...</div>
  {:else if txns.length === 0}
    <p class="px-5 pb-6 text-sm text-slate-500">No investment activity matches the active filters.</p>
  {:else}
    <div class="divide-y divide-slate-800/70 px-4 pb-2 md:hidden">
      {#each txns as act}
        <div class="flex items-start justify-between gap-3 py-2.5">
          <div class="min-w-0 flex-1 space-y-0.5">
            <div class="flex min-w-0 flex-wrap items-center gap-1.5">
              <span class="shrink-0 rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase {subtypeBadgeClass(act.subtype)}">
                {act.subtype}
              </span>
              {#if act.ticker}
                <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300">
                  {act.ticker}
                </span>
              {/if}
              {#if canOpenHolding(act)}
                <button
                  type="button"
                  onclick={() => openActivityHolding(act)}
                  class="min-w-0 truncate text-left text-sm font-medium text-slate-100 hover:text-emerald-300"
                  title={act.security_name || act.description}
                >
                  {act.security_name || act.description}
                </button>
              {:else}
                <span class="min-w-0 truncate text-sm font-medium text-slate-100" title={act.security_name || act.description}>
                  {act.security_name || act.description}
                </span>
              {/if}
            </div>
            {#if formatTradeMeta(act)}
              <div class="text-xs font-medium text-slate-300 tabular-nums">{formatTradeMeta(act)}</div>
            {/if}
            <div class="truncate text-xs text-slate-500">
              {act.date} · {act.account_name}{#if hasDifferentDescription(act)} · {act.description}{/if}
            </div>
          </div>
          <div class="shrink-0 text-sm font-semibold whitespace-nowrap tabular-nums {amountClass(act.subtype)}">
            {formatMoney(act.amount_cents)}
          </div>
        </div>
      {/each}
    </div>

    <div class="hidden overflow-x-auto md:block">
      <table class="w-full min-w-[820px] text-left text-sm">
        <thead class="border-y border-slate-800 text-xs text-slate-400">
          <tr>
            <th class="py-2.5 pr-3 pl-5 font-medium whitespace-nowrap">Date</th>
            <th class="px-3 py-2.5 font-medium whitespace-nowrap">Type</th>
            <th class="px-3 py-2.5 font-medium whitespace-nowrap">Security &amp; Details</th>
            <th class="px-3 py-2.5 text-right font-medium whitespace-nowrap">Shares / Price</th>
            <th class="px-3 py-2.5 font-medium whitespace-nowrap">Account</th>
            <th class="py-2.5 pr-5 pl-3 text-right font-medium whitespace-nowrap">Amount</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/70">
          {#each txns as act}
            <tr class="hover:bg-slate-800/25">
              <td class="py-2.5 pr-3 pl-5 text-xs whitespace-nowrap text-slate-400 tabular-nums">{act.date}</td>
              <td class="px-3 py-2.5 whitespace-nowrap">
                <span class="rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase {subtypeBadgeClass(act.subtype)}">
                  {act.subtype}
                </span>
              </td>
              <td class="px-3 py-2.5">
                <div class="max-w-[300px] xl:max-w-[360px]">
                  <div class="flex min-w-0 items-center gap-1.5">
                    {#if act.ticker}
                      <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300">
                        {act.ticker}
                      </span>
                    {/if}
                    {#if canOpenHolding(act)}
                      <button
                        type="button"
                        onclick={() => openActivityHolding(act)}
                        class="min-w-0 truncate text-left font-medium text-slate-100 hover:text-emerald-300"
                        title={act.security_name || act.description}
                      >
                        {act.security_name || act.description}
                      </button>
                    {:else}
                      <span class="min-w-0 truncate font-medium text-slate-100" title={act.security_name || act.description}>
                        {act.security_name || act.description}
                      </span>
                    {/if}
                  </div>
                  {#if hasDifferentDescription(act)}
                    <div class="truncate text-xs text-slate-500" title={act.description}>{act.description}</div>
                  {/if}
                </div>
              </td>
              <td class="px-3 py-2.5 text-right text-xs whitespace-nowrap text-slate-300 tabular-nums">
                {#if act.quantity_micros !== 0 || act.price_micros > 0 || act.fees_cents > 0}
                  {#if act.quantity_micros !== 0}
                    <div>{formatShares(Math.abs(act.quantity_micros))} sh</div>
                  {/if}
                  {#if act.price_micros > 0}
                    <div class="text-[11px] text-slate-400">@ {formatPrice(act.price_micros)}</div>
                  {/if}
                  {#if act.fees_cents > 0}
                    <div class="text-[11px] text-amber-300/90">Fee {formatMoney(act.fees_cents)}</div>
                  {/if}
                {:else}
                  <span class="text-slate-600">—</span>
                {/if}
              </td>
              <td class="px-3 py-2.5">
                <div class="max-w-[180px] truncate text-xs text-slate-400" title={act.account_name}>{act.account_name}</div>
              </td>
              <td class="py-2.5 pr-5 pl-3 text-right font-semibold whitespace-nowrap tabular-nums {amountClass(act.subtype)}">
                {formatMoney(act.amount_cents)}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>
