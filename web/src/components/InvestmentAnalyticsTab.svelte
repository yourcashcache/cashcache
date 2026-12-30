<script lang="ts">
  import {
    AlertTriangle,
    ChevronRight,
    Coins,
    HeartHandshake,
    Info,
    Landmark,
    Pencil,
    Receipt,
    TrendingDown
  } from 'lucide-svelte';
  import { api } from '../lib/api';
  import { formatMoney, trimInput } from '../lib/format';
  import type {
    HoldingFeeItem,
    InvestmentAnalytics
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    analytics,
    onSelectHolding,
    onEditTaxProfile,
    onUpdated
  }: {
    analytics: InvestmentAnalytics;
    onSelectHolding: (opts: { securityId?: string; ticker?: string; accountId?: string }) => void;
    onEditTaxProfile: () => void;
    onUpdated: () => void;
  } = $props();

  let editingFee = $state<HoldingFeeItem | null>(null);
  let erDraft = $state('');
  let erBusy = $state(false);
  let erErr = $state('');

  // Show all unknown-ER funds first so "Add Expense Ratios" always reveals them immediately.
  let sortedFeeHoldings = $derived.by(() => {
    const all = [...(analytics.fee_analysis?.holdings ?? [])];
    const unknowns = all.filter((h) => h.unknown_er);
    const knowns = all.filter((h) => !h.unknown_er).slice(0, 12);
    return [...unknowns, ...knowns];
  });

  function formatShares(micros: number): string {
    return (micros / 1_000_000).toLocaleString('en-US', { maximumFractionDigits: 4 });
  }

  function periodLabel(p: string): string {
    switch (p) {
      case 'short_term':
        return 'Short-Term';
      case 'long_term':
        return 'Long-Term';
      case 'mixed':
        return 'Mixed Lots';
      default:
        return '';
    }
  }

  function openEREditor(item: HoldingFeeItem) {
    editingFee = item;
    erDraft = item.unknown_er ? '' : String(item.expense_ratio_pct);
    erErr = '';
  }

  async function saveEROverride(clear = false) {
    if (!editingFee) return;
    erBusy = true;
    erErr = '';
    try {
      const valStr = trimInput(erDraft);
      const parsed = clear || !valStr ? null : Number(valStr);
      if (parsed !== null && (!Number.isFinite(parsed) || parsed < 0 || parsed > 5)) {
        erErr = 'Enter a rate between 0% and 5.0%.';
        erBusy = false;
        return;
      }
      await api.setExpenseRatioOverride({
        security_id: editingFee.security_id,
        ticker: editingFee.ticker || undefined,
        expense_ratio_pct: parsed
      });
      ui.toast.success(parsed === null ? 'Cleared ER override' : 'Saved ER override');
      editingFee = null;
      onUpdated();
    } catch (err) {
      erErr = err instanceof Error ? err.message : 'Failed to save ER override';
    } finally {
      erBusy = false;
    }
  }
</script>

