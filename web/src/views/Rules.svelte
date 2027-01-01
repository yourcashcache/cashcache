<script lang="ts">
  import { onMount } from 'svelte';
  import Modal from '../components/Modal.svelte';
  import { Pencil, Play, Plus, Sparkles, Tag as TagIcon, Trash2, X } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { formatMoney, safeHexColor } from '../lib/format';
  import type {
    Account,
    Category,
    CategoryGroup,
    Rule,
    RuleApplyResult,
    RuleCondition,
    Tag
  } from '../lib/types';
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
  let accounts = $state<Account[]>([]);
  let error = $state('');
  let notice = $state('');

  let showRuleModal = $state(false);
  let editingRuleID = $state<string | null>(null);
  let ruleName = $state('');
  let rulePriority = $state(100);
  let ruleEnabled = $state(true);
  let matchMode = $state<'all' | 'any'>('all');
  let criteria = $state<RuleCondition[]>([
    { field: 'description', op: 'contains', value: '' }
  ]);
  let actDisplayName = $state('');
  let actCategoryID = $state('');
  let actSetType = $state('');
  let actTagIDs = $state<string[]>([]);
  let actExclude = $state(false);

  let previewResult = $state<RuleApplyResult | null>(null);

  let newTagName = $state('');
  let newTagColor = $state('#0ea5e9');

  const TXN_TYPES = ['expense', 'income', 'transfer', 'investment'] as const;

  let allCategories = $derived.by(() => {
    const out: { group: string; cat: Category }[] = [];
    for (const g of groups) {
      for (const c of g.categories) out.push({ group: g.name, cat: c });
    }
    return out;
  });

  let categoryMap = $derived.by(() => {
    const m = new Map<string, string>();
    for (const g of groups) {
      for (const c of g.categories) m.set(c.id, c.name);
    }
    return m;
  });

  let tagMap = $derived.by(() => {
    const m = new Map<string, Tag>();
    for (const t of tags) m.set(t.id, t);
    return m;
  });

  let accountMap = $derived.by(() => {
    const m = new Map<string, string>();
    for (const a of accounts) m.set(a.id, a.custom_name || a.name);
    return m;
  });

  function opsForField(field: RuleCondition['field']): { value: RuleCondition['op']; label: string }[] {
    if (field === 'amount_cents') {
      return [
        { value: 'equals', label: '=' },
        { value: 'gt', label: '>' },
        { value: 'gte', label: '>=' },
        { value: 'lt', label: '<' },
        { value: 'lte', label: '<=' }
      ];
    }
    if (field === 'type' || field === 'account_id') {
      return [{ value: 'equals', label: 'Equals' }];
    }
    return [
      { value: 'contains', label: 'Contains' },
      { value: 'equals', label: 'Equals' },
      { value: 'starts_with', label: 'Starts with' },
      { value: 'regex', label: 'Regex' }
    ];
  }

  function handleFieldChange(idx: number, nextField: RuleCondition['field']) {
    const ops = opsForField(nextField);
    const current = criteria[idx];
    const nextOp = ops.some((o) => o.value === current.op) ? current.op : ops[0].value;
    criteria = criteria.map((c, i) =>
      i === idx ? { field: nextField, op: nextOp, value: nextField === current.field ? c.value : '' } : c
    );
  }

  function addCriterion() {
    criteria = [...criteria, { field: 'description', op: 'contains', value: '' }];
  }

  function removeCriterion(idx: number) {
    if (criteria.length <= 1) return;
    criteria = criteria.filter((_, i) => i !== idx);
  }

  function toggleTagID(id: string) {
    if (actTagIDs.includes(id)) {
      actTagIDs = actTagIDs.filter((t) => t !== id);
    } else {
      actTagIDs = [...actTagIDs, id];
    }
  }

  function formatConditionLabel(c: RuleCondition): string {
    if (c.field === 'account_id') {
      return `account = "${accountMap.get(c.value) || c.value}"`;
    }
    if (c.field === 'amount_cents') {
      const cents = Number(c.value);
      const disp = Number.isFinite(cents) ? formatMoney(cents) : c.value;
      return `amount ${c.op} ${disp}`;
    }
    return `${c.field} ${c.op} "${c.value}"`;
  }

  function formatActionsSummary(rule: Rule): string[] {
    const parts: string[] = [];
    if (rule.actions.set_category_id) {
      parts.push(`Category: ${categoryMap.get(rule.actions.set_category_id) || 'Unknown'}`);
    }
    if (rule.actions.set_display_name) {
      parts.push(`Rename: "${rule.actions.set_display_name}"`);
    }
    if (rule.actions.set_type) {
      parts.push(`Type: ${rule.actions.set_type}`);
    }
    if (rule.actions.add_tag_ids && rule.actions.add_tag_ids.length > 0) {
      const names = rule.actions.add_tag_ids
        .map((id) => tagMap.get(id)?.name)
        .filter((n): n is string => Boolean(n))
        .map((n) => `#${n}`);
      if (names.length > 0) parts.push(`Tags: ${names.join(', ')}`);
    }
    if (rule.actions.set_excluded_from_budget) {
      parts.push('Exclude from budget');
    }
    return parts;
  }

  function openNewRule(pattern = '') {
    editingRuleID = null;
    ruleName = pattern ? `Match ${pattern}` : '';
    rulePriority = 100;
    ruleEnabled = true;
    matchMode = 'all';
    criteria = [{ field: 'description', op: 'contains', value: pattern }];
    actDisplayName = '';
    actCategoryID = '';
    actSetType = '';
    actTagIDs = [];
    actExclude = false;
    showRuleModal = true;
  }

  function openEditRule(rule: Rule) {
    editingRuleID = rule.id;
    ruleName = rule.name;
    rulePriority = rule.priority;
    ruleEnabled = rule.is_enabled;
    matchMode = rule.conditions.match_mode === 'any' ? 'any' : 'all';
    criteria =
      rule.conditions.criteria.length > 0
        ? rule.conditions.criteria.map((c) => ({ ...c }))
        : [{ field: 'description', op: 'contains', value: '' }];
    actDisplayName = rule.actions.set_display_name ?? '';
    actCategoryID = rule.actions.set_category_id ?? '';
    actSetType = rule.actions.set_type ?? '';
    actTagIDs = [...(rule.actions.add_tag_ids ?? [])];
    actExclude = Boolean(rule.actions.set_excluded_from_budget);
    showRuleModal = true;
  }

  async function load() {
    error = '';
    try {
      const [rRes, tRes, cRes, aRes] = await Promise.all([
        api.listRules(),
        api.listTags(),
        api.listCategories(),
        api.listAccounts()
      ]);
      rules = rRes.rules;
      tags = tRes.tags;
      groups = cRes.groups;
      accounts = aRes.accounts;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load rules and tags';
    }
  }

  async function handleSaveRule(e: Event) {
    e.preventDefault();
    error = '';
    const trimmedName = ruleName.trim();
    const cleanCriteria = criteria
      .map((c) => ({ ...c, value: c.value.trim() }))
      .filter((c) => c.value !== '');
    if (!trimmedName) {
      error = 'Rule name is required';
      return;
    }
    if (cleanCriteria.length === 0) {
      error = 'At least one match condition with a value is required';
      return;
    }

    const payload = {
      name: trimmedName,
      priority: Number(rulePriority) || 0,
      conditions: {
        match_mode: matchMode,
        criteria: cleanCriteria
      },
      actions: {
        set_display_name: actDisplayName.trim() || null,
        set_category_id: actCategoryID || null,
        set_type: actSetType || null,
        add_tag_ids: actTagIDs,
        set_excluded_from_budget: actExclude ? true : null
      },
      is_enabled: ruleEnabled
    };

    try {
      if (editingRuleID) {
        await api.updateRule(editingRuleID, payload);
        ui.toast.success(`Updated rule "${trimmedName}"`);
      } else {
        await api.createRule(payload);
        ui.toast.success(`Created rule "${trimmedName}"`);
      }
      showRuleModal = false;
      editingRuleID = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save rule';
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
      openNewRule(prefillPattern);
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
        onclick={() => openNewRule()}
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
                  If ({rule.conditions.match_mode === 'any' ? 'any' : 'all'}):
                  {#each rule.conditions.criteria as c}
                    <code class="mr-1 inline-block max-w-full break-all rounded bg-slate-950 px-1.5 py-0.5 text-slate-300">{formatConditionLabel(c)}</code>
                  {/each}
                </div>
                {#if formatActionsSummary(rule).length > 0}
                  <div class="mt-1 flex flex-wrap gap-1.5 text-[11px] text-emerald-300/90">
                    {#each formatActionsSummary(rule) as part}
                      <span class="rounded bg-emerald-500/10 px-1.5 py-0.5">{part}</span>
                    {/each}
                  </div>
                {/if}
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <button
                  onclick={() => openEditRule(rule)}
                  class="rounded border border-slate-700 p-1.5 text-slate-300 hover:bg-slate-800 hover:text-white"
                  title="Edit rule"
                  aria-label="Edit rule {rule.name}"
                >
                  <Pencil class="h-3.5 w-3.5" />
                </button>
                <button onclick={() => toggleRule(rule)} class="rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-slate-800">
                  {rule.is_enabled ? 'Disable' : 'Enable'}
                </button>
                <button onclick={() => runRules(rule.id, true)} class="rounded border border-slate-700 p-1.5 text-sky-300 hover:bg-slate-800" title="Preview rule" aria-label="Preview rule {rule.name}">
                  <Sparkles class="h-3.5 w-3.5" />
                </button>
                <button onclick={() => runRules(rule.id, false)} class="rounded border border-slate-700 p-1.5 text-emerald-400 hover:bg-slate-800" title="Run now" aria-label="Run rule {rule.name}">
                  <Play class="h-3.5 w-3.5" />
                </button>
                <button onclick={() => deleteRule(rule)} class="rounded p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400" title="Delete rule" aria-label="Delete rule {rule.name}">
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
              <button onclick={() => handleDeleteTag(tag)} class="text-slate-500 hover:text-rose-400" aria-label="Delete tag {tag.name}"><X class="h-3 w-3" /></button>
            </span>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

{#if showRuleModal}
  <Modal
    open={true}
    onClose={() => (showRuleModal = false)}
    title={editingRuleID ? 'Edit Auto-Categorization Rule' : 'New Auto-Categorization Rule'}
    maxWidth="lg"
    closeLabel="Close rule modal"
  >
    <form onsubmit={handleSaveRule} class="space-y-4">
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

      <div class="space-y-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <label for="r-match-mode" class="text-xs font-medium text-slate-300">Match</label>
            <select
              id="r-match-mode"
              bind:value={matchMode}
              class="rounded-md border border-slate-700 bg-slate-900 px-2 py-1 text-xs text-white"
            >
              <option value="all">ALL conditions</option>
              <option value="any">ANY condition</option>
            </select>
          </div>
          <button
            type="button"
            onclick={addCriterion}
            class="inline-flex items-center gap-1 rounded-md border border-slate-700 px-2 py-1 text-[11px] text-slate-200 hover:bg-slate-800"
          >
            <Plus class="h-3 w-3" /> Add Condition
          </button>
        </div>

        {#each criteria as crit, idx}
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-12 sm:items-center">
            <select
              aria-label="Condition {idx + 1} field"
              value={crit.field}
              onchange={(e) => handleFieldChange(idx, (e.currentTarget as HTMLSelectElement).value as RuleCondition['field'])}
              class="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-white sm:col-span-3"
            >
              <option value="description">Description</option>
              <option value="merchant">Merchant</option>
              <option value="amount_cents">Amount (¢)</option>
              <option value="type">Type</option>
              <option value="account_id">Account</option>
            </select>
            <select
              aria-label="Condition {idx + 1} operator"
              bind:value={crit.op}
              class="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-white sm:col-span-3"
            >
              {#each opsForField(crit.field) as op}
                <option value={op.value}>{op.label}</option>
              {/each}
            </select>
            <div class="flex items-center gap-1.5 sm:col-span-6">
              {#if crit.field === 'type'}
                <select
                  aria-label="Condition {idx + 1} value"
                  bind:value={crit.value}
                  class="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-white"
                >
                  <option value="">Select type…</option>
                  {#each TXN_TYPES as tt}
                    <option value={tt}>{tt}</option>
                  {/each}
                </select>
              {:else if crit.field === 'account_id'}
                <select
                  aria-label="Condition {idx + 1} account"
                  bind:value={crit.value}
                  class="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-white"
                >
                  <option value="">Select account…</option>
                  {#each accounts as acc}
                    <option value={acc.id}>{acc.custom_name || acc.name}</option>
                  {/each}
                </select>
              {:else}
                <input
                  aria-label="Condition {idx + 1} value"
                  required={idx === 0}
                  bind:value={crit.value}
                  placeholder={crit.field === 'amount_cents' ? '-5000' : 'wholefds'}
                  class="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-white"
                />
              {/if}
              {#if criteria.length > 1}
                <button
                  type="button"
                  onclick={() => removeCriterion(idx)}
                  aria-label="Remove condition {idx + 1}"
                  class="shrink-0 rounded p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                >
                  <X class="h-3.5 w-3.5" />
                </button>
              {/if}
            </div>
          </div>
        {/each}
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label for="r-disp" class="mb-1 block text-xs text-slate-300">Set Display Name (optional)</label>
          <input id="r-disp" bind:value={actDisplayName} placeholder="Whole Foods Market" class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div>
          <label for="r-set-type" class="mb-1 block text-xs text-slate-300">Set Type (optional)</label>
          <select id="r-set-type" bind:value={actSetType} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            <option value="">No change</option>
            {#each TXN_TYPES as tt}
              <option value={tt}>{tt}</option>
            {/each}
          </select>
        </div>
      </div>

      <div>
        <label for="r-cat" class="mb-1 block text-xs text-slate-300">Set Category</label>
        <select id="r-cat" bind:value={actCategoryID} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
          <option value="">None</option>
          {#each allCategories as item}
            <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
          {/each}
        </select>
      </div>

      {#if tags.length > 0}
        <div>
          <div class="mb-1.5 text-xs text-slate-300">Add Tags (optional)</div>
          <div class="flex flex-wrap gap-1.5">
            {#each tags as tg}
              <button
                type="button"
                onclick={() => toggleTagID(tg.id)}
                class="rounded-full border px-2.5 py-1 text-xs transition {actTagIDs.includes(tg.id)
                  ? 'border-emerald-500/60 bg-emerald-500/20 text-emerald-200'
                  : 'border-slate-700 bg-slate-950 text-slate-400 hover:border-slate-600'}"
              >
                #{tg.name}
              </button>
            {/each}
          </div>
        </div>
      {/if}

      <div class="flex flex-wrap items-center gap-4">
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={actExclude} /> Exclude from budget
        </label>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={ruleEnabled} /> Enabled
        </label>
      </div>

      <div class="flex justify-end gap-2 pt-2">
        <button type="button" onclick={() => (showRuleModal = false)} class="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-300">Cancel</button>
        <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">
          {editingRuleID ? 'Save Changes' : 'Create Rule'}
        </button>
      </div>
    </form>
  </Modal>
{/if}

{#if previewResult}
  <Modal open={true} onClose={() => (previewResult = null)} title="Dry-Run Preview" maxWidth="lg" headerClass="mb-3" closeLabel="Close dry-run preview modal">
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
  </Modal>
{/if}
