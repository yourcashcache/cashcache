import React, { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Animated,
  Dimensions,
  Easing,
  Modal,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  ArrowLeftRight,
  BarChart3,
  CalendarClock,
  CreditCard,
  Eye,
  EyeOff,
  Gem,
  Home,
  Link2,
  Lock,
  LogOut,
  Moon,
  PieChart,
  Settings,
  Sparkles,
  Sun,
  Target,
  TrendingUp,
  X,
} from 'lucide-react-native';
import { BrandLogo } from '@/components/BrandLogo';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, typography } from '@/theme';

export type NavRouteKey =
  | 'index'
  | 'networth'
  | 'reports'
  | 'budgets'
  | 'transactions'
  | 'recurring'
  | 'accounts'
  | 'assets'
  | 'investments'
  | 'goals'
  | 'connections'
  | 'rules'
  | 'settings';

interface NavItem {
  key: NavRouteKey;
  label: string;
  Icon: React.ComponentType<{ size?: number; color?: string }>;
}

const NAV_GROUPS: { label: string; items: NavItem[] }[] = [
  {
    label: 'OVERVIEW',
    items: [
      { key: 'index', label: 'Dashboard', Icon: Home },
      { key: 'networth', label: 'Net Worth', Icon: TrendingUp },
      { key: 'reports', label: 'Reports', Icon: BarChart3 },
    ],
  },
  {
    label: 'DAY-TO-DAY',
    items: [
      { key: 'budgets', label: 'Budgets', Icon: PieChart },
      { key: 'transactions', label: 'Transactions', Icon: ArrowLeftRight },
      { key: 'recurring', label: 'Recurring', Icon: CalendarClock },
    ],
  },
  {
    label: 'WEALTH',
    items: [
      { key: 'accounts', label: 'Accounts', Icon: CreditCard },
      { key: 'assets', label: 'Assets', Icon: Gem },
      { key: 'investments', label: 'Investments', Icon: TrendingUp },
      { key: 'goals', label: 'Goals & Planning', Icon: Target },
    ],
  },
  {
    label: 'SYSTEM',
    items: [
      { key: 'connections', label: 'Connections', Icon: Link2 },
      { key: 'rules', label: 'Rules & Tags', Icon: Sparkles },
      { key: 'settings', label: 'Settings', Icon: Settings },
    ],
  },
];

interface NavDrawerProps {
  open: boolean;
  activeKey: NavRouteKey;
  onClose: () => void;
  onNavigate: (key: NavRouteKey) => void;
}

