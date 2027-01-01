<script lang="ts" generics="T extends string | number">
  let {
    options,
    value,
    onChange,
    size = 'xs',
    variant = 'emerald',
    bgClass = 'bg-slate-950',
    activeClass = '',
    inactiveClass = 'text-slate-400 hover:text-white',
    ariaLabel,
    stretchMobile = false
  }: {
    options: { value: T; label: string; shortLabel?: string }[];
    value: T;
    onChange: (value: T) => void;
    size?: 'xs' | 'sm';
    variant?: 'emerald' | 'slate';
    bgClass?: string;
    activeClass?: string;
    inactiveClass?: string;
    ariaLabel?: string;
    stretchMobile?: boolean;
  } = $props();

  let containerTextClass = $derived(size === 'sm' ? 'text-xs' : 'text-[11px]');
  let buttonPaddingClass = $derived(
    size === 'sm'
      ? stretchMobile
        ? 'px-2 py-1 sm:px-2.5'
        : 'px-2.5 py-1'
      : 'px-2 py-1'
  );
  let resolvedActiveClass = $derived(
    activeClass ||
      (variant === 'slate' ? 'bg-slate-800 text-white' : 'bg-emerald-500 text-slate-950')
  );
</script>

<div
  class="no-scrollbar max-w-full flex-nowrap overflow-x-auto rounded-lg border border-slate-700 {bgClass} p-0.5 {stretchMobile
    ? 'flex w-full sm:inline-flex sm:w-auto'
    : 'inline-flex'} {containerTextClass}"
  role={ariaLabel ? 'group' : undefined}
  aria-label={ariaLabel}
>
  {#each options as opt (opt.value)}
    <button
      type="button"
      onclick={(e) => {
        onChange(opt.value);
        (e.currentTarget as HTMLElement).scrollIntoView({
          behavior: 'smooth',
          inline: 'nearest',
          block: 'nearest'
        });
      }}
      class="whitespace-nowrap rounded-md {buttonPaddingClass} font-medium transition {stretchMobile
        ? 'min-w-0 flex-1 text-center sm:flex-none sm:shrink-0'
        : 'shrink-0'} {value === opt.value
        ? resolvedActiveClass
        : inactiveClass}"
    >
      {#if opt.shortLabel}
        <span class="sm:hidden">{opt.shortLabel}</span>
        <span class="hidden sm:inline">{opt.label}</span>
      {:else}
        {opt.label}
      {/if}
    </button>
  {/each}
</div>
