<script lang="ts">
  import { onMount } from 'svelte';
  import { Download } from 'lucide-svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import { api, buildReportsQuery, getCachedApi } from '../lib/api';
  import { chartTheme, chartTooltip, formatAxisDate, scrollableLegend } from '../lib/charts';
  import { formatCompactDollars, formatMoney, safeHexColor, sanitizeCSVCell } from '../lib/format';
  import type { CashFlowReport, ReportsAnalytics } from '../lib/types';

  let {
    onFilterCategory,
    onFilterMerchant,
    onFilterTag,
    onOpenRetirementPlanner
  }: {
    onFilterCategory?: (categoryID: string, startDate: string, endDate: string, categoryName?: string) => void;
    onFilterMerchant?: (merchant: string, startDate: string, endDate: string) => void;
    onFilterTag?: (tagID: string, startDate: string, endDate: string, tagName?: string) => void;
    onOpenRetirementPlanner?: () => void;
  } = $props();

  let subTab = $state<'overview' | 'sankey' | 'budget' | 'health'>('overview');
  let months = $state(6);
  let customMode = $state(false);
  let customStart = $state(new Date(Date.now() - 30 * 86_400_000).toISOString().slice(0, 10));
  let customEnd = $state(new Date().toISOString().slice(0, 10));
  let data = $state<CashFlowReport | null>(null);
  let analytics = $state<ReportsAnalytics | null>(null);
  let loading = $state(true);
  let error = $state('');

  let selectedTrendCat = $state('all');
  let fireReturnPct = $state('5');
  let fireWithdrawPct = $state('4');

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

  let sankeyOption = $derived.by((): EChartsCoreOption => {
    const sk = analytics?.sankey;
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'item', {
        formatter: (p: { dataType?: string; name?: string; data?: { source?: string; target?: string; value?: number } }) => {
          if (p.dataType === 'edge' && p.data) {
            return `${p.data.source} → ${p.data.target}: ${formatMoney(Math.round((p.data.value ?? 0) * 100))}`;
          }
          return `${p.name ?? ''}: ${formatMoney(Math.round((p.data?.value ?? 0) * 100))}`;
        }
      }),
      series: [
        {
          type: 'sankey',
          left: 10,
          right: 120,
          top: 12,
          bottom: 12,
          nodeGap: 14,
          emphasis: { focus: 'adjacency' },
          lineStyle: { color: 'source', curveness: 0.48, opacity: 0.4 },
          label: { color: ct.tooltipText, fontSize: 11, width: 108, overflow: 'truncate' },
          data: (sk?.nodes ?? []).map((n) => ({
            name: n.name,
            itemStyle: { color: n.color || '#64748b', borderColor: 'transparent' }
          })),
          links: (sk?.links ?? []).map((l) => ({
            source: l.source,
            target: l.target,
            value: l.value_cents / 100
          }))
        }
      ]
    };
  });

  let categoryTrendOption = $derived.by((): EChartsCoreOption => {
    const ct = chartTheme();
    const list = analytics?.category_trends ?? [];
    const active =
      selectedTrendCat === 'all' ? list : list.filter((c) => c.category_id === selectedTrendCat);
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      legend: scrollableLegend(ct),
      grid: { top: 20, right: 12, bottom: 56, left: 52 },
      xAxis: {
        type: 'category',
        data: analytics?.month_order ?? [],
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, formatter: (v: number) => formatCompactDollars(v) }
      },
      series: active.map((c) => ({
        name: c.category_name,
        type: selectedTrendCat === 'all' ? 'bar' : 'line',
        stack: selectedTrendCat === 'all' ? 'total' : undefined,
        smooth: true,
        itemStyle: { color: c.category_color || '#64748b' },
        areaStyle: selectedTrendCat !== 'all' ? { opacity: 0.18 } : undefined,
        data: c.values_cents.map((v) => v / 100)
      }))
    };
  });

  let heatmapOption = $derived.by((): EChartsCoreOption => {
    const ct = chartTheme();
    const pts = analytics?.daily_spending ?? [];
    const maxVal = pts.reduce((m, p) => Math.max(m, p.amount_cents / 100), 100);
    const start = analytics?.period_start ?? '';
    const end = analytics?.period_end ?? '';
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'item', {
        formatter: (p: { value?: [string, number] }) =>
          p.value ? `${p.value[0]}: ${formatMoney(Math.round(p.value[1] * 100))}` : ''
      }),
      visualMap: {
        min: 0,
        max: Math.ceil(maxVal),
        show: false,
        inRange: {
          color: ['#1e293b', '#065f46', '#10b981', '#fbbf24', '#fb7185']
        }
      },
      calendar: {
        top: 24,
        left: 28,
        right: 12,
        bottom: 8,
        cellSize: ['auto', 16],
        range: start && end ? [start, end] : undefined,
        splitLine: { lineStyle: { color: ct.splitLine } },
        itemStyle: { color: 'transparent', borderColor: ct.splitLine, borderWidth: 1 },
        yearLabel: { show: false },
        monthLabel: { color: ct.axisLabel, fontSize: 10 },
        dayLabel: { color: ct.axisLabel, fontSize: 9, nameMap: ['S', 'M', 'T', 'W', 'T', 'F', 'S'] }
      },
      series: [
        {
          type: 'heatmap',
          coordinateSystem: 'calendar',
          data: pts.map((p) => [p.date, p.amount_cents / 100])
        }
      ]
    };
  });

  let weekdayOption = $derived.by((): EChartsCoreOption => {
    const ct = chartTheme();
    const rows = analytics?.weekday_averages ?? [];
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      grid: { top: 18, right: 12, bottom: 28, left: 52 },
      xAxis: {
        type: 'category',
        data: rows.map((r) => r.label),
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 11 }
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, formatter: (v: number) => formatCompactDollars(v) }
      },
      series: [
        {
          name: 'Avg Spend / Active Day',
          type: 'bar',
          barMaxWidth: 32,
          itemStyle: { color: '#38bdf8', borderRadius: [4, 4, 0, 0] },
          data: rows.map((r) => r.avg_cents / 100)
        }
      ]
    };
  });

  let customFireCalc = $derived.by(() => {
    const h = analytics?.financial_health;
    if (!h || h.avg_monthly_expense_cents <= 0) return null;
    const wr = Math.max(1, Math.min(10, Number(fireWithdrawPct) || 4)) / 100;
    const ret = Math.max(0, Math.min(15, Number(fireReturnPct) || 5)) / 100;
    const target = Math.round((h.avg_monthly_expense_cents * 12) / wr);
    const pct = target > 0 ? Math.round((h.investable_assets_cents / target) * 1000) / 10 : 0;
    let years: number | null = null;
    if (h.investable_assets_cents >= target) {
      years = 0;
    } else if (h.avg_monthly_savings_cents > 0) {
      let bal = h.investable_assets_cents;
      const contrib = h.avg_monthly_savings_cents * 12;
      for (let y = 1; y <= 60; y++) {
        bal = bal * (1 + ret) + contrib;
        if (bal >= target) {
          years = y;
          break;
        }
      }
    }
    return { target, pct, years };
  });

  function formatDeltaPill(pct: number): string {
    return `${pct >= 0 ? '+' : ''}${pct.toFixed(1)}% vs prior`;
  }

  function exportTagRollupCSV() {
    const rows = analytics?.tag_rollup ?? [];
    if (rows.length === 0) return;
    const lines = [
      'Tag,Transactions,Income USD,Expenses USD,Net USD',
      ...rows.map((r) =>
        `"${sanitizeCSVCell(r.tag_name).replace(/"/g, '""')}",${r.tx_count},${(r.income_cents / 100).toFixed(2)},${(r.expense_cents / 100).toFixed(2)},${(r.net_cents / 100).toFixed(2)}`
      )
    ];
    const blob = new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `money-tag-rollup-${analytics?.period_start ?? 'start'}-to-${analytics?.period_end ?? 'end'}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  async function load() {
    const opts = customMode ? { start_date: customStart, end_date: customEnd } : months;
    const cached = getCachedApi<ReportsAnalytics>(`/reports/analytics?${buildReportsQuery(opts)}`);
    if (cached) {
      analytics = cached;
      if (cached.cash_flow) data = cached.cash_flow;
      loading = false;
    } else {
      loading = true;
    }
    error = '';
    try {
      const anRes = await api.reportsAnalytics(opts);
      analytics = anRes;
      data = anRes.cash_flow ?? (await api.cashFlowReport(opts));
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load reports';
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
      <h2 class="text-2xl font-semibold tracking-tight text-white">Reports &amp; Analytics</h2>
      <p class="text-sm text-slate-400">Cash flow, Sankey flows, category trends, budget forecasts, health ratios &amp; tax tags</p>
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
        <div class="flex flex-wrap items-center gap-2">
          <div class="flex min-w-0 items-center gap-1.5">
            <label for="rep-start" class="shrink-0 text-[11px] font-medium text-slate-400">From</label>
            <input
              id="rep-start"
              type="date"
              bind:value={customStart}
              class="min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white"
            />
          </div>
          <div class="flex min-w-0 items-center gap-1.5">
            <label for="rep-end" class="shrink-0 text-[11px] font-medium text-slate-400">To</label>
            <input
              id="rep-end"
              type="date"
              bind:value={customEnd}
              class="min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white"
            />
          </div>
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

  <!-- Instant Sub-tabs -->
  <div class="flex flex-wrap gap-1.5 rounded-xl border border-slate-800 bg-slate-900/70 p-1">
    {#each [
      { id: 'overview', label: 'Overview' },
      { id: 'sankey', label: 'Sankey & Trends' },
      { id: 'budget', label: 'Budget & Fixed' },
      { id: 'health', label: 'Health & Tags' }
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

  {#if loading && !data}
    <div class="h-64 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if data}
    {#if subTab === 'overview'}
      <!-- KPI Cards with Period-over-Period Deltas -->
      <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
          <div class="text-xs text-slate-400">Total Income</div>
          <div class="mt-1 truncate text-xl font-semibold text-emerald-400 tabular-nums">{formatMoney(data.total_income_cents)}</div>
          <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px]">
            {#if analytics && analytics.period_comparison.previous_income_cents > 0}
              <span class="rounded px-1.5 py-0.5 text-[10px] font-semibold tabular-nums {analytics.period_comparison.income_delta_pct >= 0 ? 'bg-emerald-500/15 text-emerald-300' : 'bg-rose-500/15 text-rose-300'}">
                {formatDeltaPill(analytics.period_comparison.income_delta_pct)}
              </span>
            {:else}
              <span class="truncate text-slate-500">{data.period_start} → {data.period_end}</span>
            {/if}
          </div>
        </div>
        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
          <div class="text-xs text-slate-400">Total Expenses</div>
          <div class="mt-1 truncate text-xl font-semibold text-rose-400 tabular-nums">{formatMoney(data.total_expense_cents)}</div>
          <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px]">
            {#if analytics && analytics.period_comparison.previous_expense_cents > 0}
              <span class="rounded px-1.5 py-0.5 text-[10px] font-semibold tabular-nums {analytics.period_comparison.expense_delta_pct <= 0 ? 'bg-emerald-500/15 text-emerald-300' : 'bg-rose-500/15 text-rose-300'}">
                {formatDeltaPill(analytics.period_comparison.expense_delta_pct)}
              </span>
            {:else}
              <span class="truncate text-slate-500">Avg {formatMoney(Math.round(data.total_expense_cents / data.months))}/mo</span>
            {/if}
          </div>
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
      <div class="grid gap-6 transition-opacity xl:grid-cols-2 {loading ? 'opacity-60' : ''}">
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
              <table class="w-full min-w-[440px] text-left text-sm">
                <thead class="border-b border-slate-800 text-xs text-slate-400">
                  <tr>
                    <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Category</th>
                    <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Avg / Mo</th>
                    <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Total</th>
                    <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">Share</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-800/70">
                  {#each data.spending_by_category as cat}
                    <tr class="hover:bg-slate-800/25">
                      <td class="py-2.5 pr-4 pl-5">
                        <button
                          onclick={() => onFilterCategory?.(cat.category_id, data!.period_start, data!.period_end, cat.category_name)}
                          class="flex max-w-[200px] items-center gap-2 text-left text-slate-100 hover:text-emerald-300 hover:underline"
                        >
                          <span class="h-2.5 w-2.5 shrink-0 rounded-full" style:background-color={safeHexColor(cat.category_color)}></span>
                          <span class="truncate">{cat.category_name}</span>
                        </button>
                      </td>
                      <td class="px-4 py-2.5 text-right text-xs whitespace-nowrap text-slate-400 tabular-nums">{formatMoney(cat.avg_monthly_cents)}</td>
                      <td class="px-4 py-2.5 text-right font-medium whitespace-nowrap text-white tabular-nums">{formatMoney(cat.amount_cents)}</td>
                      <td class="py-2.5 pr-5 pl-4 text-right text-xs whitespace-nowrap text-slate-400 tabular-nums">{cat.pct}%</td>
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
              <table class="w-full min-w-[400px] text-left text-sm">
                <thead class="border-y border-slate-800 text-xs text-slate-400">
                  <tr>
                    <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Merchant</th>
                    <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Txns</th>
                    <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">Total</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-800/70">
                  {#each data.top_merchants as m}
                    <tr class="hover:bg-slate-800/25">
                      <td class="py-2.5 pr-4 pl-5 font-medium text-slate-100">
                        <div class="max-w-[220px] truncate" title={m.merchant}>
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
                        </div>
                      </td>
                      <td class="px-4 py-2.5 text-right text-xs whitespace-nowrap text-slate-400 tabular-nums">{m.count}</td>
                      <td class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap text-white tabular-nums">{formatMoney(m.amount_cents)}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      </div>
    {:else if subTab === 'sankey' && analytics}
      <!-- Sankey Cash Flow -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div class="mb-3 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h3 class="text-sm font-semibold text-white">Sankey Cash Flow</h3>
            <p class="text-xs text-slate-500">How income flowed into spending groups, categories, and net savings.</p>
          </div>
          <span class="text-[11px] text-slate-500 tabular-nums">{analytics.period_start} → {analytics.period_end}</span>
        </div>
        {#if analytics.sankey.links.length === 0}
          <p class="py-12 text-center text-sm text-slate-500">No cash flow data in this range.</p>
        {:else}
          <div class="overflow-x-auto">
            <div class="min-w-[520px]">
              <EChart option={sankeyOption} height="380px" />
            </div>
          </div>
        {/if}
      </div>

      <!-- Category Spending Trends -->
      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-semibold text-white">Category Spending Trends</h3>
          <select
            bind:value={selectedTrendCat}
            aria-label="Filter category trend"
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200 sm:w-auto sm:max-w-xs"
          >
            <option value="all">All Top Categories (Stacked)</option>
            {#each analytics.category_trends as ct}
              <option value={ct.category_id}>{ct.category_name}</option>
            {/each}
          </select>
        </div>
        {#if analytics.category_trends.length === 0}
          <p class="py-12 text-center text-sm text-slate-500">No category spending trends yet.</p>
        {:else}
          <EChart option={categoryTrendOption} height="300px" />
        {/if}
      </div>

      <!-- Period-over-Period Biggest Category Movers -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80">
        <div class="flex flex-wrap items-baseline justify-between gap-2 px-5 pt-5 pb-3">
          <h3 class="text-sm font-semibold text-white">Biggest Category Movers</h3>
          <span class="text-[11px] text-slate-500 tabular-nums">
            vs. prior period ({analytics.period_comparison.previous_start} → {analytics.period_comparison.previous_end})
          </span>
        </div>
        {#if analytics.period_comparison.category_movers.length === 0}
          <p class="px-5 pb-6 text-xs text-slate-500">No category movement data available.</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full min-w-[540px] text-left text-xs">
              <thead class="border-y border-slate-800 text-slate-400">
                <tr>
                  <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Category</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Prior</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Current</th>
                  <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">Change</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/70">
                {#each analytics.period_comparison.category_movers as mv}
                  <tr class="hover:bg-slate-800/25">
                    <td class="py-2.5 pr-4 pl-5">
                      <div class="flex max-w-[200px] items-center gap-2 font-medium text-slate-100">
                        <span class="h-2.5 w-2.5 shrink-0 rounded-full" style:background-color={safeHexColor(mv.category_color)}></span>
                        <span class="truncate">{mv.category_name}</span>
                      </div>
                    </td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400 tabular-nums">{formatMoney(mv.previous_cents)}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-200 tabular-nums">{formatMoney(mv.current_cents)}</td>
                    <td class="py-2.5 pr-5 pl-4 text-right font-semibold whitespace-nowrap tabular-nums {mv.delta_cents <= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                      {mv.delta_cents >= 0 ? '+' : ''}{formatMoney(mv.delta_cents)}
                      <span class="ml-1 text-[10px]">({mv.delta_pct >= 0 ? '+' : ''}{mv.delta_pct}%)</span>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {:else if subTab === 'budget' && analytics}
      <!-- Budget Variance & Month-End Forecast -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80">
        <div class="flex flex-wrap items-center justify-between gap-2 px-5 pt-5 pb-3">
          <div>
            <h3 class="text-sm font-semibold text-white">Budget Variance &amp; Month-End Forecast ({analytics.budget_forecast.month})</h3>
            <p class="text-xs text-slate-500">Day {analytics.budget_forecast.days_elapsed} of {analytics.budget_forecast.days_in_month} · Combines current pace with scheduled recurring bills.</p>
          </div>
          <div class="text-xs font-semibold tabular-nums {analytics.budget_forecast.total_variance_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
            Projected {analytics.budget_forecast.total_variance_cents >= 0 ? 'under' : 'over'} by {formatMoney(Math.abs(analytics.budget_forecast.total_variance_cents))}
          </div>
        </div>
        {#if analytics.budget_forecast.categories.length === 0}
          <p class="px-5 pb-6 text-xs text-slate-500">Set monthly budgets to unlock variance forecasting.</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full min-w-[680px] text-left text-xs">
              <thead class="border-y border-slate-800 text-slate-400">
                <tr>
                  <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Category</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Budgeted</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Spent</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Upcoming Bills</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Projected</th>
                  <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">Status</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/70">
                {#each analytics.budget_forecast.categories as row}
                  <tr class="hover:bg-slate-800/25">
                    <td class="py-2.5 pr-4 pl-5">
                      <div class="flex max-w-[190px] items-center gap-2 font-medium text-slate-100">
                        <span class="h-2.5 w-2.5 shrink-0 rounded-full" style:background-color={safeHexColor(row.category_color)}></span>
                        <span class="truncate">{row.category_name}</span>
                      </div>
                    </td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-300 tabular-nums">{formatMoney(row.budgeted_cents)}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-200 tabular-nums">{formatMoney(row.spent_cents)}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-sky-300 tabular-nums">{row.upcoming_recurring_cents > 0 ? formatMoney(row.upcoming_recurring_cents) : '—'}</td>
                    <td class="px-4 py-2.5 text-right font-semibold whitespace-nowrap text-white tabular-nums">{formatMoney(row.projected_cents)}</td>
                    <td class="py-2.5 pr-5 pl-4 text-right whitespace-nowrap">
                      <span class="rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase {row.status === 'over' ? 'bg-rose-500/15 text-rose-300' : row.status === 'at_risk' ? 'bg-amber-500/15 text-amber-300' : 'bg-emerald-500/15 text-emerald-300'}">
                        {row.status === 'over' ? 'Over' : row.status === 'at_risk' ? 'At Risk' : 'On Track'}
                      </span>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>

      <!-- Fixed vs. Discretionary Split -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <h3 class="mb-1 text-sm font-semibold text-white">Fixed vs. Discretionary Spending</h3>
        <p class="mb-3 text-xs text-slate-500">Recurring obligations &amp; essential bills compared to flexible spending in this period.</p>
        <div class="h-3 w-full overflow-hidden rounded-full bg-sky-500/40">
          <div class="h-full bg-indigo-500 transition-all" style="width: {analytics.spending_mix.fixed_pct}%"></div>
        </div>
        <div class="mt-3 grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
          <div class="rounded-xl bg-slate-950/60 p-3">
            <div class="text-slate-400">Fixed ({analytics.spending_mix.fixed_pct}%)</div>
            <div class="mt-0.5 text-sm font-semibold text-indigo-300 tabular-nums">{formatMoney(analytics.spending_mix.fixed_cents)}</div>
          </div>
          <div class="rounded-xl bg-slate-950/60 p-3">
            <div class="text-slate-400">Discretionary ({analytics.spending_mix.discretionary_pct}%)</div>
            <div class="mt-0.5 text-sm font-semibold text-sky-300 tabular-nums">{formatMoney(analytics.spending_mix.discretionary_cents)}</div>
          </div>
          <div class="rounded-xl bg-slate-950/60 p-3">
            <div class="text-slate-400">Monthly Recurring</div>
            <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">{formatMoney(analytics.spending_mix.monthly_recurring_cents)}</div>
          </div>
          <div class="rounded-xl bg-slate-950/60 p-3">
            <div class="text-slate-400">Annualized Recurring</div>
            <div class="mt-0.5 text-sm font-semibold text-rose-300 tabular-nums">{formatMoney(analytics.spending_mix.annualized_recurring_cents)}</div>
          </div>
        </div>
      </div>

      <!-- Subscription Audit -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80">
        <div class="px-5 pt-5 pb-3">
          <h3 class="text-sm font-semibold text-white">Recurring Bills &amp; Subscription Audit</h3>
        </div>
        {#if analytics.spending_mix.subscriptions.length === 0}
          <p class="px-5 pb-6 text-xs text-slate-500">No active recurring expense rules yet.</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full min-w-[640px] text-left text-xs">
              <thead class="border-y border-slate-800 text-slate-400">
                <tr>
                  <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Name</th>
                  <th class="px-4 py-2.5 font-medium whitespace-nowrap">Cadence</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Next Due</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Monthly Eq.</th>
                  <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">Annualized</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/70">
                {#each analytics.spending_mix.subscriptions as sub}
                  <tr class="hover:bg-slate-800/25">
                    <td class="py-2.5 pr-4 pl-5">
                      <div class="max-w-[220px]">
                        <div class="truncate font-medium text-slate-100" title={sub.name}>{sub.name}</div>
                        <div class="truncate text-[11px] text-slate-500" title={sub.account_name}>{sub.account_name}</div>
                      </div>
                    </td>
                    <td class="px-4 py-2.5 whitespace-nowrap capitalize text-slate-400">{sub.frequency}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400">{sub.next_due_date}</td>
                    <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-200 tabular-nums">{formatMoney(sub.monthly_equiv_cents)}</td>
                    <td class="py-2.5 pr-5 pl-4 text-right font-semibold whitespace-nowrap text-rose-300 tabular-nums">{formatMoney(sub.annualized_cents)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {:else if subTab === 'health' && analytics}
      <!-- Financial Health & FIRE -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="text-sm font-semibold text-white">Financial Health, Runway &amp; FIRE</h3>
            <p class="text-xs text-slate-500">Liquid cash runway, balance-sheet ratios, and long-term independence estimate.</p>
          </div>
          <div class="flex flex-wrap items-center gap-2 text-xs">
            <label class="flex items-center gap-1 text-slate-400">
              Return %
              <input type="number" step="0.5" min="0" max="15" bind:value={fireReturnPct} class="w-14 rounded border border-slate-700 bg-slate-950 px-1.5 py-0.5 text-white tabular-nums" />
            </label>
            <label class="flex items-center gap-1 text-slate-400">
              SWR %
              <input type="number" step="0.25" min="1" max="10" bind:value={fireWithdrawPct} class="w-14 rounded border border-slate-700 bg-slate-950 px-1.5 py-0.5 text-white tabular-nums" />
            </label>
            {#if onOpenRetirementPlanner}
              <button
                type="button"
                onclick={onOpenRetirementPlanner}
                class="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-1 text-[11px] font-semibold text-emerald-300 hover:bg-emerald-500/20"
              >
                Open Full Retirement Planner →
              </button>
            {/if}
          </div>
        </div>

        <div class="grid grid-cols-2 gap-3 lg:grid-cols-5">
          <div class="min-w-0 rounded-xl bg-slate-950/60 p-3.5">
            <div class="truncate text-[11px] text-slate-400">Emergency Runway</div>
            <div class="mt-0.5 truncate text-base font-semibold tabular-nums sm:text-lg {analytics.financial_health.emergency_runway_months >= 6 ? 'text-emerald-400' : 'text-amber-300'}">
              {analytics.financial_health.emergency_runway_months.toFixed(1)} mo
            </div>
            <div class="truncate text-[10px] text-slate-500 tabular-nums">{formatMoney(analytics.financial_health.liquid_cash_cents)} liquid</div>
          </div>
          <div class="min-w-0 rounded-xl bg-slate-950/60 p-3.5">
            <div class="truncate text-[11px] text-slate-400">Debt-to-Asset</div>
            <div class="mt-0.5 truncate text-base font-semibold text-slate-100 tabular-nums sm:text-lg">{analytics.financial_health.debt_to_asset_pct.toFixed(1)}%</div>
            <div class="truncate text-[10px] text-slate-500 tabular-nums">{formatMoney(analytics.financial_health.total_liabilities_cents)} debt</div>
          </div>
          <div class="min-w-0 rounded-xl bg-slate-950/60 p-3.5">
            <div class="truncate text-[11px] text-slate-400">Housing Ratio</div>
            <div class="mt-0.5 truncate text-base font-semibold tabular-nums sm:text-lg {analytics.financial_health.housing_ratio_pct <= 30 ? 'text-emerald-400' : 'text-amber-300'}">
              {analytics.financial_health.housing_ratio_pct.toFixed(1)}%
            </div>
            <div class="truncate text-[10px] text-slate-500">of gross period income</div>
          </div>
          <div class="min-w-0 rounded-xl bg-slate-950/60 p-3.5">
            <div class="truncate text-[11px] text-slate-400">FIRE Target</div>
            <div class="mt-0.5 truncate text-base font-semibold text-sky-300 tabular-nums sm:text-lg">
              {customFireCalc ? formatMoney(customFireCalc.target) : '—'}
            </div>
            <div class="truncate text-[10px] text-slate-500 tabular-nums">{customFireCalc ? `${customFireCalc.pct}% reached` : 'Based on avg spend'}</div>
          </div>
          <div class="col-span-2 min-w-0 rounded-xl bg-slate-950/60 p-3.5 lg:col-span-1">
            <div class="truncate text-[11px] text-slate-400">Est. Years to FIRE</div>
            <div class="mt-0.5 truncate text-base font-semibold text-emerald-400 tabular-nums sm:text-lg">
              {#if customFireCalc?.years === 0}
                Reached!
              {:else if customFireCalc?.years != null}
                ~{customFireCalc.years} yr
              {:else}
                —
              {/if}
            </div>
            <div class="truncate text-[10px] text-slate-500">Real return {fireReturnPct}%</div>
          </div>
        </div>
        {#if customFireCalc && customFireCalc.target > 0}
          <div class="h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
            <div class="h-full rounded-full bg-emerald-500 transition-all" style="width: {Math.min(100, customFireCalc.pct)}%"></div>
          </div>
        {/if}
      </div>

      <!-- Heatmap & Day of Week -->
      <div class="grid gap-6 lg:grid-cols-2">
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Daily Spending Heatmap</h3>
          {#if analytics.daily_spending.length === 0}
            <p class="py-12 text-center text-xs text-slate-500">No posted expenses in this range.</p>
          {:else}
            <div class="overflow-x-auto">
              <div class="min-w-[560px]">
                <EChart option={heatmapOption} height="220px" />
              </div>
            </div>
          {/if}
        </div>
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Average Spend by Day of Week</h3>
          <EChart option={weekdayOption} height="220px" />
        </div>
      </div>

      <!-- Outliers & Tag Rollup -->
      <div class="grid gap-6 xl:grid-cols-2">
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80">
          <div class="px-5 pt-5 pb-3">
            <h3 class="text-sm font-semibold text-white">Unusual / Outlier Transactions</h3>
            <p class="text-xs text-slate-500">Expenses ≥ $100 that spike well above your typical category average.</p>
          </div>
          {#if analytics.outliers.length === 0}
            <p class="px-5 pb-6 text-xs text-slate-500">No outlier transactions detected in this range.</p>
          {:else}
            <div class="divide-y divide-slate-800/70 px-5 pb-3">
              {#each analytics.outliers as o}
                <div class="flex items-start justify-between gap-2 py-2.5 text-xs">
                  <div class="min-w-0">
                    <div class="truncate font-medium text-slate-100">{o.display_name}</div>
                    <div class="truncate text-[11px] text-slate-500">{o.date} · {o.category_name} · {o.account_name}</div>
                  </div>
                  <div class="shrink-0 text-right tabular-nums">
                    <div class="font-semibold text-amber-300">{formatMoney(o.amount_cents)}</div>
                    <div class="text-[10px] text-slate-400">{o.ratio}× avg ({formatMoney(o.baseline_avg_cents)})</div>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80">
          <div class="flex items-center justify-between gap-2 px-5 pt-5 pb-3">
            <div>
              <h3 class="text-sm font-semibold text-white">Tag &amp; Tax-Prep Rollup</h3>
              <p class="text-xs text-slate-500">Aggregated totals for tagged items (e.g. #tax-deductible).</p>
            </div>
            {#if analytics.tag_rollup.length > 0}
              <button
                type="button"
                onclick={exportTagRollupCSV}
                class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800"
              >
                <Download class="h-3 w-3" />
                CSV
              </button>
            {/if}
          </div>
          {#if analytics.tag_rollup.length === 0}
            <p class="px-5 pb-6 text-xs text-slate-500">No tagged transactions in this period. Assign tags in Transactions or Rules.</p>
          {:else}
            <div class="overflow-x-auto">
              <table class="w-full min-w-[420px] text-left text-xs">
                <thead class="border-y border-slate-800 text-slate-400">
                  <tr>
                    <th class="py-2 pr-4 pl-5 font-medium whitespace-nowrap">Tag</th>
                    <th class="px-4 py-2 text-right font-medium whitespace-nowrap">Txns</th>
                    <th class="px-4 py-2 text-right font-medium whitespace-nowrap">Expenses</th>
                    <th class="py-2 pr-5 pl-4 text-right font-medium whitespace-nowrap">Net</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-800/70">
                  {#each analytics.tag_rollup as tr}
                    <tr class="hover:bg-slate-800/25">
                      <td class="py-2 pr-4 pl-5 whitespace-nowrap">
                        {#if onFilterTag}
                          <button
                            type="button"
                            onclick={() => onFilterTag?.(tr.tag_id, analytics!.period_start, analytics!.period_end, tr.tag_name)}
                            class="inline-flex items-center gap-1.5 font-medium text-slate-100 hover:text-emerald-300 hover:underline"
                          >
                            <span class="h-2 w-2 rounded-full" style:background-color={safeHexColor(tr.tag_color)}></span>
                            #{tr.tag_name}
                          </button>
                        {:else}
                          <span class="inline-flex items-center gap-1.5 font-medium text-slate-100">
                            <span class="h-2 w-2 rounded-full" style:background-color={safeHexColor(tr.tag_color)}></span>
                            #{tr.tag_name}
                          </span>
                        {/if}
                      </td>
                      <td class="px-4 py-2 text-right whitespace-nowrap text-slate-400 tabular-nums">{tr.tx_count}</td>
                      <td class="px-4 py-2 text-right whitespace-nowrap text-rose-300 tabular-nums">{formatMoney(tr.expense_cents)}</td>
                      <td class="py-2 pr-5 pl-4 text-right font-semibold whitespace-nowrap tabular-nums {tr.net_cents >= 0 ? 'text-emerald-400' : 'text-slate-200'}">{formatMoney(tr.net_cents)}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      </div>
    {/if}
  {/if}
</div>