<!-- Active Tax Profile Bar -->
{#if analytics.tax_profile}
  <div class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3 {analytics.tax_profile.state_configured ? 'border-slate-800 bg-slate-900/80' : 'border-amber-500/40 bg-amber-500/5'}">
    <div class="flex flex-wrap items-center gap-2 text-xs">
      <Landmark class="h-4 w-4 shrink-0 {analytics.tax_profile.state_configured ? 'text-emerald-400' : 'text-amber-400'}" />
      <span class="font-semibold text-white">
        {analytics.tax_profile.state_configured
          ? (analytics.tax_profile.state_code ? analytics.tax_profile.state_code : 'Custom State Rate')
          : 'State Not Set'}
      </span>
      <span class="text-slate-500">·</span>
      <span class="text-slate-300 tabular-nums">
        {#if analytics.tax_profile.state_configured}
          {analytics.tax_profile.federal_marginal_pct}% Fed + {analytics.tax_profile.effective_state_rate_pct}% State
        {:else}
          {analytics.tax_profile.federal_marginal_pct}% Fed only
        {/if}
      </span>
      <span class="text-slate-500">·</span>
      <span class="text-slate-300 tabular-nums">
        {analytics.tax_profile.long_term_cap_gains_pct}% LTCG
      </span>
      {#if !analytics.tax_profile.state_configured}
        <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-medium text-amber-300">
          Add state to include state taxes &amp; Treasury exemption
        </span>
      {/if}
    </div>
    <button
      type="button"
      onclick={onEditTaxProfile}
      class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium {analytics.tax_profile.state_configured
        ? 'border border-slate-700 bg-slate-950 text-slate-200 hover:bg-slate-800'
        : 'bg-amber-500 text-slate-950 font-semibold hover:bg-amber-400'}"
    >
      <Pencil class="h-3 w-3" /> {analytics.tax_profile.state_configured ? 'Edit Tax Profile' : 'Set State & Brackets'}
    </button>
  </div>
{/if}

<!-- Concentration & Risk Diagnostics -->
<div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <h3 class="mb-3 text-sm font-semibold text-white">Concentration &amp; Risk Diagnostics</h3>
  <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Top Holding</div>
      <div class="mt-0.5 text-base font-semibold text-white tabular-nums">{analytics.concentration.top_holding_pct.toFixed(1)}%</div>
      <div class="truncate text-[10px] text-slate-500">{analytics.concentration.top_holding_label || '—'}</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Top 3 Weight</div>
      <div class="mt-0.5 text-base font-semibold text-white tabular-nums">{analytics.concentration.top3_weight_pct.toFixed(1)}%</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Top 5 Weight</div>
      <div class="mt-0.5 text-base font-semibold text-white tabular-nums">{analytics.concentration.top5_weight_pct.toFixed(1)}%</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Single-Stock</div>
      <div class="mt-0.5 text-base font-semibold tabular-nums {analytics.concentration.single_stock_weight_pct >= 10 ? 'text-amber-300' : 'text-emerald-400'}">
        {analytics.concentration.single_stock_weight_pct.toFixed(1)}%
      </div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Cash Drag</div>
      <div class="mt-0.5 text-base font-semibold text-sky-300 tabular-nums">{analytics.concentration.cash_drag_pct.toFixed(1)}%</div>
      <div class="truncate text-[10px] text-slate-500 tabular-nums">{formatMoney(analytics.concentration.cash_drag_cents)}</div>
    </div>
  </div>
  {#if analytics.concentration.alerts.length > 0}
    <div class="mt-3 space-y-2">
      {#each analytics.concentration.alerts as al}
        <div class="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
          <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-400" />
          <span>{al}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>

<!-- Quantified Tax Location Insights -->
<div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <h3 class="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
    <Info class="h-4 w-4 text-sky-400" />
    Tax Location Insights &amp; Quantified Comparisons
  </h3>
  {#if analytics.tax_location_insights.length === 0}
    <p class="py-6 text-center text-xs text-slate-500">No tax-location flags detected.</p>
  {:else}
    <div class="space-y-3">
      {#each analytics.tax_location_insights as ins}
        <div class="rounded-xl border p-4 text-xs {ins.severity === 'warning' ? 'border-amber-500/35 bg-amber-500/5 text-amber-100' : 'border-sky-500/30 bg-sky-500/5 text-sky-100'}">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="font-semibold">{ins.title}</div>
            {#if ins.category === 'cash_sweep' && !analytics.tax_profile?.state_configured}
              <button
                type="button"
                onclick={onEditTaxProfile}
                class="shrink-0 rounded-lg bg-amber-500 px-2.5 py-1 text-[11px] font-semibold text-slate-950 hover:bg-amber-400"
              >
                Set State to Calculate Savings
              </button>
            {/if}
          </div>
          <p class="mt-1 leading-relaxed opacity-90">{ins.detail}</p>

          {#if ins.comparison}
            <div class="mt-3 grid gap-2 sm:grid-cols-2">
              <div class="rounded-lg border border-slate-700/70 bg-slate-950/70 p-3 text-[11px] text-slate-300">
                <div class="flex items-center justify-between gap-2 font-semibold text-slate-200">
                  <span>{ins.comparison.current_label}</span>
                  <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-slate-400">
                    {ins.comparison.current_yield_source === 'actual_12m' ? 'Actual 12M' : 'Est.'} {ins.comparison.current_yield_pct.toFixed(2)}%
                  </span>
                </div>
                <div class="mt-2 space-y-1 tabular-nums">
                  <div class="flex justify-between"><span>Gross Annual</span><span>{formatMoney(ins.comparison.current_gross_annual_cents)}</span></div>
                  <div class="flex justify-between text-rose-300"><span>Federal Tax</span><span>-{formatMoney(ins.comparison.current_fed_tax_cents)}</span></div>
                  <div class="flex justify-between text-rose-300"><span>State Tax</span><span>-{formatMoney(ins.comparison.current_state_tax_cents)}</span></div>
                  <div class="flex justify-between border-t border-slate-800 pt-1 font-semibold text-white"><span>Net After-Tax</span><span>{formatMoney(ins.comparison.current_net_annual_cents)}</span></div>
                </div>
              </div>

              <div class="rounded-lg border border-emerald-500/35 bg-emerald-500/10 p-3 text-[11px] text-emerald-100">
                <div class="flex items-center justify-between gap-2 font-semibold text-emerald-200">
                  <span>{ins.comparison.recommended_label}</span>
                  <span class="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] font-medium text-emerald-200">
                    {ins.comparison.recommended_yield_pct.toFixed(2)}%
                  </span>
                </div>
                <div class="mt-2 space-y-1 tabular-nums">
                  <div class="flex justify-between"><span>Gross Annual</span><span>{formatMoney(ins.comparison.recommended_gross_annual_cents)}</span></div>
                  <div class="flex justify-between opacity-90"><span>Federal Tax</span><span>{ins.comparison.recommended_fed_tax_cents > 0 ? `-${formatMoney(ins.comparison.recommended_fed_tax_cents)}` : '$0.00'}</span></div>
                  <div class="flex justify-between opacity-90"><span>State Tax</span><span>{ins.comparison.recommended_state_tax_cents > 0 ? `-${formatMoney(ins.comparison.recommended_state_tax_cents)}` : '$0.00'}</span></div>
                  <div class="flex justify-between border-t border-emerald-500/30 pt-1 font-semibold text-white"><span>Net After-Tax</span><span>{formatMoney(ins.comparison.recommended_net_annual_cents)}</span></div>
                </div>
              </div>
            </div>

            <div class="mt-2.5 flex flex-wrap gap-2 text-[11px] font-semibold tabular-nums">
              {#if ins.comparison.state_tax_savings_cents > 0}
                <span class="rounded-full border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-1 text-emerald-200">
                  Annual State Tax Saved: {formatMoney(ins.comparison.state_tax_savings_cents)}/yr
                </span>
              {/if}
              {#if ins.comparison.annual_tax_savings_cents > 0 && ins.comparison.annual_tax_savings_cents !== ins.comparison.state_tax_savings_cents}
                <span class="rounded-full border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-1 text-emerald-200">
                  Annual Tax Saved: {formatMoney(ins.comparison.annual_tax_savings_cents)}/yr
                </span>
              {/if}
              {#if ins.comparison.annual_extra_net_cents > 0}
                <span class="rounded-full border border-emerald-500/40 bg-emerald-500/20 px-2.5 py-1 text-emerald-100">
                  Extra After-Tax Income: +{formatMoney(ins.comparison.annual_extra_net_cents)}/yr
                </span>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
    <p class="mt-3 text-[10px] text-slate-500">
      Comparisons are planning estimates using your configured tax rates and benchmark yields — not licensed tax or investment advice.
    </p>
  {/if}
</div>

<!-- Tax-Loss Harvesting -->
<div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <h3 class="mb-1 flex items-center gap-2 text-sm font-semibold text-white">
    <TrendingDown class="h-4 w-4 text-rose-400" />
    Tax-Loss Harvesting &amp; Charitable Lots
  </h3>
  <p class="mb-3 text-[11px] text-slate-500">
    Taxable positions with unrealized losses &gt; $100. Scans 30-day purchases &amp; DRIP reinvestments across all accounts (including IRAs).
  </p>

  {#if analytics.tax_harvesting}
    <div class="mb-4 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
      <div class="rounded-xl bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-400">Harvestable Loss</div>
        <div class="mt-0.5 text-sm font-semibold text-rose-400 tabular-nums">{formatMoney(analytics.tax_harvesting.total_harvestable_loss_cents)}</div>
      </div>
      <div class="rounded-xl bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-400">Ordinary Offset (≤$3k)</div>
        <div class="mt-0.5 text-sm font-semibold text-emerald-300 tabular-nums">{formatMoney(analytics.tax_harvesting.ordinary_income_offset_cents)}</div>
      </div>
      <div class="rounded-xl bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-400">Loss Carryforward</div>
        <div class="mt-0.5 text-sm font-semibold text-slate-200 tabular-nums">{formatMoney(analytics.tax_harvesting.carryforward_loss_cents)}</div>
      </div>
      <div class="rounded-xl bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-400">Est. Tax Savings</div>
        <div class="mt-0.5 text-sm font-semibold text-emerald-400 tabular-nums">{formatMoney(analytics.tax_harvesting.estimated_total_tax_savings_cents)}</div>
      </div>
    </div>

    {#if analytics.tax_harvesting.tax_gain_harvesting_note}
      <div class="mb-4 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-200">
        {analytics.tax_harvesting.tax_gain_harvesting_note}
      </div>
    {/if}
  {/if}

  {#if analytics.tax_loss_candidates.length === 0}
    <p class="py-4 text-center text-xs text-slate-500">No material unrealized losses found.</p>
  {:else}
    <div class="space-y-2.5">
      {#each analytics.tax_loss_candidates as c}
        <button
          type="button"
          onclick={() => onSelectHolding({ securityId: c.security_id, ticker: c.ticker, accountId: c.account_id })}
          class="w-full rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-left text-xs transition hover:border-slate-700 hover:bg-slate-900/80"
        >
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                {#if c.ticker}
                  <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-semibold text-white">{c.ticker}</span>
                {/if}
                <span class="truncate font-medium text-slate-200">{c.security_name}</span>
                <span class="rounded-full px-1.5 py-0.5 text-[10px] font-semibold {c.taxable ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'}">
                  {c.taxable ? 'Taxable' : c.tax_bucket}
                </span>
                {#if periodLabel(c.holding_period)}
                  <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                    {periodLabel(c.holding_period)}
                  </span>
                {/if}
                {#if c.wash_sale_risk}
                  <span class="rounded-full px-1.5 py-0.5 text-[10px] font-semibold {c.wash_sale_in_ira ? 'bg-rose-500/20 text-rose-300' : 'bg-amber-500/20 text-amber-300'}">
                    {c.wash_sale_in_ira ? 'IRA Wash-Sale Risk' : 'Wash-Sale Window'}
                  </span>
                {/if}
              </div>
              <div class="mt-0.5 truncate text-[11px] text-slate-500">{c.account_name}</div>
            </div>
            <div class="flex shrink-0 items-center gap-2 text-right tabular-nums">
              <div>
                <div class="font-semibold text-rose-400">-{formatMoney(c.unrealized_loss_cents)}</div>
                <div class="text-[10px] text-slate-400">-{c.loss_pct.toFixed(1)}%</div>
              </div>
              <ChevronRight class="h-4 w-4 text-slate-600" />
            </div>
          </div>

          {#if c.wash_sale_risk && c.wash_sale_details}
            <div class="mt-2 rounded-lg border px-2.5 py-1.5 text-[11px] {c.wash_sale_in_ira ? 'border-rose-500/35 bg-rose-500/10 text-rose-200' : 'border-amber-500/35 bg-amber-500/10 text-amber-200'}">
              {c.wash_sale_details}
              {#if c.wash_sale_clear_date}
                <span class="ml-1 font-semibold">Clears {c.wash_sale_clear_date}.</span>
              {/if}
            </div>
          {/if}

          {#if c.taxable}
            <div class="mt-2 flex flex-wrap items-center gap-2 text-[11px]">
              {#if c.est_tax_savings_cents > 0}
                <span class="text-emerald-300 tabular-nums">
                  Est. savings at {c.effective_tax_rate_pct.toFixed(1)}%: ~{formatMoney(c.est_tax_savings_cents)}
                </span>
              {/if}
              {#if c.replacement_tickers && c.replacement_tickers.length > 0}
                <span class="inline-flex flex-wrap items-center gap-1 text-slate-400">
                  Swap →
                  {#each c.replacement_tickers as rt}
                    <span class="rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-sky-300">{rt}</span>
                  {/each}
                </span>
              {/if}
            </div>
            {#if c.guidance && c.guidance.length > 0}
              <ul class="mt-1.5 list-disc space-y-0.5 pl-4 text-[10px] text-slate-400">
                {#each c.guidance as g}
                  <li>{g}</li>
                {/each}
              </ul>
            {/if}
          {/if}
        </button>
      {/each}
    </div>
  {/if}

  {#if analytics.tax_harvesting && analytics.tax_harvesting.charitable_candidates.length > 0}
    <div class="mt-5 border-t border-slate-800 pt-4">
      <h4 class="mb-2 flex items-center gap-1.5 text-xs font-semibold text-white">
        <HeartHandshake class="h-3.5 w-3.5 text-emerald-400" />
        Charitable Giving — Top Appreciated Taxable Lots
      </h4>
      <div class="grid gap-2 sm:grid-cols-3">
        {#each analytics.tax_harvesting.charitable_candidates as ch}
          <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-xs">
            <div class="flex items-center justify-between gap-2">
              <span class="truncate font-semibold text-white">{ch.ticker || ch.security_name}</span>
              <span class="shrink-0 text-emerald-400 tabular-nums">+{ch.gain_pct.toFixed(0)}%</span>
            </div>
            <div class="mt-1 text-[11px] text-slate-400 tabular-nums">
              Gain: <strong class="text-slate-200">{formatMoney(ch.unrealized_gain_cents)}</strong>
            </div>
            <div class="text-[11px] text-emerald-300 tabular-nums">
              Tax avoided: ~{formatMoney(ch.cap_gains_tax_avoided_cents)}
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<!-- YTD Tax Liability & Expense Ratio Fee Drag -->
<div class="grid gap-6 lg:grid-cols-2">
  {#if analytics.ytd_tax}
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <h3 class="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
        <Receipt class="h-4 w-4 text-sky-400" />
        Estimated {analytics.ytd_tax.tax_year} YTD Investment Tax
      </h3>
      <div class="space-y-2 text-xs tabular-nums">
        <div class="flex justify-between text-slate-300">
          <span>Qualified Dividends (LTCG rate)</span>
          <span>{formatMoney(analytics.ytd_tax.taxable_qualified_div_cents)}</span>
        </div>
        <div class="flex justify-between text-slate-300">
          <span>Ordinary Dividends (Bond / Cash / REIT)</span>
          <span>{formatMoney(analytics.ytd_tax.taxable_ordinary_div_cents)}</span>
        </div>
        <div class="flex justify-between text-slate-300">
          <span>Taxable Interest</span>
          <span>{formatMoney(analytics.ytd_tax.taxable_interest_cents)}</span>
        </div>
        <div class="flex justify-between text-slate-300">
          <span>Capital Gain Distributions</span>
          <span>{formatMoney(analytics.ytd_tax.taxable_cap_gains_dist_cents)}</span>
        </div>
        <div class="flex justify-between text-slate-400">
          <span>Taxable Sell Proceeds (info only)</span>
          <span>{formatMoney(analytics.ytd_tax.taxable_sell_proceeds_cents)}</span>
        </div>
        <div class="border-t border-slate-800 pt-2">
          <div class="flex justify-between text-rose-300">
            <span>Est. Federal Tax</span>
            <span>{formatMoney(analytics.ytd_tax.estimated_federal_tax_cents)}</span>
          </div>
          <div class="mt-1 flex justify-between text-rose-300">
            <span>Est. State Tax</span>
            <span>{formatMoney(analytics.ytd_tax.estimated_state_tax_cents)}</span>
          </div>
          <div class="mt-1.5 flex justify-between border-t border-slate-800 pt-1.5 text-sm font-semibold text-white">
            <span>Est. Total YTD Tax</span>
            <span>{formatMoney(analytics.ytd_tax.estimated_total_tax_cents)}</span>
          </div>
        </div>
      </div>
      <p class="mt-3 text-[10px] leading-relaxed text-slate-500">{analytics.ytd_tax.note}</p>
    </div>
  {/if}

  {#if analytics.fee_analysis}
    <div id="fee-drag-section" class="min-w-0 scroll-mt-4 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 class="flex items-center gap-2 text-sm font-semibold text-white">
          <Coins class="h-4 w-4 text-amber-400" />
          Expense Ratio &amp; Fee Drag
        </h3>
        <div class="flex flex-wrap items-center gap-1.5">
          {#if (analytics.fee_analysis.unknown_er_count ?? 0) > 0}
            <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-300">
              {analytics.fee_analysis.unknown_er_count} Missing ER
            </span>
          {/if}
          {#if analytics.fee_analysis.high_fee_count > 0}
            <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-300">
              {analytics.fee_analysis.high_fee_count} High-Fee (≥0.25%)
            </span>
          {/if}
        </div>
      </div>

      <div class="mb-4 grid grid-cols-3 gap-2 text-xs tabular-nums">
        <div class="rounded-xl bg-slate-950/60 p-2.5">
          <div class="text-[10px] text-slate-400">Weighted ER</div>
          <div class="mt-0.5 text-sm font-semibold text-white">{analytics.fee_analysis.weighted_expense_ratio_pct.toFixed(3)}%</div>
        </div>
        <div class="rounded-xl bg-slate-950/60 p-2.5">
          <div class="text-[10px] text-slate-400">Annual Fee</div>
          <div class="mt-0.5 text-sm font-semibold text-amber-300">{formatMoney(analytics.fee_analysis.total_annual_fee_cents)}</div>
        </div>
        <div class="rounded-xl bg-slate-950/60 p-2.5">
          <div class="text-[10px] text-slate-400">10Y Drag (7%)</div>
          <div class="mt-0.5 text-sm font-semibold text-rose-400">{formatMoney(analytics.fee_analysis.ten_year_fee_drag_cents)}</div>
        </div>
      </div>

      {#if editingFee}
        <div class="mb-3 rounded-xl border border-slate-700 bg-slate-950/80 p-3 text-xs">
          <div class="mb-2 font-semibold text-white">
            Edit ER: {editingFee.ticker || editingFee.security_name}
          </div>
          {#if erErr}
            <div class="mb-2 text-[11px] text-rose-300">{erErr}</div>
          {/if}
          <div class="flex flex-wrap items-end gap-2">
            <div>
              <label for="fee-er-edit" class="mb-0.5 block text-[10px] text-slate-400">Expense Ratio (%)</label>
              <input
                id="fee-er-edit"
                type="number"
                min="0"
                max="5"
                step="0.01"
                bind:value={erDraft}
                class="w-24 rounded-lg border border-slate-700 bg-slate-900 px-2 py-1 text-xs text-white tabular-nums"
              />
            </div>
            <button
              type="button"
              disabled={erBusy}
              onclick={() => saveEROverride(false)}
              class="rounded-lg bg-emerald-500 px-3 py-1 text-xs font-semibold text-slate-950 disabled:opacity-60"
            >
              Save
            </button>
            {#if editingFee.source === 'override'}
              <button
                type="button"
                disabled={erBusy}
                onclick={() => saveEROverride(true)}
                class="rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-300 hover:bg-slate-800"
              >
                Reset
              </button>
            {/if}
            <button type="button" onclick={() => (editingFee = null)} class="px-2 py-1 text-xs text-slate-400">Cancel</button>
          </div>
        </div>
      {/if}

      <div class="max-h-64 space-y-1.5 overflow-y-auto pr-1 text-xs">
        {#each sortedFeeHoldings as fi}
          <div class="rounded-lg border px-3 py-2 {fi.high_fee_flag || fi.unknown_er ? 'border-amber-500/35 bg-amber-500/5' : 'border-slate-800 bg-slate-950/50'}">
            <div class="flex items-center justify-between gap-2">
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5">
                  {#if fi.ticker}
                    <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300">{fi.ticker}</span>
                  {/if}
                  <span class="truncate text-slate-200">{fi.security_name}</span>
                  {#if fi.unknown_er}
                    <span class="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-[9px] font-semibold uppercase text-amber-300">Missing ER</span>
                  {/if}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2 tabular-nums">
                {#if fi.unknown_er}
                  <button
                    type="button"
                    onclick={() => openEREditor(fi)}
                    class="rounded-md bg-amber-500/20 px-2 py-0.5 text-[11px] font-semibold text-amber-200 hover:bg-amber-500/30"
                  >
                    Set ER
                  </button>
                  <span class="text-[11px] text-slate-400">{formatMoney(fi.market_value_cents)}</span>
                {:else}
                  <button
                    type="button"
                    onclick={() => openEREditor(fi)}
                    class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-slate-300 hover:bg-slate-800"
                    title="Edit expense ratio"
                  >
                    {fi.expense_ratio_pct.toFixed(2)}%
                    <Pencil class="h-2.5 w-2.5 text-slate-500" />
                  </button>
                  <span class="font-semibold {fi.high_fee_flag ? 'text-amber-300' : 'text-slate-200'}">
                    {formatMoney(fi.annual_fee_cents)}/yr
                  </span>
                {/if}
              </div>
            </div>
            {#if fi.high_fee_flag && fi.lower_cost_alternatives && fi.lower_cost_alternatives.length > 0}
              <div class="mt-1 flex flex-wrap items-center justify-between gap-1 text-[10px] text-amber-200">
                <span>Alternatives: {fi.lower_cost_alternatives.join(', ')}</span>
                {#if fi.potential_annual_savings_cents > 0}
                  <span class="tabular-nums">Save ~{formatMoney(fi.potential_annual_savings_cents)}/yr</span>
                {/if}
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<!-- 12-Month Portfolio Flows -->
<div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <h3 class="mb-3 text-sm font-semibold text-white">Trailing 12M Cash Flows &amp; Equity Grants</h3>
  <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Buys</div>
      <div class="mt-0.5 truncate text-sm font-semibold text-emerald-400 tabular-nums">{formatMoney(analytics.trailing_12m_buys_cents)}</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Sells</div>
      <div class="mt-0.5 truncate text-sm font-semibold text-rose-300 tabular-nums">{formatMoney(analytics.trailing_12m_sells_cents)}</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Net Flows</div>
      <div class="mt-0.5 truncate text-sm font-semibold text-white tabular-nums">{formatMoney(analytics.trailing_12m_net_flows_cents)}</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Cap Gain Dist.</div>
      <div class="mt-0.5 truncate text-sm font-semibold text-sky-300 tabular-nums">{formatMoney(analytics.trailing_12m_cap_gains_dist_cents)}</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">Fees</div>
      <div class="mt-0.5 truncate text-sm font-semibold text-slate-300 tabular-nums">{formatMoney(analytics.trailing_12m_fees_cents)}</div>
    </div>
    <div class="min-w-0 rounded-xl bg-slate-950/60 p-3">
      <div class="text-[11px] text-slate-400">RSU Vested</div>
      <div class="mt-0.5 truncate text-sm font-semibold text-indigo-300 tabular-nums">{formatShares(analytics.trailing_12m_rsu_shares_micros)} sh</div>
    </div>
  </div>
</div>

<!-- Aggregated Positions by Ticker (Clickable Drill-Down) -->
<div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80">
  <div class="px-5 pt-5 pb-3">
    <h3 class="text-sm font-semibold text-white">Aggregated Exposure by Ticker</h3>
    <p class="text-xs text-slate-500">Click any position to inspect history, wash-sale status, and cross-account breakdown.</p>
  </div>
  <!-- Mobile Stacked Cards -->
  <div class="divide-y divide-slate-800/70 px-4 pb-2 md:hidden">
    {#each analytics.positions_by_ticker as p}
      <button
        type="button"
        onclick={() => onSelectHolding({ securityId: p.primary_security_id, ticker: p.ticker })}
        class="w-full space-y-1.5 py-3 text-left text-xs hover:bg-slate-800/20"
      >
        <div class="flex items-start justify-between gap-3">
          <div class="flex min-w-0 items-center gap-1.5">
            {#if p.ticker}
              <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[11px] font-medium text-emerald-300">{p.ticker}</span>
            {/if}
            <span class="truncate font-medium text-slate-100" title={p.security_name}>{p.security_name}</span>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            <span class="font-semibold whitespace-nowrap text-white tabular-nums">{formatMoney(p.market_value_cents)}</span>
            <ChevronRight class="h-3.5 w-3.5 text-slate-600" />
          </div>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-400 tabular-nums">
          <span>{p.account_count} acct{p.account_count === 1 ? '' : 's'} · {formatShares(p.quantity_micros)} sh · {p.weight_pct.toFixed(1)}%</span>
          {#if p.unrealized_gain_cents != null}
            <span class="font-medium {p.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
              {p.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(p.unrealized_gain_cents)}
              {#if p.unrealized_gain_pct != null} ({p.unrealized_gain_pct >= 0 ? '+' : ''}{p.unrealized_gain_pct}%){/if}
            </span>
          {/if}
        </div>
      </button>
    {/each}
  </div>

  <div class="hidden overflow-x-auto md:block">
    <table class="w-full min-w-[820px] text-left text-xs">
      <thead class="border-y border-slate-800 text-slate-400">
        <tr>
          <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Security</th>
          <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Accounts</th>
          <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Shares</th>
          <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Value</th>
          <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Weight</th>
          <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Tracked Basis</th>
          <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Gain / Loss</th>
          <th class="w-8 py-2.5 pr-4"></th>
        </tr>
      </thead>
      <tbody class="divide-y divide-slate-800/70">
        {#each analytics.positions_by_ticker as p}
          <tr
            class="cursor-pointer hover:bg-slate-800/35"
            onclick={() => onSelectHolding({ securityId: p.primary_security_id, ticker: p.ticker })}
          >
            <td class="py-2.5 pr-4 pl-5">
              <div class="flex max-w-[220px] items-center gap-1.5 xl:max-w-[280px]">
                {#if p.ticker}
                  <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[11px] font-medium text-emerald-300">{p.ticker}</span>
                {/if}
                <span class="truncate font-medium text-slate-100" title={p.security_name}>{p.security_name}</span>
              </div>
            </td>
            <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400 tabular-nums">{p.account_count}</td>
            <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-300 tabular-nums">{formatShares(p.quantity_micros)}</td>
            <td class="px-4 py-2.5 text-right font-semibold whitespace-nowrap text-white tabular-nums">{formatMoney(p.market_value_cents)}</td>
            <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-300 tabular-nums">{p.weight_pct.toFixed(1)}%</td>
            <td class="px-4 py-2.5 text-right whitespace-nowrap text-slate-400 tabular-nums">
              {p.cost_basis_cents != null ? formatMoney(p.cost_basis_cents) : '—'}
            </td>
            <td class="px-4 py-2.5 text-right font-medium whitespace-nowrap tabular-nums">
              {#if p.unrealized_gain_cents != null}
                <span class="{p.unrealized_gain_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                  {p.unrealized_gain_cents >= 0 ? '+' : ''}{formatMoney(p.unrealized_gain_cents)}
                  {#if p.unrealized_gain_pct != null}
                    <span class="ml-1 text-[10px]">({p.unrealized_gain_pct >= 0 ? '+' : ''}{p.unrealized_gain_pct}%)</span>
                  {/if}
                </span>
              {:else}
                <span class="text-slate-600">—</span>
              {/if}
            </td>
            <td class="py-2.5 pr-4 text-right text-slate-600">
              <ChevronRight class="inline h-3.5 w-3.5" />
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>
