<script lang="ts">
  import { Pencil, Plus, RefreshCw, Trash2 } from '@lucide/svelte';
  import BullionIcon from './BullionIcon.svelte';
  import { api } from '../lib/api';
  import { dollarsToCents, formatMoney, parseOptionalNonNegativeCents } from '../lib/format';
  import {
    formatPrice,
    formatShares,
    GRAMS_PER_TROY_OZ,
    isPreciousMetalsAccount,
    METAL_PRESETS
  } from '../lib/investments';
  import type { Account, HoldingView } from '../lib/types';
  import { ui } from '../lib/ui.svelte';
  import Modal from './Modal.svelte';
  import MoneyInput from './MoneyInput.svelte';
  import SegmentedControl from './SegmentedControl.svelte';

  type MetalId = (typeof METAL_PRESETS)[number]['id'];
  type WeightUnit = 'oz' | 'g' | 'kg';

  let {
    accounts,
    holdings,
    openAddSeq = 0,
    onChanged
  }: {
    accounts: Account[];
    holdings: HoldingView[];
    openAddSeq?: number;
    onChanged: () => Promise<void> | void;
  } = $props();

  let refreshingSpot = $state(false);
  let showModal = $state(false);
  let editingExisting = $state(false);
  let selectedMetalId = $state<MetalId>('gold');
  let mName = $state('Gold Bullion');
  let mQty = $state('1');
  let mUnit = $state<WeightUnit>('oz');
  let mValue = $state('');
  let mCost = $state('');
  let spotPriceMicros = $state<number | null>(null);
  let spotDate = $state('');
  let spotBusy = $state(false);
  let spotError = $state('');
  let saving = $state(false);
  let formError = $state('');
  let lastAddSeq = $state(0);

  let totalCents = $derived(holdings.reduce((sum, h) => sum + h.market_value_cents, 0));
  let totalBasisCents = $derived(
    holdings.reduce((sum, h) => sum + (h.cost_basis_cents ?? 0), 0)
  );
  let hasAnyBasis = $derived(holdings.some((h) => h.cost_basis_cents != null));

  let activePreset = $derived(
    METAL_PRESETS.find((p) => p.id === selectedMetalId) ?? METAL_PRESETS[0]
  );

  let matchingHolding = $derived(
    holdings.find((h) => (h.ticker ?? '').toUpperCase() === activePreset.symbol) ?? null
  );

  let troyOz = $derived.by(() => {
    const raw = parseFloat(mQty || '0');
    if (!Number.isFinite(raw) || raw <= 0) return 0;
    if (mUnit === 'g') return raw / GRAMS_PER_TROY_OZ;
    if (mUnit === 'kg') return (raw * 1000) / GRAMS_PER_TROY_OZ;
    return raw;
  });

  function metalBadge(ticker?: string | null): { label: string; cls: string } {
    const t = (ticker ?? '').toUpperCase();
    if (t === 'GC=F' || t === 'GOLD' || t === 'XAU' || t === 'XAUUSD') {
      return { label: 'Gold', cls: 'border-amber-500/35 bg-amber-500/15 text-amber-300' };
    }
    if (t === 'SI=F' || t === 'SILVER' || t === 'XAG' || t === 'XAGUSD') {
      return { label: 'Silver', cls: 'border-slate-400/35 bg-slate-400/15 text-slate-200' };
    }
    if (t === 'PL=F' || t === 'PLATINUM' || t === 'XPT') {
      return { label: 'Platinum', cls: 'border-sky-400/35 bg-sky-400/15 text-sky-200' };
    }
    if (t === 'PA=F' || t === 'PALLADIUM' || t === 'XPD') {
      return { label: 'Palladium', cls: 'border-indigo-400/35 bg-indigo-400/15 text-indigo-200' };
    }
    return { label: 'Metal', cls: 'border-amber-500/35 bg-amber-500/15 text-amber-300' };
  }

  function recalcValueFromSpot() {
    if (spotPriceMicros == null || spotPriceMicros <= 0) return;
    if (troyOz > 0) {
      mValue = ((troyOz * spotPriceMicros) / 1_000_000).toFixed(2);
    }
  }

  async function lookupSpot(symbol: string) {
    spotBusy = true;
    spotError = '';
    try {
      const q = await api.lookupQuote(symbol, 'commodity');
      if (q.price_micros > 0) {
        spotPriceMicros = q.price_micros;
        spotDate = q.price_date;
        recalcValueFromSpot();
      }
    } catch (err) {
      spotError = err instanceof Error ? err.message : 'Unable to fetch live spot price';
    } finally {
      spotBusy = false;
    }
  }

  function selectPreset(id: MetalId) {
    const prevDefault = activePreset.defaultName;
    selectedMetalId = id;
    const next = METAL_PRESETS.find((p) => p.id === id) ?? METAL_PRESETS[0];
    if (!mName.trim() || mName === prevDefault) {
      mName = next.defaultName;
    }
    spotPriceMicros = null;
    spotDate = '';
    void lookupSpot(next.symbol);
  }

  function openAdd() {
    editingExisting = false;
    selectedMetalId = 'gold';
    mName = METAL_PRESETS[0].defaultName;
    mQty = '1';
    mUnit = 'oz';
    mValue = '';
    mCost = '';
    spotPriceMicros = null;
    spotDate = '';
    spotError = '';
    formError = '';
    showModal = true;
    void lookupSpot(METAL_PRESETS[0].symbol);
  }

  function openEdit(h: HoldingView) {
    editingExisting = true;
    const t = (h.ticker ?? '').toUpperCase();
    const matched = METAL_PRESETS.find((p) => p.symbol === t) ?? METAL_PRESETS[0];
    selectedMetalId = matched.id;
    mName = h.security_name || matched.defaultName;
    mUnit = 'oz';
    mQty = String(Number((h.quantity_micros / 1_000_000).toFixed(6)));
    mValue = (h.market_value_cents / 100).toFixed(2);
    mCost = h.cost_basis_cents != null ? (h.cost_basis_cents / 100).toFixed(2) : '';
    spotPriceMicros = h.price_micros > 0 ? h.price_micros : null;
    spotDate = h.snapshot_date;
    spotError = '';
    formError = '';
    showModal = true;
    void lookupSpot(matched.symbol);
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
          : 'Spot prices are up to date'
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
    if (troyOz <= 0) {
      formError = 'Enter a quantity greater than zero.';
      return;
    }
    const parsedCB = parseOptionalNonNegativeCents(mCost);
    if (!parsedCB.ok) {
      formError = parsedCB.error;
      return;
    }
    saving = true;
    try {
      let container = accounts.find((a) => isPreciousMetalsAccount(a)) ?? null;
      if (!container) {
        container = await api.createAccount({
          name: 'Precious Metals',
          type: 'asset',
          subtype: 'precious_metals',
          current_balance_cents: 0,
          include_in_net_worth: true,
          include_in_budget: false
        });
      }
      await api.createHolding({
        account_id: container.id,
        ticker: activePreset.symbol,
        security_name: mName.trim() || activePreset.defaultName,
        security_type: 'commodity',
        asset_class: 'alternatives',
        quantity_micros: Math.round(troyOz * 1_000_000),
        price_micros: spotPriceMicros ?? 0,
        market_value_cents: dollarsToCents(mValue),
        cost_basis_cents: parsedCB.cents
      });
      showModal = false;
      ui.bumpDataVersion();
      ui.toast.success(`${editingExisting ? 'Updated' : 'Saved'} ${activePreset.label}`);
      await onChanged();
    } catch (err) {
      formError = err instanceof Error ? err.message : 'Failed to save precious metal';
    } finally {
      saving = false;
    }
  }

  async function handleDelete(h: HoldingView) {
    const ok = await ui.confirmDialog({
      title: `Remove ${h.security_name}`,
      message: 'Remove this precious metal position from your assets?',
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
      ui.toast.error(err instanceof Error ? err.message : 'Failed to remove position');
    }
  }
</script>

<div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
  <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
    <div class="flex min-w-0 items-center gap-2.5">
      <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-amber-500/30 bg-amber-500/15">
        <BullionIcon class="h-4.5 w-4.5 text-amber-400" />
      </div>
      <div class="min-w-0">
        <h3 class="text-sm font-semibold text-white">Precious Metals</h3>
        <p class="text-xs text-slate-400 tabular-nums">
          {#if holdings.length > 0}
            {holdings.length} position{holdings.length === 1 ? '' : 's'} · {formatMoney(totalCents)}
            {#if hasAnyBasis}
              <span class={totalCents - totalBasisCents >= 0 ? 'text-emerald-400' : 'text-rose-400'}>
                ({totalCents - totalBasisCents >= 0 ? '+' : ''}{formatMoney(totalCents - totalBasisCents)})
              </span>
            {/if}
          {:else}
            Live spot tracking for Gold, Silver, Platinum &amp; Palladium
          {/if}
        </p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      {#if holdings.length > 0}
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
        onclick={openAdd}
        class="inline-flex items-center gap-1.5 rounded-lg bg-amber-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-amber-400"
      >
        <Plus class="h-3.5 w-3.5" />
        Add Metal
      </button>
    </div>
  </div>

  {#if holdings.length === 0}
    <div class="rounded-xl border border-dashed border-slate-700 bg-slate-950/40 px-4 py-7 text-center">
      <p class="text-sm text-slate-300">No precious metals tracked yet.</p>
      <p class="mt-1 text-xs text-slate-500">
        Add bullion, coins, or bars in troy oz, grams, or kilograms — spot prices refresh automatically with no extra account setup.
      </p>
      <button
        type="button"
        onclick={openAdd}
        class="mt-3 inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-1.5 text-xs font-semibold text-amber-300 hover:bg-amber-500/20"
      >
        <Plus class="h-3.5 w-3.5" />
        Add Gold or Silver
      </button>
    </div>
  {:else}
    <div class="divide-y divide-slate-800/80">
      {#each holdings as h (h.id)}
        <div class="flex flex-wrap items-center justify-between gap-3 py-3">
          <div class="min-w-0 flex-1">
            <div class="flex min-w-0 items-center gap-2">
              <span class="shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold {metalBadge(h.ticker).cls}">
                {metalBadge(h.ticker).label}
              </span>
              <span class="truncate text-sm font-medium text-white" title={h.security_name}>
                {h.security_name}
              </span>
            </div>
            <div class="mt-0.5 text-xs text-slate-400 tabular-nums">
              {formatShares(h.quantity_micros, 'commodity')} oz
              {#if h.price_micros > 0}
                · @ {formatPrice(h.price_micros)}/oz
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
                title="Edit metal position"
                aria-label="Edit {h.security_name}"
              >
                <Pencil class="h-4 w-4" />
              </button>
              <button
                type="button"
                onclick={() => void handleDelete(h)}
                class="rounded-lg p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                title="Remove metal position"
                aria-label="Remove {h.security_name}"
              >
                <Trash2 class="h-4 w-4" />
              </button>
            </div>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

{#if showModal}
  <Modal
    open={true}
    onClose={() => (showModal = false)}
    title={editingExisting ? 'Update Precious Metal' : 'Add Precious Metal'}
    maxWidth="md"
    closeLabel="Close precious metal modal"
  >
    <form onsubmit={handleSave} class="space-y-4">
      <div>
        <span class="mb-1.5 block text-xs text-slate-300">Metal</span>
        <div class="grid grid-cols-4 gap-1.5">
          {#each METAL_PRESETS as preset (preset.id)}
            <button
              type="button"
              onclick={() => selectPreset(preset.id)}
              class="rounded-lg border px-2 py-2 text-xs font-semibold transition {selectedMetalId === preset.id
                ? 'border-amber-500/60 bg-amber-500/20 text-amber-200'
                : 'border-slate-700 bg-slate-950 text-slate-400 hover:text-white'}"
            >
              {preset.label}
            </button>
          {/each}
        </div>
        {#if spotBusy}
          <p class="mt-1.5 text-[11px] text-slate-400">Fetching live spot price…</p>
        {:else if spotPriceMicros != null && spotPriceMicros > 0}
          <p class="mt-1.5 text-[11px] text-emerald-300 tabular-nums">
            Live spot: <strong>{formatPrice(spotPriceMicros)}/oz</strong>
            {#if spotDate} · {spotDate}{/if}
          </p>
        {:else if spotError}
          <p class="mt-1.5 text-[11px] text-amber-300">
            {spotError} — you can enter Market Value manually below.
          </p>
        {/if}
        {#if !editingExisting && matchingHolding}
          <p class="mt-1.5 rounded-lg border border-amber-500/30 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-200 tabular-nums">
            Already tracking {formatShares(matchingHolding.quantity_micros, 'commodity')} oz of {activePreset.label} — saving will update your total for today.
          </p>
        {/if}
      </div>

      <div>
        <label for="m-name" class="mb-1 block text-xs text-slate-300">Description</label>
        <input
          id="m-name"
          bind:value={mName}
          placeholder={activePreset.defaultName}
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
        />
      </div>

      <div class="space-y-2">
        <div class="flex items-end justify-between gap-2">
          <div class="min-w-0 flex-1">
            <label for="m-qty" class="mb-1 block text-xs text-slate-300">Quantity</label>
            <input
              id="m-qty"
              type="number"
              step="any"
              min="0"
              required
              bind:value={mQty}
              oninput={recalcValueFromSpot}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
            />
          </div>
          <SegmentedControl
            size="sm"
            ariaLabel="Weight unit"
            options={[
              { value: 'oz' as WeightUnit, label: 'Troy Oz', shortLabel: 'oz' },
              { value: 'g' as WeightUnit, label: 'Grams', shortLabel: 'g' },
              { value: 'kg' as WeightUnit, label: 'kg', shortLabel: 'kg' }
            ]}
            value={mUnit}
            onChange={(u) => {
              mUnit = u;
              recalcValueFromSpot();
            }}
          />
        </div>
        {#if mUnit !== 'oz' && troyOz > 0}
          <p class="text-[11px] text-slate-400 tabular-nums">
            = {troyOz.toFixed(4)} troy oz
          </p>
        {/if}
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div class="min-w-0">
          <label for="m-value" class="mb-1 block text-xs text-slate-300">Market Value</label>
          <MoneyInput
            id="m-value"
            required
            prefix="$"
            allowCents={true}
            bind:value={mValue}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="min-w-0">
          <label for="m-cost" class="mb-1 block text-xs text-slate-300">Purchase Cost (optional)</label>
          <MoneyInput
            id="m-cost"
            prefix="$"
            allowCents={true}
            bind:value={mCost}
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
          class="rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-60"
        >
          {saving ? 'Saving…' : editingExisting ? 'Save Changes' : `Save ${activePreset.label}`}
        </button>
      </div>
    </form>
  </Modal>
{/if}
