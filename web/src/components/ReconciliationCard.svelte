<script lang="ts">
  import { onMount } from 'svelte';
  import { Activity, CheckCircle2 } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { formatMoney } from '../lib/format';
  import type { AccountReconciliationItem, AccountReconciliationResponse } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let { onReconciled }: { onReconciled?: () => void } = $props();

  let data = $state<AccountReconciliationResponse | null>(null);
  let loading = $state(true);
  let busyID = $state('');

  async function load() {
    loading = true;
    try {
      data = await api.getAccountReconciliation();
    } catch {
      // Non-fatal
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void load();
  });

  async function handleReconcile(item: AccountReconciliationItem) {
    busyID = item.account_id;
    try {
      await api.reconcileAccount(item.account_id, {
        target_balance_cents: item.reported_balance_cents,
        create_adjustment: true,
        notes: 'Reconciled ledger sum to reported balance'
      });
      ui.toast.success(`Reconciled ${item.account_name}`);
      await load();
      onReconciled?.();
    } catch (err) {
      ui.toast.error(err instanceof Error ? err.message : 'Reconciliation failed');
    } finally {
      busyID = '';
    }
  }

  let attentionItems = $derived(
    (data?.accounts ?? []).filter(
      (a) => a.needs_attention || ((a.account_type === 'depository' || a.account_type === 'credit') && Math.abs(a.drift_cents) >= 100 && a.posted_count > 0)
    )
  );
</script>

{#if !loading && data && attentionItems.length > 0}
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
    <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 text-xs font-semibold text-white">
        <Activity class="h-4 w-4 text-amber-400" />
        Sync Health &amp; Balance Reconciliation ({attentionItems.length})
      </div>
      {#if data.total_abs_drift_cents > 0}
        <span class="text-[11px] text-slate-400 tabular-nums">
          Total drift: {formatMoney(data.total_abs_drift_cents)}
        </span>
      {/if}
    </div>
    <div class="divide-y divide-slate-800/70 text-xs">
      {#each attentionItems.slice(0, 6) as item (item.account_id)}
        <div class="flex flex-wrap items-center justify-between gap-2 py-2">
          <div class="min-w-0">
            <div class="font-medium text-slate-100">{item.account_name}</div>
            <div class="text-[10px] text-slate-400 tabular-nums">
              Reported {formatMoney(item.reported_balance_cents)} · Ledger {formatMoney(item.ledger_sum_cents)} · Drift {formatMoney(item.drift_cents)}
              {#if item.stale_hours && item.stale_hours > 48}
                <span class="ml-1 text-amber-300">· Stale ({Math.round(item.stale_hours)}h)</span>
              {/if}
            </div>
          </div>
          <button
            type="button"
            disabled={busyID === item.account_id}
            onclick={() => handleReconcile(item)}
            class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-700 bg-slate-800 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-700 disabled:opacity-50"
          >
            <CheckCircle2 class="h-3 w-3 text-emerald-400" />
            {busyID === item.account_id ? '…' : 'Reconcile'}
          </button>
        </div>
      {/each}
    </div>
  </div>
{/if}
