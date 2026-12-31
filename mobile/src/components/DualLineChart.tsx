import React, { useMemo, useState } from 'react';
import { LayoutChangeEvent, StyleSheet, Text, View } from 'react-native';
import Svg, { Line, Path } from 'react-native-svg';
import { spacing, tabularNums, ThemeColors, typography } from '@/theme';

export interface DualLineSeries {
  label: string;
  color: string;
  dashed?: boolean;
  strokeWidth?: number;
  values: (number | null)[];
}

interface DualLineChartProps {
  series: DualLineSeries[];
  labels: string[];
  colors: ThemeColors;
  height?: number;
  formatY?: (val: number) => string;
  zeroLine?: boolean;
  logScale?: boolean;
  emptyText?: string;
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function compactLabel(raw: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(raw)) {
    const m = parseInt(raw.slice(5, 7), 10) - 1;
    const d = parseInt(raw.slice(8, 10), 10);
    return `${MONTHS[m] ?? raw.slice(5, 7)} ${d}`;
  }
  if (/^\d{4}-\d{2}$/.test(raw)) {
    const m = parseInt(raw.slice(5, 7), 10) - 1;
    return `${MONTHS[m] ?? raw.slice(5, 7)} '${raw.slice(2, 4)}`;
  }
  return raw;
}

function defaultFormatY(val: number): string {
  const neg = val < 0;
  const abs = Math.abs(val);
  let out: string;
  if (abs >= 1_000_000) out = `${(abs / 1_000_000).toFixed(1)}M`;
  else if (abs >= 1_000) out = `${Math.round(abs / 1_000)}k`;
  else out = abs.toFixed(abs >= 100 ? 0 : 1);
  return neg ? `-${out}` : out;
}

