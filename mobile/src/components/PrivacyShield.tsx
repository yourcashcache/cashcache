import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { ShieldCheck } from 'lucide-react-native';
import { darkColors, spacing, typography } from '@/theme';

export function PrivacyShield() {
  return (
    <View style={styles.container} pointerEvents="auto">
      <View style={styles.badge}>
        <ShieldCheck size={40} color={darkColors.primaryBright} />
      </View>
      <Text style={styles.title}>CashCache</Text>
      <Text style={styles.subtitle}>Contents hidden while inactive</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    left: 0,
    backgroundColor: darkColors.bg,
    alignItems: 'center',
    justifyContent: 'center',
    zIndex: 9999,
  },
  badge: {
    width: 84,
    height: 84,
    borderRadius: 24,
    backgroundColor: darkColors.primaryMuted,
    borderWidth: 1,
    borderColor: 'rgba(52, 211, 153, 0.35)',
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: spacing.lg,
  },
  title: {
    ...typography.title,
    color: darkColors.text,
    marginBottom: spacing.xs,
  },
  subtitle: {
    ...typography.caption,
    color: darkColors.textMuted,
  },
});
