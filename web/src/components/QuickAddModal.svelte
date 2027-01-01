<script lang="ts">
  import { fade, fly } from 'svelte/transition';
  import { X } from '@lucide/svelte';
  import MoneyInput from './MoneyInput.svelte';
  import { api } from '../lib/api';
  import { dollarsToCents, todayISO } from '../lib/format';
  import type { Account, Category, CategoryGroup, Transaction } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let accounts = $state<Account[]>([]);
  let groups = $state<CategoryGroup[]>([]);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state('');

  let type = $state<Transaction['type']>('expense');
  let accountID = $state('');
  let date = $state(todayISO());
  let description = $state('');
  let amount = $state('');
  let categoryID = $state('');
  let notes = $state('');

  let allCategories = $derived.by(() => {
    const out: { group: string; cat: Category }[] = [];
    for (const g of groups) {
      for (const c of g.categories) {
        if (!c.is_archived) out.push({ group: g.name, cat: c });
      }
    }
    return out;
  });

  $effect(() => {
    if (ui.quickAddOpen && !loaded) {
      Promise.all([api.listAccounts(), api.listCategories()])
        .then(([accRes, catRes]) => {
          accounts = accRes.accounts;
          groups = catRes.groups;
          if (!accountID && accounts.length > 0) accountID = accounts[0].id;
          loaded = true;
        })
        .catch(() => {});
    }
    if (ui.quickAddOpen) {
      error = '';
    }
  });

  function close() {
    if (busy) return;
    ui.quickAddOpen = false;
  }

  function onKeydown(e: KeyboardEvent) {
    if (ui.quickAddOpen && e.key === 'Escape') {
      e.preventDefault();
      close();
    }
  }

  async function submit(e: Event) {
    e.preventDefault();
    if (!accountID || !description.trim() || !amount.trim()) return;
    busy = true;
    error = '';
    try {
      let cents = dollarsToCents(amount);
      if (type === 'expense' && cents > 0) cents = -cents;
      if (type === 'income' && cents < 0) cents = -cents;
      await api.createTransaction({
        account_id: accountID,
        date,
        amount_cents: cents,
        display_name: description.trim(),
        category_id: categoryID || undefined,
        type,
        notes: notes.trim() || undefined
      });
      ui.toast.success(`Added ${description.trim()}`);
      description = '';
      amount = '';
      notes = '';
      categoryID = '';
      ui.bumpDataVersion();
      ui.quickAddOpen = false;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create transaction';
    } finally {
      busy = false;
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

{#if ui.quickAddOpen}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    transition:fade={{ duration: 70 }}
    class="modal-scrim fixed inset-0 z-[75] flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4"
    onclick={(e) => {
      if (e.target === e.currentTarget) close();
    }}
  >
    <div
      transition:fly={{ y: 12, duration: 85 }}
      role="dialog"
      aria-modal="true"
      aria-label="Quick add transaction"
      class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-5 shadow-2xl"
    >
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-base font-semibold text-white">Quick Add Transaction</h3>
        <button type="button" onclick={close} class="text-slate-400 hover:text-white" aria-label="Close">
          <X class="h-5 w-5" />
        </button>
      </div>

      {#if error}
        <div class="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 p-2.5 text-xs text-rose-300">{error}</div>
      {/if}

      <form onsubmit={submit} class="space-y-3">
        <div class="grid grid-cols-3 gap-1 rounded-xl border border-slate-800 bg-slate-950 p-1 text-xs font-medium">
          {#each [
            { id: 'expense', label: 'Expense' },
            { id: 'income', label: 'Income' },
            { id: 'transfer', label: 'Transfer' }
          ] as opt}
            <button
              type="button"
              onclick={() => (type = opt.id as Transaction['type'])}
              class="rounded-lg py-1.5 transition {type === opt.id
                ? 'bg-emerald-500 text-slate-950 font-semibold'
                : 'text-slate-400 hover:text-white'}"
            >
              {opt.label}
            </button>
          {/each}
        </div>

        <div>
          <label for="qa-desc" class="mb-1 block text-xs text-slate-300">Description</label>
          <input
            id="qa-desc"
            required
            placeholder="Merchant or description"
            bind:value={description}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-emerald-500"
          />
        </div>

        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="qa-amt" class="mb-1 block text-xs text-slate-300">Amount</label>
            <MoneyInput
              id="qa-amt"
              required
              prefix="$"
              allowCents={true}
              allowNegative={true}
              placeholder="0.00"
              bind:value={amount}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-emerald-500"
            />
          </div>
          <div class="min-w-0">
            <label for="qa-date" class="mb-1 block text-xs text-slate-300">Date</label>
            <input
              id="qa-date"
              required
              type="date"
              bind:value={date}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-emerald-500"
            />
          </div>
        </div>

        <div>
          <label for="qa-account" class="mb-1 block text-xs text-slate-300">Account</label>
          <select
            id="qa-account"
            required
            bind:value={accountID}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            {#if accounts.length === 0}
              <option value="">No accounts yet</option>
            {/if}
            {#each accounts as acc}
              <option value={acc.id}>{acc.name}</option>
            {/each}
          </select>
        </div>

        <div>
          <label for="qa-category" class="mb-1 block text-xs text-slate-300">Category</label>
          <select
            id="qa-category"
            bind:value={categoryID}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            <option value="">Uncategorized</option>
            {#each allCategories as item}
              <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
            {/each}
          </select>
        </div>

        <div>
          <label for="qa-notes" class="mb-1 block text-xs text-slate-300">Notes (optional)</label>
          <input
            id="qa-notes"
            placeholder="Add context..."
            bind:value={notes}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white outline-none focus:border-emerald-500"
          />
        </div>

        <div class="flex justify-end gap-2 pt-1">
          <button
            type="button"
            onclick={close}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={busy || accounts.length === 0}
            class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {busy ? 'Saving...' : 'Save Transaction'}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}
