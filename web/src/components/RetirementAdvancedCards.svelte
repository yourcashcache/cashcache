<script lang="ts">
  import { onMount } from 'svelte';
  import { GitCompare, History, Plus, Sparkles, Trash2 } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { formatCompactDollars, formatMoney } from '../lib/format';
  import type {
    RetirementPlanResult,
    RetirementProfile,
    SavedRetirementScenario
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    plan,
    buildCurrentProfile
  }: {
    plan: RetirementPlanResult;
    buildCurrentProfile: () => RetirementProfile;
  } = $props();

  let savedScenarios = $state<SavedRetirementScenario[]>([]);
  let scenarioName = $state('');
  let compareResults = $state<Array<{ id: string; name: string; plan: RetirementPlanResult }>>([]);
  let busy = $state(false);
  let err = $state('');

  async function loadScenarios() {
    try {
      const res = await api.listRetirementScenarios();
      savedScenarios = res.scenarios ?? [];
    } catch {
      // Non-fatal
    }
  }

  onMount(() => {
    void loadScenarios();
  });

  async function handleSaveScenario(e: SubmitEvent) {
    e.preventDefault();
    const name = scenarioName.trim();
    if (!name) return;
    busy = true;
    err = '';
    try {
      const res = await api.saveRetirementScenario({ name, profile: buildCurrentProfile() });
      savedScenarios = res.scenarios;
      scenarioName = '';
      ui.toast.success(`Saved scenario "${name}"`);
    } catch (e) {
      err = e instanceof Error ? e.message : 'Failed to save scenario';
    } finally {
      busy = false;
    }
  }

  async function handleDeleteScenario(id: string) {
    try {
      const res = await api.deleteRetirementScenario(id);
      savedScenarios = res.scenarios;
      compareResults = compareResults.filter((r) => r.id !== id);
    } catch (e) {
      err = e instanceof Error ? e.message : 'Failed to delete scenario';
    }
  }

  async function handleCompare() {
    busy = true;
    err = '';
    try {
      const payload = [
        { id: 'current', name: 'Current Draft', profile: buildCurrentProfile() },
        ...savedScenarios.slice(0, 4).map((s) => ({ id: s.id, name: s.name, profile: s.profile }))
      ];
      const res = await api.compareRetirementScenarios(payload);
      compareResults = res.results ?? [];
    } catch (e) {
      err = e instanceof Error ? e.message : 'Failed to compare scenarios';
    } finally {
      busy = false;
    }
  }
</script>

