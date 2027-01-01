<script lang="ts">
  import { onMount } from 'svelte';
  import { RefreshCw } from '@lucide/svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from './EChart.svelte';
  import SegmentedControl from './SegmentedControl.svelte';
  import { api } from '../lib/api';
  import {
    chartTheme,
    chartTooltip,
    dateXAxis,
    dollarTooltip,
    scrollableLegend,
    zoomedValueYAxis
  } from '../lib/charts';
  import { formatMoney } from '../lib/format';
  import type { DailyBalancePoint, PortfolioBenchmarkResponse } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    portfolioHistory = [],
    historyRange = '6M',
    onChangeHistoryRange,
    onQuotesRefreshed,
    onSelectHolding
  }: {
    portfolioHistory: DailyBalancePoint[];
    historyRange: '3M' | '6M' | '1Y' | 'ALL';
    onChangeHistoryRange: (r: '3M' | '6M' | '1Y' | 'ALL') => void;
    onQuotesRefreshed: () => void;
    onSelectHolding?: (opts: { ticker: string }) => void;
  } = $props();

  let mode = $state<'benchmark' | 'value'>('benchmark');
  let benchmarkSymbol = $state('^GSPC');
  let benchRange = $state<'1M' | '3M' | '6M' | 'YTD' | '1Y'>('1Y');
  let data = $state<PortfolioBenchmarkResponse | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state('');

  const fallbackBenchmarks = [
    { symbol: '^GSPC', label: 'S&P 500' },
    { symbol: 'VTI', label: 'Total US Stock Market (VTI)' },
    { symbol: 'QQQ', label: 'Nasdaq-100 (QQQ)' },
    { symbol: 'VT', label: 'Total World Stock (VT)' },
    { symbol: 'BND', label: 'Total US Bond Market (BND)' }
  ];

  let benchmarkOptions = $derived(
    data?.available_benchmarks?.length ? data.available_benchmarks : fallbackBenchmarks
  );

  async function loadBenchmark(nextSymbol = benchmarkSymbol, nextRange = benchRange) {
    loading = true;
    error = '';
    try {
      data = await api.getPortfolioBenchmark({
        benchmark: nextSymbol,
        range: nextRange
      });
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load benchmark comparison';
    } finally {
      loading = false;
    }
  }

  function changeBenchmark(nextSymbol: string) {
    benchmarkSymbol = nextSymbol;
    void loadBenchmark(nextSymbol, benchRange);
  }

  function changeBenchRange(nextRange: '1M' | '3M' | '6M' | 'YTD' | '1Y') {
    benchRange = nextRange;
    void loadBenchmark(benchmarkSymbol, nextRange);
  }

  async function handleRefreshQuotes() {
    refreshing = true;
    error = '';
    try {
      const res = await api.refreshMarketQuotes();
      if (!res.enabled) {
        ui.toast.info('Market quote refreshes are disabled on this server.');
      } else if (res.skipped_cooldown) {
        ui.toast.info('Quotes were refreshed moments ago. Try again in a minute.');
      } else if (res.refreshed_symbols > 0) {
        const parts = [`${res.refreshed_symbols} symbol${res.refreshed_symbols === 1 ? '' : 's'}`];
        if (res.updated_holdings > 0) {
          parts.push(`${res.updated_holdings} manual holding${res.updated_holdings === 1 ? '' : 's'} updated`);
        }
        ui.toast.success(`Refreshed ${parts.join(' · ')}`);
      } else {
        ui.toast.info('No tickers needed refreshing.');
      }
      onQuotesRefreshed();
      await loadBenchmark(benchmarkSymbol, benchRange);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to refresh market quotes';
    } finally {
      refreshing = false;
    }
  }

  function fmtSignedPct(v: number): string {
    const sign = v > 0 ? '+' : '';
    return `${sign}${v.toFixed(2)}%`;
  }

  function fmtLastUpdated(iso?: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
  }

  let benchmarkOption = $derived.by((): EChartsCoreOption => {
    const pts = data?.series ?? [];
    const ct = chartTheme();
    const dates = pts.map((p) => p.date);
    const portData = pts.map((p) => p.portfolio_return_pct);
    const benchData = pts.map((p) => p.benchmark_return_pct);
    const byIdx = pts;

    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        formatter: (params: Array<{ dataIndex: number; seriesName: string; value: number }>) => {
          if (!params?.length) return '';
          const idx = params[0].dataIndex;
          const pt = byIdx[idx];
          if (!pt) return '';
          const p10k = ui.privacyMask ? '•••' : `$${Math.round(pt.portfolio_growth_10k).toLocaleString('en-US')}`;
          const b10k = `$${Math.round(pt.benchmark_growth_10k).toLocaleString('en-US')}`;
          return [
            pt.date,
            `Portfolio: ${fmtSignedPct(pt.portfolio_return_pct)}  ($10k → ${p10k})`,
            `${data?.benchmark_label ?? benchmarkSymbol}: ${fmtSignedPct(pt.benchmark_return_pct)}  ($10k → ${b10k})`
          ].join('\n');
        }
      }),
      legend: scrollableLegend(ct),
      grid: { top: 18, right: 14, bottom: 52, left: 8, containLabel: true },
      xAxis: dateXAxis(ct, dates),
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: {
          color: ct.axisLabel,
          fontSize: 10,
          formatter: (v: number) => `${v > 0 ? '+' : ''}${v.toFixed(0)}%`
        }
      },
      series: [
        {
          name: 'Portfolio',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 2.5, color: '#10b981' },
          itemStyle: { color: '#10b981' },
          areaStyle: { color: 'rgba(16, 185, 129, 0.10)' },
          markLine: {
            silent: true,
            symbol: 'none',
            label: { show: false },
            lineStyle: { color: ct.axisLine, type: 'dotted', width: 1 },
            data: [{ yAxis: 0 }]
          },
          data: portData
        },
        {
          name: data?.benchmark_label ?? benchmarkSymbol,
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 2, type: 'dashed', color: '#38bdf8' },
          itemStyle: { color: '#38bdf8' },
          data: benchData
        }
      ]
    };
  });

  let valueOption = $derived.by((): EChartsCoreOption => {
    const ct = chartTheme();
    const vals = portfolioHistory.map((p) => p.balance_cents / 100);
    return {
      backgroundColor: 'transparent',
      tooltip: dollarTooltip(ct, 'axis'),
      grid: { top: 18, right: 12, bottom: 28, left: 8, containLabel: true },
      xAxis: dateXAxis(ct, portfolioHistory.map((p) => p.date)),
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

  onMount(() => {
    void loadBenchmark();
  });
</script>

<div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0">
      <h3 class="text-sm font-semibold text-white">
        {mode === 'benchmark'
          ? `Performance vs. ${data?.benchmark_label ?? 'S&P 500'} (${benchRange})`
          : `Portfolio Value Trend (${historyRange})`}
      </h3>
      <p class="mt-0.5 text-[11px] text-slate-400">
        {mode === 'benchmark'
          ? 'Daily market-quoted trailing return of current holdings (growth of $10,000).'
          : 'Historical daily investment account balance snapshots.'}
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <SegmentedControl
        options={[
          { value: 'benchmark', label: 'vs. Benchmark' },
          { value: 'value', label: 'Value ($)' }
        ]}
        value={mode}
        onChange={(m) => (mode = m)}
      />

      <button
        type="button"
        disabled={refreshing}
        onclick={() => void handleRefreshQuotes()}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
      >
        <RefreshCw class="h-3.5 w-3.5 {refreshing ? 'animate-spin' : ''}" />
        <span>{refreshing ? 'Refreshing...' : 'Refresh Quotes'}</span>
      </button>
    </div>
  </div>

  {#if error}
    <div class="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{error}</div>
  {/if}

  {#if mode === 'benchmark'}
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <label for="bench-select" class="text-[11px] text-slate-400">Benchmark</label>
        <select
          id="bench-select"
          value={benchmarkSymbol}
          onchange={(e) => changeBenchmark((e.currentTarget as HTMLSelectElement).value)}
          class="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200"
        >
          {#each benchmarkOptions as opt}
            <option value={opt.symbol}>{opt.label}</option>
          {/each}
        </select>
      </div>

      <SegmentedControl
        bgClass="bg-slate-950"
        options={[
          { value: '1M', label: '1M' },
          { value: '3M', label: '3M' },
          { value: '6M', label: '6M' },
          { value: 'YTD', label: 'YTD' },
          { value: '1Y', label: '1Y' }
        ]}
        value={benchRange}
        onChange={changeBenchRange}
      />
    </div>

    {#if loading && !data}
      <div class="h-64 animate-pulse rounded-xl bg-slate-800/40"></div>
    {:else if data && data.has_data}
      <!-- Summary KPI Strip -->
      <div class="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
          <div class="text-[11px] text-slate-400">Portfolio ({benchRange})</div>
          <div class="mt-0.5 truncate text-lg font-semibold tabular-nums {data.portfolio_return_pct >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
            {fmtSignedPct(data.portfolio_return_pct)}
          </div>
          <div class="text-[10px] text-slate-500 tabular-nums">
            {data.start_date} → {data.end_date}
          </div>
        </div>

        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
          <div class="truncate text-[11px] text-slate-400">{data.benchmark_label}</div>
          <div class="mt-0.5 truncate text-lg font-semibold text-sky-300 tabular-nums">
            {fmtSignedPct(data.benchmark_return_pct)}
          </div>
          <div class="text-[10px] text-slate-500 tabular-nums">
            $10k → ${Math.round(data.series[data.series.length - 1]?.benchmark_growth_10k ?? 10000).toLocaleString('en-US')}
          </div>
        </div>

        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
          <div class="text-[11px] text-slate-400">Relative Alpha</div>
          <div class="mt-0.5 truncate text-lg font-semibold tabular-nums {data.alpha_pct >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
            {fmtSignedPct(data.alpha_pct)}
          </div>
          <div class="text-[10px] text-slate-500">
            {data.alpha_pct >= 0 ? 'Outperforming' : 'Trailing'} benchmark
          </div>
        </div>

        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
          <div class="text-[11px] text-slate-400">Max Drawdown / Vol</div>
          <div class="mt-0.5 truncate text-base font-semibold text-slate-200 tabular-nums">
            {data.portfolio_max_drawdown_pct.toFixed(1)}% · {data.portfolio_volatility_pct.toFixed(1)}%
          </div>
          <div class="truncate text-[10px] text-slate-500 tabular-nums">
            Bench: {data.benchmark_max_drawdown_pct.toFixed(1)}% · {data.benchmark_volatility_pct.toFixed(1)}%
          </div>
        </div>
      </div>

      {#if data.warning}
        <div class="mb-3 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-200">
          {data.warning}
        </div>
      {/if}

      <EChart option={benchmarkOption} height="270px" />

      <div class="mt-3 flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-500">
        <span class="tabular-nums">
          Coverage: {data.priced_coverage_pct.toFixed(1)}% ({data.priced_holding_count} priced{data.unpriced_holding_count > 0 ? `, ${data.unpriced_holding_count} unpriced` : ''})
        </span>
        {#if data.last_fetched_at}
          <span>Quotes updated {fmtLastUpdated(data.last_fetched_at)}{data.stale ? ' (cached)' : ''}</span>
        {/if}
      </div>

      {#if data.holdings_performance.length > 0}
        <div class="mt-4 border-t border-slate-800 pt-3">
          <div class="mb-2 text-[11px] font-medium text-slate-400">Top Holding Moves ({benchRange})</div>
          <div class="flex flex-wrap gap-1.5">
            {#each data.holdings_performance.slice(0, 8) as m}
              <button
                type="button"
                onclick={() => onSelectHolding?.({ ticker: m.ticker })}
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/70 px-2.5 py-1 text-[11px] hover:border-slate-600"
              >
                <span class="font-semibold text-white">{m.ticker}</span>
                <span class="text-slate-500 tabular-nums">{m.weight_pct.toFixed(0)}%</span>
                <span class="font-medium tabular-nums {m.period_return_pct >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                  {fmtSignedPct(m.period_return_pct)}
                </span>
              </button>
            {/each}
          </div>
        </div>
      {/if}
    {:else}
      <div class="rounded-xl border border-dashed border-slate-800 py-12 text-center text-xs text-slate-400">
        {data?.warning ?? 'Add holdings with ticker symbols to compare your portfolio against market benchmarks.'}
      </div>
    {/if}
  {:else}
    <div class="mb-3 flex justify-end">
      <SegmentedControl
        bgClass="bg-slate-950"
        options={[
          { value: '3M', label: '3M' },
          { value: '6M', label: '6M' },
          { value: '1Y', label: '1Y' },
          { value: 'ALL', label: 'ALL' }
        ]}
        value={historyRange}
        onChange={onChangeHistoryRange}
      />
    </div>
    {#if portfolioHistory.length > 1}
      <EChart option={valueOption} height="250px" />
    {:else}
      <div class="rounded-xl border border-dashed border-slate-800 py-12 text-center text-xs text-slate-400">
        Only {portfolioHistory.length} balance snapshot{portfolioHistory.length === 1 ? '' : 's'} recorded yet. Historical value trend populates as daily snapshots accumulate.
      </div>
    {/if}
  {/if}
</div>
