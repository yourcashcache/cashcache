<script lang="ts">
  import Modal from './Modal.svelte';
  import MoneyInput from './MoneyInput.svelte';
  import { centsToMoneyInput, dollarsToCents, formatMoney, todayISO } from '../lib/format';
  import type { Account } from '../lib/types';

  let {
    account,
    title = 'Update Balance',
    valueLabel = 'Balance ($)',
    fullValueLabel = 'Full (100%) Balance / Value ($)',
    dateLabel = 'Snapshot Date',
    submitLabel = 'Save Snapshot',
    idPrefix = 'bal',
    onClose,
    onSave
  }: {
    account: Account | null;
    title?: string;
    valueLabel?: string;
    fullValueLabel?: string;
    dateLabel?: string;
    submitLabel?: string;
    idPrefix?: string;
    onClose: () => void;
    onSave: (balanceCents: number, snapshotDate: string) => Promise<void> | void;
  } = $props();

  let value = $state('');
  let date = $state(todayISO());
  let busy = $state(false);
  let lastAccountID = $state<string | null>(null);

  $effect(() => {
    const id = account?.id ?? null;
    if (id !== lastAccountID) {
      lastAccountID = id;
      if (account) {
        value = centsToMoneyInput(account.current_balance_cents, { allowCents: true });
        date = todayISO();
      }
    }
  });

  async function handleSubmit(e: Event) {
    e.preventDefault();
    if (!account || busy) return;
    busy = true;
    try {
      await onSave(dollarsToCents(value), date);
    } finally {
      busy = false;
    }
  }
</script>

{#if account}
  <Modal open={true} onClose={onClose} closeDisabled={busy} {title} maxWidth="sm" headerClass="mb-3">
    <p class="mb-3 text-xs text-slate-400">{account.name}</p>
    <form onsubmit={handleSubmit} class="space-y-4">
      <div>
        <label for="{idPrefix}-val" class="mb-1 block text-xs text-slate-300">
          {(account.ownership_pct ?? 100) < 100 ? fullValueLabel : valueLabel}
        </label>
        <MoneyInput
          id="{idPrefix}-val"
          required
          prefix="$"
          allowCents={true}
          allowNegative={true}
          bind:value
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
        />
        {#if (account.ownership_pct ?? 100) < 100}
          <p class="mt-1 text-[11px] text-indigo-300">
            Your {account.ownership_pct}% share: {formatMoney(
              Math.round(dollarsToCents(value) * ((account.ownership_pct ?? 100) / 100)),
              account.currency
            )}
          </p>
        {/if}
      </div>
      <div>
        <label for="{idPrefix}-date" class="mb-1 block text-xs text-slate-300">{dateLabel}</label>
        <input
          id="{idPrefix}-date"
          type="date"
          required
          bind:value={date}
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
        />
      </div>
      <div class="flex justify-end gap-2 pt-2">
        <button
          type="button"
          onclick={onClose}
          disabled={busy}
          class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300 disabled:opacity-60"
        >
          Cancel
        </button>
        <button
          type="submit"
          disabled={busy}
          class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 disabled:opacity-60"
        >
          {busy ? 'Saving...' : submitLabel}
        </button>
      </div>
    </form>
  </Modal>
{/if}
