<script lang="ts">
  import { Check, X } from 'lucide-svelte';
  import Modal from './Modal.svelte';
  import { formatMoney, safeHexColor } from '../lib/format';
  import type { CategoryGroup, Transaction } from '../lib/types';

  let {
    txn,
    groups,
    busy = false,
    error = '',
    onClose,
    onSelect
  }: {
    txn: Transaction | null;
    groups: CategoryGroup[];
    busy?: boolean;
    error?: string;
    onClose: () => void;
    onSelect: (categoryID: string, opts: { applySimilar: boolean; createRule: boolean }) => void;
  } = $props();

  let applySimilar = $state(false);
  let createRule = $state(false);
  let lastTxnID = $state<string | null>(null);

  $effect(() => {
    const id = txn?.id ?? null;
    if (id !== lastTxnID) {
      lastTxnID = id;
      applySimilar = false;
      createRule = false;
    }
  });

  let visibleGroups = $derived.by(() =>
    groups
      .map((g) => ({
        ...g,
        categories: g.categories.filter((c) => !c.is_archived || c.id === txn?.category_id)
      }))
      .filter((g) => g.categories.length > 0)
  );
</script>

{#if txn}
  <Modal open={true} onClose={onClose} closeDisabled={busy} maxWidth="md" paddingClass="p-5">
    {#snippet header()}
      <div class="mb-4 flex items-start justify-between gap-3">
        <div class="min-w-0 flex-1">
          <h3 class="truncate text-base font-semibold text-white" title={txn.display_name}>
            {txn.display_name}
          </h3>
          <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-400">
            <span>{txn.date}</span>
            <span>·</span>
            <span class="truncate">{txn.account_name}</span>
            <span>·</span>
            <span
              class="font-medium tabular-nums {txn.amount_cents >= 0
                ? 'text-emerald-400'
                : 'text-slate-200'}"
            >
              {formatMoney(txn.amount_cents, txn.currency)}
            </span>
          </div>
        </div>
        <button
          type="button"
          onclick={onClose}
          disabled={busy}
          class="shrink-0 text-slate-400 hover:text-white disabled:opacity-50"
          aria-label="Close categorize modal"
        >
          <X class="h-5 w-5" />
        </button>
      </div>
    {/snippet}

    {#if error}
      <div class="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-xs text-rose-300">
        {error}
      </div>
    {/if}

    <div class="space-y-4">
      {#each visibleGroups as group}
        <div>
          <div class="mb-2 text-xs font-semibold uppercase tracking-wider text-slate-400 sm:mb-1.5 sm:text-[11px]">
            {group.name}
          </div>
          <div class="grid grid-cols-2 gap-2.5 sm:flex sm:flex-wrap sm:gap-1.5">
            {#each group.categories as cat}
              <button
                type="button"
                disabled={busy}
                onclick={() =>
                  onSelect(cat.id, { applySimilar, createRule })}
                class="inline-flex min-h-[46px] min-w-0 items-center justify-start gap-2 rounded-xl border px-3.5 py-2.5 text-left text-sm font-medium transition active:scale-[0.98] disabled:opacity-60 sm:min-h-0 sm:gap-1.5 sm:rounded-full sm:px-3 sm:py-1.5 sm:text-xs {txn.category_id === cat.id
                  ? 'border-emerald-500/60 bg-emerald-500/15 text-emerald-200'
                  : 'border-slate-700 bg-slate-950/70 text-slate-200 hover:border-slate-600 hover:bg-slate-800'}"
              >
                <span
                  class="h-2.5 w-2.5 shrink-0 rounded-full sm:h-2 sm:w-2"
                  style:background-color={safeHexColor(cat.color)}
                ></span>
                <span class="truncate">{cat.name}</span>
                {#if txn.category_id === cat.id}
                  <Check class="ml-auto h-4 w-4 shrink-0 text-emerald-400 sm:ml-0 sm:h-3 sm:w-3" />
                {/if}
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>

    <div class="mt-4 space-y-2 border-t border-slate-800 pt-3 text-xs text-slate-300">
      <label class="flex cursor-pointer items-center gap-2">
        <input type="checkbox" class="accent-emerald-500" bind:checked={applySimilar} />
        <span>Apply to all similar uncategorized transactions</span>
      </label>
      <label class="flex cursor-pointer items-center gap-2">
        <input type="checkbox" class="accent-emerald-500" bind:checked={createRule} />
        <span>Save as automatic categorization rule</span>
      </label>
    </div>

    <div class="mt-4 flex items-center justify-between gap-2 border-t border-slate-800 pt-3">
      {#if txn.category_id}
        <button
          type="button"
          disabled={busy}
          onclick={() => onSelect('', { applySimilar: false, createRule: false })}
          class="min-h-[44px] rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-sm font-medium text-amber-200 hover:bg-amber-500/20 disabled:opacity-60 sm:min-h-0 sm:rounded-lg sm:px-3 sm:py-1.5 sm:text-xs"
        >
          Uncategorized
        </button>
      {:else}
        <span></span>
      {/if}
      <button
        type="button"
        onclick={onClose}
        disabled={busy}
        class="min-h-[44px] rounded-xl border border-slate-700 px-4 py-2.5 text-sm font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-60 sm:min-h-0 sm:rounded-lg sm:px-3.5 sm:py-1.5 sm:text-xs"
      >
        Cancel
      </button>
    </div>
  </Modal>
{/if}
