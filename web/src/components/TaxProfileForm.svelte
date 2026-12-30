<script lang="ts">
  import { api } from '../lib/api';
  import { trimInput } from '../lib/format';
  import type { ResolvedTaxRates, StateTaxInfo, TaxProfile } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    initialProfile,
    states,
    initialResolved,
    idPrefix = 'tp',
    compact = false,
    onSaved
  }: {
    initialProfile: TaxProfile;
    states: StateTaxInfo[];
    initialResolved: ResolvedTaxRates;
    idPrefix?: string;
    compact?: boolean;
    onSaved?: (profile: TaxProfile, resolved: ResolvedTaxRates) => void;
  } = $props();

  let stateCode = $state('');
  let filingStatus = $state<'single' | 'mfj' | 'hoh' | 'mfs'>('mfj');
  let federalMarginalPct = $state('24');
  let longTermCapGainsPct = $state('15');
  let stateOverride = $state('');
  let treasuryYield = $state('4.20');
  let syncRetirement = $state(true);
  let saving = $state(false);
  let errMsg = $state('');

  $effect(() => {
    stateCode = initialProfile.state_code || '';
    const fs = initialProfile.filing_status || 'mfj';
    filingStatus = (fs === 'single' || fs === 'mfj' || fs === 'hoh' || fs === 'mfs' ? fs : 'mfj');
    federalMarginalPct = String(initialProfile.federal_marginal_pct ?? 24);
    longTermCapGainsPct = String(initialProfile.long_term_cap_gains_pct ?? 15);
    stateOverride =
      initialProfile.state_tax_rate_override_pct != null
        ? String(initialProfile.state_tax_rate_override_pct)
        : '';
    treasuryYield = String((initialProfile.treasury_yield_benchmark_pct ?? 4.2).toFixed(2));
  });

  let selectedState = $derived(states.find((s) => s.code === stateCode) ?? null);

  let effectiveStateRate = $derived.by(() => {
    const ovStr = trimInput(stateOverride);
    if (ovStr !== '') {
      const n = Number(ovStr);
      if (Number.isFinite(n) && n >= 0) return Math.round(n * 100) / 100;
    }
    return selectedState ? selectedState.top_income_rate_pct : initialResolved.effective_state_rate_pct;
  });

  let fedNum = $derived(Number(federalMarginalPct) || 0);
  let ltcgNum = $derived(Number(longTermCapGainsPct) || 0);
  let combinedOrd = $derived(Math.round((fedNum + effectiveStateRate) * 100) / 100);
  let hasStateTax = $derived(effectiveStateRate > 0);
  let exemptsTreasuries = $derived(hasStateTax);

  async function handleSave(e: Event) {
    e.preventDefault();
    saving = true;
    errMsg = '';
    const ovStr = trimInput(stateOverride);
    let overrideVal: number | null = null;
    if (ovStr !== '') {
      const parsed = Number(ovStr);
      if (!Number.isFinite(parsed) || parsed < 0 || parsed > 25) {
        errMsg = 'State tax rate override must be between 0% and 25%.';
        saving = false;
        return;
      }
      overrideVal = parsed;
    }
    const bench = Number(treasuryYield);
    if (!Number.isFinite(bench) || bench < 0 || bench > 20) {
      errMsg = 'Treasury benchmark yield must be between 0% and 20%.';
      saving = false;
      return;
    }

    try {
      const res = await api.saveTaxProfile({
        state_code: stateCode,
        filing_status: filingStatus,
        federal_marginal_pct: Number(federalMarginalPct) || 24,
        long_term_cap_gains_pct: Number(longTermCapGainsPct) || 15,
        state_tax_rate_override_pct: overrideVal,
        treasury_yield_benchmark_pct: bench,
        sync_retirement: syncRetirement
      });
      ui.toast.success('Tax & state profile saved');
      onSaved?.(res.profile, res.resolved);
    } catch (err) {
      errMsg = err instanceof Error ? err.message : 'Failed to save tax profile';
    } finally {
      saving = false;
    }
  }
</script>

