<script lang="ts">
  import { fade, fly } from 'svelte/transition';
  import {
    BarChart3,
    CalendarClock,
    CreditCard,
    Eye,
    EyeOff,
    Gem,
    LayoutDashboard,
    LineChart,
    Link2,
    Moon,
    PieChart,
    Plus,
    Receipt,
    Search,
    Settings,
    Sparkles,
    Sun,
    Target,
    TrendingUp
  } from '@lucide/svelte';
  import { api } from '../lib/api';
  import InstitutionIcon from './InstitutionIcon.svelte';
  import type { Account } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    onNavigate
  }: {
    onNavigate: (tab: string, query?: Record<string, string>) => void;
  } = $props();

  type PaletteItem = {
    id: string;
    group: string;
    label: string;
    hint?: string;
    icon: typeof LayoutDashboard;
    account?: Account;
    run: () => void;
  };

  let query = $state('');
  let activeIndex = $state(0);
  let inputEl = $state<HTMLInputElement | null>(null);
  let accounts = $state<Account[]>([]);
  let loadedAccounts = $state(false);

  $effect(() => {
    if (ui.commandPaletteOpen) {
      query = '';
      activeIndex = 0;
      setTimeout(() => inputEl?.focus(), 20);
      if (!loadedAccounts) {
        api
          .listAccounts()
          .then((res) => {
            accounts = res.accounts;
            loadedAccounts = true;
          })
          .catch(() => {});
      }
    }
  });

  function close() {
    ui.commandPaletteOpen = false;
  }

  let items = $derived.by((): PaletteItem[] => {
    const actions: PaletteItem[] = [
      {
        id: 'act-add-txn',
        group: 'Quick Actions',
        label: 'Add Transaction',
        hint: 'Expense, income, or transfer',
        icon: Plus,
        run: () => {
          close();
          ui.quickAddOpen = true;
        }
      },
      {
        id: 'act-privacy',
        group: 'Quick Actions',
        label: ui.privacyMask ? 'Show Balances' : 'Hide Balances (Privacy Mask)',
        hint: 'Shift+P',
        icon: ui.privacyMask ? Eye : EyeOff,
        run: () => {
          const masked = ui.togglePrivacyMask();
          ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
          close();
        }
      },
      {
        id: 'act-theme',
        group: 'Quick Actions',
        label: `Cycle Theme (current: ${ui.themeMode})`,
        hint: 'Dark / Light / System',
        icon: ui.resolvedTheme === 'dark' ? Sun : Moon,
        run: () => {
          ui.cycleTheme();
          ui.toast.info(`Theme: ${ui.themeMode}`);
          close();
        }
      },
      {
        id: 'act-uncat',
        group: 'Quick Actions',
        label: 'Review Uncategorized Transactions',
        hint: ui.badges.uncategorized > 0 ? `${ui.badges.uncategorized} pending` : 'Ledger filter',
        icon: Sparkles,
        run: () => {
          close();
          onNavigate('transactions', { category: 'uncategorized' });
        }
      }
    ];

    const pages: PaletteItem[] = [
      { id: 'nav-dashboard', group: 'Pages', label: 'Dashboard', hint: '/', icon: LayoutDashboard, run: () => { close(); onNavigate('dashboard'); } },
      { id: 'nav-budgets', group: 'Pages', label: 'Budgets', hint: '/budgets', icon: PieChart, run: () => { close(); onNavigate('budgets'); } },
      { id: 'nav-transactions', group: 'Pages', label: 'Transactions', hint: '/transactions', icon: Receipt, run: () => { close(); onNavigate('transactions'); } },
      { id: 'nav-networth', group: 'Pages', label: 'Net Worth', hint: '/net-worth', icon: LineChart, run: () => { close(); onNavigate('networth'); } },
      { id: 'nav-reports', group: 'Pages', label: 'Reports', hint: '/reports', icon: BarChart3, run: () => { close(); onNavigate('reports'); } },
      { id: 'nav-investments', group: 'Pages', label: 'Investments', hint: '/investments', icon: TrendingUp, run: () => { close(); onNavigate('investments'); } },
      { id: 'nav-accounts', group: 'Pages', label: 'Accounts', hint: '/accounts', icon: CreditCard, run: () => { close(); onNavigate('accounts'); } },
      { id: 'nav-assets', group: 'Pages', label: 'Assets', hint: '/assets', icon: Gem, run: () => { close(); onNavigate('assets'); } },
      { id: 'nav-goals', group: 'Pages', label: 'Goals & Planning', hint: '/goals', icon: Target, run: () => { close(); onNavigate('goals'); } },
      { id: 'nav-retirement', group: 'Pages', label: 'Retirement & Tax Planner', hint: 'Goals → Projections & Tax', icon: TrendingUp, run: () => { close(); onNavigate('goals', { tab: 'retirement' }); } },
      { id: 'nav-recurring', group: 'Pages', label: 'Recurring', hint: '/recurring', icon: CalendarClock, run: () => { close(); onNavigate('recurring'); } },
      { id: 'nav-connections', group: 'Pages', label: 'Connections', hint: '/connections', icon: Link2, run: () => { close(); onNavigate('connections'); } },
      { id: 'nav-rules', group: 'Pages', label: 'Rules & Tags', hint: '/rules', icon: Sparkles, run: () => { close(); onNavigate('rules'); } },
      { id: 'nav-settings', group: 'Pages', label: 'Settings', hint: '/settings', icon: Settings, run: () => { close(); onNavigate('settings'); } }
    ];

    const accItems: PaletteItem[] = accounts.map((acc) => ({
      id: `acc-${acc.id}`,
      group: 'Accounts',
      label: acc.name,
      hint: acc.subtype,
      icon: CreditCard,
      account: acc,
      run: () => {
        close();
        onNavigate('transactions', { account: acc.id });
      }
    }));

    const all = [...actions, ...pages, ...accItems];
    const q = query.trim().toLowerCase();
    if (!q) return all;
    return all.filter(
      (i) =>
        i.label.toLowerCase().includes(q) ||
        i.group.toLowerCase().includes(q) ||
        (i.hint?.toLowerCase().includes(q) ?? false)
    );
  });

  $effect(() => {
    if (activeIndex >= items.length) activeIndex = Math.max(0, items.length - 1);
  });

  function onInputKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      close();
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      activeIndex = Math.min(items.length - 1, activeIndex + 1);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      activeIndex = Math.max(0, activeIndex - 1);
    } else if (e.key === 'Enter' && items[activeIndex]) {
      e.preventDefault();
      items[activeIndex].run();
    }
  }
