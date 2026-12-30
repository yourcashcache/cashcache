<script lang="ts">
  import { onMount } from 'svelte';
  import { AlertTriangle, Pencil, X } from 'lucide-svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from './EChart.svelte';
  import { api } from '../lib/api';
  import { chartTheme, chartTooltip, formatAxisDate, zoomedValueYAxis } from '../lib/charts';
  import { formatMoney, trimInput } from '../lib/format';
  import type { HoldingDetail, HoldingView } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    securityId = '',
    ticker = '',
    accountId = '',
    onClose,
    onUpdated,
    onEditCostBasis
  }: {
    securityId?: string;
    ticker?: string;
    accountId?: string;
    onClose: () => void;
    onUpdated: () => void;
    onEditCostBasis?: (h: HoldingView) => void;
  } = $props();

  let range = $state<'1M' | '3M' | '6M' | 'YTD' | '1Y' | 'ALL'>('1Y');
  let chartMode = $state<'price' | 'value' | 'gain'>('value');
  let detail = $state<HoldingDetail | null>(null);
  let loading = $state(true);
  let error = $state('');

  let editingER = $state(false);
  let erDraft = $state('');
  let erBusy = $state(false);

  async function load(nextRange = range) {
    loading = true;
    error = '';
    try {
      const res = await api.getHoldingDetail({
        security_id: securityId || undefined,
        ticker: ticker || undefined,
        account_id: accountId || undefined,
        range: nextRange
      });
      detail = res;
      erDraft = res.expense_ratio_pct != null ? String(res.expense_ratio_pct) : '';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load holding details';
    } finally {
      loading = false;
    }
  }

  function changeRange(r: '1M' | '3M' | '6M' | 'YTD' | '1Y' | 'ALL') {
    range = r;
    void load(r);
  }

  async function handleAssetClassChange(assetClass: string) {
    if (!detail) return;
    try {
      await api.updateSecurity(detail.security_id, { asset_class: assetClass });
      ui.toast.success('Updated asset class');
      onUpdated();
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update asset class';
    }
  }

  async function saveER(clear = false) {
    if (!detail) return;
    erBusy = true;
    error = '';
    try {
      const valStr = trimInput(erDraft);
      const parsed = clear || !valStr ? null : Number(valStr);
      if (parsed !== null && (!Number.isFinite(parsed) || parsed < 0 || parsed > 5)) {
        error = 'Expense ratio must be between 0% and 5.0%.';
        erBusy = false;
        return;
      }
      await api.setExpenseRatioOverride({
        security_id: detail.security_id,
        ticker: detail.ticker || undefined,
        expense_ratio_pct: parsed
      });
      ui.toast.success(parsed === null ? 'Cleared expense ratio override' : 'Saved expense ratio override');
      editingER = false;
      onUpdated();
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update expense ratio';
    } finally {
      erBusy = false;
    }
  }

  function formatShares(micros: number): string {
    return (micros / 1_000_000).toLocaleString('en-US', { maximumFractionDigits: 4 });
  }

  function formatPrice(micros: number): string {
    return formatMoney(Math.round(micros / 10_000));
  }

  let chartOption = $derived.by((): EChartsCoreOption => {
    const snaps = detail?.snapshots ?? [];
    const ct = chartTheme();
    const dates = snaps.map((s) => s.date);
    if (chartMode === 'price') {
      const vals = snaps.map((s) => s.price_micros / 1_000_000);
      return {
        backgroundColor: 'transparent',
        tooltip: chartTooltip(ct, 'axis', {
          valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
        }),
        grid: { top: 18, right: 12, bottom: 26, left: 8, containLabel: true },
        xAxis: {
          type: 'category',
          data: dates,
          axisLine: { lineStyle: { color: ct.axisLine } },
          axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
        },
        yAxis: zoomedValueYAxis(ct, vals),
        series: [
          {
            name: 'Share Price',
            type: 'line',
            smooth: true,
            showSymbol: false,
            itemStyle: { color: '#38bdf8' },
            areaStyle: { opacity: 0.16 },
            data: vals
          }
        ]
      };
    }

    if (chartMode === 'gain') {
      const vals = snaps.map((s) => (s.unrealized_gain_cents ?? 0) / 100);
      return {
        backgroundColor: 'transparent',
        tooltip: chartTooltip(ct, 'axis', {
          valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
        }),
        grid: { top: 18, right: 12, bottom: 26, left: 8, containLabel: true },
        xAxis: {
          type: 'category',
          data: dates,
          axisLine: { lineStyle: { color: ct.axisLine } },
          axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
        },
        yAxis: zoomedValueYAxis(ct, vals),
        series: [
          {
            name: 'Unrealized Gain / Loss',
            type: 'line',
            smooth: true,
            showSymbol: false,
            itemStyle: { color: '#10b981' },
            areaStyle: { opacity: 0.16 },
            data: vals
          }
        ]
      };
    }

    const mvVals = snaps.map((s) => s.market_value_cents / 100);
    const hasBasis = snaps.some((s) => s.cost_basis_cents != null);
    const cbVals = snaps.map((s) => (s.cost_basis_cents != null ? s.cost_basis_cents / 100 : null));
    const allNums = [...mvVals, ...cbVals.filter((x): x is number => x != null)];
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) =>
          v == null ? '—' : formatMoney(Math.round(Number(v) * 100))
      }),
      grid: { top: 18, right: 12, bottom: 26, left: 8, containLabel: true },
      xAxis: {
        type: 'category',
        data: dates,
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: zoomedValueYAxis(ct, allNums),
      series: [
        {
          name: 'Market Value',
          type: 'line',
          smooth: true,
          showSymbol: false,
          itemStyle: { color: '#10b981' },
          areaStyle: { opacity: 0.18 },
          data: mvVals
        },
        ...(hasBasis
          ? [
              {
                name: 'Cost Basis',
                type: 'line',
                smooth: false,
                showSymbol: false,
                lineStyle: { type: 'dashed', width: 1.5, color: '#94a3b8' },
                itemStyle: { color: '#94a3b8' },
                data: cbVals
              }
            ]
          : [])
      ]
    };
  });

  onMount(() => {
    void load();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
  class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-2 sm:items-center sm:p-4"
  onclick={(e) => {
    if (e.target === e.currentTarget) onClose();
  }}
>
  <div class="flex max-h-[92vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl">
    <!-- Header -->
    <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-800 px-5 py-4">
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          {#if detail?.ticker || ticker}
            <span class="rounded bg-emerald-500/15 px-2 py-0.5 text-xs font-semibold text-emerald-300">
              {detail?.ticker || ticker}
            </span>
          {/if}
          <h3 class="truncate text-base font-semibold text-white">
            {detail?.security_name ?? 'Loading holding...'}
          </h3>
        </div>
        {#if detail}
          <div class="mt-2 flex flex-wrap items-center gap-2 text-xs">
            <label for="hd-asset-class" class="text-[11px] text-slate-400">Asset Class</label>
            <select
              id="hd-asset-class"
              value={detail.asset_class}
              onchange={(e) => handleAssetClassChange((e.currentTarget as HTMLSelectElement).value)}
              class="rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200"
            >
              <option value="us_equity">US Equity</option>
              <option value="intl_equity">Intl Equity</option>
              <option value="fixed_income">Fixed Income</option>
              <option value="cash">Cash</option>
              <option value="alternatives">Alternatives</option>
              <option value="unclassified">Unclassified</option>
            </select>

            <button
              type="button"
              onclick={() => (editingER = !editingER)}
              class="inline-flex items-center gap-1 rounded-full border border-slate-700 bg-slate-950 px-2.5 py-1 text-[11px] text-slate-200 hover:bg-slate-800 tabular-nums"
              title="Edit expense ratio override"
            >
              ER: {detail.expense_ratio_pct != null ? `${detail.expense_ratio_pct.toFixed(2)}%` : 'Set'}
              {#if detail.annual_fee_cents > 0}
                <span class="text-slate-400">({formatMoney(detail.annual_fee_cents)}/yr)</span>
              {/if}
              <Pencil class="h-3 w-3 text-slate-400" />
            </button>
          </div>

          {#if editingER}
            <div class="mt-2 flex flex-wrap items-end gap-2 rounded-xl border border-slate-800 bg-slate-950/70 p-2.5">
              <div>
                <label for="hd-er-input" class="mb-0.5 block text-[10px] text-slate-400">Expense Ratio (%)</label>
                <input
                  id="hd-er-input"
                  type="number"
                  min="0"
                  max="5"
                  step="0.01"
                  bind:value={erDraft}
                  placeholder="e.g. 0.03"
                  class="w-24 rounded-lg border border-slate-700 bg-slate-900 px-2 py-1 text-xs text-white tabular-nums"
                />
              </div>
              <button
                type="button"
                disabled={erBusy}
                onclick={() => saveER(false)}
                class="rounded-lg bg-emerald-500 px-3 py-1 text-xs font-semibold text-slate-950 disabled:opacity-60"
              >
                Save
              </button>
              {#if detail.expense_ratio_source === 'override'}
                <button
                  type="button"
                  disabled={erBusy}
                  onclick={() => saveER(true)}
                  class="rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-300 hover:bg-slate-800"
                >
                  Clear
                </button>
              {/if}
              <button type="button" onclick={() => (editingER = false)} class="px-2 py-1 text-xs text-slate-400">Cancel</button>
            </div>
          {/if}
        {/if}
      </div>
      <button type="button" onclick={onClose} aria-label="Close holding detail modal" class="rounded p-1 text-slate-400 hover:text-white">
        <X class="h-5 w-5" />
      </button>
    </div>

    <!-- Scrollable Body -->
    <div class="flex-1 space-y-5 overflow-y-auto p-5">
      {#if error}
        <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{error}</div>
      {/if}

      {#if loading && !detail}
        <div class="h-56 animate-pulse rounded-xl bg-slate-800/50"></div>
      {:else if detail}
        <!-- Wash-Sale Alert Banner -->
        {#if detail.wash_sale_risk}
          <div class="flex items-start gap-2.5 rounded-xl border p-3 text-xs {detail.wash_sale_in_ira ? 'border-rose-500/40 bg-rose-500/10 text-rose-200' : 'border-amber-500/40 bg-amber-500/10 text-amber-200'}">
            <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 {detail.wash_sale_in_ira ? 'text-rose-400' : 'text-amber-400'}" />
            <div>
              <div class="font-semibold">
                {detail.wash_sale_in_ira ? 'IRA 30-Day Wash-Sale Warning (Permanent Disallowance Risk)' : '30-Day Wash-Sale Window Active'}
              </div>
              <p class="mt-0.5 opacity-90">{detail.wash_sale_details}</p>
              {#if detail.wash_sale_clear_date}
                <p class="mt-0.5 font-medium">Clears on: {detail.wash_sale_clear_date}</p>
              {/if}
            </div>
          </div>
        {/if}

        <!-- Range & Chart Mode Controls -->
        <div class="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div class="inline-flex rounded-lg border border-slate-700 bg-slate-900 p-0.5 text-[11px]">
              {#each [
                { id: 'value', label: 'Value vs. Basis' },
                { id: 'price', label: 'Price' },
                { id: 'gain', label: 'Gain / Loss' }
              ] as m}
                <button
                  type="button"
                  onclick={() => (chartMode = m.id as typeof chartMode)}
                  class="rounded px-2.5 py-1 font-medium {chartMode === m.id ? 'bg-emerald-500 text-slate-950' : 'text-slate-400 hover:text-white'}"
                >
                  {m.label}
                </button>
              {/each}
            </div>

            <div class="inline-flex rounded-lg border border-slate-700 bg-slate-900 p-0.5 text-[11px]">
              {#each ['1M', '3M', '6M', 'YTD', '1Y', 'ALL'] as rng}
                <button
                  type="button"
                  onclick={() => changeRange(rng as typeof range)}
                  class="rounded px-2 py-1 font-medium {range === rng ? 'bg-slate-700 text-white' : 'text-slate-400 hover:text-white'}"
                >
                  {rng}
                </button>
              {/each}
            </div>
          </div>

          {#if detail.snapshots.length < 2}
            <div class="py-10 text-center text-xs text-slate-400">
              Only {detail.snapshots.length} snapshot{detail.snapshots.length === 1 ? '' : 's'} recorded in this period. Historical trend charts populate as daily snapshots accumulate.
            </div>
          {:else}
            <div class="mb-2 flex items-center justify-between text-xs">
              <span class="text-slate-400">Period Change ({range})</span>
              <span class="font-semibold tabular-nums {detail.period_change_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                {detail.period_change_cents >= 0 ? '+' : ''}{formatMoney(detail.period_change_cents)} ({detail.period_change_pct >= 0 ? '+' : ''}{detail.period_change_pct.toFixed(1)}%)
              </span>
            </div>
            <EChart option={chartOption} height="220px" />
          {/if}
        </div>

        <!-- 4-Card KPI Strip -->
        <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div class="text-[11px] text-slate-400">Market Value</div>
            <div class="mt-0.5 truncate text-base font-semibold text-white tabular-nums">{formatMoney(detail.market_value_cents)}</div>
            <div class="text-[10px] text-slate-500 tabular-nums">{detail.portfolio_weight_pct.toFixed(1)}% of portfolio</div>
          </div>

          <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div class="text-[11px] text-slate-400">Price / Avg Cost</div>
            <div class="mt-0.5 truncate text-base font-semibold text-white tabular-nums">{formatPrice(detail.price_micros)}</div>
            <div class="text-[10px] text-slate-500 tabular-nums">
              {detail.avg_cost_per_share_micros > 0 ? `Avg cost ${formatPrice(detail.avg_cost_per_share_micros)}` : 'Cost basis missing'}
            </div>
          </div>

          <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div class="text-[11px] text-slate-400">Total Return</div>
            {#if detail.total_return_cents != null}
              <div class="mt-0.5 truncate text-base font-semibold tabular-nums {detail.total_return_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                {detail.total_return_cents >= 0 ? '+' : ''}{formatMoney(detail.total_return_cents)}
              </div>
              <div class="text-[10px] text-slate-500 tabular-nums">
                Unrealized + Divs − Fees
              </div>
            {:else}
              <div class="mt-0.5 text-base font-semibold text-slate-500">—</div>
              <div class="text-[10px] text-slate-500">Set basis to compute</div>
            {/if}
          </div>

          <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div class="text-[11px] text-slate-400">12M Income</div>
            <div class="mt-0.5 truncate text-base font-semibold text-sky-300 tabular-nums">{formatMoney(detail.trailing_12m_div_cents)}</div>
            <div class="text-[10px] text-slate-500 tabular-nums">
              Yield {detail.trailing_yield_pct.toFixed(2)}%
              {#if detail.yield_on_cost_pct > 0} · YoC {detail.yield_on_cost_pct.toFixed(2)}%{/if}
            </div>
            {#if detail.payment_cadence}
              <div class="text-[10px] text-slate-400">
                {detail.payment_cadence}{#if detail.next_est_pay_date} · Next ~{detail.next_est_pay_date}{/if}
              </div>
            {/if}
          </div>
        </div>

        <!-- Account Breakdown -->
        <div class="rounded-xl border border-slate-800 bg-slate-950/40">
          <div class="px-4 pt-3 pb-2 text-xs font-semibold text-white">
            Account Breakdown ({detail.account_breakdown.length})
          </div>
          <div class="overflow-x-auto">
            <table class="w-full min-w-[520px] text-left text-xs">
              <thead class="border-y border-slate-800 text-slate-400">
                <tr>
                  <th class="py-2 pr-3 pl-4 font-medium">Account</th>
                  <th class="px-3 py-2 text-right font-medium">Shares</th>
                  <th class="px-3 py-2 text-right font-medium">Value</th>
                  <th class="px-3 py-2 text-right font-medium">Cost Basis</th>
                  <th class="py-2 pr-4 pl-3 text-right font-medium">Gain / Loss</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/60">
                {#each detail.account_breakdown as h}
                  <tr>
                    <td class="py-2 pr-3 pl-4">
                      <div class="font-medium text-slate-200">{h.account_name}</div>
                      <div class="text-[10px] uppercase text-slate-500">{h.account_subtype}</div>
                    </td>
                    <td class="px-3 py-2 text-right text-slate-300 tabular-nums">{formatShares(h.quantity_micros)}</td>
                    <td class="px-3 py-2 text-right font-semibold text-white tabular-nums">{formatMoney(h.market_value_cents)}</td>
                    <td class="px-3 py-2 text-right tabular-nums">
                      {#if onEditCostBasis}
                        <button
                          type="button"
                          onclick={() => onEditCostBasis(h)}
                          class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-slate-200 hover:bg-slate-800"
                        >
                          {h.cost_basis_cents != null ? formatMoney(h.cost_basis_cents) : 'Edit'}
                          <Pencil class="h-3 w-3 text-slate-500" />
                        </button>
                      {:else}
                        {h.cost_basis_cents != null ? formatMoney(h.cost_basis_cents) : '—'}
                      {/if}
                    </td>
                    <td class="py-2 pr-4 pl-3 text-right font-medium tabular-nums">
                      {#if h.unrealized_gain_cents != null}
                        <span class={h.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}>
                          {h.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(h.unrealized_gain_cents)}
                        </span>
                      {:else}
                        <span class="text-slate-600">—</span>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>

        <!-- Period Activity Summary & Rows -->
        <div class="rounded-xl border border-slate-800 bg-slate-950/40">
          <div class="flex flex-wrap items-center justify-between gap-2 px-4 pt-3 pb-2">
            <span class="text-xs font-semibold text-white">Activity ({range})</span>
            <div class="flex flex-wrap gap-2 text-[11px] text-slate-400 tabular-nums">
              <span>Buys <strong class="text-emerald-400">{formatMoney(detail.period_summary.buys_cents)}</strong></span>
              <span>Sells <strong class="text-rose-300">{formatMoney(detail.period_summary.sells_cents)}</strong></span>
              <span>Divs <strong class="text-sky-300">{formatMoney(detail.period_summary.dividends_cents + detail.period_summary.interest_cents)}</strong></span>
              <span>Fees <strong class="text-slate-200">{formatMoney(detail.period_summary.fees_cents)}</strong></span>
            </div>
          </div>
          {#if detail.activity.length === 0}
            <p class="px-4 pb-4 text-xs text-slate-500">No transactions recorded for this holding in {range}.</p>
          {:else}
            <div class="divide-y divide-slate-800/60 border-t border-slate-800 text-xs">
              {#each detail.activity as act}
                <div class="flex items-center justify-between gap-3 px-4 py-2">
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-slate-200">{act.description}</div>
                    <div class="text-[10px] text-slate-500">
                      {act.date} · <span class="uppercase text-sky-300">{act.subtype}</span> · {act.account_name}
                    </div>
                  </div>
                  <span class="shrink-0 font-medium text-emerald-400 tabular-nums">{formatMoney(act.amount_cents)}</span>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
    </div>
  </div>
</div>
