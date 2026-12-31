# CashCache Roadmap

CashCache aims to stay lightweight and self-hosted—a single static Go binary with an embedded Svelte 5 PWA, paired with an OpenAPI-backed native React Native/Expo mobile app—while offering deep personal finance, tax, and retirement planning.

## Recently Shipped

- **CashCache Rebrand & Visual Identity:** Renamed project to CashCache with backwards-compatible upgrades (`money.db` auto-fallback and legacy session cookie dual-read) and a Swiss minimal nested-C logo across web, PWA, and mobile.
- **Monorepo, OpenAPI 3.1 & Native Mobile App:** Shared `@cashcache/core` TypeScript package, full OpenAPI 3.1 contract verified against the live `chi` router, SHA-256 Bearer device-token auth, Connected Mobile Devices UI, and native iOS/Android Expo SDK 52 app (no WebViews).
- **Daily Stock/ETF Market Quotes & Benchmark Comparison:** Keyless Yahoo Finance v8 chart API integration cached in SQLite/PostgreSQL (`market_prices`), background quote refreshes for manual holdings, ticker auto-lookup when adding holdings, portfolio vs. benchmark comparison charts (S&P 500, VTI, QQQ, VT, BND) with max drawdown and annualized volatility, and daily market price history in holding drill-downs.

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

---

## Additional Ideas

- **Tax-Lot Tracking (FIFO / SpecID):** Track individual purchase lots, acquisition dates, and short- vs. long-term capital gains directly in CashCache.
- **Brokerage Trade CSV Importers:** First-class importers for Fidelity, Vanguard, Schwab, and Interactive Brokers transaction exports.
- **Money-Weighted Return (XIRR):** Complement time-weighted/benchmark return with cash-flow-aware XIRR across portfolios and individual holdings.
- **Semantic / Embedding-Assisted Categorization:** Lightweight similarity matching on top of deterministic rules/history/heuristics—either compact quantized static embeddings (e.g., int8 Model2Vec / subword vectors in pure Go) or an opt-in local Ollama/OpenAI-compatible `/v1/embeddings` endpoint—maintaining per-category centroid vectors learned from user-categorized transactions, with confidence-tiered hybrid resolution (high-confidence auto-categorization, medium-confidence one-tap suggestion chips in the categorizer UI).
- **Native Mobile Polish & Store Releases:** Push notifications on iOS/Android, biometric unlock refinements, full retirement & analytics parity, and reproducible App Store / Play Store / TestFlight builds via EAS.
