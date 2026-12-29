<script lang="ts">
  import { onMount } from 'svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import { api } from '../lib/api';
  import { chartTheme, chartTooltip, formatAxisDate, scrollableLegend } from '../lib/charts';
  import { formatCompactDollars, formatMoney } from '../lib/format';
  import type { CashFlowReport } from '../lib/types';

  let {
    onFilterCategory,
    onFilterMerchant
  }: {
    onFilterCategory?: (categoryID: string, startDate: string, endDate: string) => void;
    onFilterMerchant?: (merchant: string, startDate: string, endDate: string) => void;
  } = $props();

  let months = $state(6);
  let customMode = $state(false);
  let customStart = $state(new Date(Date.now() - 30 * 86_400_000).toISOString().slice(0, 10));
  let customEnd = $state(new Date().toISOString().slice(0, 10));
  let data = $state<CashFlowReport | null>(null);
  let loading = $state(true);
  let error = $state('');

  let cashFlowOption = $derived.by((): EChartsCoreOption => {
    const pts = data?.monthly_series ?? [];
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      legend: scrollableLegend(ct),
      grid: { top: 20, right: 12, bottom: 56, left: 52 },
      xAxis: {
        type: 'category',
        data: pts.map((p) => p.month),
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: {
          color: ct.axisLabel,
          fontSize: 10,
          formatter: (v: number) => formatCompactDollars(v)
        }
      },
      series: [
        {
          name: 'Income',
          type: 'bar',
          barMaxWidth: 28,
          itemStyle: { color: '#10b981', borderRadius: [4, 4, 0, 0] },
          data: pts.map((p) => p.income_cents / 100)
        },
        {
          name: 'Expenses',
          type: 'bar',
          barMaxWidth: 28,
          itemStyle: { color: '#fb7185', borderRadius: [4, 4, 0, 0] },
          data: pts.map((p) => p.expense_cents / 100)
        },
        {
          name: 'Net Savings',
          type: 'line',
          smooth: true,
          lineStyle: { width: 2.5, color: '#38bdf8' },
          itemStyle: { color: '#38bdf8' },
          data: pts.map((p) => p.net_cents / 100)
        }
      ]
    };
  });

  let categoryDonutOption = $derived.by((): EChartsCoreOption => {
    const cats = (data?.spending_by_category ?? []).slice(0, 8);
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'item', {
        formatter: (p: { name: string; value: number; percent: number }) =>
          `${p.name}: ${formatMoney(Math.round(p.value * 100))} (${p.percent}%)`
      }),
      legend: scrollableLegend(ct),
      series: [
        {
          type: 'pie',
          radius: ['46%', '70%'],
          center: ['50%', '41%'],
          avoidLabelOverlap: true,
          label: { show: false },
          data: cats.map((c) => ({
            name: c.category_name,
            value: c.amount_cents / 100,
            itemStyle: { color: c.category_color || '#64748b' }
          }))
        }
      ]
    };
  });

  async function load() {
    loading = true;
    error = '';
    try {
      data = customMode
        ? await api.cashFlowReport({ start_date: customStart, end_date: customEnd })
        : await api.cashFlowReport(months);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load cash flow report';
    } finally {
      loading = false;
    }
  }

  function selectMonths(m: number) {
    customMode = false;
    months = m;
    void load();
  }

  function toggleCustom() {
    customMode = true;
    if (data?.period_start && data?.period_end) {
      customStart = data.period_start;
      customEnd = data.period_end;
    }
  }

  function applyCustomRange() {
    if (!customStart || !customEnd) return;
    customMode = true;
    void load();
  }

  onMount(load);
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold tracking-tight text-white">Reports</h2>
      <p class="text-sm text-slate-400">Cash flow, savings rate, category breakdown &amp; top merchants</p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5">
        {#each [1, 3, 6, 12] as m}
          <button
            onclick={() => selectMonths(m)}
            class="rounded-md px-3 py-1 text-xs font-medium transition {!customMode && months === m
              ? 'bg-emerald-500 text-slate-950'
              : 'text-slate-400 hover:text-white'}"
          >
            {m}M
          </button>
        {/each}
        <button
          onclick={toggleCustom}
          class="rounded-md px-3 py-1 text-xs font-medium transition {customMode
            ? 'bg-emerald-500 text-slate-950'
            : 'text-slate-400 hover:text-white'}"
        >
          Custom
        </button>
      </div>
      {#if customMode}
        <div class="flex flex-wrap items-center gap-1.5">
          <input
            type="date"
            bind:value={customStart}
            aria-label="Report start date"
            class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white"
          />
          <span class="text-xs text-slate-500">→</span>
          <input
            type="date"
            bind:value={customEnd}
            aria-label="Report end date"
            class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white"
          />
          <button
            onclick={applyCustomRange}
            disabled={loading}
            class="rounded-lg bg-emerald-500 px-3 py-1 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
          >
            Apply
          </button>
        </div>
      {/if}
    </div>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}

  {#if loading && !data}
    <div class="h-64 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if data}
    <!-- KPI Cards -->
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Total Income</div>
        <div class="mt-1 truncate text-xl font-semibold text-emerald-400 tabular-nums">{formatMoney(data.total_income_cents)}</div>
        <div class="truncate text-[11px] text-slate-500">{data.period_start} → {data.period_end}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Total Expenses</div>
        <div class="mt-1 truncate text-xl font-semibold text-rose-400 tabular-nums">{formatMoney(data.total_expense_cents)}</div>
        <div class="truncate text-[11px] text-slate-500">Avg {formatMoney(Math.round(data.total_expense_cents / data.months))}/mo</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Net Savings</div>
        <div class="mt-1 truncate text-xl font-semibold tabular-nums {data.total_net_cents >= 0 ? 'text-sky-300' : 'text-rose-400'}">
          {data.total_net_cents >= 0 ? '+' : ''}{formatMoney(data.total_net_cents)}
        </div>
        <div class="truncate text-[11px] text-slate-500">Avg {formatMoney(Math.round(data.total_net_cents / data.months))}/mo</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Avg Savings Rate</div>
        <div class="mt-1 truncate text-xl font-semibold tabular-nums {data.avg_savings_rate_pct >= 0 ? 'text-emerald-300' : 'text-rose-400'}">
          {data.avg_savings_rate_pct}%
        </div>
        <div class="truncate text-[11px] text-slate-500">Excludes transfers &amp; investments</div>
      </div>
    </div>

    <!-- Monthly Income vs Expenses Chart -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <h3 class="mb-3 text-sm font-semibold text-white">Monthly Income vs. Expenses ({data.months}M)</h3>
      <EChart option={cashFlowOption} height="300px" />
    </div>

    <!-- Spending by Category & Top Merchants -->
    <div class="grid gap-6 lg:grid-cols-2 transition-opacity {loading ? 'opacity-60' : ''}">
      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80">
        <div class="flex flex-wrap items-baseline justify-between gap-2 px-5 pt-5 pb-3">
          <h3 class="text-sm font-semibold text-white">Spending by Category</h3>
          <span class="text-[11px] text-slate-500 tabular-nums">{data.period_start} → {data.period_end}</span>
        </div>
        {#if data.spending_by_category.length === 0}
          <p class="px-5 pb-6 text-sm text-slate-500">No posted expenses in this period yet.</p>
        {:else}
          <div class="px-5">
            <EChart option={categoryDonutOption} height="250px" />
          </div>
          <div class="mt-2 overflow-x-auto border-t border-slate-800">
            <table class="w-full text-left text-sm">
              <thead class="border-b border-slate-800 text-xs text-slate-400">
                <tr>
                  <th class="px-3 py-2.5 pl-5 font-medium whitespace-nowrap">Category</th>
                  <th class="px-3 py-2.5 text-right font-medium whitespace-nowrap">Avg / Mo</th>
                  <th class="px-3 py-2.5 text-right font-medium whitespace-nowrap">Total</th>
                  <th class="px-3 py-2.5 pr-5 text-right font-medium whitespace-nowrap">Share</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/70">
                {#each data.spending_by_category as cat}
                  <tr class="hover:bg-slate-800/25">
                    <td class="px-3 py-2.5 pl-5">
                      <button
                        onclick={() => onFilterCategory?.(cat.category_id, data!.period_start, data!.period_end)}
                        class="flex items-center gap-2 text-left text-slate-100 hover:text-emerald-300 hover:underline"
                      >
                        <span class="h-2.5 w-2.5 shrink-0 rounded-full" style="background-color: {cat.category_color}"></span>
                        <span class="truncate">{cat.category_name}</span>
                      </button>
                    </td>
                    <td class="px-3 py-2.5 text-right text-xs whitespace-nowrap text-slate-400 tabular-nums">
                      {formatMoney(cat.avg_monthly_cents)}
                    </td>
                    <td class="px-3 py-2.5 text-right font-medium whitespace-nowrap text-white tabular-nums">
                      {formatMoney(cat.amount_cents)}
                    </td>
                    <td class="px-3 py-2.5 pr-5 text-right text-xs whitespace-nowrap text-slate-400 tabular-nums">
                      {cat.pct}%
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80">
        <div class="flex flex-wrap items-baseline justify-between gap-2 px-5 pt-5 pb-3">
          <h3 class="text-sm font-semibold text-white">Top Merchants</h3>
          <span class="text-[11px] text-slate-500 tabular-nums">{data.period_start} → {data.period_end}</span>
        </div>
        {#if data.top_merchants.length === 0}
          <p class="px-5 pb-6 text-sm text-slate-500">No merchant spending data yet.</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full text-left text-sm">
              <thead class="border-y border-slate-800 text-xs text-slate-400">
                <tr>
                  <th class="px-3 py-2.5 pl-5 font-medium whitespace-nowrap">Merchant</th>
                  <th class="px-3 py-2.5 text-right font-medium whitespace-nowrap">Txns</th>
                  <th class="px-3 py-2.5 pr-5 text-right font-medium whitespace-nowrap">Total</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/70">
                {#each data.top_merchants as m}
                  <tr class="hover:bg-slate-800/25">
                    <td class="max-w-[220px] truncate px-3 py-2.5 pl-5 font-medium text-slate-100" title={m.merchant}>
                      {#if onFilterMerchant}
                        <button
                          type="button"
                          onclick={() => onFilterMerchant?.(m.merchant, data!.period_start, data!.period_end)}
                          class="max-w-full truncate text-left hover:text-emerald-300 hover:underline"
                        >
                          {m.merchant}
                        </button>
                      {:else}
                        {m.merchant}
                      {/if}
                    </td>
                    <td class="px-3 py-2.5 text-right text-xs whitespace-nowrap text-slate-400 tabular-nums">{m.count}</td>
                    <td class="px-3 py-2.5 pr-5 text-right font-medium whitespace-nowrap text-white tabular-nums">{formatMoney(m.amount_cents)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>
