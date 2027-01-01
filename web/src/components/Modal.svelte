<script lang="ts">
  import type { Snippet } from 'svelte';
  import { X } from '@lucide/svelte';

  const MAX_WIDTH_MAP = {
    sm: 'max-w-sm',
    md: 'max-w-md',
    lg: 'max-w-lg',
    xl: 'max-w-xl',
    '2xl': 'max-w-2xl',
    '3xl': 'max-w-3xl'
  } as const;

  let {
    open = true,
    onClose,
    title = '',
    subtitle = '',
    maxWidth = 'md',
    closeDisabled = false,
    closeLabel = 'Close modal',
    zClass = 'z-50',
    paddingClass = 'p-6',
    headerClass = 'mb-4',
    titleClass = 'text-lg font-semibold text-white',
    scrimPaddingClass = 'p-3 sm:items-center sm:p-4',
    scrollableBody = false,
    header,
    children
  }: {
    open?: boolean;
    onClose: () => void;
    title?: string;
    subtitle?: string;
    maxWidth?: keyof typeof MAX_WIDTH_MAP;
    closeDisabled?: boolean;
    closeLabel?: string;
    zClass?: string;
    paddingClass?: string;
    headerClass?: string;
    titleClass?: string;
    scrimPaddingClass?: string;
    scrollableBody?: boolean;
    header?: Snippet;
    children: Snippet;
  } = $props();

  function handleClose() {
    if (closeDisabled) return;
    onClose();
  }

  function handleKeydown(e: KeyboardEvent) {
    if (open && e.key === 'Escape') {
      handleClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    class="modal-scrim fixed inset-0 {zClass} flex items-end justify-center bg-slate-950/80 {scrimPaddingClass}"
    onclick={(e) => {
      if (e.target === e.currentTarget) handleClose();
    }}
  >
    {#if scrollableBody}
      <div
        class="flex max-h-[92vh] w-full {MAX_WIDTH_MAP[maxWidth]} flex-col overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl"
      >
        {@render header?.()}
        {@render children()}
      </div>
    {:else}
      <div
        class="w-full {MAX_WIDTH_MAP[maxWidth]} rounded-2xl border border-slate-800 bg-slate-900 {paddingClass} shadow-2xl"
      >
        {#if header}
          {@render header()}
        {:else if title}
          <div class="{headerClass} flex items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
              <h3 class="truncate {titleClass}" title={title}>{title}</h3>
              {#if subtitle}
                <p class="mt-0.5 truncate text-xs text-slate-400">{subtitle}</p>
              {/if}
            </div>
            <button
              type="button"
              onclick={handleClose}
              disabled={closeDisabled}
              class="shrink-0 text-slate-400 hover:text-white disabled:opacity-50"
              aria-label={closeLabel}
            >
              <X class="h-5 w-5" />
            </button>
          </div>
        {/if}
        {@render children()}
      </div>
    {/if}
  </div>
{/if}
