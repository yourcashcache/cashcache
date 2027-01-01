<script lang="ts">
  import { onMount } from 'svelte';
  import { Repeat, Sparkles, Tag, X } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { formatMoney } from '../lib/format';
  import type { Category, MerchantInsights } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    merchantName,
    categories = [],
    onClose,
    onUpdated,
    onCreateRule
  }: {
    merchantName: string;
    categories?: Category[];
    onClose: () => void;
    onUpdated?: () => void;
    onCreateRule?: (pattern: string) => void;
  } = $props();

  let loading = $state(true);
  let error = $state('');
  let insights = $state<MerchantInsights | null>(null);
  let aliasPattern = $state('');
  let aliasCanonical = $state('');
  let aliasCatID = $state('');
  let applyExisting = $state(true);
  let saving = $state(false);
  let savedMsg = $state('');

  let maxMonthly = $derived.by(() => {
    const pts = insights?.monthly_trend ?? [];
    return pts.reduce((m, p) => Math.max(m, p.amount_cents), 0) || 1;
  });

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await api.getMerchantInsights(merchantName);
      insights = res;
      aliasPattern = res.alias?.pattern || res.canonical_name.toLowerCase();
      aliasCanonical = res.alias?.canonical_name || res.canonical_name;
      aliasCatID = res.alias?.category_id || res.dominant_category_id || '';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load merchant insights';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void load();
  });

  async function handleSaveAlias(e: SubmitEvent) {
    e.preventDefault();
    if (!aliasPattern.trim() || !aliasCanonical.trim()) return;
    saving = true;
    error = '';
    savedMsg = '';
    try {
      const res = await api.upsertMerchantAlias({
        pattern: aliasPattern.trim(),
        canonical_name: aliasCanonical.trim(),
        category_id: aliasCatID || null,
        apply_to_existing: applyExisting
      });
      savedMsg =
        res.updated > 0
          ? `Alias saved & updated ${res.updated} transaction${res.updated === 1 ? '' : 's'}.`
          : 'Alias saved.';
      ui.toast.success(savedMsg);
      onUpdated?.();
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save alias';
    } finally {
      saving = false;
    }
  }
</script>

