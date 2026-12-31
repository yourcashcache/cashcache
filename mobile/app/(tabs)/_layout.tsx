import React, { useCallback, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { Slot, useRouter, useSegments, type Href } from 'expo-router';
import { MobileHeader } from '@/components/MobileHeader';
import { NavDrawer, type NavRouteKey } from '@/components/NavDrawer';
import { useAuth } from '@/context/AuthContext';

const ROUTE_TITLES: Record<NavRouteKey, string> = {
  index: '',
  transactions: 'Transactions',
  budgets: 'Budgets',
  recurring: 'Recurring',
  networth: 'Net Worth',
  investments: 'Investments',
  settings: 'Settings',
};

const ROUTE_HREFS: Record<NavRouteKey, string> = {
  index: '/(tabs)',
  transactions: '/(tabs)/transactions',
  budgets: '/(tabs)/budgets',
  recurring: '/(tabs)/recurring',
  networth: '/(tabs)/networth',
  investments: '/(tabs)/investments',
  settings: '/(tabs)/settings',
};

function resolveActiveKey(segments: readonly string[]): NavRouteKey {
  const seg = segments[1];
  if (
    seg === 'transactions' ||
    seg === 'budgets' ||
    seg === 'recurring' ||
    seg === 'networth' ||
    seg === 'investments' ||
    seg === 'settings'
  ) {
    return seg;
  }
  return 'index';
}

export default function AppShellLayout() {
  const { colors } = useAuth();
  const router = useRouter();
  const segments = useSegments();
  const [drawerOpen, setDrawerOpen] = useState(false);

  const activeKey = resolveActiveKey(segments);
  const title = ROUTE_TITLES[activeKey];

  const handleNavigate = useCallback(
    (key: NavRouteKey) => {
      if (key === activeKey) return;
      router.replace(ROUTE_HREFS[key] as Href);
    },
    [activeKey, router]
  );

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      <MobileHeader
        title={title}
        onOpenDrawer={() => setDrawerOpen(true)}
        onOpenSettings={() => handleNavigate('settings')}
      />
      <View style={styles.content}>
        <Slot />
      </View>
      <NavDrawer
        open={drawerOpen}
        activeKey={activeKey}
        onClose={() => setDrawerOpen(false)}
        onNavigate={handleNavigate}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
  },
  content: {
    flex: 1,
  },
});
