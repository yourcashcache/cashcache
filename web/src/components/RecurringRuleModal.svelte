<script lang="ts">
  import { Trash2, Unlink } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import MoneyInput from './MoneyInput.svelte';
  import { api } from '../lib/api';
  import { dollarsToCents, todayISO } from '../lib/format';
  import type { Account, Category, CategoryGroup, RecurringRule, Transaction } from '../lib/types';

  const GENERIC_LABELS = new Set([
    'payment',
    'autopay',
    'auto pay',
    'ach payment',
    'online payment',
    'monthly payment',
    'loan payment',
    'bill payment',
    'electronic payment',
    'web payment',
    'payment thank you',
    'transfer',
    'auto transfer',
    'recurring transfer',
    'direct deposit'
  ]);

  let {
    open = true,
    accounts = [],
    groups = [],
    rule = null,
    sourceTransaction = null,
    linkedTransactionId = '',
    onClose,
    onSaved,
    onDeleted,
    onUnlink
  }: {
    open?: boolean;
    accounts: Account[];
    groups: CategoryGroup[];
    rule?: RecurringRule | null;
    sourceTransaction?: Transaction | null;
    linkedTransactionId?: string;
    onClose: () => void;
    onSaved: (saved: RecurringRule, mode: 'create' | 'edit') => void | Promise<void>;
    onDeleted?: (ruleId: string) => void | Promise<void>;
    onUnlink?: () => void | Promise<void>;
  } = $props();

  let isEdit = $derived(rule !== null);

  let name = $state('');
  let accountID = $state('');
  let transferAccountID = $state('');
  let categoryID = $state('');
  let amount = $state('-100.00');
  let type = $state<RecurringRule['type']>('expense');
  let frequency = $state<RecurringRule['frequency']>('monthly');
  let nextDueDate = $state(todayISO());
  let matchPattern = $state('');
  let autoPost = $state(false);
  let isActive = $state(true);
  let linkSimilar = $state(true);
  let saving = $state(false);
  let formError = $state('');

  let allCategories = $derived.by(() => {
    const out: Category[] = [];
    for (const g of groups) {
      for (const c of g.categories) out.push(c);
    }
    return out;
  });

  function normKey(s: string): string {
    return s
      .toLowerCase()
      .replace(/[^a-z\s]+/g, ' ')
      .replace(/\s+/g, ' ')
      .trim();
  }

  function advanceDateOnce(iso: string, freq: RecurringRule['frequency']): string {
    const [yStr, mStr, dStr] = iso.split('-');
    const y = Number(yStr);
    const m = Number(mStr);
    const d = Number(dStr);
    if (!Number.isFinite(y) || !Number.isFinite(m) || !Number.isFinite(d)) return todayISO();

    if (freq === 'daily') {
      const dt = new Date(Date.UTC(y, m - 1, d + 1));
      return dt.toISOString().slice(0, 10);
    }
    if (freq === 'weekly') {
      const dt = new Date(Date.UTC(y, m - 1, d + 7));
      return dt.toISOString().slice(0, 10);
    }
    if (freq === 'biweekly') {
      const dt = new Date(Date.UTC(y, m - 1, d + 14));
      return dt.toISOString().slice(0, 10);
    }
    if (freq === 'semimonthly') {
      if (d < 15) return `${yStr}-${mStr}-15`;
      const dt = new Date(Date.UTC(y, m, 1));
      return dt.toISOString().slice(0, 10);
    }
    const monthsToAdd = freq === 'quarterly' ? 3 : freq === 'yearly' ? 12 : 1;
    const targetMonthDate = new Date(Date.UTC(y, m - 1 + monthsToAdd, 1));
    const ty = targetMonthDate.getUTCFullYear();
    const tm = targetMonthDate.getUTCMonth();
    const dim = new Date(Date.UTC(ty, tm + 1, 0)).getUTCDate();
    const clamped = Math.min(d, dim);
    return new Date(Date.UTC(ty, tm, clamped)).toISOString().slice(0, 10);
  }

  function computeUpcomingDate(anchorISO: string, freq: RecurringRule['frequency']): string {
    const today = todayISO();
    let cur = anchorISO || today;
    for (let i = 0; i < 60 && cur < today; i++) {
      const next = advanceDateOnce(cur, freq);
      if (!next || next <= cur) break;
      cur = next;
    }
    return cur;
  }

  $effect(() => {
    if (!open) return;
    formError = '';
    saving = false;
    if (rule) {
      name = rule.name;
      accountID = rule.account_id;
      transferAccountID = rule.transfer_account_id ?? '';
      categoryID = rule.category_id ?? '';
      amount = (rule.amount_cents / 100).toFixed(2);
      type = rule.type;
      frequency = rule.frequency;
      nextDueDate = rule.next_due_date;
      matchPattern = rule.match_merchant_pattern ?? '';
      autoPost = rule.auto_post;
      isActive = rule.is_active;
      linkSimilar = false;
    } else if (sourceTransaction) {
      const rawName = (sourceTransaction.merchant_name || sourceTransaction.display_name || '').trim();
      const acc = accounts.find((a) => a.id === sourceTransaction.account_id);
      const isGeneric = GENERIC_LABELS.has(normKey(rawName));
      name = isGeneric && acc ? `${acc.name} ${rawName}` : rawName;
      matchPattern = rawName;
      accountID = sourceTransaction.account_id;
      transferAccountID = '';
      categoryID = sourceTransaction.category_id ?? '';
      amount = (sourceTransaction.amount_cents / 100).toFixed(2);
      const isLoanPayment =
        (acc?.type === 'loan' || acc?.type === 'liability') && sourceTransaction.amount_cents < 0;
      const isCategorizedTransfer =
        sourceTransaction.type === 'transfer' &&
        !sourceTransaction.transfer_pair_id &&
        Boolean(sourceTransaction.category_id) &&
        sourceTransaction.amount_cents < 0;
      if (sourceTransaction.type === 'transfer' && (isLoanPayment || isCategorizedTransfer)) {
        type = 'expense';
      } else {
        type = sourceTransaction.type;
      }
      frequency = 'monthly';
      nextDueDate = computeUpcomingDate(sourceTransaction.date, 'monthly');
      autoPost = false;
      isActive = true;
      linkSimilar = true;
    } else {
      name = '';
      accountID = accounts[0]?.id ?? '';
      transferAccountID = '';
      categoryID = '';
      amount = '-100.00';
      type = 'expense';
      frequency = 'monthly';
      nextDueDate = todayISO();
      matchPattern = '';
      autoPost = false;
      isActive = true;
      linkSimilar = false;
    }
  });

  function onFrequencyChange() {
    if (!isEdit && sourceTransaction) {
      nextDueDate = computeUpcomingDate(sourceTransaction.date, frequency);
    }
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    if (!name.trim()) {
      formError = 'Rule name is required.';
      return;
    }
    if (!accountID) {
      formError = 'Select an account.';
      return;
    }
    let cents = dollarsToCents(amount);
    if (cents === 0) {
      formError = 'Enter a non-zero amount.';
      return;
    }
    if (type === 'expense' && cents > 0) cents = -cents;
    if (type === 'income' && cents < 0) cents = -cents;

    saving = true;
    formError = '';
    try {
      const payload: Record<string, unknown> = {
        name: name.trim(),
        account_id: accountID,
        transfer_account_id: type === 'transfer' && transferAccountID ? transferAccountID : null,
        category_id: categoryID || null,
        amount_cents: cents,
        type,
        frequency,
        auto_post: autoPost,
        is_active: isActive,
        match_merchant_pattern: matchPattern.trim() || null,
        match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(cents) * 0.15))
      };

      if (rule) {
        payload.next_due_date = nextDueDate;
        const updated = await api.updateRecurring(rule.id, payload);
        await onSaved(updated, 'edit');
      } else {
        payload.start_date = nextDueDate;
        if (sourceTransaction) {
          payload.source_transaction_id = sourceTransaction.id;
          payload.link_similar_transactions = linkSimilar;
        }
        const created = await api.createRecurring(payload);
        await onSaved(created, 'create');
      }
      onClose();
    } catch (err) {
      formError = err instanceof Error ? err.message : 'Failed to save recurring rule';
    } finally {
      saving = false;
    }
  }

  let modalTitle = $derived(
    isEdit
      ? 'Edit Recurring Rule'
      : sourceTransaction
        ? 'Make Transaction Recurring'
        : 'New Recurring Rule'
  );
  let modalSubtitle = $derived(
    !isEdit && sourceTransaction
      ? `From ${sourceTransaction.display_name} on ${sourceTransaction.date}`
      : isEdit && rule?.account_name
        ? rule.account_name
        : ''
  );