<Modal open={true} onClose={onClose} maxWidth="lg" scrollableBody={true} closeLabel="Close merchant insights">
  {#snippet header()}
    <div class="flex shrink-0 items-center justify-between gap-3 border-b border-slate-800 px-5 py-4">
      <h3 class="truncate text-lg font-semibold text-white" title={insights?.canonical_name || merchantName}>
        {insights?.canonical_name || merchantName}
      </h3>
      <button type="button" onclick={onClose} aria-label="Close merchant insights" class="shrink-0 rounded p-1 text-slate-400 hover:text-white">
        <X class="h-5 w-5" />
      </button>
    </div>
  {/snippet}

  <div class="flex-1 overflow-y-auto p-5">
  {#if loading}
    <p class="py-8 text-center text-xs text-slate-400">Loading merchant insights…</p>
  {:else if error && !insights}
    <div class="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{error}</div>
  {:else if insights}
    <div class="space-y-4 text-xs">
      {#if insights.visit_count === 0}
        <div class="rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2.5 text-[11px] text-slate-400">
          No posted transactions matched this merchant in the last 2 years. Pending transactions appear once posted.
        </div>
      {/if}
      <div class="flex flex-wrap items-center gap-2">
        {#if insights.is_recurring}
          <span class="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2.5 py-0.5 text-[11px] font-medium text-sky-300">
            <Repeat class="h-3 w-3" /> Recurring
          </span>
        {/if}
        {#if insights.dominant_category_name}
          <span class="inline-flex items-center gap-1 rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] text-slate-200">
            <Tag class="h-3 w-3" /> {insights.dominant_category_name}
          </span>
        {/if}
        {#if onCreateRule}
          <button
            type="button"
            onclick={() => {
              onClose();
              onCreateRule?.(aliasPattern || insights!.canonical_name);
            }}
            class="ml-auto inline-flex items-center gap-1 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-1 text-[11px] font-medium text-emerald-300 hover:bg-emerald-500/20"
          >
            <Sparkles class="h-3 w-3" /> Create Rule
          </button>
        {/if}
      </div>

      <!-- KPI Grid -->
      <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <div class="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
          <div class="text-[10px] text-slate-400">2-Year Total</div>
          <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">{formatMoney(insights.total_spent_cents)}</div>
        </div>
        <div class="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
          <div class="text-[10px] text-slate-400">YTD / Prior Year</div>
          <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">{formatMoney(insights.ytd_spent_cents)}</div>
          <div class="text-[10px] text-slate-500 tabular-nums">
            vs {formatMoney(insights.prior_year_spent_cents)}
            {#if insights.yoy_delta_pct !== null && insights.yoy_delta_pct !== undefined}
              <span class={insights.yoy_delta_pct > 0 ? 'text-rose-400' : 'text-emerald-400'}>
                ({insights.yoy_delta_pct > 0 ? '+' : ''}{insights.yoy_delta_pct}%)
              </span>
            {/if}
          </div>
        </div>
        <div class="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
          <div class="text-[10px] text-slate-400">Visits</div>
          <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">{insights.visit_count}</div>
        </div>
        <div class="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
          <div class="text-[10px] text-slate-400">Average Ticket</div>
          <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">{formatMoney(insights.avg_ticket_cents)}</div>
        </div>
      </div>

      <!-- 12-Month Trend Bars -->
      <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3">
        <div class="mb-2 text-[11px] font-semibold text-slate-300">12-Month Spending Trend</div>
        <div class="flex h-20 items-end gap-1">
          {#each insights.monthly_trend as pt}
            <div class="flex flex-1 flex-col items-center gap-1" title="{pt.month}: {formatMoney(pt.amount_cents)}">
              <div
                class="w-full rounded-t bg-emerald-500/70 transition-all"
                style:height="{Math.max(pt.amount_cents > 0 ? 6 : 1, Math.round((pt.amount_cents / maxMonthly) * 64))}px"
              ></div>
              <span class="text-[9px] text-slate-500">{pt.month.slice(5)}</span>
            </div>
          {/each}
        </div>
      </div>

      <!-- Normalization & Alias Form -->
      <form onsubmit={handleSaveAlias} class="space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
        <div class="text-[11px] font-semibold text-slate-200">Normalize &amp; Save Merchant Alias</div>
        <div class="grid gap-2 sm:grid-cols-3">
          <div>
            <label for="ma-pattern" class="mb-1 block text-[10px] text-slate-400">Match Pattern</label>
            <input id="ma-pattern" required bind:value={aliasPattern} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
          </div>
          <div>
            <label for="ma-canon" class="mb-1 block text-[10px] text-slate-400">Clean Name</label>
            <input id="ma-canon" required bind:value={aliasCanonical} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
          </div>
          <div>
            <label for="ma-cat" class="mb-1 block text-[10px] text-slate-400">Default Category</label>
            <select id="ma-cat" bind:value={aliasCatID} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white">
              <option value="">None</option>
              {#each categories as cat}
                <option value={cat.id}>{cat.name}</option>
              {/each}
            </select>
          </div>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <label class="inline-flex items-center gap-2 text-[11px] text-slate-300">
            <input type="checkbox" bind:checked={applyExisting} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
            Apply clean name to past matching transactions
          </label>
          <button type="submit" disabled={saving} class="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50">
            {saving ? 'Saving…' : 'Save Alias'}
          </button>
        </div>
        {#if savedMsg}
          <p class="text-[11px] text-emerald-300">{savedMsg}</p>
        {/if}
        {#if error}
          <p class="text-[11px] text-rose-300">{error}</p>
        {/if}
      </form>

      {#if insights.raw_variants.length > 0}
        <div>
          <div class="mb-1 text-[10px] font-semibold uppercase tracking-wider text-slate-500">Raw Bank Descriptions ({insights.raw_variants.length})</div>
          <div class="flex flex-wrap gap-1.5">
            {#each insights.raw_variants.slice(0, 8) as v}
              <span class="rounded bg-slate-800/80 px-2 py-0.5 font-mono text-[10px] text-slate-300">{v}</span>
            {/each}
          </div>
        </div>
      {/if}

      {#if insights.recent_transactions.length > 0}
        <div>
          <div class="mb-1 text-[10px] font-semibold uppercase tracking-wider text-slate-500">Recent Transactions</div>
          <div class="max-h-48 divide-y divide-slate-800/70 overflow-y-auto rounded-lg border border-slate-800 bg-slate-950/50">
            {#each insights.recent_transactions.slice(0, 12) as tx (tx.id)}
              <div class="flex items-center justify-between gap-2 px-3 py-2 text-[11px]">
                <div class="min-w-0">
                  <span class="font-medium text-slate-200">{tx.date}</span>
                  <span class="ml-2 truncate text-slate-400">{tx.account_name}</span>
                </div>
                <span class="shrink-0 font-semibold tabular-nums {tx.amount_cents >= 0 ? 'text-emerald-400' : 'text-slate-200'}">
                  {formatMoney(tx.amount_cents, tx.currency)}
                </span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  {/if}
  </div>
</Modal>