export function NavDrawer({ open, activeKey, onClose, onNavigate }: NavDrawerProps) {
  const {
    colors,
    themeMode,
    setThemeMode,
    privacyMask,
    setPrivacyMask,
    lockEnabled,
    lockNow,
    signOut,
    user,
  } = useAuth();
  const insets = useSafeAreaInsets();
  const drawerWidth = Math.min(296, Math.round(Dimensions.get('window').width * 0.82));

  const [mounted, setMounted] = useState(open);
  const progress = useRef(new Animated.Value(open ? 1 : 0)).current;

  useEffect(() => {
    if (open) {
      setMounted(true);
      Animated.timing(progress, {
        toValue: 1,
        duration: 210,
        easing: Easing.out(Easing.cubic),
        useNativeDriver: true,
      }).start();
    } else if (mounted) {
      Animated.timing(progress, {
        toValue: 0,
        duration: 170,
        easing: Easing.in(Easing.cubic),
        useNativeDriver: true,
      }).start(({ finished }) => {
        if (finished) setMounted(false);
      });
    }
  }, [open, mounted, progress]);

  if (!mounted) return null;

  const translateX = progress.interpolate({
    inputRange: [0, 1],
    outputRange: [-drawerWidth, 0],
  });
  const backdropOpacity = progress.interpolate({
    inputRange: [0, 1],
    outputRange: [0, 1],
  });

  const userInitial = (user?.username?.trim()?.[0] ?? 'U').toUpperCase();

  const handleSelect = (key: NavRouteKey) => {
    onNavigate(key);
    onClose();
  };

  const handleSignOut = () => {
    onClose();
    Alert.alert('Sign Out', 'Sign out and revoke this device token?', [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Sign Out', style: 'destructive', onPress: () => void signOut() },
    ]);
  };

  return (
    <Modal
      visible={mounted}
      transparent
      animationType="none"
      statusBarTranslucent
      onRequestClose={onClose}
    >
      <View style={styles.root}>
        <Animated.View
          style={[
            styles.backdrop,
            { backgroundColor: colors.overlay, opacity: backdropOpacity },
          ]}
        >
          <Pressable
            style={StyleSheet.absoluteFill}
            accessibilityRole="button"
            accessibilityLabel="Close navigation menu"
            onPress={onClose}
          />
        </Animated.View>

        <Animated.View
          style={[
            styles.drawer,
            {
              width: drawerWidth,
              backgroundColor: colors.surface,
              borderRightColor: colors.border,
              paddingTop: Math.max(insets.top, spacing.md),
              paddingBottom: Math.max(insets.bottom, spacing.md),
              transform: [{ translateX }],
            },
          ]}
        >
          {/* Drawer Header */}
          <View style={[styles.header, { borderBottomColor: colors.borderSubtle }]}>
            <View style={styles.brandGroup}>
              <View
                style={[
                  styles.logoBadge,
                  { backgroundColor: colors.primaryMuted },
                ]}
              >
                <BrandLogo size={20} />
              </View>
              <View>
                <Text style={[styles.brandName, { color: colors.text }]}>CashCache</Text>
                <Text style={[styles.brandSub, { color: colors.textSubtle }]}>
                  Personal Finance
                </Text>
              </View>
            </View>
            <Pressable
              onPress={onClose}
              accessibilityRole="button"
              accessibilityLabel="Close navigation menu"
              style={[
                styles.closeBtn,
                { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
              ]}
            >
              <X size={16} color={colors.textMuted} />
            </Pressable>
          </View>

          {/* Navigation Groups */}
          <ScrollView
            style={styles.navScroll}
            contentContainerStyle={styles.navContent}
            showsVerticalScrollIndicator={false}
          >
            {NAV_GROUPS.map((group) => (
              <View key={group.label} style={styles.group}>
                <Text style={[styles.groupLabel, { color: colors.textSubtle }]}>
                  {group.label}
                </Text>
                {group.items.map((item) => {
                  const active = item.key === activeKey;
                  const IconComp = item.Icon;
                  return (
                    <Pressable
                      key={item.key}
                      onPress={() => handleSelect(item.key)}
                      style={({ pressed }) => [
                        styles.navItem,
                        {
                          backgroundColor: active
                            ? colors.primaryMuted
                            : pressed
                              ? colors.surfaceAlt
                              : 'transparent',
                        },
                      ]}
                    >
                      <IconComp
                        size={18}
                        color={active ? colors.primaryBright : colors.textMuted}
                      />
                      <Text
                        style={[
                          styles.navLabel,
                          {
                            color: active ? colors.primaryBright : colors.text,
                            fontWeight: active ? '600' : '500',
                          },
                        ]}
                        numberOfLines={1}
                      >
                        {item.label}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>
            ))}
          </ScrollView>

          {/* Footer Controls */}
          <View style={[styles.footer, { borderTopColor: colors.borderSubtle }]}>
            <View style={styles.userRow}>
              <View
                style={[
                  styles.avatar,
                  {
                    backgroundColor: colors.primaryMuted,
                    borderColor: colors.primary,
                  },
                ]}
              >
                <Text style={[styles.avatarText, { color: colors.primaryBright }]}>
                  {userInitial}
                </Text>
              </View>
              <View style={styles.userMeta}>
                <Text style={[styles.username, { color: colors.text }]} numberOfLines={1}>
                  {user?.username ?? '—'}
                </Text>
                <Text style={[styles.userRole, { color: colors.textSubtle }]}>
                  {user?.role ?? 'member'}
                </Text>
              </View>
            </View>

            <View style={styles.toggleRow}>
              <Pressable
                onPress={() => void setThemeMode(themeMode === 'dark' ? 'light' : 'dark')}
                style={[
                  styles.toggleBtn,
                  {
                    backgroundColor: colors.surfaceAlt,
                    borderColor: colors.border,
                  },
                ]}
              >
                {themeMode === 'dark' ? (
                  <Moon size={14} color={colors.textMuted} />
                ) : (
                  <Sun size={14} color={colors.textMuted} />
                )}
                <Text style={[styles.toggleText, { color: colors.text }]}>
                  {themeMode === 'dark' ? 'Dark' : 'Light'}
                </Text>
              </Pressable>

              <Pressable
                onPress={() => void setPrivacyMask(!privacyMask)}
                style={[
                  styles.toggleBtn,
                  {
                    backgroundColor: privacyMask
                      ? colors.warningMuted
                      : colors.surfaceAlt,
                    borderColor: privacyMask ? colors.warning : colors.border,
                  },
                ]}
              >
                {privacyMask ? (
                  <EyeOff size={14} color={colors.warning} />
                ) : (
                  <Eye size={14} color={colors.textMuted} />
                )}
                <Text
                  style={[
                    styles.toggleText,
                    { color: privacyMask ? colors.warning : colors.text },
                  ]}
                >
                  {privacyMask ? 'Hidden' : 'Mask'}
                </Text>
              </Pressable>
            </View>

            <View style={styles.actionRow}>
              {lockEnabled ? (
                <Pressable
                  onPress={() => {
                    onClose();
                    lockNow();
                  }}
                  style={[
                    styles.actionBtn,
                    {
                      backgroundColor: colors.primaryMuted,
                      borderColor: colors.primary,
                    },
                  ]}
                >
                  <Lock size={14} color={colors.primaryBright} />
                  <Text style={[styles.actionText, { color: colors.primaryBright }]}>
                    Lock Now
                  </Text>
                </Pressable>
              ) : null}

              <Pressable
                onPress={handleSignOut}
                style={[
                  styles.actionBtn,
                  {
                    backgroundColor: colors.dangerMuted,
                    borderColor: colors.danger,
                  },
                ]}
              >
                <LogOut size={14} color={colors.danger} />
                <Text style={[styles.actionText, { color: colors.danger }]}>
                  Sign Out
                </Text>
              </Pressable>
            </View>
          </View>
        </Animated.View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
    flexDirection: 'row',
  },
  backdrop: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    left: 0,
  },
  drawer: {
    height: '100%',
    borderRightWidth: 1,
    shadowColor: '#000',
    shadowOffset: { width: 4, height: 0 },
    shadowOpacity: 0.35,
    shadowRadius: 16,
    elevation: 12,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
  },
  brandGroup: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm + 2,
  },
  logoBadge: {
    width: 34,
    height: 34,
    borderRadius: 10,
    alignItems: 'center',
    justifyContent: 'center',
  },
  brandName: {
    fontSize: 15,
    fontWeight: '700',
    letterSpacing: -0.2,
  },
  brandSub: {
    fontSize: 11,
    fontWeight: '500',
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.sm,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  navScroll: {
    flex: 1,
  },
  navContent: {
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
    gap: spacing.lg,
  },
  group: {
    gap: 2,
  },
  groupLabel: {
    ...typography.micro,
    fontSize: 10,
    letterSpacing: 0.8,
    paddingHorizontal: spacing.sm,
    marginBottom: spacing.xs,
  },
  navItem: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 11,
    borderRadius: radius.md,
  },
  navLabel: {
    fontSize: 15,
    flexShrink: 1,
  },
  footer: {
    borderTopWidth: 1,
    paddingHorizontal: spacing.md,
    paddingTop: spacing.md,
    gap: spacing.sm,
  },
  userRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm + 2,
    paddingHorizontal: spacing.xs,
    marginBottom: 2,
  },
  avatar: {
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
  userMeta: {
    flex: 1,
    minWidth: 0,
  },
  username: {
    ...typography.captionBold,
  },
  userRole: {
    fontSize: 11,
    textTransform: 'capitalize',
  },
  toggleRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  toggleBtn: {
    flex: 1,
    height: 38,
    borderRadius: radius.sm + 2,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
  },
  toggleText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  actionRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  actionBtn: {
    flex: 1,
    height: 38,
    borderRadius: radius.sm + 2,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
  },
  actionText: {
    ...typography.captionBold,
    fontSize: 12,
  },
});
