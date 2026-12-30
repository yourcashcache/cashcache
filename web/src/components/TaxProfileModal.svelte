<script lang="ts">
  import { onMount } from 'svelte';
  import { Landmark, X } from 'lucide-svelte';
  import TaxProfileForm from './TaxProfileForm.svelte';
  import type { ResolvedTaxRates, StateTaxInfo, TaxProfile } from '../lib/types';

  let {
    profile,
    states,
    resolved,
    onClose,
    onSaved
  }: {
    profile: TaxProfile;
    states: StateTaxInfo[];
    resolved: ResolvedTaxRates;
    onClose: () => void;
    onSaved: (p: TaxProfile, r: ResolvedTaxRates) => void;
  } = $props();

  onMount(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
  class="modal-scrim fixed inset-0 z-50 flex items-end justify-center bg-slate-950/80 p-3 sm:items-center sm:p-4"
  onclick={(e) => {
    if (e.target === e.currentTarget) onClose();
  }}
>
  <div class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
    <div class="mb-4 flex items-start justify-between gap-3">
      <div>
        <h3 class="flex items-center gap-2 text-base font-semibold text-white">
          <Landmark class="h-4 w-4 text-emerald-400" />
          Tax &amp; State Profile
        </h3>
        <p class="mt-0.5 text-xs text-slate-400">
          Updates cash-sweep comparisons, tax-loss harvesting estimates, YTD tax liability &amp; Retirement Planner.
        </p>
      </div>
      <button type="button" onclick={onClose} aria-label="Close tax profile modal" class="rounded p-1 text-slate-400 hover:text-white">
        <X class="h-5 w-5" />
      </button>
    </div>

    <TaxProfileForm
      initialProfile={profile}
      {states}
      initialResolved={resolved}
      idPrefix="tp-modal"
      compact={true}
      onSaved={(p, r) => {
        onSaved(p, r);
        onClose();
      }}
    />
  </div>
</div>
