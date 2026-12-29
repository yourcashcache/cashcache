<script lang="ts">
  import { CalendarRange, Link2, PieChart, TrendingUp } from 'lucide-svelte';

  const items = [
    {
      icon: PieChart,
      phase: 'Phases 1–3 · Done',
      title: 'Core Ledger, Sync & Budgets',
      desc: 'Distroless Go+SQLite server, SimpleFIN/Plaid sync, recurring auto-posting & projections, monthly rollover budgets, splits, tags, and rules.'
    },
    {
      icon: TrendingUp,
      phase: 'Phase 4 · Done',
      title: 'Investments & Net Worth Charts',
      desc: 'Holdings snapshots, asset-class / tax-bucket / type allocation donut, dividend bars, balance backfill, and Apache ECharts interactive curves.'
    },
    {
      icon: Link2,
      phase: 'Phase 5 · Next',
      title: 'Hardening & PostgreSQL Support',
      desc: 'Automated daily SQLite VACUUM INTO backups, JSON/CSV export, Plaid webhooks, optional TOTP 2FA, household user management, and PostgreSQL store.'
    }
  ];
</script>

<div class="space-y-6">
  <div>
    <h2 class="text-2xl font-semibold text-white">Upcoming Modules</h2>
    <p class="text-sm text-slate-400">Planned phases from docs/DESIGN.md</p>
  </div>

  <div class="grid gap-4 md:grid-cols-3">
    {#each items as item}
      {@const Icon = item.icon}
      <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div class="mb-3 flex items-center justify-between">
          <div class="flex h-9 w-9 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-400">
            <Icon class="h-5 w-5" />
          </div>
          <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-xs font-medium text-slate-300">
            {item.phase}
          </span>
        </div>
        <h3 class="font-semibold text-white">{item.title}</h3>
        <p class="mt-2 text-xs leading-relaxed text-slate-400">{item.desc}</p>
      </div>
    {/each}
  </div>

  <div class="rounded-2xl border border-slate-800 bg-slate-900/50 p-5 text-xs text-slate-400">
    <div class="flex items-center gap-2 font-medium text-slate-200">
      <CalendarRange class="h-4 w-4 text-emerald-400" />
      Self-Hosted PWA Note
    </div>
    <p class="mt-2 leading-relaxed">
      API requests are configured as <code class="rounded bg-slate-800 px-1 py-0.5">NetworkOnly</code> in the service
      worker so financial payloads are never stored in browser Cache Storage. Deploy behind HTTPS (Tailscale Serve,
      Caddy, or Traefik) to enable PWA install prompts on mobile devices.
    </p>
  </div>
</div>
