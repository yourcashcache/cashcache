const DISMISSED_MISSING_KEY = 'money.dismissedMissingInfo';

export function readDismissedMissing(): string[] {
  try {
    const raw = sessionStorage.getItem(DISMISSED_MISSING_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}

export function dismissMissingItem(current: string[], id: string): string[] {
  if (current.includes(id)) return current;
  const next = [...current, id];
  try {
    sessionStorage.setItem(DISMISSED_MISSING_KEY, JSON.stringify(next));
  } catch {
    // ignore storage errors
  }
  return next;
}

export function clearDismissedMissing(): void {
  try {
    sessionStorage.removeItem(DISMISSED_MISSING_KEY);
  } catch {
    // ignore storage errors
  }
}
