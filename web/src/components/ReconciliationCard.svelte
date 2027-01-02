<script lang="ts">
  import { onMount } from 'svelte';
  import { Activity, AlertTriangle, RefreshCw } from '@lucide/svelte';
  import { api } from '../lib/api';
  import type { AccountReconciliationResponse, ConnectionHealthItem } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    onSynced,
    onManageConnections
  }: {
    onSynced?: () => void;
    onManageConnections?: () => void;
  } = $props();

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

  function formatStatus(conn: ConnectionHealthItem): { text: string; isError: boolean } {
    if (conn.status === 'needs_reauth') {
      return { text: 'Re-authentication required', isError: true };
    }
    if (conn.status !== 'healthy') {
      return { text: conn.last_error || 'Sync error', isError: true };
    }
    if (conn.stale_hours && conn.stale_hours > 48) {
      const ago =
        conn.stale_hours >= 72
          ? `${Math.round(conn.stale_hours / 24)}d`
          : `${Math.round(conn.stale_hours)}h`;
      return { text: `Last synced ${ago} ago`, isError: false };
    }
    return { text: 'Never synced', isError: false };
  }

  async function handleSync(conn: ConnectionHealthItem) {
    busyID = conn.connection_id;
    try {
      const run = await api.syncConnection(conn.connection_id);
      if (run.status === 'success') {
        ui.toast.success(`Synced ${conn.institution_name}`);
        ui.bumpDataVersion();
        await load();
        onSynced?.();
      } else {
        ui.toast.error(run.error_message || `Sync failed for ${conn.institution_name}`);
        await load();
      }
    } catch (err) {
      ui.toast.error(err instanceof Error ? err.message : 'Sync failed');
    } finally {
      busyID = '';
    }
  }

  let attentionConnections = $derived(
    (data?.connections ?? []).filter((c) => c.needs_attention)
  );
  let hasErrors = $derived(attentionConnections.some((c) => c.status !== 'healthy'));
</script>

{#if !loading && data && attentionConnections.length > 0}
  <div
    class="rounded-2xl border p-4 {hasErrors
      ? 'border-rose-500/30 bg-rose-950/20'
      : 'border-amber-500/30 bg-amber-950/20'}"
  >
    <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 text-xs font-semibold text-white">
        {#if hasErrors}
          <AlertTriangle class="h-4 w-4 text-rose-400" />
        {:else}
          <Activity class="h-4 w-4 text-amber-400" />
        {/if}
        Sync Health ({attentionConnections.length})
      </div>
      {#if onManageConnections}
        <button
          type="button"
          onclick={() => onManageConnections()}
          class="text-[11px] font-medium text-slate-400 hover:text-slate-200"
        >
          Manage connections
        </button>
      {/if}
    </div>
    <div class="divide-y divide-slate-800/70 text-xs">
      {#each attentionConnections as conn (conn.connection_id)}
        <div class="flex flex-wrap items-center justify-between gap-2 py-2">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-1.5 font-medium text-slate-100">
              <span>{conn.institution_name}</span>
              <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium uppercase text-slate-400">
                {conn.provider}
              </span>
              {#if conn.account_count > 0}
                <span class="text-[10px] font-normal text-slate-400">
                  {conn.account_count} {conn.account_count === 1 ? 'account' : 'accounts'}
                </span>
              {/if}
            </div>
            <div
              class="max-w-md truncate text-[11px] {formatStatus(conn).isError
                ? 'text-rose-300'
                : 'text-amber-300'}"
            >
              {formatStatus(conn).text}
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            {#if conn.status === 'needs_reauth'}
              <button
                type="button"
                onclick={() => onManageConnections?.()}
                class="inline-flex items-center gap-1 rounded-lg border border-rose-500/40 bg-rose-500/15 px-2.5 py-1 text-[11px] font-medium text-rose-200 hover:bg-rose-500/25"
              >
                Reconnect
              </button>
            {:else}
              <button
                type="button"
                disabled={busyID === conn.connection_id}
                onclick={() => handleSync(conn)}
                class="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-800 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-700 disabled:opacity-50"
              >
                <RefreshCw
                  class="h-3 w-3 text-emerald-400 {busyID === conn.connection_id
                    ? 'animate-spin'
                    : ''}"
                />
                {busyID === conn.connection_id ? 'Syncing…' : 'Sync Now'}
              </button>
              {#if conn.status !== 'healthy' && onManageConnections}
                <button
                  type="button"
                  onclick={() => onManageConnections()}
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-300 hover:bg-slate-800"
                >
                  Manage
                </button>
              {/if}
            {/if}
          </div>
        </div>
      {/each}
    </div>
  </div>
{/if}