</script>

{#if ui.commandPaletteOpen}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    transition:fade={{ duration: 70 }}
    class="modal-scrim fixed inset-0 z-[75] flex items-start justify-center bg-slate-950/80 p-3 pt-[12vh] sm:p-4 sm:pt-[14vh]"
    onclick={(e) => {
      if (e.target === e.currentTarget) close();
    }}
  >
    <div
      transition:fly={{ y: -8, duration: 85 }}
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
      class="w-full max-w-lg overflow-hidden rounded-2xl border border-slate-700 bg-slate-900 shadow-2xl"
    >
      <div class="flex items-center gap-2.5 border-b border-slate-800 px-4 py-3">
        <Search class="h-4 w-4 shrink-0 text-slate-400" />
        <input
          bind:this={inputEl}
          bind:value={query}
          onkeydown={onInputKeydown}
          aria-label="Command palette search"
          placeholder="Jump to page, account, or action..."
          class="w-full bg-transparent text-sm text-white placeholder-slate-500 outline-none"
        />
        <kbd class="hidden rounded border border-slate-700 px-1.5 py-0.5 text-[10px] text-slate-400 sm:inline">ESC</kbd>
      </div>

      <div class="max-h-[55vh] overflow-y-auto p-2">
        {#if items.length === 0}
          <div class="py-8 text-center text-xs text-slate-500">No matches for "{query}"</div>
        {:else}
          {#each items as item, idx (item.id)}
            <button
              type="button"
              onmouseenter={() => (activeIndex = idx)}
              onclick={() => item.run()}
              class="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left text-sm transition {activeIndex === idx
                ? 'bg-emerald-500/15 text-emerald-200'
                : 'text-slate-300 hover:bg-slate-800/70'}"
            >
              {#if item.account}
                <InstitutionIcon
                  iconUrl={item.account.icon_url}
                  institutionName={item.account.institution_name}
                  accountName={item.account.name}
                  provider={item.account.provider}
                  accountType={item.account.type}
                  accountSubtype={item.account.subtype}
                  brandColor={item.account.brand_color}
                  size="xs"
                />
              {:else}
                <item.icon class="h-4 w-4 shrink-0 {activeIndex === idx ? 'text-emerald-400' : 'text-slate-400'}" />
              {/if}
              <div class="min-w-0 flex-1">
                <div class="truncate font-medium">{item.label}</div>
              </div>
              <span class="shrink-0 text-[11px] text-slate-500">{item.hint ?? item.group}</span>
            </button>
          {/each}
        {/if}
      </div>
    </div>
  </div>
{/if}
