<script lang="ts">
  import {
    ChevronsUpDown,
    Eye,
    EyeOff,
    Lock,
    LogOut,
    Monitor,
    Moon,
    PanelLeftClose,
    PanelLeftOpen,
    Plus,
    Search,
    Settings as SettingsIcon,
    Sun
  } from '@lucide/svelte';
  import BrandLogo from './BrandLogo.svelte';
  import { navGroups } from '../lib/nav';
  import type { User } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    activeTab,
    user,
    userInitial,
    lockEnabled,
    profileMenuOpen,
    onToggleProfileMenu,
    onCloseProfileMenu,
    onNavigate,
    onPreload,
    onLock,
    onLogout
  }: {
    activeTab: string;
    user: User;
    userInitial: string;
    lockEnabled: boolean;
    profileMenuOpen: boolean;
    onToggleProfileMenu: () => void;
    onCloseProfileMenu: () => void;
    onNavigate: (tab: string) => void;
    onPreload: (tab: string) => void;
    onLock: () => void;
    onLogout: () => void;
  } = $props();

  const collapsed = $derived(ui.sidebarCollapsed);
</script>

<aside
  class="sticky top-0 z-30 hidden h-dvh shrink-0 flex-col border-r border-slate-800 bg-slate-900/70 transition-[width] duration-200 md:flex {collapsed
    ? 'w-[68px] px-2 py-3.5'
    : 'w-56 p-3.5 xl:w-60'}"
