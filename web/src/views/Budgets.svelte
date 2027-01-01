<script lang="ts">
  import { onMount } from 'svelte';
  import CategoryPacksModal from '../components/CategoryPacksModal.svelte';
  import Modal from '../components/Modal.svelte';
  import MoneyInput from '../components/MoneyInput.svelte';
  import { ChevronDown, ChevronLeft, ChevronRight, Pencil, Plus, RotateCcw, Sparkles } from '@lucide/svelte';
  import { api, getCachedApi } from '../lib/api';
  import { dollarsToCents, formatMoney, safeHexColor } from '../lib/format';
  import type { BudgetCategoryView, CategoryGroup, MonthlyBudgetSummary } from '../lib/types';

  let {
    onFilterTransactions
  }: {
    onFilterTransactions: (categoryID: string, month: string, categoryName?: string) => void;
  } = $props();

  let month = $state(new Date().toISOString().slice(0, 7));
  let data = $state<MonthlyBudgetSummary | null>(null);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let autofillBusy = $state(false);
  let collapsedGroups = $state<Record<string, boolean>>({});

  function toggleGroup(id: string) {
    collapsedGroups = { ...collapsedGroups, [id]: !collapsedGroups[id] };
  }

  let editingCatID = $state<string | null>(null);
  let editingValue = $state('');

  let rolloverModal = $state<BudgetCategoryView | null>(null);
  let rolloverOverride = $state('0.00');
  let rolloverEnabled = $state(false);
  let rolloverAllowNeg = $state(true);
  let rolloverCadence = $state<'monthly' | 'quarterly' | 'annual'>('monthly');
  let rolloverSinkTarget = $state('');
  let rolloverSinkDate = $state('');

  let showAddCat = $state(false);
  let showPacks = $state(false);
  let categoryGroupsForPacks = $derived<CategoryGroup[]>(
    (data?.groups ?? []).map((g) => ({
      id: g.id,
      name: g.name,
      kind: g.kind,
      sort_order: 0,
      categories: g.categories.map((c) => c.category)
    }))
  );
  let newCatGroupID = $state('');
  let newCatName = $state('');
  let newCatColor = $state('#10b981');
  let newCatRollover = $state(false);
  let newGroupName = $state('');
  let newGroupKind = $state<'expense' | 'income' | 'transfer'>('expense');
  let showAddGroup = $state(false);

  let editCat = $state<BudgetCategoryView | null>(null);
  let editCatName = $state('');
  let editCatColor = $state('#10b981');
  let editCatGroupID = $state('');
  let editCatRollover = $state(false);
  let editCatArchived = $state(false);

  let paceInfo = $derived.by(() => {
    const now = new Date();
    const curMonth = now.toISOString().slice(0, 7);
    if (month !== curMonth) return null;
    const day = now.getUTCDate();
    const totalDays = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 0)).getUTCDate();
    return { day, totalDays, pct: Math.round((day / totalDays) * 100) };
  });

  async function load() {
    const cached = getCachedApi<MonthlyBudgetSummary>(`/budgets?month=${encodeURIComponent(month)}`);
    if (cached) {
      data = cached;
      if (!newCatGroupID && cached.groups.length > 0) {
        const exp = cached.groups.find((g) => g.kind === 'expense') ?? cached.groups[0];
        newCatGroupID = exp.id;
      }
      loading = false;
    } else {
      loading = true;
    }
    error = '';
    try {
      data = await api.getBudgets(month);
      if (!newCatGroupID && data.groups.length > 0) {
        const exp = data.groups.find((g) => g.kind === 'expense') ?? data.groups[0];
        newCatGroupID = exp.id;
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load budgets';
    } finally {
      loading = false;
    }
  }

  function shiftMonth(delta: number) {
    const [y, m] = month.split('-').map(Number);
    const d = new Date(Date.UTC(y, m - 1 + delta, 1));
    month = d.toISOString().slice(0, 7);
    void load();
  }

  function startEdit(item: BudgetCategoryView) {
    editingCatID = item.category.id;
    editingValue = (item.budgeted_cents / 100).toFixed(2);
  }

  async function saveEdit(item: BudgetCategoryView) {
    const cents = Math.max(0, dollarsToCents(editingValue));
    editingCatID = null;
    try {
      await api.upsertBudget(item.category.id, month, {
        budgeted_cents: cents,
        rollover_override_cents: item.rollover_override_cents ?? null
      });
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save budget';
    }
  }

  function openRollover(item: BudgetCategoryView) {
    rolloverModal = item;
    rolloverEnabled = item.category.rollover_enabled;
    rolloverAllowNeg = item.category.rollover_allow_negative;
    rolloverCadence = item.category.budget_cadence || 'monthly';
    rolloverSinkTarget =
      item.category.sinking_target_cents && item.category.sinking_target_cents > 0
        ? (item.category.sinking_target_cents / 100).toFixed(2)
        : '';
    rolloverSinkDate = item.category.sinking_target_date ?? '';
    rolloverOverride = (item.rollover_in_cents / 100).toFixed(2);
  }

  async function saveRollover(clearOverride: boolean) {
    if (!rolloverModal) return;
    try {
      const targetCents = rolloverSinkTarget.trim() ? Math.max(0, dollarsToCents(rolloverSinkTarget)) : 0;
      await api.updateCategory(rolloverModal.category.id, {
        rollover_enabled: rolloverEnabled,
        rollover_allow_negative: rolloverAllowNeg,
        budget_cadence: rolloverCadence,
        sinking_target_cents: targetCents > 0 ? targetCents : undefined,
        sinking_target_date: rolloverSinkDate.trim() || undefined,
        clear_sinking_target: targetCents <= 0
      });
      if (clearOverride) {
        await api.upsertBudget(rolloverModal.category.id, month, {
          budgeted_cents: rolloverModal.budgeted_cents,
          clear_rollover_override: true
        });
      } else {
        await api.upsertBudget(rolloverModal.category.id, month, {
          budgeted_cents: rolloverModal.budgeted_cents,
          rollover_override_cents: dollarsToCents(rolloverOverride)
        });
      }
      rolloverModal = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update rollover';
    }
  }

  async function applySuggestedMonthly(item: BudgetCategoryView) {
    if (!item.suggested_monthly_cents || item.suggested_monthly_cents <= 0) return;
    try {
      await api.upsertBudget(item.category.id, month, {
        budgeted_cents: item.suggested_monthly_cents,
        rollover_override_cents: item.rollover_override_cents ?? null
      });
      rolloverModal = null;
      notice = `Set ${item.category.name} monthly target to ${formatMoney(item.suggested_monthly_cents)}.`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to apply suggested target';
    }
  }

  async function handleCreateCategory(e: Event) {
    e.preventDefault();
    try {
      await api.createCategory({
        group_id: newCatGroupID,
        name: newCatName,
        color: newCatColor,
        rollover_enabled: newCatRollover
      });
      showAddCat = false;
      newCatName = '';
      newCatRollover = false;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create category';
    }
  }

  async function handleCreateGroup(e: Event) {
    e.preventDefault();
    if (!newGroupName.trim()) return;
    try {
      const g = await api.createCategoryGroup({ name: newGroupName.trim(), kind: newGroupKind });
      showAddGroup = false;
      newGroupName = '';
      newCatGroupID = g.id;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create group';
    }
  }

  function openEditCat(item: BudgetCategoryView) {
    editCat = item;
    editCatName = item.category.name;
    editCatColor = item.category.color || '#10b981';
    editCatGroupID = item.category.group_id;
    editCatRollover = item.category.rollover_enabled;
    editCatArchived = item.category.is_archived;
  }

  async function handleSaveEditCat(e: Event) {
    e.preventDefault();
    if (!editCat) return;
    try {
      await api.updateCategory(editCat.category.id, {
        group_id: editCatGroupID,
        name: editCatName.trim(),
        color: editCatColor,
        rollover_enabled: editCatRollover,
        is_archived: editCatArchived
      });
      editCat = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update category';
    }
  }

  async function handleAutofill() {
    autofillBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.autofillBudgets(month, 3, false);
      notice = res.updated > 0
        ? `Auto-filled ${res.updated} budget target${res.updated === 1 ? '' : 's'} from your 3-month average spend.`
        : 'No unbudgeted expense categories with prior 3-month spend found.';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Auto-fill failed';
    } finally {
      autofillBusy = false;
    }
  }

  function barColor(pct: number, isIncome: boolean): string {
    if (isIncome) return 'bg-emerald-500';
    if (pct > 100) return 'bg-rose-500';
    if (pct >= 85) return 'bg-amber-400';
    return 'bg-emerald-500';
  }

  onMount(load);
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <h2 class="text-2xl font-semibold text-white">Budgets</h2>
      <div class="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 p-1">
        <button onclick={() => shiftMonth(-1)} class="rounded p-1 text-slate-300 hover:bg-slate-800" aria-label="Previous month">
          <ChevronLeft class="h-4 w-4" />
        </button>
        <span class="min-w-[5.25rem] text-center text-sm font-medium text-white tabular-nums">{month}</span>
        <button onclick={() => shiftMonth(1)} class="rounded p-1 text-slate-300 hover:bg-slate-800" aria-label="Next month">
          <ChevronRight class="h-4 w-4" />
        </button>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      {#if paceInfo}
        <span class="rounded-full border border-sky-500/30 bg-sky-500/10 px-2.5 py-1 text-xs font-medium text-sky-300 tabular-nums">
          Day {paceInfo.day}/{paceInfo.totalDays} · {paceInfo.pct}% of month
        </span>
      {/if}
      <button
        onclick={handleAutofill}
        disabled={autofillBusy}
        class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-xs font-medium text-sky-200 hover:bg-sky-500/20 disabled:opacity-60"
        title="Fill unbudgeted categories from your prior 3-month average spending"
      >
        <Sparkles class="h-3.5 w-3.5" />
        {autofillBusy ? 'Filling...' : 'Auto-Fill (3M Avg)'}
      </button>
      <button
        onclick={() => (showPacks = true)}
        class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-xs font-medium text-emerald-200 hover:bg-emerald-500/20"
      >
        <Sparkles class="h-3.5 w-3.5" />
        Suggested Packs
      </button>
      <button
        onclick={() => (showAddCat = true)}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-4 w-4" />
        Category
      </button>
    </div>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  {#if loading && !data}
    <div class="h-32 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if data}
    <!-- KPI Summary Strip -->
    <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
      <div class="col-span-2 min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4 sm:col-span-1">
        <div class="text-xs text-slate-400">Planned Income</div>
        <div class="mt-1 truncate text-base font-semibold text-emerald-400 tabular-nums sm:text-lg">{formatMoney(data.planned_income_cents)}</div>
        <div class="truncate text-[11px] text-slate-500">Actual: {formatMoney(data.actual_income_cents)}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Budgeted</div>
        <div class="mt-1 truncate text-base font-semibold text-white tabular-nums sm:text-lg">{formatMoney(data.total_budgeted_cents)}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Rollover In</div>
        <div class="mt-1 truncate text-base font-semibold tabular-nums sm:text-lg {data.total_rollover_in_cents >= 0 ? 'text-sky-300' : 'text-rose-300'}">
          {formatMoney(data.total_rollover_in_cents)}
        </div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Spent</div>
        <div class="mt-1 truncate text-base font-semibold text-rose-300 tabular-nums sm:text-lg">{formatMoney(data.total_spent_cents)}</div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Remaining</div>
        <div class="mt-1 truncate text-base font-semibold tabular-nums sm:text-lg {data.total_available_cents >= 0 ? 'text-emerald-300' : 'text-rose-400'}">
          {formatMoney(data.total_available_cents)}
        </div>
      </div>
    </div>

    {#if data.uncategorized_spent_cents > 0}
      <button
        onclick={() => onFilterTransactions('uncategorized', month, 'Uncategorized')}
        class="flex w-full items-center justify-between gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-left text-xs text-amber-200 hover:bg-amber-500/15"
      >
        <span class="min-w-0">Uncategorized spending this month: <strong>{formatMoney(data.uncategorized_spent_cents)}</strong></span>
        <span class="shrink-0 whitespace-nowrap underline">Categorize →</span>
      </button>
    {/if}

    <!-- Category Groups -->
    <div class="space-y-5">
      {#each data.groups as grp}
        <div class="rounded-2xl border border-slate-800 bg-slate-900/80">
          <button
            type="button"
            onclick={() => toggleGroup(grp.id)}
            class="flex w-full flex-wrap items-center justify-between gap-2 px-5 py-3 text-left transition hover:bg-slate-800/30 {collapsedGroups[grp.id] ? 'rounded-2xl' : 'border-b border-slate-800 rounded-t-2xl'}"
            aria-expanded={!collapsedGroups[grp.id]}
          >
            <h3 class="flex min-w-0 items-center gap-2 text-sm font-semibold text-white">
              <ChevronDown class="h-4 w-4 shrink-0 text-slate-400 transition-transform duration-150 {collapsedGroups[grp.id] ? '-rotate-90' : ''}" />
              <span class="truncate">{grp.name}</span>
              <span class="shrink-0 text-[11px] font-normal uppercase text-slate-500">{grp.kind}</span>
            </h3>
            <div class="text-xs text-slate-400 tabular-nums">
              Budgeted {formatMoney(grp.budgeted_cents)} · {grp.kind === 'income' ? 'Received' : 'Spent'} {formatMoney(grp.spent_cents)} ·
              <span class="{grp.available_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                Left {formatMoney(grp.available_cents)}
              </span>
            </div>
          </button>

          {#if !collapsedGroups[grp.id]}
          <!-- Mobile Stacked Rows -->
          <div class="divide-y divide-slate-800/60 px-4 py-1 sm:hidden">
            {#each grp.categories as item}
              <div class="space-y-2 py-3">
                <div class="flex items-center justify-between gap-2">
                  <div class="flex min-w-0 items-center gap-2">
                    <span class="h-2.5 w-2.5 shrink-0 rounded-full" style:background-color={safeHexColor(item.category.color)}></span>
                    <button
                      onclick={() => onFilterTransactions(item.category.id, month, item.category.name)}
                      class="truncate text-sm font-medium text-slate-100 hover:text-emerald-300"
                    >
                      {item.category.name}
                    </button>
                    {#if item.category.rollover_enabled}
                      <button
                        onclick={() => openRollover(item)}
                        class="inline-flex shrink-0 items-center gap-0.5 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] text-sky-300"
                        title="Configure rollover"
                      >
                        <RotateCcw class="h-2.5 w-2.5" /> R
                      </button>
                    {/if}
                    <button
                      onclick={() => openEditCat(item)}
                      class="shrink-0 rounded p-0.5 text-slate-500 hover:bg-slate-800 hover:text-white"
                      title="Edit category"
                    >
                      <Pencil class="h-3 w-3" />
                    </button>
                    {#if paceInfo && grp.kind === 'expense' && item.budgeted_cents > 0 && item.progress_pct > paceInfo.pct + 12}
                      <span class="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">Fast</span>
                    {/if}
                  </div>
                  <div class="shrink-0 text-sm font-semibold whitespace-nowrap tabular-nums {item.available_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                    {formatMoney(item.available_cents)}
                  </div>
                </div>
                <div class="relative h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                  <div
                    class="h-full rounded-full transition-all {barColor(item.progress_pct, grp.kind === 'income')}"
                    style="width: {Math.min(Math.max(item.progress_pct, 0), 100)}%"
                  ></div>
                  {#if paceInfo && grp.kind === 'expense'}
                    <div class="pace-marker absolute top-0 bottom-0 w-0.5" style="left: {paceInfo.pct}%"></div>
                  {/if}
                </div>
                <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400 tabular-nums">
                  <div class="flex items-center gap-2">
                    {#if editingCatID === item.category.id}
                      <MoneyInput
                        bind:value={editingValue}
                        allowCents={true}
                        ariaLabel="Budgeted amount for {item.category.name}"
                        onblur={() => saveEdit(item)}
                        onkeydown={(e) => {
                          if (e.key === 'Enter') saveEdit(item);
                          if (e.key === 'Escape') editingCatID = null;
                        }}
                        class="w-24 rounded border border-emerald-500 bg-slate-950 px-2 py-0.5 text-xs text-white outline-none"
                      />
                    {:else}
                      <button onclick={() => startEdit(item)} class="rounded bg-slate-800/70 px-1.5 py-0.5 text-slate-200">
                        Target {formatMoney(item.budgeted_cents)}{#if item.inherited_budget}*{/if}
                      </button>
                    {/if}
                    <button
                      onclick={() => openRollover(item)}
                      class="rounded px-1.5 py-0.5 {item.rollover_in_cents > 0 ? 'text-sky-300' : item.rollover_in_cents < 0 ? 'text-rose-300' : 'text-slate-500'}"
                    >
                      Roll {formatMoney(item.rollover_in_cents)}
                    </button>
                  </div>
                  <span>{grp.kind === 'income' ? 'Received' : 'Spent'} {formatMoney(item.spent_cents)}</span>
                </div>
              </div>
            {/each}
          </div>

          <!-- Tablet / Desktop Table -->
          <div class="hidden overflow-x-auto sm:block">
            <table class="w-full min-w-[640px] text-left text-sm">
              <thead class="border-b border-slate-800/70 text-[11px] text-slate-400">
                <tr>
                  <th class="py-2.5 pr-4 pl-5 font-medium whitespace-nowrap">Category</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">Budgeted</th>
                  <th class="hidden px-4 py-2.5 text-right font-medium whitespace-nowrap md:table-cell">Rollover</th>
                  <th class="px-4 py-2.5 text-right font-medium whitespace-nowrap">{grp.kind === 'income' ? 'Received' : 'Spent'}</th>
                  <th class="py-2.5 pr-5 pl-4 text-right font-medium whitespace-nowrap">Remaining</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/60">
                {#each grp.categories as item}
                  <tr class="hover:bg-slate-800/25">
                    <td class="py-3 pr-4 pl-5">
                      <div class="flex items-center gap-2">
                        <span class="h-2.5 w-2.5 shrink-0 rounded-full" style:background-color={safeHexColor(item.category.color)}></span>
                        <button
                          onclick={() => onFilterTransactions(item.category.id, month, item.category.name)}
                          class="font-medium text-slate-100 hover:text-emerald-300 hover:underline"
                        >
                          {item.category.name}
                        </button>
                        {#if item.category.rollover_enabled}
                          <button
                            onclick={() => openRollover(item)}
                            class="inline-flex shrink-0 items-center gap-0.5 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] text-sky-300 hover:bg-sky-500/25"
                            title="Configure rollover & sinking fund"
                          >
                            <RotateCcw class="h-2.5 w-2.5" /> R
                          </button>
                        {/if}
                        {#if item.category.sinking_target_cents && item.category.sinking_target_cents > 0}
                          <button
                            onclick={() => openRollover(item)}
                            class="inline-flex shrink-0 items-center gap-1 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300 hover:bg-emerald-500/25 tabular-nums"
                            title="Sinking fund progress"
                          >
                            Fund {item.sinking_progress_pct ?? 0}%
                          </button>
                        {/if}
                        <button
                          onclick={() => openEditCat(item)}
                          class="shrink-0 rounded p-0.5 text-slate-500 hover:bg-slate-800 hover:text-white"
                          title="Edit category"
                        >
                          <Pencil class="h-3 w-3" />
                        </button>
                        {#if paceInfo && grp.kind === 'expense' && item.budgeted_cents > 0 && item.progress_pct > paceInfo.pct + 12}
                          <span class="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">Ahead of pace</span>
                        {/if}
                      </div>
                      <div class="relative mt-1.5 h-1.5 w-full max-w-[220px] overflow-hidden rounded-full bg-slate-800">
                        <div
                          class="h-full rounded-full transition-all {barColor(item.progress_pct, grp.kind === 'income')}"
                          style="width: {Math.min(Math.max(item.progress_pct, 0), 100)}%"
                        ></div>
                        {#if paceInfo && grp.kind === 'expense'}
                          <div class="pace-marker absolute top-0 bottom-0 w-0.5" style="left: {paceInfo.pct}%"></div>
                        {/if}
                      </div>
                    </td>

                    <td class="px-4 py-3 text-right whitespace-nowrap tabular-nums">
                      {#if editingCatID === item.category.id}
                        <MoneyInput
                          bind:value={editingValue}
                          allowCents={true}
                          ariaLabel="Budgeted amount for {item.category.name}"
                          onblur={() => saveEdit(item)}
                          onkeydown={(e) => {
                            if (e.key === 'Enter') saveEdit(item);
                            if (e.key === 'Escape') editingCatID = null;
                          }}
                          class="w-24 rounded border border-emerald-500 bg-slate-950 px-2 py-0.5 text-right text-sm text-white outline-none"
                        />
                      {:else}
                        <button
                          onclick={() => startEdit(item)}
                          class="rounded px-1.5 py-0.5 text-slate-200 hover:bg-slate-800"
                          title="Click to edit target"
                        >
                          {formatMoney(item.budgeted_cents)}
                          {#if item.inherited_budget}
                            <span class="ml-0.5 text-[10px] text-slate-500">*</span>
                          {/if}
                        </button>
                      {/if}
                    </td>

                    <td class="hidden px-4 py-3 text-right text-xs whitespace-nowrap tabular-nums md:table-cell">
                      <button
                        onclick={() => openRollover(item)}
                        class="rounded px-1.5 py-0.5 hover:bg-slate-800 {item.rollover_in_cents > 0 ? 'text-sky-300' : item.rollover_in_cents < 0 ? 'text-rose-300' : 'text-slate-500'}"
                      >
                        {formatMoney(item.rollover_in_cents)}
                      </button>
                    </td>

                    <td class="px-4 py-3 text-right whitespace-nowrap text-slate-300 tabular-nums">
                      {formatMoney(item.spent_cents)}
                    </td>

                    <td class="py-3 pr-5 pl-4 text-right font-semibold whitespace-nowrap tabular-nums {item.available_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                      {formatMoney(item.available_cents)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
          {/if}
        </div>
      {/each}
    </div>
    <p class="text-[11px] text-slate-500">* Target inherited from the previous month. Click any budgeted amount to edit inline.</p>
  {/if}
</div>

{#if rolloverModal}
  <Modal open={true} onClose={() => (rolloverModal = null)} title="Rollover & Sinking Fund: {rolloverModal.category.name}" maxWidth="sm" closeLabel="Close rollover modal">
      <div class="space-y-4 text-sm">
        <label class="flex items-center gap-2 text-slate-200">
          <input type="checkbox" bind:checked={rolloverEnabled} />
          Enable monthly rollover
        </label>
        <label class="flex items-center gap-2 text-slate-300 text-xs">
          <input type="checkbox" bind:checked={rolloverAllowNeg} />
          Allow negative (overspent) rollover carry-forward
        </label>
        <div>
          <label for="roll-cadence" class="mb-1 block text-xs text-slate-300">Budget Cadence</label>
          <select id="roll-cadence" bind:value={rolloverCadence} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option value="monthly">Monthly</option>
            <option value="quarterly">Quarterly (every 3 mo)</option>
            <option value="annual">Annual (every 12 mo)</option>
          </select>
        </div>
        <div class="grid grid-cols-2 gap-2.5">
          <div>
            <label for="sink-target" class="mb-1 block text-xs text-slate-300">Sinking Target ($)</label>
            <MoneyInput id="sink-target" prefix="$" allowCents={true} placeholder="e.g. 1,200" bind:value={rolloverSinkTarget} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
          </div>
          <div>
            <label for="sink-date" class="mb-1 block text-xs text-slate-300">Target Month</label>
            <input id="sink-date" type="month" bind:value={rolloverSinkDate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
          </div>
        </div>
        {#if rolloverModal.suggested_monthly_cents && rolloverModal.suggested_monthly_cents > 0}
          <div class="flex items-center justify-between gap-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs">
            <span class="text-emerald-200 tabular-nums">
              Suggested: <strong>{formatMoney(rolloverModal.suggested_monthly_cents)}/mo</strong>
            </span>
            <button
              type="button"
              onclick={() => applySuggestedMonthly(rolloverModal!)}
              class="rounded bg-emerald-500 px-2.5 py-1 text-[11px] font-semibold text-slate-950 hover:bg-emerald-400"
            >
              Apply
            </button>
          </div>
        {/if}
        <div>
          <label for="roll-ov" class="mb-1 block text-xs text-slate-300">Manual carry-in override for {month}</label>
          <MoneyInput id="roll-ov" prefix="$" allowCents={true} allowNegative={true} bind:value={rolloverOverride} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-white" />
        </div>
        <div class="flex justify-between gap-2 pt-2">
          <button onclick={() => saveRollover(true)} class="rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300">Clear Override</button>
          <button onclick={() => saveRollover(false)} class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save</button>
        </div>
      </div>
  </Modal>
{/if}

{#if showAddCat && data}
  <Modal open={true} onClose={() => (showAddCat = false)} title="New Category" maxWidth="sm" closeLabel="Close new category modal">
      <form onsubmit={handleCreateCategory} class="space-y-4">
        <div>
          <div class="mb-1 flex items-center justify-between">
            <label for="nc-grp" class="text-xs text-slate-300">Group</label>
            <button type="button" onclick={() => (showAddGroup = !showAddGroup)} class="text-[11px] text-emerald-400 hover:underline">
              {showAddGroup ? 'Close' : '+ New Group'}
            </button>
          </div>
          <select id="nc-grp" bind:value={newCatGroupID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            {#each data.groups as g}
              <option value={g.id}>{g.name}</option>
            {/each}
          </select>
        </div>
        {#if showAddGroup}
          <div class="space-y-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div>
              <label for="ng-name" class="mb-1 block text-[11px] font-medium text-slate-400">Group Name</label>
              <input id="ng-name" bind:value={newGroupName} placeholder="e.g. Home" class="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white" />
            </div>
            <div>
              <label for="ng-kind" class="mb-1 block text-[11px] font-medium text-slate-400">Kind</label>
              <div class="flex gap-2">
                <select id="ng-kind" bind:value={newGroupKind} class="flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-white">
                  <option value="expense">Expense</option>
                  <option value="income">Income</option>
                  <option value="transfer">Transfer</option>
                </select>
                <button type="button" onclick={handleCreateGroup} class="rounded bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950">Add</button>
              </div>
            </div>
          </div>
        {/if}
        <div class="grid grid-cols-3 gap-3">
          <div class="col-span-2">
            <label for="nc-name" class="mb-1 block text-xs text-slate-300">Name</label>
            <input id="nc-name" required bind:value={newCatName} placeholder="Pets, Coffee..." class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div>
            <label for="nc-color" class="mb-1 block text-xs text-slate-300">Color</label>
            <input id="nc-color" type="color" bind:value={newCatColor} class="h-9 w-full cursor-pointer rounded-lg border border-slate-700 bg-slate-950 p-1" />
          </div>
        </div>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={newCatRollover} /> Enable rollover
        </label>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showAddCat = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Create</button>
        </div>
      </form>
  </Modal>
{/if}

{#if editCat && data}
  <Modal open={true} onClose={() => (editCat = null)} title="Edit Category" maxWidth="sm" closeLabel="Close edit category modal">
      <form onsubmit={handleSaveEditCat} class="space-y-4">
        <div>
          <label for="ec-grp" class="mb-1 block text-xs text-slate-300">Group</label>
          <select id="ec-grp" bind:value={editCatGroupID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            {#each data.groups as g}
              <option value={g.id}>{g.name}</option>
            {/each}
          </select>
        </div>
        <div class="grid grid-cols-3 gap-3">
          <div class="col-span-2">
            <label for="ec-name" class="mb-1 block text-xs text-slate-300">Name</label>
            <input id="ec-name" required bind:value={editCatName} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div>
            <label for="ec-color" class="mb-1 block text-xs text-slate-300">Color</label>
            <input id="ec-color" type="color" bind:value={editCatColor} class="h-9 w-full cursor-pointer rounded-lg border border-slate-700 bg-slate-950 p-1" />
          </div>
        </div>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={editCatRollover} /> Enable monthly rollover
        </label>
        <label class="flex items-center gap-2 text-xs text-amber-300">
          <input type="checkbox" bind:checked={editCatArchived} /> Archive category
        </label>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (editCat = null)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save</button>
        </div>
      </form>
  </Modal>
{/if}

<CategoryPacksModal
  open={showPacks}
  groups={categoryGroupsForPacks}
  onClose={() => (showPacks = false)}
  onApplied={async (summary) => {
    await load();
    notice = summary;
  }}
/>
