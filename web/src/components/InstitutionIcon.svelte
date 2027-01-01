<script lang="ts">
  import { Briefcase, Building2, Car, Coins, CreditCard, Home, Landmark, Sparkles, TrendingUp, Wallet } from '@lucide/svelte';
  import BullionIcon from './BullionIcon.svelte';
  import { matchBrand } from '../lib/brands';
  import { safeHexColor } from '../lib/format';

  let {
    iconUrl = '',
    institutionName = '',
    accountName = '',
    provider = '',
    accountType = '',
    accountSubtype = '',
    brandColor = '',
    size = 'md'
  }: {
    iconUrl?: string;
    institutionName?: string;
    accountName?: string;
    provider?: string;
    accountType?: string;
    accountSubtype?: string;
    brandColor?: string;
    size?: 'xs' | 'sm' | 'md' | 'lg';
  } = $props();

  let imgFailed = $state(false);
  let lastUrl = $state('');

  $effect(() => {
    if (iconUrl !== lastUrl) {
      lastUrl = iconUrl;
      imgFailed = false;
    }
  });

  let showImg = $derived(Boolean(iconUrl) && !imgFailed);
  let brand = $derived(matchBrand(accountName, institutionName, provider));
  let effectiveColor = $derived(brandColor || brand?.color || '');

  let assetIconKind = $derived.by(() => {
    if (accountType !== 'asset') return '';
    const sub = (accountSubtype || '').toLowerCase();
    const nm = (accountName || '').toLowerCase();
    if (sub.includes('real') || sub.includes('house') || sub.includes('home') || sub.includes('property') || nm === 'home') return 'real_estate';
    if (sub.includes('crypto')) return 'crypto';
    if (sub.includes('metal') || sub.includes('gold') || sub.includes('silver')) return 'precious_metals';
    if (sub.includes('vehicle') || sub.includes('car') || sub.includes('auto')) return 'vehicle';
    if (sub.includes('private') || sub.includes('equity') || sub.includes('rsu')) return 'private_equity';
    if (sub.includes('collect')) return 'collectible';
    return '';
  });

  const SIZE_CLASSES: Record<'xs' | 'sm' | 'md' | 'lg', { box: string; img: string; icon: string; text: string }> = {
    xs: { box: 'h-4 w-4 rounded', img: 'h-3 w-3', icon: 'h-2.5 w-2.5', text: 'text-[8px]' },
    sm: { box: 'h-7 w-7 rounded-lg', img: 'h-5 w-5', icon: 'h-3.5 w-3.5', text: 'text-[10px]' },
    md: { box: 'h-9 w-9 rounded-xl', img: 'h-6 w-6', icon: 'h-4 w-4', text: 'text-[11px]' },
    lg: { box: 'h-10 w-10 rounded-xl', img: 'h-7 w-7', icon: 'h-5 w-5', text: 'text-xs' }
  };

  let cls = $derived(SIZE_CLASSES[size]);
</script>

{#if showImg}
  <span
    class="icon-plate inline-flex shrink-0 items-center justify-center overflow-hidden border border-slate-700/30 shadow-xs {cls.box}"
    title={institutionName || accountName}
  >
    <img
      src={iconUrl}
      alt=""
      loading="lazy"
      decoding="async"
      class="object-contain {cls.img}"
      onerror={() => (imgFailed = true)}
    />
  </span>
{:else if assetIconKind === 'real_estate'}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-emerald-500/25 bg-emerald-500/15 text-emerald-400 {cls.box}"
    title={accountName || 'Property'}
  >
    <Home class={cls.icon} />
  </span>
{:else if assetIconKind === 'crypto'}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-orange-500/25 bg-orange-500/15 text-orange-400 {cls.box}"
    title={accountName || 'Crypto'}
  >
    <Coins class={cls.icon} />
  </span>
{:else if assetIconKind === 'precious_metals'}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-amber-500/25 bg-amber-500/15 text-amber-300 {cls.box}"
    title={accountName || 'Precious Metals'}
  >
    <BullionIcon class={cls.icon} />
  </span>
{:else if assetIconKind === 'vehicle'}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-sky-500/25 bg-sky-500/15 text-sky-400 {cls.box}"
    title={accountName || 'Vehicle'}
  >
    <Car class={cls.icon} />
  </span>
{:else if assetIconKind === 'private_equity'}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-indigo-500/25 bg-indigo-500/15 text-indigo-400 {cls.box}"
    title={accountName || 'Private Equity'}
  >
    <Briefcase class={cls.icon} />
  </span>
{:else if assetIconKind === 'collectible'}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-pink-500/25 bg-pink-500/15 text-pink-400 {cls.box}"
    title={accountName || 'Collectible'}
  >
    <Sparkles class={cls.icon} />
  </span>
{:else if brand && accountType !== 'asset'}
  <span
    class="inline-flex shrink-0 items-center justify-center font-bold tracking-tight text-white shadow-xs {cls.box} {cls.text}"
    style:background-color={safeHexColor(effectiveColor || brand.color)}
    style:color="#ffffff"
    title={brand.label}
  >
    {brand.monogram}
  </span>
{:else}
  <span
    class="inline-flex shrink-0 items-center justify-center border border-slate-700/60 bg-slate-800/80 text-slate-300 {cls.box}"
    title={institutionName || accountName}
  >
    {#if accountType === 'credit'}
      <CreditCard class={cls.icon} />
    {:else if accountType === 'investment'}
      <TrendingUp class={cls.icon} />
    {:else if accountType === 'loan' || accountType === 'liability'}
      <Building2 class={cls.icon} />
    {:else if accountType === 'depository'}
      <Landmark class={cls.icon} />
    {:else}
      <Wallet class={cls.icon} />
    {/if}
  </span>
{/if}
