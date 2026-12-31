import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  Pencil,
  Play,
  Plus,
  Sparkles,
  Tag as TagIcon,
  Trash2,
  X,
} from 'lucide-react-native';
import type {
  Account,
  Category,
  CategoryGroup,
  Rule,
  RuleApplyResult,
  RuleCondition,
  Tag,
} from '@cashcache/core';
import { formatMoney, safeHexColor } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

type SubTab = 'rules' | 'tags';
type CondField = RuleCondition['field'];
type CondOp = RuleCondition['op'];

const FIELD_OPTIONS: { value: CondField; label: string }[] = [
  { value: 'description', label: 'Description' },
  { value: 'merchant', label: 'Merchant' },
  { value: 'amount_cents', label: 'Amount (¢)' },
  { value: 'type', label: 'Type' },
  { value: 'account_id', label: 'Account' },
];

const TEXT_OPS: { value: CondOp; label: string }[] = [
  { value: 'contains', label: 'Contains' },
  { value: 'equals', label: 'Equals' },
  { value: 'starts_with', label: 'Starts with' },
  { value: 'regex', label: 'Regex' },
];

const NUM_OPS: { value: CondOp; label: string }[] = [
  { value: 'equals', label: '=' },
  { value: 'gt', label: '>' },
  { value: 'gte', label: '>=' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '<=' },
];

const EQ_OPS: { value: CondOp; label: string }[] = [{ value: 'equals', label: 'Equals' }];

const TXN_TYPES = ['expense', 'income', 'transfer', 'investment'] as const;

const TAG_PALETTE = [
  '#0EA5E9',
  '#10B981',
  '#8B5CF6',
  '#F59E0B',
  '#F43F5E',
  '#EC4899',
  '#14B8A6',
  '#6366F1',
  '#64748B',
];

function opsForField(field: CondField): { value: CondOp; label: string }[] {
  if (field === 'amount_cents') return NUM_OPS;
  if (field === 'account_id' || field === 'type') return EQ_OPS;
  return TEXT_OPS;
}

function defaultOpForField(field: CondField): CondOp {
  if (field === 'description' || field === 'merchant') return 'contains';
  return 'equals';
}