>
  {#if collapsed}
    <div class="mb-3 flex flex-col items-center gap-2">
      <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400" title="CashCache">
        <BrandLogo class="h-5 w-5" />
      </div>
      <button
        type="button"
        onclick={() => ui.toggleSidebarCollapsed()}
        class="flex h-8 w-9 items-center justify-center rounded-lg text-slate-400 transition hover:bg-slate-800/70 hover:text-slate-100"
        title="Expand sidebar (⌘B)"
        aria-label="Expand sidebar"
      >
        <PanelLeftOpen class="h-4 w-4" />
      </button>
    </div>
  {:else}
    <div class="mb-4 flex items-center justify-between gap-2 px-2">
      <div class="flex min-w-0 items-center gap-2.5">
        <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
          <BrandLogo class="h-5 w-5" />
        </div>
        <div class="min-w-0">
          <div class="truncate text-sm font-semibold text-white">CashCache</div>
          <div class="truncate text-[11px] text-slate-500">Personal Finance</div>
        </div>
      </div>
      <button
        type="button"
        onclick={() => ui.toggleSidebarCollapsed()}
        class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-slate-500 transition hover:bg-slate-800/70 hover:text-slate-200"
        title="Collapse sidebar (⌘B)"
        aria-label="Collapse sidebar"
      >
        <PanelLeftClose class="h-4 w-4" />
      </button>
    </div>
  {/if}

  <!-- Sidebar Quick Actions -->
  {#if collapsed}
    <div class="mb-3 flex flex-col items-center gap-1.5">
      <button
        type="button"
        onclick={() => (ui.commandPaletteOpen = true)}
        class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-800 bg-slate-950/70 text-slate-400 transition hover:border-slate-700 hover:text-slate-200"
        title="Command Palette (⌘K)"
        aria-label="Command Palette"
      >
        <Search class="h-4 w-4" />
      </button>
      <button
        type="button"
        onclick={() => (ui.quickAddOpen = true)}
        class="flex h-9 w-9 items-center justify-center rounded-lg bg-emerald-500 text-slate-950 transition hover:bg-emerald-400"
        title="Quick Add Transaction"
        aria-label="Quick Add Transaction"
      >
        <Plus class="h-4 w-4" />
      </button>
    </div>
  {:else}
    <div class="mb-4 flex gap-1.5 px-1">
      <button
        type="button"
        onclick={() => (ui.commandPaletteOpen = true)}
        class="flex flex-1 items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/70 px-2.5 py-1.5 text-xs text-slate-400 transition hover:border-slate-700 hover:text-slate-200"
        title="Command Palette (⌘K)"
      >
        <Search class="h-3.5 w-3.5 shrink-0" />
        <span class="truncate">Search</span>
        <kbd class="ml-auto hidden rounded border border-slate-700 px-1 text-[10px] text-slate-500 lg:inline">⌘K</kbd>
      </button>
      <button
        type="button"
        onclick={() => (ui.quickAddOpen = true)}
        class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-500 text-slate-950 transition hover:bg-emerald-400"
        title="Quick Add Transaction"
        aria-label="Quick Add Transaction"
      >
        <Plus class="h-4 w-4" />
      </button>
    </div>
  {/if}

  <nav
    aria-label="Primary navigation"
    class="min-h-0 flex-1 overflow-y-auto {collapsed ? 'space-y-1 px-0.5' : 'space-y-4 px-1'}"
  >
    {#each navGroups as group, idx}
      <div>
        {#if collapsed}
          {#if idx > 0}
            <div class="mx-2 my-1.5 border-t border-slate-800/80"></div>
          {/if}
        {:else}
          <div class="mb-1 px-2 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
            {group.label}
          </div>
        {/if}
        <div class="space-y-0.5">
          {#each group.items as item}
            <button
              type="button"
              onclick={() => onNavigate(item.id)}
              onmouseenter={() => onPreload(item.id)}
              onfocus={() => onPreload(item.id)}
              title={collapsed
                ? item.id === 'transactions' && ui.badges.uncategorized > 0
                  ? `${item.label} (${ui.badges.uncategorized} to review)`
                  : item.label
                : undefined}
              aria-label={collapsed ? item.label : undefined}
              class="relative flex w-full items-center rounded-lg text-sm font-medium transition {collapsed
                ? 'justify-center px-0 py-2'
                : 'gap-2.5 px-2.5 py-1.5'} {activeTab === item.id
                ? 'bg-emerald-500/15 text-emerald-300'
                : 'text-slate-400 hover:bg-slate-800/70 hover:text-slate-100'}"
            >
              <item.icon class="h-4 w-4 shrink-0" />
              {#if collapsed}
                {#if item.id === 'transactions' && ui.badges.uncategorized > 0}
                  <span class="absolute top-0.5 right-1 flex h-4 min-w-[16px] items-center justify-center rounded-full bg-amber-500/90 px-1 text-[9px] font-bold text-slate-950 tabular-nums">
                    {ui.badges.uncategorized > 99 ? '99+' : ui.badges.uncategorized}
                  </span>
                {:else if item.id === 'connections' && ui.badges.unhealthyConnections > 0}
                  <span class="absolute top-1.5 right-2 h-2 w-2 rounded-full bg-amber-400" title="Connection needs attention"></span>
                {/if}
              {:else}
                <span class="truncate">{item.label}</span>
                {#if item.id === 'transactions' && ui.badges.uncategorized > 0}
                  <span class="ml-auto rounded-full bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-amber-300 tabular-nums">
                    {ui.badges.uncategorized > 99 ? '99+' : ui.badges.uncategorized}
                  </span>
                {:else if item.id === 'connections' && ui.badges.unhealthyConnections > 0}
                  <span class="ml-auto h-2 w-2 rounded-full bg-amber-400" title="Connection needs attention"></span>
                {/if}
              {/if}
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </nav>

  <div class="relative mt-4 shrink-0 border-t border-slate-800 pt-3">
    {#if profileMenuOpen}
      <button
        type="button"
        aria-label="Close profile menu"
        class="fixed inset-0 z-40 cursor-default"
        onclick={onCloseProfileMenu}
      ></button>
      <div
        role="menu"
        aria-label="Profile menu"
        class="absolute bottom-full left-0 z-50 mb-2 w-56 rounded-2xl border border-slate-800 bg-slate-900 p-1.5 shadow-2xl"
      >
        <div class="flex items-center justify-between gap-2 px-2.5 py-2">
          <div class="min-w-0">
            <div class="truncate text-xs font-semibold text-white">{user.username}</div>
            <div class="truncate text-[10px] capitalize text-slate-400">{user.role}</div>
          </div>
        </div>
        <div class="my-1 border-t border-slate-800"></div>
        <button
          type="button"
          role="menuitem"
          onclick={() => onNavigate('settings')}
          class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
        >
          <SettingsIcon class="h-3.5 w-3.5 text-slate-400" />
          Settings
        </button>
        <button
          type="button"
          role="menuitem"
          onclick={() => {
            const masked = ui.togglePrivacyMask();
            ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
            onCloseProfileMenu();
          }}
          class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
        >
          <span class="flex items-center gap-2">
            {#if ui.privacyMask}
              <EyeOff class="h-3.5 w-3.5 text-amber-300" />
              Show Balances
            {:else}
              <Eye class="h-3.5 w-3.5 text-slate-400" />
              Hide Balances
            {/if}
          </span>
          <kbd class="rounded border border-slate-700 px-1 text-[10px] text-slate-500">⇧P</kbd>
        </button>
        <button
          type="button"
          role="menuitem"
          onclick={() => {
            ui.cycleTheme();
            ui.toast.info(`Theme: ${ui.themeMode}`);
          }}
          class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
        >
          <span class="flex items-center gap-2">
            {#if ui.themeMode === 'system'}
              <Monitor class="h-3.5 w-3.5 text-slate-400" />
            {:else if ui.resolvedTheme === 'light'}
              <Sun class="h-3.5 w-3.5 text-slate-400" />
            {:else}
              <Moon class="h-3.5 w-3.5 text-slate-400" />
            {/if}
            Theme
          </span>
          <span class="text-[11px] capitalize text-slate-400">{ui.themeMode}</span>
        </button>
        <div class="my-1 border-t border-slate-800"></div>
        {#if lockEnabled}
          <button
            type="button"
            role="menuitem"
            onclick={onLock}
            class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/10"
          >
            <Lock class="h-3.5 w-3.5" />
            Lock Now
          </button>
        {/if}
        <button
          type="button"
          role="menuitem"
          onclick={onLogout}
          class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-rose-300 transition hover:bg-rose-500/10"
        >
          <LogOut class="h-3.5 w-3.5" />
          Sign Out
        </button>
      </div>
    {/if}

    <button
      type="button"
      aria-haspopup="menu"
      aria-expanded={profileMenuOpen}
      onclick={onToggleProfileMenu}
      title={collapsed ? `${user.username} (${user.role})` : undefined}
      aria-label={collapsed ? 'Account menu' : undefined}
      class="flex w-full items-center rounded-xl py-1.5 text-left transition hover:bg-slate-800/70 {collapsed
        ? 'justify-center px-0'
        : 'gap-2.5 px-2'}"
    >
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-emerald-500/35 bg-emerald-500/15 text-xs font-semibold text-emerald-300">
        {userInitial}
      </span>
      {#if !collapsed}
        <span class="min-w-0 flex-1">
          <span class="block truncate text-xs font-semibold text-slate-100">{user.username}</span>
          <span class="block truncate text-[10px] capitalize text-slate-500">{user.role}</span>
        </span>
        <ChevronsUpDown class="h-3.5 w-3.5 shrink-0 text-slate-500" />
      {/if}
    </button>
  </div>
</aside>
