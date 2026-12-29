<script lang="ts">
  import { ui } from '../lib/ui.svelte';

  let {
    values = [],
    positive = true,
    height = 34
  }: {
    values?: number[];
    positive?: boolean;
    height?: number;
  } = $props();

  const gradId = `spark-${Math.random().toString(36).slice(2, 8)}`;

  let geometry = $derived.by(() => {
    if (ui.privacyMask || values.length < 2) return null;
    const min = Math.min(...values);
    const max = Math.max(...values);
    const span = max - min || 1;
    const w = 120;
    const h = height;
    const pad = 3;
    const coords = values.map((v, i) => {
      const x = (i / (values.length - 1)) * w;
      const y = h - pad - ((v - min) / span) * (h - pad * 2);
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    });
    const line = coords.join(' ');
    const area = `0,${h} ${line} ${w},${h}`;
    return { line, area, w, h };
  });

  let strokeColor = $derived(positive ? '#10b981' : '#f43f5e');
</script>

<svg
  viewBox="0 0 120 {height}"
  preserveAspectRatio="none"
  class="w-full overflow-visible"
  style="height: {height}px;"
  aria-hidden="true"
>
  {#if geometry}
    <defs>
      <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0%" stop-color={strokeColor} stop-opacity="0.28" />
        <stop offset="100%" stop-color={strokeColor} stop-opacity="0.02" />
      </linearGradient>
    </defs>
    <polygon points={geometry.area} fill="url(#{gradId})" />
    <polyline
      points={geometry.line}
      fill="none"
      stroke={strokeColor}
      stroke-width="2"
      stroke-linejoin="round"
      stroke-linecap="round"
      vector-effect="non-scaling-stroke"
    />
  {:else}
    <line
      x1="0"
      y1={height / 2}
      x2="120"
      y2={height / 2}
      stroke="currentColor"
      class="text-slate-700"
      stroke-dasharray="3 3"
      stroke-width="1"
    />
  {/if}
</svg>
