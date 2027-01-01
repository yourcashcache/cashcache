<script lang="ts">
  import { onMount } from 'svelte';
  import { Pencil, Plus, Sparkles, Tag as TagIcon } from '@lucide/svelte';
  import CategoryPacksModal from './CategoryPacksModal.svelte';
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { safeHexColor } from '../lib/format';
  import type { Category, CategoryGroup } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let groups = $state<CategoryGroup[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let showArchived = $state(false);
  let showPacks = $state(false);

  let showCreate = $state(false);
  let newGroupID = $state('');
  let newName = $state('');
  let newColor = $state('#ec4899');
  let newRollover = $state(false);
  let showNewGroup = $state(false);
  let newGroupName = $state('');
  let newGroupKind = $state<'expense' | 'income' | 'transfer'>('expense');
  let creating = $state(false);

  let editCat = $state<Category | null>(null);
  let editGroupID = $state('');
  let editName = $state('');
  let editColor = $state('#10b981');
  let editRollover = $state(false);
  let editArchived = $state(false);
  let savingEdit = $state(false);

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await api.listCategories();
      groups = res.groups;
      if (!newGroupID && groups.length > 0) {
        const exp = groups.find((g) => g.kind === 'expense') ?? groups[0];
        newGroupID = exp.id;
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load categories';
    } finally {
      loading = false;
    }
  }

  function openCreate() {
    newName = '';
    newColor = '#ec4899';
    newRollover = false;
    showNewGroup = false;
    newGroupName = '';
    newGroupKind = 'expense';
    if (!newGroupID && groups.length > 0) {
      const exp = groups.find((g) => g.kind === 'expense') ?? groups[0];
      newGroupID = exp.id;
    }
    showCreate = true;
  }

  async function handleCreateGroup() {
    if (!newGroupName.trim()) return;
    error = '';
    try {
      const g = await api.createCategoryGroup({
        name: newGroupName.trim(),
        kind: newGroupKind
      });
      newGroupName = '';
      showNewGroup = false;
      await load();
      newGroupID = g.id;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create group';
    }
  }

  async function handleCreate(e: Event) {
    e.preventDefault();
    if (!newName.trim() || !newGroupID) return;
    creating = true;
    error = '';
    notice = '';
    try {
      await api.createCategory({
        group_id: newGroupID,
        name: newName.trim(),
        color: newColor,
        rollover_enabled: newRollover
      });
      const createdName = newName.trim();
      showCreate = false;
      await load();
      ui.bumpDataVersion();
      notice = `Created category "${createdName}".`;
      ui.toast.success(notice);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create category';
    } finally {
      creating = false;
    }
  }

  function openEdit(cat: Category) {
    editCat = cat;
    editGroupID = cat.group_id;
    editName = cat.name;
    editColor = cat.color || '#64748b';
    editRollover = Boolean(cat.rollover_enabled);
    editArchived = Boolean(cat.is_archived);
  }

  async function handleSaveEdit(e: Event) {
    e.preventDefault();
    if (!editCat || !editName.trim()) return;
    savingEdit = true;
    error = '';
    notice = '';
    try {
      await api.updateCategory(editCat.id, {
        group_id: editGroupID,
        name: editName.trim(),
        color: editColor,
        rollover_enabled: editRollover,
        is_archived: editArchived
      });
      const updatedName = editName.trim();
      editCat = null;
      await load();
      ui.bumpDataVersion();
      notice = `Updated "${updatedName}".`;
      ui.toast.success(notice);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update category';
    } finally {
      savingEdit = false;
    }
  }

  let archivedCount = $derived.by(() =>
    groups.reduce((acc, g) => acc + g.categories.filter((c) => c.is_archived).length, 0)
  );

  let visibleGroups = $derived.by(() =>
    groups
      .map((g) => ({
        ...g,
        visibleCats: g.categories.filter((c) => showArchived || !c.is_archived)
      }))
      .filter((g) => g.visibleCats.length > 0)
  );

  onMount(load);
</script>

