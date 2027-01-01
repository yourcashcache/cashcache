<script lang="ts">
  import { Check, Sparkles } from '@lucide/svelte';
  import {
    applyCategoryPack,
    CATEGORY_PACKS,
    existingCategoryNamesSet,
    type CategoryPack
  } from '@cashcache/core';
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { safeHexColor } from '../lib/format';
  import type { CategoryGroup } from '../lib/types';

  let {
    open,
    groups,
    onClose,
    onApplied
  }: {
    open: boolean;
    groups: CategoryGroup[];
    onClose: () => void;
    onApplied: (summary: string) => Promise<void> | void;
  } = $props();

  let selected = $state<Record<string, boolean>>({});
  let busy = $state(false);
  let error = $state('');
  let wasOpen = false;

  let existingNames = $derived(existingCategoryNamesSet(groups));

  $effect(() => {
    if (open && !wasOpen) {
      wasOpen = true;
      error = '';
      const next: Record<string, boolean> = {};
      for (const pack of CATEGORY_PACKS) {
        for (const item of pack.items) {
          if (!existingNames.has(item.name.trim().toLowerCase())) {
            next[itemKey(pack, item.name)] = false;
          }
        }
      }
      selected = next;
    } else if (!open && wasOpen) {
      wasOpen = false;
    }
  });

  function itemKey(pack: CategoryPack, name: string): string {
    return `${pack.id}:${name}`;
  }

  let selectedCount = $derived.by(() => {
    let n = 0;
    for (const pack of CATEGORY_PACKS) {
      for (const item of pack.items) {
        if (existingNames.has(item.name.trim().toLowerCase())) continue;
        if (selected[itemKey(pack, item.name)]) n++;
      }
    }
    return n;
  });

  let packViews = $derived.by(() =>
    CATEGORY_PACKS.map((pack) => {
      const items = pack.items.map((item) => {
        const key = itemKey(pack, item.name);
        const exists = existingNames.has(item.name.trim().toLowerCase());
        return {
          ...item,
          key,
          exists,
          checked: exists || Boolean(selected[key])
        };
      });
      const missingItems = items.filter((item) => !item.exists);
      const allPackSelected =
        missingItems.length > 0 && missingItems.every((item) => item.checked);
      return {
        pack,
        items,
        missingCount: missingItems.length,
        allPackSelected
      };
    })
  );

  function selectPackMissing(pack: CategoryPack) {
    const missingKeys = pack.items
      .filter((item) => !existingNames.has(item.name.trim().toLowerCase()))
      .map((item) => itemKey(pack, item.name));
    if (missingKeys.length === 0) return;
    const allSelected = missingKeys.every((k) => selected[k]);
    const next = { ...selected };
    for (const k of missingKeys) {
      next[k] = !allSelected;
    }
    selected = next;
  }

  async function handleApply() {
    if (busy || selectedCount === 0) return;
    busy = true;
    error = '';
    try {
      let workingGroups = [...groups];
      let totalCreated = 0;
      let totalSkipped = 0;
      for (const pack of CATEGORY_PACKS) {
        const chosen = pack.items
          .filter(
            (item) =>
              !existingNames.has(item.name.trim().toLowerCase()) &&
              selected[itemKey(pack, item.name)]
          )
          .map((item) => item.name);
        if (chosen.length === 0) continue;
        const res = await applyCategoryPack(api, pack, workingGroups, chosen);
        totalCreated += res.createdCount;
        totalSkipped += res.skippedCount;
        if (res.createdCount > 0) {
          const refreshed = await api.listCategories();
          workingGroups = refreshed.groups;
        }
      }
      const summary =
        totalCreated > 0
          ? `Added ${totalCreated} new categor${totalCreated === 1 ? 'y' : 'ies'}${totalSkipped > 0 ? ` (${totalSkipped} already existed)` : ''}.`
          : 'All selected categories already exist.';
      await onApplied(summary);
      onClose();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to add category pack';
    } finally {
      busy = false;
    }
  }
</script>

{#if open}
  <Modal
    open={true}
    {onClose}
    closeDisabled={busy}
    title="Suggested Category Packs"
    maxWidth="lg"
    closeLabel="Close suggested category packs modal"
  >
    <p class="mb-4 text-xs text-slate-400">
      Pick common spending categories to add to your existing groups (or create new groups automatically). Plaid imports and auto-categorize rules automatically match these names.
    </p>

    {#if error}
      <div class="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-xs text-rose-300">
        {error}
      </div>
    {/if}

    <div class="space-y-3">
      {#each packViews as pv (pv.pack.id)}
        <div class="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
          <div class="mb-2.5 flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="flex items-center gap-1.5 text-sm font-semibold text-white">
                <Sparkles class="h-3.5 w-3.5 text-emerald-400" />
                {pv.pack.title}
              </div>
              <p class="mt-0.5 text-[11px] text-slate-400">{pv.pack.description}</p>
            </div>
            {#if pv.missingCount > 0}
              <button
                type="button"
                onclick={() => selectPackMissing(pv.pack)}
                disabled={busy}
                class="shrink-0 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-60"
              >
                {pv.allPackSelected ? 'Clear Pack' : 'Select All'}
              </button>
            {:else}
              <span class="shrink-0 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-medium text-emerald-300">
                All Added
              </span>
            {/if}
          </div>

          <div class="flex flex-wrap gap-2">
            {#each pv.items as item (item.name)}
              <button
                type="button"
                disabled={item.exists || busy}
                onclick={() => {
                  selected = { ...selected, [item.key]: !selected[item.key] };
                }}
                class="inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition {item.exists
                  ? 'cursor-default border-emerald-500/30 bg-emerald-500/10 text-emerald-300 opacity-85'
                  : item.checked
                    ? 'border-emerald-500/60 bg-emerald-500/15 text-emerald-200'
                    : 'border-slate-700 bg-slate-900 text-slate-300 hover:border-slate-600 hover:bg-slate-800'}"
              >
                <span
                  class="h-2 w-2 shrink-0 rounded-full"
                  style:background-color={safeHexColor(item.color)}
                ></span>
                <span>{item.name}</span>
                {#if item.exists}
                  <span class="text-[10px] text-emerald-400">Added</span>
                {:else if item.checked}
                  <Check class="h-3 w-3 text-emerald-400" />
                {/if}
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>

    <div class="mt-4 flex items-center justify-end gap-2 border-t border-slate-800 pt-3">
      <button
        type="button"
        onclick={onClose}
        disabled={busy}
        class="rounded-lg border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-60"
      >
        Cancel
      </button>
      <button
        type="button"
        onclick={handleApply}
        disabled={busy || selectedCount === 0}
        class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
      >
        {busy ? 'Adding...' : `Add Selected (${selectedCount})`}
      </button>
    </div>
  </Modal>
{/if}
