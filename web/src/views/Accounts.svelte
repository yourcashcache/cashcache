<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { ChevronDown, Home, Pencil, Plus, RefreshCw, Trash2, X } from 'lucide-svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { dollarsToCents, formatAccountType, formatMoney, todayISO, trimInput } from '../lib/format';
  import type { Account, MortgageProfile } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    onFilterAccount,
    initialAction = '',
    actionSeq = 0
  }: {
    onFilterAccount?: (accountID: string, accountName?: string) => void;
    initialAction?: string;
    actionSeq?: number;
  } = $props();

  let handledActionSeq = $state(-1);

  let accounts = $state<Account[]>([]);
  let mortgageProfiles = $state<Record<string, MortgageProfile>>({});
  let rentcastConfigured = $state(false);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let refreshingID = $state<string | null>(null);
  let collapsedTypes = $state<Record<string, boolean>>({});

  function toggleType(type: string) {
    collapsedTypes = { ...collapsedTypes, [type]: !collapsedTypes[type] };
  }

  function groupTotalCents(items: Account[]): number {
    return items.reduce((sum, a) => sum + (a.effective_balance_cents ?? a.current_balance_cents), 0);
  }

  let showAdd = $state(false);
  let addName = $state('');
  let addType = $state<Account['type']>('depository');
  let addSubtype = $state('checking');
  let addInstName = $state('');
  let addInstDomain = $state('');
  let addBalance = $state('0.00');
  let addMask = $state('');
  let addOwnership = $state('100');
  let addAddress = $state('');
  let addValProvider = $state<'manual' | 'rentcast'>('manual');
  let addLinkedLoanID = $state('');
  let addIncNW = $state(true);
  let addIncBudget = $state(true);

  let editAcc = $state<Account | null>(null);
  let editName = $state('');
  let editType = $state<Account['type']>('depository');
  let editSubtype = $state('checking');
  let editInstName = $state('');
  let editInstDomain = $state('');
  let editOwnership = $state('100');
  let editAddress = $state('');
  let editValProvider = $state<'manual' | 'rentcast'>('manual');
  let editLinkedLoanID = $state('');
  let editLinkedAssetID = $state('');
  let editIncNW = $state(true);
  let editIncBudget = $state(true);
  let editBusy = $state(false);

  // Persisted mortgage/loan terms inside Edit modal
  let editLoanRate = $state('');
  let editLoanPI = $state('');
  let editLoanEscrow = $state('');
  let editLoanPMI = $state('');
  let editLoanOrigDate = $state('');
  let editLoanMatDate = $state('');
  let editLoanRemMonths = $state('');
  let editLoanExtra = $state('');

  let loanAccounts = $derived(accounts.filter((a) => a.type === 'loan' || a.type === 'liability'));
  let assetAccounts = $derived(accounts.filter((a) => a.type === 'asset'));
  let accountByID = $derived(new Map(accounts.map((a) => [a.id, a])));
  let linkedPropertyByLoanID = $derived.by(() => {
    const map = new Map<string, Account>();
    for (const a of accounts) {
      if (a.type === 'asset' && a.linked_liability_account_id) {
        map.set(a.linked_liability_account_id, a);
      }
    }
    return map;
  });

  let balAccount = $state<Account | null>(null);
  let balValue = $state('');
  let balDate = $state(todayISO());

  let addOwnershipNum = $derived.by(() => {
    const v = Number(addOwnership);
    if (!Number.isFinite(v) || v <= 0 || v > 100) return 100;
    return v;
  });

  let grouped = $derived.by(() => {
    const map = new Map<string, Account[]>();
    for (const acc of accounts) {
      const list = map.get(acc.type) ?? [];
      list.push(acc);
      map.set(acc.type, list);
    }
    return Array.from(map.entries());
  });

  async function load() {
    const cached = getCachedApi<{ accounts: Account[]; rentcast_configured?: boolean }>('/accounts');
    if (cached) {
      accounts = cached.accounts;
      rentcastConfigured = Boolean(cached.rentcast_configured);
      loading = false;
    } else {
      loading = true;
    }
    error = '';
    try {
      const [res, mpRes] = await Promise.all([
        api.listAccounts(),
        api.listMortgageProfiles().catch(() => ({ profiles: {} as Record<string, MortgageProfile> }))
      ]);
      accounts = res.accounts;
      rentcastConfigured = Boolean(res.rentcast_configured);
      mortgageProfiles = mpRes.profiles ?? {};
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load accounts';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const seq = actionSeq;
    const action = initialAction;
    if (loading || accounts.length === 0 || action !== 'mortgage_terms' || handledActionSeq === seq) return;
    handledActionSeq = seq;
    const linkedLoanIDs = new Set(
      accounts
        .filter((a) => a.type === 'asset' && a.linked_liability_account_id)
        .map((a) => a.linked_liability_account_id!)
    );
    const loans = accounts.filter((a) => {
      if (a.type !== 'loan' && a.type !== 'liability') return false;
      if (a.current_balance_cents === 0) return false;
      return linkedLoanIDs.has(a.id) || (a.subtype ?? '').toLowerCase().includes('mortgage');
    });
    const target = loans.find((a) => !mortgageProfiles[a.id]) ?? loans[0];
    if (!target) return;
    openEdit(target);
    void tick().then(() => {
      const sec = document.getElementById('edit-loan-terms-section');
      sec?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      const firstInput = sec?.querySelector('input') as HTMLInputElement | null;
      firstInput?.focus();
    });
  });

  async function handleCreate(e: Event) {
    e.preventDefault();
    error = '';
    notice = '';
    const ownershipNum = Number(addOwnership);
    if (!Number.isFinite(ownershipNum) || ownershipNum < 0.01 || ownershipNum > 100) {
      error = 'Ownership percentage must be between 0.01 and 100.';
      return;
    }
    const useAddress = addType === 'asset' && addAddress.trim() !== '';
    try {
      await api.createAccount({
        name: addName,
        type: addType,
        subtype: addSubtype,
        institution_name: addInstName.trim() || undefined,
        institution_domain: addInstDomain.trim() || undefined,
        current_balance_cents: dollarsToCents(addBalance),
        mask: addMask || undefined,
        ownership_pct: ownershipNum,
        property_address: useAddress ? addAddress.trim() : undefined,
        valuation_provider: addType === 'asset' ? addValProvider : undefined,
        linked_liability_account_id: addType === 'asset' && addLinkedLoanID ? addLinkedLoanID : undefined,
        auto_fetch_valuation: useAddress && addValProvider === 'rentcast' && rentcastConfigured,
        include_in_net_worth: addIncNW,
        include_in_budget: addIncBudget
      });
      showAdd = false;
      addName = '';
      addInstName = '';
      addInstDomain = '';
      addBalance = '0.00';
      addMask = '';
      addOwnership = '100';
      addAddress = '';
      addValProvider = 'manual';
      addLinkedLoanID = '';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create account';
    }
  }

  function openEdit(acc: Account) {
    editAcc = acc;
    editName = acc.name;
    editType = acc.type;
    editSubtype = acc.subtype;
    editInstName = acc.institution_name ?? '';
    editInstDomain = acc.institution_domain ?? '';
    editOwnership = String(acc.ownership_pct ?? 100);
    editAddress = acc.property_address ?? '';
    editValProvider = acc.valuation_provider ?? 'manual';
    editLinkedLoanID = acc.linked_liability_account_id ?? '';
    editLinkedAssetID = linkedPropertyByLoanID.get(acc.id)?.id ?? '';
    editIncNW = acc.include_in_net_worth;
    editIncBudget = acc.include_in_budget;
    const mp = mortgageProfiles[acc.id];
    editLoanRate = mp ? String(mp.interest_rate_pct ?? '') : '';
    editLoanPI = mp && mp.monthly_pi_cents > 0 ? String(mp.monthly_pi_cents / 100) : '';
    editLoanEscrow = mp && (mp.monthly_escrow_cents ?? 0) > 0 ? String((mp.monthly_escrow_cents ?? 0) / 100) : '';
    editLoanPMI = mp && mp.monthly_pmi_cents > 0 ? String(mp.monthly_pmi_cents / 100) : '';
    editLoanOrigDate = mp?.origination_date ?? '';
    editLoanMatDate = mp?.maturity_date ?? '';
    editLoanRemMonths = mp && mp.remaining_months > 0 ? String(mp.remaining_months) : '';
    editLoanExtra = mp && mp.extra_monthly_cents > 0 ? String(mp.extra_monthly_cents / 100) : '';
    error = '';
  }

  async function handleSaveEdit(e: Event) {
    e.preventDefault();
    if (!editAcc) return;
    const ownershipNum = Number(editOwnership);
    if (!Number.isFinite(ownershipNum) || ownershipNum < 0.01 || ownershipNum > 100) {
      error = 'Ownership percentage must be between 0.01 and 100.';
      return;
    }
    editBusy = true;
    error = '';
    notice = '';
    try {
      await api.updateAccount(editAcc.id, {
        name: editName.trim(),
        type: editType,
        subtype: editSubtype.trim() || 'other',
        institution_name: editInstName.trim(),
        institution_domain: editInstDomain.trim(),
        ownership_pct: ownershipNum,
        property_address: editAddress.trim(),
        valuation_provider: editAddress.trim() ? editValProvider : '',
        linked_liability_account_id: editType === 'asset' ? editLinkedLoanID : '',
        include_in_net_worth: editIncNW,
        include_in_budget: editIncBudget
      });
      // Two-way link: if editing a loan/mortgage, update the associated property's linked_liability_account_id
      if (editType === 'loan' || editType === 'liability') {
        const prevProp = linkedPropertyByLoanID.get(editAcc.id);
        const prevPropID = prevProp?.id ?? '';
        if (editLinkedAssetID !== prevPropID) {
          if (prevPropID) {
            await api.updateAccount(prevPropID, { linked_liability_account_id: '' });
          }
          if (editLinkedAssetID) {
            await api.updateAccount(editLinkedAssetID, { linked_liability_account_id: editAcc.id });
          }
        }
      }
      // Persist mortgage/loan terms when entered for a loan or liability account
      if ((editType === 'loan' || editType === 'liability') && (trimInput(editLoanRate) || trimInput(editLoanPI) || trimInput(editLoanMatDate) || trimInput(editLoanOrigDate) || trimInput(editLoanEscrow))) {
        const existing = mortgageProfiles[editAcc.id];
        const num = (s: string | number | null | undefined, fallback = 0) => {
          if (trimInput(s) === '') return fallback;
          const v = Number(s);
          return Number.isFinite(v) && v >= 0 ? v : fallback;
        };
        const merged: MortgageProfile = {
          account_id: editAcc.id,
          interest_rate_pct: num(editLoanRate, existing?.interest_rate_pct ?? 6.5),
          monthly_pi_cents: trimInput(editLoanPI) ? Math.max(0, dollarsToCents(editLoanPI)) : (existing?.monthly_pi_cents ?? 0),
          monthly_escrow_cents: trimInput(editLoanEscrow) ? Math.max(0, dollarsToCents(editLoanEscrow)) : 0,
          remaining_months: trimInput(editLoanRemMonths) ? Math.max(0, Math.round(num(editLoanRemMonths, 0))) : (existing?.remaining_months ?? 360),
          original_term_months: existing?.original_term_months ?? 360,
          origination_date: trimInput(editLoanOrigDate),
          maturity_date: trimInput(editLoanMatDate),
          loan_type: existing?.loan_type ?? 'fixed',
          lender_name: existing?.lender_name ?? '',
          monthly_pmi_cents: trimInput(editLoanPMI) ? Math.max(0, dollarsToCents(editLoanPMI)) : 0,
          extra_monthly_cents: trimInput(editLoanExtra) ? Math.max(0, dollarsToCents(editLoanExtra)) : 0,
          closing_cost_pct: existing?.closing_cost_pct ?? 2.5,
          closing_cost_cents: existing?.closing_cost_cents ?? 0,
          stay_years: existing?.stay_years ?? 7,
          expected_invest_return_pct: existing?.expected_invest_return_pct ?? 7.0,
          marginal_tax_rate_pct: existing?.marginal_tax_rate_pct ?? 0,
          custom_refi_30_pct: existing?.custom_refi_30_pct ?? 0,
          custom_refi_15_pct: existing?.custom_refi_15_pct ?? 0
        };
        await api.saveMortgageProfile(editAcc.id, merged);
      }
      notice = `Updated ${editName.trim()}.`;
      editAcc = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update account';
    } finally {
      editBusy = false;
    }
  }

  async function handleRefreshValuation(acc: Account) {
    refreshingID = acc.id;
    error = '';
    notice = '';
    try {
      const res = await api.refreshAccountValuation(acc.id);
      notice = `Updated ${acc.name} valuation to ${formatMoney(res.valuation.price_cents, acc.currency)} via RentCast.`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to refresh valuation';
    } finally {
      refreshingID = null;
    }
  }

  function openBalance(acc: Account) {
    balAccount = acc;
    balValue = (acc.current_balance_cents / 100).toFixed(2);
    balDate = todayISO();
  }

  async function handleUpdateBalance(e: Event) {
    e.preventDefault();
    if (!balAccount) return;
    try {
      await api.updateBalance(balAccount.id, dollarsToCents(balValue), balDate);
      balAccount = null;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update balance';
    }
  }

  async function handleDelete(acc: Account) {
    const ok = await ui.confirmDialog({
      title: 'Delete account',
      message: `Delete "${acc.name}" and all of its transactions? This cannot be undone.`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteAccount(acc.id);
      ui.toast.success(`Deleted "${acc.name}"`);
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete account';
    }
  }

  onMount(load);
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Accounts</h2>
      <p class="text-sm text-slate-400">Synced &amp; manual accounts with balance snapshots</p>
    </div>
    <button
      onclick={() => (showAdd = true)}
      class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
    >
      <Plus class="h-4 w-4" />
      Add Account
    </button>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  {#if loading && accounts.length === 0}
    <div class="h-32 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if accounts.length === 0}
    <div class="rounded-2xl border border-dashed border-slate-700 bg-slate-900/50 p-10 text-center">
      <p class="text-sm text-slate-300">No accounts yet.</p>
      <p class="mt-1 text-xs text-slate-500">Add a checking, credit card, brokerage, or home equity account.</p>
    </div>
  {:else}
    <div class="space-y-6">
      {#each grouped as [type, items]}
        <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
          <button
            type="button"
            onclick={() => toggleType(type)}
            class="flex w-full items-center justify-between gap-2 text-left {collapsedTypes[type] ? '' : 'mb-3'}"
            aria-expanded={!collapsedTypes[type]}
          >
            <h3 class="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-slate-400">
              <ChevronDown class="h-4 w-4 text-slate-500 transition-transform duration-150 {collapsedTypes[type] ? '-rotate-90' : ''}" />
              <span>{formatAccountType(type)}</span>
              <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium normal-case text-slate-400 tabular-nums">
                {items.length}
              </span>
            </h3>
            <span class="text-sm font-semibold text-slate-200 tabular-nums">
              {formatMoney(groupTotalCents(items))}
            </span>
          </button>
          {#if !collapsedTypes[type]}
          <div class="divide-y divide-slate-800/80">
            {#each items as acc}
              <div class="flex flex-wrap items-center justify-between gap-3 py-3">
                <div class="flex min-w-0 flex-1 basis-48 items-center gap-3">
                  <InstitutionIcon
                    iconUrl={acc.icon_url}
                    institutionName={acc.institution_name}
                    accountName={acc.name}
                    provider={acc.provider}
                    accountType={acc.type}
                    accountSubtype={acc.subtype}
                    brandColor={acc.brand_color}
                    size="md"
                  />
                  <div class="min-w-0 flex-1">
                  <button
                    onclick={() => onFilterAccount?.(acc.id, acc.custom_name || acc.name)}
                    class="block max-w-full truncate text-left font-medium text-white hover:text-emerald-300 hover:underline"
                    title={acc.name}
                  >
                    {acc.name}
                    {#if acc.mask}
                      <span class="ml-1 text-xs text-slate-500">••{acc.mask}</span>
                    {/if}
                  </button>
                  <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
                    {#if acc.provider === 'plaid'}
                      <span class="rounded-full border border-sky-500/30 bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300">
                        Plaid
                      </span>
                      {#if acc.institution_name}
                        <span class="text-slate-400">· {acc.institution_name}</span>
                      {/if}
                    {:else if acc.provider === 'simplefin'}
                      <span class="rounded-full border border-emerald-500/30 bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300">
                        SimpleFIN
                      </span>
                      {#if acc.institution_name}
                        <span class="text-slate-400">· {acc.institution_name}</span>
                      {/if}
                    {:else}
                      <span class="rounded-full border border-slate-700 bg-slate-800/80 px-1.5 py-0.5 text-[10px] font-medium text-slate-400">
                        Manual
                      </span>
                    {/if}
                    <span class="capitalize">· {acc.subtype}</span>
                    {#if (acc.ownership_pct ?? 100) < 100}
                      <span class="rounded-full border border-indigo-500/30 bg-indigo-500/15 px-1.5 py-0.5 text-[10px] font-medium text-indigo-300">
                        {acc.ownership_pct}% owned
                      </span>
                    {/if}
                    {#if acc.include_in_net_worth}<span>· Net worth</span>{/if}
                    {#if acc.include_in_budget}<span>· Budget</span>{/if}
                  </div>
                  {#if acc.property_address || acc.linked_liability_account_id || (acc.type === 'asset' && loanAccounts.length > 0) || linkedPropertyByLoanID.has(acc.id)}
                    <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-slate-400">
                      {#if acc.property_address}
                        <Home class="h-3 w-3 shrink-0 text-slate-500" />
                        <span class="truncate">{acc.property_address}</span>
                        {#if acc.valuation_low_cents != null && acc.valuation_high_cents != null}
                          <span class="text-slate-500">
                            · Est. {formatMoney(acc.valuation_low_cents, acc.currency)}–{formatMoney(acc.valuation_high_cents, acc.currency)}
                          </span>
                        {/if}
                        {#if acc.valuation_provider === 'rentcast'}
                          <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-sky-300">RentCast</span>
                        {/if}
                      {/if}
                      {#if acc.linked_liability_account_id && accountByID.has(acc.linked_liability_account_id)}
                        <span class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300 tabular-nums">
                          Net Equity: {formatMoney(
                            (acc.effective_balance_cents ?? acc.current_balance_cents) -
                              Math.abs(
                                accountByID.get(acc.linked_liability_account_id)!.effective_balance_cents ??
                                  accountByID.get(acc.linked_liability_account_id)!.current_balance_cents
                              ),
                            acc.currency
                          )}
                          {#if (acc.effective_balance_cents ?? acc.current_balance_cents) > 0}
                            ({Math.round(
                              (((acc.effective_balance_cents ?? acc.current_balance_cents) -
                                Math.abs(
                                  accountByID.get(acc.linked_liability_account_id)!.effective_balance_cents ??
                                    accountByID.get(acc.linked_liability_account_id)!.current_balance_cents
                                )) /
                                (acc.effective_balance_cents ?? acc.current_balance_cents)) *
                                100
                            )}%)
                          {/if}
                        </span>
                        <span class="text-[10px] text-slate-500">
                          · Linked: {accountByID.get(acc.linked_liability_account_id)!.name}
                        </span>
                        {#if (acc.ownership_pct ?? 100) !== (accountByID.get(acc.linked_liability_account_id)!.ownership_pct ?? 100)}
                          <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-300">
                            Ownership % differs ({acc.ownership_pct ?? 100}% vs {accountByID.get(acc.linked_liability_account_id)!.ownership_pct ?? 100}%)
                          </span>
                        {/if}
                      {:else if acc.type === 'asset' && loanAccounts.length > 0}
                        <button
                          type="button"
                          onclick={() => openEdit(acc)}
                          class="rounded-full border border-indigo-500/35 bg-indigo-500/10 px-2 py-0.5 text-[10px] font-medium text-indigo-300 hover:bg-indigo-500/20"
                        >
                          Link mortgage
                        </button>
                      {/if}
                      {#if (acc.type === 'loan' || acc.type === 'liability') && linkedPropertyByLoanID.has(acc.id)}
                        <span class="rounded bg-indigo-500/15 px-1.5 py-0.5 text-[10px] font-medium text-indigo-300">
                          Linked property: {linkedPropertyByLoanID.get(acc.id)!.name}
                        </span>
                      {/if}
                      {#if (acc.type === 'loan' || acc.type === 'liability')}
                        {#if mortgageProfiles[acc.id]}
                          <span class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300 tabular-nums">
                            {mortgageProfiles[acc.id].interest_rate_pct.toFixed(2)}% APR
                            {#if mortgageProfiles[acc.id].monthly_pi_cents > 0}
                              · {formatMoney(mortgageProfiles[acc.id].monthly_pi_cents)}/mo P&amp;I
                            {/if}
                            {#if mortgageProfiles[acc.id].maturity_date}
                              · Payoff {mortgageProfiles[acc.id].maturity_date?.slice(0, 4)}
                            {/if}
                          </span>
                        {:else}
                          <button
                            type="button"
                            onclick={() => openEdit(acc)}
                            class="rounded-full border border-slate-700 bg-slate-900 px-2 py-0.5 text-[10px] font-medium text-slate-300 hover:border-emerald-500/40 hover:text-emerald-300"
                          >
                            Add APR &amp; terms
                          </button>
                        {/if}
                      {/if}
                    </div>
                  {/if}
                  </div>
                </div>

                <div class="flex w-full flex-wrap items-center justify-between gap-2 sm:w-auto sm:shrink-0 sm:justify-end sm:gap-2.5">
                  <div class="text-left sm:text-right">
                    <div class="text-base font-semibold text-white tabular-nums">
                      {formatMoney(acc.effective_balance_cents ?? acc.current_balance_cents, acc.currency)}
                    </div>
                    {#if (acc.ownership_pct ?? 100) < 100}
                      <div class="text-[11px] text-slate-500 tabular-nums">
                        of {formatMoney(acc.current_balance_cents, acc.currency)}
                      </div>
                    {/if}
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                  {#if acc.property_address && rentcastConfigured}
                    <button
                      onclick={() => handleRefreshValuation(acc)}
                      disabled={refreshingID === acc.id}
                      class="inline-flex items-center gap-1 rounded-lg border border-sky-500/40 bg-sky-500/10 px-2.5 py-1.5 text-xs text-sky-200 hover:bg-sky-500/20 disabled:opacity-60"
                      title="Refresh property valuation via RentCast"
                    >
                      <RefreshCw class="h-3.5 w-3.5 {refreshingID === acc.id ? 'animate-spin' : ''}" />
                      Value
                    </button>
                  {/if}
                  <button
                    onclick={() => openBalance(acc)}
                    class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
                    title="Update balance snapshot"
                  >
                    <RefreshCw class="h-3.5 w-3.5" />
                    Balance
                  </button>
                  <button
                    onclick={() => openEdit(acc)}
                    class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
                    title="Edit account / ownership"
                  >
                    <Pencil class="h-4 w-4" />
                  </button>
                  <button
                    onclick={() => handleDelete(acc)}
                    class="rounded-lg p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                    title="Delete account"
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
      {/each}
    </div>
  {/if}
</div>

{#if showAdd}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Add Manual Account</h3>
        <button onclick={() => (showAdd = false)} class="text-slate-400 hover:text-white">
          <X class="h-5 w-5" />
        </button>
      </div>
      <form onsubmit={handleCreate} class="space-y-4">
        <div>
          <label for="acc-name" class="mb-1 block text-xs text-slate-300">Account Name</label>
          <input
            id="acc-name"
            required
            bind:value={addName}
            placeholder="Ally Checking"
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="acc-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select
              id="acc-type"
              bind:value={addType}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              <option value="depository">Cash / Banking</option>
              <option value="credit">Credit Card</option>
              <option value="investment">Investment / Brokerage</option>
              <option value="loan">Loan / Mortgage</option>
              <option value="asset">Real Estate / Other Asset</option>
              <option value="liability">Other Liability</option>
            </select>
          </div>
          <div class="min-w-0">
            <label for="acc-subtype" class="mb-1 block text-xs text-slate-300">Subtype</label>
            <input
              id="acc-subtype"
              bind:value={addSubtype}
              placeholder="checking, real_estate, 401k..."
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="acc-inst-name" class="mb-1 block text-xs text-slate-300">Institution (optional)</label>
            <input
              id="acc-inst-name"
              bind:value={addInstName}
              placeholder="Ally Bank"
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
          <div class="min-w-0">
            <label for="acc-inst-dom" class="mb-1 block text-xs text-slate-300">Icon Domain (optional)</label>
            <input
              id="acc-inst-dom"
              bind:value={addInstDomain}
              placeholder="ally.com"
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <label for="acc-bal" class="mb-1 block text-xs text-slate-300">
              {addOwnershipNum < 100 ? 'Full (100%) Value ($)' : 'Current Balance ($)'}
            </label>
            <input
              id="acc-bal"
              required
              bind:value={addBalance}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
            />
          </div>
          <div class="min-w-0">
            <label for="acc-own" class="mb-1 block text-xs text-slate-300">Ownership (%)</label>
            <input
              id="acc-own"
              type="number"
              min="0.01"
              max="100"
              step="0.01"
              required
              bind:value={addOwnership}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
            />
          </div>
        </div>
        {#if addOwnershipNum < 100}
          <p class="-mt-2 text-xs text-indigo-300">
            Your {addOwnershipNum}% share: {formatMoney(Math.round(dollarsToCents(addBalance) * (addOwnershipNum / 100)))}
          </p>
        {/if}
        {#if addType === 'asset'}
          <div class="space-y-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
            <div>
              <label for="acc-addr" class="mb-1 block text-xs text-slate-300">Property Address (optional)</label>
              <input
                id="acc-addr"
                bind:value={addAddress}
                placeholder="123 Main St, Austin, TX 78701"
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
              />
            </div>
            <div>
              <label for="acc-valsrc" class="mb-1 block text-xs text-slate-300">Valuation Source</label>
              <select
                id="acc-valsrc"
                bind:value={addValProvider}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
              >
                <option value="manual">Manual (paste Zestimate / appraisal)</option>
                <option value="rentcast">RentCast AVM {rentcastConfigured ? '(auto-fetch monthly)' : '(requires RENTCAST_API_KEY)'}</option>
              </select>
              {#if addValProvider === 'rentcast' && !rentcastConfigured}
                <p class="mt-1 text-[11px] text-amber-300">
                  Set <code class="rounded bg-slate-800 px-1">RENTCAST_API_KEY_FILE</code> on the server to enable automatic valuations.
                </p>
              {/if}
            </div>
            {#if loanAccounts.length > 0}
              <div>
                <label for="acc-loan" class="mb-1 block text-xs text-slate-300">Linked Mortgage / Loan (optional)</label>
                <select
                  id="acc-loan"
                  bind:value={addLinkedLoanID}
                  class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
                >
                  <option value="">None</option>
                  {#each loanAccounts as ln}
                    <option value={ln.id}>{ln.name}</option>
                  {/each}
                </select>
              </div>
            {/if}
          </div>
        {:else}
          <div>
            <label for="acc-mask" class="mb-1 block text-xs text-slate-300">Last 4 (optional)</label>
            <input
              id="acc-mask"
              maxlength="4"
              bind:value={addMask}
              placeholder="1234"
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        {/if}
        {#if editType === 'loan' || editType === 'liability'}
          <div class="space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Mortgage / Loan Terms</div>
            <div class="grid grid-cols-2 gap-2.5">
              <div>
                <label for="edit-loan-rate" class="mb-1 block text-[11px] text-slate-400">Interest Rate (APR %)</label>
                <input id="edit-loan-rate" type="number" step="0.05" min="0" max="30" placeholder="e.g. 6.25" bind:value={editLoanRate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-pi" class="mb-1 block text-[11px] text-slate-400">Monthly P&amp;I ($)</label>
                <input id="edit-loan-pi" type="number" min="0" placeholder="Auto" bind:value={editLoanPI} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-escrow" class="mb-1 block text-[11px] text-slate-400">Monthly Escrow ($)</label>
                <input id="edit-loan-escrow" type="number" min="0" placeholder="Tax & Ins" bind:value={editLoanEscrow} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-pmi" class="mb-1 block text-[11px] text-slate-400">Monthly PMI ($)</label>
                <input id="edit-loan-pmi" type="number" min="0" placeholder="0" bind:value={editLoanPMI} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div class="min-w-0">
                <label for="edit-loan-orig" class="mb-1 block text-[11px] text-slate-400">Origination Date</label>
                <input id="edit-loan-orig" type="date" bind:value={editLoanOrigDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
              </div>
              <div class="min-w-0">
                <label for="edit-loan-mat" class="mb-1 block text-[11px] text-slate-400">Maturity / Payoff Date</label>
                <input id="edit-loan-mat" type="date" bind:value={editLoanMatDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
              </div>
              <div>
                <label for="edit-loan-rem" class="mb-1 block text-[11px] text-slate-400">Remaining Months</label>
                <input id="edit-loan-rem" type="number" min="0" max="600" placeholder="Auto" bind:value={editLoanRemMonths} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-extra" class="mb-1 block text-[11px] text-slate-400">Extra Principal / Mo ($)</label>
                <input id="edit-loan-extra" type="number" min="0" placeholder="0" bind:value={editLoanExtra} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
            </div>
            <p class="text-[10px] text-slate-500">Shared automatically with the Mortgage Evaluator &amp; Retirement Planner.</p>
          </div>
        {/if}
        <div class="flex flex-wrap gap-x-5 gap-y-2 text-xs text-slate-300">
          <label class="flex items-center gap-2">
            <input type="checkbox" bind:checked={addIncNW} /> Include in Net Worth
          </label>
          <label class="flex items-center gap-2">
            <input type="checkbox" bind:checked={addIncBudget} /> Include in Budget
          </label>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onclick={() => (showAdd = false)}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
          >
            Create Account
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if balAccount}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-sm rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Update Balance</h3>
        <button onclick={() => (balAccount = null)} class="text-slate-400 hover:text-white">
          <X class="h-5 w-5" />
        </button>
      </div>
      <p class="mb-3 text-xs text-slate-400">{balAccount.name}</p>
      <form onsubmit={handleUpdateBalance} class="space-y-4">
        <div>
          <label for="bal-val" class="mb-1 block text-xs text-slate-300">
            {(balAccount.ownership_pct ?? 100) < 100
              ? 'Full (100%) Balance / Value ($)'
              : 'Balance ($)'}
          </label>
          <input
            id="bal-val"
            required
            bind:value={balValue}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
          />
          {#if (balAccount.ownership_pct ?? 100) < 100}
            <p class="mt-1 text-[11px] text-indigo-300">
              Your {balAccount.ownership_pct}% share: {formatMoney(Math.round(dollarsToCents(balValue) * ((balAccount.ownership_pct ?? 100) / 100)), balAccount.currency)}
            </p>
          {/if}
        </div>
        <div>
          <label for="bal-date" class="mb-1 block text-xs text-slate-300">Snapshot Date</label>
          <input
            id="bal-date"
            type="date"
            required
            bind:value={balDate}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onclick={() => (balAccount = null)}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950"
          >
            Save Snapshot
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if editAcc}
  <div class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4">
    <div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
      <div class="mb-4 flex items-center justify-between">
        <h3 class="text-lg font-semibold text-white">Edit Account</h3>
        <button onclick={() => (editAcc = null)} class="text-slate-400 hover:text-white" aria-label="Close edit modal">
          <X class="h-5 w-5" />
        </button>
      </div>
      <form onsubmit={handleSaveEdit} class="space-y-4">
        <div>
          <label for="edit-name" class="mb-1 block text-xs text-slate-300">Account Name</label>
          <input
            id="edit-name"
            required
            bind:value={editName}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="edit-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select
              id="edit-type"
              bind:value={editType}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              <option value="depository">Cash / Banking</option>
              <option value="credit">Credit Card</option>
              <option value="investment">Investment / Brokerage</option>
              <option value="loan">Loan / Mortgage</option>
              <option value="asset">Real Estate / Other Asset</option>
              <option value="liability">Other Liability</option>
            </select>
          </div>
          <div class="min-w-0">
            <label for="edit-sub" class="mb-1 block text-xs text-slate-300">Subtype</label>
            <input
              id="edit-sub"
              bind:value={editSubtype}
              placeholder="credit_card, checking, mortgage..."
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="edit-inst-name" class="mb-1 block text-xs text-slate-300">Institution (optional)</label>
            <input
              id="edit-inst-name"
              bind:value={editInstName}
              placeholder="Ally Bank"
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
          <div class="min-w-0">
            <label for="edit-inst-dom" class="mb-1 block text-xs text-slate-300">Icon Domain (optional)</label>
            <input
              id="edit-inst-dom"
              bind:value={editInstDomain}
              placeholder="ally.com"
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        </div>
        <div>
          <label for="edit-own" class="mb-1 block text-xs text-slate-300">Ownership (%)</label>
          <input
            id="edit-own"
            type="number"
            min="0.01"
            max="100"
            step="0.01"
            required
            bind:value={editOwnership}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums"
          />
          <p class="mt-1 text-[11px] text-slate-500">
            Full balance is stored as 100%; Net Worth and Dashboard count your ownership share (e.g. 50% for a jointly owned home or mortgage).
          </p>
        </div>
        {#if editType === 'asset' || editAcc.property_address}
          <div>
            <label for="edit-addr" class="mb-1 block text-xs text-slate-300">Property Address (optional)</label>
            <input
              id="edit-addr"
              bind:value={editAddress}
              placeholder="123 Main St, Austin, TX 78701"
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
          {#if editAddress.trim() !== ''}
            <div>
              <label for="edit-valsrc" class="mb-1 block text-xs text-slate-300">Valuation Source</label>
              <select
                id="edit-valsrc"
                bind:value={editValProvider}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
              >
                <option value="manual">Manual</option>
                <option value="rentcast">RentCast AVM {rentcastConfigured ? '(auto-refresh monthly)' : '(requires RENTCAST_API_KEY)'}</option>
              </select>
            </div>
          {/if}
          {#if loanAccounts.length > 0 && editType === 'asset'}
            <div>
              <label for="edit-loan" class="mb-1 block text-xs text-slate-300">Linked Mortgage / Loan (optional)</label>
              <select
                id="edit-loan"
                bind:value={editLinkedLoanID}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
              >
                <option value="">None</option>
                {#each loanAccounts as ln}
                  <option value={ln.id}>{ln.name} ({ln.ownership_pct ?? 100}% owned)</option>
                {/each}
              </select>
              {#if editLinkedLoanID && accountByID.has(editLinkedLoanID) && Number(editOwnership) !== (accountByID.get(editLinkedLoanID)!.ownership_pct ?? 100)}
                <p class="mt-1 text-[11px] text-amber-300">
                  Ownership mismatch: property is {editOwnership}% while {accountByID.get(editLinkedLoanID)!.name} is {accountByID.get(editLinkedLoanID)!.ownership_pct ?? 100}%.
                </p>
              {/if}
            </div>
          {/if}
        {/if}
        {#if assetAccounts.length > 0 && (editType === 'loan' || editType === 'liability')}
          <div>
            <label for="edit-prop" class="mb-1 block text-xs text-slate-300">Linked Property / Asset (optional)</label>
            <select
              id="edit-prop"
              bind:value={editLinkedAssetID}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              <option value="">None</option>
              {#each assetAccounts as prop}
                <option value={prop.id}>{prop.name} ({prop.ownership_pct ?? 100}% owned)</option>
              {/each}
            </select>
            {#if editLinkedAssetID && accountByID.has(editLinkedAssetID) && Number(editOwnership) !== (accountByID.get(editLinkedAssetID)!.ownership_pct ?? 100)}
              <p class="mt-1 text-[11px] text-amber-300">
                Ownership mismatch: mortgage is {editOwnership}% while {accountByID.get(editLinkedAssetID)!.name} is {accountByID.get(editLinkedAssetID)!.ownership_pct ?? 100}%.
              </p>
            {/if}
          </div>
        {/if}
        {#if editType === 'loan' || editType === 'liability'}
          <div id="edit-loan-terms-section" class="space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Mortgage / Loan Terms</div>
            <div class="grid grid-cols-2 gap-2.5">
              <div>
                <label for="edit-loan-rate" class="mb-1 block text-[11px] text-slate-400">Interest Rate (APR %)</label>
                <input id="edit-loan-rate" type="number" step="0.05" min="0" max="30" placeholder="e.g. 6.25" bind:value={editLoanRate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-pi" class="mb-1 block text-[11px] text-slate-400">Monthly P&amp;I ($)</label>
                <input id="edit-loan-pi" type="number" min="0" placeholder="Auto" bind:value={editLoanPI} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-escrow" class="mb-1 block text-[11px] text-slate-400">Monthly Escrow ($)</label>
                <input id="edit-loan-escrow" type="number" min="0" placeholder="Tax & Ins" bind:value={editLoanEscrow} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-pmi" class="mb-1 block text-[11px] text-slate-400">Monthly PMI ($)</label>
                <input id="edit-loan-pmi" type="number" min="0" placeholder="0" bind:value={editLoanPMI} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div class="min-w-0">
                <label for="edit-loan-orig" class="mb-1 block text-[11px] text-slate-400">Origination Date</label>
                <input id="edit-loan-orig" type="date" bind:value={editLoanOrigDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
              </div>
              <div class="min-w-0">
                <label for="edit-loan-mat" class="mb-1 block text-[11px] text-slate-400">Maturity / Payoff Date</label>
                <input id="edit-loan-mat" type="date" bind:value={editLoanMatDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
              </div>
              <div>
                <label for="edit-loan-rem" class="mb-1 block text-[11px] text-slate-400">Remaining Months</label>
                <input id="edit-loan-rem" type="number" min="0" max="600" placeholder="Auto" bind:value={editLoanRemMonths} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="edit-loan-extra" class="mb-1 block text-[11px] text-slate-400">Extra Principal / Mo ($)</label>
                <input id="edit-loan-extra" type="number" min="0" placeholder="0" bind:value={editLoanExtra} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
            </div>
            <p class="text-[10px] text-slate-500">Shared automatically with the Mortgage Evaluator &amp; Retirement Planner.</p>
          </div>
        {/if}
        <div class="flex flex-wrap gap-x-5 gap-y-2 text-xs text-slate-300">
          <label class="flex items-center gap-2">
            <input type="checkbox" bind:checked={editIncNW} /> Include in Net Worth
          </label>
          <label class="flex items-center gap-2">
            <input type="checkbox" bind:checked={editIncBudget} /> Include in Budget
          </label>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onclick={() => (editAcc = null)}
            disabled={editBusy}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={editBusy}
            class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
          >
            {editBusy ? 'Saving...' : 'Save Changes'}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}
