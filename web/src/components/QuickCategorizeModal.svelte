<script lang="ts">
  import { Check, Plus, X } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { formatMoney, safeHexColor } from '../lib/format';
  import type { Category, CategoryGroup, Transaction } from '../lib/types';

  let {
    txn,
    groups,
    busy = false,
    error = '',
    onClose,
    onSelect,
    onCategoryCreated
  }: {
    txn: Transaction | null;
    groups: CategoryGroup[];
    busy?: boolean;
    error?: string;
    onClose: () => void;
    onSelect: (categoryID: string, opts: { applySimilar: boolean; createRule: boolean }) => void;
    onCategoryCreated?: (cat: Category, opts: { applySimilar: boolean; createRule: boolean }) => Promise<void> | void;
  } = $props();

  let selectedCategoryID = $state('');
  let applySimilar = $state(false);
  let createRule = $state(false);
  let lastTxnID = $state<string | null>(null);

  let showCreate = $state(false);
  let newName = $state('');
  let newGroupID = $state('');
  let newColor = $state('#ec4899');
  let showNewGroup = $state(false);
  let newGroupName = $state('');
  let createBusy = $state(false);
  let createError = $state('');

  $effect(() => {
    const id = txn?.id ?? null;
    if (id !== lastTxnID) {
      lastTxnID = id;
      selectedCategoryID = txn?.category_id ?? '';
      applySimilar = false;
      createRule = false;
      showCreate = false;
      newName = '';
      showNewGroup = false;
      newGroupName = '';
      createError = '';
      if (groups.length > 0) {
        const exp = groups.find((g) => g.kind === 'expense') ?? groups[0];
        newGroupID = exp.id;
      }
    }
  });

  async function handleCreateCategory(e: Event) {
    e.preventDefault();
    if (createBusy || busy) return;
    const trimmedName = newName.trim();
    if (!trimmedName) {
      createError = 'Category name is required.';
      return;
    }
    createBusy = true;
    createError = '';
    try {
      let targetGroupID = newGroupID;
      if (showNewGroup && newGroupName.trim()) {
        const createdGroup = await api.createCategoryGroup({
          name: newGroupName.trim(),
          kind: 'expense'
        });
        targetGroupID = createdGroup.id;
        newGroupID = createdGroup.id;
        showNewGroup = false;
        newGroupName = '';
      }
      if (!targetGroupID) {
        createError = 'Select or create a group first.';
        return;
      }
      const created = await api.createCategory({
        group_id: targetGroupID,
        name: trimmedName,
        color: newColor
      });
      showCreate = false;
      newName = '';
      const opts = { applySimilar, createRule };
      if (onCategoryCreated) {
        await onCategoryCreated(created, opts);
      } else {
        onSelect(created.id, opts);
      }
    } catch (err) {
      createError = err instanceof Error ? err.message : 'Failed to create category';
    } finally {
      createBusy = false;
    }
  }

  let hasPendingChange = $derived(
    txn !== null &&
      (selectedCategoryID !== (txn.category_id ?? '') ||
        (selectedCategoryID !== '' && (applySimilar || createRule)))
  );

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
                onclick={() => (selectedCategoryID = cat.id)}
                class="inline-flex min-h-[46px] min-w-0 items-center justify-start gap-2 rounded-xl border px-3.5 py-2.5 text-left text-sm font-medium transition active:scale-[0.98] disabled:opacity-60 sm:min-h-0 sm:gap-1.5 sm:rounded-full sm:px-3 sm:py-1.5 sm:text-xs {selectedCategoryID === cat.id
                  ? 'border-emerald-500/60 bg-emerald-500/15 text-emerald-200'
                  : 'border-slate-700 bg-slate-950/70 text-slate-200 hover:border-slate-600 hover:bg-slate-800'}"
              >
                <span
                  class="h-2.5 w-2.5 shrink-0 rounded-full sm:h-2 sm:w-2"
                  style:background-color={safeHexColor(cat.color)}
                ></span>
                <span class="truncate">{cat.name}</span>
                {#if selectedCategoryID === cat.id}
                  <Check class="ml-auto h-4 w-4 shrink-0 text-emerald-400 sm:ml-0 sm:h-3 sm:w-3" />
                {/if}
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>

    <div class="mt-4 space-y-2 border-t border-slate-800 pt-3 text-xs text-slate-300">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <label class="flex cursor-pointer items-center gap-2 {selectedCategoryID === '' ? 'opacity-50' : ''}">
          <input
            type="checkbox"
            class="accent-emerald-500"
            disabled={selectedCategoryID === ''}
            bind:checked={applySimilar}
          />
          <span>Apply to all similar uncategorized transactions</span>
        </label>
        <button
          type="button"
          onclick={() => {
            showCreate = !showCreate;
            createError = '';
            if (showCreate && !newGroupID && groups.length > 0) {
              const exp = groups.find((g) => g.kind === 'expense') ?? groups[0];
              newGroupID = exp.id;
            }
          }}
          disabled={busy || createBusy}
          class="inline-flex shrink-0 items-center gap-1 rounded-full border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-1 text-[11px] font-medium text-emerald-300 hover:bg-emerald-500/20 disabled:opacity-60"
        >
          <Plus class="h-3 w-3" />
          {showCreate ? 'Hide New' : 'New Category'}
        </button>
      </div>
      <label class="flex cursor-pointer items-center gap-2 {selectedCategoryID === '' ? 'opacity-50' : ''}">
        <input
          type="checkbox"
          class="accent-emerald-500"
          disabled={selectedCategoryID === ''}
          bind:checked={createRule}
        />
        <span>Save as automatic categorization rule</span>
      </label>
    </div>

    {#if showCreate}
      <form onsubmit={handleCreateCategory} class="mt-3 space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
        {#if createError}
          <div class="rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1.5 text-[11px] text-rose-300">
            {createError}
          </div>
        {/if}
        <div class="grid grid-cols-3 gap-2">
          <div class="col-span-2">
            <label for="qc-new-name" class="mb-1 block text-[11px] font-medium text-slate-400">Category Name</label>
            <input
              id="qc-new-name"
              type="text"
              bind:value={newName}
              placeholder="e.g. Childcare"
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white"
            />
          </div>
          <div>
            <label for="qc-new-color" class="mb-1 block text-[11px] font-medium text-slate-400">Color</label>
            <input
              id="qc-new-color"
              type="color"
              bind:value={newColor}
              class="h-8 w-full cursor-pointer rounded-lg border border-slate-700 bg-slate-950 p-0.5"
            />
          </div>
        </div>
        <div>
          <div class="mb-1 flex items-center justify-between">
            <label for="qc-new-group" class="text-[11px] font-medium text-slate-400">Group</label>
            <button
              type="button"
              onclick={() => (showNewGroup = !showNewGroup)}
              class="text-[11px] text-emerald-400 hover:underline"
            >
              {showNewGroup ? 'Use Existing' : '+ New Group'}
            </button>
          </div>
          {#if showNewGroup}
            <input
              id="qc-new-grp-name"
              type="text"
              aria-label="New group name"
              bind:value={newGroupName}
              placeholder="e.g. Family & Kids"
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white"
            />
          {:else}
            <select
              id="qc-new-group"
              bind:value={newGroupID}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white"
            >
              {#each groups as g (g.id)}
                <option value={g.id}>{g.name}</option>
              {/each}
            </select>
          {/if}
        </div>
        <div class="flex justify-end gap-2">
          <button
            type="button"
            onclick={() => (showCreate = false)}
            disabled={createBusy}
            class="rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] text-slate-300 hover:bg-slate-800"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={createBusy || busy}
            class="rounded-lg bg-emerald-500 px-3 py-1 text-[11px] font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
          >
            {createBusy ? 'Creating...' : 'Create & Assign'}
          </button>
        </div>
      </form>
    {/if}

    <div class="mt-4 flex items-center justify-between gap-2 border-t border-slate-800 pt-3">
      {#if txn.category_id || selectedCategoryID !== ''}
        <button
          type="button"
          disabled={busy}
          onclick={() => {
            selectedCategoryID = '';
            applySimilar = false;
            createRule = false;
          }}
          class="min-h-[44px] rounded-xl border px-4 py-2.5 text-sm font-medium transition disabled:opacity-60 sm:min-h-0 sm:rounded-lg sm:px-3 sm:py-1.5 sm:text-xs {selectedCategoryID === ''
            ? 'border-amber-500/70 bg-amber-500/25 text-amber-100'
            : 'border-amber-500/40 bg-amber-500/10 text-amber-200 hover:bg-amber-500/20'}"
        >
          Uncategorized
        </button>
      {:else}
        <span></span>
      {/if}
      <div class="flex items-center gap-2">
        <button
          type="button"
          onclick={onClose}
          disabled={busy}
          class="min-h-[44px] rounded-xl border border-slate-700 px-4 py-2.5 text-sm font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-60 sm:min-h-0 sm:rounded-lg sm:px-3.5 sm:py-1.5 sm:text-xs"
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={busy || !hasPendingChange}
          onclick={() =>
            onSelect(selectedCategoryID, {
              applySimilar: selectedCategoryID !== '' && applySimilar,
              createRule: selectedCategoryID !== '' && createRule
            })}
          class="min-h-[44px] rounded-xl bg-emerald-500 px-4 py-2.5 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50 sm:min-h-0 sm:rounded-lg sm:px-4 sm:py-1.5 sm:text-xs"
        >
          {busy ? 'Applying...' : 'Apply'}
        </button>
      </div>
    </div>
  </Modal>
{/if}
