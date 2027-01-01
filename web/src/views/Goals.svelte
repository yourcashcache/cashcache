<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Home,
    Pencil,
    Plus,
    Target,
    Trash2
  } from '@lucide/svelte';
  import Modal from '../components/Modal.svelte';
  import MoneyInput from '../components/MoneyInput.svelte';
  import MortgageEvaluator, { type HomeEquityPair } from '../components/MortgageEvaluator.svelte';
  import RetirementPlanner from '../components/RetirementPlanner.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { dollarsToCents, formatMoney } from '../lib/format';
  import type { Account, Goal } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    initialTab = 'goals',
    initialFocus = '',
    focusSeq = 0
  }: {
    initialTab?: 'goals' | 'retirement';
    initialFocus?: string;
    focusSeq?: number;
  } = $props();

  let activeSubTab = $state<'goals' | 'retirement'>('goals');
  $effect(() => {
    activeSubTab = initialTab === 'retirement' ? 'retirement' : 'goals';
  });

  function setSubTab(tab: 'goals' | 'retirement') {
    activeSubTab = tab;
    try {
      const url = tab === 'retirement' ? '/goals?tab=retirement' : '/goals';
      const st = (window.history.state as Record<string, unknown> | null) ?? {};
      window.history.replaceState({ ...st, tab: 'goals' }, '', url);
    } catch {
      // ignore history errors
    }
  }

  let goals = $state<Goal[]>([]);
  let accounts = $state<Account[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');

  let evalLoanRequest = $state('');
  let evalLoanSeq = $state(0);

  let showModal = $state(false);
  let editGoal = $state<Goal | null>(null);
  let gName = $state('');
  let gTarget = $state('5000.00');
  let gCurrent = $state('0.00');
  let gDate = $state('');
  let gAccountID = $state('');
  let gNotes = $state('');
  let gBusy = $state(false);

  let homeEquityPairs = $derived.by((): HomeEquityPair[] => {
    const byID = new Map(accounts.map((a) => [a.id, a]));
    return accounts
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

  async function load() {
    const cachedGoals = getCachedApi<{ goals: Goal[] }>('/goals');
    const cachedAccs = getCachedApi<{ accounts: Account[] }>('/accounts');
    if (cachedGoals && cachedAccs) {
      goals = cachedGoals.goals;
      accounts = cachedAccs.accounts;
      loading = false;
    } else {
      loading = true;
    }
    error = '';
    try {
      const [gRes, aRes] = await Promise.all([api.listGoals(), api.listAccounts()]);
      goals = gRes.goals;
      accounts = aRes.accounts;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load goals';
    } finally {
      loading = false;
    }
  }

  function openNew() {
    editGoal = null;
    gName = '';
    gTarget = '5000.00';
    gCurrent = '0.00';
    gDate = '';
    gAccountID = '';
    gNotes = '';
    showModal = true;
  }

  function openEdit(g: Goal) {
    editGoal = g;
    gName = g.name;
    gTarget = (g.target_cents / 100).toFixed(2);
    gCurrent = (g.current_cents / 100).toFixed(2);
    gDate = g.target_date ?? '';
    gAccountID = g.account_id ?? '';
    gNotes = g.notes ?? '';
    showModal = true;
  }

  async function handleSave(e: Event) {
    e.preventDefault();
    gBusy = true;
    error = '';
    notice = '';
    const body = {
      name: gName.trim(),
      target_cents: dollarsToCents(gTarget),
      current_cents: dollarsToCents(gCurrent),
      target_date: gDate.trim(),
      account_id: gAccountID,
      notes: gNotes.trim()
    };
    try {
      if (editGoal) {
        await api.updateGoal(editGoal.id, body);
        notice = `Updated goal "${body.name}".`;
      } else {
        await api.createGoal(body);
        notice = `Created goal "${body.name}".`;
      }
      showModal = false;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save goal';
    } finally {
      gBusy = false;
    }
  }

  async function addContribution(g: Goal, amountCents: number) {
    error = '';
    try {
      await api.updateGoal(g.id, { current_cents: g.current_cents + amountCents });
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update goal';
    }
  }

  async function handleDelete(g: Goal) {
    const ok = await ui.confirmDialog({
      title: 'Delete goal',
      message: `Delete goal "${g.name}"?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteGoal(g.id);
      ui.toast.success(`Deleted "${g.name}"`);
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete goal';
    }
  }

  onMount(load);
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold tracking-tight text-white">Goals &amp; Planning</h2>
      <p class="text-sm text-slate-400">Savings targets, home equity, mortgage evaluator &amp; retirement projections</p>
    </div>
    {#if activeSubTab === 'goals'}
      <button
        onclick={openNew}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400 active:scale-[0.98]"
      >
        <Plus class="h-4 w-4" />
        New Goal
      </button>
    {/if}
  </div>

  <!-- Sub-tab Navigation -->
  <div class="inline-flex w-full overflow-x-auto rounded-xl border border-slate-800 bg-slate-900/90 p-1 sm:w-auto">
    <button
      type="button"
      onclick={() => setSubTab('goals')}
      class="flex-1 whitespace-nowrap rounded-lg px-4 py-1.5 text-xs font-semibold transition sm:flex-none {activeSubTab === 'goals'
        ? 'bg-emerald-500 text-slate-950 shadow-sm'
        : 'text-slate-400 hover:text-white'}"
    >
      Goals &amp; Equity
    </button>
    <button
      type="button"
      onclick={() => setSubTab('retirement')}
      class="flex-1 whitespace-nowrap rounded-lg px-4 py-1.5 text-xs font-semibold transition sm:flex-none {activeSubTab === 'retirement'
        ? 'bg-emerald-500 text-slate-950 shadow-sm'
        : 'text-slate-400 hover:text-white'}"
    >
      Retirement &amp; Tax
    </button>
  </div>

  {#if activeSubTab === 'retirement'}
    <RetirementPlanner
      {initialFocus}
      {focusSeq}
      onOpenMortgageEvaluator={(loanID) => {
        setSubTab('goals');
        if (loanID) {
          evalLoanRequest = loanID;
          evalLoanSeq++;
        }
      }}
    />
  {:else}
  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  {#if loading && goals.length === 0}
    <div class="h-32 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if goals.length === 0}
    <div class="rounded-2xl border border-dashed border-slate-700 bg-slate-900/40 p-10 text-center">
      <Target class="mx-auto mb-2 h-6 w-6 text-slate-500" />
      <p class="text-sm text-slate-300">No savings goals yet.</p>
      <p class="mt-1 text-xs text-slate-500">Create goals for Emergency Fund, Property Taxes, Vacation, or Home Maintenance.</p>
    </div>
  {:else}
    <div class="grid gap-4 md:grid-cols-2">
      {#each goals as g}
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="truncate text-base font-semibold text-white">{g.name}</div>
              <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
                {#if g.account_name}
                  <span>Linked: {g.account_name}</span>
                {:else}
                  <span>Manual sinking fund</span>
                {/if}
                {#if g.target_date}
                  <span>· Target {g.target_date}</span>
                {/if}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button onclick={() => openEdit(g)} class="rounded p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white" title="Edit goal">
                <Pencil class="h-3.5 w-3.5" />
              </button>
              <button onclick={() => handleDelete(g)} class="rounded p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400" title="Delete goal">
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          <div class="mt-4 flex items-baseline justify-between gap-2">
            <span class="text-lg font-semibold text-emerald-400 tabular-nums">{formatMoney(g.effective_cents)}</span>
            <span class="text-xs text-slate-400 tabular-nums">of {formatMoney(g.target_cents)} ({g.progress_pct}%)</span>
          </div>
          <div class="mt-2 h-2 w-full overflow-hidden rounded-full bg-slate-800">
            <div class="h-full rounded-full bg-emerald-500 transition-all" style="width: {Math.min(g.progress_pct, 100)}%"></div>
          </div>

          <div class="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
            <div class="tabular-nums">
              {#if g.remaining_cents > 0}
                Remaining: {formatMoney(g.remaining_cents)}
                {#if g.monthly_needed_cents}
                  <span class="text-sky-300"> · {formatMoney(g.monthly_needed_cents)}/mo needed</span>
                {/if}
              {:else}
                <span class="font-medium text-emerald-400">Goal reached!</span>
              {/if}
            </div>
            {#if !g.account_id}
              <div class="flex gap-1.5">
                <button onclick={() => addContribution(g, 10000)} class="rounded border border-slate-700 px-2 py-0.5 text-[11px] text-slate-200 hover:bg-slate-800">+$100</button>
                <button onclick={() => addContribution(g, 50000)} class="rounded border border-slate-700 px-2 py-0.5 text-[11px] text-slate-200 hover:bg-slate-800">+$500</button>
              </div>
            {/if}
          </div>
          {#if g.notes}
            <p class="mt-2 text-xs text-slate-500">{g.notes}</p>
          {/if}
        </div>
      {/each}
    </div>
  {/if}

  <!-- Home Equity Summary -->
  {#if homeEquityPairs.length > 0}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <h3 class="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
        <Home class="h-4 w-4 text-indigo-400" />
        Linked Real Estate &amp; Home Equity
      </h3>
      <div class="grid gap-3 lg:grid-cols-2">
        {#each homeEquityPairs as pair}
          <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="min-w-0">
                <div class="truncate text-sm font-semibold text-white">{pair.asset.name}</div>
                <div class="truncate text-[11px] text-slate-500">
                  {pair.asset.ownership_pct ?? 100}% owned · {pair.loan.name} ({pair.loan.ownership_pct ?? 100}%)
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
            <div class="mt-2.5 h-2 w-full overflow-hidden rounded-full bg-rose-500/35">
              <div
                class="h-full rounded-full bg-emerald-500 transition-all"
                style="width: {pair.equityPct}%"
              ></div>
            </div>
            <div class="mt-2.5 grid grid-cols-1 gap-2 text-xs sm:grid-cols-3">
              <div class="min-w-0">
                <div class="truncate text-slate-500">Your Value</div>
                <div class="truncate font-semibold text-slate-200 tabular-nums">{formatMoney(pair.assetEff)}</div>
              </div>
              <div class="min-w-0">
                <div class="truncate text-slate-500">Your Mortgage</div>
                <div class="truncate font-semibold text-rose-300 tabular-nums">{formatMoney(pair.loanEff)}</div>
              </div>
              <div class="min-w-0">
                <div class="truncate text-slate-500">Net Equity</div>
                <div class="truncate font-semibold {pair.equity >= 0 ? 'text-emerald-400' : 'text-rose-400'} tabular-nums">{formatMoney(pair.equity)}</div>
              </div>
            </div>
            {#if pair.ownershipMismatch}
              <div class="mt-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-200">
                Ownership % differs between {pair.asset.name} ({pair.asset.ownership_pct ?? 100}%) and {pair.loan.name} ({pair.loan.ownership_pct ?? 100}%).
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}

  <!-- Mortgage & Market Evaluator -->
  <MortgageEvaluator
    {accounts}
    {homeEquityPairs}
    selectedLoanID={evalLoanRequest}
    selectSeq={evalLoanSeq}
  />
  {/if}
</div>

{#if showModal}
  <Modal open={true} onClose={() => (showModal = false)} title={editGoal ? 'Edit Goal' : 'New Goal'} maxWidth="md" closeLabel="Close goal modal">
      <form onsubmit={handleSave} class="space-y-4">
        <div>
          <label for="g-name" class="mb-1 block text-xs text-slate-300">Goal Name</label>
          <input id="g-name" required bind:value={gName} placeholder="Emergency Fund, Vacation..." class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="g-target" class="mb-1 block text-xs text-slate-300">Target</label>
            <MoneyInput id="g-target" required prefix="$" allowCents={true} bind:value={gTarget} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div>
            <label for="g-curr" class="mb-1 block text-xs text-slate-300">Saved So Far</label>
            <MoneyInput id="g-curr" prefix="$" allowCents={true} disabled={Boolean(gAccountID)} bind:value={gCurrent} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white disabled:opacity-50" />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="g-date" class="mb-1 block text-xs text-slate-300">Target Date (optional)</label>
            <input id="g-date" type="date" bind:value={gDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="g-acc" class="mb-1 block text-xs text-slate-300">Link Account (optional)</label>
            <select id="g-acc" bind:value={gAccountID} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="">Manual progress</option>
              {#each accounts as acc}
                <option value={acc.id}>{acc.name}</option>
              {/each}
            </select>
          </div>
        </div>
        <div>
          <label for="g-notes" class="mb-1 block text-xs text-slate-300">Notes (optional)</label>
          <input id="g-notes" bind:value={gNotes} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showModal = false)} class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" disabled={gBusy} class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 disabled:opacity-60">
            {gBusy ? 'Saving...' : editGoal ? 'Save' : 'Create'}
          </button>
        </div>
      </form>
  </Modal>
{/if}
