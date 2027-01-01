<script lang="ts">
  import { fade, fly } from 'svelte/transition';
  import { AlertTriangle } from '@lucide/svelte';
  import { ui } from '../lib/ui.svelte';

  function onKeydown(e: KeyboardEvent) {
    if (!ui.confirmState) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      ui.resolveConfirm(false);
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

{#if ui.confirmState}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    transition:fade={{ duration: 70 }}
    class="modal-scrim fixed inset-0 z-[80] flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4"
    onclick={(e) => {
      if (e.target === e.currentTarget) ui.resolveConfirm(false);
    }}
  >
    <div
      transition:fly={{ y: 12, duration: 85 }}
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="confirm-title"
      class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-5 shadow-2xl"
    >
      <div class="flex items-start gap-3">
        {#if ui.confirmState.destructive}
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-rose-500/15 text-rose-400">
            <AlertTriangle class="h-5 w-5" />
          </div>
        {/if}
        <div class="min-w-0 flex-1">
          <h3 id="confirm-title" class="text-base font-semibold text-white">{ui.confirmState.title}</h3>
          <p class="mt-1 text-sm text-slate-400">{ui.confirmState.message}</p>
        </div>
      </div>

      <div class="mt-5 flex items-center justify-end gap-2">
        <button
          type="button"
          onclick={() => ui.resolveConfirm(false)}
          class="rounded-lg border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
        >
          {ui.confirmState.cancelLabel}
        </button>
        <button
          type="button"
          onclick={() => ui.resolveConfirm(true)}
          class="rounded-lg px-4 py-2 text-xs font-semibold transition {ui.confirmState.destructive
            ? 'bg-rose-500 text-white hover:bg-rose-400'
            : 'bg-emerald-500 text-slate-950 hover:bg-emerald-400'}"
        >
          {ui.confirmState.confirmLabel}
        </button>
      </div>
    </div>
  </div>
{/if}