export function DualLineChart({
  series,
  labels,
  colors,
  height = 200,
  formatY = defaultFormatY,
  zeroLine = false,
  logScale = false,
  emptyText = 'No chart data available yet.',
}: DualLineChartProps) {
  const [width, setWidth] = useState(0);

  const onLayout = (e: LayoutChangeEvent) => {
    const w = e.nativeEvent.layout.width;
    if (w > 0 && Math.abs(w - width) > 1) {
      setWidth(w);
    }
  };

  const chart = useMemo(() => {
    if (width <= 0 || labels.length < 2 || series.length === 0) return null;

    const padX = 12;
    const padTop = 16;
    const padBottom = 16;
    const innerW = Math.max(1, width - padX * 2);
    const innerH = Math.max(1, height - padTop - padBottom);

    const transform = (v: number) => (logScale ? Math.log10(Math.max(v, 1)) : v);

    let rawMin = Infinity;
    let rawMax = -Infinity;
    let tMin = Infinity;
    let tMax = -Infinity;
    for (const s of series) {
      for (const v of s.values) {
        if (v == null || !Number.isFinite(v)) continue;
        if (v < rawMin) rawMin = v;
        if (v > rawMax) rawMax = v;
        const tv = transform(v);
        if (tv < tMin) tMin = tv;
        if (tv > tMax) tMax = tv;
      }
    }

    if (!Number.isFinite(tMin) || !Number.isFinite(tMax)) return null;

    if (zeroLine && !logScale) {
      if (0 < tMin) tMin = 0;
      if (0 > tMax) tMax = 0;
      if (0 < rawMin) rawMin = 0;
      if (0 > rawMax) rawMax = 0;
    }

    if (tMin === tMax) {
      const bump = Math.max(Math.abs(tMin) * 0.1, logScale ? 0.25 : 1);
      tMin -= bump;
      tMax += bump;
    }
    const span = tMax - tMin;

    const paths = series.map((s) => {
      let d = '';
      let penDown = false;
      const len = Math.min(s.values.length, labels.length);
      for (let i = 0; i < len; i++) {
        const v = s.values[i];
        if (v == null || !Number.isFinite(v)) {
          penDown = false;
          continue;
        }
        const x = padX + (i / Math.max(1, labels.length - 1)) * innerW;
        const y = padTop + (1 - (transform(v) - tMin) / span) * innerH;
        d += `${penDown ? 'L' : 'M'} ${x.toFixed(1)} ${y.toFixed(1)} `;
        penDown = true;
      }
      return {
        label: s.label,
        color: s.color,
        dashed: s.dashed,
        strokeWidth: s.strokeWidth ?? (s.dashed ? 1.8 : 2.3),
        d: d.trim(),
      };
    });

    const zeroY =
      zeroLine && !logScale && tMin <= 0 && tMax >= 0
        ? padTop + (1 - (0 - tMin) / span) * innerH
        : null;

    const midIdx = Math.floor(labels.length / 2);
    return {
      paths,
      rawMin,
      rawMax,
      padX,
      padTop,
      baselineY: padTop + innerH,
      zeroY,
      startLabel: compactLabel(labels[0] ?? ''),
      midLabel: labels.length > 4 ? compactLabel(labels[midIdx] ?? '') : '',
      endLabel: compactLabel(labels[labels.length - 1] ?? ''),
    };
  }, [width, height, labels, series, zeroLine, logScale]);

  return (
    <View onLayout={onLayout} style={styles.wrapper}>
      {labels.length < 2 || series.length === 0 ? (
        <View style={[styles.empty, { height }]}>
          <Text style={[styles.emptyText, { color: colors.textSubtle }]}>{emptyText}</Text>
        </View>
      ) : chart ? (
        <>
          <View style={styles.rangeRow}>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              High {formatY(chart.rawMax)}
            </Text>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              Low {formatY(chart.rawMin)}
            </Text>
          </View>
          <Svg width={width} height={height}>
            <Line
              x1={chart.padX}
              x2={width - chart.padX}
              y1={chart.padTop}
              y2={chart.padTop}
              stroke={colors.borderSubtle}
              strokeWidth={1}
              strokeDasharray="4 4"
            />
            <Line
              x1={chart.padX}
              x2={width - chart.padX}
              y1={chart.baselineY}
              y2={chart.baselineY}
              stroke={colors.borderSubtle}
              strokeWidth={1}
            />
            {chart.zeroY !== null ? (
              <Line
                x1={chart.padX}
                x2={width - chart.padX}
                y1={chart.zeroY}
                y2={chart.zeroY}
                stroke={colors.textSubtle}
                strokeWidth={1}
                strokeDasharray="3 3"
              />
            ) : null}
            {chart.paths.map((p) =>
              p.d ? (
                <Path
                  key={p.label}
                  d={p.d}
                  fill="none"
                  stroke={p.color}
                  strokeWidth={p.strokeWidth}
                  strokeDasharray={p.dashed ? '5 4' : undefined}
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              ) : null
            )}
          </Svg>
          <View style={styles.rangeRow}>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              {chart.startLabel}
            </Text>
            {chart.midLabel ? (
              <Text style={[styles.axisText, { color: colors.textSubtle }]}>
                {chart.midLabel}
              </Text>
            ) : null}
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              {chart.endLabel}
            </Text>
          </View>
          <View style={styles.legendRow}>
            {series.map((s) => (
              <View key={s.label} style={styles.legendItem}>
                <View
                  style={[
                    styles.legendSwatch,
                    { backgroundColor: s.color, opacity: s.dashed ? 0.85 : 1 },
                  ]}
                />
                <Text style={[styles.legendText, { color: colors.textMuted }]} numberOfLines={1}>
                  {s.label}
                </Text>
              </View>
            ))}
          </View>
        </>
      ) : (
        <View style={{ height }} />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  wrapper: { width: '100%' },
  rangeRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    paddingHorizontal: 2,
    marginVertical: spacing.xs,
  },
  axisText: { ...typography.micro, ...tabularNums },
  legendRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.md,
    marginTop: spacing.xs,
    paddingHorizontal: 2,
  },
  legendItem: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
  },
  legendSwatch: {
    width: 10,
    height: 3,
    borderRadius: 2,
  },
  legendText: {
    ...typography.micro,
  },
  empty: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  emptyText: {
    ...typography.caption,
  },
});