<form onsubmit={handleSave} class="space-y-4">
  {#if errMsg}
    <div class="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2.5 text-xs text-rose-300">{errMsg}</div>
  {/if}

  <div class="grid gap-3 {compact ? 'sm:grid-cols-2' : 'sm:grid-cols-2 lg:grid-cols-3'}">
    <div class="min-w-0">
      <label for="{idPrefix}-state" class="mb-1 block text-xs text-slate-300">State / Jurisdiction</label>
      <select
        id="{idPrefix}-state"
        bind:value={stateCode}
        class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
      >
        <option value="">Not selected (Federal only)</option>
        {#each states as st}
          <option value={st.code}>
            {st.name} ({st.code}) — {st.has_income_tax ? `${st.top_income_rate_pct}%` : '0%'}
          </option>
        {/each}
      </select>
    </div>

    <div class="min-w-0">
      <label for="{idPrefix}-filing" class="mb-1 block text-xs text-slate-300">Filing Status</label>
      <select
        id="{idPrefix}-filing"
        bind:value={filingStatus}
        class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
      >
        <option value="single">Single</option>
        <option value="mfj">Married Filing Jointly</option>
        <option value="hoh">Head of Household</option>
        <option value="mfs">Married Filing Separately</option>
      </select>
    </div>

    <div class="min-w-0">
      <label for="{idPrefix}-fed" class="mb-1 block text-xs text-slate-300">Federal Marginal Bracket</label>
      <select
        id="{idPrefix}-fed"
        bind:value={federalMarginalPct}
        class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
      >
        <option value="10">10%</option>
        <option value="12">12%</option>
        <option value="22">22%</option>
        <option value="24">24%</option>
        <option value="32">32%</option>
        <option value="35">35%</option>
        <option value="37">37%</option>
      </select>
    </div>

    <div class="min-w-0">
      <label for="{idPrefix}-ltcg" class="mb-1 block text-xs text-slate-300">Long-Term Capital Gains Rate</label>
      <select
        id="{idPrefix}-ltcg"
        bind:value={longTermCapGainsPct}
        class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
      >
        <option value="0">0%</option>
        <option value="15">15%</option>
        <option value="18.8">18.8% (15% + NIIT)</option>
        <option value="20">20%</option>
        <option value="23.8">23.8% (20% + NIIT)</option>
      </select>
    </div>

    <div class="min-w-0">
      <label for="{idPrefix}-override" class="mb-1 block text-xs text-slate-300">State Tax Rate Override % (Optional)</label>
      <input
        id="{idPrefix}-override"
        type="number"
        min="0"
        max="25"
        step="0.1"
        placeholder={selectedState ? `Default: ${selectedState.top_income_rate_pct}%` : 'e.g. 9.3'}
        bind:value={stateOverride}
        class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white tabular-nums"
      />
    </div>

    <div class="min-w-0">
      <label for="{idPrefix}-tbill" class="mb-1 block text-xs text-slate-300">Treasury Benchmark Yield %</label>
      <input
        id="{idPrefix}-tbill"
        type="number"
        min="0"
        max="20"
        step="0.05"
        bind:value={treasuryYield}
        class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white tabular-nums"
      />
    </div>
  </div>

  <!-- Live summary pills -->
  <div class="flex flex-wrap gap-2 text-[11px]">
    <span class="rounded-full border border-slate-700 bg-slate-950/70 px-2.5 py-1 text-slate-200 tabular-nums">
      Effective State Rate: <strong class="text-white">{effectiveStateRate.toFixed(2)}%</strong>
    </span>
    <span class="rounded-full border border-slate-700 bg-slate-950/70 px-2.5 py-1 text-slate-200 tabular-nums">
      Combined Ordinary: <strong class="text-sky-300">{combinedOrd.toFixed(2)}%</strong>
    </span>
    <span class="rounded-full border border-slate-700 bg-slate-950/70 px-2.5 py-1 text-slate-200 tabular-nums">
      LTCG Rate: <strong class="text-emerald-300">{ltcgNum.toFixed(1)}%</strong>
    </span>
    <span class="rounded-full border px-2.5 py-1 {exemptsTreasuries ? 'border-emerald-500/35 bg-emerald-500/10 text-emerald-200' : 'border-slate-700 bg-slate-950/70 text-slate-300'}">
      {exemptsTreasuries ? 'U.S. Treasuries: State-Tax Exempt' : '0% State Income Tax'}
    </span>
  </div>

  {#if selectedState?.notes}
    <p class="text-[11px] leading-relaxed text-slate-400">{selectedState.notes}</p>
  {/if}

  <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-800 pt-3">
    <label for="{idPrefix}-sync" class="flex cursor-pointer items-center gap-2 text-xs text-slate-300">
      <input
        id="{idPrefix}-sync"
        type="checkbox"
        bind:checked={syncRetirement}
        class="h-4 w-4 shrink-0 accent-emerald-500"
      />
      <span>Sync state tax rate &amp; filing status with Retirement Planner</span>
    </label>

    <button
      type="submit"
      disabled={saving}
      class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
    >
      {saving ? 'Saving...' : 'Save Tax Profile'}
    </button>
  </div>
  <p class="text-[10px] text-slate-500">
    Tax rates are used for planning estimates across Investments &amp; Retirement, not licensed tax advice.
  </p>
</form>
