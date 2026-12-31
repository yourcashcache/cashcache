import React, { useMemo, useState } from 'react';
import { LayoutChangeEvent, StyleSheet, Text, View } from 'react-native';
import Svg, {
  Circle,
  Defs,
  Line,
  LinearGradient,
  Path,
  Stop,
} from 'react-native-svg';
import { spacing, tabularNums, ThemeColors, typography } from '@/theme';

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function formatAxisDate(raw: string): string {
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

export interface ChartPoint {
  date: string;
  valueCents: number;
}

interface BalanceChartProps {
  points: ChartPoint[];
  colors: ThemeColors;
  height?: number;
  strokeColor?: string;
  masked?: boolean;
  formatLabel?: (cents: number) => string;
}

function defaultCompact(cents: number, masked?: boolean): string {
  if (masked) return '•••';
  const dollars = cents / 100;
  const neg = dollars < 0;
  const abs = Math.abs(dollars);
  let out: string;
  if (abs >= 1_000_000) out = `$${(abs / 1_000_000).toFixed(1)}M`;
  else if (abs >= 1_000) out = `$${Math.round(abs / 1_000)}k`;
  else out = `$${Math.round(abs)}`;
  return neg ? `-${out}` : out;
}

export function BalanceChart({
  points,
  colors,
  height = 190,
  strokeColor,
  masked = false,
  formatLabel,
}: BalanceChartProps) {
  const [width, setWidth] = useState(0);
  const stroke = strokeColor ?? colors.primaryBright;

  const onLayout = (e: LayoutChangeEvent) => {
    const w = e.nativeEvent.layout.width;
    if (w > 0 && Math.abs(w - width) > 1) {
      setWidth(w);
    }
  };

  const chart = useMemo(() => {
    if (width <= 0 || points.length === 0) return null;
    const padX = 10;
    const padTop = 16;
    const padBottom = 16;
    const innerW = Math.max(1, width - padX * 2);
    const innerH = Math.max(1, height - padTop - padBottom);

    const vals = points.map((p) => p.valueCents);
    let min = Math.min(...vals);
    let max = Math.max(...vals);
    if (min === max) {
      const bump = Math.max(Math.abs(min) * 0.05, 10000);
      min -= bump;
      max += bump;
    }
    const span = max - min;

    const coords = points.map((p, idx) => {
      const x =
        points.length === 1
          ? padX + innerW / 2
          : padX + (idx / (points.length - 1)) * innerW;
      const y = padTop + (1 - (p.valueCents - min) / span) * innerH;
      return { x, y, point: p };
    });

    const linePath = coords
      .map((c, i) => `${i === 0 ? 'M' : 'L'} ${c.x.toFixed(1)} ${c.y.toFixed(1)}`)
      .join(' ');

    const baselineY = padTop + innerH;
    const areaPath =
      coords.length >= 2
        ? `${linePath} L ${coords[coords.length - 1].x.toFixed(1)} ${baselineY.toFixed(1)} L ${coords[0].x.toFixed(1)} ${baselineY.toFixed(1)} Z`
        : '';

    const last = coords[coords.length - 1];
    const startLabel = formatAxisDate(points[0]?.date ?? '');
    const endLabel = formatAxisDate(points[points.length - 1]?.date ?? '');
    const hasZeroLine = min < 0 && max > 0;
    const zeroY = hasZeroLine ? padTop + (1 - (0 - min) / span) * innerH : null;

    return {
      linePath,
      areaPath,
      last,
      min,
      max,
      startLabel,
      endLabel,
      zeroY,
      padTop,
      baselineY,
      padX,
    };
  }, [width, height, points]);

  const fmt = (cents: number) => (formatLabel ? formatLabel(cents) : defaultCompact(cents, masked));

  return (
    <View onLayout={onLayout} style={styles.wrapper}>
      {points.length === 0 ? (
        <View style={[styles.empty, { height }]}>
          <Text style={[styles.emptyText, { color: colors.textSubtle }]}>
            No balance history for this range yet.
          </Text>
        </View>
      ) : chart ? (
        <>
          <View style={styles.rangeRow}>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              High {fmt(chart.max)}
            </Text>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              Low {fmt(chart.min)}
            </Text>
          </View>
          <Svg width={width} height={height}>
            <Defs>
              <LinearGradient id="ccAreaGrad" x1="0" y1="0" x2="0" y2="1">
                <Stop offset="0%" stopColor={stroke} stopOpacity="0.30" />
                <Stop offset="100%" stopColor={stroke} stopOpacity="0.02" />
              </LinearGradient>
            </Defs>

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

            {chart.areaPath ? (
              <Path d={chart.areaPath} fill="url(#ccAreaGrad)" />
            ) : null}
            <Path
              d={chart.linePath}
              fill="none"
              stroke={stroke}
              strokeWidth={2.5}
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            {chart.last ? (
              <>
                <Circle
                  cx={chart.last.x}
                  cy={chart.last.y}
                  r={7}
                  fill={stroke}
                  fillOpacity={0.22}
                />
                <Circle
                  cx={chart.last.x}
                  cy={chart.last.y}
                  r={4}
                  fill={stroke}
                  stroke={colors.surface}
                  strokeWidth={2}
                />
              </>
            ) : null}
          </Svg>
          <View style={styles.rangeRow}>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              {chart.startLabel}
            </Text>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              {chart.endLabel}
            </Text>
          </View>
        </>
      ) : (
        <View style={{ height }} />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  wrapper: {
    width: '100%',
  },
  rangeRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    paddingHorizontal: 2,
    marginVertical: spacing.xs,
  },
  axisText: {
    ...typography.micro,
    ...tabularNums,
  },
  empty: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  emptyText: {
    ...typography.caption,
  },
});
