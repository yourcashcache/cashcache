<script lang="ts">
  import { onMount } from 'svelte';
  import { Trash2, Upload } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { formatMoney } from '../lib/format';
  import type { Account, BrokerageCSVImportResult, TaxLot } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    investmentAccounts,
    onClose,
    onImported
  }: {
    investmentAccounts: Account[];
    onClose: () => void;
    onImported?: () => void;
  } = $props();

  let lots = $state<TaxLot[]>([]);
  let loading = $state(true);
  let error = $state('');
  let importAccID = $state('');
  let importing = $state(false);
  let importRes = $state<BrokerageCSVImportResult | null>(null);

  async function loadLots() {
    loading = true;
    error = '';
    try {
      const res = await api.listTaxLots();
      lots = res.lots ?? [];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load tax lots';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    if (investmentAccounts.length > 0) importAccID = investmentAccounts[0].id;
    void loadLots();
  });

  async function handleCSVUpload(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file || !importAccID) return;
    importing = true;
    error = '';
    importRes = null;
    try {
      importRes = await api.importBrokerageCSV(importAccID, file);
      ui.toast.success(`Imported ${importRes.created_lots} tax lot${importRes.created_lots === 1 ? '' : 's'} (${importRes.broker_detected})`);
      input.value = '';
      await loadLots();
      onImported?.();
    } catch (err) {
      error = err instanceof Error ? err.message : 'CSV import failed';
    } finally {
      importing = false;
    }
  }

  async function handleDelete(id: string) {
    try {
      await api.deleteTaxLot(id);
      lots = lots.filter((l) => l.id !== id);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete lot';
    }
  }
</script>

<Modal open={true} onClose={onClose} title="Tax Lots & Brokerage CSV Import" maxWidth="lg" closeLabel="Close tax lots modal">
  <div class="space-y-4 text-xs">
    <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
      <div class="mb-2 font-semibold text-white">Import Trade CSV (Fidelity, Vanguard, Schwab, IBKR)</div>
      <div class="flex flex-wrap items-end gap-2">
        <div class="min-w-[180px] flex-1">
          <label for="lot-imp-acc" class="mb-1 block text-[10px] text-slate-400">Target Investment Account</label>
          <select id="lot-imp-acc" bind:value={importAccID} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white">
            {#each investmentAccounts as acc}
              <option value={acc.id}>{acc.name}</option>
            {/each}
          </select>
        </div>
        <label class="inline-flex cursor-pointer items-center gap-1.5 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400">
          <Upload class="h-3.5 w-3.5" />
          <span>{importing ? 'Importing…' : 'Upload CSV'}</span>
          <input type="file" accept=".csv" class="sr-only" aria-label="Upload brokerage trade CSV" disabled={importing || !importAccID} onchange={handleCSVUpload} />
        </label>
      </div>
      {#if importRes}
        <p class="mt-2 text-[11px] text-emerald-300">
          Detected <strong>{importRes.broker_detected}</strong>: parsed {importRes.parsed_count} trades, imported {importRes.imported_txns} activity rows, created {importRes.created_lots} buy tax lots.
        </p>
      {/if}
    </div>

    {#if error}
      <p class="text-rose-300">{error}</p>
    {/if}

    {#if loading}
      <p class="py-4 text-center text-slate-400">Loading tax lots…</p>
    {:else if lots.length === 0}
      <p class="py-4 text-center text-slate-500">No tax lots recorded yet. Upload a brokerage CSV above to track FIFO / STCG vs LTCG &amp; 30-day wash-sale windows.</p>
    {:else}
      <div class="max-h-72 overflow-auto rounded-xl border border-slate-800">
        <table class="w-full text-left text-[11px] tabular-nums">
          <thead class="sticky top-0 bg-slate-950 text-[10px] uppercase tracking-wider text-slate-400">
            <tr>
              <th class="px-3 py-2">Ticker</th>
              <th class="px-3 py-2">Account</th>
              <th class="px-3 py-2">Acquired</th>
              <th class="px-3 py-2 text-right">Shares</th>
              <th class="px-3 py-2 text-right">Basis</th>
              <th class="px-3 py-2 text-right">Term</th>
              <th class="px-2 py-2"></th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/70">
            {#each lots as lot (lot.id)}
              <tr>
                <td class="px-3 py-2 font-semibold text-white">{lot.ticker || lot.security_name}</td>
                <td class="px-3 py-2 text-slate-400">{lot.account_name}</td>
                <td class="px-3 py-2 text-slate-300">{lot.acquired_date}</td>
                <td class="px-3 py-2 text-right text-slate-200">{(lot.remaining_micros / 1e6).toFixed(3)}</td>
                <td class="px-3 py-2 text-right text-slate-200">{formatMoney(lot.cost_basis_cents)}</td>
                <td class="px-3 py-2 text-right">
                  <span class="rounded px-1.5 py-0.5 text-[10px] {lot.holding_period === 'long_term' ? 'bg-emerald-500/15 text-emerald-300' : 'bg-amber-500/15 text-amber-300'}">
                    {lot.holding_period === 'long_term' ? 'LT' : 'ST'}
                  </span>
                </td>
                <td class="px-2 py-2 text-right">
                  <button type="button" onclick={() => handleDelete(lot.id)} class="rounded p-1 text-slate-500 hover:text-rose-400" aria-label="Delete lot {lot.ticker}">
                    <Trash2 class="h-3.5 w-3.5" />
                  </button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
</Modal>
