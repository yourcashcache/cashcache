import React from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Eye, EyeOff, Menu } from 'lucide-react-native';
import { BrandLogo } from '@/components/BrandLogo';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, typography } from '@/theme';

interface MobileHeaderProps {
  title: string;
  onOpenDrawer: () => void;
  onOpenSettings: () => void;
}

export function MobileHeader({ title, onOpenDrawer, onOpenSettings }: MobileHeaderProps) {
  const { colors, privacyMask, setPrivacyMask, user } = useAuth();
  const insets = useSafeAreaInsets();
  const userInitial = (user?.username?.trim()?.[0] ?? 'U').toUpperCase();

  return (
    <View
      style={[
        styles.header,
        {
          backgroundColor: colors.tabBarBg,
          borderBottomColor: colors.borderSubtle,
          paddingTop: Math.max(insets.top, 10),
        },
      ]}
    >
      <View style={styles.left}>
        <Pressable
          onPress={onOpenDrawer}
          accessibilityRole="button"
          accessibilityLabel="Open navigation menu"
          style={({ pressed }) => [
            styles.menuBtn,
            {
              backgroundColor: colors.surface,
              borderColor: colors.border,
              opacity: pressed ? 0.75 : 1,
            },
          ]}
        >
          <Menu size={18} color={colors.text} />
        </Pressable>

        <View style={styles.brandRow}>
          <BrandLogo size={20} />
          <Text style={[styles.brandText, { color: colors.text }]} numberOfLines={1}>
            CashCache
          </Text>
          {title ? (
            <>
              <Text style={[styles.separator, { color: colors.textSubtle }]}>·</Text>
              <Text
                style={[styles.viewTitle, { color: colors.textMuted }]}
                numberOfLines={1}
              >
                {title}
              </Text>
            </>
          ) : null}
        </View>
      </View>

      <View style={styles.right}>
        <Pressable
          onPress={() => void setPrivacyMask(!privacyMask)}
          accessibilityRole="button"
          accessibilityLabel={privacyMask ? 'Show balances' : 'Hide balances'}
          style={({ pressed }) => [
            styles.iconBtn,
            {
              backgroundColor: privacyMask ? colors.warningMuted : colors.surface,
              borderColor: privacyMask ? colors.warning : colors.border,
              opacity: pressed ? 0.75 : 1,
            },
          ]}
        >
          {privacyMask ? (
            <EyeOff size={16} color={colors.warning} />
          ) : (
            <Eye size={16} color={colors.textMuted} />
          )}
        </Pressable>

        <Pressable
          onPress={onOpenSettings}
          accessibilityRole="button"
          accessibilityLabel="Open settings"
          style={({ pressed }) => [
            styles.avatarBtn,
            {
              backgroundColor: colors.primaryMuted,
              borderColor: colors.primary,
              opacity: pressed ? 0.75 : 1,
            },
          ]}
        >
          <Text style={[styles.avatarText, { color: colors.primaryBright }]}>
            {userInitial}
          </Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.sm + 2,
    borderBottomWidth: 1,
    gap: spacing.sm,
  },
  left: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm + 2,
  },
  menuBtn: {
    width: 36,
    height: 36,
    borderRadius: radius.sm + 2,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  brandRow: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  brandText: {
    fontSize: 16,
    fontWeight: '700',
    letterSpacing: -0.3,
    flexShrink: 0,
  },
  separator: {
    fontSize: 14,
    flexShrink: 0,
  },
  viewTitle: {
    ...typography.captionBold,
    flexShrink: 1,
  },
  right: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flexShrink: 0,
  },
  iconBtn: {
    width: 34,
    height: 34,
    borderRadius: radius.sm + 2,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: {
    fontSize: 13,
    fontWeight: '700',
  },
});
