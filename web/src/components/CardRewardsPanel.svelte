<script lang="ts">
  import { CreditCard, Pencil, Plus, RotateCcw, Sparkles, Trash2 } from '@lucide/svelte';
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { formatMoney } from '../lib/format';
  import type {
    CardProfile,
    CardRewardRule,
    CardRewardsCatalog,
    CardSummary,
    RewardsReport
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  type RewardsQuery = {
    range?: '90d' | 'ytd' | '12m';
    months?: number;
    start_date?: string;
    end_date?: string;
  };

  let { query }: { query?: RewardsQuery } = $props();

  let range = $state<'90d' | 'ytd' | '12m'>('90d');
  let report = $state<RewardsReport | null>(null);
  let catalog = $state<CardRewardsCatalog | null>(null);
  let loading = $state(true);
  let error = $state('');
  let lastQueryKey = $state('');

  // Card profile edit modal state
  let editingCard = $state<CardSummary | null>(null);
  let selectedPresetId = $state('');
  let draftName = $state('');
  let draftIssuer = $state('');
  let draftCurrency = $state<'cashback' | 'points' | 'miles'>('cashback');
  let draftPointValue = $state('1');
  let draftAnnualFee = $state('0');
  let draftBaseRate = $state('1');
  let draftExcluded = $state(false);
  let draftRules = $state<
    Array<{
      category: string;
      merchantText: string;
      excludeText: string;
      rate: string;
      capDollars: string;
      capPeriod: '' | 'monthly' | 'quarterly' | 'annual';
      note: string;
    }>
  >([]);
  let savingProfile = $state(false);

  const RULE_CATEGORIES = [
    '',
    'Groceries',
    'Dining Out',
    'Travel',
    'Transportation',
    'Subscriptions',
    'Utilities',
    'Shopping',
    'Entertainment',
    'Healthcare',
    'Housing',
    'Personal Care',
    'Fitness',
    'Home Maintenance',
    'Pets'
  ];

  async function loadReport(nextParam: '90d' | 'ytd' | '12m' | RewardsQuery = query ?? range) {
    loading = true;
    error = '';
    try {
      const [rep, cat] = await Promise.all([
        api.getCardRewardsReport(nextParam),
        catalog ? Promise.resolve(catalog) : api.getCardRewardsCatalog()
      ]);
      report = rep;
      catalog = cat;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load card rewards report';
    } finally {
      loading = false;
    }
  }

  function changeRange(r: '90d' | 'ytd' | '12m') {
    range = r;
    void loadReport(r);
  }

  function formatCatalogVersion(ver?: string): string {
    if (!ver) return '—';
    return /^\d/.test(ver) ? `v${ver}` : ver;
  }

  function formatRate(rate: number, currency: string): string {
    const clean = Number.isInteger(rate) ? String(rate) : rate.toFixed(1);
    return currency === 'cashback' ? `${clean}%` : `${clean}x`;
  }

  function openEditModal(cs: CardSummary) {
    editingCard = cs;
    selectedPresetId = cs.profile.catalog_id ?? '';
    draftName = cs.profile.card_name;
    draftIssuer = cs.profile.issuer ?? '';
    draftCurrency = cs.profile.currency;
    draftPointValue = String(cs.profile.point_value_cents ?? 1);
    draftAnnualFee = String((cs.profile.annual_fee_cents ?? 0) / 100);
    draftBaseRate = String(cs.profile.base_rate ?? 1);
    draftExcluded = Boolean(cs.profile.excluded);
    draftRules = (cs.profile.rules ?? []).map((r) => ({
      category: r.category ?? '',
      merchantText: (r.merchant_contains ?? []).join(', '),
      excludeText: (r.exclude_merchants ?? []).join(', '),
      rate: String(r.rate ?? 1),
      capDollars: r.cap_cents ? String(r.cap_cents / 100) : '',
      capPeriod: r.cap_period ?? '',
      note: r.note ?? ''
    }));
  }

  function applyPreset() {
    if (!catalog || !selectedPresetId) return;
    const found = catalog.cards.find((c) => c.id === selectedPresetId);
    if (!found) return;
    draftName = found.name;
    draftIssuer = found.issuer;
    draftCurrency = found.currency;
    draftPointValue = String(found.default_point_value_cents);
    draftAnnualFee = String(found.annual_fee_cents / 100);
    draftBaseRate = String(found.base_rate);
    draftRules = (found.rules ?? []).map((r) => ({
      category: r.category ?? '',
      merchantText: (r.merchant_contains ?? []).join(', '),
      excludeText: (r.exclude_merchants ?? []).join(', '),
      rate: String(r.rate),
      capDollars: r.cap_cents ? String(r.cap_cents / 100) : '',
      capPeriod: r.cap_period ?? '',
      note: r.note ?? ''
    }));
  }

  function addDraftRule() {
    draftRules = [
      ...draftRules,
      {
        category: 'Groceries',
        merchantText: '',
        excludeText: '',
        rate: '3',
        capDollars: '',
        capPeriod: '',
        note: ''
      }
    ];
  }

  function removeDraftRule(idx: number) {
    draftRules = draftRules.filter((_, i) => i !== idx);
  }

  function splitCSV(raw: string): string[] {
    return raw
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
  }

  async function saveProfile(e: Event) {
    e.preventDefault();
    if (!editingCard) return;
    savingProfile = true;
    error = '';
    try {
      const rules: CardRewardRule[] = draftRules.map((r) => {
        const capDol = parseFloat(r.capDollars);
        const capCents = Number.isFinite(capDol) && capDol > 0 ? Math.round(capDol * 100) : 0;
        const merchants = splitCSV(r.merchantText);
        const excludes = splitCSV(r.excludeText);
        return {
          category: r.category.trim(),
          merchant_contains: merchants.length > 0 ? merchants : undefined,
          exclude_merchants: excludes.length > 0 ? excludes : undefined,
          rate: Math.max(0, parseFloat(r.rate) || 0),
          cap_cents: capCents || undefined,
          cap_period: capCents > 0 ? r.capPeriod || 'annual' : '',
          note: r.note.trim() || undefined
        };
      });
      const profile: Partial<CardProfile> = {
        catalog_id: selectedPresetId || undefined,
        card_name: draftName.trim() || editingCard.account_name,
        issuer: draftIssuer.trim(),
        currency: draftCurrency,
        point_value_cents: Math.max(0.1, parseFloat(draftPointValue) || 1),
        annual_fee_cents: Math.max(0, Math.round((parseFloat(draftAnnualFee) || 0) * 100)),
        base_rate: Math.max(0, parseFloat(draftBaseRate) || 0),
        excluded: draftExcluded,
        rules
      };
      await api.saveCardRewardsProfile(editingCard.account_id, profile);
      ui.toast.success(`Saved reward profile for ${profile.card_name}`);
      editingCard = null;
      await loadReport(range);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save card profile';
    } finally {
      savingProfile = false;
    }
  }

  async function resetProfile() {
    if (!editingCard) return;
    savingProfile = true;
    try {
      await api.resetCardRewardsProfile(editingCard.account_id);
      ui.toast.success(`Reset ${editingCard.account_name} to auto-match`);
      editingCard = null;
      await loadReport(range);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to reset card profile';
    } finally {
      savingProfile = false;
    }
  }

  $effect(() => {
    const q = query;
    const key = q ? JSON.stringify(q) : `internal:${range}`;
    if (key === lastQueryKey) return;
    lastQueryKey = key;
    void loadReport(q ?? range);
  });
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <CreditCard class="h-4 w-4 text-emerald-400" />
        Credit Card Rewards Optimizer
      </div>
      {#if report?.period_start && report?.period_end}
        <p class="mt-0.5 text-xs text-slate-400 tabular-nums">
          Estimated from card rules ({report.period_start} → {report.period_end}) · Catalog {formatCatalogVersion(report.catalog_version)} ({report.catalog_source || 'builtin'})
        </p>
      {/if}
    </div>
    {#if !query}
      <div class="inline-flex rounded-lg border border-slate-800 bg-slate-900 p-0.5 text-xs">
        {#each [['90d', '90D'], ['ytd', 'YTD'], ['12m', '12M']] as [val, label]}
          <button
            type="button"
            onclick={() => changeRange(val as '90d' | 'ytd' | '12m')}
            class="rounded-md px-3 py-1.5 font-medium transition {range === val
              ? 'bg-emerald-500 text-slate-950'
              : 'text-slate-400 hover:text-white'}"
          >
            {label}
          </button>
        {/each}
      </div>
    {/if}
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}

  {#if loading && !report}
    <div class="h-48 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if report}
    <!-- KPI Strip -->
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Est. Rewards Earned</div>
        <div class="mt-1 truncate text-xl font-semibold text-emerald-400 tabular-nums">
          {formatMoney(report.summary.estimated_rewards_cents)}
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          On {formatMoney(report.summary.total_spend_cents)} spend
        </div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Missed Opportunity</div>
        <div class="mt-1 truncate text-xl font-semibold tabular-nums {report.summary.missed_rewards_cents > 0 ? 'text-amber-300' : 'text-slate-200'}">
          {formatMoney(report.summary.missed_rewards_cents)}
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          Optimal {formatMoney(report.summary.optimal_rewards_cents)}
        </div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Avg Effective Return</div>
        <div class="mt-1 truncate text-xl font-semibold text-sky-300 tabular-nums">
          {report.summary.avg_effective_return_pct.toFixed(2)}%
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500">
          {report.summary.active_card_count} active card{report.summary.active_card_count === 1 ? '' : 's'}
        </div>
      </div>
      <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="text-xs text-slate-400">Actual Cash Back Inflows</div>
        <div class="mt-1 truncate text-xl font-semibold text-teal-300 tabular-nums">
          {formatMoney(report.summary.actual_cashback_inflows_cents)}
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500">
          Cash Back &amp; Rewards ledger
        </div>
      </div>
    </div>

    {#if report.cards.length === 0}
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-6 text-center text-sm text-slate-400">
        No credit card accounts found. Link or add a credit card account to start tracking rewards.
      </div>
    {:else}
      <!-- Best Card to Use Cheat Sheet -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div class="mb-3 flex items-center gap-2 text-sm font-semibold text-white">
          <Sparkles class="h-4 w-4 text-emerald-400" />
          Best Card to Use
        </div>
        <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-5">
          {#each report.best_card_by_category as item}
            <div class="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
              <div class="text-[11px] text-slate-400">{item.category}</div>
              <div class="mt-1 truncate text-xs font-semibold text-white" title={item.card_name}>
                {item.card_name}
              </div>
              <div class="mt-0.5 flex items-baseline gap-1.5 tabular-nums">
                <span class="text-sm font-semibold text-emerald-400">
                  {formatRate(item.rate, item.currency)}
                </span>
                {#if item.currency !== 'cashback'}
                  <span class="text-[10px] text-slate-500">({item.effective_pct.toFixed(1)}% eff.)</span>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      </div>

      <!-- Spend-Cap Tracker -->
      {#if report.cap_progress.length > 0}
        <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Spend-Cap Progress</h3>
          <div class="grid gap-3 md:grid-cols-2">
            {#each report.cap_progress as cp}
              <div class="rounded-xl border border-slate-800/80 bg-slate-950/60 p-3.5">
                <div class="flex items-center justify-between gap-2 text-xs">
                  <div class="min-w-0 truncate font-medium text-white">
                    {cp.card_name} · {cp.label}
                  </div>
                  <span class="shrink-0 tabular-nums font-semibold {cp.used_pct >= 90 ? 'text-amber-300' : 'text-emerald-400'}">
                    {cp.used_pct.toFixed(0)}%
                  </span>
                </div>
                <div class="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
                  <div
                    class="h-full rounded-full {cp.used_pct >= 100
                      ? 'bg-rose-400'
                      : cp.used_pct >= 80
                        ? 'bg-amber-400'
                        : 'bg-emerald-500'}"
                    style:width="{Math.min(100, cp.used_pct)}%"
                  ></div>
                </div>
                <div class="mt-1.5 flex items-center justify-between text-[11px] text-slate-400 tabular-nums">
                  <span>{formatMoney(cp.spent_cents)} / {formatMoney(cp.cap_cents)}</span>
                  <span class="capitalize">{cp.cap_period} ({cp.period_key})</span>
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      <!-- Missed Rewards Audit -->
      <div class="grid gap-6 xl:grid-cols-2">
        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Missed Rewards by Category</h3>
          {#if report.missed_by_category.length === 0}
            <p class="py-6 text-xs text-slate-500">
              Nice work — no missed rewards detected for this period.
            </p>
          {:else}
            <div class="divide-y divide-slate-800/80 text-xs">
              {#each report.missed_by_category as row}
                <div class="flex items-center justify-between gap-3 py-2.5">
                  <div class="min-w-0 flex-1">
                    <div class="font-medium text-white">{row.category}</div>
                    <div class="text-[11px] text-slate-400">
                      Spent {formatMoney(row.spend_cents)} · Use <span class="text-emerald-300">{row.best_card_name}</span>
                    </div>
                  </div>
                  <div class="shrink-0 text-right tabular-nums">
                    <div class="font-semibold text-amber-300">-{formatMoney(row.missed_cents)}</div>
                    <div class="text-[10px] text-slate-500">
                      {formatMoney(row.actual_rewards_cents)} / {formatMoney(row.optimal_rewards_cents)}
                    </div>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <h3 class="mb-3 text-sm font-semibold text-white">Top Missed Purchases</h3>
          {#if report.top_missed_transactions.length === 0}
            <p class="py-6 text-xs text-slate-500">
              Every evaluated purchase used your highest-earning active card.
            </p>
          {:else}
            <div class="max-h-72 divide-y divide-slate-800/80 overflow-y-auto text-xs">
              {#each report.top_missed_transactions as t}
                <div class="flex items-center justify-between gap-3 py-2.5">
                  <div class="min-w-0 flex-1">
                    <div class="truncate font-medium text-white">{t.merchant}</div>
                    <div class="text-[11px] text-slate-400">
                      {t.date} · {t.used_card_name} ({t.used_effective_pct.toFixed(1)}%) → <span class="text-emerald-300">{t.best_card_name} ({t.best_effective_pct.toFixed(1)}%)</span>
                    </div>
                  </div>
                  <div class="shrink-0 text-right tabular-nums">
                    <div class="font-semibold text-amber-300">-{formatMoney(t.missed_cents)}</div>
                    <div class="text-[10px] text-slate-500">{formatMoney(t.amount_cents)}</div>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      <!-- Your Credit Cards & Annual Fee ROI -->
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-semibold text-white">Your Credit Cards &amp; Annual Fee ROI</h3>
          <span class="text-[11px] text-slate-400 tabular-nums">
            Total annual fees: {formatMoney(report.summary.total_annual_fees_cents)}
          </span>
        </div>
        <div class="divide-y divide-slate-800/80">
          {#each report.cards as cs}
            <div class="flex flex-wrap items-center justify-between gap-3 py-3 text-xs {cs.profile.excluded ? 'opacity-55' : ''}">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-semibold text-white">{cs.profile.card_name}</span>
                  {#if cs.mask}
                    <span class="text-slate-500">••{cs.mask}</span>
                  {/if}
                  {#if cs.profile.excluded}
                    <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">Excluded</span>
                  {:else if cs.profile.customized}
                    <span class="rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] text-sky-300">Custom</span>
                  {:else if cs.profile.auto_matched}
                    <span class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">Auto-matched</span>
                  {:else}
                    <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">Unmatched (1% default)</span>
                  {/if}
                </div>
                <div class="mt-0.5 text-[11px] text-slate-400 tabular-nums">
                  Spend {formatMoney(cs.spend_cents)} · Base {formatRate(cs.profile.base_rate, cs.profile.currency)} · Fee {formatMoney(cs.profile.annual_fee_cents)}/yr
                  {#if cs.profile.currency !== 'cashback'}
                    · {cs.profile.point_value_cents}¢/pt
                  {/if}
                </div>
              </div>
              <div class="flex items-center gap-4">
                <div class="text-right tabular-nums">
                  <div class="font-semibold text-emerald-400">
                    {formatMoney(cs.estimated_rewards_cents)} ({cs.effective_return_pct.toFixed(2)}%)
                  </div>
                  <div class="text-[11px] {cs.net_annual_value_cents >= 0 ? 'text-slate-400' : 'text-rose-400'}">
                    Net ROI {cs.net_annual_value_cents >= 0 ? '+' : ''}{formatMoney(cs.net_annual_value_cents)}/yr
                  </div>
                </div>
                <button
                  type="button"
                  onclick={() => openEditModal(cs)}
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
                >
                  <Pencil class="h-3.5 w-3.5" />
                  Edit
                </button>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  {/if}
</div>

{#if editingCard}
  <Modal
    open={true}
    onClose={() => (editingCard = null)}
    title="Configure Card: {editingCard.account_name}"
    maxWidth="2xl"
    scrollableBody={true}
    closeLabel="Close card rewards modal"
  >
    <form onsubmit={saveProfile} class="space-y-4">
      {#if catalog && catalog.cards.length > 0}
        <div class="flex flex-col gap-2 sm:flex-row sm:items-end">
          <div class="min-w-0 flex-1">
            <label for="cr-preset" class="mb-1 block text-xs text-slate-300">Apply Catalog Preset</label>
            <select
              id="cr-preset"
              bind:value={selectedPresetId}
              class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 text-xs text-white"
            >
              <option value="">Custom / Manual</option>
              {#each catalog.cards as c}
                <option value={c.id}>{c.issuer ? `${c.issuer} — ` : ''}{c.name}</option>
              {/each}
            </select>
          </div>
          <button
            type="button"
            onclick={applyPreset}
            disabled={!selectedPresetId}
            class="h-9 shrink-0 rounded-lg border border-slate-700 px-3.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-40"
          >
            Load Preset
          </button>
        </div>
      {/if}

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label for="cr-name" class="mb-1 block text-xs text-slate-300">Card Name</label>
          <input id="cr-name" required bind:value={draftName} class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 text-xs text-white" />
        </div>
        <div>
          <label for="cr-issuer" class="mb-1 block text-xs text-slate-300">Issuer</label>
          <input id="cr-issuer" bind:value={draftIssuer} class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 text-xs text-white" />
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3 sm:grid-cols-12">
        <div class="col-span-2 sm:col-span-4">
          <label for="cr-currency" class="mb-1 block text-xs text-slate-300">Currency</label>
          <select id="cr-currency" bind:value={draftCurrency} class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white">
            <option value="cashback">Cash Back (%)</option>
            <option value="points">Points (x)</option>
            <option value="miles">Miles (x)</option>
          </select>
        </div>
        <div class="sm:col-span-2">
          <label for="cr-base" class="mb-1 block text-xs text-slate-300">Base Rate</label>
          <input id="cr-base" type="number" step="0.1" min="0" bind:value={draftBaseRate} class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white tabular-nums" />
        </div>
        <div class="sm:col-span-3">
          <label for="cr-ptval" class="mb-1 block text-xs text-slate-300">Value (¢/pt)</label>
          <input id="cr-ptval" type="number" step="0.05" min="0.1" bind:value={draftPointValue} class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white tabular-nums" />
        </div>
        <div class="col-span-2 sm:col-span-3">
          <label for="cr-fee" class="mb-1 block text-xs text-slate-300">Annual Fee ($)</label>
          <input id="cr-fee" type="number" step="1" min="0" bind:value={draftAnnualFee} class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white tabular-nums" />
        </div>
      </div>

      <label class="flex items-center gap-2 text-xs text-slate-300">
        <input type="checkbox" class="h-4 w-4 accent-emerald-500" bind:checked={draftExcluded} />
        Exclude this card from rewards optimization &amp; recommendations
      </label>

      <div class="space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
        <div class="flex items-center justify-between gap-2">
          <span class="text-xs font-semibold text-slate-200">Bonus Category &amp; Merchant Rules</span>
          <button
            type="button"
            onclick={addDraftRule}
            class="inline-flex h-8 shrink-0 items-center gap-1 rounded-md border border-slate-700 px-2.5 text-[11px] font-medium text-slate-200 hover:bg-slate-800"
          >
            <Plus class="h-3 w-3" /> Add Rule
          </button>
        </div>
        {#if draftRules.length === 0}
          <p class="text-[11px] text-slate-500">Uses base rate on all purchases.</p>
        {:else}
          <div class="space-y-3">
            {#each draftRules as r, idx}
              <div class="space-y-2.5 rounded-lg border border-slate-800 bg-slate-900/80 p-3">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">
                    Rule {idx + 1}
                  </span>
                  <button
                    type="button"
                    onclick={() => removeDraftRule(idx)}
                    aria-label="Remove rule {idx + 1}"
                    class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] text-slate-400 hover:bg-rose-500/10 hover:text-rose-300"
                  >
                    <Trash2 class="h-3 w-3" />
                    Remove
                  </button>
                </div>
                <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-12">
                  <div class="col-span-2 sm:col-span-5">
                    <label for="cr-rule-{idx}-cat" class="mb-1 block text-[11px] text-slate-400">Category</label>
                    <select
                      id="cr-rule-{idx}-cat"
                      bind:value={r.category}
                      class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
                    >
                      <option value="">Any / Merchant only</option>
                      {#each RULE_CATEGORIES.slice(1) as cat}
                        <option value={cat}>{cat}</option>
                      {/each}
                    </select>
                  </div>
                  <div class="sm:col-span-2">
                    <label for="cr-rule-{idx}-rate" class="mb-1 block text-[11px] text-slate-400">Rate</label>
                    <input
                      id="cr-rule-{idx}-rate"
                      type="number"
                      step="0.1"
                      min="0"
                      placeholder="3"
                      bind:value={r.rate}
                      class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white tabular-nums"
                    />
                  </div>
                  <div class="sm:col-span-2">
                    <label for="cr-rule-{idx}-cap" class="mb-1 block text-[11px] text-slate-400">Cap ($)</label>
                    <input
                      id="cr-rule-{idx}-cap"
                      type="number"
                      min="0"
                      placeholder="None"
                      bind:value={r.capDollars}
                      class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white tabular-nums"
                    />
                  </div>
                  <div class="col-span-2 sm:col-span-3">
                    <label for="cr-rule-{idx}-period" class="mb-1 block text-[11px] text-slate-400">Cap Period</label>
                    <select
                      id="cr-rule-{idx}-period"
                      bind:value={r.capPeriod}
                      class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
                    >
                      <option value="">No cap</option>
                      <option value="monthly">Monthly</option>
                      <option value="quarterly">Quarterly</option>
                      <option value="annual">Annual</option>
                    </select>
                  </div>
                </div>
                <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  <div>
                    <label for="cr-rule-{idx}-merch" class="mb-1 block text-[11px] text-slate-400">Only merchants (optional)</label>
                    <input
                      id="cr-rule-{idx}-merch"
                      placeholder="e.g. amazon, whole foods"
                      bind:value={r.merchantText}
                      class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
                    />
                  </div>
                  <div>
                    <label for="cr-rule-{idx}-excl" class="mb-1 block text-[11px] text-slate-400">Exclude merchants (optional)</label>
                    <input
                      id="cr-rule-{idx}-excl"
                      placeholder="e.g. walmart, target, costco"
                      bind:value={r.excludeText}
                      class="h-9 w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
                    />
                  </div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 pt-2">
        <div>
          {#if editingCard.profile.customized}
            <button
              type="button"
              onclick={resetProfile}
              disabled={savingProfile}
              class="inline-flex h-9 items-center gap-1.5 rounded-lg border border-slate-700 px-3 text-xs text-slate-300 hover:bg-slate-800 disabled:opacity-50"
            >
              <RotateCcw class="h-3.5 w-3.5" />
              Reset to Auto-Match
            </button>
          {/if}
        </div>
        <div class="flex gap-2">
          <button type="button" onclick={() => (editingCard = null)} class="h-9 rounded-lg border border-slate-700 px-3.5 text-xs text-slate-300 hover:bg-slate-800">Cancel</button>
          <button type="submit" disabled={savingProfile} class="h-9 rounded-lg bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50">
            Save Profile
          </button>
        </div>
      </div>
    </form>
  </Modal>
{/if}
