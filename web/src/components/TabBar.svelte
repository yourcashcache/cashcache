<script lang="ts" generics="T extends string">
  import { onMount } from 'svelte';

  let {
    tabs,
    value,
    onChange,
    ariaLabel,
    stretch = false
  }: {
    tabs: { id: T; label: string; shortLabel?: string }[];
    value: T;
    onChange: (id: T) => void;
    ariaLabel?: string;
    stretch?: boolean;
  } = $props();

  let useEqualMobile = $derived(stretch || tabs.length <= 5);

  let scrollerEl = $state<HTMLDivElement | null>(null);
  let canScrollLeft = $state(false);
  let canScrollRight = $state(false);

  function updateScrollEdges() {
    if (!scrollerEl) {
      canScrollLeft = false;
      canScrollRight = false;
      return;
    }
    const { scrollLeft, scrollWidth, clientWidth } = scrollerEl;
    canScrollLeft = scrollLeft > 2;
    canScrollRight = scrollLeft + clientWidth < scrollWidth - 2;
  }

  onMount(() => {
    updateScrollEdges();
    if (!scrollerEl || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(() => updateScrollEdges());
    ro.observe(scrollerEl);
    return () => ro.disconnect();
  });

  $effect(() => {
    void tabs.length;
    updateScrollEdges();
  });

  $effect(() => {
    const active = value;
    if (!scrollerEl) return;
    const btn = Array.from(scrollerEl.querySelectorAll<HTMLButtonElement>('[data-tab-id]')).find(
      (el) => el.dataset.tabId === active
    );
    if (btn) {
      btn.scrollIntoView({ behavior: 'smooth', inline: 'nearest', block: 'nearest' });
    }
  });
</script>

<div class="relative min-w-0 max-w-full">
  <div
    bind:this={scrollerEl}
    role="tablist"
    aria-label={ariaLabel}
    onscroll={updateScrollEdges}
    class="no-scrollbar flex max-w-full flex-nowrap items-center gap-1 overflow-x-auto rounded-xl border border-slate-800 bg-slate-900/75 p-1 {useEqualMobile
      ? 'w-full sm:w-fit'
      : 'w-fit'}"
  >
    {#each tabs as tab (tab.id)}
      <button
        type="button"
        role="tab"
        aria-selected={value === tab.id}
        data-tab-id={tab.id}
        onclick={(e) => {
          onChange(tab.id);
          (e.currentTarget as HTMLElement).scrollIntoView({
            behavior: 'smooth',
            inline: 'nearest',
            block: 'nearest'
          });
        }}
        class="whitespace-nowrap rounded-lg py-2 text-center transition-colors sm:py-1.5 sm:text-xs {useEqualMobile
          ? 'min-w-0 flex-1 px-1.5 text-[11px] sm:flex-none sm:shrink-0 sm:px-3.5'
          : 'shrink-0 px-3.5 text-xs'} {value === tab.id
          ? 'bg-emerald-500 font-semibold text-slate-950 shadow-sm'
          : 'font-medium text-slate-400 hover:bg-slate-800/50 hover:text-white'}"
      >
        {#if tab.shortLabel}
          <span class="sm:hidden">{tab.shortLabel}</span>
          <span class="hidden sm:inline">{tab.label}</span>
        {:else}
          {tab.label}
        {/if}
      </button>
    {/each}
  </div>

  {#if canScrollLeft}
    <div
      class="pointer-events-none absolute inset-y-px left-px w-6 rounded-l-xl bg-gradient-to-r from-slate-900 via-slate-900/80 to-transparent"
    ></div>
  {/if}
  {#if canScrollRight}
    <div
      class="pointer-events-none absolute inset-y-px right-px w-6 rounded-r-xl bg-gradient-to-l from-slate-900 via-slate-900/80 to-transparent"
    ></div>
  {/if}
</div>
