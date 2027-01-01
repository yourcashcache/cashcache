<script lang="ts">
  import { AlertCircle, X } from '@lucide/svelte';
  import type { MissingInfoItem } from '../lib/types';

  let {
    items,
    title,
    subtitle = '',
    compactSubtitleOnMobile = false,
    inlineImpactOnDesktop = false,
    onAction,
    onDismiss
  }: {
    items: MissingInfoItem[];
    title: string;
    subtitle?: string;
    compactSubtitleOnMobile?: boolean;
    inlineImpactOnDesktop?: boolean;
    onAction: (item: MissingInfoItem) => void | Promise<void>;
    onDismiss: (id: string) => void;
  } = $props();
</script>

{#if items.length > 0}
  <div class="rounded-2xl border border-amber-500/35 bg-amber-500/[0.06] p-4">
    <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 text-xs font-semibold text-amber-200">
        <AlertCircle class="h-4 w-4 shrink-0 text-amber-400" />
        <span>{title}</span>
      </div>
      {#if subtitle}
        <span
          class="text-[11px] text-amber-200/75 {compactSubtitleOnMobile ? 'hidden sm:inline' : ''}"
        >
          {subtitle}
        </span>
      {/if}
    </div>
    <div class="space-y-2">
      {#each items as item (item.id)}
        <div
          role="button"
          tabindex="0"
          onclick={() => onAction(item)}
          onkeydown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              void onAction(item);
            }
          }}
          class="flex cursor-pointer flex-col gap-2 rounded-xl border border-slate-800/80 bg-slate-950/60 px-3 py-2.5 text-xs transition hover:border-amber-500/40 hover:bg-slate-900/80 sm:flex-row sm:items-center sm:justify-between"
        >
          <div class="min-w-0 flex-1">
            <div class="flex items-start justify-between gap-2">
              <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                <span
                  class="shrink-0 rounded-full px-1.5 py-0.5 text-[9px] font-semibold uppercase {item.severity === 'high'
                    ? 'bg-rose-500/20 text-rose-300'
                    : item.severity === 'medium'
                      ? 'bg-amber-500/20 text-amber-300'
                      : 'bg-sky-500/20 text-sky-300'}"
                >
                  {item.severity}
                </span>
                <span class="font-semibold text-slate-100">{item.title}</span>
                {#if inlineImpactOnDesktop}
                  <span class="hidden text-[11px] text-slate-500 md:inline">· {item.impacts}</span>
                {/if}
              </div>
              <button
                type="button"
                onclick={(e) => {
                  e.stopPropagation();
                  onDismiss(item.id);
                }}
                class="shrink-0 rounded p-1 text-slate-500 hover:bg-slate-800 hover:text-slate-300 sm:hidden"
                aria-label="Dismiss {item.title}"
              >
                <X class="h-3.5 w-3.5" />
              </button>
            </div>
            <div class="mt-0.5 text-[11px] text-slate-400 {inlineImpactOnDesktop ? 'md:hidden' : ''}">
              {item.impacts}
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <span
              class="inline-flex w-full items-center justify-center rounded-lg bg-emerald-500 px-2.5 py-1.5 text-[11px] font-semibold text-slate-950 sm:w-auto sm:py-1"
            >
              {item.action_label}
            </span>
            <button
              type="button"
              onclick={(e) => {
                e.stopPropagation();
                onDismiss(item.id);
              }}
              class="hidden rounded p-1 text-slate-500 hover:bg-slate-800 hover:text-slate-300 sm:inline-flex"
              aria-label="Dismiss {item.title}"
            >
              <X class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      {/each}
    </div>
  </div>
{/if}
