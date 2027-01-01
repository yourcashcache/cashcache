<script lang="ts">
  import { fly } from 'svelte/transition';
  import { AlertCircle, CheckCircle2, Info, X } from '@lucide/svelte';
  import { ui } from '../lib/ui.svelte';
</script>

{#if ui.toasts.length > 0}
  <div
    aria-live="polite"
    class="pointer-events-none fixed right-3 bottom-[calc(4.5rem+env(safe-area-inset-bottom,0px))] left-3 z-[70] flex flex-col items-end gap-2 sm:left-auto sm:w-full sm:max-w-sm md:right-5 md:bottom-5"
  >
    {#each ui.toasts as t (t.id)}
      <div
        transition:fly={{ y: 16, duration: 180 }}
        class="pointer-events-auto flex w-full items-start gap-2.5 rounded-xl border px-3.5 py-3 text-xs shadow-2xl backdrop-blur {t.kind === 'success'
          ? 'border-emerald-500/40 bg-slate-900/95 text-emerald-200'
          : t.kind === 'error'
            ? 'border-rose-500/40 bg-slate-900/95 text-rose-200'
            : 'border-sky-500/40 bg-slate-900/95 text-sky-200'}"
      >
        {#if t.kind === 'success'}
          <CheckCircle2 class="mt-0.5 h-4 w-4 shrink-0 text-emerald-400" />
        {:else if t.kind === 'error'}
          <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
        {:else}
          <Info class="mt-0.5 h-4 w-4 shrink-0 text-sky-400" />
        {/if}

        <div class="min-w-0 flex-1 break-words leading-relaxed text-slate-100">{t.message}</div>

        {#if t.actionLabel && t.onAction}
          <button
            type="button"
            onclick={() => {
              const fn = t.onAction;
              ui.dismissToast(t.id);
              fn?.();
            }}
            class="shrink-0 rounded-md border border-slate-700 bg-slate-800 px-2 py-0.5 text-[11px] font-semibold text-white hover:bg-slate-700"
          >
            {t.actionLabel}
          </button>
        {/if}

        <button
          type="button"
          onclick={() => ui.dismissToast(t.id)}
          class="shrink-0 text-slate-400 hover:text-white"
          aria-label="Dismiss notification"
        >
          <X class="h-3.5 w-3.5" />
        </button>
      </div>
    {/each}
  </div>
{/if}
