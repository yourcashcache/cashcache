<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { Check, MoreHorizontal, Pencil, Plus, Repeat, Search, SlidersHorizontal, Sparkles, Split, Tag as TagIcon, Trash2, Upload, X } from '@lucide/svelte';
  import DocumentVaultPanel from '../components/DocumentVaultPanel.svelte';
  import InstitutionIcon from '../components/InstitutionIcon.svelte';
  import MerchantDetailModal from '../components/MerchantDetailModal.svelte';
  import Modal from '../components/Modal.svelte';
  import MoneyInput from '../components/MoneyInput.svelte';
  import QuickCategorizeModal from '../components/QuickCategorizeModal.svelte';
  import RecurringRuleModal from '../components/RecurringRuleModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { dollarsToCents, formatDateHeading, formatMoney, safeHexColor, todayISO } from '../lib/format';
  import type { Account, Category, CategoryGroup, CSVImportResult, OFXImportResult, RecurringRule, ReviewQueueResponse, Tag, Transaction } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    initialAccountID = '',
    initialCategoryID = '',
    initialMonth = '',
    initialStartDate = '',
    initialEndDate = '',
    initialSearch = '',
    initialTagID = '',
    onClearInitialFilters,
    onCreateRuleFromTxn
  }: {
    initialAccountID?: string;
    initialCategoryID?: string;
    initialMonth?: string;
    initialStartDate?: string;
    initialEndDate?: string;
    initialSearch?: string;
    initialTagID?: string;
    onClearInitialFilters?: () => void;
    onCreateRuleFromTxn?: (pattern: string) => void;
  } = $props();

  let accounts = $state<Account[]>([]);
  let accountByID = $derived(new Map(accounts.map((a) => [a.id, a])));
  let groups = $state<CategoryGroup[]>([]);
  let tags = $state<Tag[]>([]);
  let transactions = $state<Transaction[]>([]);
  let total = $state(0);
  let offset = $state(0);
  let loadingMore = $state(false);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let autoCatBusy = $state(false);

  let search = $state('');
  let filterAccount = $state('');
  let filterCategory = $state('');
  let filterTag = $state('');
  let filterStart = $state('');
  let filterEnd = $state('');
  let filterStatus = $state('');
  let filterType = $state('');
  let filterMinAmt = $state('');
  let filterMaxAmt = $state('');
  let sortBy = $state('date_desc');
  let activeChip = $state<'all' | 'review' | 'uncategorized' | 'pending' | 'month' | '30d'>('all');
  let reviewQueue = $state<ReviewQueueResponse | null>(null);
  let reviewBusy = $state(false);
  let merchantModalName = $state('');
  let focusedRowIdx = $state(-1);
  let reviewReasonsByTxnID = $derived.by(() => {
    const map = new Map<string, string[]>();
    for (const item of reviewQueue?.items ?? []) {
      map.set(item.transaction.id, item.reasons);
    }
    return map;
  });
  let showFilters = $state(false);
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  const PAGE_SIZE = 50;
  let fetchSeq = 0;
  let isDesktopTable = $state(
    typeof window !== 'undefined' ? window.matchMedia('(min-width: 1024px)').matches : true
  );
  let loadMoreSentinel = $state<HTMLDivElement | null>(null);
  let lastDataVer = ui.dataVersion;
  let lastCatAction = $state<{ txn: Transaction; categoryID: string; categoryName: string } | null>(null);
  let catTxn = $state<Transaction | null>(null);
  let catBusy = $state(false);
  let catError = $state('');

  let categoryColorByID = $derived.by(() => {
    const map = new Map<string, string>();
    for (const g of groups) {
      for (const c of g.categories) {
        if (c.color) map.set(c.id, c.color);
      }
    }
    return map;
  });

  let activeFilterCount = $derived.by(() => {
    let n = 0;
    if (filterAccount) n++;
    if (filterCategory) n++;
    if (filterTag) n++;
    if (filterType) n++;
    if (filterMinAmt.trim()) n++;
    if (filterMaxAmt.trim()) n++;
    if (filterStart) n++;
    if (filterEnd) n++;
    if (filterStatus) n++;
    return n;
  });

  let isDateSorted = $derived(sortBy === 'date_desc' || sortBy === 'date_asc');

  let groupedTransactions = $derived.by(() => {
    if (!isDateSorted) return [];
    const map = new Map<string, { date: string; heading: string; items: Transaction[]; netCents: number }>();
    for (const t of transactions) {
      let g = map.get(t.date);
      if (!g) {
        g = { date: t.date, heading: formatDateHeading(t.date), items: [], netCents: 0 };
        map.set(t.date, g);
      }
      g.items.push(t);
      if (t.type !== 'transfer') {
        g.netCents += t.amount_cents;
      }
    }
    return Array.from(map.values());
  });

  function onSearchInput() {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      void loadTxns(false);
    }, 250);
  }

  function resetAllFilters() {
    search = '';
    filterAccount = '';
    filterCategory = '';
    filterTag = '';
    filterStart = '';
    filterEnd = '';
    filterStatus = '';
    filterType = '';
    filterMinAmt = '';
    filterMaxAmt = '';
    activeChip = 'all';
    void loadTxns(false);
  }

  $effect(() => {
    const ver = ui.dataVersion;
    if (ver !== lastDataVer) {
      lastDataVer = ver;
      void loadTxns(false);
    }
  });

  onDestroy(() => {
    if (searchTimer) clearTimeout(searchTimer);
  });

  let selectedIDs = $state<string[]>([]);
  let bulkCategoryID = $state('');
  let bulkTagID = $state('');
  let bulkBusy = $state(false);

  let editTxn = $state<Transaction | null>(null);
  let editDate = $state('');
  let editDesc = $state('');
  let editAmount = $state('');
  let editType = $state<Transaction['type']>('expense');
  let editNotes = $state('');
  let editExcluded = $state(false);

  let splitTxn = $state<Transaction | null>(null);
  let splitRows = $state<{ category_id: string; amount: string; notes: string }[]>([]);
  let splitError = $state('');

  let tagTxn = $state<Transaction | null>(null);
  let selectedTagIDs = $state<string[]>([]);

  let recurringRules = $state<RecurringRule[]>([]);
  let recurringRuleByID = $derived(new Map(recurringRules.map((r) => [r.id, r])));
  let editLinkedRule = $derived(
    editTxn?.recurring_rule_id ? (recurringRuleByID.get(editTxn.recurring_rule_id) ?? null) : null
  );
  let recurringModalOpen = $state(false);
  let recurringSourceTxn = $state<Transaction | null>(null);
  let recurringEditRule = $state<RecurringRule | null>(null);
  let recurringLinkedTxnID = $state('');
  let linkExistingRuleID = $state('');
  let actionSheetTxn = $state<Transaction | null>(null);
  let desktopMenu = $state<{ txn: Transaction; top: number; right: number } | null>(null);

  function openDesktopMenu(txn: Transaction, e: MouseEvent) {
    if (desktopMenu?.txn.id === txn.id) {
      desktopMenu = null;
      return;
    }
    const el = e.currentTarget as HTMLElement;
    const rect = el.getBoundingClientRect();
    const right = Math.max(12, window.innerWidth - rect.right);
    const estHeight = 240;
    const top =
      rect.bottom + estHeight > window.innerHeight
        ? Math.max(12, rect.top - 236)
        : rect.bottom + 6;
    desktopMenu = { txn, top, right };
  }

  function closeDesktopMenu() {
    desktopMenu = null;
  }

  function runDesktopAction(fn: (t: Transaction) => void) {
    const t = desktopMenu?.txn;
    desktopMenu = null;
    if (t) fn(t);
  }

  function runSheetAction(fn: (t: Transaction) => void) {
    const t = actionSheetTxn;
    actionSheetTxn = null;
    if (t) fn(t);
  }

  let showAdd = $state(false);
  let addAccountID = $state('');
  let addDate = $state(todayISO());
  let addDesc = $state('');
  let addAmount = $state('-0.00');
  let addCategoryID = $state('');
  let addType = $state<Transaction['type']>('expense');
  let addNotes = $state('');

  let showCSV = $state(false);
  let csvFile = $state<File | null>(null);
  let csvHeaders = $state<string[]>([]);
  let csvAccountID = $state('');
  let csvDateCol = $state(0);
  let csvDescCol = $state(1);
  let csvMode = $state<'single' | 'split'>('single');
  let csvAmountCol = $state(2);
  let csvDebitCol = $state(2);
  let csvCreditCol = $state(3);
  let csvHasHeader = $state(true);
  let csvInvertSign = $state(false);
  let csvResult = $state<CSVImportResult | null>(null);

  let showOFX = $state(false);
  let ofxFile = $state<File | null>(null);
  let ofxAccountID = $state('');
  let ofxUpdateBalance = $state(true);
  let ofxBusy = $state(false);
  let ofxResult = $state<OFXImportResult | null>(null);

  let allCategories = $derived.by(() => {
    const out: { group: string; cat: Category }[] = [];
    for (const g of groups) {
      for (const c of g.categories) {
        out.push({ group: g.name, cat: c });
      }
    }
    return out;
  });

  async function loadMeta() {
    const cachedAccs = getCachedApi<{ accounts: Account[] }>('/accounts');
    const cachedCats = getCachedApi<{ groups: CategoryGroup[] }>('/categories');
    const cachedTags = getCachedApi<{ tags: Tag[] }>('/tags');
    if (cachedAccs && accounts.length === 0) {
      accounts = cachedAccs.accounts;
      if (!addAccountID && accounts.length > 0) addAccountID = accounts[0].id;
      if (!csvAccountID && accounts.length > 0) csvAccountID = accounts[0].id;
      if (!ofxAccountID && accounts.length > 0) ofxAccountID = accounts[0].id;
    }
    if (cachedCats && groups.length === 0) groups = cachedCats.groups;
    if (cachedTags && tags.length === 0) tags = cachedTags.tags;

    const [accRes, catRes, tagRes] = await Promise.all([
      api.listAccounts(),
      api.listCategories(),
      api.listTags()
    ]);
    accounts = accRes.accounts;
    groups = catRes.groups;
    tags = tagRes.tags;
    if (!addAccountID && accounts.length > 0) addAccountID = accounts[0].id;
    if (!csvAccountID && accounts.length > 0) csvAccountID = accounts[0].id;
    if (!ofxAccountID && accounts.length > 0) ofxAccountID = accounts[0].id;
  }

  $effect(() => {
    if (typeof window === 'undefined') return;
    const mq = window.matchMedia('(min-width: 1024px)');
    isDesktopTable = mq.matches;
    const onChange = (e: MediaQueryListEvent) => {
      isDesktopTable = e.matches;
    };
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  });

  $effect(() => {
    const el = loadMoreSentinel;
    if (!el || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting) && !loading && !loadingMore && transactions.length < total) {
          void loadTxns(true);
        }
      },
      { rootMargin: '400px 0px' }
    );
    io.observe(el);
    return () => io.disconnect();
  });

  async function loadTxns(append = false) {
    if (append && (loadingMore || loading || transactions.length >= total)) {
      return;
    }
    const seq = ++fetchSeq;
    const nextOffset = append ? transactions.length : 0;
    const minCentsVal = filterMinAmt.trim() ? Math.abs(dollarsToCents(filterMinAmt)) : 0;
    const maxCentsVal = filterMaxAmt.trim() ? Math.abs(dollarsToCents(filterMaxAmt)) : 0;
    const minCents = filterMinAmt.trim() ? String(minCentsVal) : '';
    const maxCents = filterMaxAmt.trim() ? String(maxCentsVal) : '';
    const params: Record<string, string> = {
      search,
      account_id: filterAccount,
      category_id: filterCategory,
      tag_id: filterTag,
      start_date: filterStart,
      end_date: filterEnd,
      type: filterType,
      min_amount_cents: minCents && Number.isFinite(Number(minCents)) ? minCents : '',
      max_amount_cents: maxCents && Number.isFinite(Number(maxCents)) ? maxCents : '',
      status: filterStatus,
      unreviewed: activeChip === 'review' ? 'true' : '',
      sort: sortBy,
      limit: String(PAGE_SIZE),
      offset: String(nextOffset)
    };
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) {
      if (v) qs.set(k, v);
    }

    if (append) {
      loadingMore = true;
    } else {
      offset = 0;
      const cached = getCachedApi<{ transactions: Transaction[]; total: number }>(`/transactions?${qs.toString()}`);
      if (cached) {
        transactions = cached.transactions;
        total = cached.total;
        offset = cached.transactions.length;
        loading = false;
      } else {
        loading = true;
      }
    }
    error = '';
    try {
      const res = await api.listTransactions(params);
      if (seq !== fetchSeq) return;
      if (append) {
        const seen = new Set(transactions.map((t) => t.id));
        const fresh = res.transactions.filter((t) => !seen.has(t.id));
        transactions = [...transactions, ...fresh];
      } else {
        transactions = res.transactions;
        selectedIDs = [];
      }
      total = res.total;
      offset = transactions.length;
    } catch (err) {
      if (seq !== fetchSeq) return;
      error = err instanceof Error ? err.message : 'Failed to load transactions';
    } finally {
      if (seq === fetchSeq) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  function openSplit(txn: Transaction) {
    splitTxn = txn;
    splitError = '';
    if (txn.splits && txn.splits.length > 0) {
      splitRows = txn.splits.map((s) => ({
        category_id: s.category_id ?? '',
        amount: (s.amount_cents / 100).toFixed(2),
        notes: s.notes ?? ''
      }));
    } else {
      const half = Math.trunc(txn.amount_cents / 2);
      const rest = txn.amount_cents - half;
      splitRows = [
        { category_id: txn.category_id ?? '', amount: (half / 100).toFixed(2), notes: '' },
        { category_id: '', amount: (rest / 100).toFixed(2), notes: '' }
      ];
    }
  }

  let splitRemainingCents = $derived.by(() => {
    if (!splitTxn) return 0;
    const sum = splitRows.reduce((acc, r) => acc + dollarsToCents(r.amount), 0);
    return splitTxn.amount_cents - sum;
  });

  async function saveSplits(e: Event) {
    e.preventDefault();
    if (!splitTxn) return;
    if (splitRows.length > 0 && splitRemainingCents !== 0) {
      splitError = `Split sum must equal parent amount (remaining: ${formatMoney(splitRemainingCents)})`;
      return;
    }
    try {
      await api.replaceSplits(
        splitTxn.id,
        splitRows.map((r) => ({
          category_id: r.category_id || null,
          amount_cents: dollarsToCents(r.amount),
          notes: r.notes || undefined
        }))
      );
      splitTxn = null;
      await loadTxns();
    } catch (err) {
      splitError = err instanceof Error ? err.message : 'Failed to save splits';
    }
  }

  async function clearSplits() {
    if (!splitTxn) return;
    await api.replaceSplits(splitTxn.id, []);
    splitTxn = null;
    await loadTxns();
  }

  function openTags(txn: Transaction) {
    tagTxn = txn;
    selectedTagIDs = (txn.tags ?? []).map((t) => t.id);
  }

  function toggleTagID(id: string) {
    if (selectedTagIDs.includes(id)) {
      selectedTagIDs = selectedTagIDs.filter((x) => x !== id);
    } else {
      selectedTagIDs = [...selectedTagIDs, id];
    }
  }

  async function saveTags() {
    if (!tagTxn) return;
    try {
      await api.replaceTransactionTags(tagTxn.id, selectedTagIDs);
      tagTxn = null;
      await loadTxns();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save tags';
    }
  }

  async function handleCreate(e: Event) {
    e.preventDefault();
    try {
      let cents = dollarsToCents(addAmount);
      if (addType === 'expense' && cents > 0) cents = -cents;
      await api.createTransaction({
        account_id: addAccountID,
        date: addDate,
        amount_cents: cents,
        display_name: addDesc,
        category_id: addCategoryID || undefined,
        type: addType,
        notes: addNotes || undefined
      });
      showAdd = false;
      addDesc = '';
      addAmount = '-0.00';
      addNotes = '';
      await loadTxns();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create transaction';
    }
  }

  async function changeCategory(txn: Transaction, categoryID: string) {
    try {
      const updated = await api.updateTransaction(txn.id, {
        category_id: categoryID,
        clear_category: categoryID === ''
      });
      transactions = transactions.map((t) => (t.id === txn.id ? updated : t));
      if (categoryID) {
        const catName = allCategories.find((c) => c.cat.id === categoryID)?.cat.name ?? 'Category';
        lastCatAction = { txn: updated, categoryID, categoryName: catName };
      } else {
        lastCatAction = null;
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update category';
    }
  }

  function openCategorize(txn: Transaction) {
    catTxn = txn;
    catError = '';
  }

  function closeCategorize() {
    if (catBusy) return;
    catTxn = null;
    catError = '';
  }

  async function selectCategoryFromPicker(
    categoryID: string,
    opts: { applySimilar: boolean; createRule: boolean }
  ) {
    if (!catTxn || catBusy) return;
    const target = catTxn;
    const applySimilar = categoryID !== '' && opts.applySimilar;
    const createRule = categoryID !== '' && opts.createRule;
    catBusy = true;
    catError = '';
    try {
      const updated = await api.updateTransaction(target.id, {
        category_id: categoryID,
        clear_category: categoryID === '',
        apply_to_similar: applySimilar,
        create_rule: createRule
      });
      transactions = transactions.map((t) => (t.id === target.id ? updated : t));
      const catName = updated.category_name || 'Uncategorized';
      if (applySimilar || createRule) {
        const parts: string[] = [];
        if (applySimilar) parts.push(`updated ${updated.similar_updated ?? 0} similar`);
        if (createRule) parts.push(updated.rule_created ? 'saved auto-rule' : 'rule already exists');
        notice = `${target.display_name} → ${catName} (${parts.join(', ')}).`;
        if (applySimilar) await loadTxns(false);
      } else if (categoryID) {
        lastCatAction = { txn: updated, categoryID, categoryName: catName };
      } else {
        lastCatAction = null;
      }
      catTxn = null;
    } catch (err) {
      catError = err instanceof Error ? err.message : 'Failed to update category';
    } finally {
      catBusy = false;
    }
  }

  async function applyLastCatExtra(applySimilar: boolean, createRule: boolean) {
    if (!lastCatAction) return;
    const { txn, categoryID, categoryName } = lastCatAction;
    try {
      const res = await api.updateTransaction(txn.id, {
        category_id: categoryID,
        apply_to_similar: applySimilar,
        create_rule: createRule
      });
      const parts: string[] = [];
      if (applySimilar) parts.push(`updated ${res.similar_updated ?? 0} similar`);
      if (createRule) parts.push(res.rule_created ? 'saved auto-rule' : 'rule already exists');
      notice = `${txn.display_name} → ${categoryName} (${parts.join(', ')}).`;
      lastCatAction = null;
      if (applySimilar) await loadTxns(false);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Action failed';
    }
  }

  async function handleAutoCategorize() {
    autoCatBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.autoCategorizeTransactions();
      if (res.categorized > 0) {
        const parts: string[] = [];
        if (res.by_rules > 0) parts.push(`${res.by_rules} by rules`);
        if (res.by_history > 0) parts.push(`${res.by_history} from history`);
        if (res.by_heuristic > 0) parts.push(`${res.by_heuristic} by merchant match`);
        const detail = parts.length > 0 ? ` (${parts.join(', ')})` : '';
        notice = `Auto-categorized ${res.categorized} of ${res.scanned} uncategorized transactions${detail}.`;
      } else {
        notice = 'No new category matches found for uncategorized transactions.';
      }
      await loadTxns(false);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Auto-categorize failed';
    } finally {
      autoCatBusy = false;
    }
  }

  async function handleDelete(txn: Transaction) {
    const ok = await ui.confirmDialog({
      title: 'Delete transaction',
      message: `Remove "${txn.display_name}" (${formatMoney(txn.amount_cents, txn.currency)}) from your ledger?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteTransaction(txn.id);
      ui.toast.success(`Deleted "${txn.display_name}"`);
      await loadTxns();
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to delete transaction';
      error = msg;
      ui.toast.error(msg);
    }
  }

  async function onCSVSelect(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0] ?? null;
    csvFile = f;
    csvResult = null;
    csvHeaders = [];
    if (!f) return;
    const text = await f.slice(0, 4096).text();
    const firstLine = text.split(/\r?\n/)[0] ?? '';
    csvHeaders = firstLine.split(',').map((h) => h.replace(/^"|"$/g, '').trim());
  }

  async function handleOFXImport(e: Event) {
    e.preventDefault();
    if (!ofxFile || !ofxAccountID) return;
    ofxBusy = true;
    error = '';
    const form = new FormData();
    form.set('file', ofxFile);
    form.set('account_id', ofxAccountID);
    form.set('update_balance', String(ofxUpdateBalance));
    try {
      ofxResult = await api.importOFX(form);
      await loadTxns(false);
    } catch (err) {
      error = err instanceof Error ? err.message : 'OFX/QFX import failed';
    } finally {
      ofxBusy = false;
    }
  }

  async function handleCSVImport(e: Event) {
    e.preventDefault();
    if (!csvFile || !csvAccountID) return;
    const form = new FormData();
    form.set('file', csvFile);
    form.set('account_id', csvAccountID);
    form.set('date_col', String(csvDateCol));
    form.set('description_col', String(csvDescCol));
    form.set('has_header', String(csvHasHeader));
    form.set('invert_sign', String(csvInvertSign));
    if (csvMode === 'single') {
      form.set('amount_col', String(csvAmountCol));
    } else {
      form.set('amount_col', '-1');
      form.set('debit_col', String(csvDebitCol));
      form.set('credit_col', String(csvCreditCol));
    }
    try {
      csvResult = await api.importCSV(form);
      await loadTxns();
    } catch (err) {
      error = err instanceof Error ? err.message : 'CSV import failed';
    }
  }

  async function loadReviewQueue() {
    try {
      reviewQueue = await api.getReviewQueue(false);
    } catch {
      // Non-fatal
    }
  }

  async function handleMarkReviewed(ids: string[], reviewed = true) {
    if (ids.length === 0) return;
    reviewBusy = true;
    try {
      await api.markTransactionsReviewed(ids, reviewed);
      ui.toast.success(`Marked ${ids.length} transaction${ids.length === 1 ? '' : 's'} ${reviewed ? 'reviewed' : 'unreviewed'}`);
      await Promise.all([loadReviewQueue(), loadTxns(false)]);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update review status';
    } finally {
      reviewBusy = false;
    }
  }

  async function handleConfirmTransferLink(id1: string, id2: string) {
    reviewBusy = true;
    try {
      await api.linkTransferPair(id1, id2);
      ui.toast.success('Transfer pair linked');
      await Promise.all([loadReviewQueue(), loadTxns(false)]);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to link transfer';
    } finally {
      reviewBusy = false;
    }
  }

  function onLedgerKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape' && desktopMenu) {
      desktopMenu = null;
      return;
    }
    const tag = (e.target as HTMLElement | null)?.tagName;
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (e.target as HTMLElement | null)?.isContentEditable) return;
    if (e.metaKey || e.ctrlKey || e.altKey || transactions.length === 0) return;
    if (e.key === 'j') {
      focusedRowIdx = Math.min(transactions.length - 1, focusedRowIdx + 1);
    } else if (e.key === 'k') {
      focusedRowIdx = Math.max(0, focusedRowIdx <= 0 ? 0 : focusedRowIdx - 1);
    } else if (e.key === 'r' && focusedRowIdx >= 0 && transactions[focusedRowIdx]) {
      const t = transactions[focusedRowIdx];
      void handleMarkReviewed([t.id], !t.reviewed_at);
    } else if (e.key === 'c' && focusedRowIdx >= 0 && transactions[focusedRowIdx]) {
      openCategorize(transactions[focusedRowIdx]);
    } else if (e.key === 's' && focusedRowIdx >= 0 && transactions[focusedRowIdx]) {
      openSplit(transactions[focusedRowIdx]);
    }
  }

  function applyQuickChip(chip: 'all' | 'review' | 'uncategorized' | 'pending' | 'month' | '30d') {
    activeChip = chip;
    filterCategory = '';
    filterStatus = '';
    filterStart = '';
    filterEnd = '';
    const today = new Date();
    if (chip === 'uncategorized') {
      filterCategory = 'uncategorized';
    } else if (chip === 'pending') {
      filterStatus = 'pending';
    } else if (chip === 'month') {
      const m = today.toISOString().slice(0, 7);
      filterStart = `${m}-01`;
      filterEnd = todayISO();
    } else if (chip === '30d') {
      const start = new Date(today.getTime() - 30 * 86400 * 1000);
      filterStart = start.toISOString().slice(0, 10);
      filterEnd = todayISO();
    }
    if (chip === 'review') {
      void loadReviewQueue();
    }
    void loadTxns(false);
  }

  let allSelected = $derived(transactions.length > 0 && selectedIDs.length === transactions.length);

  function toggleSelect(id: string) {
    if (selectedIDs.includes(id)) {
      selectedIDs = selectedIDs.filter((x) => x !== id);
    } else {
      selectedIDs = [...selectedIDs, id];
    }
  }

  function toggleSelectAll() {
    if (allSelected) {
      selectedIDs = [];
    } else {
      selectedIDs = transactions.map((t) => t.id);
    }
  }

  async function runBulk(body: {
    category_id?: string | null;
    clear_category?: boolean;
    add_tag_id?: string;
    type?: Transaction['type'];
    is_excluded_from_budget?: boolean;
  }) {
    if (selectedIDs.length === 0) return;
    bulkBusy = true;
    error = '';
    try {
      await api.bulkUpdateTransactions({ ids: selectedIDs, ...body });
      selectedIDs = [];
      bulkCategoryID = '';
      bulkTagID = '';
      await loadTxns(false);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Bulk update failed';
    } finally {
      bulkBusy = false;
    }
  }

  async function ensureRecurringRules() {
    const cached = getCachedApi<{ rules: RecurringRule[] }>('/recurring');
    if (cached) recurringRules = cached.rules;
    try {
      const res = await api.listRecurring();
      recurringRules = res.rules;
    } catch {
      // non-fatal
    }
  }

  async function openRecurringForTxn(txn: Transaction) {
    await ensureRecurringRules();
    recurringLinkedTxnID = txn.id;
    if (txn.recurring_rule_id) {
      const found = recurringRuleByID.get(txn.recurring_rule_id) ?? recurringRules.find((r) => r.id === txn.recurring_rule_id) ?? null;
      if (found) {
        recurringEditRule = found;
        recurringSourceTxn = null;
        recurringModalOpen = true;
        return;
      }
    }
    recurringEditRule = null;
    recurringSourceTxn = txn;
    recurringModalOpen = true;
  }

  function closeRecurringModal() {
    recurringModalOpen = false;
    recurringSourceTxn = null;
    recurringEditRule = null;
    recurringLinkedTxnID = '';
  }

  async function handleUnlinkRecurring(txnID: string, closeModal = false) {
    try {
      const updated = await api.updateTransaction(txnID, { clear_recurring_rule: true });
      transactions = transactions.map((t) => (t.id === updated.id ? updated : t));
      if (editTxn?.id === updated.id) editTxn = updated;
      notice = 'Unlinked transaction from recurring rule.';
      if (closeModal) closeRecurringModal();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to unlink recurring rule';
    }
  }

  async function handleLinkExistingRule(txnID: string, ruleID: string) {
    if (!ruleID) return;
    try {
      const updated = await api.updateTransaction(txnID, { recurring_rule_id: ruleID });
      transactions = transactions.map((t) => (t.id === updated.id ? updated : t));
      if (editTxn?.id === updated.id) editTxn = updated;
      linkExistingRuleID = '';
      notice = 'Linked transaction to recurring rule.';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to link recurring rule';
    }
  }

  function openEdit(txn: Transaction) {
    editTxn = txn;
    editDate = txn.date;
    editDesc = txn.display_name;
    editAmount = (txn.amount_cents / 100).toFixed(2);
    editType = txn.type;
    editNotes = txn.notes ?? '';
    editExcluded = txn.is_excluded_from_budget;
    linkExistingRuleID = '';
    void ensureRecurringRules();
  }

  async function saveEdit(e: Event) {
    e.preventDefault();
    if (!editTxn) return;
    try {
      const updated = await api.updateTransaction(editTxn.id, {
        date: editDate,
        display_name: editDesc.trim(),
        amount_cents: dollarsToCents(editAmount),
        type: editType,
        notes: editNotes.trim() || null,
        is_excluded_from_budget: editExcluded
      });
      transactions = transactions.map((t) => (t.id === updated.id ? updated : t));
      editTxn = null;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update transaction';
    }
  }

  onMount(async () => {
    if (initialAccountID) {
      filterAccount = initialAccountID;
    }
    if (initialCategoryID) {
      filterCategory = initialCategoryID;
    }
    if (initialMonth) {
      filterStart = `${initialMonth}-01`;
      const [y, m] = initialMonth.split('-').map(Number);
      const lastDay = new Date(Date.UTC(y, m, 0)).getUTCDate();
      filterEnd = `${initialMonth}-${String(lastDay).padStart(2, '0')}`;
    } else {
      if (initialStartDate) filterStart = initialStartDate;
      if (initialEndDate) filterEnd = initialEndDate;
    }
    if (initialSearch) {
      search = initialSearch;
    }
    void loadReviewQueue();
    if (initialTagID) {
      filterTag = initialTagID;
    }
    if (initialAccountID || initialCategoryID || initialMonth || initialStartDate || initialEndDate || initialSearch || initialTagID) {
      onClearInitialFilters?.();
    }
    await Promise.all([loadMeta(), loadTxns()]);
  });
</script>

<svelte:window onkeydown={onLedgerKeyDown} onscroll={closeDesktopMenu} onresize={closeDesktopMenu} />

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Transactions</h2>
      <p class="text-sm text-slate-400">{total} total records</p>
    </div>
    <div class="flex flex-wrap gap-2">
      <button
        onclick={handleAutoCategorize}
        disabled={autoCatBusy}
        class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-sm text-emerald-200 hover:bg-emerald-500/20 disabled:opacity-60"
        title="Auto-categorize uncategorized transactions using rules, history, and merchant matching"
      >
        <Sparkles class="h-4 w-4" />
        {autoCatBusy ? 'Categorizing...' : 'Auto-Categorize'}
      </button>
      <button
        onclick={() => {
          ofxResult = null;
          ofxFile = null;
          showOFX = true;
        }}
        class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-sm text-sky-200 hover:bg-sky-500/20"
      >
        <Upload class="h-4 w-4" />
        Import OFX/QFX
      </button>
      <button
        onclick={() => {
          csvResult = null;
          showCSV = true;
        }}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-200 hover:bg-slate-800"
      >
        <Upload class="h-4 w-4" />
        Import CSV
      </button>
      <button
        onclick={() => (showAdd = true)}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-slate-950 hover:bg-emerald-400"
      >
        <Plus class="h-4 w-4" />
        Add
      </button>
    </div>
  </div>

  <!-- Search, Quick Filter Chips, Filter Toggle & Sort -->
  <div class="space-y-2.5">
    <div class="flex flex-wrap items-center gap-2">
      <div class="relative min-w-[200px] flex-1">
        <Search class="absolute top-2.5 left-3 h-4 w-4 text-slate-500" />
        <input
          bind:value={search}
          oninput={onSearchInput}
          aria-label="Search transactions"
          placeholder="Search description, merchant, notes..."
          class="w-full rounded-lg border border-slate-700 bg-slate-900 py-2 pr-3 pl-9 text-sm text-white outline-none focus:border-emerald-500"
        />
      </div>
      <button
        type="button"
        onclick={() => (showFilters = !showFilters)}
        class="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition {showFilters || activeFilterCount > 0
          ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
          : 'border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800'}"
      >
        <SlidersHorizontal class="h-3.5 w-3.5" />
        Filters
        {#if activeFilterCount > 0}
          <span class="rounded-full bg-emerald-500 px-1.5 py-0.5 text-[10px] font-bold text-slate-950 tabular-nums">
            {activeFilterCount}
          </span>
        {/if}
      </button>
      <select
        bind:value={sortBy}
        onchange={() => loadTxns(false)}
        aria-label="Sort transactions"
        class="min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-slate-200"
      >
        <option value="date_desc">Sort: Newest</option>
        <option value="date_asc">Sort: Oldest</option>
        <option value="amount_desc">Sort: Largest Inflow</option>
        <option value="amount_asc">Sort: Largest Expense</option>
      </select>
    </div>

    <div class="no-scrollbar flex max-w-full flex-nowrap items-center gap-1.5 overflow-x-auto pb-0.5">
      {#each [
        { id: 'all', label: 'All' },
        { id: 'review', label: `Needs Review${reviewQueue?.counts.unreviewed ? ` (${reviewQueue.counts.unreviewed})` : ''}` },
        { id: 'uncategorized', label: 'Uncategorized' },
        { id: 'pending', label: 'Pending' },
        { id: 'month', label: 'This Month' },
        { id: '30d', label: 'Last 30d' }
      ] as chip}
        <button
          onclick={() => applyQuickChip(chip.id as 'all' | 'review' | 'uncategorized' | 'pending' | 'month' | '30d')}
          class="shrink-0 whitespace-nowrap rounded-full border px-3 py-1 text-xs font-medium transition {activeChip === chip.id
            ? 'border-emerald-500/50 bg-emerald-500/15 text-emerald-300'
            : chip.id === 'review' && (reviewQueue?.counts.unreviewed ?? 0) > 0
              ? 'border-amber-500/40 bg-amber-500/10 text-amber-200 hover:bg-amber-500/20'
              : 'border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200'}"
        >
          {chip.label}
        </button>
      {/each}
      {#if activeChip === 'review' && transactions.length > 0}
        <button
          type="button"
          disabled={reviewBusy}
          onclick={() => handleMarkReviewed(transactions.map((t) => t.id), true)}
          class="ml-auto inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-emerald-500 px-3 py-1 text-[11px] font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
        >
          <Check class="h-3 w-3" /> Mark Visible Reviewed
        </button>
      {/if}

      {#if !showFilters && activeFilterCount > 0}
        <button
          type="button"
          onclick={resetAllFilters}
          class="ml-1 inline-flex items-center gap-1 rounded-full border border-slate-700 px-2.5 py-1 text-[11px] text-slate-400 hover:text-white"
        >
          <X class="h-3 w-3" /> Reset filters
        </button>
      {/if}
    </div>

    {#if activeChip === 'review' && reviewQueue && reviewQueue.transfer_suggestions.length > 0}
      <div class="space-y-2 rounded-xl border border-sky-500/35 bg-sky-500/10 p-3">
        <div class="text-xs font-semibold text-sky-200">
          Suggested Transfer &amp; Card Payment Pairs ({reviewQueue.transfer_suggestions.length})
        </div>
        {#each reviewQueue.transfer_suggestions.slice(0, 5) as sug (sug.transaction_id_1 + sug.transaction_id_2)}
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-800/80 bg-slate-950/60 px-3 py-2 text-[11px]">
            <div class="min-w-0">
              <span class="font-medium text-white">{formatMoney(sug.amount_cents)}</span>
              <span class="mx-1.5 text-slate-500">·</span>
              <span class="text-slate-300">{sug.account_name_1} ({sug.date_1}) ↔ {sug.account_name_2} ({sug.date_2})</span>
              <span class="ml-1.5 rounded bg-sky-500/20 px-1.5 py-0.5 text-[10px] text-sky-200">{sug.reason}</span>
            </div>
            <button
              type="button"
              disabled={reviewBusy}
              onclick={() => handleConfirmTransferLink(sug.transaction_id_1, sug.transaction_id_2)}
              class="shrink-0 rounded-lg bg-sky-500 px-2.5 py-1 text-[11px] font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
            >
              Link Transfer
            </button>
          </div>
        {/each}
      </div>
    {/if}

    {#if showFilters}
      <div class="grid grid-cols-1 items-end gap-2.5 rounded-xl border border-slate-800 bg-slate-900/70 p-3.5 sm:grid-cols-2 lg:grid-cols-4">
        <div class="min-w-0">
          <label for="txn-f-account" class="mb-1 block text-[11px] font-medium text-slate-400">Account</label>
          <select
            id="txn-f-account"
            bind:value={filterAccount}
            onchange={() => loadTxns(false)}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          >
            <option value="">All Accounts</option>
            {#each accounts as acc}
              <option value={acc.id}>{acc.name}</option>
            {/each}
          </select>
        </div>
        <div class="min-w-0">
          <label for="txn-f-category" class="mb-1 block text-[11px] font-medium text-slate-400">Category</label>
          <select
            id="txn-f-category"
            bind:value={filterCategory}
            onchange={() => loadTxns(false)}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          >
            <option value="">All Categories</option>
            <option value="uncategorized">Uncategorized</option>
            {#each allCategories as item}
              <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
            {/each}
          </select>
        </div>
        <div class="min-w-0">
          <label for="txn-f-tag" class="mb-1 block text-[11px] font-medium text-slate-400">Tag</label>
          <select
            id="txn-f-tag"
            bind:value={filterTag}
            onchange={() => loadTxns(false)}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          >
            <option value="">All Tags</option>
            {#each tags as tg}
              <option value={tg.id}>#{tg.name}</option>
            {/each}
          </select>
        </div>
        <div class="min-w-0">
          <label for="txn-f-type" class="mb-1 block text-[11px] font-medium text-slate-400">Type</label>
          <select
            id="txn-f-type"
            bind:value={filterType}
            onchange={() => loadTxns(false)}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          >
            <option value="">All Types</option>
            <option value="expense">Expenses</option>
            <option value="income">Income</option>
            <option value="transfer">Transfers</option>
          </select>
        </div>
        <div class="min-w-0">
          <label for="txn-f-start" class="mb-1 block text-[11px] font-medium text-slate-400">Start Date</label>
          <input
            id="txn-f-start"
            type="date"
            bind:value={filterStart}
            onchange={() => loadTxns(false)}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          />
        </div>
        <div class="min-w-0">
          <label for="txn-f-end" class="mb-1 block text-[11px] font-medium text-slate-400">End Date</label>
          <input
            id="txn-f-end"
            type="date"
            bind:value={filterEnd}
            onchange={() => loadTxns(false)}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          />
        </div>
        <div class="min-w-0">
          <label for="txn-f-min" class="mb-1 block text-[11px] font-medium text-slate-400">Min Amount</label>
          <MoneyInput
            id="txn-f-min"
            prefix="$"
            allowCents={false}
            bind:value={filterMinAmt}
            oninput={() => void loadTxns(false)}
            placeholder="0"
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          />
        </div>
        <div class="min-w-0">
          <label for="txn-f-max" class="mb-1 block text-[11px] font-medium text-slate-400">Max Amount</label>
          <div class="flex gap-2">
            <MoneyInput
              id="txn-f-max"
              prefix="$"
              allowCents={false}
              bind:value={filterMaxAmt}
              oninput={() => void loadTxns(false)}
              placeholder="Any"
              class="min-w-0 max-w-full flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
            />
            {#if activeFilterCount > 0}
              <button
                type="button"
                onclick={resetAllFilters}
                class="shrink-0 rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800"
              >
                Reset
              </button>
            {/if}
          </div>
        </div>
      </div>
    {/if}
  </div>

  {#if lastCatAction}
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-sky-500/40 bg-sky-500/10 px-4 py-2 text-xs text-sky-200">
      <span class="min-w-0 break-words">
        Updated <strong>{lastCatAction.txn.display_name}</strong> → <strong>{lastCatAction.categoryName}</strong>
      </span>
      <div class="flex flex-wrap items-center gap-2">
        <button onclick={() => applyLastCatExtra(true, false)} class="rounded border border-sky-400/50 bg-sky-500/20 px-2.5 py-1 font-medium text-sky-100 hover:bg-sky-500/30">
          Apply to similar
        </button>
        <button onclick={() => applyLastCatExtra(false, true)} class="rounded border border-emerald-400/50 bg-emerald-500/20 px-2.5 py-1 font-medium text-emerald-100 hover:bg-emerald-500/30">
          Save Rule
        </button>
        <button onclick={() => (lastCatAction = null)} class="text-slate-300 hover:text-white">
          <X class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>
  {/if}

  {#if selectedIDs.length > 0}
    <div class="flex flex-wrap items-center gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-2.5 text-xs">
      <span class="font-semibold text-emerald-200">{selectedIDs.length} selected</span>
      <select
        bind:value={bulkCategoryID}
        aria-label="Bulk set category"
        class="min-w-0 max-w-full rounded-md border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 sm:max-w-[220px]"
      >
        <option value="">Set Category...</option>
        {#each allCategories as item}
          <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
        {/each}
      </select>
      {#if bulkCategoryID}
        <button disabled={bulkBusy} onclick={() => runBulk({ category_id: bulkCategoryID })} class="rounded bg-emerald-500 px-2.5 py-1 font-semibold text-slate-950">Apply</button>
      {/if}
      <select
        bind:value={bulkTagID}
        aria-label="Bulk add tag"
        class="min-w-0 max-w-full rounded-md border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 sm:max-w-[220px]"
      >
        <option value="">Add Tag...</option>
        {#each tags as tg}
          <option value={tg.id}>#{tg.name}</option>
        {/each}
      </select>
      {#if bulkTagID}
        <button disabled={bulkBusy} onclick={() => runBulk({ add_tag_id: bulkTagID })} class="rounded bg-sky-500 px-2.5 py-1 font-semibold text-slate-950">Tag</button>
      {/if}
      <button disabled={bulkBusy} onclick={() => runBulk({ type: 'transfer' })} class="rounded border border-slate-700 bg-slate-900 px-2.5 py-1 text-slate-200 hover:bg-slate-800">Mark Transfer</button>
      <button disabled={bulkBusy} onclick={() => runBulk({ is_excluded_from_budget: true })} class="rounded border border-slate-700 bg-slate-900 px-2.5 py-1 text-slate-200 hover:bg-slate-800">Exclude Budget</button>
      <button onclick={() => (selectedIDs = [])} class="ml-auto text-slate-300 hover:text-white underline">Clear</button>
    </div>
  {/if}

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  <div class="rounded-2xl border border-slate-800 bg-slate-900/80">
    {#if loading && transactions.length === 0}
      <div class="p-8 text-center text-sm text-slate-500">Loading transactions...</div>
    {:else if transactions.length === 0}
      <div class="p-10 text-center text-sm text-slate-500">No transactions match your filters.</div>
    {:else}
      {#if !isDesktopTable}
      <!-- Mobile / Tablet Stacked Cards -->
      <div>
        {#if isDateSorted}
          {#each groupedTransactions as group, idx (group.date)}
            <section class="relative">
              <div class="sticky top-[calc(3.5rem+env(safe-area-inset-top,0px))] z-10 flex items-center justify-between border-slate-800/80 bg-slate-950 px-4 py-1.5 text-[11px] font-semibold md:top-0 {idx === 0 ? 'rounded-t-2xl border-b' : 'border-y'}">
                <span class="text-slate-300">{group.heading} <span class="font-normal text-slate-500">· {group.date}</span></span>
                <span class="tabular-nums {group.netCents >= 0 ? 'text-emerald-400' : 'text-slate-400'}">
                  {group.netCents > 0 ? '+' : ''}{formatMoney(group.netCents)}
                </span>
              </div>
              <div class="divide-y divide-slate-800/70 px-4">
                {#each group.items as txn (txn.id)}
                  <div class="space-y-2 py-3">
                  <div class="flex items-start justify-between gap-3">
                    <div class="min-w-0 flex-1">
                      <div class="truncate text-sm font-medium text-slate-100" title={txn.display_name}>
                        <button type="button" onclick={() => (merchantModalName = txn.merchant_name || txn.display_name)} class="max-w-full truncate text-left hover:text-emerald-300 hover:underline">
                          {txn.display_name}
                        </button>
                      </div>
                      <div class="mt-0.5 flex flex-wrap items-center gap-1.5">
                        {#if activeChip === 'review'}
                          {#each reviewReasonsByTxnID.get(txn.id) ?? [] as reason}
                            <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-200">{reason}</span>
                          {/each}
                        {/if}
                        {#if txn.status === 'pending'}
                          <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">Pending</span>
                        {/if}
                        {#if txn.type === 'transfer'}
                          <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">Transfer</span>
                        {/if}
                        {#if txn.recurring_rule_id}
                          <button
                            type="button"
                            onclick={() => void openRecurringForTxn(txn)}
                            class="inline-flex items-center gap-0.5 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300 hover:bg-sky-500/25"
                            title="Manage recurring rule"
                          >
                            <Repeat class="h-2.5 w-2.5" /> Recurring
                          </button>
                        {/if}
                        {#if txn.splits && txn.splits.length > 0}
                          <span class="rounded bg-indigo-500/20 px-1.5 py-0.5 text-[10px] text-indigo-300">
                            Split ({txn.splits.length})
                          </span>
                        {/if}
                        {#each txn.tags ?? [] as tg}
                          <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-200">
                            <span class="mr-1 inline-block h-1.5 w-1.5 rounded-full" style:background-color={safeHexColor(tg.color)}></span>#{tg.name}
                          </span>
                        {/each}
                      </div>
                    </div>
                    <button
                      type="button"
                      onclick={() => openEdit(txn)}
                      class="shrink-0 rounded-lg text-right whitespace-nowrap tabular-nums hover:opacity-85 active:opacity-75"
                      title="Edit transaction"
                    >
                      <div
                        class="text-sm font-medium {txn.amount_cents >= 0
                          ? 'text-emerald-400'
                          : 'text-slate-100'}"
                      >
                        {formatMoney(txn.amount_cents, txn.currency)}
                      </div>
                      {#if txn.estimated_reward}
                        <div
                          class="text-[10px] leading-tight {(txn.estimated_reward.missed_cents ?? 0) > 0
                            ? 'text-amber-300/90'
                            : 'text-emerald-400/80'}"
                          title={(txn.estimated_reward.missed_cents ?? 0) > 0
                            ? `Est. ${txn.estimated_reward.effective_pct.toFixed(1)}% · ${txn.estimated_reward.best_card_name} would earn ${(txn.estimated_reward.best_effective_pct ?? 0).toFixed(1)}% (+${formatMoney(txn.estimated_reward.missed_cents ?? 0, txn.currency)})`
                            : `Est. ${txn.estimated_reward.effective_pct.toFixed(1)}% rewards`}
                        >
                          +{formatMoney(txn.estimated_reward.estimated_cents, txn.currency)} ({txn.estimated_reward.effective_pct.toFixed(1)}%)
                        </div>
                      {/if}
                    </button>
                  </div>
                  <div class="truncate text-xs text-slate-500">{txn.account_name}</div>
                  <div class="flex items-center justify-between gap-2">
                    <button
                      type="button"
                      onclick={() => openCategorize(txn)}
                      class="inline-flex min-w-0 max-w-[210px] items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition active:scale-[0.98] {txn.category_id
                        ? 'border-slate-700/80 bg-slate-800/70 text-slate-200 hover:bg-slate-800'
                        : 'border-amber-500/35 bg-amber-500/10 text-amber-300 hover:bg-amber-500/20'}"
                    >
                      <span
                        class="h-2 w-2 shrink-0 rounded-full"
                        style:background-color={safeHexColor(txn.category_id ? (categoryColorByID.get(txn.category_id) ?? '#64748b') : '#f59e0b')}
                      ></span>
                      <span class="truncate">{txn.category_name || 'Uncategorized'}</span>
                    </button>
                    <div class="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
                      {#if !txn.reviewed_at}
                        <button
                          type="button"
                          onclick={() => handleMarkReviewed([txn.id], true)}
                          class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-800 bg-slate-950/70 text-slate-400 transition hover:border-emerald-500/40 hover:bg-emerald-500/15 hover:text-emerald-300 active:scale-95"
                          title="Mark reviewed"
                          aria-label="Mark reviewed"
                        >
                          <Check class="h-4 w-4" />
                        </button>
                      {/if}
                      <button
                        type="button"
                        onclick={() => (actionSheetTxn = txn)}
                        class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-800 bg-slate-950/70 text-slate-300 transition hover:bg-slate-800 hover:text-white active:scale-95"
                        title="More actions"
                        aria-label="More actions"
                      >
                        <MoreHorizontal class="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                </div>
              {/each}
            </div>
            </section>
          {/each}
        {:else}
          <div class="divide-y divide-slate-800/70 px-4 py-1">
            {#each transactions as txn (txn.id)}
              <div class="space-y-2 py-3">
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-sm font-medium text-slate-100" title={txn.display_name}>{txn.display_name}</div>
                    <div class="mt-0.5 flex flex-wrap items-center gap-1.5">
                      {#if txn.status === 'pending'}
                        <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">Pending</span>
                      {/if}
                      {#if txn.type === 'transfer'}
                        <span class="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">Transfer</span>
                      {/if}
                      {#if txn.recurring_rule_id}
                        <button
                          type="button"
                          onclick={() => void openRecurringForTxn(txn)}
                          class="inline-flex items-center gap-0.5 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300 hover:bg-sky-500/25"
                          title="Manage recurring rule"
                        >
                          <Repeat class="h-2.5 w-2.5" /> Recurring
                        </button>
                      {/if}
                      {#if txn.splits && txn.splits.length > 0}
                        <span class="rounded bg-indigo-500/20 px-1.5 py-0.5 text-[10px] text-indigo-300">
                          Split ({txn.splits.length})
                        </span>
                      {/if}
                      {#each txn.tags ?? [] as tg}
                        <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-200">
                          <span class="mr-1 inline-block h-1.5 w-1.5 rounded-full" style:background-color={safeHexColor(tg.color)}></span>#{tg.name}
                        </span>
                      {/each}
                    </div>
                  </div>
                  <button
                    type="button"
                    onclick={() => openEdit(txn)}
                    class="shrink-0 rounded-lg text-right whitespace-nowrap tabular-nums hover:opacity-85 active:opacity-75"
                    title="Edit transaction"
                  >
                    <div
                      class="text-sm font-medium {txn.amount_cents >= 0
                        ? 'text-emerald-400'
                        : 'text-slate-100'}"
                    >
                      {formatMoney(txn.amount_cents, txn.currency)}
                    </div>
                    {#if txn.estimated_reward}
                      <div
                        class="text-[10px] leading-tight {(txn.estimated_reward.missed_cents ?? 0) > 0
                          ? 'text-amber-300/90'
                          : 'text-emerald-400/80'}"
                        title={(txn.estimated_reward.missed_cents ?? 0) > 0
                          ? `Est. ${txn.estimated_reward.effective_pct.toFixed(1)}% · ${txn.estimated_reward.best_card_name} would earn ${(txn.estimated_reward.best_effective_pct ?? 0).toFixed(1)}% (+${formatMoney(txn.estimated_reward.missed_cents ?? 0, txn.currency)})`
                          : `Est. ${txn.estimated_reward.effective_pct.toFixed(1)}% rewards`}
                      >
                        +{formatMoney(txn.estimated_reward.estimated_cents, txn.currency)} ({txn.estimated_reward.effective_pct.toFixed(1)}%)
                      </div>
                    {/if}
                  </button>
                </div>
                <div class="truncate text-xs text-slate-500">{txn.date} · {txn.account_name}</div>
                <div class="flex items-center justify-between gap-2">
                  <button
                    type="button"
                    onclick={() => openCategorize(txn)}
                    class="inline-flex min-w-0 max-w-[210px] items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition active:scale-[0.98] {txn.category_id
                      ? 'border-slate-700/80 bg-slate-800/70 text-slate-200 hover:bg-slate-800'
                      : 'border-amber-500/35 bg-amber-500/10 text-amber-300 hover:bg-amber-500/20'}"
                  >
                    <span
                      class="h-2 w-2 shrink-0 rounded-full"
                      style:background-color={safeHexColor(txn.category_id ? (categoryColorByID.get(txn.category_id) ?? '#64748b') : '#f59e0b')}
                    ></span>
                    <span class="truncate">{txn.category_name || 'Uncategorized'}</span>
                  </button>
                  <div class="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
                    {#if !txn.reviewed_at}
                      <button
                        type="button"
                        onclick={() => handleMarkReviewed([txn.id], true)}
                        class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-800 bg-slate-950/70 text-slate-400 transition hover:border-emerald-500/40 hover:bg-emerald-500/15 hover:text-emerald-300 active:scale-95"
                        title="Mark reviewed"
                        aria-label="Mark reviewed"
                      >
                        <Check class="h-4 w-4" />
                      </button>
                    {/if}
                    <button
                      type="button"
                      onclick={() => (actionSheetTxn = txn)}
                      class="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-800 bg-slate-950/70 text-slate-300 transition hover:bg-slate-800 hover:text-white active:scale-95"
                      title="More actions"
                      aria-label="More actions"
                    >
                      <MoreHorizontal class="h-4 w-4" />
                    </button>
                  </div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      {:else}
      <!-- Laptop / Desktop Table -->
      <div class="overflow-x-auto">
        <table class="w-full min-w-[680px] text-left text-sm xl:min-w-[820px]">
          <thead class="border-b border-slate-800 text-xs text-slate-400">
            <tr>
              <th class="w-9 py-3 pr-1.5 pl-4">
                <input type="checkbox" checked={allSelected} onchange={toggleSelectAll} aria-label="Select all transactions" />
              </th>
              <th class="px-2.5 py-3 font-medium whitespace-nowrap xl:px-3">Date</th>
              <th class="px-2.5 py-3 font-medium whitespace-nowrap xl:px-3">Description</th>
              <th class="hidden px-2.5 py-3 font-medium whitespace-nowrap xl:table-cell xl:px-3">Account</th>
              <th class="px-2.5 py-3 font-medium whitespace-nowrap xl:px-3">Category</th>
              <th class="px-2.5 py-3 text-right font-medium whitespace-nowrap xl:px-3">Amount</th>
              <th class="py-3 pr-4 pl-2"></th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/70">
            {#each transactions as txn (txn.id)}
              <tr class="txn-table-row hover:bg-slate-800/30 {selectedIDs.includes(txn.id) ? 'bg-emerald-500/5' : ''}">
                <td class="w-9 py-2.5 pr-1.5 pl-4">
                  <input type="checkbox" checked={selectedIDs.includes(txn.id)} onchange={() => toggleSelect(txn.id)} aria-label="Select {txn.display_name}" />
                </td>
                <td class="px-2.5 py-2.5 whitespace-nowrap text-xs text-slate-400 xl:px-3">{txn.date}</td>
                <td class="px-2.5 py-2.5 xl:px-3">
                  <div class="max-w-[200px] 2xl:max-w-[300px]">
                    <div class="truncate font-medium text-slate-100" title={txn.display_name}>
                      <button type="button" onclick={() => (merchantModalName = txn.merchant_name || txn.display_name)} class="max-w-full truncate text-left hover:text-emerald-300 hover:underline">
                        {txn.display_name}
                      </button>
                    </div>
                    <div class="mt-0.5 truncate text-xs text-slate-500 xl:hidden">{txn.account_name}</div>
                    <div class="mt-0.5 flex flex-wrap items-center gap-1.5">
                      {#if activeChip === 'review'}
                        {#each reviewReasonsByTxnID.get(txn.id) ?? [] as reason}
                          <span class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-200">{reason}</span>
                        {/each}
                      {/if}
                      {#if txn.recurring_rule_id}
                        <button
                          type="button"
                          onclick={() => void openRecurringForTxn(txn)}
                          class="inline-flex items-center gap-0.5 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300 hover:bg-sky-500/25"
                          title="Manage recurring rule"
                        >
                          <Repeat class="h-2.5 w-2.5" /> Recurring
                        </button>
                      {/if}
                      {#if txn.splits && txn.splits.length > 0}
                        <span class="rounded bg-indigo-500/20 px-1.5 py-0.5 text-[10px] text-indigo-300">
                          Split ({txn.splits.length})
                        </span>
                      {/if}
                      {#each txn.tags ?? [] as tg}
                        <span class="rounded-full bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-200">
                          <span class="mr-1 inline-block h-1.5 w-1.5 rounded-full" style:background-color={safeHexColor(tg.color)}></span>#{tg.name}
                        </span>
                      {/each}
                    </div>
                  </div>
                </td>
                <td class="hidden px-2.5 py-2.5 text-xs text-slate-400 xl:table-cell xl:px-3" title={txn.account_name}>
                  <div class="flex max-w-[130px] items-center gap-1.5 2xl:max-w-[180px]">
                    <InstitutionIcon
                      iconUrl={accountByID.get(txn.account_id)?.icon_url}
                      institutionName={accountByID.get(txn.account_id)?.institution_name}
                      accountName={txn.account_name ?? ''}
                      provider={accountByID.get(txn.account_id)?.provider}
                      accountType={accountByID.get(txn.account_id)?.type}
                      accountSubtype={accountByID.get(txn.account_id)?.subtype}
                      brandColor={accountByID.get(txn.account_id)?.brand_color}
                      size="xs"
                    />
                    <span class="truncate">{txn.account_name}</span>
                  </div>
                </td>
                <td class="px-2.5 py-2.5 whitespace-nowrap xl:px-3">
                  <button
                    type="button"
                    onclick={() => openCategorize(txn)}
                    class="inline-flex max-w-[135px] items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium transition hover:opacity-90 2xl:max-w-[175px] {txn.category_id
                      ? 'border-slate-700/80 bg-slate-800/70 text-slate-200 hover:bg-slate-800'
                      : 'border-amber-500/35 bg-amber-500/10 text-amber-300 hover:bg-amber-500/20'}"
                    title="Change category"
                  >
                    <span
                      class="h-2 w-2 shrink-0 rounded-full"
                      style:background-color={safeHexColor(txn.category_id ? (categoryColorByID.get(txn.category_id) ?? '#64748b') : '#f59e0b')}
                    ></span>
                    <span class="truncate">{txn.category_name || 'Uncategorized'}</span>
                  </button>
                </td>
                <td class="px-2.5 py-2.5 text-right whitespace-nowrap tabular-nums xl:px-3">
                  <div
                    class="font-medium {txn.amount_cents >= 0
                      ? 'text-emerald-400'
                      : 'text-slate-100'}"
                  >
                    {formatMoney(txn.amount_cents, txn.currency)}
                  </div>
                  {#if txn.estimated_reward}
                    <div
                      class="text-[10px] leading-tight {(txn.estimated_reward.missed_cents ?? 0) > 0
                        ? 'text-amber-300/90'
                        : 'text-emerald-400/80'}"
                      title={(txn.estimated_reward.missed_cents ?? 0) > 0
                        ? `Est. ${txn.estimated_reward.effective_pct.toFixed(1)}% · ${txn.estimated_reward.best_card_name} would earn ${(txn.estimated_reward.best_effective_pct ?? 0).toFixed(1)}% (+${formatMoney(txn.estimated_reward.missed_cents ?? 0, txn.currency)})`
                        : `Est. ${txn.estimated_reward.effective_pct.toFixed(1)}% rewards`}
                    >
                      +{formatMoney(txn.estimated_reward.estimated_cents, txn.currency)} ({txn.estimated_reward.effective_pct.toFixed(1)}%)
                    </div>
                  {/if}
                </td>
                <td class="py-2.5 pr-4 pl-2 text-right whitespace-nowrap">
                  <div class="flex items-center justify-end gap-1">
                    {#if !txn.reviewed_at}
                      <button
                        type="button"
                        onclick={() => handleMarkReviewed([txn.id], true)}
                        class="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 transition hover:bg-emerald-500/15 hover:text-emerald-300"
                        title="Mark reviewed (r)"
                        aria-label="Mark reviewed"
                      >
                        <Check class="h-4 w-4" />
                      </button>
                    {/if}
                    <button
                      type="button"
                      onclick={() => openEdit(txn)}
                      class="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 transition hover:bg-slate-800 hover:text-white"
                      title="Edit transaction"
                      aria-label="Edit transaction"
                    >
                      <Pencil class="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      onclick={() => void openRecurringForTxn(txn)}
                      class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-sky-500/10 {txn.recurring_rule_id ? 'text-sky-400 hover:text-sky-300' : 'text-slate-400 hover:text-sky-300'}"
                      title={txn.recurring_rule_id ? 'Manage recurring rule' : 'Set as recurring'}
                      aria-label={txn.recurring_rule_id ? 'Manage recurring rule' : 'Set as recurring'}
                    >
                      <Repeat class="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      onclick={(e) => openDesktopMenu(txn, e)}
                      class="flex h-8 w-8 items-center justify-center rounded-lg transition {desktopMenu?.txn.id === txn.id ? 'bg-slate-800 text-white' : 'text-slate-400 hover:bg-slate-800 hover:text-white'}"
                      title="More actions"
                      aria-label="More actions"
                      aria-expanded={desktopMenu?.txn.id === txn.id}
                    >
                      <MoreHorizontal class="h-4 w-4" />
                    </button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {/if}

      {#if transactions.length < total}
        <div bind:this={loadMoreSentinel} class="flex justify-center border-t border-slate-800 p-4">
          <button
            onclick={() => loadTxns(true)}
            disabled={loadingMore}
            class="rounded-lg border border-slate-700 bg-slate-950 px-4 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
          >
            {loadingMore ? 'Loading more...' : `Load More (${transactions.length} of ${total})`}
          </button>
        </div>
      {/if}
    {/if}
  </div>
</div>

{#if showAdd}
  <Modal open={true} onClose={() => (showAdd = false)} title="Add Transaction" maxWidth="md" closeLabel="Close add transaction modal">
      <form onsubmit={handleCreate} class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="txn-acc" class="mb-1 block text-xs text-slate-300">Account</label>
            <select
              id="txn-acc"
              required
              bind:value={addAccountID}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              {#each accounts as acc}
                <option value={acc.id}>{acc.name}</option>
              {/each}
            </select>
          </div>
          <div class="min-w-0">
            <label for="txn-date" class="mb-1 block text-xs text-slate-300">Date</label>
            <input
              id="txn-date"
              type="date"
              required
              bind:value={addDate}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
        </div>
        <div>
          <label for="txn-desc" class="mb-1 block text-xs text-slate-300">Description</label>
          <input
            id="txn-desc"
            required
            bind:value={addDesc}
            placeholder="Trader Joe's"
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="txn-amt" class="mb-1 block text-xs text-slate-300">Amount</label>
            <MoneyInput
              id="txn-amt"
              required
              prefix="$"
              allowCents={true}
              allowNegative={true}
              bind:value={addAmount}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>
          <div class="min-w-0">
            <label for="txn-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select
              id="txn-type"
              bind:value={addType}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              <option value="expense">Expense</option>
              <option value="income">Income</option>
              <option value="transfer">Transfer</option>
              <option value="investment">Investment</option>
            </select>
          </div>
        </div>
        <div>
          <label for="txn-cat" class="mb-1 block text-xs text-slate-300">Category</label>
          <select
            id="txn-cat"
            bind:value={addCategoryID}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            <option value="">Uncategorized</option>
            {#each allCategories as item}
              <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
            {/each}
          </select>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onclick={() => (showAdd = false)}
            class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950"
          >
            Save
          </button>
        </div>
      </form>
  </Modal>
{/if}

{#if showOFX}
  <Modal open={true} onClose={() => (showOFX = false)} title="Import OFX / QFX Statement" maxWidth="md" closeLabel="Close OFX import modal">
      <p class="mb-4 text-xs leading-relaxed text-slate-400">
        Upload a Quicken (<code class="rounded bg-slate-800 px-1">.qfx</code>) or OFX (<code class="rounded bg-slate-800 px-1">.ofx</code>) export (e.g., from Ally Bank: <strong>Activity → Download → Quicken</strong>). Transactions are deduplicated by bank <code class="rounded bg-slate-800 px-1">FITID</code> automatically.
      </p>
      <form onsubmit={handleOFXImport} class="space-y-4">
        <div>
          <label for="ofx-acc" class="mb-1 block text-xs text-slate-300">Target Account</label>
          <select
            id="ofx-acc"
            required
            bind:value={ofxAccountID}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          >
            {#each accounts as acc}
              <option value={acc.id}>{acc.name}</option>
            {/each}
          </select>
        </div>
        <div>
          <label for="ofx-file" class="mb-1 block text-xs text-slate-300">OFX / QFX File</label>
          <input
            id="ofx-file"
            type="file"
            accept=".ofx,.qfx,application/x-ofx,application/vnd.intu.qfx"
            required
            onchange={(e) => {
              ofxFile = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
              ofxResult = null;
            }}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-slate-300"
          />
        </div>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={ofxUpdateBalance} />
          Update account balance from statement (<code class="rounded bg-slate-800 px-1">LEDGERBAL</code>)
        </label>

        {#if ofxResult}
          <div class="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-200 space-y-1">
            <div>
              Imported <strong>{ofxResult.imported_rows}</strong>, skipped duplicates <strong>{ofxResult.skipped_rows}</strong>, errors <strong>{ofxResult.error_rows}</strong> (of {ofxResult.total_rows} rows).
            </div>
            {#if ofxResult.balance_updated && ofxResult.ledger_balance_cents != null}
              <div>
                Updated balance to <strong>{formatMoney(ofxResult.ledger_balance_cents)}</strong>{#if ofxResult.ledger_balance_date} as of {ofxResult.ledger_balance_date}{/if}.
              </div>
            {/if}
          </div>
        {/if}

        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showOFX = false)} class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300">
            Close
          </button>
          <button type="submit" disabled={ofxBusy} class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950 disabled:opacity-60">
            {ofxBusy ? 'Importing...' : 'Import Statement'}
          </button>
        </div>
      </form>
  </Modal>
{/if}

{#if showCSV}
  <Modal open={true} onClose={() => (showCSV = false)} title="Import CSV Transactions" maxWidth="lg" closeLabel="Close CSV import modal">
      <form onsubmit={handleCSVImport} class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="csv-acc" class="mb-1 block text-xs text-slate-300">Target Account</label>
            <select
              id="csv-acc"
              required
              bind:value={csvAccountID}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            >
              {#each accounts as acc}
                <option value={acc.id}>{acc.name}</option>
              {/each}
            </select>
          </div>
          <div class="min-w-0">
            <label for="csv-file" class="mb-1 block text-xs text-slate-300">CSV File</label>
            <input
              id="csv-file"
              type="file"
              accept=".csv,text/csv"
              required
              onchange={onCSVSelect}
              class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-slate-300"
            />
          </div>
        </div>

        {#if csvHeaders.length > 0}
          <div class="rounded-lg bg-slate-950 p-2.5 text-xs text-slate-400">
            Detected columns:
            {#each csvHeaders as h, i}
              <span class="mr-2 inline-block rounded bg-slate-800 px-1.5 py-0.5 text-slate-200">{i}: {h}</span>
            {/each}
          </div>
        {/if}

        <div class="grid grid-cols-1 items-end gap-3 sm:grid-cols-3">
          <div class="min-w-0">
            <label for="csv-date" class="mb-1 block text-xs text-slate-300">Date Col #</label>
            <input id="csv-date" type="number" min="0" bind:value={csvDateCol} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="csv-desc" class="mb-1 block text-xs text-slate-300">Description Col #</label>
            <input id="csv-desc" type="number" min="0" bind:value={csvDescCol} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="csv-mode" class="mb-1 block text-xs text-slate-300">Amount Mode</label>
            <select id="csv-mode" bind:value={csvMode} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1.5 text-sm text-white">
              <option value="single">Single Column</option>
              <option value="split">Debit / Credit</option>
            </select>
          </div>
        </div>

        {#if csvMode === 'single'}
          <div>
            <label for="csv-amt" class="mb-1 block text-xs text-slate-300">Amount Col #</label>
            <input id="csv-amt" type="number" min="0" bind:value={csvAmountCol} class="w-32 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-white" />
          </div>
        {:else}
          <div class="grid grid-cols-2 gap-3">
            <div class="min-w-0">
              <label for="csv-deb" class="mb-1 block text-xs text-slate-300">Debit Col #</label>
              <input id="csv-deb" type="number" min="0" bind:value={csvDebitCol} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-white" />
            </div>
            <div class="min-w-0">
              <label for="csv-cred" class="mb-1 block text-xs text-slate-300">Credit Col #</label>
              <input id="csv-cred" type="number" min="0" bind:value={csvCreditCol} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-white" />
            </div>
          </div>
        {/if}

        <div class="flex flex-wrap gap-x-5 gap-y-2 text-xs text-slate-300">
          <label class="flex items-center gap-2">
            <input type="checkbox" bind:checked={csvHasHeader} /> First row is header
          </label>
          <label class="flex items-center gap-2">
            <input type="checkbox" bind:checked={csvInvertSign} /> Invert signs
          </label>
        </div>

        {#if csvResult}
          <div class="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-200">
            Imported <strong>{csvResult.imported_rows}</strong>, skipped duplicates <strong>{csvResult.skipped_rows}</strong>, errors <strong>{csvResult.error_rows}</strong> (of {csvResult.total_rows} rows).
          </div>
        {/if}

        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (showCSV = false)} class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300">
            Close
          </button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">
            Import
          </button>
        </div>
      </form>
  </Modal>
{/if}

{#if splitTxn}
  <Modal
    open={true}
    onClose={() => (splitTxn = null)}
    title="Split Transaction"
    subtitle="{splitTxn.display_name} · Total: {formatMoney(splitTxn.amount_cents)}"
    maxWidth="lg"
    headerClass="mb-3"
    closeLabel="Close split modal"
  >

      {#if splitError}
        <div class="mb-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">{splitError}</div>
      {/if}

      <form onsubmit={saveSplits} class="space-y-3">
        <div class="hidden grid-cols-12 gap-2 px-0.5 text-[11px] font-medium text-slate-400 sm:grid">
          <span class="col-span-5">Category</span>
          <span class="col-span-3">Amount ($)</span>
          <span class="col-span-3">Note</span>
          <span class="col-span-1"></span>
        </div>
        {#each splitRows as row, idx}
          <div class="grid grid-cols-1 gap-2 rounded-lg border border-slate-800/70 p-2 sm:grid-cols-12 sm:border-0 sm:p-0">
            <select bind:value={row.category_id} aria-label="Split row {idx + 1} category" class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-white sm:col-span-5">
              <option value="">Uncategorized</option>
              {#each allCategories as item}
                <option value={item.cat.id}>{item.group}: {item.cat.name}</option>
              {/each}
            </select>
            <div class="grid grid-cols-12 gap-2 sm:col-span-7 sm:grid-cols-7">
              <MoneyInput bind:value={row.amount} allowCents={true} allowNegative={true} ariaLabel="Split row {idx + 1} amount" placeholder="0.00" class="col-span-5 w-full min-w-0 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-white sm:col-span-3" />
              <input bind:value={row.notes} aria-label="Split row {idx + 1} note" placeholder="Note" class="col-span-6 w-full min-w-0 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-white sm:col-span-3" />
              <button type="button" aria-label="Remove split row {idx + 1}" onclick={() => (splitRows = splitRows.filter((_, i) => i !== idx))} class="col-span-1 flex items-center justify-center text-slate-500 hover:text-rose-400">
                <X class="h-4 w-4" />
              </button>
            </div>
          </div>
        {/each}

        <div class="flex items-center justify-between text-xs">
          <button
            type="button"
            onclick={() => (splitRows = [...splitRows, { category_id: '', amount: (splitRemainingCents / 100).toFixed(2), notes: '' }])}
            class="text-emerald-400 hover:underline"
          >
            + Add split row
          </button>
          <span class="tabular-nums {splitRemainingCents === 0 ? 'text-emerald-400' : 'text-amber-300'}">
            Remaining: {formatMoney(splitRemainingCents)}
          </span>
        </div>

        <div class="flex justify-between gap-2 pt-3">
          <button type="button" onclick={clearSplits} class="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300">Remove Splits</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-1.5 text-xs font-semibold text-slate-950">Save Splits</button>
        </div>
      </form>
  </Modal>
{/if}

{#if tagTxn}
  <Modal open={true} onClose={() => (tagTxn = null)} title="Assign Tags" maxWidth="sm" headerClass="mb-3" closeLabel="Close tags modal">
      {#if tags.length === 0}
        <p class="py-3 text-xs text-slate-400">No tags yet. Create tags in Rules &amp; Tags.</p>
      {:else}
        <div class="space-y-2">
          {#each tags as tg}
            <label class="flex items-center gap-2 rounded-lg border border-slate-800 bg-slate-950 px-3 py-2 text-xs text-slate-200">
              <input type="checkbox" checked={selectedTagIDs.includes(tg.id)} onchange={() => toggleTagID(tg.id)} />
              <span class="h-2.5 w-2.5 rounded-full" style:background-color={safeHexColor(tg.color)}></span>
              #{tg.name}
            </label>
          {/each}
        </div>
      {/if}
      <div class="mt-4 flex justify-end gap-2">
        <button onclick={() => (tagTxn = null)} class="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300">Cancel</button>
        <button onclick={saveTags} class="rounded-lg bg-emerald-500 px-4 py-1.5 text-xs font-semibold text-slate-950">Save</button>
      </div>
  </Modal>
{/if}

{#if editTxn}
  <Modal open={true} onClose={() => (editTxn = null)} title="Edit Transaction" maxWidth="md" closeLabel="Close edit transaction modal">
      <form onsubmit={saveEdit} class="space-y-4">
        <div>
          <label for="ed-desc" class="mb-1 block text-xs text-slate-300">Display Name</label>
          <input id="ed-desc" required bind:value={editDesc} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)_minmax(0,1fr)]">
          <div class="min-w-0">
            <label for="ed-date" class="mb-1 block text-xs text-slate-300">Date</label>
            <input id="ed-date" type="date" required bind:value={editDate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-2 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="ed-amt" class="mb-1 block text-xs text-slate-300">Amount</label>
            <MoneyInput id="ed-amt" required prefix="$" allowCents={true} allowNegative={true} bind:value={editAmount} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-2 text-sm text-white" />
          </div>
          <div class="min-w-0">
            <label for="ed-type" class="mb-1 block text-xs text-slate-300">Type</label>
            <select id="ed-type" bind:value={editType} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2 py-2 text-sm text-white">
              <option value="expense">Expense</option>
              <option value="income">Income</option>
              <option value="transfer">Transfer</option>
              <option value="investment">Investment</option>
            </select>
          </div>
        </div>
        <div>
          <label for="ed-notes" class="mb-1 block text-xs text-slate-300">Notes</label>
          <textarea id="ed-notes" rows="2" bind:value={editNotes} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"></textarea>
        </div>
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" bind:checked={editExcluded} /> Exclude from budget &amp; cash-flow reports
        </label>
        <div class="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-1.5 text-xs font-medium text-slate-200">
              <Repeat class="h-3.5 w-3.5 text-sky-400" />
              Recurring Schedule
            </div>
            {#if editTxn.recurring_rule_id}
              <div class="flex items-center gap-1.5">
                <button
                  type="button"
                  onclick={() => {
                    const target = editTxn;
                    editTxn = null;
                    if (target) void openRecurringForTxn(target);
                  }}
                  class="rounded-md border border-sky-500/30 bg-sky-500/10 px-2 py-1 text-[11px] font-medium text-sky-200 hover:bg-sky-500/20"
                >
                  Edit Rule
                </button>
                <button
                  type="button"
                  onclick={() => editTxn && void handleUnlinkRecurring(editTxn.id)}
                  class="rounded-md border border-slate-700 px-2 py-1 text-[11px] text-slate-300 hover:bg-slate-800"
                >
                  Unlink
                </button>
              </div>
              <div class="w-full text-[11px] text-slate-400">
                {#if editLinkedRule}
                  Linked to <strong class="text-slate-200">{editLinkedRule.name}</strong> · <span class="capitalize">{editLinkedRule.frequency}</span> · Next due {editLinkedRule.next_due_date}
                {:else}
                  Linked to recurring rule
                {/if}
              </div>
            {:else}
              <button
                type="button"
                onclick={() => {
                  const target = editTxn;
                  editTxn = null;
                  if (target) void openRecurringForTxn(target);
                }}
                class="rounded-md border border-sky-500/35 bg-sky-500/10 px-2.5 py-1 text-[11px] font-medium text-sky-200 hover:bg-sky-500/20"
              >
                Make Recurring
              </button>
              {#if recurringRules.length > 0}
                <div class="flex w-full items-center gap-2 pt-1">
                  <select
                    bind:value={linkExistingRuleID}
                    aria-label="Link to existing recurring rule"
                    class="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900 px-2 py-1 text-xs text-slate-200"
                  >
                    <option value="">Or link to an existing rule...</option>
                    {#each recurringRules as rl}
                      <option value={rl.id}>{rl.name} ({rl.frequency})</option>
                    {/each}
                  </select>
                  <button
                    type="button"
                    disabled={!linkExistingRuleID}
                    onclick={() => editTxn && void handleLinkExistingRule(editTxn.id, linkExistingRuleID)}
                    class="rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-200 hover:bg-slate-800 disabled:opacity-40"
                  >
                    Link
                  </button>
                </div>
              {/if}
            {/if}
          </div>
        </div>
        <DocumentVaultPanel entityType="transaction" entityID={editTxn.id} title="Receipt & Document Attachments" />
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" onclick={() => (editTxn = null)} class="rounded-lg border border-slate-700 px-3.5 py-2 text-sm text-slate-300">Cancel</button>
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-semibold text-slate-950">Save Changes</button>
        </div>
      </form>
  </Modal>
{/if}

<QuickCategorizeModal
  txn={catTxn}
  {groups}
  busy={catBusy}
  error={catError}
  onClose={closeCategorize}
  onSelect={selectCategoryFromPicker}
  onCategoryCreated={async (cat, opts) => {
    try {
      const catRes = await api.listCategories();
      groups = catRes.groups;
    } catch {
      // Fall through to assign the created category even if list reload briefly fails
    }
    await selectCategoryFromPicker(cat.id, opts);
  }}
/>

{#if desktopMenu}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="fixed inset-0 z-40" onclick={closeDesktopMenu}></div>
  <div
    role="menu"
    style="top: {desktopMenu.top}px; right: {desktopMenu.right}px;"
    class="fixed z-50 w-52 overflow-hidden rounded-xl border border-slate-700/90 bg-slate-900 py-1.5 shadow-2xl"
  >
    <button
      type="button"
      role="menuitem"
      onclick={() => runDesktopAction((t) => openSplit(t))}
      class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-xs font-medium text-slate-200 hover:bg-slate-800"
    >
      <Split class="h-3.5 w-3.5 text-indigo-400" />
      Split Transaction{desktopMenu.txn.splits && desktopMenu.txn.splits.length > 0 ? ` (${desktopMenu.txn.splits.length})` : ''}
    </button>
    <button
      type="button"
      role="menuitem"
      onclick={() => runDesktopAction((t) => openTags(t))}
      class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-xs font-medium text-slate-200 hover:bg-slate-800"
    >
      <TagIcon class="h-3.5 w-3.5 text-sky-400" />
      Assign Tags{desktopMenu.txn.tags && desktopMenu.txn.tags.length > 0 ? ` (${desktopMenu.txn.tags.length})` : ''}
    </button>
    {#if onCreateRuleFromTxn}
      <button
        type="button"
        role="menuitem"
        onclick={() => runDesktopAction((t) => onCreateRuleFromTxn?.(t.merchant_name || t.display_name))}
        class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-xs font-medium text-slate-200 hover:bg-slate-800"
      >
        <Sparkles class="h-3.5 w-3.5 text-emerald-400" />
        Create Auto-Rule
      </button>
    {/if}
    <button
      type="button"
      role="menuitem"
      onclick={() => runDesktopAction((t) => (merchantModalName = t.merchant_name || t.display_name))}
      class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-xs font-medium text-slate-200 hover:bg-slate-800"
    >
      <Search class="h-3.5 w-3.5 text-slate-400" />
      View Merchant
    </button>
    <div class="my-1 border-t border-slate-800"></div>
    <button
      type="button"
      role="menuitem"
      onclick={() => runDesktopAction((t) => void handleDelete(t))}
      class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-xs font-medium text-rose-400 hover:bg-rose-500/10"
    >
      <Trash2 class="h-3.5 w-3.5" />
      Delete Transaction
    </button>
  </div>
{/if}

{#if actionSheetTxn}
  <Modal
    open={true}
    onClose={() => (actionSheetTxn = null)}
    title={actionSheetTxn.display_name}
    subtitle="{actionSheetTxn.date} · {actionSheetTxn.account_name} · {formatMoney(actionSheetTxn.amount_cents, actionSheetTxn.currency)}"
    maxWidth="sm"
    headerClass="mb-3"
    closeLabel="Close transaction actions"
  >
    <div class="space-y-1">
      {#if !actionSheetTxn.reviewed_at}
        <button
          type="button"
          onclick={() => runSheetAction((t) => void handleMarkReviewed([t.id], true))}
          class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
        >
          <Check class="h-4 w-4 text-emerald-400" />
          Mark as Reviewed
        </button>
      {/if}
      <button
        type="button"
        onclick={() => runSheetAction((t) => openEdit(t))}
        class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
      >
        <Pencil class="h-4 w-4 text-slate-300" />
        Edit Transaction
      </button>
      <button
        type="button"
        onclick={() => runSheetAction((t) => void openRecurringForTxn(t))}
        class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
      >
        <Repeat class="h-4 w-4 text-sky-400" />
        {actionSheetTxn.recurring_rule_id ? 'Manage Recurring Rule' : 'Make Recurring'}
      </button>
      <button
        type="button"
        onclick={() => runSheetAction((t) => openSplit(t))}
        class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
      >
        <Split class="h-4 w-4 text-indigo-400" />
        Split Transaction{actionSheetTxn.splits && actionSheetTxn.splits.length > 0 ? ` (${actionSheetTxn.splits.length})` : ''}
      </button>
      <button
        type="button"
        onclick={() => runSheetAction((t) => openTags(t))}
        class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
      >
        <TagIcon class="h-4 w-4 text-sky-400" />
        Assign Tags{actionSheetTxn.tags && actionSheetTxn.tags.length > 0 ? ` (${actionSheetTxn.tags.length})` : ''}
      </button>
      {#if onCreateRuleFromTxn}
        <button
          type="button"
          onclick={() => runSheetAction((t) => onCreateRuleFromTxn?.(t.merchant_name || t.display_name))}
          class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
        >
          <Sparkles class="h-4 w-4 text-emerald-400" />
          Create Auto-Rule
        </button>
      {/if}
      <button
        type="button"
        onclick={() => runSheetAction((t) => (merchantModalName = t.merchant_name || t.display_name))}
        class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-slate-200 hover:bg-slate-800 active:bg-slate-800"
      >
        <Search class="h-4 w-4 text-slate-400" />
        View Merchant Insights
      </button>
      <div class="my-1.5 border-t border-slate-800"></div>
      <button
        type="button"
        onclick={() => runSheetAction((t) => void handleDelete(t))}
        class="flex min-h-[44px] w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-left text-sm font-medium text-rose-400 hover:bg-rose-500/10 active:bg-rose-500/15"
      >
        <Trash2 class="h-4 w-4" />
        Delete Transaction
      </button>
    </div>
  </Modal>
{/if}

{#if merchantModalName}
  <MerchantDetailModal
    merchantName={merchantModalName}
    categories={allCategories.map((c) => c.cat)}
    onClose={() => (merchantModalName = '')}
    onUpdated={() => {
      void loadTxns(false);
      void loadReviewQueue();
    }}
    onCreateRule={onCreateRuleFromTxn}
  />
{/if}

<RecurringRuleModal
  open={recurringModalOpen}
  {accounts}
  {groups}
  rule={recurringEditRule}
  sourceTransaction={recurringSourceTxn}
  linkedTransactionId={recurringLinkedTxnID}
  onClose={closeRecurringModal}
  onUnlink={recurringLinkedTxnID ? () => handleUnlinkRecurring(recurringLinkedTxnID, true) : undefined}
  onSaved={async (saved, mode) => {
    notice = mode === 'create'
      ? `Created recurring rule "${saved.name}" and linked matching transactions.`
      : `Updated recurring rule "${saved.name}".`;
    await Promise.all([ensureRecurringRules(), loadTxns(false)]);
  }}
  onDeleted={async (ruleId) => {
    const ok = await ui.confirmDialog({
      title: 'Delete recurring rule',
      message: 'Delete this recurring rule? Linked transactions will be kept.',
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteRecurring(ruleId);
      closeRecurringModal();
      notice = 'Deleted recurring rule.';
      await Promise.all([ensureRecurringRules(), loadTxns(false)]);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete recurring rule';
    }
  }}
/>