export default function RulesScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [subTab, setSubTab] = useState<SubTab>('rules');
  const [rules, setRules] = useState<Rule[]>([]);
  const [groups, setGroups] = useState<CategoryGroup[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [runningKey, setRunningKey] = useState<string | null>(null);

  // Rule modal state
  const [showRuleModal, setShowRuleModal] = useState(false);
  const [editingRule, setEditingRule] = useState<Rule | null>(null);
  const [ruleName, setRuleName] = useState('');
  const [rulePriority, setRulePriority] = useState('100');
  const [matchMode, setMatchMode] = useState<'all' | 'any'>('all');
  const [criteria, setCriteria] = useState<RuleCondition[]>([
    { field: 'description', op: 'contains', value: '' },
  ]);
  const [actCategoryId, setActCategoryId] = useState('');
  const [actDisplayName, setActDisplayName] = useState('');
  const [actSetType, setActSetType] = useState('');
  const [actTagIds, setActTagIds] = useState<string[]>([]);
  const [actExcludeBudget, setActExcludeBudget] = useState(false);
  const [showCategoryPicker, setShowCategoryPicker] = useState(false);
  const [savingRule, setSavingRule] = useState(false);
  const [modalError, setModalError] = useState<string | null>(null);

  // Dry-run results modal
  const [previewResult, setPreviewResult] = useState<RuleApplyResult | null>(null);
  const [previewRuleId, setPreviewRuleId] = useState<string | undefined>(undefined);
  const [applyingPreview, setApplyingPreview] = useState(false);

  // Tags form state
  const [newTagName, setNewTagName] = useState('');
  const [newTagColor, setNewTagColor] = useState(TAG_PALETTE[0]);
  const [creatingTag, setCreatingTag] = useState(false);

  const load = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setError(null);
      try {
        const [rRes, cRes, tRes, aRes] = await Promise.all([
          api.listRules(),
          api.listCategories(),
          api.listTags(),
          api.listAccounts(),
        ]);
        setRules(rRes.rules ?? []);
        setGroups(cRes.groups ?? []);
        setTags(tRes.tags ?? []);
        setAccounts(aRes.accounts ?? []);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Failed to load rules and tags.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api]
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  const flatCategories = useMemo(() => {
    const out: { group: string; cat: Category }[] = [];
    for (const g of groups) {
      for (const c of g.categories ?? []) {
        if (!c.is_archived) out.push({ group: g.name, cat: c });
      }
    }
    return out;
  }, [groups]);

  const categoryMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const item of flatCategories) m.set(item.cat.id, item.cat.name);
    for (const g of groups) {
      for (const c of g.categories ?? []) m.set(c.id, c.name);
    }
    return m;
  }, [flatCategories, groups]);

  const tagMap = useMemo(() => {
    const m = new Map<string, Tag>();
    for (const t of tags) m.set(t.id, t);
    return m;
  }, [tags]);

  const accountMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const a of accounts) m.set(a.id, a.custom_name || a.name);
    return m;
  }, [accounts]);

  const formatCondition = (c: RuleCondition): string => {
    if (c.field === 'account_id') {
      return `account = "${accountMap.get(c.value) || c.value}"`;
    }
    if (c.field === 'amount_cents') {
      const cents = Number(c.value);
      const disp = Number.isFinite(cents) ? formatMoney(cents, 'USD', { masked: privacyMask }) : c.value;
      return `amount ${c.op} ${disp}`;
    }
    return `${c.field} ${c.op} "${c.value}"`;
  };

  const formatActionsSummary = (rule: Rule): string[] => {
    const parts: string[] = [];
    if (rule.actions.set_category_id) {
      parts.push(`Category: ${categoryMap.get(rule.actions.set_category_id) || 'Unknown'}`);
    }
    if (rule.actions.set_display_name) {
      parts.push(`Rename: "${rule.actions.set_display_name}"`);
    }
    if (rule.actions.set_type) {
      parts.push(`Type: ${rule.actions.set_type}`);
    }
    if (rule.actions.add_tag_ids && rule.actions.add_tag_ids.length > 0) {
      const names = rule.actions.add_tag_ids
        .map((id) => tagMap.get(id)?.name)
        .filter(Boolean)
        .map((n) => `#${n}`);
      if (names.length > 0) parts.push(`Tags: ${names.join(', ')}`);
    }
    if (rule.actions.set_excluded_from_budget) {
      parts.push('Exclude from budget');
    }
    return parts;
  };

  const openCreateRule = () => {
    setEditingRule(null);
    setRuleName('');
    setRulePriority('100');
    setMatchMode('all');
    setCriteria([{ field: 'description', op: 'contains', value: '' }]);
    setActCategoryId('');
    setActDisplayName('');
    setActSetType('');
    setActTagIds([]);
    setActExcludeBudget(false);
    setShowCategoryPicker(false);
    setModalError(null);
    setShowRuleModal(true);
  };

  const openEditRule = (rule: Rule) => {
    setEditingRule(rule);
    setRuleName(rule.name);
    setRulePriority(String(rule.priority));
    setMatchMode(rule.conditions.match_mode === 'any' ? 'any' : 'all');
    setCriteria(
      rule.conditions.criteria.length > 0
        ? rule.conditions.criteria.map((c) => ({ ...c }))
        : [{ field: 'description', op: 'contains', value: '' }]
    );
    setActCategoryId(rule.actions.set_category_id ?? '');
    setActDisplayName(rule.actions.set_display_name ?? '');
    setActSetType(rule.actions.set_type ?? '');
    setActTagIds(rule.actions.add_tag_ids ? [...rule.actions.add_tag_ids] : []);
    setActExcludeBudget(Boolean(rule.actions.set_excluded_from_budget));
    setShowCategoryPicker(false);
    setModalError(null);
    setShowRuleModal(true);
  };

  const closeRuleModal = () => {
    if (savingRule) return;
    setShowRuleModal(false);
  };

  const updateCriterion = (idx: number, patch: Partial<RuleCondition>) => {
    setCriteria((prev) =>
      prev.map((row, i) => {
        if (i !== idx) return row;
        const next: RuleCondition = { ...row, ...patch };
        if (patch.field && patch.field !== row.field) {
          next.op = defaultOpForField(patch.field);
          next.value =
            patch.field === 'type'
              ? 'expense'
              : patch.field === 'account_id'
                ? (accounts[0]?.id ?? '')
                : '';
        }
        return next;
      })
    );
  };

  const addCriterion = () => {
    setCriteria((prev) => [...prev, { field: 'description', op: 'contains', value: '' }]);
  };

  const removeCriterion = (idx: number) => {
    setCriteria((prev) => (prev.length <= 1 ? prev : prev.filter((_, i) => i !== idx)));
  };

  const toggleActionTag = (tagId: string) => {
    setActTagIds((prev) =>
      prev.includes(tagId) ? prev.filter((id) => id !== tagId) : [...prev, tagId]
    );
  };

  const handleSaveRule = async () => {
    const trimmedName = ruleName.trim();
    if (!trimmedName) {
      setModalError('Rule name is required.');
      return;
    }
    const prioNum = Number(rulePriority);
    if (!Number.isFinite(prioNum)) {
      setModalError('Priority must be a valid number.');
      return;
    }
    const cleanCriteria = criteria.map((c) => ({ ...c, value: c.value.trim() }));
    if (cleanCriteria.some((c) => !c.value)) {
      setModalError('Every condition row needs a match value.');
      return;
    }
    if (
      cleanCriteria.some(
        (c) => c.field === 'amount_cents' && !Number.isFinite(Number(c.value))
      )
    ) {
      setModalError('Amount condition values must be numeric cents (e.g. 5000 for $50).');
      return;
    }

    const payload = {
      name: trimmedName,
      priority: Math.round(prioNum),
      conditions: {
        match_mode: matchMode,
        criteria: cleanCriteria,
      },
      actions: {
        set_display_name: actDisplayName.trim() || null,
        set_category_id: actCategoryId || null,
        set_type: actSetType || null,
        add_tag_ids: actTagIds,
        set_excluded_from_budget: actExcludeBudget ? true : null,
      },
      is_enabled: editingRule ? editingRule.is_enabled : true,
    };

    setSavingRule(true);
    setModalError(null);
    setNotice(null);
    try {
      if (editingRule) {
        await api.updateRule(editingRule.id, payload);
        setNotice(`Updated rule "${trimmedName}".`);
      } else {
        await api.createRule(payload);
        setNotice(`Created rule "${trimmedName}".`);
      }
      setShowRuleModal(false);
      await load(true);
    } catch (e) {
      setModalError(e instanceof Error ? e.message : 'Failed to save rule.');
    } finally {
      setSavingRule(false);
    }
  };

  const handleToggleRule = async (rule: Rule, next: boolean) => {
    setError(null);
    try {
      await api.updateRule(rule.id, { is_enabled: next });
      setRules((prev) => prev.map((r) => (r.id === rule.id ? { ...r, is_enabled: next } : r)));
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to update rule.');
    }
  };

  const handleDeleteRule = (rule: Rule) => {
    Alert.alert('Delete Rule', `Delete rule "${rule.name}"?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: async () => {
          setError(null);
          setNotice(null);
          try {
            await api.deleteRule(rule.id);
            setRules((prev) => prev.filter((r) => r.id !== rule.id));
            setNotice(`Deleted rule "${rule.name}".`);
          } catch (e) {
            setError(e instanceof Error ? e.message : 'Failed to delete rule.');
          }
        },
      },
    ]);
  };

  const handleRunRules = async (ruleId: string | undefined, dryRun: boolean) => {
    const key = `${ruleId ?? 'all'}:${dryRun ? 'dry' : 'apply'}`;
    setRunningKey(key);
    setError(null);
    setNotice(null);
    try {
      const res = await api.applyRules({
        rule_id: ruleId,
        dry_run: dryRun,
        overwrite_existing: false,
      });
      if (dryRun) {
        setPreviewRuleId(ruleId);
        setPreviewResult(res);
      } else {
        setNotice(
          `Applied rules to ${res.applied_count} transaction${res.applied_count === 1 ? '' : 's'} (${res.matched_count} matched of ${res.scanned_count} scanned).`
        );
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed running rules.');
    } finally {
      setRunningKey(null);
    }
  };

  const handleApplyFromPreview = async () => {
    setApplyingPreview(true);
    setError(null);
    setNotice(null);
    try {
      const res = await api.applyRules({
        rule_id: previewRuleId,
        dry_run: false,
        overwrite_existing: false,
      });
      setPreviewResult(null);
      setPreviewRuleId(undefined);
      setNotice(
        `Applied rules to ${res.applied_count} transaction${res.applied_count === 1 ? '' : 's'} (${res.matched_count} matched of ${res.scanned_count} scanned).`
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed applying rules.');
    } finally {
      setApplyingPreview(false);
    }
  };

  const handleCreateTag = async () => {
    const name = newTagName.trim();
    if (!name) return;
    setCreatingTag(true);
    setError(null);
    setNotice(null);
    try {
      await api.createTag(name, newTagColor);
      setNewTagName('');
      setNotice(`Created tag "#${name}".`);
      await load(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to create tag.');
    } finally {
      setCreatingTag(false);
    }
  };

  const handleDeleteTag = (tag: Tag) => {
    Alert.alert('Delete Tag', `Delete tag "#${tag.name}"?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: async () => {
          setError(null);
          setNotice(null);
          try {
            await api.deleteTag(tag.id);
            setTags((prev) => prev.filter((t) => t.id !== tag.id));
            setNotice(`Deleted tag "#${tag.name}".`);
          } catch (e) {
            setError(e instanceof Error ? e.message : 'Failed to delete tag.');
          }
        },
      },
    ]);
  };

  const selectedCategoryLabel = actCategoryId
    ? categoryMap.get(actCategoryId) || 'Selected Category'
    : 'None';

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      <ScrollView
        style={styles.container}
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
        ]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void load(true)}
            tintColor={colors.primaryBright}
          />
        }
      >
        {/* Sub-tabs */}
        <View
          style={[
            styles.subTabBar,
            { backgroundColor: colors.surface, borderColor: colors.border },
          ]}
        >
          <Pressable
            onPress={() => setSubTab('rules')}
            style={[
              styles.subTabBtn,
              subTab === 'rules' && { backgroundColor: colors.primary },
            ]}
          >
            <Text
              style={[
                styles.captionBold,
                { color: subTab === 'rules' ? '#FFFFFF' : colors.textMuted },
              ]}
            >
              Rules ({rules.length})
            </Text>
          </Pressable>
          <Pressable
            onPress={() => setSubTab('tags')}
            style={[
              styles.subTabBtn,
              subTab === 'tags' && { backgroundColor: colors.primary },
            ]}
          >
            <Text
              style={[
                styles.captionBold,
                { color: subTab === 'tags' ? '#FFFFFF' : colors.textMuted },
              ]}
            >
              Tags ({tags.length})
            </Text>
          </Pressable>
        </View>

        {/* Feedback banners */}
        {error ? (
          <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
            <AlertTriangle size={15} color={colors.danger} />
            <Text style={[styles.caption, { color: colors.danger, flex: 1, minWidth: 0 }]}>
              {error}
            </Text>
          </View>
        ) : null}
        {notice ? (
          <View style={[styles.feedbackBox, { backgroundColor: colors.primaryMuted }]}>
            <CheckCircle2 size={15} color={colors.primaryBright} />
            <Text style={[styles.caption, { color: colors.primaryBright, flex: 1, minWidth: 0 }]}>
              {notice}
            </Text>
          </View>
        ) : null}

        {loading && rules.length === 0 && tags.length === 0 ? (
          <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 40 }} />
        ) : subTab === 'rules' ? (
          <>
            {/* Top actions */}
            <View style={styles.headerRow}>
              <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                Auto-Categorization
              </Text>
              <Pressable
                onPress={openCreateRule}
                style={[styles.headerAddBtn, { backgroundColor: colors.primary }]}
              >
                <Plus size={15} color="#FFFFFF" />
                <Text style={styles.headerAddText}>Add Rule</Text>
              </Pressable>
            </View>

            <View style={styles.bulkActionRow}>
              <Pressable
                disabled={runningKey !== null}
                onPress={() => void handleRunRules(undefined, true)}
                style={[
                  styles.bulkBtn,
                  { backgroundColor: colors.surface, borderColor: colors.border },
                ]}
              >
                {runningKey === 'all:dry' ? (
                  <ActivityIndicator size="small" color={colors.info} />
                ) : (
                  <Sparkles size={14} color={colors.info} />
                )}
                <Text style={[styles.captionBold, { color: colors.text }]}>Preview All</Text>
              </Pressable>
              <Pressable
                disabled={runningKey !== null}
                onPress={() => void handleRunRules(undefined, false)}
                style={[
                  styles.bulkBtn,
                  { backgroundColor: colors.primaryMuted, borderColor: colors.primary },
                ]}
              >
                {runningKey === 'all:apply' ? (
                  <ActivityIndicator size="small" color={colors.primaryBright} />
                ) : (
                  <Play size={14} color={colors.primaryBright} />
                )}
                <Text style={[styles.captionBold, { color: colors.primaryBright }]}>Apply All</Text>
              </Pressable>
            </View>

            {rules.length === 0 ? (
              <View
                style={[
                  styles.emptyCard,
                  { backgroundColor: colors.surface, borderColor: colors.border },
                ]}
              >
                <Sparkles size={28} color={colors.textSubtle} />
                <Text style={[styles.bodyMed, { color: colors.text, marginTop: spacing.sm }]}>
                  No rules configured
                </Text>
                <Text
                  style={[
                    styles.caption,
                    { color: colors.textMuted, textAlign: 'center', marginTop: 4 },
                  ]}
                >
                  Create a rule to automatically rename, categorize, tag, or exclude matching
                  transactions.
                </Text>
              </View>
            ) : (
              rules.map((rule) => {
                const actionParts = formatActionsSummary(rule);
                return (
                  <View
                    key={rule.id}
                    style={[
                      styles.card,
                      {
                        backgroundColor: colors.surface,
                        borderColor: colors.border,
                        opacity: rule.is_enabled ? 1 : 0.72,
                      },
                    ]}
                  >
                    <View style={styles.ruleTopRow}>
                      <View style={styles.flex1}>
                        <View style={styles.ruleTitleLine}>
                          <View
                            style={[
                              styles.badge,
                              { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                            ]}
                          >
                            <Text style={[styles.micro, styles.tabular, { color: colors.textMuted }]}>
                              P{rule.priority}
                            </Text>
                          </View>
                          <View
                            style={[
                              styles.badge,
                              { backgroundColor: colors.infoMuted, borderColor: colors.infoMuted },
                            ]}
                          >
                            <Text style={[styles.micro, { color: colors.info }]}>
                              {(rule.conditions.match_mode || 'all').toUpperCase()}
                            </Text>
                          </View>
                          <Text
                            style={[
                              styles.bodyBold,
                              {
                                color: rule.is_enabled ? colors.text : colors.textSubtle,
                                textDecorationLine: rule.is_enabled ? 'none' : 'line-through',
                                flexShrink: 1,
                              },
                            ]}
                            numberOfLines={1}
                          >
                            {rule.name}
                          </Text>
                        </View>
                      </View>
                      <Switch
                        value={rule.is_enabled}
                        onValueChange={(next) => void handleToggleRule(rule, next)}
                        ios_backgroundColor={colors.border}
                        trackColor={{ false: colors.border, true: colors.primary }}
                      />
                    </View>

                    {/* Conditions summary */}
                    <View
                      style={[
                        styles.summaryBox,
                        { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                      ]}
                    >
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>
                        IF {rule.conditions.match_mode === 'any' ? 'ANY' : 'ALL'} MATCH
                      </Text>
                      <View style={styles.chipWrap}>
                        {rule.conditions.criteria.map((c, idx) => (
                          <View
                            key={`${rule.id}-c-${idx}`}
                            style={[
                              styles.condChip,
                              { backgroundColor: colors.surface, borderColor: colors.border },
                            ]}
                          >
                            <Text style={[styles.caption, { color: colors.text }]}>
                              {formatCondition(c)}
                            </Text>
                          </View>
                        ))}
                      </View>
                    </View>

                    {/* Actions summary */}
                    {actionParts.length > 0 ? (
                      <View style={styles.actionSummaryRow}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>THEN</Text>
                        <Text
                          style={[styles.caption, { color: colors.primaryBright, flex: 1, minWidth: 0 }]}
                        >
                          {actionParts.join(' · ')}
                        </Text>
                      </View>
                    ) : null}

                    {/* Card actions */}
                    <View style={styles.ruleActionsRow}>
                      <Pressable
                        disabled={runningKey !== null}
                        onPress={() => void handleRunRules(rule.id, true)}
                        style={[
                          styles.ruleActionBtn,
                          { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
                        ]}
                      >
                        {runningKey === `${rule.id}:dry` ? (
                          <ActivityIndicator size="small" color={colors.info} />
                        ) : (
                          <Sparkles size={13} color={colors.info} />
                        )}
                        <Text style={[styles.micro, { color: colors.info }]}>Preview</Text>
                      </Pressable>

                      <Pressable
                        disabled={runningKey !== null}
                        onPress={() => void handleRunRules(rule.id, false)}
                        style={[
                          styles.ruleActionBtn,
                          { backgroundColor: colors.primaryMuted, borderColor: colors.primary },
                        ]}
                      >
                        {runningKey === `${rule.id}:apply` ? (
                          <ActivityIndicator size="small" color={colors.primaryBright} />
                        ) : (
                          <Play size={13} color={colors.primaryBright} />
                        )}
                        <Text style={[styles.micro, { color: colors.primaryBright }]}>Apply</Text>
                      </Pressable>

                      <Pressable
                        onPress={() => openEditRule(rule)}
                        style={[
                          styles.ruleActionBtn,
                          { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
                        ]}
                      >
                        <Pencil size={13} color={colors.textMuted} />
                        <Text style={[styles.micro, { color: colors.text }]}>Edit</Text>
                      </Pressable>

                      <Pressable
                        onPress={() => handleDeleteRule(rule)}
                        style={[
                          styles.ruleIconBtn,
                          { backgroundColor: colors.dangerMuted },
                        ]}
                      >
                        <Trash2 size={14} color={colors.danger} />
                      </Pressable>
                    </View>
                  </View>
                );
              })
            )}
          </>
        ) : (
          /* Tags Tab */
          <>
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.sectionHeaderInline}>
                <TagIcon size={17} color={colors.primaryBright} />
                <Text style={[styles.sectionTitle, { color: colors.text }]}>Add Tag</Text>
              </View>

              <View style={styles.tagInputRow}>
                <View
                  style={[
                    styles.tagColorPreview,
                    { backgroundColor: safeHexColor(newTagColor) },
                  ]}
                />
                <TextInput
                  style={[
                    styles.input,
                    {
                      flex: 1,
                      minWidth: 0,
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  placeholder="vacation-2026"
                  placeholderTextColor={colors.textSubtle}
                  autoCapitalize="none"
                  keyboardAppearance={colors.mode}
                  value={newTagName}
                  onChangeText={setNewTagName}
                  onSubmitEditing={() => void handleCreateTag()}
                />
                <Pressable
                  disabled={creatingTag || !newTagName.trim()}
                  onPress={() => void handleCreateTag()}
                  style={[
                    styles.addTagBtn,
                    {
                      backgroundColor: colors.primary,
                      opacity: creatingTag || !newTagName.trim() ? 0.55 : 1,
                    },
                  ]}
                >
                  {creatingTag ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.headerAddText}>Add</Text>
                  )}
                </Pressable>
              </View>

              <View style={styles.paletteRow}>
                {TAG_PALETTE.map((hex) => {
                  const active = newTagColor.toUpperCase() === hex.toUpperCase();
                  return (
                    <Pressable
                      key={hex}
                      onPress={() => setNewTagColor(hex)}
                      style={[
                        styles.swatch,
                        {
                          backgroundColor: hex,
                          borderColor: active ? colors.text : 'transparent',
                          borderWidth: active ? 2.5 : 0,
                        },
                      ]}
                    />
                  );
                })}
              </View>
            </View>

            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.sectionTitle, { color: colors.text }]}>Existing Tags</Text>
              {tags.length === 0 ? (
                <Text style={[styles.caption, { color: colors.textSubtle }]}>
                  No tags created yet.
                </Text>
              ) : (
                <View style={styles.tagList}>
                  {tags.map((tag) => {
                    const colorHex = safeHexColor(tag.color);
                    return (
                      <View
                        key={tag.id}
                        style={[
                          styles.tagRow,
                          { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                        ]}
                      >
                        <View style={styles.tagRowLeft}>
                          <View style={[styles.tagDot, { backgroundColor: colorHex }]} />
                          <Text
                            style={[styles.bodyMed, { color: colors.text, flexShrink: 1 }]}
                            numberOfLines={1}
                          >
                            #{tag.name}
                          </Text>
                        </View>
                        <Pressable
                          onPress={() => handleDeleteTag(tag)}
                          style={[styles.tagDeleteBtn, { backgroundColor: colors.dangerMuted }]}
                        >
                          <Trash2 size={14} color={colors.danger} />
                        </Pressable>
                      </View>
                    );
                  })}
                </View>
              )}
            </View>
          </>
        )}
      </ScrollView>

      {/* Create / Edit Rule Modal */}
      <Modal
        visible={showRuleModal}
        transparent
        animationType="slide"
        onRequestClose={closeRuleModal}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={closeRuleModal} />
          <View
            style={[
              styles.sheet,
              {
                backgroundColor: colors.surface,
                borderColor: colors.border,
                paddingBottom: Math.max(insets.bottom, spacing.lg),
              },
            ]}
          >
            <View style={styles.handleWrap}>
              <View style={[styles.handle, { backgroundColor: colors.border }]} />
            </View>
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                {editingRule ? 'Edit Rule' : 'New Rule'}
              </Text>
              <Pressable
                onPress={closeRuleModal}
                style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
              >
                <X size={18} color={colors.textMuted} />
              </Pressable>
            </View>

            <ScrollView
              style={styles.modalScroll}
              contentContainerStyle={styles.modalContent}
              keyboardShouldPersistTaps="handled"
              keyboardDismissMode="on-drag"
            >
              {modalError ? (
                <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                  <Text style={[styles.caption, { color: colors.danger }]}>{modalError}</Text>
                </View>
              ) : null}

              <View style={styles.twoCol}>
                <View style={{ flex: 2, minWidth: 0 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Rule Name</Text>
                  <TextInput
                    style={[
                      styles.input,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        color: colors.text,
                      },
                    ]}
                    placeholder="Whole Foods"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    value={ruleName}
                    onChangeText={setRuleName}
                  />
                </View>
                <View style={{ flex: 1, minWidth: 0 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Priority</Text>
                  <TextInput
                    style={[
                      styles.input,
                      styles.tabular,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        color: colors.text,
                      },
                    ]}
                    keyboardType="number-pad"
                    keyboardAppearance={colors.mode}
                    value={rulePriority}
                    onChangeText={setRulePriority}
                  />
                </View>
              </View>

              <Text style={[styles.label, { color: colors.textMuted }]}>Match Mode</Text>
              <View style={styles.segRow}>
                {(['all', 'any'] as const).map((m) => {
                  const active = matchMode === m;
                  return (
                    <Pressable
                      key={m}
                      onPress={() => setMatchMode(m)}
                      style={[
                        styles.segBtn,
                        {
                          backgroundColor: active ? colors.primary : colors.inputBg,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.captionBold,
                          { color: active ? '#FFFFFF' : colors.textMuted },
                        ]}
                      >
                        {m === 'all' ? 'Match ALL conditions' : 'Match ANY condition'}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>

              {/* Condition rows */}
              <View style={styles.condHeaderRow}>
                <Text style={[styles.label, { color: colors.textMuted, marginTop: 0, marginBottom: 0 }]}>
                  Conditions
                </Text>
                <Pressable
                  onPress={addCriterion}
                  style={[styles.miniAddBtn, { backgroundColor: colors.primaryMuted }]}
                >
                  <Plus size={13} color={colors.primaryBright} />
                  <Text style={[styles.micro, { color: colors.primaryBright }]}>Add</Text>
                </Pressable>
              </View>

              {criteria.map((row, idx) => {
                const ops = opsForField(row.field);
                return (
                  <View
                    key={`crit-${idx}`}
                    style={[
                      styles.criterionCard,
                      { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                    ]}
                  >
                    <View style={styles.criterionTop}>
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>
                        CONDITION {idx + 1}
                      </Text>
                      {criteria.length > 1 ? (
                        <Pressable onPress={() => removeCriterion(idx)}>
                          <X size={15} color={colors.textSubtle} />
                        </Pressable>
                      ) : null}
                    </View>

                    <ScrollView
                      horizontal
                      showsHorizontalScrollIndicator={false}
                      keyboardDismissMode="on-drag"
                      style={{ flexGrow: 0 }}
                      contentContainerStyle={styles.pillRow}
                    >
                      {FIELD_OPTIONS.map((f) => {
                        const active = row.field === f.value;
                        return (
                          <Pressable
                            key={f.value}
                            onPress={() => updateCriterion(idx, { field: f.value })}
                            style={[
                              styles.pill,
                              {
                                backgroundColor: active ? colors.primary : colors.surface,
                                borderColor: active ? colors.primary : colors.border,
                              },
                            ]}
                          >
                            <Text
                              style={[
                                styles.micro,
                                { color: active ? '#FFFFFF' : colors.textMuted },
                              ]}
                            >
                              {f.label}
                            </Text>
                          </Pressable>
                        );
                      })}
                    </ScrollView>

                    {ops.length > 1 ? (
                      <ScrollView
                        horizontal
                        showsHorizontalScrollIndicator={false}
                        keyboardDismissMode="on-drag"
                        style={{ flexGrow: 0 }}
                        contentContainerStyle={styles.pillRow}
                      >
                        {ops.map((o) => {
                          const active = row.op === o.value;
                          return (
                            <Pressable
                              key={o.value}
                              onPress={() => updateCriterion(idx, { op: o.value })}
                              style={[
                                styles.pill,
                                {
                                  backgroundColor: active ? colors.infoMuted : colors.surface,
                                  borderColor: active ? colors.info : colors.border,
                                },
                              ]}
                            >
                              <Text
                                style={[
                                  styles.micro,
                                  { color: active ? colors.info : colors.textMuted },
                                ]}
                              >
                                {o.label}
                              </Text>
                            </Pressable>
                          );
                        })}
                      </ScrollView>
                    ) : null}

                    {row.field === 'type' ? (
                      <ScrollView
                        horizontal
                        showsHorizontalScrollIndicator={false}
                        keyboardDismissMode="on-drag"
                        style={{ flexGrow: 0 }}
                        contentContainerStyle={styles.pillRow}
                      >
                        {TXN_TYPES.map((t) => {
                          const active = row.value === t;
                          return (
                            <Pressable
                              key={t}
                              onPress={() => updateCriterion(idx, { value: t })}
                              style={[
                                styles.pill,
                                {
                                  backgroundColor: active ? colors.primaryMuted : colors.surface,
                                  borderColor: active ? colors.primary : colors.border,
                                },
                              ]}
                            >
                              <Text
                                style={[
                                  styles.micro,
                                  { color: active ? colors.primaryBright : colors.textMuted },
                                ]}
                              >
                                {t}
                              </Text>
                            </Pressable>
                          );
                        })}
                      </ScrollView>
                    ) : row.field === 'account_id' ? (
                      <ScrollView
                        horizontal
                        showsHorizontalScrollIndicator={false}
                        keyboardDismissMode="on-drag"
                        style={{ flexGrow: 0 }}
                        contentContainerStyle={styles.pillRow}
                      >
                        {accounts.map((acc) => {
                          const active = row.value === acc.id;
                          return (
                            <Pressable
                              key={acc.id}
                              onPress={() => updateCriterion(idx, { value: acc.id })}
                              style={[
                                styles.pill,
                                {
                                  backgroundColor: active ? colors.primaryMuted : colors.surface,
                                  borderColor: active ? colors.primary : colors.border,
                                },
                              ]}
                            >
                              <Text
                                style={[
                                  styles.micro,
                                  { color: active ? colors.primaryBright : colors.textMuted },
                                ]}
                              >
                                {acc.custom_name || acc.name}
                              </Text>
                            </Pressable>
                          );
                        })}
                      </ScrollView>
                    ) : (
                      <TextInput
                        style={[
                          styles.input,
                          row.field === 'amount_cents' ? styles.tabular : null,
                          {
                            backgroundColor: colors.inputBg,
                            borderColor: colors.border,
                            color: colors.text,
                          },
                        ]}
                        placeholder={
                          row.field === 'amount_cents'
                            ? 'Amount in cents (e.g. -5000)'
                            : 'Match text (e.g. wholefds)'
                        }
                        placeholderTextColor={colors.textSubtle}
                        autoCapitalize="none"
                        keyboardType={row.field === 'amount_cents' ? 'numbers-and-punctuation' : 'default'}
                        keyboardAppearance={colors.mode}
                        value={row.value}
                        onChangeText={(val) => updateCriterion(idx, { value: val })}
                      />
                    )}
                  </View>
                );
              })}

              {/* Actions */}
              <Text style={[styles.label, { color: colors.textMuted }]}>Set Category</Text>
              <Pressable
                onPress={() => setShowCategoryPicker((v) => !v)}
                style={[
                  styles.selectorBtn,
                  { backgroundColor: colors.inputBg, borderColor: colors.border },
                ]}
              >
                <Text
                  style={[
                    styles.body,
                    { color: actCategoryId ? colors.text : colors.textSubtle, flex: 1, minWidth: 0 },
                  ]}
                  numberOfLines={1}
                >
                  {selectedCategoryLabel}
                </Text>
                <ChevronDown size={16} color={colors.textSubtle} />
              </Pressable>

              {showCategoryPicker ? (
                <View
                  style={[
                    styles.pickerBox,
                    { backgroundColor: colors.inputBg, borderColor: colors.border },
                  ]}
                >
                  <ScrollView
                    style={styles.pickerScroll}
                    nestedScrollEnabled
                    keyboardDismissMode="on-drag"
                  >
                    <Pressable
                      onPress={() => {
                        setActCategoryId('');
                        setShowCategoryPicker(false);
                      }}
                      style={[
                        styles.pickerRow,
                        {
                          borderBottomColor: colors.borderSubtle,
                          backgroundColor: !actCategoryId ? colors.primaryMuted : 'transparent',
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.captionBold,
                          { color: !actCategoryId ? colors.primaryBright : colors.textMuted },
                        ]}
                      >
                        None (leave unchanged)
                      </Text>
                    </Pressable>
                    {flatCategories.map(({ group, cat }) => {
                      const active = actCategoryId === cat.id;
                      return (
                        <Pressable
                          key={cat.id}
                          onPress={() => {
                            setActCategoryId(cat.id);
                            setShowCategoryPicker(false);
                          }}
                          style={[
                            styles.pickerRow,
                            {
                              borderBottomColor: colors.borderSubtle,
                              backgroundColor: active ? colors.primaryMuted : 'transparent',
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.captionBold,
                              { color: active ? colors.primaryBright : colors.text },
                            ]}
                          >
                            {cat.name}
                          </Text>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>{group}</Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </View>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>
                Set Display Name (optional)
              </Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                placeholder="Whole Foods Market"
                placeholderTextColor={colors.textSubtle}
                keyboardAppearance={colors.mode}
                value={actDisplayName}
                onChangeText={setActDisplayName}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Set Type</Text>
              <ScrollView
                horizontal
                showsHorizontalScrollIndicator={false}
                keyboardDismissMode="on-drag"
                style={{ flexGrow: 0 }}
                contentContainerStyle={styles.pillRow}
              >
                {[{ value: '', label: 'Unchanged' }, ...TXN_TYPES.map((t) => ({ value: t, label: t }))].map(
                  (opt) => {
                    const active = actSetType === opt.value;
                    return (
                      <Pressable
                        key={opt.value || 'none'}
                        onPress={() => setActSetType(opt.value)}
                        style={[
                          styles.pill,
                          {
                            backgroundColor: active ? colors.primary : colors.inputBg,
                            borderColor: active ? colors.primary : colors.border,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.micro,
                            { color: active ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          {opt.label}
                        </Text>
                      </Pressable>
                    );
                  }
                )}
              </ScrollView>

              {tags.length > 0 ? (
                <>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Add Tags</Text>
                  <ScrollView
                    horizontal
                    showsHorizontalScrollIndicator={false}
                    keyboardDismissMode="on-drag"
                    style={{ flexGrow: 0 }}
                    contentContainerStyle={styles.pillRow}
                  >
                    {tags.map((tg) => {
                      const active = actTagIds.includes(tg.id);
                      return (
                        <Pressable
                          key={tg.id}
                          onPress={() => toggleActionTag(tg.id)}
                          style={[
                            styles.pill,
                            {
                              backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                              borderColor: active ? colors.primary : colors.border,
                              flexDirection: 'row',
                              alignItems: 'center',
                              gap: 5,
                            },
                          ]}
                        >
                          <View
                            style={[
                              styles.miniDot,
                              { backgroundColor: safeHexColor(tg.color) },
                            ]}
                          />
                          <Text
                            style={[
                              styles.micro,
                              { color: active ? colors.primaryBright : colors.textMuted },
                            ]}
                          >
                            #{tg.name}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </>
              ) : null}

              <View style={[styles.switchRow, { borderTopColor: colors.borderSubtle }]}>
                <View style={styles.flex1}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>
                    Exclude from budget
                  </Text>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>
                    Hide matching transactions from monthly budget totals
                  </Text>
                </View>
                <Switch
                  value={actExcludeBudget}
                  onValueChange={setActExcludeBudget}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>

              <Pressable
                disabled={savingRule}
                onPress={() => void handleSaveRule()}
                style={[
                  styles.primarySubmitBtn,
                  { backgroundColor: colors.primary, opacity: savingRule ? 0.7 : 1 },
                ]}
              >
                {savingRule ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primarySubmitText}>
                    {editingRule ? 'Save Changes' : 'Create Rule'}
                  </Text>
                )}
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Dry-Run Results Modal */}
      <Modal
        visible={previewResult !== null}
        transparent
        animationType="slide"
        onRequestClose={() => setPreviewResult(null)}
      >
        <View style={[styles.backdrop, { backgroundColor: colors.overlay }]}>
          <Pressable
            style={StyleSheet.absoluteFill}
            onPress={() => setPreviewResult(null)}
          />
          <View
            style={[
              styles.sheet,
              {
                backgroundColor: colors.surface,
                borderColor: colors.border,
                paddingBottom: Math.max(insets.bottom, spacing.lg),
              },
            ]}
          >
            <View style={styles.handleWrap}>
              <View style={[styles.handle, { backgroundColor: colors.border }]} />
            </View>
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                Dry-Run Results
              </Text>
              <Pressable
                onPress={() => setPreviewResult(null)}
                style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
              >
                <X size={18} color={colors.textMuted} />
              </Pressable>
            </View>

            <View style={styles.previewKpiRow}>
              <View
                style={[
                  styles.kpiCard,
                  { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                ]}
              >
                <Text style={[styles.micro, { color: colors.textSubtle }]}>SCANNED</Text>
                <Text
                  style={[styles.kpiValue, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {previewResult?.scanned_count ?? 0}
                </Text>
              </View>
              <View
                style={[
                  styles.kpiCard,
                  { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                ]}
              >
                <Text style={[styles.micro, { color: colors.textSubtle }]}>MATCHED</Text>
                <Text
                  style={[styles.kpiValue, { color: colors.primaryBright }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {previewResult?.matched_count ?? 0}
                </Text>
              </View>
            </View>

            <ScrollView
              style={styles.modalScroll}
              contentContainerStyle={styles.modalContent}
              keyboardDismissMode="on-drag"
            >
              {(previewResult?.matches ?? []).length === 0 ? (
                <Text
                  style={[
                    styles.caption,
                    { color: colors.textSubtle, textAlign: 'center', marginVertical: 20 },
                  ]}
                >
                  No unmodified transactions matched.
                </Text>
              ) : (
                (previewResult?.matches ?? []).map((m) => (
                  <View
                    key={m.transaction_id}
                    style={[
                      styles.matchRow,
                      { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                    ]}
                  >
                    <View style={styles.flex1}>
                      <Text style={[styles.captionBold, { color: colors.text }]} numberOfLines={1}>
                        {m.display_name}
                      </Text>
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>{m.date}</Text>
                    </View>
                    <Text
                      style={[
                        styles.captionBold,
                        styles.tabular,
                        { color: m.amount_cents >= 0 ? colors.primaryBright : colors.text },
                      ]}
                      numberOfLines={1}
                    >
                      {formatMoney(m.amount_cents, 'USD', { masked: privacyMask })}
                    </Text>
                  </View>
                ))
              )}
            </ScrollView>

            <View style={styles.previewFooter}>
              <Pressable
                onPress={() => setPreviewResult(null)}
                style={[styles.cancelBtn, { borderColor: colors.border }]}
              >
                <Text style={[styles.captionBold, { color: colors.textMuted }]}>Close</Text>
              </Pressable>
              <Pressable
                disabled={applyingPreview || (previewResult?.matched_count ?? 0) === 0}
                onPress={() => void handleApplyFromPreview()}
                style={[
                  styles.confirmApplyBtn,
                  {
                    backgroundColor: colors.primary,
                    opacity:
                      applyingPreview || (previewResult?.matched_count ?? 0) === 0 ? 0.55 : 1,
                  },
                ]}
              >
                {applyingPreview ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primarySubmitText}>Apply Now</Text>
                )}
              </Pressable>
            </View>
          </View>
        </View>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  subTabBar: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: 4,
    gap: 4,
  },
  subTabBtn: {
    flex: 1,
    minWidth: 0,
    height: 36,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  sectionTitle: {
    ...typography.heading,
    flex: 1,
    minWidth: 0,
  },
  sectionHeaderInline: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  headerAddBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: spacing.md,
    height: 36,
    borderRadius: radius.md,
    flexShrink: 0,
  },
  headerAddText: {
    ...typography.captionBold,
    color: '#FFFFFF',
  },
  bulkActionRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  bulkBtn: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    height: 40,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  feedbackBox: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
  },
  emptyCard: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.xxl,
    alignItems: 'center',
  },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
    gap: spacing.sm + 2,
  },
  ruleTopRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  ruleTitleLine: {
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: spacing.xs + 2,
  },
  badge: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: radius.sm,
    borderWidth: 1,
  },
  summaryBox: {
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.sm + 2,
    gap: spacing.xs + 2,
  },
  chipWrap: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.xs + 2,
  },
  condChip: {
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderRadius: radius.sm,
    borderWidth: 1,
  },
  actionSummaryRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  ruleActionsRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs + 2,
    marginTop: 2,
  },
  ruleActionBtn: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 5,
    height: 36,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  ruleIconBtn: {
    width: 36,
    height: 36,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  tagInputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  tagColorPreview: {
    width: 28,
    height: 28,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  addTagBtn: {
    height: 44,
    paddingHorizontal: spacing.lg,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  paletteRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
    marginTop: spacing.xs,
  },
  swatch: {
    width: 28,
    height: 28,
    borderRadius: radius.full,
  },
  tagList: {
    gap: spacing.sm,
  },
  tagRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderRadius: radius.md,
    borderWidth: 1,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
    gap: spacing.md,
  },
  tagRowLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  tagDot: {
    width: 12,
    height: 12,
    borderRadius: 6,
    flexShrink: 0,
  },
  tagDeleteBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  sheet: {
    maxHeight: '90%',
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
  },
  handleWrap: { alignItems: 'center', paddingVertical: spacing.sm },
  handle: { width: 40, height: 4, borderRadius: 2 },
  modalHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.md,
    gap: spacing.md,
  },
  modalTitle: {
    ...typography.heading,
    flex: 1,
    minWidth: 0,
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  modalScroll: { flexShrink: 1 },
  modalContent: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.lg,
  },
  twoCol: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  label: {
    ...typography.captionBold,
    marginBottom: spacing.xs,
    marginTop: spacing.md,
  },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 44,
    ...typography.body,
  },
  segRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  segBtn: {
    flex: 1,
    minWidth: 0,
    height: 38,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xs,
  },
  condHeaderRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.lg,
    marginBottom: spacing.xs,
  },
  miniAddBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: radius.full,
  },
  criterionCard: {
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
    gap: spacing.sm,
    marginTop: spacing.xs + 2,
  },
  criterionTop: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
  },
  pillRow: {
    gap: spacing.xs + 2,
    alignItems: 'center',
  },
  pill: {
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  miniDot: {
    width: 8,
    height: 8,
    borderRadius: 4,
  },
  selectorBtn: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    height: 44,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  pickerBox: {
    borderWidth: 1,
    borderRadius: radius.md,
    marginTop: spacing.xs,
    overflow: 'hidden',
  },
  pickerScroll: { maxHeight: 190 },
  pickerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm + 2,
    borderBottomWidth: 1,
    gap: spacing.sm,
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
    gap: spacing.md,
  },
  primarySubmitBtn: {
    height: 48,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.lg,
  },
  primarySubmitText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
  previewKpiRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    paddingHorizontal: spacing.lg,
    marginBottom: spacing.md,
  },
  kpiCard: {
    flex: 1,
    minWidth: 0,
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
  },
  kpiValue: {
    ...typography.heading,
    ...tabularNums,
    marginTop: 2,
  },
  matchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
    gap: spacing.md,
    marginBottom: spacing.xs + 2,
  },
  previewFooter: {
    flexDirection: 'row',
    gap: spacing.sm,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
  },
  cancelBtn: {
    flex: 1,
    height: 46,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  confirmApplyBtn: {
    flex: 1,
    height: 46,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  flex1: { flex: 1, minWidth: 0 },
  tabular: { ...tabularNums },
  body: { ...typography.body },
  bodyMed: { ...typography.bodyMedium },
  bodyBold: { ...typography.bodyBold },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  micro: { ...typography.micro },
});
