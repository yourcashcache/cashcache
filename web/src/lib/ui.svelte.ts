export type ThemeMode = 'dark' | 'light' | 'system';

export interface ToastItem {
  id: number;
  kind: 'success' | 'error' | 'info';
  message: string;
  actionLabel?: string;
  onAction?: () => void;
}

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
}

export interface ConfirmState {
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel: string;
  destructive: boolean;
  resolve: (ok: boolean) => void;
}

function readStoredTheme(): ThemeMode {
  try {
    const v = localStorage.getItem('money.theme');
    if (v === 'light' || v === 'dark' || v === 'system') return v;
  } catch {
    // ignore
  }
  return 'dark';
}

function resolveTheme(mode: ThemeMode): 'dark' | 'light' {
  if (mode === 'system') {
    if (typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches) {
      return 'dark';
    }
    return 'light';
  }
  return mode;
}

function applyThemeToDOM(resolved: 'dark' | 'light') {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  root.classList.remove('dark', 'light');
  root.classList.add(resolved);
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute('content', resolved === 'light' ? '#f1f5f9' : '#0f172a');
  }
}

function readStoredPrivacy(): boolean {
  try {
    return localStorage.getItem('money.privacyMask') === '1';
  } catch {
    return false;
  }
}

function readStoredSidebarCollapsed(): boolean {
  try {
    return localStorage.getItem('money.sidebarCollapsed') === '1';
  } catch {
    return false;
  }
}

const initialThemeMode: ThemeMode = typeof window !== 'undefined' ? readStoredTheme() : 'dark';
let themeMode = $state<ThemeMode>(initialThemeMode);
let resolvedTheme = $state<'dark' | 'light'>(
  typeof window !== 'undefined' ? resolveTheme(initialThemeMode) : 'dark'
);
let privacyMask = $state<boolean>(typeof window !== 'undefined' ? readStoredPrivacy() : false);
let sidebarCollapsed = $state<boolean>(
  typeof window !== 'undefined' ? readStoredSidebarCollapsed() : false
);
let toasts = $state<ToastItem[]>([]);
let confirmState = $state<ConfirmState | null>(null);
let badges = $state<{ uncategorized: number; unhealthyConnections: number }>({
  uncategorized: 0,
  unhealthyConnections: 0
});
let commandPaletteOpen = $state(false);
let quickAddOpen = $state(false);
let dataVersion = $state(0);

let nextToastID = 1;
const toastTimers = new Map<number, ReturnType<typeof setTimeout>>();

function pushToast(
  kind: ToastItem['kind'],
  message: string,
  opts?: { actionLabel?: string; onAction?: () => void; durationMs?: number }
): number {
  const id = nextToastID++;
  const item: ToastItem = {
    id,
    kind,
    message,
    actionLabel: opts?.actionLabel,
    onAction: opts?.onAction
  };
  toasts = [...toasts.slice(-4), item];
  const ms = opts?.durationMs ?? (opts?.actionLabel ? 7000 : 4500);
  const timer = setTimeout(() => {
    dismissToast(id);
  }, ms);
  toastTimers.set(id, timer);
  return id;
}

function dismissToast(id: number) {
  const timer = toastTimers.get(id);
  if (timer) {
    clearTimeout(timer);
    toastTimers.delete(id);
  }
  toasts = toasts.filter((t) => t.id !== id);
}

function clearToasts() {
  for (const timer of toastTimers.values()) {
    clearTimeout(timer);
  }
  toastTimers.clear();
  toasts = [];
}

function setTheme(mode: ThemeMode) {
  themeMode = mode;
  resolvedTheme = resolveTheme(mode);
  try {
    localStorage.setItem('money.theme', mode);
  } catch {
    // ignore
  }
  applyThemeToDOM(resolvedTheme);
}

function cycleTheme() {
  const next: ThemeMode = themeMode === 'dark' ? 'light' : themeMode === 'light' ? 'system' : 'dark';
  setTheme(next);
}

function initThemeListener(): () => void {
  resolvedTheme = resolveTheme(themeMode);
  applyThemeToDOM(resolvedTheme);
  if (typeof window === 'undefined') return () => {};
  const mq = window.matchMedia('(prefers-color-scheme: dark)');
  const onChange = () => {
    if (themeMode === 'system') {
      resolvedTheme = mq.matches ? 'dark' : 'light';
      applyThemeToDOM(resolvedTheme);
    }
  };
  mq.addEventListener('change', onChange);
  return () => mq.removeEventListener('change', onChange);
}

function setPrivacyMask(v: boolean) {
  privacyMask = v;
  try {
    localStorage.setItem('money.privacyMask', v ? '1' : '0');
  } catch {
    // ignore
  }
}

function togglePrivacyMask(): boolean {
  setPrivacyMask(!privacyMask);
  return privacyMask;
}

function setSidebarCollapsed(v: boolean) {
  sidebarCollapsed = v;
  try {
    localStorage.setItem('money.sidebarCollapsed', v ? '1' : '0');
  } catch {
    // ignore
  }
}

function toggleSidebarCollapsed(): boolean {
  setSidebarCollapsed(!sidebarCollapsed);
  return sidebarCollapsed;
}

function confirmDialog(opts: ConfirmOptions): Promise<boolean> {
  if (confirmState) {
    confirmState.resolve(false);
  }
  return new Promise<boolean>((resolve) => {
    confirmState = {
      title: opts.title,
      message: opts.message,
      confirmLabel: opts.confirmLabel ?? 'Confirm',
      cancelLabel: opts.cancelLabel ?? 'Cancel',
      destructive: opts.destructive ?? false,
      resolve
    };
  });
}

function resolveConfirm(ok: boolean) {
  const cur = confirmState;
  confirmState = null;
  cur?.resolve(ok);
}

function setBadges(partial: Partial<{ uncategorized: number; unhealthyConnections: number }>) {
  badges = { ...badges, ...partial };
}

function bumpDataVersion() {
  dataVersion++;
}

export const ui = {
  get themeMode() {
    return themeMode;
  },
  get resolvedTheme() {
    return resolvedTheme;
  },
  get privacyMask() {
    return privacyMask;
  },
  get sidebarCollapsed() {
    return sidebarCollapsed;
  },
  get toasts() {
    return toasts;
  },
  get confirmState() {
    return confirmState;
  },
  get badges() {
    return badges;
  },
  get commandPaletteOpen() {
    return commandPaletteOpen;
  },
  set commandPaletteOpen(v: boolean) {
    commandPaletteOpen = v;
  },
  get quickAddOpen() {
    return quickAddOpen;
  },
  set quickAddOpen(v: boolean) {
    quickAddOpen = v;
  },
  get dataVersion() {
    return dataVersion;
  },
  setTheme,
  cycleTheme,
  initThemeListener,
  setPrivacyMask,
  togglePrivacyMask,
  setSidebarCollapsed,
  toggleSidebarCollapsed,
  dismissToast,
  clearToasts,
  confirmDialog,
  resolveConfirm,
  setBadges,
  bumpDataVersion,
  toast: {
    success: (message: string, opts?: { actionLabel?: string; onAction?: () => void; durationMs?: number }) =>
      pushToast('success', message, opts),
    error: (message: string, opts?: { actionLabel?: string; onAction?: () => void; durationMs?: number }) =>
      pushToast('error', message, opts),
    info: (message: string, opts?: { actionLabel?: string; onAction?: () => void; durationMs?: number }) =>
      pushToast('info', message, opts)
  }
};
