<script lang="ts">
  import { Coins, Pencil, Plus, RefreshCw, Trash2 } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { dollarsToCents, formatMoney, parseOptionalNonNegativeCents } from '../lib/format';
  import { formatPrice, formatShares, isCryptoAccount } from '../lib/investments';
  import type { Account, HoldingView } from '../lib/types';
  import { ui } from '../lib/ui.svelte';
  import Modal from './Modal.svelte';
  import MoneyInput from './MoneyInput.svelte';

  const QUICK_COINS = ['BTC', 'ETH', 'SOL', 'USDC'] as const;

  let {
    accounts,
    cryptoHoldings,
    brokerageCryptoHoldings = [],
    openAddSeq = 0,
    onEditWallet,
    onDeleteWallet,
    onChanged
  }: {
    accounts: Account[];
    cryptoHoldings: HoldingView[];
    brokerageCryptoHoldings?: HoldingView[];
    openAddSeq?: number;
    onEditWallet: (acc: Account) => void;
    onDeleteWallet: (acc: Account) => void;
    onChanged: () => Promise<void> | void;
  } = $props();

  let refreshingSpot = $state(false);
  let showModal = $state(false);
  let editingExisting = $state(false);
  let cWalletChoice = $state('__new__');
  let cNewWalletName = $state('Crypto Wallet');
  let cTicker = $state('BTC');
  let cName = $state('Bitcoin USD');
  let cQty = $state('');
  let cValue = $state('');
  let cCost = $state('');
  let spotPriceMicros = $state<number | null>(null);
  let spotChangePct = $state<number | null>(null);
  let spotDate = $state('');
  let spotBusy = $state(false);
  let spotError = $state('');
  let saving = $state(false);
  let formError = $state('');
  let lastAddSeq = $state(0);

  let cryptoWallets = $derived(accounts.filter((a) => isCryptoAccount(a)));
  let holdingAccountIDs = $derived(new Set(cryptoHoldings.map((h) => h.account_id)));
  let emptyWallets = $derived(cryptoWallets.filter((w) => !holdingAccountIDs.has(w.id)));

  let totalCents = $derived(
    cryptoWallets.reduce((sum, a) => sum + (a.effective_balance_cents ?? a.current_balance_cents), 0)
  );
  let totalBasisCents = $derived(
    cryptoHoldings.reduce((sum, h) => sum + (h.cost_basis_cents ?? 0), 0)
  );
  let hasAnyBasis = $derived(cryptoHoldings.some((h) => h.cost_basis_cents != null));

  let brokerageTotalCents = $derived(
    brokerageCryptoHoldings.reduce((sum, h) => sum + h.market_value_cents, 0)
  );

  function shortCoinTicker(ticker?: string | null): string {
    const raw = (ticker ?? '').toUpperCase().trim();
    return raw.endsWith('-USD') ? raw.slice(0, -4) : raw || 'COIN';
  }

  function recalcValueFromSpot() {
    if (spotPriceMicros == null || spotPriceMicros <= 0) return;
    const qty = parseFloat(cQty || '0');
    if (Number.isFinite(qty) && qty > 0) {
      cValue = ((qty * spotPriceMicros) / 1_000_000).toFixed(2);
    }
  }

  async function lookupSpot(rawTicker: string) {
    const sym = rawTicker.trim().toUpperCase();
    if (!sym) {
      spotError = 'Enter a coin symbol first.';
      return;
    }
    spotBusy = true;
    spotError = '';
    try {
      const q = await api.lookupQuote(sym, 'crypto');
      cTicker = shortCoinTicker(q.symbol);
      if (q.name) cName = q.name;
      if (q.price_micros > 0) {
        spotPriceMicros = q.price_micros;
        spotChangePct = q.day_change_pct ?? null;
        spotDate = q.price_date;
        recalcValueFromSpot();
      }
    } catch (err) {
      spotPriceMicros = null;
      spotChangePct = null;
      spotError = err instanceof Error ? err.message : 'Unable to fetch live coin price';
    } finally {
      spotBusy = false;
    }
  }

  function openAdd(preferredWalletID?: string) {
    editingExisting = false;
    if (preferredWalletID) {
      cWalletChoice = preferredWalletID;
    } else if (cryptoWallets.length > 0) {
      cWalletChoice = cryptoWallets[0].id;
    } else {
      cWalletChoice = '__new__';
    }
    cNewWalletName = 'Crypto Wallet';
    cTicker = 'BTC';
    cName = 'Bitcoin USD';
    cQty = '';
    cValue = '';
    cCost = '';
    spotPriceMicros = null;
    spotChangePct = null;
    spotDate = '';
    spotError = '';
    formError = '';
    showModal = true;
    void lookupSpot('BTC');
  }

  function openEdit(h: HoldingView) {
    editingExisting = true;
    cWalletChoice = h.account_id;
    cNewWalletName = '';
    cTicker = shortCoinTicker(h.ticker);
    cName = h.security_name;
    cQty = String(Number((h.quantity_micros / 1_000_000).toFixed(6)));
    cValue = (h.market_value_cents / 100).toFixed(2);
    cCost = h.cost_basis_cents != null ? (h.cost_basis_cents / 100).toFixed(2) : '';
    spotPriceMicros = h.price_micros > 0 ? h.price_micros : null;
    spotChangePct = null;
    spotDate = h.snapshot_date;
    spotError = '';
    formError = '';
    showModal = true;
    if (h.ticker) {
      void lookupSpot(h.ticker);
    }
  }

  $effect(() => {
    if (openAddSeq > 0 && openAddSeq !== lastAddSeq) {
      lastAddSeq = openAddSeq;
      openAdd();
    }
  });

  async function handleRefreshSpot() {
    refreshingSpot = true;
    try {
      const res = await api.refreshMarketQuotes();
      ui.bumpDataVersion();
      ui.toast.success(
        res.updated_holdings > 0
          ? `Updated ${res.updated_holdings} position${res.updated_holdings === 1 ? '' : 's'} with live spot prices`
          : 'Crypto spot prices are up to date'
      );
      await onChanged();
    } catch (err) {
      ui.toast.error(err instanceof Error ? err.message : 'Spot refresh failed');
    } finally {
      refreshingSpot = false;
    }
  }

  async function handleSave(e: Event) {
    e.preventDefault();
    formError = '';
    const qtyNum = parseFloat(cQty || '0');
    if (!Number.isFinite(qtyNum) || qtyNum <= 0) {
      formError = 'Enter a coin quantity greater than zero.';
      return;
    }
    const sym = cTicker.trim().toUpperCase();
    if (!sym) {
      formError = 'Enter a coin ticker symbol (e.g. BTC, ETH, SOL).';
      return;
    }
    const parsedCB = parseOptionalNonNegativeCents(cCost);
    if (!parsedCB.ok) {
      formError = parsedCB.error;
      return;
    }
    saving = true;
    try {
      let accountID = cWalletChoice;
      if (accountID === '__new__' || !accountID) {
        const walletName = cNewWalletName.trim() || 'Crypto Wallet';
        const created = await api.createAccount({
          name: walletName,
          type: 'asset',
          subtype: 'crypto',
          current_balance_cents: 0,
          include_in_net_worth: true,
          include_in_budget: false
        });
        accountID = created.id;
      }
      await api.createHolding({
        account_id: accountID,
        ticker: sym,
        security_name: cName.trim() || sym,
        security_type: 'crypto',
        asset_class: 'crypto',
        quantity_micros: Math.round(qtyNum * 1_000_000),
        price_micros: spotPriceMicros ?? 0,
        market_value_cents: dollarsToCents(cValue),
        cost_basis_cents: parsedCB.cents
      });
      showModal = false;
      ui.bumpDataVersion();
      ui.toast.success(`${editingExisting ? 'Updated' : 'Saved'} ${shortCoinTicker(sym)}`);
      await onChanged();
    } catch (err) {
      formError = err instanceof Error ? err.message : 'Failed to save coin';
    } finally {
      saving = false;
    }
  }

  async function handleDeleteHolding(h: HoldingView) {
    const ok = await ui.confirmDialog({
      title: `Remove ${h.security_name}`,
      message: `Remove ${shortCoinTicker(h.ticker)} from ${h.account_name}?`,
      confirmLabel: 'Remove',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteHolding(h.id);
      ui.bumpDataVersion();
      ui.toast.success(`Removed ${h.security_name}`);
      await onChanged();
    } catch (err) {
      ui.toast.error(err instanceof Error ? err.message : 'Failed to remove coin');
    }
  }
</script>

<div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
    <div class="flex min-w-0 items-center gap-2.5">
      <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-orange-500/30 bg-orange-500/15">
        <Coins class="h-4.5 w-4.5 text-orange-400" />
      </div>
      <div class="min-w-0">
        <h3 class="text-sm font-semibold text-white">Crypto</h3>
        <p class="text-xs text-slate-400 tabular-nums">
          {#if cryptoHoldings.length > 0 || cryptoWallets.length > 0}
            {cryptoHoldings.length} coin{cryptoHoldings.length === 1 ? '' : 's'} · {formatMoney(totalCents)}
            {#if hasAnyBasis}
              <span class={totalCents - totalBasisCents >= 0 ? 'text-emerald-400' : 'text-rose-400'}>
                ({totalCents - totalBasisCents >= 0 ? '+' : ''}{formatMoney(totalCents - totalBasisCents)})
              </span>
            {/if}
          {:else}
            Live spot tracking for BTC, ETH, SOL &amp; cold storage wallets
          {/if}
        </p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      {#if cryptoHoldings.length > 0}
        <button
          type="button"
          onclick={() => void handleRefreshSpot()}
          disabled={refreshingSpot}
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
        >
          <RefreshCw class="h-3.5 w-3.5 {refreshingSpot ? 'animate-spin' : ''}" />
          Refresh Spot
        </button>
      {/if}
      <button
        type="button"
        onclick={() => openAdd()}
        class="inline-flex items-center gap-1.5 rounded-lg bg-orange-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-orange-400"
      >
        <Plus class="h-3.5 w-3.5" />
        Add Coin
      </button>
    </div>
  </div>

  {#if cryptoHoldings.length === 0 && emptyWallets.length === 0}
    <div class="rounded-xl border border-dashed border-slate-700 bg-slate-950/40 px-4 py-7 text-center">
      <p class="text-sm text-slate-300">No crypto wallets or coins tracked yet.</p>
      <p class="mt-1 text-xs text-slate-500">
        Add coins in one step — CashCache creates a wallet automatically and refreshes spot prices live.
      </p>
      <button
        type="button"
        onclick={() => openAdd()}
        class="mt-3 inline-flex items-center gap-1.5 rounded-lg border border-orange-500/40 bg-orange-500/10 px-3 py-1.5 text-xs font-semibold text-orange-300 hover:bg-orange-500/20"
      >
        <Plus class="h-3.5 w-3.5" />
        Add Bitcoin or Crypto
      </button>
    </div>
  {:else}
    <div class="divide-y divide-slate-800/80">
      {#each cryptoHoldings as h (h.id)}
        <div class="flex flex-wrap items-center justify-between gap-3 py-3">
          <div class="min-w-0 flex-1">
            <div class="flex min-w-0 items-center gap-2">
              <span class="shrink-0 rounded-full border border-orange-500/35 bg-orange-500/15 px-2 py-0.5 text-[10px] font-semibold text-orange-300">
                {shortCoinTicker(h.ticker)}
              </span>
              <span class="truncate text-sm font-medium text-white" title={h.security_name}>
                {h.security_name}
              </span>
            </div>
            <div class="mt-0.5 text-xs text-slate-400 tabular-nums">
              {h.account_name} · {formatShares(h.quantity_micros, 'crypto')}
              {#if h.price_micros > 0}
                @ {formatPrice(h.price_micros)}
              {/if}
              · {h.snapshot_date}
            </div>
          </div>

          <div class="flex w-full items-center justify-between gap-3 sm:w-auto sm:justify-end">
            <div class="text-left sm:text-right tabular-nums">
              <div class="text-sm font-semibold text-white">{formatMoney(h.market_value_cents)}</div>
              {#if h.cost_basis_cents != null}
                <div class="text-[11px] {h.market_value_cents - h.cost_basis_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                  Basis {formatMoney(h.cost_basis_cents)} · {h.market_value_cents - h.cost_basis_cents >= 0 ? '+' : ''}{formatMoney(h.market_value_cents - h.cost_basis_cents)}
                  {#if h.unrealized_gain_pct != null} ({h.unrealized_gain_pct}%){/if}
                </div>
              {/if}
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button
                type="button"
                onclick={() => openEdit(h)}
                class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
                title="Edit coin position"
                aria-label="Edit {h.security_name}"
              >
                <Pencil class="h-4 w-4" />
              </button>
              <button
                type="button"
                onclick={() => void handleDeleteHolding(h)}
                class="rounded-lg p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                title="Remove coin position"
                aria-label="Remove {h.security_name}"
              >
                <Trash2 class="h-4 w-4" />
              </button>
            </div>
          </div>
        </div>
      {/each}

      {#each emptyWallets as w (w.id)}
        <div class="flex flex-wrap items-center justify-between gap-3 py-3">
          <div class="min-w-0 flex-1">
            <div class="text-sm font-medium text-slate-200">{w.name}</div>
            <div class="text-xs text-slate-500">Empty crypto wallet · {formatMoney(w.effective_balance_cents ?? w.current_balance_cents, w.currency)}</div>
          </div>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              onclick={() => openAdd(w.id)}
              class="inline-flex items-center gap-1 rounded-lg border border-orange-500/35 bg-orange-500/10 px-2.5 py-1.5 text-xs font-medium text-orange-300 hover:bg-orange-500/20"
            >
              <Plus class="h-3.5 w-3.5" />
              Add Coin
            </button>
            <button
              type="button"
              onclick={() => onEditWallet(w)}
              class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
              title="Edit wallet"
              aria-label="Edit {w.name}"
            >
              <Pencil class="h-4 w-4" />
            </button>
            <button
              type="button"
              onclick={() => onDeleteWallet(w)}
              class="rounded-lg p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
              title="Delete wallet"
              aria-label="Delete {w.name}"
            >
              <Trash2 class="h-4 w-4" />
            </button>
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#if brokerageCryptoHoldings.length > 0}
    <div class="mt-4 border-t border-slate-800/80 pt-3">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-1 text-[11px] text-slate-400">
        <span>Also held in brokerage accounts (counted under Accounts &amp; Investments)</span>
        <span class="font-medium text-slate-300 tabular-nums">{formatMoney(brokerageTotalCents)}</span>
      </div>
      <div class="flex flex-wrap gap-2">
        {#each brokerageCryptoHoldings as bh (bh.id)}
          <div class="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/70 px-2.5 py-1 text-[11px] tabular-nums">
            <span class="font-semibold text-orange-300">{shortCoinTicker(bh.ticker)}</span>
            <span class="text-slate-400">{bh.account_name}</span>
            <span class="font-medium text-slate-200">{formatMoney(bh.market_value_cents)}</span>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

{#if showModal}
  <Modal
    open={true}
    onClose={() => (showModal = false)}
    title={editingExisting ? 'Update Crypto Holding' : 'Add Crypto Coin'}
    maxWidth="md"
    closeLabel="Close crypto coin modal"
  >
    <form onsubmit={handleSave} class="space-y-4">
      {#if cryptoWallets.length > 0 && !editingExisting}
        <div>
          <label for="c-wallet" class="mb-1 block text-xs text-slate-300">Wallet</label>
          <select
            id="c-wallet"
            bind:value={cWalletChoice}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            {#each cryptoWallets as w (w.id)}
              <option value={w.id}>{w.name}</option>
            {/each}
            <option value="__new__">+ New wallet…</option>
          </select>
        </div>
      {/if}

      {#if !editingExisting && (cryptoWallets.length === 0 || cWalletChoice === '__new__')}
        <div>
          <label for="c-new-wallet" class="mb-1 block text-xs text-slate-300">Wallet Name</label>
          <input
            id="c-new-wallet"
            bind:value={cNewWalletName}
            placeholder="Ledger Cold Storage"
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
      {/if}

      <div class="space-y-2">
        <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
          <span class="text-slate-500">Quick fill:</span>
          {#each QUICK_COINS as coin}
            <button
              type="button"
              onclick={() => {
                cTicker = coin;
                void lookupSpot(coin);
              }}
              class="rounded-full border px-2.5 py-0.5 font-medium transition {cTicker.toUpperCase() === coin
                ? 'border-orange-500/60 bg-orange-500/20 text-orange-200'
                : 'border-orange-500/30 bg-orange-500/10 text-orange-300 hover:bg-orange-500/20'}"
            >
              {coin}
            </button>
          {/each}
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div>
            <label for="c-ticker" class="mb-1 block text-xs text-slate-300">Symbol</label>
            <div class="flex gap-1.5">
              <input
                id="c-ticker"
                required
                bind:value={cTicker}
                oninput={() => {
                  spotPriceMicros = null;
                  spotChangePct = null;
                  spotError = '';
                }}
                placeholder="BTC"
                class="w-full min-w-0 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm uppercase text-white"
              />
              <button
                type="button"
                disabled={spotBusy}
                onclick={() => void lookupSpot(cTicker)}
                class="shrink-0 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs font-medium text-orange-300 hover:bg-slate-800 disabled:opacity-60"
              >
                {spotBusy ? '…' : 'Lookup'}
              </button>
            </div>
          </div>
          <div class="sm:col-span-2">
            <label for="c-name" class="mb-1 block text-xs text-slate-300">Coin Name</label>
            <input
              id="c-name"
              required
              bind:value={cName}
              placeholder="Bitcoin USD"
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        </div>

        {#if spotPriceMicros != null && spotPriceMicros > 0}
          <p class="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 text-[11px] text-emerald-200 tabular-nums">
            Quote: <strong>{formatPrice(spotPriceMicros)}</strong>
            {#if spotChangePct != null}
              <span class={spotChangePct >= 0 ? 'text-emerald-300' : 'text-rose-300'}>
                ({spotChangePct >= 0 ? '+' : ''}{spotChangePct.toFixed(2)}%)
              </span>
            {/if}
            {#if spotDate} · {spotDate}{/if}
          </p>
        {:else if spotError}
          <p class="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-[11px] text-amber-200">
            {spotError} — you can enter Market Value manually below.
          </p>
        {/if}
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div class="min-w-0">
          <label for="c-qty" class="mb-1 block text-xs text-slate-300">Coins / Units</label>
          <input
            id="c-qty"
            type="number"
            step="any"
            min="0"
            required
            bind:value={cQty}
            oninput={recalcValueFromSpot}
            placeholder="0.5"
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
          />
        </div>
        <div class="min-w-0">
          <label for="c-value" class="mb-1 block text-xs text-slate-300">Market Value</label>
          <MoneyInput
            id="c-value"
            required
            prefix="$"
            allowCents={true}
            bind:value={cValue}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="min-w-0">
          <label for="c-cost" class="mb-1 block text-xs text-slate-300">Cost Basis</label>
          <MoneyInput
            id="c-cost"
            prefix="$"
            allowCents={true}
            bind:value={cCost}
            placeholder="Optional"
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
      </div>

      {#if formError}
        <p class="rounded-lg border border-rose-500/35 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
          {formError}
        </p>
      {/if}

      <div class="flex justify-end gap-2 pt-2">
        <button
          type="button"
          onclick={() => (showModal = false)}
          class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300 hover:bg-slate-800"
        >
          Cancel
        </button>
        <button
          type="submit"
          disabled={saving}
          class="rounded-lg bg-orange-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-orange-400 disabled:opacity-60"
        >
          {saving ? 'Saving…' : editingExisting ? 'Save Changes' : `Save ${shortCoinTicker(cTicker)}`}
        </button>
      </div>
    </form>
  </Modal>
{/if}
