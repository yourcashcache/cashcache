<script lang="ts">
  import { onMount } from 'svelte';
  import { AlertTriangle, Check, Plus, SkipForward, Sparkles, Trash2, X } from 'lucide-svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import EChart from '../components/EChart.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { chartTheme, chartTooltip, formatAxisDate } from '../lib/charts';
  import { dollarsToCents, formatCompactDollars, formatMoney, todayISO } from '../lib/format';
  import type { Account, Category, CategoryGroup, ProjectedEvent, ProjectionSummary, RecurringRule, RecurringSuggestion } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  const DISMISSED_KEY = 'money_dismissed_recurring';

  let accounts = $state<Account[]>([]);
  let groups = $state<CategoryGroup[]>([]);
  let rules = $state<RecurringRule[]>([]);
  let suggestions = $state<RecurringSuggestion[]>([]);
  let scannedCount = $state(0);
  let lookbackDays = $state(400);
  let scanning = $state(false);
  let dismissedKeys = $state<string[]>([]);
  let notice = $state('');
  let projections = $state<ProjectionSummary | null>(null);
  let chartAccountID = $state('__net_worth__');
  let loading = $state(true);
  let error = $state('');

  function suggestionKey(s: RecurringSuggestion): string {
    return `${s.account_id}|${s.suggested_name.toLowerCase().trim()}`;
  }

  let visibleSuggestions = $derived(
    suggestions.filter((s) => !dismissedKeys.includes(suggestionKey(s)))
  );
  let highConfidenceSuggestions = $derived(
    visibleSuggestions.filter((s) => s.confidence === 'high')
  );
  let dismissedCount = $derived(
    suggestions.length - visibleSuggestions.length
  );

  function loadDismissed() {
    try {
      const raw = localStorage.getItem(DISMISSED_KEY);
      dismissedKeys = raw ? (JSON.parse(raw) as string[]) : [];
    } catch {
      dismissedKeys = [];
    }
  }

  function saveDismissed(keys: string[]) {
    dismissedKeys = keys;
    try {
      localStorage.setItem(DISMISSED_KEY, JSON.stringify(keys));
    } catch {
      // ignore storage quota errors
    }
  }

  function dismissSuggestion(s: RecurringSuggestion) {
    const k = suggestionKey(s);
    if (!dismissedKeys.includes(k)) {
      saveDismissed([...dismissedKeys, k]);
    }
  }

  function resetDismissed() {
    saveDismissed([]);
  }

  let projChartOption = $derived.by((): EChartsCoreOption => {
    if (!projections) return {};
    const seriesPoints =
      chartAccountID === '__net_worth__'
        ? projections.net_worth_series
        : projections.accounts.find((a) => a.account_id === chartAccountID)?.points ?? [];
    const label =
      chartAccountID === '__net_worth__'
        ? 'Projected Net Worth'
        : projections.accounts.find((a) => a.account_id === chartAccountID)?.account_name ?? 'Balance';
    const ct = chartTheme();
    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        valueFormatter: (v: unknown) => formatMoney(Math.round(Number(v ?? 0) * 100))
      }),
      grid: { top: 18, right: 12, bottom: 28, left: 52 },
      xAxis: {
        type: 'category',
        data: seriesPoints.map((p) => p.date),
        axisLine: { lineStyle: { color: ct.axisLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: { color: ct.axisLabel, fontSize: 10, formatter: (v: number) => formatCompactDollars(v) }
      },
      series: [
        {
          name: label,
          type: 'line',
          smooth: false,
          showSymbol: false,
          lineStyle: { width: 2.5, color: '#38bdf8' },
          areaStyle: { color: 'rgba(56, 189, 248, 0.14)' },
          data: seriesPoints.map((p) => p.balance_cents / 100)
        }
      ]
    };
  });

  let showAdd = $state(false);
  let name = $state('');
  let accountID = $state('');
  let transferAccountID = $state('');
  let categoryID = $state('');
  let amount = $state('-100.00');
  let type = $state<RecurringRule['type']>('expense');
  let frequency = $state<RecurringRule['frequency']>('monthly');
  let startDate = $state(todayISO());
  let autoPost = $state(false);

  let allCategories = $derived.by(() => {
    const out: Category[] = [];
    for (const g of groups) {
      for (const c of g.categories) out.push(c);
    }
    return out;
  });

  async function load() {
    const cachedAccs = getCachedApi<{ accounts: Account[] }>('/accounts');
    const cachedCats = getCachedApi<{ groups: CategoryGroup[] }>('/categories');
    const cachedRec = getCachedApi<{ rules: RecurringRule[] }>('/recurring');
    const cachedProj = getCachedApi<ProjectionSummary>('/projections?days=90');
    const cachedSug = getCachedApi<{ suggestions: RecurringSuggestion[]; scanned_count?: number; lookback_days?: number }>('/recurring/suggestions');
    if (cachedAccs) accounts = cachedAccs.accounts;
    if (cachedCats) groups = cachedCats.groups;
    if (cachedRec) rules = cachedRec.rules;
    if (cachedProj) projections = cachedProj;
    if (cachedSug) {
      suggestions = cachedSug.suggestions;
      scannedCount = cachedSug.scanned_count ?? 0;
      lookbackDays = cachedSug.lookback_days ?? 400;
    }
    loading = !(cachedRec && cachedProj);
    error = '';
    try {
      const [accRes, catRes, recRes, projRes, sugRes] = await Promise.all([
        api.listAccounts(),
        api.listCategories(),
        api.listRecurring(),
        api.projections(90),
        api.recurringSuggestions()
      ]);
      accounts = accRes.accounts;
      groups = catRes.groups;
      rules = recRes.rules;
      projections = projRes;
      suggestions = sugRes.suggestions;
      scannedCount = sugRes.scanned_count ?? 0;
      lookbackDays = sugRes.lookback_days ?? 400;
      if (!accountID && accounts.length > 0) accountID = accounts[0].id;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load recurring data';
    } finally {
      loading = false;
    }
  }

  async function handleCreate(e: Event) {
    e.preventDefault();
    try {
      let cents = dollarsToCents(amount);
      if (type === 'expense' && cents > 0) cents = -cents;
      await api.createRecurring({
        name,
        account_id: accountID,
        transfer_account_id: type === 'transfer' && transferAccountID ? transferAccountID : null,
        category_id: categoryID || null,
        amount_cents: cents,
        type,
        frequency,
        start_date: startDate,
        auto_post: autoPost
      });
      showAdd = false;
      name = '';
      amount = '-100.00';
      transferAccountID = '';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create recurring rule';
    }
  }

  async function handlePost(evt: ProjectedEvent) {
    try {
      await api.postRecurring(evt.rule_id, evt.due_date);
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to post occurrence';
    }
  }

  async function handleSkip(evt: ProjectedEvent) {
    try {
      await api.skipRecurring(evt.rule_id, evt.due_date);
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to skip occurrence';
    }
  }

  async function handleDelete(rule: RecurringRule) {
    const ok = await ui.confirmDialog({
      title: 'Delete recurring rule',
      message: `Delete recurring rule "${rule.name}"?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteRecurring(rule.id);
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete rule';
    }
  }

  async function scanHistory() {
    scanning = true;
    error = '';
    notice = '';
    try {
      const res = await api.recurringSuggestions();
      suggestions = res.suggestions;
      scannedCount = res.scanned_count ?? 0;
      lookbackDays = res.lookback_days ?? 400;
      const found = res.suggestions.filter((s) => !dismissedKeys.includes(suggestionKey(s))).length;
      notice = `Scanned ${scannedCount} transactions across the last ${lookbackDays} days — found ${found} recurring candidate${found === 1 ? '' : 's'}.`;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to scan transaction history';
    } finally {
      scanning = false;
    }
  }

  function buildRuleFromSuggestion(s: RecurringSuggestion) {
    return {
      name: s.suggested_name,
      account_id: s.account_id,
      amount_cents: s.average_amount_cents,
      type: s.type,
      frequency: s.frequency,
      start_date: s.next_expected_date,
      auto_post: false,
      match_merchant_pattern: s.suggested_name,
      match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(s.average_amount_cents) * 0.15))
    };
  }

  async function acceptSuggestion(s: RecurringSuggestion) {
    error = '';
    notice = '';
    try {
      await api.createRecurring(buildRuleFromSuggestion(s));
      notice = `Added recurring rule for "${s.suggested_name}".`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to track suggested recurring bill';
    }
  }

  async function trackAllHighConfidence() {
    if (highConfidenceSuggestions.length === 0) return;
    scanning = true;
    error = '';
    notice = '';
    try {
      let count = 0;
      for (const s of highConfidenceSuggestions) {
        await api.createRecurring(buildRuleFromSuggestion(s));
        count++;
      }
      notice = `Added ${count} high-confidence recurring rule${count === 1 ? '' : 's'}.`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed tracking recurring rules';
    } finally {
      scanning = false;
    }
  }

  onMount(() => {
    loadDismissed();
    void load();
  });
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Recurring &amp; Projected Balances</h2>
      <p class="text-sm text-slate-400">90-day cash flow forecast, auto-posting rules &amp; low-balance alerts</p>
    </div>
    <div class="flex flex-wrap gap-2">
      <button
        onclick={scanHistory}
        disabled={scanning}
        class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-sm font-medium text-sky-200 hover:bg-sky-500/20 disabled:opacity-60"
      >
        <Sparkles class="h-4 w-4 {scanning ? 'animate-pulse' : ''}" />
        {scanning ? 'Scanning...' : 'Scan History'}
      </button>
      <button
        onclick={() => (showAdd = true)}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-4 w-4" />
        New Rule
      </button>
    </div>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  {#if projections && projections.net_worth_series.length > 0}
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 class="text-sm font-semibold text-white">90-Day Projected Balance Curve</h3>
        <select
          bind:value={chartAccountID}
          aria-label="Filter projection chart by account"
          class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200 sm:w-auto sm:max-w-xs"
        >
          <option value="__net_worth__">Total Net Worth</option>
          {#each projections.accounts as a}
            <option value={a.account_id}>{a.account_name}</option>
          {/each}
        </select>
      </div>
      <EChart option={projChartOption} height="250px" />
    </div>
  {/if}

  {#if projections && projections.accounts.length > 0}
    <div class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
      {#each projections.accounts as acc}
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <div class="truncate font-semibold text-white" title={acc.account_name}>{acc.account_name}</div>
              <div class="text-xs capitalize text-slate-500">{acc.account_type}</div>
            </div>
            {#if acc.lowest_balance_cents < 0}
              <span class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-rose-500/15 px-2 py-0.5 text-[11px] font-medium text-rose-300">
                <AlertTriangle class="h-3 w-3" /> Low alert
              </span>
            {/if}
          </div>

          <div class="mt-4 grid grid-cols-2 gap-3 text-xs">
            <div>
              <div class="text-slate-500">Current</div>
              <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">
                {formatMoney(acc.current_balance_cents, acc.currency)}
              </div>
            </div>
            <div>
              <div class="text-slate-500">30 days</div>
              <div class="mt-0.5 text-sm font-semibold text-sky-300 tabular-nums">
                {formatMoney(acc.projected_30d_cents, acc.currency)}
              </div>
            </div>
            <div>
              <div class="text-slate-500">60 days</div>
              <div class="mt-0.5 text-sm font-medium text-slate-200 tabular-nums">
                {formatMoney(acc.projected_60d_cents, acc.currency)}
              </div>
            </div>
            <div>
              <div class="text-slate-500">90 days</div>
              <div class="mt-0.5 text-sm font-medium text-slate-200 tabular-nums">
                {formatMoney(acc.projected_90d_cents, acc.currency)}
              </div>
            </div>
          </div>

          <div class="mt-4 border-t border-slate-800 pt-2.5 text-xs text-slate-400">
            Lowest balance:
            <span class="font-semibold tabular-nums {acc.lowest_balance_cents < 0 ? 'text-rose-400' : 'text-slate-200'}">
              {formatMoney(acc.lowest_balance_cents, acc.currency)}
            </span>
            on {acc.lowest_balance_date}
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#if !loading}
    <div class="rounded-2xl border border-sky-500/30 bg-sky-500/5 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2 text-sm font-semibold text-sky-200">
          <Sparkles class="h-4 w-4 text-sky-400" />
          Auto-Detected Recurring Transactions
        </div>
        <div class="flex flex-wrap items-center gap-2 text-xs">
          {#if dismissedCount > 0}
            <button onclick={resetDismissed} class="text-slate-400 hover:text-slate-200 underline">
              Reset {dismissedCount} dismissed
            </button>
          {/if}
          {#if highConfidenceSuggestions.length > 0}
            <button
              onclick={trackAllHighConfidence}
              disabled={scanning}
              class="rounded-lg bg-emerald-500/20 px-2.5 py-1 font-medium text-emerald-200 hover:bg-emerald-500/30 disabled:opacity-60"
            >
              Track All High-Confidence ({highConfidenceSuggestions.length})
            </button>
          {/if}
        </div>
      </div>

      {#if visibleSuggestions.length === 0}
        <p class="text-xs leading-relaxed text-slate-400">
          Scanned <strong class="text-slate-200">{scannedCount}</strong> transaction{scannedCount === 1 ? '' : 's'} across the last {lookbackDays} days — no new recurring patterns detected yet. At least 2 posted occurrences per merchant are needed. If your bank only pulled the last 30 days, run <strong class="text-sky-300">Full History</strong> on Connections.
        </p>
      {:else}
        <div class="grid gap-3 md:grid-cols-2">
          {#each visibleSuggestions as s}
            <div class="min-w-0 flex items-start justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/90 px-4 py-3 text-xs">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="truncate font-medium text-white" title={s.suggested_name}>{s.suggested_name}</span>
                  <span class="rounded-full px-1.5 py-0.5 text-[10px] font-medium capitalize {s.confidence === 'high' ? 'bg-emerald-500/15 text-emerald-300' : 'bg-amber-500/15 text-amber-300'}">
                    {s.confidence}
                  </span>
                </div>
                <div class="mt-0.5 text-slate-400">
                  {s.account_name} · <span class="capitalize">{s.frequency}</span> · {s.occurrences} hits
                </div>
                <div class="mt-0.5 text-slate-500">
                  Next expected: {s.next_expected_date}
                </div>
              </div>
              <div class="flex shrink-0 flex-col items-end gap-1.5">
                <span class="font-semibold whitespace-nowrap tabular-nums {s.average_amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-100'}">
                  {formatMoney(s.average_amount_cents)}
                </span>
                <div class="flex items-center gap-1">
                  <button
                    onclick={() => acceptSuggestion(s)}
                    class="rounded-lg bg-sky-500/20 px-2.5 py-1 font-medium text-sky-200 hover:bg-sky-500/30"
                  >
                    Track
                  </button>
                  <button
                    onclick={() => dismissSuggestion(s)}
                    class="rounded-lg p-1 text-slate-500 hover:bg-slate-800 hover:text-slate-300"
                    title="Dismiss suggestion"
                  >
                    <X class="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}

  <div class="grid gap-6 lg:grid-cols-2">
    <!-- Upcoming Timeline -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <h3 class="mb-3 text-sm font-semibold text-white">Upcoming Occurrences (90d)</h3>
      {#if !loading && (!projections || projections.upcoming_events.length === 0)}
        <p class="py-6 text-sm text-slate-500">No upcoming recurring transactions in the next 90 days.</p>
      {:else if projections}
        <div class="divide-y divide-slate-800/80">
          {#each projections.upcoming_events.slice(0, 20) as evt}
            <div class="flex items-center justify-between gap-2 py-2.5 text-sm">
              <div class="min-w-0 flex-1">
                <div class="truncate font-medium text-slate-100">
                  {evt.rule_name}
                  {#if evt.auto_post}
                    <span class="ml-1 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">Auto</span>
                  {/if}
                </div>
                <div class="truncate text-xs text-slate-500">
                  {evt.due_date} · {evt.account_name}{#if evt.transfer_account_name} → {evt.transfer_account_name}{/if}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <span class="font-medium whitespace-nowrap tabular-nums {evt.amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-100'}">
                  {formatMoney(evt.amount_cents)}
                </span>
                <button
                  onclick={() => handlePost(evt)}
                  class="rounded border border-slate-700 p-1 text-emerald-400 hover:bg-emerald-500/10"
                  title="Post now"
                >
                  <Check class="h-3.5 w-3.5" />
                </button>
                <button
                  onclick={() => handleSkip(evt)}
                  class="rounded border border-slate-700 p-1 text-slate-400 hover:bg-slate-800"
                  title="Skip this occurrence"
                >
                  <SkipForward class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Configured Rules -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <h3 class="mb-3 text-sm font-semibold text-white">Recurring Rules</h3>
      {#if !loading && rules.length === 0}
        <p class="py-6 text-sm text-slate-500">Add paychecks, rent, subscriptions, or scheduled transfers.</p>
      {:else}
        <div class="divide-y divide-slate-800/80">
          {#each rules as rule}
            <div class="flex items-center justify-between gap-3 py-2.5 text-sm">
              <div class="min-w-0 flex-1">
                <div class="truncate font-medium text-white">{rule.name}</div>
                <div class="truncate text-xs text-slate-500">
                  <span class="capitalize">{rule.frequency}</span> · Next: {rule.next_due_date} · {rule.account_name}
                  {#if rule.auto_post}
                    <span class="text-emerald-400">· Auto-post</span>
                  {/if}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <span class="font-medium whitespace-nowrap tabular-nums {rule.amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-100'}">
                  {formatMoney(rule.amount_cents)}
                </span>
                <button
                  onclick={() => handleDelete(rule)}
                  class="rounded p-1 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                  title="Delete rule"
                >
                  <Trash2 class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

{#if showAdd}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">New Recurring Rule</h3>
        <button onclick={() => (showAdd = false)} class="text-slate-400 hover:text-white">
          <X class="h-5 w-5" />
        </button>
      </div>
      <form onsubmit={handleCreate} class="space-y-4">
        <div>
          <label for="rec-name" class="mb-1 block text-xs text-slate-300">Name</label>
          <input id="rec-name" required bind:value={name} placeholder="Rent, Paycheck, Auto-Save..." class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <label for="rec-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select id="rec-type" bind:value={type} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="expense">Expense</option>
              <option value="income">Income</option>
              <option value="transfer">Transfer</option>
            </select>
          </div>
          <div class="min-w-0">
            <label for="rec-amt" class="mb-1 block text-xs text-slate-300">Amount ($)</label>
            <input id="rec-amt" required bind:value={amount} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="rec-acc" class="mb-1 block text-xs text-slate-300">Account</label>
            <select id="rec-acc" required bind:value={accountID} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              {#each accounts as acc}
                <option value={acc.id}>{acc.name}</option>
              {/each}
            </select>
          </div>
          <div class="min-w-0">
            <label for="rec-freq" class="mb-1 block text-xs text-slate-300">Frequency</label>
            <select id="rec-freq" bind:value={frequency} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
              <option value="biweekly">Biweekly</option>
              <option value="semimonthly">Semimonthly (1st &amp; 15th)</option>
              <option value="monthly">Monthly</option>
              <option value="quarterly">Quarterly</option>
              <option value="yearly">Yearly</option>
            </select>
          </div>
        </div>
        {#if type === 'transfer'}
          <div>
            <label for="rec-dest" class="mb-1 block text-xs text-slate-300">Transfer Destination Account</label>
            <select id="rec-dest" bind:value={transferAccountID} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="">None</option>
              {#each accounts as acc}
                <option value={acc.id}>{acc.name}</option>
              {/each}
            </select>
          </div>
        {/if}
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="rec-start" class="mb-1 block text-xs text-slate-300">Start / First Due Date</label>
            <input id="rec-start" type="date" required bind:value={startDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="rec-cat" class="mb-1 block text-xs text-slate-300">Category</label>
            <select id="rec-cat" bind:value={categoryID} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="">None</option>
              {#each allCategories as c}
                <option value={c.id}>{c.name}</option>
              {/each}
            </select>
          </div>
        </div>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={autoPost} />
          Auto-post transaction &amp; update manual balance on due date
        </label>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showAdd = false)} class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Create Rule</button>
        </div>
      </form>
    </div>
  </div>
{/if}
