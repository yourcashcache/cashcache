<script lang="ts">
  let { class: className = 'h-4 w-4' }: { class?: string } = $props();
</script>

<svg
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
  class={className}
>
  <path d="M8.5 6h7l1.5 5h-10z" />
  <path d="M3.5 14h6l1.5 5H2z" />
  <path d="M14.5 14h6l1.5 5h-9z" />
</svg>
