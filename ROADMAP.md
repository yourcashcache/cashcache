# CashCache Roadmap

CashCache aims to stay lightweight and self-hosted—a single static Go binary with an embedded Svelte 5 PWA, paired with an OpenAPI-backed native React Native/Expo mobile app—while offering deep personal finance, tax, and retirement planning.

## Recently Shipped

- **CashCache Rebrand & Visual Identity:** Renamed project to CashCache with backwards-compatible upgrades (`money.db` auto-fallback and legacy session cookie dual-read) and a Swiss minimal nested-C logo across web, PWA, and mobile.
- **Monorepo, OpenAPI 3.1 & Native Mobile App:** Shared `@cashcache/core` TypeScript package, full OpenAPI 3.1 contract verified against the live `chi` router, SHA-256 Bearer device-token auth, Connected Mobile Devices UI, and native iOS/Android Expo SDK 52 app (no WebViews).
- **Daily Stock/ETF Market Quotes & Benchmark Comparison:** Keyless Yahoo Finance v8 chart API integration cached in SQLite/PostgreSQL (`market_prices`), background quote refreshes for manual holdings, ticker auto-lookup when adding holdings, portfolio vs. benchmark comparison charts (S&P 500, VTI, QQQ, VT, BND) with max drawdown and annualized volatility, and daily market price history in holding drill-downs.
- **Crypto & Alternative Assets (Tier 1):** Dedicated asset account subtypes (`real_estate`, `crypto`, `precious_metals`, `vehicle`, `private_equity`, `collectible`) with tailored forms and icons, smart crypto & metal symbol normalization (`BTC`/`ETH`/`SOL` → `*-USD`, `GOLD`/`XAU` → `GC=F`, `SILVER`/`XAG` → `SI=F`, `PLATINUM` → `PL=F`), live 24/7 spot quote refreshes updating manual crypto/metal account balances in Net Worth, and a dedicated **`Crypto`** asset class across Allocation, Target Drift, Rebalancing, and Retirement Planning.

---

## Planned Priorities

### 1. Multi-Currency & FX Support
*Goal: Support international accounts, travel spending, and globally held assets without leaving CashCache.*
- Per-account base currencies alongside a configurable reporting currency.
- Automated daily and historical FX rate fetching/caching (using the same caching pattern as `market_prices`).
- Unified net worth, cash flow, budget rollovers, and portfolio totals converted cleanly into the user's base currency.
- Currency gain/loss attribution on investment holdings so FX moves can be separated from underlying security returns.

### 2. Non-US Bank Aggregation
*Goal: Offer reliable automated sync outside the US & Canada.*
- **EU/UK Open Banking:** Integrations for **GoCardless (Nordigen)**, **Enable Banking**, and **FinTS/HBCI**.
- **International Importers:** Support for **CAMT.053** XML statements and regional CSV profiles with locale-aware date/decimal parsing.
- Provider capability registry so regional aggregators plug cleanly into the existing non-destructive sync engine.

### 3. Multi-User Households & Permissions
*Goal: Make CashCache work naturally for partners, families, and shared finances.*
- Distinction between **personal** and **shared household** accounts, transactions, and investment portfolios.
- Joint vs. individual budgets, category groups, and shared savings goals.
- Household member invites with granular visibility and edit roles (owner, partner/editor, read-only member).
- Per-user dashboards and consolidated household net worth views (extending existing partial ownership percentages).

### 4. Crypto & Alternative Assets
*Goal: Track cryptocurrency, precious metals, vehicles, private equity, and collectibles as first-class holdings with live pricing and optional read-only sync.*
- **Tier 1 *(Shipped)* — First-Class Crypto & Alternative Assets (Live Spot Pricing, Zero API Keys):** Tailored asset subtypes (`crypto`, `precious_metals`, `vehicle`, `private_equity`, `collectible`, `real_estate`), crypto/metal ticker normalization, live spot refreshes updating Net Worth, and a dedicated `Crypto` asset class.
- **Tier 2 — Read-Only On-Chain Wallet Sync (Self-Custody):**
  - Optional read-only public address tracking for **Bitcoin** (Mempool.space / Blockstream), **Ethereum** (public JSON-RPC for ETH + major ERC-20 tokens), and **Solana** (public JSON-RPC) to keep wallet balances and Net Worth updated on schedule with zero keys or custody risk.
- **Tier 3 — Optional Exchange Read-Only API Sync:**
  - Encrypted read-only API key integrations for crypto exchanges (e.g., Kraken, Coinbase), complementing existing Plaid support for Coinbase and Robinhood.

---

## Additional Ideas

- **Tax-Lot Tracking (FIFO / SpecID):** Track individual purchase lots, acquisition dates, and short- vs. long-term capital gains directly in CashCache.
- **Brokerage Trade CSV Importers:** First-class importers for Fidelity, Vanguard, Schwab, and Interactive Brokers transaction exports.
- **Money-Weighted Return (XIRR):** Complement time-weighted/benchmark return with cash-flow-aware XIRR across portfolios and individual holdings.
- **Opt-In Local/BYO-Key AI Assistant:** Owner-configured Ollama or OpenAI-compatible endpoint (encrypted at rest using the same system secret pattern as CMS Marketplace) for semantic/embedding-assisted transaction categorization (compact quantized static vectors or `/v1/embeddings` per-category centroids with confidence-tiered auto-categorization and one-tap chips), receipt OCR splitting, and natural-language Q&A over household spending and wealth data.
- **Native Mobile Polish & Store Releases:** Push notifications on iOS/Android, biometric unlock refinements, full retirement & analytics parity, privacy-safe iOS WidgetKit / Android Glance home-screen widgets (net worth / budget left; requires native build extensions outside Expo Go), and reproducible App Store / Play Store / TestFlight builds via EAS.
