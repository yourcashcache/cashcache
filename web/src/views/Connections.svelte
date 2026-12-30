<script lang="ts">
  import { onMount } from 'svelte';
  import {
    AlertTriangle,
    CheckCircle2,
    History,
    KeyRound,
    Link2,
    Pause,
    Play,
    RefreshCw,
    Trash2,
    X
  } from 'lucide-svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import { api } from '../lib/api';
  import { isIOSStandalonePWA, openPlaidLink } from '../lib/plaid';
  import type { ProviderConnection, SyncRun } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let { onNavigate }: { onNavigate?: (tab: string) => void } = $props();

  let connections = $state<ProviderConnection[]>([]);
  let plaidConfigured = $state(false);
  let plaidEnv = $state('sandbox');
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');

  let syncingID = $state<string | null>(null);
  let refreshingIcons = $state(false);
  let expandedRunsID = $state<string | null>(null);

  async function handleRefreshIcons() {
    refreshingIcons = true;
    error = '';
    try {
      const res = await api.refreshIcons();
      ui.toast.success(
        res.refreshed > 0
          ? `Refreshed ${res.refreshed} institution icon${res.refreshed === 1 ? '' : 's'}.`
          : 'Institution icons are up to date.'
      );
      await load();
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed refreshing icons';
      error = msg;
      ui.toast.error(msg);
    } finally {
      refreshingIcons = false;
    }
  }
  let runsByConn = $state<Record<string, SyncRun[]>>({});

  let showSimpleFIN = $state(false);
  let sfinToken = $state('');
  let sfinLabel = $state('');
  let sfinBusy = $state(false);

  let disconnectConn = $state<ProviderConnection | null>(null);
  let disconnectDeleteData = $state(false);
  let disconnectRevokeProvider = $state(false);
  let disconnectBusy = $state(false);

  let pauseConn = $state<ProviderConnection | null>(null);
  let pauseDeleteData = $state(false);
  let pauseBusy = $state(false);

  let clearDataConn = $state<ProviderConnection | null>(null);
  let clearDataBusy = $state(false);

  const iosStandalone = isIOSStandalonePWA();

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await api.listConnections();
      connections = res.connections;
      plaidConfigured = res.plaid_configured;
      plaidEnv = res.plaid_env;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load connections';
    } finally {
      loading = false;
    }
  }

  async function handleConnectSimpleFIN(e: Event) {
    e.preventDefault();
    sfinBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.connectSimpleFIN(sfinToken, sfinLabel);
      showSimpleFIN = false;
      sfinToken = '';
      sfinLabel = '';
      const added = res.sync_run?.added_count ?? 0;
      notice = `Connected ${res.connection.institution_name} — imported ${added} transactions.`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'SimpleFIN connection failed';
    } finally {
      sfinBusy = false;
    }
  }

  async function launchPlaid(connectionID = '') {
    error = '';
    notice = '';
    try {
      const { link_token } = await api.createPlaidLinkToken(connectionID);
      sessionStorage.setItem('plaid_link_token', link_token);
      sessionStorage.setItem('plaid_update_conn_id', connectionID);

      await openPlaidLink({
        token: link_token,
        onSuccess: async (publicToken, instName) => {
          sessionStorage.removeItem('plaid_link_token');
          sessionStorage.removeItem('plaid_update_conn_id');
          if (connectionID) {
            notice = 'Re-authenticated with Plaid. Running sync...';
            await handleSync(connectionID);
          } else {
            const res = await api.exchangePlaidToken(publicToken, instName);
            notice = `Connected ${res.connection.institution_name} (${res.sync_run?.added_count ?? 0} transactions added).`;
            await load();
          }
        },
        onExit: (msg) => {
          sessionStorage.removeItem('plaid_link_token');
          sessionStorage.removeItem('plaid_update_conn_id');
          if (msg) error = msg;
        }
      });
    } catch (err) {
      sessionStorage.removeItem('plaid_link_token');
      sessionStorage.removeItem('plaid_update_conn_id');
      error = err instanceof Error ? err.message : 'Failed to start Plaid Link';
    }
  }

  async function handleSync(id: string, fullHistory = false) {
    syncingID = id;
    error = '';
    notice = '';
    try {
      const run = await api.syncConnection(id, fullHistory);
      if (run.status === 'success') {
        const prefix = fullHistory ? 'Full history sync complete' : 'Sync complete';
        notice = `${prefix}: ${run.added_count} added, ${run.updated_count} updated, ${run.removed_count} removed.`;
      } else if (run.error_message) {
        error = run.error_message;
      }
      await load();
      if (expandedRunsID === id) {
        const res = await api.listSyncRuns(id);
        runsByConn = { ...runsByConn, [id]: res.runs };
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Sync failed';
      await load();
    } finally {
      syncingID = null;
    }
  }

  async function toggleRuns(id: string) {
    if (expandedRunsID === id) {
      expandedRunsID = null;
      return;
    }
    expandedRunsID = id;
    try {
      const res = await api.listSyncRuns(id);
      runsByConn = { ...runsByConn, [id]: res.runs };
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load sync history';
    }
  }

  function openPauseModal(conn: ProviderConnection) {
    pauseConn = conn;
    pauseDeleteData = false;
    error = '';
  }

  function closePauseModal() {
    if (pauseBusy) return;
    pauseConn = null;
    pauseDeleteData = false;
  }

  async function confirmPause() {
    if (!pauseConn) return;
    const target = pauseConn;
    const deleteData = pauseDeleteData;
    pauseBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.updateConnection(target.id, {
        sync_enabled: false,
        delete_data: deleteData
      });
      if (deleteData) {
        const count = res.deleted_accounts ?? target.account_count;
        notice = `Paused ${target.institution_name} and deleted ${count} linked account${count === 1 ? '' : 's'} and their history. Credentials remain saved so you can resume anytime.`;
      } else {
        notice = `Paused syncing for ${target.institution_name}. Existing accounts and history were kept.`;
      }
      pauseConn = null;
      pauseDeleteData = false;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to pause sync';
    } finally {
      pauseBusy = false;
    }
  }

  async function handleResume(conn: ProviderConnection, syncNow: boolean) {
    syncingID = syncNow ? conn.id : null;
    error = '';
    notice = '';
    try {
      const res = await api.updateConnection(conn.id, {
        sync_enabled: true,
        sync_now: syncNow
      });
      if (res.sync_error) {
        error = `Resumed ${conn.institution_name}, but sync failed: ${res.sync_error}`;
      } else if (syncNow && res.sync_run) {
        notice = `Resumed ${conn.institution_name} and synced: ${res.sync_run.added_count} added, ${res.sync_run.updated_count} updated, ${res.sync_run.removed_count} removed.`;
      } else {
        notice = `Resumed syncing for ${conn.institution_name}.`;
      }
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to resume sync';
    } finally {
      syncingID = null;
    }
  }

  function openClearDataModal(conn: ProviderConnection) {
    clearDataConn = conn;
    error = '';
  }

  function closeClearDataModal() {
    if (clearDataBusy) return;
    clearDataConn = null;
  }

  async function confirmClearData() {
    if (!clearDataConn) return;
    const target = clearDataConn;
    clearDataBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.purgeConnectionData(target.id);
      const count = res.deleted_accounts ?? target.account_count;
      notice = `Cleared ${count} linked account${count === 1 ? '' : 's'} and history from ${target.institution_name}. Credentials remain saved for future resync.`;
      clearDataConn = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to clear linked data';
    } finally {
      clearDataBusy = false;
    }
  }

  function openDisconnectModal(conn: ProviderConnection) {
    disconnectConn = conn;
    disconnectDeleteData = false;
    disconnectRevokeProvider = false;
    error = '';
  }

  function closeDisconnectModal() {
    if (disconnectBusy) return;
    disconnectConn = null;
    disconnectDeleteData = false;
    disconnectRevokeProvider = false;
  }

  async function confirmDisconnect() {
    if (!disconnectConn) return;
    const target = disconnectConn;
    const deleteData = disconnectDeleteData;
    const revokeProvider = target.provider === 'plaid' && disconnectRevokeProvider;
    disconnectBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.deleteConnection(target.id, { deleteData, revokeProvider });
      if (expandedRunsID === target.id) {
        expandedRunsID = null;
      }
      const revokeSuffix = res.provider_revoked ? ' and revoked the Item in Plaid' : '';
      if (res.deleted_data) {
        const count = res.deleted_accounts ?? target.account_count;
        notice = `Disconnected ${target.institution_name}${revokeSuffix}, deleting ${count} linked account${count === 1 ? '' : 's'} and their history.`;
      } else {
        notice = `Disconnected ${target.institution_name}${revokeSuffix}. Linked accounts and history were kept as manual records.`;
      }
      disconnectConn = null;
      disconnectDeleteData = false;
      disconnectRevokeProvider = false;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to disconnect';
    } finally {
      disconnectBusy = false;
    }
  }

  function formatTime(iso?: string): string {
    if (!iso) return 'Never';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString();
  }

  onMount(async () => {
    await load();
    // Resume Plaid OAuth callback if redirected back with oauth_state_id
    if (new URLSearchParams(window.location.search).has('oauth_state_id')) {
      const savedToken = sessionStorage.getItem('plaid_link_token');
      const updateConnID = sessionStorage.getItem('plaid_update_conn_id') || '';
      if (savedToken) {
        try {
          await openPlaidLink({
            token: savedToken,
            receivedRedirectUri: window.location.href,
            onSuccess: async (publicToken, instName) => {
              sessionStorage.removeItem('plaid_link_token');
              sessionStorage.removeItem('plaid_update_conn_id');
              window.history.replaceState({}, '', '/connections');
              if (updateConnID) {
                await handleSync(updateConnID);
              } else {
                const res = await api.exchangePlaidToken(publicToken, instName);
                notice = `Connected ${res.connection.institution_name}.`;
                await load();
              }
            },
            onExit: () => {
              sessionStorage.removeItem('plaid_link_token');
              sessionStorage.removeItem('plaid_update_conn_id');
            }
          });
        } catch (err) {
          sessionStorage.removeItem('plaid_link_token');
          sessionStorage.removeItem('plaid_update_conn_id');
          error = err instanceof Error ? err.message : 'Failed resuming Plaid OAuth';
        }
      }
    }
  });
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Connections</h2>
      <p class="text-sm text-slate-400">Encrypted SimpleFIN Bridge &amp; Plaid syncing (AES-256-GCM at rest)</p>
    </div>
    <div class="flex flex-wrap gap-2">
      {#if onNavigate}
        <button
          onclick={() => onNavigate('more')}
          class="rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300 md:hidden"
        >
          Roadmap
        </button>
      {/if}
      <button
        onclick={handleRefreshIcons}
        disabled={refreshingIcons}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
        title="Re-download institution logos into the offline cache"
      >
        <RefreshCw class="h-3.5 w-3.5 {refreshingIcons ? 'animate-spin' : ''}" />
        {refreshingIcons ? 'Refreshing...' : 'Refresh Icons'}
      </button>
      <button
        onclick={() => (showSimpleFIN = true)}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Link2 class="h-4 w-4" />
        Connect SimpleFIN
      </button>
      {#if plaidConfigured}
        <button
          onclick={() => launchPlaid()}
          class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/50 bg-sky-500/15 px-3.5 py-2 text-sm font-semibold text-sky-200 hover:bg-sky-500/25"
        >
          <KeyRound class="h-4 w-4" />
          Connect Plaid ({plaidEnv})
        </button>
      {/if}
    </div>
  </div>

  {#if iosStandalone && plaidConfigured}
    <div class="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-amber-200">
      Tip: Linking OAuth banks via Plaid on iOS works best in a regular Safari tab rather than the home-screen PWA.
    </div>
  {/if}

  {#if error}
    <div class="break-words rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  {#if !plaidConfigured}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/60 p-4 text-xs text-slate-400">
      <div class="font-medium text-slate-200">Plaid API (Optional)</div>
      <p class="mt-1 leading-relaxed">
        SimpleFIN Bridge works immediately with zero server configuration. To enable Plaid Link &amp; brokerage
        investments sync, set <code class="rounded bg-slate-800 px-1">PLAID_CLIENT_ID</code>,
        <code class="rounded bg-slate-800 px-1">PLAID_SECRET</code>, and
        <code class="rounded bg-slate-800 px-1">PLAID_ENV</code> (<code class="rounded bg-slate-800 px-1">sandbox</code> /
        <code class="rounded bg-slate-800 px-1">production</code>) in your environment.
      </p>
    </div>
  {/if}

  {#if loading && connections.length === 0}
    <div class="h-28 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if connections.length === 0}
    <div class="rounded-2xl border border-dashed border-slate-700 bg-slate-900/40 p-10 text-center">
      <p class="text-sm text-slate-300">No financial institutions connected yet.</p>
      <p class="mt-1 text-xs text-slate-500">Connect SimpleFIN Bridge or Plaid to automatically import balances and transactions.</p>
    </div>
  {:else}
    <div class="space-y-4">
      {#each connections as conn}
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex min-w-0 items-center gap-3">
              <InstitutionIcon
                iconUrl={conn.icon_url}
                institutionName={conn.institution_name}
                provider={conn.provider}
                brandColor={conn.brand_color}
                size="lg"
              />
              <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-semibold text-white">{conn.institution_name}</span>
                <span class="rounded bg-slate-800 px-2 py-0.5 text-[11px] font-medium uppercase text-slate-300">
                  {conn.provider}
                </span>
                {#if !conn.sync_enabled}
                  <span class="inline-flex items-center gap-1 rounded-full bg-slate-700/70 px-2 py-0.5 text-[11px] font-medium text-slate-200">
                    <Pause class="h-3 w-3" /> Paused
                  </span>
                {:else if conn.status === 'healthy'}
                  <span class="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11px] font-medium text-emerald-300">
                    <CheckCircle2 class="h-3 w-3" /> Healthy
                  </span>
                {:else if conn.status === 'needs_reauth'}
                  <span class="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-300">
                    <AlertTriangle class="h-3 w-3" /> Needs Re-auth
                  </span>
                {:else}
                  <span class="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 text-[11px] font-medium text-rose-300">
                    <AlertTriangle class="h-3 w-3" /> Error
                  </span>
                {/if}
              </div>
              <div class="mt-1 text-xs text-slate-500">
                {conn.account_count} accounts · Last synced: {formatTime(conn.last_synced_at)}
              </div>
              {#if conn.last_error}
                <div class="mt-1 break-words text-xs text-rose-300">{conn.last_error}</div>
              {/if}
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-2">
              {#if conn.sync_enabled}
                {#if conn.provider === 'plaid' && conn.status === 'needs_reauth' && plaidConfigured}
                  <button
                    onclick={() => launchPlaid(conn.id)}
                    class="rounded-lg bg-amber-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-amber-400"
                  >
                    Re-authenticate
                  </button>
                {/if}
                <button
                  onclick={() => handleSync(conn.id)}
                  disabled={syncingID === conn.id}
                  class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800 disabled:opacity-60"
                >
                  <RefreshCw class="h-3.5 w-3.5 {syncingID === conn.id ? 'animate-spin' : ''}" />
                  {syncingID === conn.id ? 'Syncing...' : 'Sync Now'}
                </button>
                <button
                  onclick={() => handleSync(conn.id, true)}
                  disabled={syncingID === conn.id}
                  class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-1.5 text-xs text-sky-200 hover:bg-sky-500/20 disabled:opacity-60"
                  title="Resync full available history from provider"
                >
                  <History class="h-3.5 w-3.5" />
                  Full History
                </button>
                <button
                  onclick={() => openPauseModal(conn)}
                  disabled={syncingID === conn.id}
                  class="inline-flex items-center gap-1 rounded-lg border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-xs text-amber-200 hover:bg-amber-500/20 disabled:opacity-60"
                  title="Pause syncing (optionally clear linked data while keeping credentials)"
                >
                  <Pause class="h-3.5 w-3.5" />
                  Pause
                </button>
              {:else}
                <button
                  onclick={() => handleResume(conn, true)}
                  disabled={syncingID === conn.id}
                  class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
                >
                  <Play class="h-3.5 w-3.5" />
                  {syncingID === conn.id ? 'Resuming...' : 'Resume & Sync'}
                </button>
                <button
                  onclick={() => handleResume(conn, false)}
                  disabled={syncingID === conn.id}
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1.5 text-xs text-slate-200 hover:bg-slate-800 disabled:opacity-60"
                >
                  Resume
                </button>
                {#if conn.account_count > 0}
                  <button
                    onclick={() => openClearDataModal(conn)}
                    class="inline-flex items-center gap-1 rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1.5 text-xs text-rose-200 hover:bg-rose-500/20"
                  >
                    Clear Data
                  </button>
                {/if}
              {/if}
              <button
                onclick={() => toggleRuns(conn.id)}
                class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
              >
                <History class="h-3.5 w-3.5" />
                History
              </button>
              <button
                onclick={() => openDisconnectModal(conn)}
                class="rounded-lg p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                title="Disconnect"
              >
                <Trash2 class="h-4 w-4" />
              </button>
            </div>
          </div>

          {#if expandedRunsID === conn.id}
            <div class="mt-4 border-t border-slate-800 pt-3">
              <div class="mb-2 text-xs font-medium text-slate-400">Recent Sync Runs</div>
              {#if !runsByConn[conn.id] || runsByConn[conn.id].length === 0}
                <div class="text-xs text-slate-500">No sync history yet.</div>
              {:else}
                <div class="space-y-1.5 text-xs">
                  {#each runsByConn[conn.id] as run}
                    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-slate-950/60 px-3 py-2">
                      <div class="min-w-0 max-w-full">
                        <span class="font-medium uppercase {run.status === 'success' ? 'text-emerald-400' : run.status === 'error' ? 'text-rose-400' : 'text-sky-400'}">
                          {run.status}
                        </span>
                        <span class="ml-2 text-slate-500">{formatTime(run.started_at)}</span>
                        {#if run.error_message}
                          <div class="mt-0.5 break-words text-rose-300">{run.error_message}</div>
                        {/if}
                      </div>
                      <div class="text-slate-300 tabular-nums">
                        +{run.added_count} added · {run.updated_count} updated · {run.removed_count} removed
                      </div>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>

{#if showSimpleFIN}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Connect SimpleFIN Bridge</h3>
        <button onclick={() => { showSimpleFIN = false; sfinToken = ''; }} class="text-slate-400 hover:text-white">
          <X class="h-5 w-5" />
        </button>
      </div>
      <ol class="mb-4 list-decimal space-y-1 pl-4 text-xs text-slate-400">
        <li>Log into your SimpleFIN Bridge account and create a new <strong>Setup Token</strong>.</li>
        <li>Paste the base64 token below. It is claimed once and the Access URL is encrypted with AES-256-GCM.</li>
      </ol>
      <form onsubmit={handleConnectSimpleFIN} class="space-y-4">
        <div>
          <label for="sfin-label" class="mb-1 block text-xs text-slate-300">Label (optional)</label>
          <input
            id="sfin-label"
            bind:value={sfinLabel}
            placeholder="My Household Bridge"
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div>
          <label for="sfin-token" class="mb-1 block text-xs text-slate-300">Setup Token</label>
          <textarea
            id="sfin-token"
            required
            rows="3"
            autocomplete="off"
            autocorrect="off"
            autocapitalize="off"
            spellcheck="false"
            bind:value={sfinToken}
            placeholder="aHR0cHM6Ly9iZXRhLWJyaWRnZS5zaW1wbGVmaW4ub3JnL..."
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white"
          ></textarea>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onclick={() => { showSimpleFIN = false; sfinToken = ''; }}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={sfinBusy}
            class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
          >
            {sfinBusy ? 'Claiming & Syncing...' : 'Connect & Sync'}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if pauseConn}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-3 flex items-start justify-between gap-3">
        <div class="min-w-0 break-words">
          <h3 class="text-lg font-semibold text-white">Pause Sync: {pauseConn.institution_name}</h3>
          <p class="mt-0.5 text-xs text-slate-400">
            {pauseConn.account_count} linked account{pauseConn.account_count === 1 ? '' : 's'} ·
            <span class="uppercase">{pauseConn.provider}</span>
          </p>
        </div>
        <button
          type="button"
          onclick={closePauseModal}
          disabled={pauseBusy}
          class="shrink-0 text-slate-400 hover:text-white disabled:opacity-50"
          aria-label="Close pause modal"
        >
          <X class="h-5 w-5" />
        </button>
      </div>

      <p class="mb-4 text-xs text-slate-400">
        Your encrypted credentials stay saved so you can resume syncing later without re-linking
        {pauseConn.provider === 'plaid' ? ' or using another Plaid slot.' : '.'}
      </p>

      <div class="space-y-2.5">
        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 transition-colors {!pauseDeleteData
            ? 'border-amber-500/60 bg-amber-500/10'
            : 'border-slate-800 bg-slate-950/50 hover:border-slate-700'}"
        >
          <input
            type="radio"
            name="pause-mode"
            class="mt-0.5 accent-amber-500"
            checked={!pauseDeleteData}
            onchange={() => (pauseDeleteData = false)}
          />
          <div>
            <div class="text-sm font-medium text-white">Pause sync &amp; keep data</div>
            <div class="mt-0.5 text-xs text-slate-400">
              Stops automatic and manual syncing while keeping all linked accounts and transactions intact.
            </div>
          </div>
        </label>

        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 transition-colors {pauseDeleteData
            ? 'border-rose-500/70 bg-rose-500/10'
            : 'border-slate-800 bg-slate-950/50 hover:border-slate-700'}"
        >
          <input
            type="radio"
            name="pause-mode"
            class="mt-0.5 accent-rose-500"
            checked={pauseDeleteData}
            onchange={() => (pauseDeleteData = true)}
          />
          <div>
            <div class="text-sm font-medium text-rose-200">Pause sync &amp; delete linked accounts/history</div>
            <div class="mt-0.5 text-xs text-rose-200/75">
              Deletes all linked accounts, transactions, balance snapshots, holdings, investment history, and recurring rules, while keeping the connection saved so you can resume and re-sync anytime.
            </div>
          </div>
        </label>
      </div>

      <div class="mt-5 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          onclick={closePauseModal}
          disabled={pauseBusy}
          class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300 hover:bg-slate-800 disabled:opacity-60"
        >
          Cancel
        </button>
        <button
          type="button"
          onclick={confirmPause}
          disabled={pauseBusy}
          class="rounded-lg px-4 py-2 text-sm font-semibold disabled:opacity-60 {pauseDeleteData
            ? 'bg-rose-500 text-white hover:bg-rose-400'
            : 'bg-amber-500 text-slate-950 hover:bg-amber-400'}"
        >
          {#if pauseBusy}
            Pausing...
          {:else if pauseDeleteData}
            Pause &amp; Delete Data
          {:else}
            Pause Sync
          {/if}
        </button>
      </div>
    </div>
  </div>
{/if}

{#if clearDataConn}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-3 flex items-start justify-between gap-3">
        <div class="min-w-0 break-words">
          <h3 class="text-lg font-semibold text-white">Clear Data: {clearDataConn.institution_name}</h3>
          <p class="mt-0.5 text-xs text-slate-400">
            {clearDataConn.account_count} linked account{clearDataConn.account_count === 1 ? '' : 's'}
          </p>
        </div>
        <button
          type="button"
          onclick={closeClearDataModal}
          disabled={clearDataBusy}
          class="shrink-0 text-slate-400 hover:text-white disabled:opacity-50"
          aria-label="Close clear data modal"
        >
          <X class="h-5 w-5" />
        </button>
      </div>
      <p class="text-xs leading-relaxed text-slate-300">
        This will permanently delete all linked accounts and their transactions, balance snapshots, holdings,
        investment activity, and recurring rules. Your encrypted credentials will remain saved so you can resume
        and re-sync anytime.
      </p>
      <div class="mt-5 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          onclick={closeClearDataModal}
          disabled={clearDataBusy}
          class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300 hover:bg-slate-800 disabled:opacity-60"
        >
          Cancel
        </button>
        <button
          type="button"
          onclick={confirmClearData}
          disabled={clearDataBusy}
          class="rounded-lg bg-rose-500 px-4 py-2 text-sm font-semibold text-white hover:bg-rose-400 disabled:opacity-60"
        >
          {clearDataBusy ? 'Clearing...' : 'Clear Linked Data'}
        </button>
      </div>
    </div>
  </div>
{/if}

{#if disconnectConn}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-3 flex items-start justify-between gap-3">
        <div class="min-w-0 break-words">
          <h3 class="text-lg font-semibold text-white">Disconnect {disconnectConn.institution_name}</h3>
          <p class="mt-0.5 text-xs text-slate-400">
            {disconnectConn.account_count} linked account{disconnectConn.account_count === 1 ? '' : 's'} ·
            <span class="uppercase">{disconnectConn.provider}</span>
          </p>
        </div>
        <button
          type="button"
          onclick={closeDisconnectModal}
          disabled={disconnectBusy}
          class="shrink-0 text-slate-400 hover:text-white disabled:opacity-50"
          aria-label="Close disconnect modal"
        >
          <X class="h-5 w-5" />
        </button>
      </div>

      <p class="mb-4 text-xs text-slate-400">
        Choose what to do with the accounts and historical data imported from this connection:
      </p>

      <div class="space-y-2.5">
        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 transition-colors {!disconnectDeleteData
            ? 'border-emerald-500/60 bg-emerald-500/10'
            : 'border-slate-800 bg-slate-950/50 hover:border-slate-700'}"
        >
          <input
            type="radio"
            name="disconnect-mode"
            class="mt-0.5 accent-emerald-500"
            checked={!disconnectDeleteData}
            onchange={() => (disconnectDeleteData = false)}
          />
          <div>
            <div class="text-sm font-medium text-white">Keep accounts &amp; history</div>
            <div class="mt-0.5 text-xs text-slate-400">
              Stops syncing. Linked accounts and transactions remain as manual history.
            </div>
          </div>
        </label>

        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 transition-colors {disconnectDeleteData
            ? 'border-rose-500/70 bg-rose-500/10'
            : 'border-slate-800 bg-slate-950/50 hover:border-slate-700'}"
        >
          <input
            type="radio"
            name="disconnect-mode"
            class="mt-0.5 accent-rose-500"
            checked={disconnectDeleteData}
            onchange={() => (disconnectDeleteData = true)}
          />
          <div>
            <div class="text-sm font-medium text-rose-200">Delete linked accounts &amp; all history</div>
            <div class="mt-0.5 text-xs text-rose-200/75">
              Permanently deletes all linked accounts along with their transactions, balance snapshots, holdings, investment activity, and recurring rules.
            </div>
          </div>
        </label>
      </div>

      {#if disconnectConn.provider === 'plaid'}
        <label class="mt-4 flex cursor-pointer items-start gap-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
          <input
            type="checkbox"
            class="mt-0.5 accent-rose-500"
            bind:checked={disconnectRevokeProvider}
          />
          <div class="text-xs leading-relaxed text-slate-300">
            <div class="font-medium text-white">Also revoke Item in Plaid (<code class="rounded bg-slate-800 px-1">/item/remove</code>)</div>
            <p class="mt-0.5 text-slate-400">
              Permanently invalidates this access token on Plaid's servers. If you want to keep the connection reusable later, use <strong>Pause</strong> instead.
            </p>
          </div>
        </label>
      {/if}

      <div class="mt-5 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          onclick={closeDisconnectModal}
          disabled={disconnectBusy}
          class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300 hover:bg-slate-800 disabled:opacity-60"
        >
          Cancel
        </button>
        <button
          type="button"
          onclick={confirmDisconnect}
          disabled={disconnectBusy}
          class="rounded-lg px-4 py-2 text-sm font-semibold disabled:opacity-60 {disconnectDeleteData || disconnectRevokeProvider
            ? 'bg-rose-500 text-white hover:bg-rose-400'
            : 'bg-emerald-500 text-slate-950 hover:bg-emerald-400'}"
        >
          {#if disconnectBusy}
            Disconnecting...
          {:else if disconnectDeleteData}
            Disconnect &amp; Delete History
          {:else}
            Disconnect
          {/if}
        </button>
      </div>
    </div>
  </div>
{/if}
