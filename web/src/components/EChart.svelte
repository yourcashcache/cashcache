<script module lang="ts">
  import type * as EChartsCore from 'echarts/core';

  let echartsPromise: Promise<typeof EChartsCore> | null = null;

  function loadECharts(): Promise<typeof EChartsCore> {
    if (!echartsPromise) {
      echartsPromise = Promise.all([
        import('echarts/core'),
        import('echarts/charts'),
        import('echarts/components'),
        import('echarts/renderers')
      ]).then(([echarts, charts, components, renderers]) => {
        echarts.use([
          charts.LineChart,
          charts.BarChart,
          charts.PieChart,
          charts.SankeyChart,
          charts.HeatmapChart,
          components.GridComponent,
          components.TooltipComponent,
          components.LegendComponent,
          components.LegendScrollComponent,
          components.CalendarComponent,
          components.VisualMapComponent,
          components.MarkLineComponent,
          renderers.CanvasRenderer
        ]);
        return echarts;
      }).catch((err) => {
        echartsPromise = null;
        throw err;
      });
    }
    return echartsPromise;
  }
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import type { ECharts, EChartsCoreOption } from 'echarts/core';

  let {
    option,
    height = '280px'
  }: {
    option: EChartsCoreOption;
    height?: string;
  } = $props();

  let container = $state<HTMLDivElement | null>(null);
  let ready = $state(false);
  let chart: ECharts | null = null;

  function withFastAnimation(opt: EChartsCoreOption): EChartsCoreOption {
    const reduced =
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    return {
      animationDuration: reduced ? 0 : 180,
      animationDurationUpdate: reduced ? 0 : 150,
      animationEasing: 'cubicOut',
      ...opt
    };
  }

  onMount(() => {
    let disposed = false;
    let ro: ResizeObserver | null = null;

    loadECharts()
      .then((echarts) => {
        if (disposed || !container) return;
        chart = echarts.init(container, undefined, { renderer: 'canvas' });
        chart.setOption(withFastAnimation(option), true);
        ready = true;

        ro = new ResizeObserver(() => {
          chart?.resize();
        });
        ro.observe(container);
      })
      .catch(() => {});

    return () => {
      disposed = true;
      ro?.disconnect();
      chart?.dispose();
      chart = null;
    };
  });

  $effect(() => {
    const nextOption = option;
    if (chart) {
      chart.setOption(withFastAnimation(nextOption), true);
    }
  });
</script>

<div class="relative min-w-0 w-full overflow-hidden" style="height: {height};">
  {#if !ready}
    <div class="h-full w-full animate-pulse rounded-xl bg-slate-800/40"></div>
  {/if}
  <div
    bind:this={container}
    class="w-full {ready ? 'h-full' : 'absolute inset-0 opacity-0'}"
  ></div>
</div>