<div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
    <div>
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <TagIcon class="h-4 w-4 text-emerald-400" />
        Spending &amp; Income Categories
      </div>
      <p class="mt-0.5 text-xs text-slate-400">
        Create custom categories (such as Childcare, Pets, or Home Maintenance), move them between groups, or add starter packs.
      </p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      {#if archivedCount > 0}
        <label class="flex cursor-pointer items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/60 px-2.5 py-1.5 text-[11px] text-slate-300">
          <input type="checkbox" class="accent-emerald-500" bind:checked={showArchived} />
          Show archived ({archivedCount})
        </label>
      {/if}
      <button
        type="button"
        onclick={() => (showPacks = true)}
        class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-1.5 text-xs font-medium text-emerald-200 hover:bg-emerald-500/20"
      >
        <Sparkles class="h-3.5 w-3.5" />
        Suggested Packs
      </button>
      <button
        type="button"
        onclick={openCreate}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-3.5 w-3.5" />
        New Category
      </button>
    </div>
  </div>

  {#if error}
    <div class="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-xs text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="mb-3 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-2.5 text-xs text-emerald-200">{notice}</div>
  {/if}

  {#if loading && groups.length === 0}
    <div class="h-24 animate-pulse rounded-xl bg-slate-950/50"></div>
  {:else}
    <div class="space-y-3">
      {#each visibleGroups as g (g.id)}
        <div class="rounded-xl border border-slate-800/80 bg-slate-950/40 p-3">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
              {g.name}
            </span>
            <span class="text-[10px] capitalize text-slate-500">{g.kind}</span>
          </div>
          <div class="flex flex-wrap gap-1.5">
            {#each g.visibleCats as cat (cat.id)}
              <button
                type="button"
                onclick={() => openEdit(cat)}
                class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium transition hover:border-slate-600 hover:bg-slate-800 {cat.is_archived
                  ? 'border-amber-500/30 bg-amber-500/5 text-slate-400 line-through'
                  : 'border-slate-700/80 bg-slate-900 text-slate-200'}"
                title="Edit {cat.name}"
              >
                <span
                  class="h-2 w-2 shrink-0 rounded-full"
                  style:background-color={safeHexColor(cat.color)}
                ></span>
                <span>{cat.name}</span>
                {#if cat.rollover_enabled && !cat.is_archived}
                  <span class="rounded bg-sky-500/15 px-1 text-[9px] text-sky-300">R</span>
                {/if}
                <Pencil class="h-2.5 w-2.5 text-slate-500" />
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<CategoryPacksModal
  open={showPacks}
  {groups}
  onClose={() => (showPacks = false)}
  onApplied={async (summary) => {
    await load();
    ui.bumpDataVersion();
    notice = summary;
    ui.toast.success(summary);
  }}
/>

{#if showCreate}
  <Modal open={true} onClose={() => (showCreate = false)} title="New Category" maxWidth="sm" closeLabel="Close new category modal">
    <form onsubmit={handleCreate} class="space-y-4">
      <div>
        <div class="mb-1 flex items-center justify-between">
          <label for="sc-grp" class="text-xs text-slate-300">Group</label>
          <button type="button" onclick={() => (showNewGroup = !showNewGroup)} class="text-[11px] text-emerald-400 hover:underline">
            {showNewGroup ? 'Close' : '+ New Group'}
          </button>
        </div>
        <select id="sc-grp" bind:value={newGroupID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
          {#each groups as g (g.id)}
            <option value={g.id}>{g.name}</option>
          {/each}
        </select>
      </div>
      {#if showNewGroup}
        <div class="space-y-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
          <div>
            <label for="sg-name" class="mb-1 block text-[11px] font-medium text-slate-400">Group Name</label>
            <input id="sg-name" bind:value={newGroupName} placeholder="e.g. Family & Kids" class="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white" />
          </div>
          <div>
            <label for="sg-kind" class="mb-1 block text-[11px] font-medium text-slate-400">Kind</label>
            <div class="flex gap-2">
              <select id="sg-kind" bind:value={newGroupKind} class="flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-white">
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
          <label for="sc-name" class="mb-1 block text-xs text-slate-300">Name</label>
          <input id="sc-name" required bind:value={newName} placeholder="Childcare, Pets..." class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div>
          <label for="sc-color" class="mb-1 block text-xs text-slate-300">Color</label>
          <input id="sc-color" type="color" bind:value={newColor} class="h-9 w-full cursor-pointer rounded-lg border border-slate-700 bg-slate-950 p-1" />
        </div>
      </div>
      <label class="flex items-center gap-2 text-xs text-slate-300">
        <input type="checkbox" class="accent-emerald-500" bind:checked={newRollover} /> Enable monthly rollover
      </label>
      <div class="flex justify-end gap-2 pt-2">
        <button type="button" onclick={() => (showCreate = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
        <button type="submit" disabled={creating} class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 disabled:opacity-60">
          {creating ? 'Creating...' : 'Create'}
        </button>
      </div>
    </form>
  </Modal>
{/if}

{#if editCat}
  <Modal open={true} onClose={() => (editCat = null)} title="Edit Category" maxWidth="sm" closeLabel="Close edit category modal">
    <form onsubmit={handleSaveEdit} class="space-y-4">
      <div>
        <label for="sec-grp" class="mb-1 block text-xs text-slate-300">Group</label>
        <select id="sec-grp" bind:value={editGroupID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
          {#each groups as g (g.id)}
            <option value={g.id}>{g.name}</option>
          {/each}
        </select>
      </div>
      <div class="grid grid-cols-3 gap-3">
        <div class="col-span-2">
          <label for="sec-name" class="mb-1 block text-xs text-slate-300">Name</label>
          <input id="sec-name" required bind:value={editName} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div>
          <label for="sec-color" class="mb-1 block text-xs text-slate-300">Color</label>
          <input id="sec-color" type="color" bind:value={editColor} class="h-9 w-full cursor-pointer rounded-lg border border-slate-700 bg-slate-950 p-1" />
        </div>
      </div>
      <label class="flex items-center gap-2 text-xs text-slate-300">
        <input type="checkbox" class="accent-emerald-500" bind:checked={editRollover} /> Enable monthly rollover
      </label>
      <label class="flex items-center gap-2 text-xs text-amber-300">
        <input type="checkbox" class="accent-amber-500" bind:checked={editArchived} /> Archive category
      </label>
      <div class="flex justify-end gap-2 pt-2">
        <button type="button" onclick={() => (editCat = null)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
        <button type="submit" disabled={savingEdit} class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 disabled:opacity-60">
          {savingEdit ? 'Saving...' : 'Save'}
        </button>
      </div>
    </form>
  </Modal>
{/if}
