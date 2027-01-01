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
    ariaLabel
  }: {
    options: { value: T; label: string }[];
    value: T;
    onChange: (value: T) => void;
    size?: 'xs' | 'sm';
    variant?: 'emerald' | 'slate';
    bgClass?: string;
    activeClass?: string;
    inactiveClass?: string;
    ariaLabel?: string;
  } = $props();

  let containerTextClass = $derived(size === 'sm' ? 'text-xs' : 'text-[11px]');
  let buttonPaddingClass = $derived(size === 'sm' ? 'px-2.5 py-1' : 'px-2 py-1');
  let resolvedActiveClass = $derived(
    activeClass ||
      (variant === 'slate' ? 'bg-slate-800 text-white' : 'bg-emerald-500 text-slate-950')
  );
</script>

<div
  class="no-scrollbar inline-flex max-w-full flex-nowrap overflow-x-auto rounded-lg border border-slate-700 {bgClass} p-0.5 {containerTextClass}"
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
      class="shrink-0 whitespace-nowrap rounded-md {buttonPaddingClass} font-medium transition {value === opt.value
        ? resolvedActiveClass
        : inactiveClass}"
    >
      {opt.label}
    </button>
  {/each}
</div>
