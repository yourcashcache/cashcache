<script lang="ts">
  import { onMount } from 'svelte';
  import { Play, Plus, Sparkles, Tag as TagIcon, Trash2, X } from 'lucide-svelte';
  import { api } from '../lib/api';
  import { formatMoney, safeHexColor } from '../lib/format';
  import type { Category, CategoryGroup, Rule, RuleApplyResult, Tag } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    prefillPattern = '',
    onClearPrefill
  }: {
    prefillPattern?: string;
    onClearPrefill?: () => void;
  } = $props();

  let rules = $state<Rule[]>([]);
  let tags = $state<Tag[]>([]);
  let groups = $state<CategoryGroup[]>([]);
  let error = $state('');
  let notice = $state('');

  let showRuleModal = $state(false);
  let ruleName = $state('');
  let rulePriority = $state(100);
  let condField = $state<'description' | 'merchant' | 'type'>('description');
  let condOp = $state<'contains' | 'equals' | 'starts_with' | 'regex'>('contains');
  let condValue = $state('');
  let actDisplayName = $state('');
  let actCategoryID = $state('');
  let actTagID = $state('');
  let actExclude = $state(false);

  let previewResult = $state<RuleApplyResult | null>(null);

  let newTagName = $state('');
  let newTagColor = $state('#0ea5e9');

  let allCategories = $derived.by(() => {
    const out: { group: string; cat: Category }[] = [];
    for (const g of groups) {
      for (const c of g.categories) out.push({ group: g.name, cat: c });
    }
    return out;
  });

  async function load() {
    error = '';
    try {
      const [rRes, tRes, cRes] = await Promise.all([api.listRules(), api.listTags(), api.listCategories()]);
      rules = rRes.rules;
      tags = tRes.tags;
      groups = cRes.groups;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load rules and tags';
    }
  }

  async function handleCreateRule(e: Event) {
    e.preventDefault();
    try {
      await api.createRule({
        name: ruleName,
        priority: rulePriority,
        conditions: {
          match_mode: 'all',
          criteria: [{ field: condField, op: condOp, value: condValue }]
        },
        actions: {
          set_display_name: actDisplayName.trim() || null,
          set_category_id: actCategoryID || null,
          add_tag_ids: actTagID ? [actTagID] : [],
          set_excluded_from_budget: actExclude ? true : null
        },
        is_enabled: true
      });
      showRuleModal = false;
      ruleName = '';
      condValue = '';
      actDisplayName = '';
      actCategoryID = '';
      actTagID = '';
      actExclude = false;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create rule';
    }
  }

  async function toggleRule(rule: Rule) {
    try {
      await api.updateRule(rule.id, { is_enabled: !rule.is_enabled });
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update rule';
    }
  }

  async function deleteRule(rule: Rule) {
    const ok = await ui.confirmDialog({
      title: 'Delete rule',
      message: `Delete rule "${rule.name}"?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    await api.deleteRule(rule.id);
    ui.toast.success(`Deleted rule "${rule.name}"`);
    await load();
  }

  async function runRules(ruleID: string, dryRun: boolean) {
    error = '';
    notice = '';
    try {
      const res = await api.applyRules({ rule_id: ruleID, dry_run: dryRun, overwrite_existing: false });
      if (dryRun) {
        previewResult = res;
      } else {
        previewResult = null;
        notice = `Applied rules to ${res.applied_count} transaction(s) (${res.matched_count} matched of ${res.scanned_count} scanned).`;
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed running rules';
    }
  }

  async function handleCreateTag(e: Event) {
    e.preventDefault();
    if (!newTagName.trim()) return;
    try {
      await api.createTag(newTagName.trim(), newTagColor);
      newTagName = '';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create tag';
    }
  }

  async function handleDeleteTag(tag: Tag) {
    const ok = await ui.confirmDialog({
      title: 'Delete tag',
      message: `Delete tag "#${tag.name}"?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    await api.deleteTag(tag.id);
    ui.toast.success(`Deleted "#${tag.name}"`);
    await load();
  }

  onMount(async () => {
    await load();
    if (prefillPattern) {
      ruleName = `Match ${prefillPattern}`;
      condValue = prefillPattern;
      showRuleModal = true;
      onClearPrefill?.();
    }
  });
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Rules &amp; Tags</h2>
      <p class="text-sm text-slate-400">Auto-categorize incoming bank &amp; CSV transactions</p>
    </div>
    <div class="flex gap-2">
      <button
        onclick={() => runRules('', true)}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
      >
        <Sparkles class="h-3.5 w-3.5" />
        Preview All
      </button>
      <button
        onclick={() => (showRuleModal = true)}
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

  <div class="grid gap-6 lg:grid-cols-3">
    <!-- Rules List -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5 lg:col-span-2">
      <h3 class="mb-3 text-sm font-semibold text-white">Categorization Rules</h3>
      {#if rules.length === 0}
        <p class="py-6 text-sm text-slate-500">No rules yet. Create one to auto-rename, categorize, or tag transactions.</p>
      {:else}
        <div class="divide-y divide-slate-800/80">
          {#each rules as rule}
            <div class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">P{rule.priority}</span>
                  <span class="break-words font-medium {rule.is_enabled ? 'text-white' : 'text-slate-500 line-through'}">{rule.name}</span>
                </div>
                <div class="mt-1 text-xs text-slate-400">
                  If
                  {#each rule.conditions.criteria as c}
                    <code class="mr-1 inline-block max-w-full break-all rounded bg-slate-950 px-1.5 py-0.5 text-slate-300">{c.field} {c.op} "{c.value}"</code>
                  {/each}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <button onclick={() => toggleRule(rule)} class="rounded border border-slate-700 px-2 py-1 text-xs text-slate-300">
                  {rule.is_enabled ? 'Disable' : 'Enable'}
                </button>
                <button onclick={() => runRules(rule.id, true)} class="rounded border border-slate-700 p-1.5 text-sky-300 hover:bg-slate-800" title="Preview rule">
                  <Sparkles class="h-3.5 w-3.5" />
                </button>
                <button onclick={() => runRules(rule.id, false)} class="rounded border border-slate-700 p-1.5 text-emerald-400 hover:bg-slate-800" title="Run now">
                  <Play class="h-3.5 w-3.5" />
                </button>
                <button onclick={() => deleteRule(rule)} class="rounded p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400" title="Delete rule">
                  <Trash2 class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Tags Manager -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex items-center gap-2">
        <TagIcon class="h-4 w-4 text-emerald-400" />
        <h3 class="text-sm font-semibold text-white">Tags</h3>
      </div>

      <form onsubmit={handleCreateTag} class="mb-4 flex gap-2">
        <input
          bind:value={newTagName}
          aria-label="New tag name"
          placeholder="vacation-2026"
          class="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white"
        />
        <input
          type="color"
          bind:value={newTagColor}
          aria-label="Tag color"
          title="Tag color"
          class="h-8 w-8 shrink-0 rounded border border-slate-700 bg-slate-950"
        />
        <button type="submit" class="shrink-0 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950">Add</button>
      </form>

      {#if tags.length === 0}
        <p class="text-xs text-slate-500">No tags created yet.</p>
      {:else}
        <div class="flex flex-wrap gap-2">
          {#each tags as tag}
            <span class="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200">
              <span class="h-2 w-2 rounded-full" style:background-color={safeHexColor(tag.color)}></span>
              #{tag.name}
              <button onclick={() => handleDeleteTag(tag)} class="text-slate-500 hover:text-rose-400"><X class="h-3 w-3" /></button>
            </span>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

{#if showRuleModal}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">New Auto-Categorization Rule</h3>
        <button onclick={() => (showRuleModal = false)} class="text-slate-400 hover:text-white"><X class="h-5 w-5" /></button>
      </div>
      <form onsubmit={handleCreateRule} class="space-y-4">
        <div class="grid grid-cols-3 gap-3">
          <div class="col-span-2">
            <label for="r-name" class="mb-1 block text-xs text-slate-300">Rule Name</label>
            <input id="r-name" required bind:value={ruleName} placeholder="Whole Foods" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div>
            <label for="r-prio" class="mb-1 block text-xs text-slate-300">Priority</label>
            <input id="r-prio" type="number" bind:value={rulePriority} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="r-field" class="mb-1 block text-xs text-slate-300">Field</label>
            <select id="r-field" bind:value={condField} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="description">Description</option>
              <option value="merchant">Merchant</option>
              <option value="type">Type</option>
            </select>
          </div>
          <div>
            <label for="r-op" class="mb-1 block text-xs text-slate-300">Operator</label>
            <select id="r-op" bind:value={condOp} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="contains">Contains</option>
              <option value="equals">Equals</option>
              <option value="starts_with">Starts with</option>
              <option value="regex">Regex</option>
            </select>
          </div>
        </div>
        <div>
          <label for="r-val" class="mb-1 block text-xs text-slate-300">Match Value</label>
          <input id="r-val" required bind:value={condValue} placeholder="wholefds" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div>
          <label for="r-disp" class="mb-1 block text-xs text-slate-300">Set Display Name (optional)</label>
          <input id="r-disp" bind:value={actDisplayName} placeholder="Whole Foods Market" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="r-cat" class="mb-1 block text-xs text-slate-300">Set Category</label>
            <select id="r-cat" bind:value={actCategoryID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="">None</option>
              {#each allCategories as item}
                <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
              {/each}
            </select>
          </div>
          <div>
            <label for="r-tag" class="mb-1 block text-xs text-slate-300">Add Tag</label>
            <select id="r-tag" bind:value={actTagID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
              <option value="">None</option>
              {#each tags as tg}
                <option value={tg.id}>#{tg.name}</option>
              {/each}
            </select>
          </div>
        </div>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={actExclude} /> Exclude from budget
        </label>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showRuleModal = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Create Rule</button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if previewResult}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-lg rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-3 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Dry-Run Preview</h3>
        <button onclick={() => (previewResult = null)} class="text-slate-400 hover:text-white"><X class="h-5 w-5" /></button>
      </div>
      <p class="mb-3 text-xs text-slate-400">
        Matched <strong>{previewResult.matched_count}</strong> of {previewResult.scanned_count} unmodified transactions.
      </p>
      <div class="max-h-64 space-y-1.5 overflow-y-auto text-xs">
        {#each previewResult.matches as m}
          <div class="flex items-center justify-between gap-3 rounded bg-slate-950 px-3 py-2">
            <div class="min-w-0 flex-1">
              <div class="truncate font-medium text-slate-100">{m.display_name}</div>
              <div class="text-slate-500">{m.date}</div>
            </div>
            <div class="shrink-0 whitespace-nowrap tabular-nums text-slate-200">{formatMoney(m.amount_cents)}</div>
          </div>
        {/each}
      </div>
      <div class="mt-4 flex justify-end gap-2">
        <button onclick={() => (previewResult = null)} class="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300">Close</button>
        <button onclick={() => runRules('', false)} class="rounded-lg bg-emerald-500 px-4 py-1.5 text-xs font-semibold text-slate-950">Apply to Unmodified</button>
      </div>
    </div>
  </div>
{/if}