</script>

{#if open}
  <Modal
    open={true}
    onClose={onClose}
    title={modalTitle}
    subtitle={modalSubtitle}
    maxWidth="md"
    closeDisabled={saving}
    closeLabel="Close recurring rule modal"
  >
    {#if formError}
      <div class="mb-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
        {formError}
      </div>
    {/if}

    <form onsubmit={handleSubmit} class="space-y-4">
      <div>
        <label for="rec-modal-name" class="mb-1 block text-xs text-slate-300">Rule Name</label>
        <input
          id="rec-modal-name"
          required
          bind:value={name}
          placeholder="Mortgage, Rent, Paycheck, Auto-Save..."
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
        />
      </div>

      <div class="grid grid-cols-2 gap-3">
        <div class="min-w-0">
          <label for="rec-modal-type" class="mb-1 block text-xs text-slate-300">Type</label>
          <select
            id="rec-modal-type"
            bind:value={type}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            <option value="expense">Expense</option>
            <option value="income">Income</option>
            <option value="transfer">Transfer</option>
            <option value="investment">Investment</option>
          </select>
        </div>
        <div class="min-w-0">
          <label for="rec-modal-amt" class="mb-1 block text-xs text-slate-300">Amount</label>
          <MoneyInput
            id="rec-modal-amt"
            required
            prefix="$"
            allowCents={true}
            allowNegative={true}
            bind:value={amount}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div class="min-w-0">
          <label for="rec-modal-acc" class="mb-1 block text-xs text-slate-300">Account</label>
          <select
            id="rec-modal-acc"
            required
            bind:value={accountID}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            {#each accounts as acc}
              <option value={acc.id}>{acc.name}</option>
            {/each}
          </select>
        </div>
        <div class="min-w-0">
          <label for="rec-modal-freq" class="mb-1 block text-xs text-slate-300">Frequency</label>
          <select
            id="rec-modal-freq"
            bind:value={frequency}
            onchange={onFrequencyChange}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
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
          <label for="rec-modal-dest" class="mb-1 block text-xs text-slate-300">Transfer Destination Account</label>
          <select
            id="rec-modal-dest"
            bind:value={transferAccountID}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            <option value="">None</option>
            {#each accounts as acc}
              <option value={acc.id}>{acc.name}</option>
            {/each}
          </select>
        </div>
      {/if}

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div class="min-w-0">
          <label for="rec-modal-date" class="mb-1 block text-xs text-slate-300">
            {isEdit ? 'Next Due Date' : 'Next / First Due Date'}
          </label>
          <input
            id="rec-modal-date"
            type="date"
            required
            bind:value={nextDueDate}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="min-w-0">
          <label for="rec-modal-cat" class="mb-1 block text-xs text-slate-300">Category</label>
          <select
            id="rec-modal-cat"
            bind:value={categoryID}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            <option value="">None</option>
            {#each allCategories as c}
              <option value={c.id}>{c.name}</option>
            {/each}
          </select>
        </div>
      </div>

      <div>
        <label for="rec-modal-pat" class="mb-1 block text-xs text-slate-300">
          Auto-Match Pattern <span class="text-slate-500">(optional)</span>
        </label>
        <input
          id="rec-modal-pat"
          bind:value={matchPattern}
          placeholder="e.g. Payment (matches synced bank descriptions)"
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-600"
        />
        <p class="mt-1 text-[11px] text-slate-500">
          Used when reconciling future synced transactions so generic labels like "Payment" still match.
        </p>
      </div>

      <div class="space-y-2 pt-0.5">
        {#if !isEdit && sourceTransaction}
          <label class="flex items-center gap-2 text-xs text-slate-300">
            <input type="checkbox" bind:checked={linkSimilar} />
            Also link past matching transactions on this account
          </label>
        {/if}
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={autoPost} />
          Auto-post transaction &amp; update manual balance on due date
        </label>
        {#if isEdit}
          <label class="flex items-center gap-2 text-xs text-slate-300">
            <input type="checkbox" bind:checked={isActive} />
            Active (include in projections &amp; upcoming bills)
          </label>
        {/if}
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 pt-2">
        <div class="flex items-center gap-2">
          {#if isEdit && linkedTransactionId && onUnlink}
            <button
              type="button"
              disabled={saving}
              onclick={() => void onUnlink?.()}
              class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-2 text-xs text-slate-300 hover:bg-slate-800 disabled:opacity-60"
            >
              <Unlink class="h-3.5 w-3.5" />
              Unlink
            </button>
          {/if}
          {#if isEdit && rule && onDeleted}
            <button
              type="button"
              disabled={saving}
              onclick={() => void onDeleted?.(rule.id)}
              class="inline-flex items-center gap-1 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-2 text-xs text-rose-300 hover:bg-rose-500/20 disabled:opacity-60"
            >
              <Trash2 class="h-3.5 w-3.5" />
              Delete
            </button>
          {/if}
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            disabled={saving}
            onclick={onClose}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300 hover:bg-slate-800 disabled:opacity-60"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={saving}
            class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
          >
            {saving ? 'Saving...' : isEdit ? 'Save Changes' : 'Create Rule'}
          </button>
        </div>
      </div>
    </form>
  </Modal>
{/if}
