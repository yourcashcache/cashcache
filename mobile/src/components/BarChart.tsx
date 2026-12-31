import React, { useMemo, useState } from 'react';
import { LayoutChangeEvent, StyleSheet, Text, View } from 'react-native';
import Svg, { Line, Rect } from 'react-native-svg';
import { spacing, tabularNums, ThemeColors, typography } from '@/theme';

export interface BarChartItem {
  label: string;
  primary: number;
  secondary?: number;
}

interface BarChartProps {
  items: BarChartItem[];
  primaryLabel: string;
  secondaryLabel?: string;
  primaryColor: string;
  secondaryColor?: string;
  colors: ThemeColors;
  height?: number;
  formatValue?: (val: number) => string;
  emptyText?: string;
}

function defaultFormat(v: number): string {
  const abs = Math.abs(v);
  if (abs >= 1_000_000) return `$${(abs / 1_000_000).toFixed(1)}M`;
  if (abs >= 1_000) return `$${Math.round(abs / 1_000)}k`;
  return `$${Math.round(abs)}`;
}

export function BarChart({
  items,
  primaryLabel,
  secondaryLabel,
  primaryColor,
  secondaryColor,
  colors,
  height = 175,
  formatValue = defaultFormat,
  emptyText = 'No data to chart yet.',
}: BarChartProps) {
  const [width, setWidth] = useState(0);

  const onLayout = (e: LayoutChangeEvent) => {
    const w = e.nativeEvent.layout.width;
    if (w > 0 && Math.abs(w - width) > 1) {
      setWidth(w);
    }
  };

  const chart = useMemo(() => {
    if (width <= 0 || items.length === 0) return null;
    const padX = 6;
    const padTop = 12;
    const padBottom = 6;
    const innerW = Math.max(1, width - padX * 2);
    const innerH = Math.max(1, height - padTop - padBottom);
    const baselineY = padTop + innerH;

    let maxVal = 0;
    for (const it of items) {
      maxVal = Math.max(maxVal, Math.abs(it.primary), Math.abs(it.secondary ?? 0));
    }
    if (maxVal <= 0) maxVal = 1;

    const hasSecondary = Boolean(secondaryLabel && secondaryColor);
    const slotW = innerW / items.length;
    const groupPad = Math.max(2, slotW * 0.2);
    const groupW = Math.max(4, slotW - groupPad);
    const barGap = hasSecondary ? Math.max(1.5, Math.min(4, groupW * 0.12)) : 0;
    const barW = hasSecondary ? Math.max(2, (groupW - barGap) / 2) : Math.min(28, groupW);

    const rects = items.map((it, i) => {
      const slotStart = padX + i * slotW;
      const pH = Math.max(it.primary > 0 ? 2 : 0, (Math.max(0, it.primary) / maxVal) * innerH);
      const sVal = Math.max(0, it.secondary ?? 0);
      const sH = hasSecondary ? Math.max(sVal > 0 ? 2 : 0, (sVal / maxVal) * innerH) : 0;

      const totalGroupW = hasSecondary ? barW * 2 + barGap : barW;
      const startX = slotStart + (slotW - totalGroupW) / 2;

      return {
        key: `${it.label}-${i}`,
        label: it.label,
        pX: startX,
        pY: baselineY - pH,
        pH,
        sX: startX + barW + barGap,
        sY: baselineY - sH,
        sH,
        barW,
      };
    });

    const step = items.length <= 6 ? 1 : items.length <= 12 ? 2 : Math.ceil(items.length / 5);
    return { rects, maxVal, padX, padTop, baselineY, hasSecondary, step };
  }, [width, height, items, secondaryLabel, secondaryColor]);

  return (
    <View onLayout={onLayout} style={styles.wrapper}>
      {items.length === 0 ? (
        <View style={[styles.empty, { height }]}>
          <Text style={[styles.emptyText, { color: colors.textSubtle }]}>{emptyText}</Text>
        </View>
      ) : chart ? (
        <>
          <View style={styles.topRow}>
            <Text style={[styles.axisText, { color: colors.textSubtle }]}>
              Max {formatValue(chart.maxVal)}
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
              stroke={colors.border}
              strokeWidth={1}
            />
            {chart.rects.map((r) => (
              <React.Fragment key={r.key}>
                {r.pH > 0 ? (
                  <Rect
                    x={r.pX}
                    y={r.pY}
                    width={r.barW}
                    height={r.pH}
                    rx={Math.min(3, r.barW / 2)}
                    fill={primaryColor}
                  />
                ) : null}
                {chart.hasSecondary && r.sH > 0 ? (
                  <Rect
                    x={r.sX}
                    y={r.sY}
                    width={r.barW}
                    height={r.sH}
                    rx={Math.min(3, r.barW / 2)}
                    fill={secondaryColor}
                  />
                ) : null}
              </React.Fragment>
            ))}
          </Svg>
          <View style={styles.labelsRow}>
            {items.map((it, i) => (
              <Text
                key={`${it.label}-${i}`}
                style={[styles.xLabel, { color: colors.textSubtle }]}
                numberOfLines={1}
              >
                {i % chart.step === 0 || i === items.length - 1 ? it.label : ''}
              </Text>
            ))}
          </View>
          <View style={styles.legendRow}>
            <View style={styles.legendItem}>
              <View style={[styles.swatch, { backgroundColor: primaryColor }]} />
              <Text style={[styles.axisText, { color: colors.textMuted }]}>{primaryLabel}</Text>
            </View>
            {chart.hasSecondary && secondaryLabel && secondaryColor ? (
              <View style={styles.legendItem}>
                <View style={[styles.swatch, { backgroundColor: secondaryColor }]} />
                <Text style={[styles.axisText, { color: colors.textMuted }]}>
                  {secondaryLabel}
                </Text>
              </View>
            ) : null}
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
  topRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    marginBottom: 2,
    paddingHorizontal: 2,
  },
  labelsRow: {
    flexDirection: 'row',
    marginTop: 4,
    paddingHorizontal: 4,
  },
  xLabel: {
    flex: 1,
    fontSize: 10,
    fontWeight: '500',
    textAlign: 'center',
  },
  legendRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.md,
    marginTop: spacing.sm,
    paddingHorizontal: 2,
  },
  legendItem: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
  },
  swatch: {
    width: 9,
    height: 9,
    borderRadius: 2,
  },
  axisText: { ...typography.micro, ...tabularNums },
  empty: { alignItems: 'center', justifyContent: 'center' },
  emptyText: { ...typography.caption },
});
