<script lang="ts">
  import { onDestroy } from 'svelte';
  import {
    Calculator,
    ChevronDown,
    RefreshCw,
    Save,
    ShieldCheck,
    TrendingDown,
    TrendingUp
  } from '@lucide/svelte';
  import MoneyInput from './MoneyInput.svelte';
  import Sparkline from './Sparkline.svelte';
  import { api } from '../lib/api';
  import { dollarsToCents, formatMoney, trimInput } from '../lib/format';
  import type {
    Account,
    MortgageEvaluation,
    MortgageMarketRates,
    MortgageProfile,
    RefiScenario
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  export interface HomeEquityPair {
    asset: Account;
    loan: Account;
    assetEff: number;
    loanEff: number;
    equity: number;
    rawEquityPct: number;
    equityPct: number;
    ltvPct: number;
    ownershipMismatch: boolean;
  }

  let {
    accounts = [],
    homeEquityPairs = [],
    selectedLoanID: requestedLoanID = '',
    selectSeq = 0
  }: {
    accounts: Account[];
    homeEquityPairs: HomeEquityPair[];
    selectedLoanID?: string;
    selectSeq?: number;
  } = $props();

  let selectedLoanID = $state('');
  let simBalance = $state('350000');
  let simPropValue = $state('500000');
  let simRate = $state('6.5');
  let simPayment = $state('');
  let simEscrow = $state('0');
  let simOrigDate = $state('');
  let simMatDate = $state('');
  let simRemMonths = $state('360');
  let simPMI = $state('0');
  let simStayYears = $state('7');
  let simExtra = $state('300');
  let simClosingPct = $state('2.5');
  let simClosingFlat = $state('');
  let simInvestReturn = $state('7.0');
  let simTaxRate = $state('0');
  let simCustom30 = $state('');
  let simCustom15 = $state('');
  let showAdvanced = $state(false);

  let marketRates = $state<MortgageMarketRates | null>(null);
  let marketLoading = $state(false);
  let evaluation = $state<MortgageEvaluation | null>(null);
  let evalBusy = $state(false);
  let evalError = $state('');
  let saveBusy = $state(false);
  let profileSaved = $state(false);
  let evalTimer: ReturnType<typeof setTimeout> | null = null;
  let initializedEvaluator = $state(false);
  let initializingEvaluator = false;
  let lastHandledSeq = 0;

  let loanAccounts = $derived(
    accounts.filter((a) => a.type === 'loan' || a.type === 'liability')
  );

  let rate30History = $derived((marketRates?.rate_30y?.history ?? []).map((p) => p.rate));

  let selectedLoanPair = $derived(
    homeEquityPairs.find((p) => p.loan.id === selectedLoanID) ?? null
  );

  let userSharePct = $derived.by(() => {
    const pct = evaluation?.loan_ownership_pct ?? 100;
    return pct > 0 && pct <= 100 ? pct : 100;
  });

  function buildProfile(): MortgageProfile {
    const num = (s: string | number | null | undefined, fallback = 0) => {
      if (trimInput(s) === '') return fallback;
      const v = Number(s);
      return Number.isFinite(v) && v >= 0 ? v : fallback;
    };
    return {
      account_id: selectedLoanID || 'manual',
      interest_rate_pct: num(simRate, 6.5),
      monthly_pi_cents: trimInput(simPayment) ? Math.max(0, dollarsToCents(simPayment)) : 0,
      monthly_escrow_cents: trimInput(simEscrow) ? Math.max(0, dollarsToCents(simEscrow)) : 0,
      remaining_months: Math.max(0, Math.round(num(simRemMonths, 360))),
      original_term_months: 360,
      origination_date: trimInput(simOrigDate),
      maturity_date: trimInput(simMatDate),
      monthly_pmi_cents: trimInput(simPMI) ? Math.max(0, dollarsToCents(simPMI)) : 0,
      extra_monthly_cents: trimInput(simExtra) ? Math.max(0, dollarsToCents(simExtra)) : 0,
      closing_cost_pct: num(simClosingPct, 2.5),
      closing_cost_cents: trimInput(simClosingFlat) ? Math.max(0, dollarsToCents(simClosingFlat)) : 0,
      stay_years: Math.max(1, Math.min(40, Math.round(num(simStayYears, 7)))),
      expected_invest_return_pct: num(simInvestReturn, 7.0),
      marginal_tax_rate_pct: num(simTaxRate, 0),
      custom_refi_30_pct: trimInput(simCustom30) ? num(simCustom30, 0) : 0,
      custom_refi_15_pct: trimInput(simCustom15) ? num(simCustom15, 0) : 0
    };
  }

  function applyProfileToForm(p: MortgageProfile) {
    simRate = String(p.interest_rate_pct ?? 6.5);
    simPayment = p.monthly_pi_cents > 0 ? String(Math.round(p.monthly_pi_cents) / 100) : '';
    simEscrow = (p.monthly_escrow_cents ?? 0) > 0 ? String((p.monthly_escrow_cents ?? 0) / 100) : '0';
    simOrigDate = p.origination_date ?? '';
    simMatDate = p.maturity_date ?? '';
    simRemMonths = String(p.remaining_months > 0 ? p.remaining_months : 360);
    simPMI = p.monthly_pmi_cents > 0 ? String(p.monthly_pmi_cents / 100) : '0';
    simStayYears = String(p.stay_years > 0 ? p.stay_years : 7);
    simExtra = String((p.extra_monthly_cents ?? 0) / 100);
    simClosingPct = String(p.closing_cost_pct ?? 2.5);
    simClosingFlat = p.closing_cost_cents > 0 ? String(p.closing_cost_cents / 100) : '';
    simInvestReturn = String(p.expected_invest_return_pct ?? 7.0);
    simTaxRate = String(p.marginal_tax_rate_pct ?? 0);
    simCustom30 = p.custom_refi_30_pct > 0 ? String(p.custom_refi_30_pct) : '';
    simCustom15 = p.custom_refi_15_pct > 0 ? String(p.custom_refi_15_pct) : '';
  }

  function prefillBalancesForLoan(loanID: string) {
    if (!loanID || loanID === 'manual') return;
    const loan = accounts.find((a) => a.id === loanID);
    if (loan) {
      simBalance = String(Math.round(Math.abs(loan.current_balance_cents) / 100));
    }
    const pair = homeEquityPairs.find((p) => p.loan.id === loanID);
    if (pair) {
      simPropValue = String(Math.round(Math.abs(pair.asset.current_balance_cents) / 100));
    } else {
      simPropValue = '0';
    }
  }

  export async function selectLoan(loanID: string) {
    selectedLoanID = loanID;
    prefillBalancesForLoan(loanID);
    try {
      const res = await api.getMortgageProfile(loanID || 'manual');
      profileSaved = res.saved;
      applyProfileToForm(res.profile);
    } catch {
      profileSaved = false;
    }
    void runEvaluate(false);
  }

  async function initEvaluator() {
    if (initializedEvaluator || initializingEvaluator || accounts.length === 0) return;
    initializingEvaluator = true;
    const preferredLoan =
      (requestedLoanID && accounts.some((a) => a.id === requestedLoanID)
        ? requestedLoanID
        : '') ||
      homeEquityPairs[0]?.loan.id ||
      loanAccounts[0]?.id ||
      'manual';
    lastHandledSeq = selectSeq;
    selectedLoanID = preferredLoan;
    prefillBalancesForLoan(preferredLoan);
    try {
      const [profRes, rateRes] = await Promise.allSettled([
        api.getMortgageProfile(preferredLoan),
        api.getMortgageMarketRates(false)
      ]);
      if (profRes.status === 'fulfilled') {
        profileSaved = profRes.value.saved;
        applyProfileToForm(profRes.value.profile);
      }
      if (rateRes.status === 'fulfilled') {
        marketRates = rateRes.value;
      }
    } catch {
      // continue cleanly
    } finally {
      initializingEvaluator = false;
      initializedEvaluator = true;
    }
    void runEvaluate(false);
  }

  $effect(() => {
    if (accounts.length > 0 && !initializedEvaluator && !initializingEvaluator) {
      void initEvaluator();
    }
  });

  $effect(() => {
    if (initializedEvaluator && selectSeq > lastHandledSeq && requestedLoanID) {
      lastHandledSeq = selectSeq;
      void selectLoan(requestedLoanID);
    }
  });

  async function runEvaluate(refreshMarket = false) {
    if (refreshMarket) marketLoading = true;
    evalBusy = true;
    evalError = '';
    try {
      const balCents = Math.max(0, dollarsToCents(simBalance));
      const propCents = Math.max(0, dollarsToCents(simPropValue));
      const ev = await api.evaluateMortgage({
        account_id: selectedLoanID || 'manual',
        balance_cents: balCents,
        property_value_cents: propCents,
        profile: buildProfile(),
        refresh_market: refreshMarket
      });
      evaluation = ev;
      if (ev.market) {
        marketRates = ev.market;
      }
      if (refreshMarket) {
        if (ev.market?.stale) {
          ui.toast.info(ev.market.warning || 'Using cached market rates.');
        } else {
          ui.toast.success('Refreshed Freddie Mac & Treasury rates');
        }
      }
    } catch (err) {
      evalError = err instanceof Error ? err.message : 'Failed to evaluate mortgage';
    } finally {
      evalBusy = false;
      marketLoading = false;
    }
  }

  function scheduleEvaluate() {
    if (!initializedEvaluator) return;
    if (evalTimer) clearTimeout(evalTimer);
    evalTimer = setTimeout(() => {
      void runEvaluate(false);
    }, 220);
  }

  async function handleSaveProfile() {
    saveBusy = true;
    evalError = '';
    try {
      const targetID = selectedLoanID || 'manual';
      const res = await api.saveMortgageProfile(targetID, buildProfile());
      profileSaved = res.saved;
      ui.toast.success('Saved mortgage terms');
      void runEvaluate(false);
    } catch (err) {
      evalError = err instanceof Error ? err.message : 'Failed to save mortgage terms';
    } finally {
      saveBusy = false;
    }
  }

  function formatMonths(m: number): string {
    if (!m || m <= 0) return '—';
    const y = Math.floor(m / 12);
    const rem = m % 12;
    if (y === 0) return `${rem} mo`;
    if (rem === 0) return `${y} yr`;
    return `${y} yr ${rem} mo`;
  }

  function formatDeltaPct(v: number): string {
    if (v === 0) return '0.00%';
    return `${v > 0 ? '+' : ''}${v.toFixed(2)}%`;
  }

  function verdictClasses(verdict: string): string {
    if (verdict === 'refinance') return 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200';
    if (verdict === 'watch') return 'border-amber-500/40 bg-amber-500/10 text-amber-200';
    return 'border-sky-500/35 bg-sky-500/10 text-sky-200';
  }

  function conditionClasses(cond: string): string {
    if (cond === 'favorable') return 'bg-emerald-500/15 text-emerald-300';
    if (cond === 'elevated') return 'bg-rose-500/15 text-rose-300';
    return 'bg-slate-800 text-slate-300';
  }

  function refiCards(ev: MortgageEvaluation): RefiScenario[] {
    const out: RefiScenario[] = [];
    if (ev.refi_30y) out.push(ev.refi_30y);
    if (ev.refi_15y) out.push(ev.refi_15y);
    return out;
  }

  onDestroy(() => {
    if (evalTimer) clearTimeout(evalTimer);
  });
</script>

<div class="min-w-0 space-y-5 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <div class="flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0">
      <h3 class="flex items-center gap-2 text-base font-semibold tracking-tight text-white">
        <Calculator class="h-4 w-4 shrink-0 text-sky-400" />
        Mortgage &amp; Market Evaluator
      </h3>
      <p class="mt-0.5 text-xs text-slate-400">
        Compare your current loan against live Freddie Mac PMMS rates, refinance breakeven, LTV/PMI, and extra-payment vs. investing math.
      </p>
    </div>
    <div class="flex w-full min-w-0 flex-wrap items-center gap-2 sm:w-auto">
      {#if loanAccounts.length > 0}
        <select
          value={selectedLoanID}
          onchange={(e) => selectLoan((e.currentTarget as HTMLSelectElement).value)}
          class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-100 sm:w-auto sm:max-w-[240px]"
          aria-label="Select mortgage account"
        >
          {#each loanAccounts as ln}
            <option value={ln.id}>{ln.name}</option>
          {/each}
          <option value="manual">Manual Scenario</option>
        </select>
      {/if}
      <button
        type="button"
        onclick={() => runEvaluate(true)}
        disabled={marketLoading}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
      >
        <RefreshCw class="h-3.5 w-3.5 {marketLoading ? 'animate-spin' : ''}" />
        Refresh Rates
      </button>
    </div>
  </div>

  <!-- Live Market Benchmark Strip -->
  {#if marketRates && marketRates.rate_30y?.current_pct > 0}
    <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs font-semibold text-white">US Mortgage Market Benchmarks</span>
          <span class="rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase {conditionClasses(marketRates.market_condition)}">
            {marketRates.market_condition}
          </span>
          {#if marketRates.stale}
            <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-medium text-amber-300">Cached</span>
          {/if}
        </div>
        <span class="text-[11px] text-slate-500">
          As of {marketRates.rate_30y.observation_date} · Freddie Mac / FRED
        </span>
      </div>

      <div class="mt-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div class="rounded-lg border border-slate-800/80 bg-slate-900/70 p-3">
          <div class="text-[11px] text-slate-400">30-Year Fixed</div>
          <div class="mt-0.5 flex items-baseline gap-1.5">
            <span class="text-lg font-semibold text-white tabular-nums">{marketRates.rate_30y.current_pct.toFixed(2)}%</span>
            <span class="text-[11px] font-medium tabular-nums {marketRates.rate_30y.change_1w_pct <= 0 ? 'text-emerald-400' : 'text-rose-400'}">
              {formatDeltaPct(marketRates.rate_30y.change_1w_pct)}
            </span>
          </div>
          <div class="mt-0.5 text-[10px] text-slate-500 tabular-nums">
            52w: {marketRates.rate_30y.low_52w_pct.toFixed(2)}%–{marketRates.rate_30y.high_52w_pct.toFixed(2)}%
          </div>
        </div>

        <div class="rounded-lg border border-slate-800/80 bg-slate-900/70 p-3">
          <div class="text-[11px] text-slate-400">15-Year Fixed</div>
          <div class="mt-0.5 flex items-baseline gap-1.5">
            <span class="text-lg font-semibold text-white tabular-nums">{marketRates.rate_15y.current_pct.toFixed(2)}%</span>
            <span class="text-[11px] font-medium tabular-nums {marketRates.rate_15y.change_1w_pct <= 0 ? 'text-emerald-400' : 'text-rose-400'}">
              {formatDeltaPct(marketRates.rate_15y.change_1w_pct)}
            </span>
          </div>
          <div class="mt-0.5 text-[10px] text-slate-500 tabular-nums">
            52w: {marketRates.rate_15y.low_52w_pct.toFixed(2)}%–{marketRates.rate_15y.high_52w_pct.toFixed(2)}%
          </div>
        </div>

        <div class="rounded-lg border border-slate-800/80 bg-slate-900/70 p-3">
          <div class="text-[11px] text-slate-400">10Y Treasury</div>
          <div class="mt-0.5 flex items-baseline gap-1.5">
            <span class="text-lg font-semibold text-white tabular-nums">
              {marketRates.treasury_10y?.current_pct > 0 ? `${marketRates.treasury_10y.current_pct.toFixed(2)}%` : '—'}
            </span>
            {#if marketRates.treasury_10y?.current_pct > 0}
              <span class="text-[11px] font-medium tabular-nums {marketRates.treasury_10y.change_1w_pct <= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                {formatDeltaPct(marketRates.treasury_10y.change_1w_pct)}
              </span>
            {/if}
          </div>
          <div class="mt-0.5 text-[10px] text-slate-500 tabular-nums">
            {marketRates.mortgage_spread_10y > 0 ? `30Y spread: ${marketRates.mortgage_spread_10y.toFixed(2)}%` : 'Macro benchmark'}
          </div>
        </div>

        <div class="flex flex-col justify-between rounded-lg border border-slate-800/80 bg-slate-900/70 p-3">
          <div class="text-[11px] text-slate-400">30Y Rate Trend (52w)</div>
          <div class="mt-1">
            <Sparkline values={rate30History} positive={marketRates.rate_30y.change_1w_pct <= 0} height={30} />
          </div>
        </div>
      </div>

      {#if marketRates.market_summary}
        <p class="mt-2.5 text-xs text-slate-400">{marketRates.market_summary}</p>
      {/if}
      {#if marketRates.warning}
        <p class="mt-1.5 text-[11px] text-amber-300">{marketRates.warning}</p>
      {/if}
    </div>
  {:else if marketRates?.warning}
    <div class="rounded-xl border border-amber-500/35 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
      {marketRates.warning}
    </div>
  {/if}

  <!-- Inputs Grid -->
  <div class="space-y-3">
    <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-4">
      <div>
        <label for="sim-bal" class="mb-1 block text-xs text-slate-400">Loan Balance (100%)</label>
        <MoneyInput id="sim-bal" prefix="$" allowCents={true} bind:value={simBalance} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
      </div>
      <div>
        <label for="sim-rate" class="mb-1 block text-xs text-slate-400">Current APR (%)</label>
        <input id="sim-rate" type="number" step="0.05" min="0" max="30" bind:value={simRate} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
      </div>
      <div>
        <label for="sim-pmt" class="mb-1 block text-xs text-slate-400">Monthly P&amp;I (opt.)</label>
        <MoneyInput id="sim-pmt" prefix="$" allowCents={true} placeholder="Auto from term" bind:value={simPayment} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
      </div>
      <div>
        <label for="sim-rem" class="mb-1 block text-xs text-slate-400">Remaining Months</label>
        <input id="sim-rem" type="number" min="1" max="600" bind:value={simRemMonths} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
      </div>
      <div>
        <label for="sim-prop" class="mb-1 block text-xs text-slate-400">Home Value (100%)</label>
        <MoneyInput id="sim-prop" prefix="$" allowCents={true} bind:value={simPropValue} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
      </div>
      <div>
        <label for="sim-pmi" class="mb-1 block text-xs text-slate-400">Monthly PMI</label>
        <MoneyInput id="sim-pmi" prefix="$" allowCents={true} bind:value={simPMI} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
      </div>
      <div>
        <label for="sim-stay" class="mb-1 block text-xs text-slate-400">Planned Stay (yrs)</label>
        <input id="sim-stay" type="number" min="1" max="40" bind:value={simStayYears} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
      </div>
      <div>
        <label for="sim-extra" class="mb-1 block text-xs text-slate-400">Extra / Month</label>
        <MoneyInput id="sim-extra" prefix="$" allowCents={true} bind:value={simExtra} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2">
      <button
        type="button"
        onclick={() => (showAdvanced = !showAdvanced)}
        class="inline-flex items-center gap-1 text-xs font-medium text-slate-400 hover:text-slate-200"
      >
        <ChevronDown class="h-3.5 w-3.5 transition-transform {showAdvanced ? 'rotate-180' : ''}" />
        Advanced Assumptions &amp; Custom Quotes
      </button>

      <div class="flex items-center gap-2">
        {#if profileSaved}
          <span class="text-[11px] text-emerald-400">Terms saved</span>
        {/if}
        <button
          type="button"
          onclick={handleSaveProfile}
          disabled={saveBusy}
          class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
        >
          <Save class="h-3.5 w-3.5" />
          {saveBusy ? 'Saving...' : 'Save Terms'}
        </button>
      </div>
    </div>

    {#if showAdvanced}
      <div class="grid grid-cols-2 items-end gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3.5 sm:grid-cols-3 lg:grid-cols-6">
        <div>
          <label for="sim-cc-pct" class="mb-1 block text-[11px] text-slate-400">Closing Cost (%)</label>
          <input id="sim-cc-pct" type="number" step="0.1" min="0" max="15" bind:value={simClosingPct} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums" />
        </div>
        <div>
          <label for="sim-cc-flat" class="mb-1 block text-[11px] text-slate-400">Flat Cost (ovr.)</label>
          <MoneyInput id="sim-cc-flat" prefix="$" allowCents={true} placeholder="Optional" bind:value={simClosingFlat} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white" />
        </div>
        <div>
          <label for="sim-inv" class="mb-1 block text-[11px] text-slate-400">Invest Return (%)</label>
          <input id="sim-inv" type="number" step="0.25" min="0" max="30" bind:value={simInvestReturn} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums" />
        </div>
        <div>
          <label for="sim-tax" class="mb-1 block text-[11px] text-slate-400">Tax Rate (% ded.)</label>
          <input id="sim-tax" type="number" step="1" min="0" max="60" bind:value={simTaxRate} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums" />
        </div>
        <div>
          <label for="sim-c30" class="mb-1 block text-[11px] text-slate-400">30Y Quote (% ovr.)</label>
          <input id="sim-c30" type="number" step="0.05" min="0" max="30" placeholder="Market" bind:value={simCustom30} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums" />
        </div>
        <div>
          <label for="sim-c15" class="mb-1 block text-[11px] text-slate-400">15Y Quote (% ovr.)</label>
          <input id="sim-c15" type="number" step="0.05" min="0" max="30" placeholder="Market" bind:value={simCustom15} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums" />
        </div>
        <div>
          <label for="sim-escrow" class="mb-1 block text-[11px] text-slate-400">Monthly Escrow</label>
          <MoneyInput id="sim-escrow" prefix="$" allowCents={true} placeholder="Tax & Ins" bind:value={simEscrow} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white" />
        </div>
        <div class="min-w-0">
          <label for="sim-orig-date" class="mb-1 block text-[11px] text-slate-400">Origination Date</label>
          <input id="sim-orig-date" type="date" bind:value={simOrigDate} oninput={scheduleEvaluate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white" />
        </div>
        <div class="min-w-0">
          <label for="sim-mat-date" class="mb-1 block text-[11px] text-slate-400">Maturity Date</label>
          <input id="sim-mat-date" type="date" bind:value={simMatDate} oninput={scheduleEvaluate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white" />
        </div>
      </div>
    {/if}

    {#if selectedLoanPair && ((selectedLoanPair.asset.ownership_pct ?? 100) < 100 || (selectedLoanPair.loan.ownership_pct ?? 100) < 100)}
      <p class="text-[11px] text-indigo-300">
        Note: Mortgages are evaluated on 100% full loan balance &amp; home value ({selectedLoanPair.asset.name} {selectedLoanPair.asset.ownership_pct ?? 100}% owned, {selectedLoanPair.loan.name} {selectedLoanPair.loan.ownership_pct ?? 100}% owned).
      </p>
    {/if}
  </div>

  {#if evalError}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{evalError}</div>
  {:else if evaluation?.error}
    <div class="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-amber-200">{evaluation.error}</div>
  {:else if evaluation}
    <!-- Verdict & LTV Banner -->
    <div class="rounded-xl border p-4 {verdictClasses(evaluation.verdict)} {evalBusy ? 'opacity-80' : ''}">
      <div class="flex flex-wrap items-start justify-between gap-2">
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <ShieldCheck class="h-4 w-4 shrink-0" />
            <span class="text-sm font-semibold">{evaluation.verdict_title}</span>
            {#if evaluation.target_refi_30_rate_pct > 0}
              <span class="rounded-full bg-slate-950/35 px-2 py-0.5 text-[10px] font-semibold tabular-nums">
                Target 30Y trigger: ≤ {evaluation.target_refi_30_rate_pct.toFixed(2)}%
              </span>
            {/if}
          </div>
          <p class="mt-1 text-xs leading-relaxed opacity-90">{evaluation.verdict_summary}</p>
        </div>
        {#if evaluation.property_value_cents > 0}
          <div class="flex max-w-full flex-wrap items-center gap-1.5 text-[11px] font-semibold tabular-nums">
            <span class="rounded-full bg-slate-950/35 px-2.5 py-1">
              {evaluation.ltv_pct.toFixed(1)}% LTV
            </span>
            {#if evaluation.pmi_removal_eligible}
              <span class="rounded-full bg-emerald-500/25 px-2.5 py-1 text-emerald-100">
                PMI Removal Eligible
              </span>
            {:else if evaluation.principal_to_80_ltv_cents > 0}
              <span class="rounded-full bg-amber-500/20 px-2.5 py-1 text-amber-100">
                {formatMoney(evaluation.principal_to_80_ltv_cents)} to 80% LTV
              </span>
            {/if}
          </div>
        {/if}
      </div>
    </div>

    <!-- Scenario Comparison Cards -->
    <div class="grid gap-3 lg:grid-cols-3">
      <!-- Current Loan -->
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
        <div class="flex items-center justify-between gap-2">
          <div class="text-sm font-semibold text-white">Current Mortgage</div>
          <span class="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-300">Baseline</span>
        </div>
        <div class="mt-2 text-2xl font-semibold tracking-tight text-white tabular-nums">
          {evaluation.current_rate_pct.toFixed(2)}%
        </div>
        <div class="mt-3 space-y-1.5 text-xs">
          <div class="flex justify-between gap-2">
            <span class="text-slate-400">Monthly P&amp;I</span>
            <span class="shrink-0 text-right font-medium text-slate-100 tabular-nums">{formatMoney(evaluation.current_monthly_pi_cents)}</span>
          </div>
          {#if evaluation.current_monthly_pmi_cents > 0}
            <div class="flex justify-between gap-2">
              <span class="text-slate-400">Monthly PMI</span>
              <span class="shrink-0 text-right font-medium text-amber-300 tabular-nums">{formatMoney(evaluation.current_monthly_pmi_cents)}</span>
            </div>
          {/if}
          <div class="flex justify-between gap-2">
            <span class="text-slate-400">Remaining Term</span>
            <span class="shrink-0 text-right font-medium text-slate-200">{formatMonths(evaluation.current_remaining_months)}</span>
          </div>
          <div class="flex justify-between gap-2">
            <span class="text-slate-400">Remaining Interest</span>
            <span class="shrink-0 text-right font-medium text-slate-200 tabular-nums">{formatMoney(evaluation.current_total_interest_cents)}</span>
          </div>
          <div class="flex justify-between gap-2">
            <span class="text-slate-400">Bal. in {evaluation.stay_years} yr</span>
            <span class="shrink-0 text-right font-medium text-slate-300 tabular-nums">{formatMoney(evaluation.current_ending_balance_at_stay_cents)}</span>
          </div>
        </div>
      </div>

      <!-- 30Y & 15Y Refi Scenarios -->
      {#each refiCards(evaluation) as sc}
        <div class="min-w-0 rounded-xl border p-4 {evaluation.recommended_option === sc.label && evaluation.verdict === 'refinance' ? 'border-emerald-500/45 bg-emerald-500/[0.06]' : 'border-slate-800 bg-slate-950/60'}">
          <div class="flex items-center justify-between gap-2">
            <div class="text-sm font-semibold text-white">{sc.label}</div>
            <span class="rounded-full px-2 py-0.5 text-[10px] font-semibold tabular-nums {sc.rate_spread_pct > 0 ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'}">
              {sc.rate_spread_pct > 0 ? `-${sc.rate_spread_pct.toFixed(2)}%` : `+${Math.abs(sc.rate_spread_pct).toFixed(2)}%`}
              {sc.is_custom_rate ? ' Quote' : ''}
            </span>
          </div>
          <div class="mt-2 flex items-baseline gap-2">
            <span class="text-2xl font-semibold tracking-tight text-white tabular-nums">
              {sc.new_rate_pct.toFixed(2)}%
            </span>
            <span class="text-[11px] font-medium tabular-nums {sc.monthly_savings_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
              {sc.monthly_savings_cents >= 0 ? `Saves ${formatMoney(sc.monthly_savings_cents)}/mo` : `+${formatMoney(Math.abs(sc.monthly_savings_cents))}/mo`}
            </span>
          </div>
          <div class="mt-3 space-y-1.5 text-xs">
            <div class="flex justify-between gap-2">
              <span class="text-slate-400">New Monthly P&amp;I</span>
              <span class="shrink-0 text-right font-medium text-slate-100 tabular-nums">{formatMoney(sc.new_monthly_pi_cents)}</span>
            </div>
            <div class="flex justify-between gap-2">
              <span class="text-slate-400">Est. Closing Costs</span>
              <span class="shrink-0 text-right font-medium text-slate-200 tabular-nums">
                {formatMoney(sc.closing_costs_cents)}
                {#if userSharePct < 100}
                  <span class="text-[10px] text-indigo-300"> ({formatMoney(Math.round(sc.closing_costs_cents * (userSharePct / 100)))})</span>
                {/if}
              </span>
            </div>
            <div class="flex justify-between gap-2">
              <span class="text-slate-400">Interest Breakeven</span>
              <span class="shrink-0 text-right font-medium text-slate-200">{sc.interest_breakeven_months > 0 ? formatMonths(sc.interest_breakeven_months) : 'Never'}</span>
            </div>
            <div class="flex justify-between gap-2">
              <span class="text-slate-400">Cash-Flow Breakeven</span>
              <span class="shrink-0 text-right font-medium text-slate-300">{sc.cash_flow_breakeven_months > 0 ? formatMonths(sc.cash_flow_breakeven_months) : '—'}</span>
            </div>
            <div class="flex justify-between gap-2 border-t border-slate-800 pt-1.5">
              <span class="text-slate-300">Net {evaluation.stay_years}-Yr Savings</span>
              <span class="shrink-0 text-right font-semibold tabular-nums {sc.stay_horizon_net_savings_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                {sc.stay_horizon_net_savings_cents >= 0 ? '+' : ''}{formatMoney(sc.stay_horizon_net_savings_cents)}
              </span>
            </div>
            <div class="flex justify-between gap-2">
              <span class="text-slate-400">Lifetime Interest Δ</span>
              <span class="shrink-0 text-right font-medium tabular-nums {sc.lifetime_interest_delta_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                {sc.lifetime_interest_delta_cents >= 0 ? '+' : ''}{formatMoney(sc.lifetime_interest_delta_cents)}
              </span>
            </div>
          </div>
          {#if sc.removes_pmi}
            <div class="mt-2 rounded-md bg-emerald-500/15 px-2 py-1 text-[10px] font-medium text-emerald-300">
              Includes dropping PMI (LTV ≤ 80%)
            </div>
          {/if}
        </div>
      {/each}
    </div>

    <!-- Payoff Acceleration vs. Investing -->
    <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          {#if evaluation.payoff_vs_invest.verdict === 'invest'}
            <TrendingUp class="h-4 w-4 text-sky-400" />
          {:else if evaluation.payoff_vs_invest.verdict === 'paydown'}
            <TrendingDown class="h-4 w-4 text-emerald-400" />
          {:else}
            <Calculator class="h-4 w-4 text-slate-400" />
          {/if}
          <h4 class="text-sm font-semibold text-white">Extra Payment vs. Investing</h4>
        </div>
        <span class="rounded-full px-2.5 py-0.5 text-[10px] font-semibold uppercase {evaluation.payoff_vs_invest.verdict === 'invest' ? 'bg-sky-500/15 text-sky-300' : evaluation.payoff_vs_invest.verdict === 'paydown' ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-300'}">
          {evaluation.payoff_vs_invest.verdict === 'invest' ? 'Favor Investing' : evaluation.payoff_vs_invest.verdict === 'paydown' ? 'Favor Paydown' : 'Balanced'}
        </span>
      </div>
      <p class="mt-1 text-xs text-slate-400">{evaluation.payoff_vs_invest.summary}</p>

      <div class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div class="rounded-lg bg-slate-900/80 p-3">
          <div class="text-[11px] text-slate-400">Current Payoff</div>
          <div class="mt-0.5 text-sm font-semibold text-white">{formatMonths(evaluation.payoff_vs_invest.base_months)}</div>
        </div>
        <div class="rounded-lg bg-slate-900/80 p-3">
          <div class="text-[11px] text-slate-400">With Extra</div>
          <div class="mt-0.5 text-sm font-semibold text-sky-300">{formatMonths(evaluation.payoff_vs_invest.accel_months)}</div>
        </div>
        <div class="rounded-lg bg-slate-900/80 p-3">
          <div class="text-[11px] text-slate-400">Time Saved</div>
          <div class="mt-0.5 text-sm font-semibold text-emerald-400">{formatMonths(evaluation.payoff_vs_invest.months_saved)}</div>
        </div>
        <div class="rounded-lg bg-slate-900/80 p-3">
          <div class="text-[11px] text-slate-400">Interest Saved (Full)</div>
          <div class="mt-0.5 text-sm font-semibold text-emerald-400 tabular-nums">{formatMoney(evaluation.payoff_vs_invest.interest_saved_cents)}</div>
        </div>
      </div>

      <div class="mt-3 grid gap-3 sm:grid-cols-2">
        <div class="min-w-0 rounded-lg border border-slate-800/80 bg-slate-900/60 p-3 text-xs">
          <div class="flex justify-between gap-2">
            <span class="text-slate-400">Paydown ({evaluation.payoff_vs_invest.effective_mortgage_apr_pct.toFixed(2)}% eff. APR)</span>
            <span class="shrink-0 text-right font-semibold text-emerald-400 tabular-nums">{formatMoney(evaluation.payoff_vs_invest.extra_principal_interest_saved_horizon_cents)}</span>
          </div>
          <div class="mt-1 text-[11px] text-slate-500">
            Interest avoided over {formatMonths(evaluation.payoff_vs_invest.horizon_months)} (guaranteed, after-tax).
          </div>
        </div>
        <div class="min-w-0 rounded-lg border border-slate-800/80 bg-slate-900/60 p-3 text-xs">
          <div class="flex justify-between gap-2">
            <span class="text-slate-400">Invest ({evaluation.payoff_vs_invest.expected_invest_return_pct.toFixed(2)}% est. return)</span>
            <span class="shrink-0 text-right font-semibold text-sky-300 tabular-nums">{formatMoney(evaluation.payoff_vs_invest.invest_projected_gain_horizon_cents)}</span>
          </div>
          <div class="mt-1 text-[11px] text-slate-500">
            Projected investment gain over {formatMonths(evaluation.payoff_vs_invest.horizon_months)} (pre-tax, market risk).
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>
