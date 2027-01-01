<script lang="ts">
  import {
    ChevronLeft,
    Eye,
    EyeOff,
    Lock,
    LogOut,
    Menu,
    Monitor,
    Moon,
    Plus,
    Search,
    Settings as SettingsIcon,
    Sun
  } from '@lucide/svelte';
  import BrandLogo from './BrandLogo.svelte';
  import { TAB_SHORT_LABELS } from '../lib/nav';
  import type { User } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    activeTab,
    mobileBackTarget,
    user,
    userInitial,
    lockEnabled,
    profileMenuOpen,
    drawerOpen,
    onOpenDrawer,
    onToggleProfileMenu,
    onCloseProfileMenu,
    onNavigate,
    onLock,
    onLogout
  }: {
    activeTab: string;
    mobileBackTarget: { label: string; action: () => void } | null;
    user: User;
    userInitial: string;
    lockEnabled: boolean;
    profileMenuOpen: boolean;
    drawerOpen: boolean;
    onOpenDrawer: () => void;
    onToggleProfileMenu: () => void;
    onCloseProfileMenu: () => void;
    onNavigate: (tab: string) => void;
    onLock: () => void;
    onLogout: () => void;
  } = $props();

  let hasBadgeAlert = $derived(
    ui.badges.uncategorized > 0 || ui.badges.unhealthyConnections > 0
  );
  let viewLabel = $derived(
    activeTab === 'dashboard' ? '' : (TAB_SHORT_LABELS[activeTab] ?? '')
  );
</script>

{#if profileMenuOpen}
  <button
    type="button"
    aria-label="Close profile menu"
    class="fixed inset-0 z-20 cursor-default md:hidden"
    onclick={onCloseProfileMenu}
  ></button>
{/if}

<header class="safe-top-bar sticky top-0 z-30 flex items-center justify-between gap-2 border-b border-slate-800/80 bg-slate-950/90 px-4 pb-2.5 backdrop-blur-md sm:px-6 md:hidden">
  <div class="flex min-w-0 items-center gap-1.5">
    <button
      type="button"
      onclick={onOpenDrawer}
      aria-label="Open navigation menu"
      aria-expanded={drawerOpen}
      class="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-slate-800 bg-slate-900/70 text-slate-300 transition hover:text-white active:scale-95"
    >
      <Menu class="h-4 w-4" />
      {#if hasBadgeAlert}
        <span class="absolute top-1.5 right-1.5 h-2 w-2 rounded-full bg-amber-400"></span>
      {/if}
    </button>

    {#if mobileBackTarget}
      <button
        type="button"
        onclick={mobileBackTarget.action}
        class="inline-flex min-h-[36px] min-w-0 items-center gap-0.5 rounded-lg px-1.5 py-1 text-sm font-medium text-emerald-400 active:bg-slate-800/70"
        aria-label="Go back to {mobileBackTarget.label}"
      >
        <ChevronLeft class="h-5 w-5 shrink-0" />
        <span class="max-w-[120px] truncate">{mobileBackTarget.label}</span>
      </button>
    {:else}
      <div class="flex min-h-[36px] min-w-0 items-center gap-1.5 pl-0.5">
        <BrandLogo class="h-5 w-5 shrink-0" />
        <span class="font-semibold text-white">CashCache</span>
        {#if viewLabel}
          <span class="text-slate-600">·</span>
          <span class="truncate text-xs font-medium text-slate-400">{viewLabel}</span>
        {/if}
      </div>
    {/if}
  </div>

  <div class="flex shrink-0 items-center gap-1.5">
    <button
      type="button"
      onclick={() => (ui.commandPaletteOpen = true)}
      class="rounded-lg border border-slate-800 p-1.5 text-slate-400 hover:text-white"
      aria-label="Search"
    >
      <Search class="h-4 w-4" />
    </button>
    <button
      type="button"
      onclick={() => {
        const masked = ui.togglePrivacyMask();
        ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
      }}
      class="rounded-lg border border-slate-800 p-1.5 {ui.privacyMask ? 'text-amber-300' : 'text-slate-400'}"
      aria-label="Toggle privacy mask"
    >
      {#if ui.privacyMask}
        <EyeOff class="h-4 w-4" />
      {:else}
        <Eye class="h-4 w-4" />
      {/if}
    </button>
    <button
      type="button"
      onclick={() => (ui.quickAddOpen = true)}
      class="rounded-lg bg-emerald-500 p-1.5 text-slate-950"
      aria-label="Quick add transaction"
    >
      <Plus class="h-4 w-4" />
    </button>
    <div class="relative">
      <button
        type="button"
        aria-label="Open profile menu"
        aria-haspopup="menu"
        aria-expanded={profileMenuOpen}
        onclick={onToggleProfileMenu}
        class="flex h-8 w-8 items-center justify-center rounded-full border border-emerald-500/35 bg-emerald-500/15 text-xs font-semibold text-emerald-300 transition active:scale-95"
      >
        {userInitial}
      </button>
      {#if profileMenuOpen}
        <div
          role="menu"
          aria-label="Profile menu"
          class="absolute top-full right-0 z-50 mt-2 w-56 rounded-2xl border border-slate-800 bg-slate-900 p-1.5 shadow-2xl"
        >
          <div class="px-2.5 py-2">
            <div class="truncate text-xs font-semibold text-white">{user.username}</div>
            <div class="truncate text-[10px] capitalize text-slate-400">{user.role}</div>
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
            class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-200 transition hover:bg-slate-800"
          >
            {#if ui.privacyMask}
              <EyeOff class="h-3.5 w-3.5 text-amber-300" />
              Show Balances
            {:else}
              <Eye class="h-3.5 w-3.5 text-slate-400" />
              Hide Balances
            {/if}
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
    </div>
  </div>
</header>
