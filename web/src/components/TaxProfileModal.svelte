<script lang="ts">
  import { Landmark, X } from '@lucide/svelte';
  import Modal from './Modal.svelte';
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
</script>

<Modal open={true} {onClose} maxWidth="2xl">
  {#snippet header()}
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
  {/snippet}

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
</Modal>
