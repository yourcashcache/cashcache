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
  Coins,
  Home,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  X,
} from 'lucide-react-native';
import {
  dollarsToCents,
  formatAccountSubtype,
  formatMoney,
  formatPrice,
  formatShares,
  GRAMS_PER_TROY_OZ,
  isAssetPageAccount,
  isCryptoAccount,
  isPreciousMetalsAccount,
  METAL_PRESETS,
  parseOptionalNonNegativeCents,
} from '@cashcache/core';
import type { Account, HoldingView } from '@cashcache/core';
import { BullionIcon } from '@/components/BullionIcon';
import { MoneyTextInput } from '@/components/MoneyTextInput';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

type MetalId = (typeof METAL_PRESETS)[number]['id'];
type WeightUnit = 'oz' | 'g' | 'kg';

const QUICK_COINS = ['BTC', 'ETH', 'SOL', 'USDC'] as const;
const PHYSICAL_SUBTYPES = ['real_estate', 'vehicle', 'private_equity', 'collectible', 'other'] as const;

const CRYPTO_ACCENT = '#F97316';
const CRYPTO_BG = 'rgba(249, 115, 22, 0.14)';
const CRYPTO_BORDER = 'rgba(249, 115, 22, 0.35)';
const METAL_ACCENT = '#F59E0B';
const METAL_BG = 'rgba(245, 158, 11, 0.14)';
const METAL_BORDER = 'rgba(245, 158, 11, 0.35)';

function shortCoinTicker(ticker?: string | null): string {
  const raw = (ticker ?? '').toUpperCase().trim();
  return raw.endsWith('-USD') ? raw.slice(0, -4) : raw || 'COIN';
}

function metalBadge(ticker?: string | null): { label: string; bg: string; fg: string; border: string } {
  const t = (ticker ?? '').toUpperCase();
  if (t === 'GC=F' || t === 'GOLD' || t === 'XAU' || t === 'XAUUSD') {
    return { label: 'Gold', bg: METAL_BG, fg: '#FBBF24', border: METAL_BORDER };
  }
  if (t === 'SI=F' || t === 'SILVER' || t === 'XAG' || t === 'XAGUSD') {
    return { label: 'Silver', bg: 'rgba(148, 163, 184, 0.16)', fg: '#CBD5E1', border: 'rgba(148, 163, 184, 0.35)' };
  }
  if (t === 'PL=F' || t === 'PLATINUM' || t === 'XPT') {
    return { label: 'Platinum', bg: 'rgba(56, 189, 248, 0.14)', fg: '#7DD3FC', border: 'rgba(56, 189, 248, 0.35)' };
  }
  if (t === 'PA=F' || t === 'PALLADIUM' || t === 'XPD') {
    return { label: 'Palladium', bg: 'rgba(129, 140, 248, 0.14)', fg: '#A5B4FC', border: 'rgba(129, 140, 248, 0.35)' };
  }
  return { label: 'Metal', bg: METAL_BG, fg: '#FBBF24', border: METAL_BORDER };
}

function effectiveCents(acc: Account): number {
  return acc.effective_balance_cents ?? acc.current_balance_cents;
}

