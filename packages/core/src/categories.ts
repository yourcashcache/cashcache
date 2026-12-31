import type { Category, CategoryGroup } from './types';

export interface CategoryPackItem {
  name: string;
  color: string;
  rollover_enabled?: boolean;
}

export interface CategoryPack {
  id: string;
  title: string;
  description: string;
  defaultGroupName: string;
  defaultGroupKind: 'expense';
  items: CategoryPackItem[];
}

export const CATEGORY_PACKS: CategoryPack[] = [
  {
    id: 'family',
    title: 'Family & Kids',
    description: 'Daycare, tuition, activities, and baby supplies.',
    defaultGroupName: 'Family & Kids',
    defaultGroupKind: 'expense',
    items: [
      { name: 'Childcare', color: '#ec4899' },
      { name: 'Education', color: '#6366f1' },
      { name: 'Kids Activities', color: '#f59e0b', rollover_enabled: true },
      { name: 'Baby & Supplies', color: '#fb7185', rollover_enabled: true },
    ],
  },
  {
    id: 'household',
    title: 'Home & Everyday',
    description: 'Repairs, pets, personal care, and gym/fitness.',
    defaultGroupName: 'Household',
    defaultGroupKind: 'expense',
    items: [
      { name: 'Home Maintenance', color: '#0ea5e9', rollover_enabled: true },
      { name: 'Pets', color: '#14b8a6', rollover_enabled: true },
      { name: 'Personal Care', color: '#a855f7', rollover_enabled: true },
      { name: 'Fitness', color: '#10b981' },
    ],
  },
  {
    id: 'giving_tax',
    title: 'Giving & Taxes',
    description: 'Charitable donations, gifts, tax payments, and advisors.',
    defaultGroupName: 'Financial & Giving',
    defaultGroupKind: 'expense',
    items: [
      { name: 'Gifts & Charity', color: '#f43f5e', rollover_enabled: true },
      { name: 'Taxes', color: '#64748b' },
      { name: 'Professional Services', color: '#3b82f6' },
    ],
  },
];

export function existingCategoryNamesSet(groups: CategoryGroup[]): Set<string> {
  const out = new Set<string>();
  for (const g of groups) {
    for (const c of g.categories) {
      out.add(c.name.trim().toLowerCase());
    }
  }
  return out;
}

export interface CategoryPackApi {
  createCategoryGroup(body: { name: string; kind: 'income' | 'expense' | 'transfer' }): Promise<CategoryGroup>;
  createCategory(body: {
    group_id: string;
    name: string;
    color?: string;
    rollover_enabled?: boolean;
  }): Promise<Category>;
}

export async function applyCategoryPack(
  api: CategoryPackApi,
  pack: CategoryPack,
  existingGroups: CategoryGroup[],
  selectedNames?: string[]
): Promise<{ groupId: string; createdCount: number; skippedCount: number }> {
  const existingNames = existingCategoryNamesSet(existingGroups);
  const selectedSet = selectedNames
    ? new Set(selectedNames.map((n) => n.trim().toLowerCase()))
    : null;

  const toCreate = pack.items.filter((item) => {
    const key = item.name.trim().toLowerCase();
    if (selectedSet && !selectedSet.has(key)) return false;
    return !existingNames.has(key);
  });

  let skippedCount = 0;
  for (const item of pack.items) {
    const key = item.name.trim().toLowerCase();
    if (selectedSet && !selectedSet.has(key)) continue;
    if (existingNames.has(key)) skippedCount++;
  }

  let group = existingGroups.find(
    (g) => g.name.trim().toLowerCase() === pack.defaultGroupName.trim().toLowerCase()
  );
  if (toCreate.length === 0) {
    return { groupId: group?.id ?? '', createdCount: 0, skippedCount };
  }

  if (!group) {
    group = await api.createCategoryGroup({
      name: pack.defaultGroupName,
      kind: pack.defaultGroupKind,
    });
  }

  let createdCount = 0;
  for (const item of toCreate) {
    try {
      await api.createCategory({
        group_id: group.id,
        name: item.name,
        color: item.color,
        rollover_enabled: Boolean(item.rollover_enabled),
      });
      createdCount++;
    } catch (err) {
      const status = (err as { status?: number })?.status;
      if (status === 409) {
        skippedCount++;
        continue;
      }
      throw err;
    }
  }

  return { groupId: group.id, createdCount, skippedCount };
}
