<script lang="ts">
  import { formatMoneyInput, getLocaleNumberSeparators } from '../lib/format';

  let {
    id,
    value = $bindable(''),
    allowCents = true,
    allowNegative = false,
    fixedCents = false,
    prefix = '',
    placeholder = '',
    disabled = false,
    required = false,
    ariaLabel,
    class: className = '',
    oninput,
    onblur,
    onkeydown
  }: {
    id?: string;
    value?: string;
    allowCents?: boolean;
    allowNegative?: boolean;
    fixedCents?: boolean;
    prefix?: string;
    placeholder?: string;
    disabled?: boolean;
    required?: boolean;
    ariaLabel?: string;
    class?: string;
    oninput?: () => void;
    onblur?: () => void;
    onkeydown?: (e: KeyboardEvent) => void;
  } = $props();

  let inputEl = $state<HTMLInputElement | null>(null);

  function countSignificant(str: string, decChar: string): number {
    let count = 0;
    for (let i = 0; i < str.length; i++) {
      const ch = str[i];
      if ((ch >= '0' && ch <= '9') || ch === decChar || ch === '.' || (allowNegative && ch === '-')) {
        count++;
      }
    }
    return count;
  }

  function caretIndexForSignificantCount(str: string, targetCount: number, decChar: string): number {
    if (targetCount <= 0) return 0;
    let count = 0;
    for (let i = 0; i < str.length; i++) {
      const ch = str[i];
      if ((ch >= '0' && ch <= '9') || ch === decChar || ch === '.' || (allowNegative && ch === '-')) {
        count++;
        if (count >= targetCount) return i + 1;
      }
    }
    return str.length;
  }

  function handleInput(e: Event) {
    const el = e.currentTarget as HTMLInputElement;
    const raw = el.value;
    const sep = getLocaleNumberSeparators();
    const selStart = el.selectionStart ?? raw.length;
    const sigBefore = countSignificant(raw.slice(0, selStart), sep.decimal);

    const formatted = formatMoneyInput(raw, { allowCents, allowNegative });
    value = formatted;
    if (el.value !== formatted) {
      el.value = formatted;
    }
    const nextPos = caretIndexForSignificantCount(formatted, sigBefore, sep.decimal);
    try {
      el.setSelectionRange(nextPos, nextPos);
    } catch {
      // Ignore selection errors on unsupported browsers
    }
    oninput?.();
  }

  function handleBlur() {
    const trimmed = String(value ?? '').trim();
    if (trimmed !== '') {
      const sep = getLocaleNumberSeparators();
      let cleaned = trimmed;
      if (cleaned.endsWith(sep.decimal) || cleaned.endsWith('.')) {
        cleaned = cleaned.slice(0, -1);
      }
      const next = formatMoneyInput(cleaned, {
        allowCents,
        allowNegative,
        fixedCents
      });
      if (next !== value) {
        value = next;
      }
    }
    onblur?.();
  }

  $effect(() => {
    const cur = value;
    if (cur == null || cur === '') return;
    if (inputEl && typeof document !== 'undefined' && document.activeElement === inputEl) return;
    const sep = getLocaleNumberSeparators();
    const s = String(cur);
    if (s.endsWith(sep.decimal) || s.endsWith('.')) return;
    const formatted = formatMoneyInput(s, { allowCents, allowNegative, fixedCents });
    if (formatted !== s) {
      value = formatted;
    }
  });
</script>

{#if prefix}
  <div class="relative min-w-0">
    <span class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-xs text-slate-500">
      {prefix}
    </span>
    <input
      bind:this={inputEl}
      {id}
      type="text"
      inputmode={allowCents ? 'decimal' : 'numeric'}
      autocomplete="off"
      value={value}
      {placeholder}
      {disabled}
      {required}
      aria-label={ariaLabel}
      class="{className} pl-6 tabular-nums"
      oninput={handleInput}
      onblur={handleBlur}
      {onkeydown}
    />
  </div>
{:else}
  <input
    bind:this={inputEl}
    {id}
    type="text"
    inputmode={allowCents ? 'decimal' : 'numeric'}
    autocomplete="off"
    value={value}
    {placeholder}
    {disabled}
    {required}
    aria-label={ariaLabel}
    class="{className} tabular-nums"
    oninput={handleInput}
    onblur={handleBlur}
    {onkeydown}
  />
{/if}
