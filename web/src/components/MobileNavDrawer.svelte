<script lang="ts">
  import {
    Eye,
    EyeOff,
    Lock,
    LogOut,
    Monitor,
    Moon,
    Sun,
    X
  } from '@lucide/svelte';
  import BrandLogo from './BrandLogo.svelte';
  import { navGroups } from '../lib/nav';
  import type { User } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    open,
    activeTab,
    user,
    userInitial,
    lockEnabled,
    onClose,
    onNavigate,
    onPreload,
    onLock,
    onLogout
  }: {
    open: boolean;
    activeTab: string;
    user: User;
    userInitial: string;
    lockEnabled: boolean;
    onClose: () => void;
    onNavigate: (tab: string) => void;
    onPreload: (tab: string) => void;
    onLock: () => void;
    onLogout: () => void;
  } = $props();

  function handleKeydown(e: KeyboardEvent) {
    if (open && e.key === 'Escape') {
      e.preventDefault();
      onClose();
    }
  }

  function handleSelect(tab: string) {
    onNavigate(tab);
    onClose();
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <div class="fixed inset-0 z-50 md:hidden" role="dialog" aria-modal="true" aria-label="Navigation menu">
    <!-- Backdrop -->
    <button
      type="button"
      aria-label="Close navigation menu"
      class="fixed inset-0 bg-slate-950/75 backdrop-blur-xs"
      onclick={onClose}
    ></button>

    <!-- Slide-over drawer -->
    <aside class="safe-top safe-bottom fixed inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col border-r border-slate-800 bg-slate-900 shadow-2xl">
      <!-- Drawer header -->
      <div class="flex items-center justify-between border-b border-slate-800 px-4 py-3.5">
        <div class="flex items-center gap-2.5">
          <div class="flex h-8 w-8 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
            <BrandLogo class="h-5 w-5" />
          </div>
          <div>
            <div class="text-sm font-semibold text-white">CashCache</div>
            <div class="text-[11px] text-slate-500">Personal Finance</div>
          </div>
        </div>
        <button
          type="button"
          onclick={onClose}
          aria-label="Close navigation menu"
          class="flex h-8 w-8 items-center justify-center rounded-lg border border-slate-800 text-slate-400 transition hover:bg-slate-800 hover:text-white"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Shared navigation groups -->
      <nav aria-label="Mobile navigation" class="min-h-0 flex-1 space-y-4 overflow-y-auto px-3 py-4">
        {#each navGroups as group}
          <div>
            <div class="mb-1 px-2 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
              {group.label}
            </div>
            <div class="space-y-0.5">
              {#each group.items as item}
                <button
                  type="button"
                  onclick={() => handleSelect(item.id)}
                  onpointerdown={() => onPreload(item.id)}
                  class="flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-sm font-medium transition {activeTab === item.id
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'text-slate-300 hover:bg-slate-800/70 hover:text-white'}"
                >
                  <item.icon class="h-4 w-4 shrink-0" />
                  <span class="truncate">{item.label}</span>
                  {#if item.id === 'transactions' && ui.badges.uncategorized > 0}
                    <span class="ml-auto rounded-full bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-amber-300 tabular-nums">
                      {ui.badges.uncategorized > 99 ? '99+' : ui.badges.uncategorized}
                    </span>
                  {:else if item.id === 'connections' && ui.badges.unhealthyConnections > 0}
                    <span class="ml-auto h-2 w-2 rounded-full bg-amber-400" title="Connection needs attention"></span>
                  {/if}
                </button>
              {/each}
            </div>
          </div>
        {/each}
      </nav>

      <!-- Drawer footer -->
      <div class="shrink-0 space-y-2 border-t border-slate-800 p-3">
        <div class="flex items-center gap-2.5 px-2 py-1">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-emerald-500/35 bg-emerald-500/15 text-xs font-semibold text-emerald-300">
            {userInitial}
          </span>
          <div class="min-w-0 flex-1">
            <div class="truncate text-xs font-semibold text-slate-100">{user.username}</div>
            <div class="truncate text-[10px] capitalize text-slate-500">{user.role}</div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-1.5">
          <button
            type="button"
            onclick={() => {
              ui.cycleTheme();
              ui.toast.info(`Theme: ${ui.themeMode}`);
            }}
            class="flex items-center justify-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/60 px-2.5 py-2 text-xs font-medium text-slate-300 transition hover:bg-slate-800 hover:text-white"
          >
            {#if ui.themeMode === 'system'}
              <Monitor class="h-3.5 w-3.5 text-slate-400" />
            {:else if ui.resolvedTheme === 'light'}
              <Sun class="h-3.5 w-3.5 text-slate-400" />
            {:else}
              <Moon class="h-3.5 w-3.5 text-slate-400" />
            {/if}
            <span class="capitalize">{ui.themeMode}</span>
          </button>

          <button
            type="button"
            onclick={() => {
              const masked = ui.togglePrivacyMask();
              ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
            }}
            class="flex items-center justify-center gap-1.5 rounded-lg border border-slate-800 bg-slate-950/60 px-2.5 py-2 text-xs font-medium transition hover:bg-slate-800 {ui.privacyMask ? 'text-amber-300' : 'text-slate-300 hover:text-white'}"
          >
            {#if ui.privacyMask}
              <EyeOff class="h-3.5 w-3.5" />
              Hidden
            {:else}
              <Eye class="h-3.5 w-3.5 text-slate-400" />
              Mask
            {/if}
          </button>
        </div>

        <div class="flex gap-1.5">
          {#if lockEnabled}
            <button
              type="button"
              onclick={() => {
                onClose();
                onLock();
              }}
              class="flex flex-1 items-center justify-center gap-1.5 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-2 text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/20"
            >
              <Lock class="h-3.5 w-3.5" />
              Lock Now
            </button>
          {/if}
          <button
            type="button"
            onclick={() => {
              onClose();
              onLogout();
            }}
            class="flex flex-1 items-center justify-center gap-1.5 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-2 text-xs font-medium text-rose-300 transition hover:bg-rose-500/20"
          >
            <LogOut class="h-3.5 w-3.5" />
            Sign Out
          </button>
        </div>
      </div>
    </aside>
  </div>
{/if}
