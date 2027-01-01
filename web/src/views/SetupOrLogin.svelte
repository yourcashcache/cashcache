<script lang="ts">
  import { Fingerprint, Lock } from '@lucide/svelte';
  import BrandLogo from '../components/BrandLogo.svelte';
  import { api, ApiError } from '../lib/api';
  import type { User } from '../lib/types';
  import { isWebAuthnSupported, loginWithPasskey } from '../lib/webauthn';

  let {
    initialized,
    passkeyLoginAvailable = false,
    onAuthenticated
  }: {
    initialized: boolean;
    passkeyLoginAvailable?: boolean;
    onAuthenticated: (user: User) => void;
  } = $props();

  let username = $state('');
  let password = $state('');
  let confirmPassword = $state('');
  let totpCode = $state('');
  let totpRequired = $state(false);
  let error = $state('');
  let busy = $state(false);
  let passkeyBusy = $state(false);
  let showPasskeyButton = $derived(
    initialized && passkeyLoginAvailable && isWebAuthnSupported()
  );

  async function handlePasskeyLogin() {
    error = '';
    passkeyBusy = true;
    try {
      const user = await loginWithPasskey(username.trim() || undefined);
      onAuthenticated(user);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Face ID / Touch ID sign-in failed';
    } finally {
      passkeyBusy = false;
    }
  }

  async function submit(e: Event) {
    e.preventDefault();
    error = '';
    if (!initialized && password !== confirmPassword) {
      error = 'Passwords do not match';
      return;
    }
    busy = true;
    try {
      const user = initialized
        ? await api.login(username, password, totpCode)
        : await api.setup(username, password);
      onAuthenticated(user);
    } catch (err) {
      if (err instanceof ApiError && err.totpRequired) {
        totpRequired = true;
      }
      error = err instanceof Error ? err.message : 'Authentication failed';
    } finally {
      busy = false;
    }
  }
</script>

<div class="relative flex min-h-screen items-center justify-center overflow-hidden bg-slate-950 px-4 py-12">
  <div class="pointer-events-none absolute -top-24 left-1/2 h-80 w-[34rem] -translate-x-1/2 rounded-full bg-emerald-500/10 blur-3xl"></div>
  <div class="relative w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900/90 p-8 shadow-2xl">
    <div class="mb-6 flex items-center gap-3">
      <div class="flex h-11 w-11 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
        <BrandLogo class="h-7 w-7" />
      </div>
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-white">CashCache</h1>
        <p class="text-xs text-slate-400">
          {initialized ? 'Sign in to your household ledger' : 'First-time setup — create owner account'}
        </p>
      </div>
    </div>

    {#if error}
      <div class="mb-4 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
        {error}
      </div>
    {/if}

    {#if showPasskeyButton}
      <button
        type="button"
        onclick={handlePasskeyLogin}
        disabled={passkeyBusy || busy}
        class="mb-4 flex w-full items-center justify-center gap-2 rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-4 py-2.5 text-sm font-semibold text-emerald-200 transition hover:bg-emerald-500/25 disabled:opacity-60"
      >
        <Fingerprint class="h-4 w-4" />
        {passkeyBusy ? 'Verifying...' : 'Sign in with Face ID / Touch ID'}
      </button>
      <div class="mb-4 flex items-center gap-3 text-[11px] text-slate-500">
        <div class="h-px flex-1 bg-slate-800"></div>
        <span>or sign in with password</span>
        <div class="h-px flex-1 bg-slate-800"></div>
      </div>
    {/if}

    <form onsubmit={submit} class="space-y-4">
      <div>
        <label for="username" class="mb-1 block text-xs font-medium text-slate-300">Username</label>
        <input
          id="username"
          type="text"
          required
          autocomplete="username"
          bind:value={username}
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
          placeholder="owner"
        />
      </div>

      <div>
        <label for="password" class="mb-1 block text-xs font-medium text-slate-300">Password</label>
        <input
          id="password"
          type="password"
          required
          minlength={initialized ? 1 : 8}
          autocomplete={initialized ? 'current-password' : 'new-password'}
          bind:value={password}
          class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
          placeholder={initialized ? '••••••••' : 'At least 8 characters'}
        />
      </div>

      {#if !initialized}
        <div>
          <label for="confirm" class="mb-1 block text-xs font-medium text-slate-300">Confirm password</label>
          <input
            id="confirm"
            type="password"
            required
            minlength="8"
            autocomplete="new-password"
            bind:value={confirmPassword}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
            placeholder="Re-enter password"
          />
        </div>
      {/if}

      {#if totpRequired}
        <div>
          <label for="totp" class="mb-1 block text-xs font-medium text-slate-300">Authenticator Code (6 digits)</label>
          <input
            id="totp"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="6"
            required
            bind:value={totpCode}
            class="w-full rounded-lg border border-emerald-500 bg-slate-950 px-3 py-2.5 text-center text-lg tracking-widest text-white tabular-nums outline-none"
            placeholder="123456"
          />
        </div>
      {/if}

      <button
        type="submit"
        disabled={busy}
        class="flex w-full items-center justify-center gap-2 rounded-lg bg-emerald-500 px-4 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400 disabled:opacity-60"
      >
        <Lock class="h-4 w-4" />
        {busy ? 'Please wait...' : initialized ? 'Sign In' : 'Create Owner Account'}
      </button>
    </form>

    <p class="mt-6 text-center text-xs text-slate-500">
      Self-hosted · SQLite WAL · Argon2id · AES-256-GCM ready
    </p>
  </div>
</div>
