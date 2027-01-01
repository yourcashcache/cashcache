import React, { useCallback, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { Slot, useRouter, useSegments, type Href } from 'expo-router';
import { MobileHeader } from '@/components/MobileHeader';
import { NavDrawer, type NavRouteKey } from '@/components/NavDrawer';
import { useAuth } from '@/context/AuthContext';

const ROUTE_TITLES: Record<NavRouteKey, string> = {
  index: '',
  networth: 'Net Worth',
  reports: 'Reports',
  budgets: 'Budgets',
  transactions: 'Transactions',
  recurring: 'Recurring',
  accounts: 'Accounts',
  assets: 'Assets',
  investments: 'Investments',
  goals: 'Goals',
  connections: 'Connections',
  rules: 'Rules',
  settings: 'Settings',
};

const ROUTE_HREFS: Record<NavRouteKey, string> = {
  index: '/(tabs)',
  networth: '/(tabs)/networth',
  reports: '/(tabs)/reports',
  budgets: '/(tabs)/budgets',
  transactions: '/(tabs)/transactions',
  recurring: '/(tabs)/recurring',
  accounts: '/(tabs)/accounts',
  assets: '/(tabs)/assets',
  investments: '/(tabs)/investments',
  goals: '/(tabs)/goals',
  connections: '/(tabs)/connections',
  rules: '/(tabs)/rules',
  settings: '/(tabs)/settings',
};

function resolveActiveKey(segments: readonly string[]): NavRouteKey {
  const seg = segments[1];
  if (
    seg === 'networth' ||
    seg === 'reports' ||
    seg === 'budgets' ||
    seg === 'transactions' ||
    seg === 'recurring' ||
    seg === 'accounts' ||
    seg === 'assets' ||
    seg === 'investments' ||
    seg === 'goals' ||
    seg === 'connections' ||
    seg === 'rules' ||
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