<div class="space-y-4">
  <!-- Side-by-Side Scenario Comparison -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <GitCompare class="h-4 w-4 text-emerald-400" />
        Side-by-Side Scenario Comparison
      </div>
      {#if savedScenarios.length > 0}
        <button
          type="button"
          onclick={handleCompare}
          disabled={busy}
          class="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
        >
          {busy ? 'Comparing…' : `Compare (${Math.min(savedScenarios.length + 1, 5)})`}
        </button>
      {/if}
    </div>
    <form onsubmit={handleSaveScenario} class="mb-3 flex flex-wrap items-end gap-2">
      <div class="min-w-[180px] flex-1">
        <label for="scn-name" class="mb-1 block text-[11px] text-slate-400">Save current settings as a named scenario</label>
        <input id="scn-name" bind:value={scenarioName} placeholder="e.g. Retire 55 + ACA Silver" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-white" />
      </div>
      <button type="submit" disabled={busy || !scenarioName.trim()} class="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-800 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-700 disabled:opacity-50">
        <Plus class="h-3.5 w-3.5" /> Save Scenario
      </button>
    </form>
    {#if err}
      <p class="mb-2 text-xs text-rose-300">{err}</p>
    {/if}
    {#if savedScenarios.length > 0}
      <div class="flex flex-wrap gap-1.5">
        {#each savedScenarios as sc (sc.id)}
          <span class="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-950 px-2.5 py-1 text-[11px] text-slate-200">
            {sc.name}
            <button type="button" onclick={() => handleDeleteScenario(sc.id)} class="text-slate-500 hover:text-rose-400" aria-label="Delete scenario {sc.name}">
              <Trash2 class="h-3 w-3" />
            </button>
          </span>
        {/each}
      </div>
    {/if}
    {#if compareResults.length > 0}
      <div class="mt-3 overflow-x-auto rounded-xl border border-slate-800">
        <table class="w-full text-left text-xs tabular-nums">
          <thead class="bg-slate-950/70 text-[10px] uppercase tracking-wider text-slate-400">
            <tr>
              <th class="px-3 py-2">Scenario</th>
              <th class="px-3 py-2 text-right">MC Success</th>
              <th class="px-3 py-2 text-right">Hist. Survival</th>
              <th class="px-3 py-2 text-right">Median @ Retire</th>
              <th class="px-3 py-2 text-right">Ending Median</th>
              <th class="px-3 py-2 text-right">Est. FI Age</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/70">
            {#each compareResults as r (r.id)}
              <tr>
                <td class="px-3 py-2 font-medium text-white">{r.name}</td>
                <td class="px-3 py-2 text-right {r.plan.monte_carlo.success_rate_pct >= 85 ? 'text-emerald-400' : r.plan.monte_carlo.success_rate_pct >= 70 ? 'text-amber-300' : 'text-rose-400'}">
                  {r.plan.monte_carlo.success_rate_pct.toFixed(1)}%
                </td>
                <td class="px-3 py-2 text-right text-slate-300">
                  {r.plan.historical_backtest ? `${r.plan.historical_backtest.success_rate_pct.toFixed(1)}%` : '—'}
                </td>
                <td class="px-3 py-2 text-right text-slate-200">{formatCompactDollars(r.plan.monte_carlo.median_at_retirement_real_cents / 100)}</td>
                <td class="px-3 py-2 text-right text-slate-200">{formatCompactDollars(r.plan.monte_carlo.median_ending_real_cents / 100)}</td>
                <td class="px-3 py-2 text-right text-slate-300">{r.plan.estimated_fi_age ?? '—'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  <!-- Historical Sequence-of-Returns Backtest -->
  {#if plan.historical_backtest}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2 text-sm font-semibold text-white">
          <History class="h-4 w-4 text-sky-400" />
          Historical Sequence-of-Returns Backtest (1928–2025)
        </div>
        <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-200 tabular-nums">
          {plan.historical_backtest.success_rate_pct.toFixed(1)}% survived ({plan.historical_backtest.cohorts_tested} cohorts · {plan.historical_backtest.stock_weight_used_pct}% equity)
        </span>
      </div>
      <div class="grid grid-cols-2 gap-2.5 text-xs sm:grid-cols-3 lg:grid-cols-5">
        {#each plan.historical_backtest.named_cohorts as c (c.start_year)}
          <div class="rounded-xl border p-3 {c.survived ? 'border-emerald-500/30 bg-emerald-500/5' : 'border-rose-500/35 bg-rose-500/5'}">
            <div class="text-[11px] font-semibold text-white">{c.start_year}</div>
            <div class="truncate text-[10px] text-slate-400">{c.label.replace(/^\d{4}\s+/, '')}</div>
            <div class="mt-1.5 text-xs font-semibold tabular-nums {c.survived ? 'text-emerald-300' : 'text-rose-300'}">
              {c.survived ? formatCompactDollars(c.ending_real_cents / 100) : `Depleted ${c.depletion_age}`}
            </div>
          </div>
        {/each}
      </div>
      <p class="mt-2 text-[11px] text-slate-500 tabular-nums">
        Worst historical start year: {plan.historical_backtest.worst_start_year} (ending {formatCompactDollars(plan.historical_backtest.worst_ending_real_cents / 100)}) · Median ending: {formatCompactDollars(plan.historical_backtest.median_ending_real_cents / 100)}.
      </p>
    </div>
  {/if}

  <!-- Roth Conversion & Cliff Optimizer -->
  {#if plan.roth_optimizer?.applicable}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2 text-sm font-semibold text-white">
          <Sparkles class="h-4 w-4 text-amber-300" />
          Roth Conversion &amp; ACA/IRMAA Cliff Optimizer
        </div>
        <span class="text-[11px] text-slate-400 tabular-nums">
          {plan.roth_optimizer.window_years}-yr window · 400% FPL {formatCompactDollars(plan.roth_optimizer.aca_400_limit_cents / 100)} · IRMAA {formatCompactDollars(plan.roth_optimizer.irmaa_threshold_cents / 100)}
        </span>
      </div>
      <p class="mb-3 text-xs text-emerald-300">{plan.roth_optimizer.recommended_reason}</p>
      <div class="overflow-x-auto rounded-xl border border-slate-800">
        <table class="w-full text-left text-xs tabular-nums">
          <thead class="bg-slate-950/70 text-[10px] uppercase tracking-wider text-slate-400">
            <tr>
              <th class="px-3 py-2">Strategy</th>
              <th class="px-3 py-2 text-right">Annual Conv.</th>
              <th class="px-3 py-2 text-right">First RMD</th>
              <th class="px-3 py-2 text-right">Est. vs Baseline</th>
              <th class="px-3 py-2 text-right">Cliff Flags</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/70">
            {#each plan.roth_optimizer.strategies as st (st.key)}
              <tr class={st.recommended ? 'bg-emerald-500/5' : ''}>
                <td class="px-3 py-2">
                  <div class="flex items-center gap-1.5 font-medium text-white">
                    {st.label}
                    {#if st.recommended}
                      <span class="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[9px] font-semibold text-emerald-300 uppercase">Best</span>
                    {/if}
                  </div>
                  <div class="text-[10px] text-slate-500">{st.description}</div>
                </td>
                <td class="px-3 py-2 text-right text-slate-200">{formatMoney(st.annual_conversion_real_cents)}</td>
                <td class="px-3 py-2 text-right text-slate-300">{formatMoney(st.projected_first_rmd_real_cents)}</td>
                <td class="px-3 py-2 text-right font-semibold {st.est_tax_savings_vs_baseline_cents > 0 ? 'text-emerald-400' : st.est_tax_savings_vs_baseline_cents < 0 ? 'text-rose-400' : 'text-slate-400'}">
                  {st.est_tax_savings_vs_baseline_cents > 0 ? `Save ${formatCompactDollars(st.est_tax_savings_vs_baseline_cents / 100)}` : st.est_tax_savings_vs_baseline_cents < 0 ? `+${formatCompactDollars(-st.est_tax_savings_vs_baseline_cents / 100)} cost` : 'Baseline'}
                </td>
                <td class="px-3 py-2 text-right">
                  {#if st.crosses_aca_400_fpl}
                    <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">ACA</span>
                  {/if}
                  {#if st.crosses_irmaa}
                    <span class="ml-1 rounded bg-rose-500/15 px-1.5 py-0.5 text-[10px] text-rose-300">IRMAA</span>
                  {/if}
                  {#if !st.crosses_aca_400_fpl && !st.crosses_irmaa}
                    <span class="text-slate-500">Clear</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>
