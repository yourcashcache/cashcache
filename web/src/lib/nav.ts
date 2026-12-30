import {
  BarChart3,
  CalendarClock,
  CreditCard,
  LayoutDashboard,
  LineChart,
  Link2,
  PieChart,
  Receipt,
  Settings as SettingsIcon,
  Sparkles,
  Target,
  TrendingUp
} from 'lucide-svelte';

export interface NavItem {
  id: string;
  label: string;
  icon: typeof LayoutDashboard;
}

export interface NavGroup {
  label: string;
  items: NavItem[];
}

export const navGroups: NavGroup[] = [
  {
    label: 'Overview',
    items: [
      { id: 'dashboard', label: 'Dashboard', icon: LayoutDashboard },
      { id: 'networth', label: 'Net Worth', icon: LineChart },
      { id: 'reports', label: 'Reports', icon: BarChart3 }
    ]
  },
  {
    label: 'Day-to-Day',
    items: [
      { id: 'budgets', label: 'Budgets', icon: PieChart },
      { id: 'transactions', label: 'Transactions', icon: Receipt },
      { id: 'recurring', label: 'Recurring', icon: CalendarClock }
    ]
  },
  {
    label: 'Wealth',
    items: [
      { id: 'accounts', label: 'Accounts', icon: CreditCard },
      { id: 'investments', label: 'Investments', icon: TrendingUp },
      { id: 'goals', label: 'Goals & Planning', icon: Target }
    ]
  },
  {
    label: 'System',
    items: [
      { id: 'connections', label: 'Connections', icon: Link2 },
      { id: 'rules', label: 'Rules & Tags', icon: Sparkles },
      { id: 'settings', label: 'Settings', icon: SettingsIcon }
    ]
  }
];

export const TAB_TO_PATH: Record<string, string> = {
  dashboard: '/',
  budgets: '/budgets',
  transactions: '/transactions',
  networth: '/net-worth',
  reports: '/reports',
  investments: '/investments',
  accounts: '/accounts',
  goals: '/goals',
  recurring: '/recurring',
  connections: '/connections',
  rules: '/rules',
  settings: '/settings'
};

export const PATH_TO_TAB: Record<string, string> = {
  '/': 'dashboard',
  '/dashboard': 'dashboard',
  '/budgets': 'budgets',
  '/transactions': 'transactions',
  '/net-worth': 'networth',
  '/networth': 'networth',
  '/reports': 'reports',
  '/investments': 'investments',
  '/accounts': 'accounts',
  '/goals': 'goals',
  '/recurring': 'recurring',
  '/connections': 'connections',
  '/rules': 'rules',
  '/settings': 'settings',
  '/more': 'dashboard'
};

export const TAB_TITLES: Record<string, string> = {
  dashboard: 'Money — Dashboard',
  budgets: 'Money — Budgets',
  transactions: 'Money — Transactions',
  networth: 'Money — Net Worth',
  reports: 'Money — Reports',
  investments: 'Money — Investments',
  accounts: 'Money — Accounts',
  goals: 'Money — Goals & Planning',
  recurring: 'Money — Recurring',
  connections: 'Money — Connections',
  rules: 'Money — Rules & Tags',
  settings: 'Money — Settings'
};

export const TAB_SHORT_LABELS: Record<string, string> = {
  dashboard: 'Home',
  budgets: 'Budgets',
  transactions: 'Transactions',
  networth: 'Net Worth',
  reports: 'Reports',
  investments: 'Investments',
  accounts: 'Accounts',
  goals: 'Goals',
  recurring: 'Recurring',
  connections: 'Connections',
  rules: 'Rules',
  settings: 'Settings'
};

export const TAB_GROUP_LABELS: Record<string, string> = {
  networth: 'Overview',
  reports: 'Overview',
  budgets: 'Day-to-Day',
  transactions: 'Day-to-Day',
  recurring: 'Day-to-Day',
  accounts: 'Wealth',
  investments: 'Wealth',
  goals: 'Wealth',
  connections: 'System',
  rules: 'System',
  settings: 'System'
};