export default function AssetsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [accounts, setAccounts] = useState<Account[]>([]);
  const [holdings, setHoldings] = useState<HoldingView[]>([]);
  const [rentcastConfigured, setRentcastConfigured] = useState(false);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshingSpot, setRefreshingSpot] = useState(false);
  const [refreshingValId, setRefreshingValId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Crypto modal state
  const [showCrypto, setShowCrypto] = useState(false);
  const [editingCrypto, setEditingCrypto] = useState(false);
  const [cWalletChoice, setCWalletChoice] = useState('__new__');
  const [cNewWalletName, setCNewWalletName] = useState('Crypto Wallet');
  const [cTicker, setCTicker] = useState('BTC');
  const [cName, setCName] = useState('Bitcoin USD');
  const [cQty, setCQty] = useState('');
  const [cValue, setCValue] = useState('');
  const [cCost, setCCost] = useState('');
  const [cSpotMicros, setCSpotMicros] = useState<number | null>(null);
  const [cSpotMsg, setCSpotMsg] = useState<string | null>(null);
  const [cSpotBusy, setCSpotBusy] = useState(false);
  const [cSaving, setCSaving] = useState(false);
  const [cError, setCError] = useState<string | null>(null);

  // Metal modal state
  const [showMetal, setShowMetal] = useState(false);
  const [editingMetal, setEditingMetal] = useState(false);
  const [selectedMetalId, setSelectedMetalId] = useState<MetalId>('gold');
  const [mName, setMName] = useState('Gold Bullion');
  const [mQty, setMQty] = useState('1');
  const [mUnit, setMUnit] = useState<WeightUnit>('oz');
  const [mValue, setMValue] = useState('');
  const [mCost, setMCost] = useState('');
  const [mSpotMicros, setMSpotMicros] = useState<number | null>(null);
  const [mSpotMsg, setMSpotMsg] = useState<string | null>(null);
  const [mSpotBusy, setMSpotBusy] = useState(false);
  const [mSaving, setMSaving] = useState(false);
  const [mError, setMError] = useState<string | null>(null);

  // Physical asset modal state
  const [showAsset, setShowAsset] = useState(false);
  const [aSubtype, setASubtype] = useState<(typeof PHYSICAL_SUBTYPES)[number]>('real_estate');
  const [aName, setAName] = useState('');
  const [aBalance, setABalance] = useState('0.00');
  const [aOwnership, setAOwnership] = useState('100');
  const [aAddress, setAAddress] = useState('');
  const [aIncNW, setAIncNW] = useState(true);
  const [aSaving, setASaving] = useState(false);
  const [aError, setAError] = useState<string | null>(null);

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
        const [accRes, portRes] = await Promise.all([
          api.listAccounts(),
          api.getPortfolio('6M').catch(() => null),
        ]);
        setAccounts(accRes.accounts);
        setRentcastConfigured(Boolean(accRes.rentcast_configured));
        setHoldings(portRes?.holdings ?? []);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load assets.');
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

  const accountById = useMemo(
    () => new Map(accounts.map((a) => [a.id, a])),
    [accounts]
  );

  const cryptoWallets = useMemo(
    () => accounts.filter((a) => isCryptoAccount(a)),
    [accounts]
  );

  const cryptoHoldings = useMemo(
    () => holdings.filter((h) => isCryptoAccount(accountById.get(h.account_id))),
    [holdings, accountById]
  );

  const brokerageCryptoHoldings = useMemo(
    () =>
      holdings.filter(
        (h) =>
          !isCryptoAccount(accountById.get(h.account_id)) &&
          (h.security_type === 'crypto' || h.asset_class === 'crypto')
      ),
    [holdings, accountById]
  );

  const emptyCryptoWallets = useMemo(() => {
    const used = new Set(cryptoHoldings.map((h) => h.account_id));
    return cryptoWallets.filter((w) => !used.has(w.id));
  }, [cryptoWallets, cryptoHoldings]);

  const metalHoldings = useMemo(
    () => holdings.filter((h) => isPreciousMetalsAccount(accountById.get(h.account_id))),
    [holdings, accountById]
  );

  const otherAssets = useMemo(
    () =>
      accounts.filter(
        (a) =>
          isAssetPageAccount(a) &&
          !isCryptoAccount(a) &&
          !isPreciousMetalsAccount(a)
      ),
    [accounts]
  );

  const totals = useMemo(() => {
    const crypto = cryptoWallets.reduce((s, a) => s + effectiveCents(a), 0);
    const metals = accounts
      .filter((a) => isPreciousMetalsAccount(a))
      .reduce((s, a) => s + effectiveCents(a), 0);
    const other = otherAssets.reduce((s, a) => s + effectiveCents(a), 0);
    const cryptoBasis = cryptoHoldings.reduce((s, h) => s + (h.cost_basis_cents ?? 0), 0);
    const hasCryptoBasis = cryptoHoldings.some((h) => h.cost_basis_cents != null);
    const metalsBasis = metalHoldings.reduce((s, h) => s + (h.cost_basis_cents ?? 0), 0);
    const hasMetalsBasis = metalHoldings.some((h) => h.cost_basis_cents != null);
    return {
      crypto,
      metals,
      other,
      total: crypto + metals + other,
      cryptoGain: crypto - cryptoBasis,
      hasCryptoBasis,
      metalsGain: metals - metalsBasis,
      hasMetalsBasis,
    };
  }, [accounts, cryptoWallets, otherAssets, cryptoHoldings, metalHoldings]);

  const activeMetalPreset = useMemo(
    () => METAL_PRESETS.find((p) => p.id === selectedMetalId) ?? METAL_PRESETS[0],
    [selectedMetalId]
  );

  const troyOz = useMemo(() => {
    const raw = parseFloat(mQty || '0');
    if (!Number.isFinite(raw) || raw <= 0) return 0;
    if (mUnit === 'g') return raw / GRAMS_PER_TROY_OZ;
    if (mUnit === 'kg') return (raw * 1000) / GRAMS_PER_TROY_OZ;
    return raw;
  }, [mQty, mUnit]);

  const matchingMetalHolding = useMemo(
    () => metalHoldings.find((h) => (h.ticker ?? '').toUpperCase() === activeMetalPreset.symbol) ?? null,
    [metalHoldings, activeMetalPreset.symbol]
  );

  const handleRefreshSpot = async () => {
    setRefreshingSpot(true);
    try {
      const res = await api.refreshMarketQuotes();
      await load(true);
      Alert.alert(
        'Spot Prices Updated',
        res.updated_holdings > 0
          ? `Updated ${res.updated_holdings} position${res.updated_holdings === 1 ? '' : 's'}.`
          : 'All spot prices are already up to date.'
      );
    } catch (e) {
      Alert.alert('Refresh Failed', e instanceof Error ? e.message : 'Unable to refresh spot prices.');
    } finally {
      setRefreshingSpot(false);
    }
  };

  // --- Crypto Modal Handlers ---
  const lookupCryptoSpot = async (rawTicker: string, qtyOverride?: string) => {
    const sym = rawTicker.trim().toUpperCase();
    if (!sym) {
      setCSpotMsg('Enter a symbol first.');
      return;
    }
    setCSpotBusy(true);
    setCSpotMsg(null);
    try {
      const q = await api.lookupQuote(sym, 'crypto');
      setCTicker(shortCoinTicker(q.symbol));
      if (q.name) setCName(q.name);
      if (q.price_micros > 0) {
        setCSpotMicros(q.price_micros);
        const qtyVal = parseFloat(qtyOverride ?? cQty ?? '0');
        if (Number.isFinite(qtyVal) && qtyVal > 0) {
          setCValue(((qtyVal * q.price_micros) / 1_000_000).toFixed(2));
        }
        setCSpotMsg(`Live: ${formatPrice(q.price_micros)} (${q.price_date})`);
      }
    } catch (e) {
      setCSpotMicros(null);
      setCSpotMsg(e instanceof Error ? e.message : 'Unable to fetch quote.');
    } finally {
      setCSpotBusy(false);
    }
  };

  const openAddCrypto = (preferredWalletId?: string) => {
    setEditingCrypto(false);
    setCWalletChoice(preferredWalletId ?? cryptoWallets[0]?.id ?? '__new__');
    setCNewWalletName('Crypto Wallet');
    setCTicker('BTC');
    setCName('Bitcoin USD');
    setCQty('');
    setCValue('');
    setCCost('');
    setCSpotMicros(null);
    setCSpotMsg(null);
    setCError(null);
    setShowCrypto(true);
    void lookupCryptoSpot('BTC', '');
  };

  const openEditCrypto = (h: HoldingView) => {
    setEditingCrypto(true);
    setCWalletChoice(h.account_id);
    setCNewWalletName('');
    setCTicker(shortCoinTicker(h.ticker));
    setCName(h.security_name);
    const qtyStr = String(Number((h.quantity_micros / 1_000_000).toFixed(6)));
    setCQty(qtyStr);
    setCValue((h.market_value_cents / 100).toFixed(2));
    setCCost(h.cost_basis_cents != null ? (h.cost_basis_cents / 100).toFixed(2) : '');
    setCSpotMicros(h.price_micros > 0 ? h.price_micros : null);
    setCSpotMsg(h.price_micros > 0 ? `Current: ${formatPrice(h.price_micros)}` : null);
    setCError(null);
    setShowCrypto(true);
    if (h.ticker) void lookupCryptoSpot(h.ticker, qtyStr);
  };

  const handleSaveCrypto = async () => {
    const qtyNum = parseFloat(cQty || '0');
    if (!Number.isFinite(qtyNum) || qtyNum <= 0) {
      setCError('Enter a quantity greater than zero.');
      return;
    }
    const sym = cTicker.trim().toUpperCase();
    if (!sym) {
      setCError('Enter a symbol (e.g. BTC, ETH, SOL).');
      return;
    }
    const parsedCB = parseOptionalNonNegativeCents(cCost);
    if (!parsedCB.ok) {
      setCError(parsedCB.error);
      return;
    }
    setCSaving(true);
    setCError(null);
    try {
      let accountId = cWalletChoice;
      if (accountId === '__new__' || !accountId) {
        const created = await api.createAccount({
          name: cNewWalletName.trim() || 'Crypto Wallet',
          type: 'asset',
          subtype: 'crypto',
          current_balance_cents: 0,
          include_in_net_worth: true,
          include_in_budget: false,
        });
        accountId = created.id;
      }
      await api.createHolding({
        account_id: accountId,
        ticker: sym,
        security_name: cName.trim() || sym,
        security_type: 'crypto',
        asset_class: 'crypto',
        quantity_micros: Math.round(qtyNum * 1_000_000),
        price_micros: cSpotMicros ?? 0,
        market_value_cents: dollarsToCents(cValue),
        cost_basis_cents: parsedCB.cents,
      });
      setShowCrypto(false);
      await load(true);
    } catch (e) {
      setCError(e instanceof Error ? e.message : 'Failed to save crypto.');
    } finally {
      setCSaving(false);
    }
  };

  // --- Metal Modal Handlers ---
  const lookupMetalSpot = async (symbol: string, ozOverride?: number) => {
    setMSpotBusy(true);
    setMSpotMsg(null);
    try {
      const q = await api.lookupQuote(symbol, 'commodity');
      if (q.price_micros > 0) {
        setMSpotMicros(q.price_micros);
        const oz = ozOverride ?? troyOz;
        if (oz > 0) {
          setMValue(((oz * q.price_micros) / 1_000_000).toFixed(2));
        }
        setMSpotMsg(`Live spot: ${formatPrice(q.price_micros)}/oz (${q.price_date})`);
      }
    } catch (e) {
      setMSpotMicros(null);
      setMSpotMsg(e instanceof Error ? e.message : 'Unable to fetch live spot price.');
    } finally {
      setMSpotBusy(false);
    }
  };

  const openAddMetal = () => {
    setEditingMetal(false);
    setSelectedMetalId('gold');
    setMName(METAL_PRESETS[0].defaultName);
    setMQty('1');
    setMUnit('oz');
    setMValue('');
    setMCost('');
    setMSpotMicros(null);
    setMSpotMsg(null);
    setMError(null);
    setShowMetal(true);
    void lookupMetalSpot(METAL_PRESETS[0].symbol, 1);
  };

  const openEditMetal = (h: HoldingView) => {
    setEditingMetal(true);
    const t = (h.ticker ?? '').toUpperCase();
    const matched = METAL_PRESETS.find((p) => p.symbol === t) ?? METAL_PRESETS[0];
    setSelectedMetalId(matched.id);
    setMName(h.security_name || matched.defaultName);
    setMUnit('oz');
    const ozNum = Number((h.quantity_micros / 1_000_000).toFixed(6));
    setMQty(String(ozNum));
    setMValue((h.market_value_cents / 100).toFixed(2));
    setMCost(h.cost_basis_cents != null ? (h.cost_basis_cents / 100).toFixed(2) : '');
    setMSpotMicros(h.price_micros > 0 ? h.price_micros : null);
    setMSpotMsg(h.price_micros > 0 ? `Current: ${formatPrice(h.price_micros)}/oz` : null);
    setMError(null);
    setShowMetal(true);
    void lookupMetalSpot(matched.symbol, ozNum);
  };

  const handleSelectMetalPreset = (id: MetalId) => {
    const prevDefault = activeMetalPreset.defaultName;
    const next = METAL_PRESETS.find((p) => p.id === id) ?? METAL_PRESETS[0];
    setSelectedMetalId(id);
    if (!mName.trim() || mName === prevDefault) setMName(next.defaultName);
    setMSpotMicros(null);
    void lookupMetalSpot(next.symbol);
  };

  const handleMetalQtyChange = (txt: string) => {
    setMQty(txt);
    const raw = parseFloat(txt || '0');
    if (mSpotMicros != null && mSpotMicros > 0 && Number.isFinite(raw) && raw > 0) {
      const oz = mUnit === 'g' ? raw / GRAMS_PER_TROY_OZ : mUnit === 'kg' ? (raw * 1000) / GRAMS_PER_TROY_OZ : raw;
      setMValue(((oz * mSpotMicros) / 1_000_000).toFixed(2));
    }
  };

  const handleMetalUnitChange = (u: WeightUnit) => {
    setMUnit(u);
    const raw = parseFloat(mQty || '0');
    if (mSpotMicros != null && mSpotMicros > 0 && Number.isFinite(raw) && raw > 0) {
      const oz = u === 'g' ? raw / GRAMS_PER_TROY_OZ : u === 'kg' ? (raw * 1000) / GRAMS_PER_TROY_OZ : raw;
      setMValue(((oz * mSpotMicros) / 1_000_000).toFixed(2));
    }
  };

  const handleSaveMetal = async () => {
    if (troyOz <= 0) {
      setMError('Enter a quantity greater than zero.');
      return;
    }
    const parsedCB = parseOptionalNonNegativeCents(mCost);
    if (!parsedCB.ok) {
      setMError(parsedCB.error);
      return;
    }
    setMSaving(true);
    setMError(null);
    try {
      let container = accounts.find((a) => isPreciousMetalsAccount(a)) ?? null;
      if (!container) {
        container = await api.createAccount({
          name: 'Precious Metals',
          type: 'asset',
          subtype: 'precious_metals',
          current_balance_cents: 0,
          include_in_net_worth: true,
          include_in_budget: false,
        });
      }
      await api.createHolding({
        account_id: container.id,
        ticker: activeMetalPreset.symbol,
        security_name: mName.trim() || activeMetalPreset.defaultName,
        security_type: 'commodity',
        asset_class: 'alternatives',
        quantity_micros: Math.round(troyOz * 1_000_000),
        price_micros: mSpotMicros ?? 0,
        market_value_cents: dollarsToCents(mValue),
        cost_basis_cents: parsedCB.cents,
      });
      setShowMetal(false);
      await load(true);
    } catch (e) {
      setMError(e instanceof Error ? e.message : 'Failed to save precious metal.');
    } finally {
      setMSaving(false);
    }
  };

  // --- Physical Asset Modal Handlers ---
  const openAddAsset = () => {
    setASubtype('real_estate');
    setAName('');
    setABalance('0.00');
    setAOwnership('100');
    setAAddress('');
    setAIncNW(true);
    setAError(null);
    setShowAsset(true);
  };

  const handleSaveAsset = async () => {
    if (!aName.trim()) {
      setAError('Asset name is required.');
      return;
    }
    const ownershipNum = Math.min(100, Math.max(1, Number(aOwnership) || 100));
    setASaving(true);
    setAError(null);
    try {
      await api.createAccount({
        name: aName.trim(),
        type: 'asset',
        subtype: aSubtype,
        current_balance_cents: dollarsToCents(aBalance),
        ownership_pct: ownershipNum,
        property_address: aSubtype === 'real_estate' && aAddress.trim() ? aAddress.trim() : undefined,
        include_in_net_worth: aIncNW,
        include_in_budget: false,
      });
      setShowAsset(false);
      await load(true);
    } catch (e) {
      setAError(e instanceof Error ? e.message : 'Failed to save asset.');
    } finally {
      setASaving(false);
    }
  };

  const handleDeleteHolding = (h: HoldingView) => {
    Alert.alert('Remove Holding', `Remove ${h.security_name}?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Remove',
        style: 'destructive',
        onPress: async () => {
          try {
            await api.deleteHolding(h.id);
            await load(true);
          } catch (e) {
            Alert.alert('Delete Failed', e instanceof Error ? e.message : 'Unable to remove.');
          }
        },
      },
    ]);
  };

  const handleDeleteAccount = (acc: Account) => {
    Alert.alert('Delete Asset', `Delete "${acc.name}"? This cannot be undone.`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: async () => {
          try {
            await api.deleteAccount(acc.id);
            await load(true);
          } catch (e) {
            Alert.alert('Delete Failed', e instanceof Error ? e.message : 'Unable to delete.');
          }
        },
      },
    ]);
  };

  const handleRefreshValuation = async (acc: Account) => {
    setRefreshingValId(acc.id);
    try {
      await api.refreshAccountValuation(acc.id);
      await load(true);
    } catch (e) {
      Alert.alert('Valuation Failed', e instanceof Error ? e.message : 'Unable to refresh valuation.');
    } finally {
      setRefreshingValId(null);
    }
  };

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      <ScrollView
        contentContainerStyle={[styles.scrollContent, { paddingBottom: insets.bottom + 32 }]}
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void load(true)}
            tintColor={colors.primary}
          />
        }
      >
        {/* Top Quick Actions */}
        <View style={styles.actionRow}>
          <Pressable
            onPress={() => openAddCrypto()}
            style={[styles.actionBtn, { backgroundColor: CRYPTO_ACCENT }]}
          >
            <Coins size={14} color="#0B1120" />
            <Text style={[styles.actionBtnText, { color: '#0B1120' }]}>Add Crypto</Text>
          </Pressable>
          <Pressable
            onPress={openAddMetal}
            style={[styles.actionBtn, { backgroundColor: METAL_ACCENT }]}
          >
            <BullionIcon size={14} color="#0B1120" />
            <Text style={[styles.actionBtnText, { color: '#0B1120' }]}>Add Metal</Text>
          </Pressable>
          <Pressable
            onPress={openAddAsset}
            style={[styles.actionBtn, { backgroundColor: colors.surface, borderWidth: 1, borderColor: colors.border }]}
          >
            <Plus size={14} color={colors.text} />
            <Text style={[styles.actionBtnText, { color: colors.text }]}>Add Asset</Text>
          </Pressable>
        </View>

        {/* 2x2 KPI Strip */}
        <View style={styles.kpiGrid}>
          <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]}>Total Assets</Text>
            <Text style={[styles.kpiVal, { color: colors.text }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
              {formatMoney(totals.total, 'USD', { masked: privacyMask })}
            </Text>
          </View>
          <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]}>Crypto</Text>
            <Text style={[styles.kpiVal, { color: CRYPTO_ACCENT }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
              {formatMoney(totals.crypto, 'USD', { masked: privacyMask })}
            </Text>
          </View>
          <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]}>Precious Metals</Text>
            <Text style={[styles.kpiVal, { color: METAL_ACCENT }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
              {formatMoney(totals.metals, 'USD', { masked: privacyMask })}
            </Text>
          </View>
          <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]}>Real Estate & Other</Text>
            <Text style={[styles.kpiVal, { color: colors.text }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
              {formatMoney(totals.other, 'USD', { masked: privacyMask })}
            </Text>
          </View>
        </View>

        {error ? (
          <View style={[styles.errorCard, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
            <Text style={{ color: colors.danger, fontSize: 13 }}>{error}</Text>
          </View>
        ) : null}

        {loading && accounts.length === 0 ? (
          <View style={styles.loaderWrap}>
            <ActivityIndicator size="large" color={colors.primary} />
          </View>
        ) : (
          <>
            {/* Crypto Card */}
            <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
              <View style={[styles.cardHeader, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.cardHeaderLeft}>
                  <View style={[styles.iconBadge, { backgroundColor: CRYPTO_BG, borderColor: CRYPTO_BORDER }]}>
                    <Coins size={16} color={CRYPTO_ACCENT} />
                  </View>
                  <View style={{ flex: 1 }}>
                    <Text style={[styles.cardTitle, { color: colors.text }]}>Crypto</Text>
                    <Text style={[styles.micro, { color: colors.textMuted }, tabularNums]}>
                      {cryptoHoldings.length} position{cryptoHoldings.length === 1 ? '' : 's'} · {formatMoney(totals.crypto, 'USD', { masked: privacyMask })}
                      {totals.hasCryptoBasis
                        ? ` (${totals.cryptoGain >= 0 ? '+' : ''}${formatMoney(totals.cryptoGain, 'USD', { masked: privacyMask })})`
                        : ''}
                    </Text>
                  </View>
                </View>
                <View style={styles.headerActions}>
                  {cryptoHoldings.length > 0 ? (
                    <Pressable
                      onPress={() => void handleRefreshSpot()}
                      disabled={refreshingSpot}
                      style={[styles.smallBtn, { borderColor: colors.border, backgroundColor: colors.surfaceAlt }]}
                    >
                      <RefreshCw size={12} color={colors.textMuted} />
                    </Pressable>
                  ) : null}
                  <Pressable onPress={() => openAddCrypto()} style={[styles.smallAddBtn, { backgroundColor: CRYPTO_ACCENT }]}>
                    <Plus size={12} color="#0B1120" />
                    <Text style={[styles.microBold, { color: '#0B1120' }]}>Add</Text>
                  </Pressable>
                </View>
              </View>

              {cryptoHoldings.length === 0 && emptyCryptoWallets.length === 0 ? (
                <View style={styles.emptySection}>
                  <Text style={[styles.emptySub, { color: colors.textMuted }]}>
                    No crypto tracked yet. Tap Add Crypto for live spot prices.
                  </Text>
                </View>
              ) : (
                <>
                  {cryptoHoldings.map((h, idx) => (
                    <View
                      key={h.id}
                      style={[
                        styles.itemRow,
                        idx > 0 && { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={{ flex: 1 }}>
                        <View style={styles.rowTitleWrap}>
                          <View style={[styles.pillBadge, { backgroundColor: CRYPTO_BG, borderColor: CRYPTO_BORDER }]}>
                            <Text style={[styles.pillBadgeText, { color: CRYPTO_ACCENT }]}>
                              {shortCoinTicker(h.ticker)}
                            </Text>
                          </View>
                          <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                            {h.security_name}
                          </Text>
                        </View>
                        <Text style={[styles.micro, { color: colors.textMuted, marginTop: 2 }, tabularNums]}>
                          {h.account_name} · {formatShares(h.quantity_micros, 'crypto')}
                          {h.price_micros > 0 ? ` @ ${formatPrice(h.price_micros, { masked: privacyMask })}` : ''}
                        </Text>
                      </View>
                      <View style={styles.rowRight}>
                        <View style={{ alignItems: 'flex-end' }}>
                          <Text style={[styles.rowVal, { color: colors.text }]}>
                            {formatMoney(h.market_value_cents, 'USD', { masked: privacyMask })}
                          </Text>
                          {h.cost_basis_cents != null ? (
                            <Text
                              style={[
                                styles.micro,
                                tabularNums,
                                { color: h.market_value_cents - h.cost_basis_cents >= 0 ? colors.primaryBright : colors.danger },
                              ]}
                            >
                              {h.market_value_cents - h.cost_basis_cents >= 0 ? '+' : ''}
                              {formatMoney(h.market_value_cents - h.cost_basis_cents, 'USD', { masked: privacyMask })}
                            </Text>
                          ) : null}
                        </View>
                        <Pressable onPress={() => openEditCrypto(h)} style={styles.iconBtn}>
                          <Pencil size={14} color={colors.textMuted} />
                        </Pressable>
                        <Pressable onPress={() => handleDeleteHolding(h)} style={styles.iconBtn}>
                          <Trash2 size={14} color={colors.textSubtle} />
                        </Pressable>
                      </View>
                    </View>
                  ))}

                  {emptyCryptoWallets.map((w) => (
                    <View
                      key={w.id}
                      style={[
                        styles.itemRow,
                        { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={{ flex: 1 }}>
                        <Text style={[styles.rowTitle, { color: colors.text }]}>{w.name}</Text>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>Empty crypto wallet</Text>
                      </View>
                      <View style={styles.rowRight}>
                        <Pressable
                          onPress={() => openAddCrypto(w.id)}
                          style={[styles.smallBtn, { borderColor: CRYPTO_BORDER, backgroundColor: CRYPTO_BG }]}
                        >
                          <Text style={[styles.microBold, { color: CRYPTO_ACCENT }]}>+ Add Crypto</Text>
                        </Pressable>
                        <Pressable onPress={() => handleDeleteAccount(w)} style={styles.iconBtn}>
                          <Trash2 size={14} color={colors.textSubtle} />
                        </Pressable>
                      </View>
                    </View>
                  ))}
                </>
              )}

              {brokerageCryptoHoldings.length > 0 ? (
                <View style={[styles.noteStrip, { borderTopColor: colors.borderSubtle }]}>
                  <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 6 }]}>
                    Also held in brokerages (counted in Accounts & Investments)
                  </Text>
                  <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6 }}>
                    {brokerageCryptoHoldings.map((bh) => (
                      <View key={bh.id} style={[styles.noteChip, { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle }]}>
                        <Text style={[styles.microBold, { color: CRYPTO_ACCENT }]}>{shortCoinTicker(bh.ticker)}</Text>
                        <Text style={[styles.micro, { color: colors.textMuted }]}>{bh.account_name}</Text>
                        <Text style={[styles.microBold, { color: colors.text }, tabularNums]}>
                          {formatMoney(bh.market_value_cents, 'USD', { masked: privacyMask })}
                        </Text>
                      </View>
                    ))}
                  </ScrollView>
                </View>
              ) : null}
            </View>

            {/* Precious Metals Card */}
            <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
              <View style={[styles.cardHeader, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.cardHeaderLeft}>
                  <View style={[styles.iconBadge, { backgroundColor: METAL_BG, borderColor: METAL_BORDER }]}>
                    <BullionIcon size={16} color={METAL_ACCENT} />
                  </View>
                  <View style={{ flex: 1 }}>
                    <Text style={[styles.cardTitle, { color: colors.text }]}>Precious Metals</Text>
                    <Text style={[styles.micro, { color: colors.textMuted }, tabularNums]}>
                      {metalHoldings.length} position{metalHoldings.length === 1 ? '' : 's'} · {formatMoney(totals.metals, 'USD', { masked: privacyMask })}
                      {totals.hasMetalsBasis
                        ? ` (${totals.metalsGain >= 0 ? '+' : ''}${formatMoney(totals.metalsGain, 'USD', { masked: privacyMask })})`
                        : ''}
                    </Text>
                  </View>
                </View>
                <View style={styles.headerActions}>
                  {metalHoldings.length > 0 ? (
                    <Pressable
                      onPress={() => void handleRefreshSpot()}
                      disabled={refreshingSpot}
                      style={[styles.smallBtn, { borderColor: colors.border, backgroundColor: colors.surfaceAlt }]}
                    >
                      <RefreshCw size={12} color={colors.textMuted} />
                    </Pressable>
                  ) : null}
                  <Pressable onPress={openAddMetal} style={[styles.smallAddBtn, { backgroundColor: METAL_ACCENT }]}>
                    <Plus size={12} color="#0B1120" />
                    <Text style={[styles.microBold, { color: '#0B1120' }]}>Add</Text>
                  </Pressable>
                </View>
              </View>

              {metalHoldings.length === 0 ? (
                <View style={styles.emptySection}>
                  <Text style={[styles.emptySub, { color: colors.textMuted }]}>
                    Track Gold, Silver, Platinum & Palladium in oz, grams, or kg with live spot pricing.
                  </Text>
                </View>
              ) : (
                metalHoldings.map((h, idx) => {
                  const badge = metalBadge(h.ticker);
                  return (
                    <View
                      key={h.id}
                      style={[
                        styles.itemRow,
                        idx > 0 && { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={{ flex: 1 }}>
                        <View style={styles.rowTitleWrap}>
                          <View style={[styles.pillBadge, { backgroundColor: badge.bg, borderColor: badge.border }]}>
                            <Text style={[styles.pillBadgeText, { color: badge.fg }]}>{badge.label}</Text>
                          </View>
                          <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                            {h.security_name}
                          </Text>
                        </View>
                        <Text style={[styles.micro, { color: colors.textMuted, marginTop: 2 }, tabularNums]}>
                          {formatShares(h.quantity_micros, 'commodity')} oz
                          {h.price_micros > 0 ? ` @ ${formatPrice(h.price_micros, { masked: privacyMask })}/oz` : ''}
                        </Text>
                      </View>
                      <View style={styles.rowRight}>
                        <View style={{ alignItems: 'flex-end' }}>
                          <Text style={[styles.rowVal, { color: colors.text }]}>
                            {formatMoney(h.market_value_cents, 'USD', { masked: privacyMask })}
                          </Text>
                          {h.cost_basis_cents != null ? (
                            <Text
                              style={[
                                styles.micro,
                                tabularNums,
                                { color: h.market_value_cents - h.cost_basis_cents >= 0 ? colors.primaryBright : colors.danger },
                              ]}
                            >
                              {h.market_value_cents - h.cost_basis_cents >= 0 ? '+' : ''}
                              {formatMoney(h.market_value_cents - h.cost_basis_cents, 'USD', { masked: privacyMask })}
                            </Text>
                          ) : null}
                        </View>
                        <Pressable onPress={() => openEditMetal(h)} style={styles.iconBtn}>
                          <Pencil size={14} color={colors.textMuted} />
                        </Pressable>
                        <Pressable onPress={() => handleDeleteHolding(h)} style={styles.iconBtn}>
                          <Trash2 size={14} color={colors.textSubtle} />
                        </Pressable>
                      </View>
                    </View>
                  );
                })
              )}
            </View>

            {/* Real Estate, Vehicles & Other Assets Card */}
            <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
              <View style={[styles.cardHeader, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.cardHeaderLeft}>
                  <View style={[styles.iconBadge, { backgroundColor: colors.primaryMuted, borderColor: colors.primary }]}>
                    <Home size={16} color={colors.primaryBright} />
                  </View>
                  <View style={{ flex: 1 }}>
                    <Text style={[styles.cardTitle, { color: colors.text }]}>Real Estate & Other</Text>
                    <Text style={[styles.micro, { color: colors.textMuted }, tabularNums]}>
                      {otherAssets.length} asset{otherAssets.length === 1 ? '' : 's'} · {formatMoney(totals.other, 'USD', { masked: privacyMask })}
                    </Text>
                  </View>
                </View>
                <Pressable onPress={openAddAsset} style={[styles.smallBtn, { borderColor: colors.border, backgroundColor: colors.surfaceAlt }]}>
                  <Plus size={12} color={colors.text} />
                  <Text style={[styles.microBold, { color: colors.text }]}>Add</Text>
                </Pressable>
              </View>

              {otherAssets.length === 0 ? (
                <View style={styles.emptySection}>
                  <Text style={[styles.emptySub, { color: colors.textMuted }]}>
                    No property, vehicles, or collectibles tracked yet.
                  </Text>
                </View>
              ) : (
                otherAssets.map((acc, idx) => {
                  const eff = effectiveCents(acc);
                  const linkedLoan = acc.linked_liability_account_id
                    ? accountById.get(acc.linked_liability_account_id)
                    : undefined;
                  const netEquity = linkedLoan ? eff - Math.abs(effectiveCents(linkedLoan)) : null;

                  return (
                    <View
                      key={acc.id}
                      style={[
                        styles.itemRow,
                        idx > 0 && { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={{ flex: 1 }}>
                        <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                          {acc.custom_name || acc.name}
                        </Text>
                        <Text style={[styles.micro, { color: colors.textMuted, marginTop: 2 }]}>
                          {formatAccountSubtype(acc.subtype)}
                          {(acc.ownership_pct ?? 100) < 100 ? ` · ${acc.ownership_pct}% owned` : ''}
                        </Text>
                        {acc.property_address ? (
                          <Text style={[styles.micro, { color: colors.textSubtle, marginTop: 1 }]} numberOfLines={1}>
                            {acc.property_address}
                          </Text>
                        ) : null}
                        {netEquity != null ? (
                          <Text style={[styles.microBold, { color: colors.primaryBright, marginTop: 2 }, tabularNums]}>
                            Net Equity: {formatMoney(netEquity, acc.currency, { masked: privacyMask })}
                          </Text>
                        ) : null}
                      </View>
                      <View style={styles.rowRight}>
                        <Text style={[styles.rowVal, { color: colors.text }]}>
                          {formatMoney(eff, acc.currency, { masked: privacyMask })}
                        </Text>
                        {acc.property_address && rentcastConfigured ? (
                          <Pressable
                            onPress={() => void handleRefreshValuation(acc)}
                            disabled={refreshingValId === acc.id}
                            style={styles.iconBtn}
                          >
                            <RefreshCw size={14} color={colors.info} />
                          </Pressable>
                        ) : null}
                        <Pressable onPress={() => handleDeleteAccount(acc)} style={styles.iconBtn}>
                          <Trash2 size={14} color={colors.textSubtle} />
                        </Pressable>
                      </View>
                    </View>
                  );
                })
              )}
            </View>
          </>
        )}
      </ScrollView>

      {/* Add / Update Crypto Modal */}
      <Modal visible={showCrypto} transparent animationType="slide" onRequestClose={() => setShowCrypto(false)}>
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.modalOverlay, { backgroundColor: colors.overlay }]}
        >
          <View style={[styles.sheet, { backgroundColor: colors.surface, paddingBottom: insets.bottom + 16 }]}>
            <View style={[styles.sheetHeader, { borderBottomColor: colors.borderSubtle }]}>
              <Text style={[styles.sheetTitle, { color: colors.text }]}>
                {editingCrypto ? 'Update Crypto Holding' : 'Add Crypto'}
              </Text>
              <Pressable onPress={() => setShowCrypto(false)} style={styles.iconBtn}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <ScrollView keyboardShouldPersistTaps="handled" showsVerticalScrollIndicator={false}>
              {!editingCrypto && cryptoWallets.length > 0 ? (
                <>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Wallet</Text>
                  <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.pillRow}>
                    {cryptoWallets.map((w) => {
                      const active = cWalletChoice === w.id;
                      return (
                        <Pressable
                          key={w.id}
                          onPress={() => setCWalletChoice(w.id)}
                          style={[
                            styles.pill,
                            {
                              backgroundColor: active ? CRYPTO_BG : colors.inputBg,
                              borderColor: active ? CRYPTO_ACCENT : colors.border,
                            },
                          ]}
                        >
                          <Text style={[styles.microBold, { color: active ? CRYPTO_ACCENT : colors.textMuted }]}>
                            {w.name}
                          </Text>
                        </Pressable>
                      );
                    })}
                    <Pressable
                      onPress={() => setCWalletChoice('__new__')}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: cWalletChoice === '__new__' ? CRYPTO_BG : colors.inputBg,
                          borderColor: cWalletChoice === '__new__' ? CRYPTO_ACCENT : colors.border,
                        },
                      ]}
                    >
                      <Text style={[styles.microBold, { color: cWalletChoice === '__new__' ? CRYPTO_ACCENT : colors.textMuted }]}>
                        + New Wallet
                      </Text>
                    </Pressable>
                  </ScrollView>
                </>
              ) : null}

              {!editingCrypto && (cryptoWallets.length === 0 || cWalletChoice === '__new__') ? (
                <>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Wallet Name</Text>
                  <TextInput
                    style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    value={cNewWalletName}
                    onChangeText={setCNewWalletName}
                    placeholder="Ledger Cold Storage"
                    placeholderTextColor={colors.textSubtle}
                  />
                </>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Quick Fill</Text>
              <View style={styles.pillRow}>
                {QUICK_COINS.map((coin) => {
                  const active = cTicker.toUpperCase() === coin;
                  return (
                    <Pressable
                      key={coin}
                      onPress={() => {
                        setCTicker(coin);
                        void lookupCryptoSpot(coin);
                      }}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? CRYPTO_BG : colors.inputBg,
                          borderColor: active ? CRYPTO_ACCENT : colors.border,
                        },
                      ]}
                    >
                      <Text style={[styles.microBold, { color: active ? CRYPTO_ACCENT : colors.textMuted }]}>
                        {coin}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>

              <Text style={[styles.label, { color: colors.textMuted }]}>Symbol</Text>
              <View style={styles.lookupRow}>
                <TextInput
                  style={[styles.input, { flex: 1, backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  value={cTicker}
                  onChangeText={setCTicker}
                  autoCapitalize="characters"
                  placeholder="BTC"
                  placeholderTextColor={colors.textSubtle}
                />
                <Pressable
                  onPress={() => void lookupCryptoSpot(cTicker)}
                  disabled={cSpotBusy}
                  style={[styles.lookupBtn, { backgroundColor: CRYPTO_BG, borderColor: CRYPTO_ACCENT }]}
                >
                  <Search size={14} color={CRYPTO_ACCENT} />
                  <Text style={[styles.microBold, { color: CRYPTO_ACCENT }]}>{cSpotBusy ? '…' : 'Lookup'}</Text>
                </Pressable>
              </View>
              {cSpotMsg ? <Text style={[styles.micro, { color: colors.primaryBright, marginTop: 4 }]}>{cSpotMsg}</Text> : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Name</Text>
              <TextInput
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                value={cName}
                onChangeText={setCName}
                placeholder="Bitcoin USD"
                placeholderTextColor={colors.textSubtle}
              />

              <View style={styles.twoCol}>
                <View style={{ flex: 1 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Coins / Units</Text>
                  <TextInput
                    style={[styles.input, tabularNums, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    value={cQty}
                    onChangeText={(txt) => {
                      setCQty(txt);
                      const qtyNum = parseFloat(txt || '0');
                      if (cSpotMicros != null && cSpotMicros > 0 && Number.isFinite(qtyNum) && qtyNum > 0) {
                        setCValue(((qtyNum * cSpotMicros) / 1_000_000).toFixed(2));
                      }
                    }}
                    keyboardType="decimal-pad"
                    placeholder="0.5"
                    placeholderTextColor={colors.textSubtle}
                  />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Market Value</Text>
                  <MoneyTextInput
                    prefix="$"
                    prefixColor={colors.textMuted}
                    value={cValue}
                    onChangeText={setCValue}
                    style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    placeholder="0.00"
                    placeholderTextColor={colors.textSubtle}
                  />
                </View>
              </View>

              <Text style={[styles.label, { color: colors.textMuted }]}>Cost Basis (Optional)</Text>
              <MoneyTextInput
                prefix="$"
                prefixColor={colors.textMuted}
                value={cCost}
                onChangeText={setCCost}
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                placeholder="Optional"
                placeholderTextColor={colors.textSubtle}
              />

              {cError ? <Text style={[styles.formError, { color: colors.danger }]}>{cError}</Text> : null}

              <Pressable
                onPress={() => void handleSaveCrypto()}
                disabled={cSaving}
                style={[styles.submitBtn, { backgroundColor: CRYPTO_ACCENT, opacity: cSaving ? 0.65 : 1 }]}
              >
                <Text style={[styles.submitBtnText, { color: '#0B1120' }]}>
                  {cSaving ? 'Saving…' : editingCrypto ? 'Save Changes' : `Save ${shortCoinTicker(cTicker)}`}
                </Text>
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Add / Update Metal Modal */}
      <Modal visible={showMetal} transparent animationType="slide" onRequestClose={() => setShowMetal(false)}>
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.modalOverlay, { backgroundColor: colors.overlay }]}
        >
          <View style={[styles.sheet, { backgroundColor: colors.surface, paddingBottom: insets.bottom + 16 }]}>
            <View style={[styles.sheetHeader, { borderBottomColor: colors.borderSubtle }]}>
              <Text style={[styles.sheetTitle, { color: colors.text }]}>
                {editingMetal ? 'Update Precious Metal' : 'Add Precious Metal'}
              </Text>
              <Pressable onPress={() => setShowMetal(false)} style={styles.iconBtn}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <ScrollView keyboardShouldPersistTaps="handled" showsVerticalScrollIndicator={false}>
              <Text style={[styles.label, { color: colors.textMuted }]}>Metal</Text>
              <View style={styles.pillRow}>
                {METAL_PRESETS.map((p) => {
                  const active = selectedMetalId === p.id;
                  return (
                    <Pressable
                      key={p.id}
                      onPress={() => handleSelectMetalPreset(p.id)}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? METAL_BG : colors.inputBg,
                          borderColor: active ? METAL_ACCENT : colors.border,
                        },
                      ]}
                    >
                      <Text style={[styles.microBold, { color: active ? METAL_ACCENT : colors.textMuted }]}>
                        {p.label}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>
              {mSpotBusy ? (
                <Text style={[styles.micro, { color: colors.textMuted, marginTop: 4 }]}>Fetching live spot price…</Text>
              ) : mSpotMsg ? (
                <Text style={[styles.micro, { color: colors.primaryBright, marginTop: 4 }]}>{mSpotMsg}</Text>
              ) : null}
              {!editingMetal && matchingMetalHolding ? (
                <Text style={[styles.micro, { color: METAL_ACCENT, marginTop: 4 }]}>
                  Already tracking {formatShares(matchingMetalHolding.quantity_micros, 'commodity')} oz — saving updates your total.
                </Text>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Description</Text>
              <TextInput
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                value={mName}
                onChangeText={setMName}
                placeholder={activeMetalPreset.defaultName}
                placeholderTextColor={colors.textSubtle}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Quantity & Unit</Text>
              <View style={styles.lookupRow}>
                <TextInput
                  style={[styles.input, tabularNums, { flex: 1, backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  value={mQty}
                  onChangeText={handleMetalQtyChange}
                  keyboardType="decimal-pad"
                  placeholder="1"
                  placeholderTextColor={colors.textSubtle}
                />
                {(['oz', 'g', 'kg'] as WeightUnit[]).map((u) => {
                  const active = mUnit === u;
                  return (
                    <Pressable
                      key={u}
                      onPress={() => handleMetalUnitChange(u)}
                      style={[
                        styles.unitBtn,
                        {
                          backgroundColor: active ? METAL_ACCENT : colors.inputBg,
                          borderColor: active ? METAL_ACCENT : colors.border,
                        },
                      ]}
                    >
                      <Text style={[styles.microBold, { color: active ? '#0B1120' : colors.textMuted }]}>
                        {u}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>
              {mUnit !== 'oz' && troyOz > 0 ? (
                <Text style={[styles.micro, { color: colors.textMuted, marginTop: 4 }, tabularNums]}>
                  = {troyOz.toFixed(4)} troy oz
                </Text>
              ) : null}

              <View style={styles.twoCol}>
                <View style={{ flex: 1 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Market Value</Text>
                  <MoneyTextInput
                    prefix="$"
                    prefixColor={colors.textMuted}
                    value={mValue}
                    onChangeText={setMValue}
                    style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    placeholder="0.00"
                    placeholderTextColor={colors.textSubtle}
                  />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Purchase Cost</Text>
                  <MoneyTextInput
                    prefix="$"
                    prefixColor={colors.textMuted}
                    value={mCost}
                    onChangeText={setMCost}
                    style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    placeholder="Optional"
                    placeholderTextColor={colors.textSubtle}
                  />
                </View>
              </View>

              {mError ? <Text style={[styles.formError, { color: colors.danger }]}>{mError}</Text> : null}

              <Pressable
                onPress={() => void handleSaveMetal()}
                disabled={mSaving}
                style={[styles.submitBtn, { backgroundColor: METAL_ACCENT, opacity: mSaving ? 0.65 : 1 }]}
              >
                <Text style={[styles.submitBtnText, { color: '#0B1120' }]}>
                  {mSaving ? 'Saving…' : editingMetal ? 'Save Changes' : `Save ${activeMetalPreset.label}`}
                </Text>
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Add Physical Asset Modal */}
      <Modal visible={showAsset} transparent animationType="slide" onRequestClose={() => setShowAsset(false)}>
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.modalOverlay, { backgroundColor: colors.overlay }]}
        >
          <View style={[styles.sheet, { backgroundColor: colors.surface, paddingBottom: insets.bottom + 16 }]}>
            <View style={[styles.sheetHeader, { borderBottomColor: colors.borderSubtle }]}>
              <Text style={[styles.sheetTitle, { color: colors.text }]}>Add Asset</Text>
              <Pressable onPress={() => setShowAsset(false)} style={styles.iconBtn}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <ScrollView keyboardShouldPersistTaps="handled" showsVerticalScrollIndicator={false}>
              <Text style={[styles.label, { color: colors.textMuted }]}>Asset Type</Text>
              <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.pillRow}>
                {PHYSICAL_SUBTYPES.map((st) => {
                  const active = aSubtype === st;
                  return (
                    <Pressable
                      key={st}
                      onPress={() => setASubtype(st)}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text style={[styles.microBold, { color: active ? colors.primaryBright : colors.textMuted }]}>
                        {formatAccountSubtype(st)}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <Text style={[styles.label, { color: colors.textMuted }]}>Asset Name</Text>
              <TextInput
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                value={aName}
                onChangeText={setAName}
                placeholder={aSubtype === 'real_estate' ? 'Primary Residence' : aSubtype === 'vehicle' ? '2024 Honda Civic' : 'Asset name'}
                placeholderTextColor={colors.textSubtle}
              />

              <View style={styles.twoCol}>
                <View style={{ flex: 1 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Current Value</Text>
                  <MoneyTextInput
                    prefix="$"
                    prefixColor={colors.textMuted}
                    value={aBalance}
                    onChangeText={setABalance}
                    style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Ownership %</Text>
                  <TextInput
                    style={[styles.input, tabularNums, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    value={aOwnership}
                    onChangeText={setAOwnership}
                    keyboardType="decimal-pad"
                  />
                </View>
              </View>

              {aSubtype === 'real_estate' ? (
                <>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Property Address (Optional)</Text>
                  <TextInput
                    style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                    value={aAddress}
                    onChangeText={setAAddress}
                    placeholder="123 Main St, Austin, TX 78701"
                    placeholderTextColor={colors.textSubtle}
                  />
                </>
              ) : null}

              <View style={styles.switchRow}>
                <Text style={[styles.switchLabel, { color: colors.text }]}>Include in Net Worth</Text>
                <Switch
                  value={aIncNW}
                  onValueChange={setAIncNW}
                  trackColor={{ true: colors.primary, false: colors.border }}
                />
              </View>

              {aError ? <Text style={[styles.formError, { color: colors.danger }]}>{aError}</Text> : null}

              <Pressable
                onPress={() => void handleSaveAsset()}
                disabled={aSaving}
                style={[styles.submitBtn, { backgroundColor: colors.primary, opacity: aSaving ? 0.65 : 1 }]}
              >
                <Text style={[styles.submitBtnText, { color: '#FFFFFF' }]}>
                  {aSaving ? 'Saving…' : 'Save Asset'}
                </Text>
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  scrollContent: { padding: spacing.lg, gap: spacing.md },
  actionRow: { flexDirection: 'row', gap: spacing.sm },
  actionBtn: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 5,
    paddingVertical: 10,
    borderRadius: radius.md,
  },
  actionBtnText: { fontSize: 12, fontWeight: '700' },
  kpiGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  kpiCard: {
    width: '48.5%',
    flexGrow: 1,
    padding: spacing.md,
    borderRadius: radius.lg,
    borderWidth: 1,
  },
  kpiLabel: { fontSize: 11, fontWeight: '500', marginBottom: 4 },
  kpiVal: { ...typography.title, fontSize: 18, ...tabularNums },
  errorCard: { padding: spacing.md, borderRadius: radius.md, borderWidth: 1 },
  loaderWrap: { paddingVertical: 48, alignItems: 'center' },
  card: { borderRadius: radius.lg, borderWidth: 1, overflow: 'hidden' },
  cardHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    padding: spacing.md,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  cardHeaderLeft: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, flex: 1 },
  iconBadge: {
    width: 34,
    height: 34,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cardTitle: { fontSize: 15, fontWeight: '700' },
  headerActions: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  smallBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 9,
    paddingVertical: 6,
    borderRadius: radius.sm,
    borderWidth: 1,
  },
  smallAddBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 3,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: radius.sm,
  },
  emptySection: { padding: spacing.lg, alignItems: 'center' },
  emptySub: { fontSize: 13, textAlign: 'center' },
  itemRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: 12,
  },
  rowTitleWrap: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  pillBadge: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 999,
    borderWidth: 1,
  },
  pillBadgeText: { fontSize: 10, fontWeight: '700' },
  rowTitle: { fontSize: 14, fontWeight: '600', flexShrink: 1 },
  rowRight: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  rowVal: { fontSize: 14, fontWeight: '700', ...tabularNums },
  iconBtn: { padding: 6 },
  noteStrip: { padding: spacing.md, borderTopWidth: StyleSheet.hairlineWidth },
  noteChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 8,
    paddingVertical: 5,
    borderRadius: radius.sm,
    borderWidth: 1,
  },
  micro: { fontSize: 11 },
  microBold: { fontSize: 11, fontWeight: '700' },
  modalOverlay: { flex: 1, justifyContent: 'flex-end' },
  sheet: {
    maxHeight: '88%',
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
  },
  sheetHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingBottom: spacing.sm,
    marginBottom: spacing.xs,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  sheetTitle: { fontSize: 17, fontWeight: '700' },
  label: { fontSize: 12, fontWeight: '600', marginTop: spacing.md, marginBottom: 6 },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: 12,
    paddingVertical: 10,
    fontSize: 14,
  },
  pillRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  pill: {
    paddingHorizontal: 12,
    paddingVertical: 7,
    borderRadius: 999,
    borderWidth: 1,
  },
  lookupRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  lookupBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  unitBtn: {
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  twoCol: { flexDirection: 'row', gap: spacing.sm },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.md,
  },
  switchLabel: { fontSize: 14, fontWeight: '500' },
  formError: { fontSize: 12, marginTop: spacing.sm },
  submitBtn: {
    marginTop: spacing.lg,
    paddingVertical: 13,
    borderRadius: radius.md,
    alignItems: 'center',
  },
  submitBtnText: { fontSize: 15, fontWeight: '700' },
});
