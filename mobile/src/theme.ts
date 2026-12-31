export type ThemeMode = 'dark' | 'light';

export interface ThemeColors {
  mode: ThemeMode;
  bg: string;
  bgElevated: string;
  surface: string;
  surfaceAlt: string;
  border: string;
  borderSubtle: string;
  text: string;
  textMuted: string;
  textSubtle: string;
  primary: string;
  primaryBright: string;
  primaryMuted: string;
  danger: string;
  dangerMuted: string;
  warning: string;
  warningMuted: string;
  info: string;
  infoMuted: string;
  accent: string;
  accentMuted: string;
  tabBarBg: string;
  tabBarBorder: string;
  overlay: string;
  inputBg: string;
  cardShadow: string;
}

export const darkColors: ThemeColors = {
  mode: 'dark',
  bg: '#0F172A',
  bgElevated: '#111C33',
  surface: '#1E293B',
  surfaceAlt: '#0B1120',
  border: '#334155',
  borderSubtle: '#283548',
  text: '#F8FAFC',
  textMuted: '#94A3B8',
  textSubtle: '#64748B',
  primary: '#10B981',
  primaryBright: '#34D399',
  primaryMuted: 'rgba(16, 185, 129, 0.16)',
  danger: '#F43F5E',
  dangerMuted: 'rgba(244, 63, 94, 0.16)',
  warning: '#F59E0B',
  warningMuted: 'rgba(245, 158, 11, 0.16)',
  info: '#38BDF8',
  infoMuted: 'rgba(56, 189, 248, 0.16)',
  accent: '#818CF8',
  accentMuted: 'rgba(129, 140, 248, 0.16)',
  tabBarBg: '#0B1120',
  tabBarBorder: '#1E293B',
  overlay: 'rgba(2, 6, 23, 0.72)',
  inputBg: '#0F172A',
  cardShadow: '#020617',
};

export const lightColors: ThemeColors = {
  mode: 'light',
  bg: '#F1F5F9',
  bgElevated: '#F8FAFC',
  surface: '#FFFFFF',
  surfaceAlt: '#E2E8F0',
  border: '#CBD5E1',
  borderSubtle: '#E2E8F0',
  text: '#0F172A',
  textMuted: '#475569',
  textSubtle: '#64748B',
  primary: '#059669',
  primaryBright: '#047857',
  primaryMuted: 'rgba(5, 150, 105, 0.12)',
  danger: '#E11D48',
  dangerMuted: 'rgba(225, 29, 72, 0.12)',
  warning: '#D97706',
  warningMuted: 'rgba(217, 119, 6, 0.12)',
  info: '#0284C7',
  infoMuted: 'rgba(2, 132, 199, 0.12)',
  accent: '#4F46E5',
  accentMuted: 'rgba(79, 70, 229, 0.12)',
  tabBarBg: '#FFFFFF',
  tabBarBorder: '#E2E8F0',
  overlay: 'rgba(15, 23, 42, 0.5)',
  inputBg: '#F8FAFC',
  cardShadow: '#94A3B8',
};

export const spacing = {
  xs: 4,
  sm: 8,
  md: 12,
  lg: 16,
  xl: 20,
  xxl: 24,
  xxxl: 32,
} as const;

export const radius = {
  sm: 8,
  md: 12,
  lg: 16,
  xl: 20,
  full: 999,
} as const;

export const typography = {
  hero: { fontSize: 32, fontWeight: '700' as const, letterSpacing: -0.8 },
  title: { fontSize: 22, fontWeight: '700' as const, letterSpacing: -0.4 },
  heading: { fontSize: 17, fontWeight: '600' as const, letterSpacing: -0.2 },
  body: { fontSize: 15, fontWeight: '400' as const },
  bodyMedium: { fontSize: 15, fontWeight: '500' as const },
  bodyBold: { fontSize: 15, fontWeight: '600' as const },
  caption: { fontSize: 13, fontWeight: '400' as const },
  captionBold: { fontSize: 13, fontWeight: '600' as const },
  micro: { fontSize: 11, fontWeight: '600' as const, letterSpacing: 0.4 },
} as const;

export const tabularNums = { fontVariant: ['tabular-nums' as const] };

export function getThemeColors(mode: ThemeMode): ThemeColors {
  return mode === 'light' ? lightColors : darkColors;
}
