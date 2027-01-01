<script lang="ts">
  import { Fingerprint, KeyRound, LogOut } from '@lucide/svelte';
  import BrandLogo from './BrandLogo.svelte';
  import { api } from '../lib/api';
  import type { User } from '../lib/types';
  import { isWebAuthnSupported, unlockWithPasskey } from '../lib/webauthn';

  let {
    user,
    hasPasskeys,
    onUnlocked,
    onLogout
  }: {
    user: User;
    hasPasskeys: boolean;
    onUnlocked: () => void;
    onLogout: () => void;
  } = $props();

  let passkeySupported = $derived(isWebAuthnSupported());
  let canUsePasskey = $derived(hasPasskeys && passkeySupported);
  let showPasswordForm = $state(false);
  let password = $state('');
  let busy = $state(false);
  let error = $state('');

  let userInitial = $derived((user.username?.trim()?.[0] ?? 'U').toUpperCase());

  async function handleBiometricUnlock() {
    error = '';
    busy = true;
    try {
      await unlockWithPasskey();
      onUnlocked();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Face ID / Touch ID unlock failed';
    } finally {
      busy = false;
    }
  }

  async function handlePasswordUnlock(e: Event) {
    e.preventDefault();
    if (!password) return;
    error = '';
    busy = true;
    try {
      await api.unlockWithPassword(password);
      password = '';
      onUnlocked();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Incorrect password';
    } finally {
      busy = false;
    }
  }
</script>

<div class="fixed inset-0 z-[100] flex items-center justify-center overflow-x-hidden overflow-y-auto bg-slate-950 px-4 py-12">
  <div class="pointer-events-none absolute -top-24 left-1/2 h-80 w-[34rem] -translate-x-1/2 rounded-full bg-emerald-500/10 blur-3xl"></div>

  <div class="relative w-full max-w-sm rounded-2xl border border-slate-800 bg-slate-900/95 p-7 text-center shadow-2xl">
    <div class="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-emerald-500/15 text-emerald-400">
      <BrandLogo class="h-7 w-7" />
    </div>

    <h1 class="text-xl font-semibold tracking-tight text-white">CashCache is Locked</h1>
    <div class="mt-2 inline-flex max-w-full items-center gap-2 rounded-full border border-slate-800 bg-slate-950/70 px-3 py-1">
      <span class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-emerald-500/20 text-[10px] font-semibold text-emerald-300">
        {userInitial}
      </span>
      <span class="truncate text-xs font-medium text-slate-300">{user.username}</span>
    </div>

    {#if error}
      <div class="mt-4 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-left text-xs text-rose-300">
        {error}
      </div>
    {/if}

    <div class="mt-6 space-y-3">
      {#if canUsePasskey}
        <button
          type="button"
          onclick={handleBiometricUnlock}
          disabled={busy}
          class="flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-500 px-4 py-3 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400 active:scale-[0.99] disabled:opacity-60"
        >
          <Fingerprint class="h-5 w-5" />
          {busy && !showPasswordForm ? 'Verifying...' : 'Unlock with Face ID / Touch ID'}
        </button>

        {#if !showPasswordForm}
          <button
            type="button"
            onclick={() => {
              showPasswordForm = true;
              error = '';
            }}
            class="flex w-full items-center justify-center gap-1.5 rounded-xl border border-slate-800 bg-slate-950/60 px-4 py-2.5 text-xs font-medium text-slate-300 transition hover:border-slate-700 hover:text-white"
          >
            <KeyRound class="h-3.5 w-3.5" />
            Unlock with Password
          </button>
        {/if}
      {/if}

      {#if showPasswordForm || !canUsePasskey}
        <form onsubmit={handlePasswordUnlock} class="space-y-3 text-left">
          <div>
            <label for="unlock-pw" class="mb-1 block text-xs font-medium text-slate-300">
              Password
            </label>
            <input
              id="unlock-pw"
              type="password"
              required
              autocomplete="current-password"
              bind:value={password}
              placeholder="Enter your password"
              class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
            />
          </div>
          <button
            type="submit"
            disabled={busy}
            class="flex w-full items-center justify-center gap-2 rounded-xl {canUsePasskey
              ? 'border border-emerald-500/40 bg-emerald-500/15 text-emerald-200 hover:bg-emerald-500/25'
              : 'bg-emerald-500 text-slate-950 hover:bg-emerald-400'} px-4 py-2.5 text-sm font-semibold transition disabled:opacity-60"
          >
            <KeyRound class="h-4 w-4" />
            {busy ? 'Unlocking...' : 'Unlock'}
          </button>
        </form>
      {/if}
    </div>

    <div class="mt-6 border-t border-slate-800 pt-4">
      <button
        type="button"
        onclick={onLogout}
        class="inline-flex items-center gap-1.5 text-xs font-medium text-slate-400 transition hover:text-rose-300"
      >
        <LogOut class="h-3.5 w-3.5" />
        Sign Out
      </button>
    </div>
  </div>
</div>
