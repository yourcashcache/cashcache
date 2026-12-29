# Architecture & Design Plan: Self-Hosted Personal Finance App

## 1. Goals & Requirements

- **Self-hosted & single-container:** Minimal operational overhead, low memory footprint, runs on a homelab server behind HTTPS (Tailscale Serve, Caddy, Traefik, or Nginx).
- **Minimal attack surface:** Runtime image built on `gcr.io/distroless/static-debian12:nonroot` (no shell, no package manager, non-root UID `65532`, bundled CA certs for Plaid/SimpleFIN HTTPS).
- **Database portability:** SQLite by default (pure-Go `modernc.org/sqlite`, zero CGO) with a clean `Store` interface and parallel PostgreSQL migrations for future `DATABASE_URL=postgres://...` support.
- **Budgeting style:** Category budgets with optional rollovers and template inheritance (Mint/Monarch style).
- **Brokerage & Net Worth:** Account balances, daily balance snapshots, holdings snapshots, investment transactions (buys, sells, dividends, fees), and asset allocation history.
- **Financial aggregation:** Unified provider layer supporting **SimpleFIN Bridge**, **Plaid** (transactions + investments), and **Manual / CSV import**.
- **Client UX:** Installable **Svelte 5 PWA** embedded directly into the Go binary via `//go:embed`.

---

## 2. High-Level Architecture

```
┌──────────────────────────────────────────────────────────────────────┐
│              Single Distroless Container (nonroot:65532)             │
│                                                                      │
│  ┌───────────────────────────┐     ┌──────────────────────────────┐  │
│  │  Svelte 5 + TS PWA (Vite) │────▶│  Go HTTP API (/api/v1)       │  │
│  │  Embedded via //go:embed  │     │  Auth, Budgets, Ledger,      │  │
│  │  (Workbox + ECharts)      │     │  Portfolio, Net Worth        │  │
│  └───────────────────────────┘     └──────────────┬───────────────┘  │
│                                                   │                  │
│  ┌───────────────────────────┐     ┌──────────────▼───────────────┐  │
│  │  In-Process Scheduler     │────▶│  Sync & Rules Engine         │  │
│  │  (cron + manual trigger)  │     │  Dedup, Transfers, Rules     │  │
│  └───────────────────────────┘     └───────┬──────────────┬───────┘  │
│                                            │              │          │
│                           ┌────────────────▼───┐    ┌─────▼───────┐  │
│                           │ Provider Adapters  │    │ Store Layer │  │
│                           │ • SimpleFIN Bridge │    │ • SQLite    │  │
│                           │ • Plaid API        │    │ • Postgres  │  │
│                           │ • Manual / CSV     │    │   (future)  │  │
│                           └────────────────────┘    └─────────────┘  │
└──────────────────────────────────────────────────────────────────────┘
```

### Tech Stack

| Layer | Choice | Rationale |
|---|---|---|
| **Backend** | Go 1.24+, `chi` v5, `slog` | Tiny static binary (`CGO_ENABLED=0`), low RAM (~30–50 MB), strong concurrency for sync jobs. |
| **Frontend** | Svelte 5 + TypeScript + Vite 6 + Tailwind CSS v4 + `vite-plugin-pwa` | Crisp reactivity via runes (`$state`, `$derived`) for budget grids and split editors; tiny bundle; installable mobile/desktop PWA. |
| **Charts** (Phase 4) | Apache ECharts | Framework-agnostic, strong financial time-series, stacked areas, and zoom/crosshair support. |
| **Database (Default)** | SQLite (`modernc.org/sqlite`) | Pure Go / no CGO, enables static distroless binary, single-file backups, WAL mode. |
| **Database (Future)** | PostgreSQL (`pgx/v5`) | Enabled via `DATABASE_URL=postgres://...` using the same `Store` interface and dialect-specific `goose` migrations. |
| **Migrations** | `goose` v3 (embedded SQL) | Versioned, explicit DDL in `migrations/sqlite/` and `migrations/postgres/`. |
| **Container Runtime** | `gcr.io/distroless/static-debian12:nonroot` | Minimal attack surface, bundled TLS root CAs, UID/GID `65532`, built-in `/money -healthcheck` mode (no shell/`curl` needed). |

---

## 3. Database Portability Rules (SQLite Now, Postgres Later)

Enforced from Day 1 so switching to PostgreSQL requires zero handler or domain rewrites:

1. **Money & Fractional Shares:**
   - Store cash amounts as **`int64` minor units** (e.g., cents) paired with an ISO-4217 currency code (`USD`).
   - Store fractional share quantities and security unit prices as **scaled `int64` micro-units** (`× 10^6`, 6 decimal places). Never use floating point (`FLOAT`/`REAL`).
2. **Primary Keys:** Application-generated **UUIDv7** stored as `TEXT` (time-sortable, globally unique, identical across SQLite and PostgreSQL).
3. **Dates & Timestamps:**
   - Calendar dates (transaction date, snapshot date, budget month) stored as ISO strings (`YYYY-MM-DD` / `YYYY-MM`).
   - Timestamps stored as RFC3339 UTC strings in SQLite and `TIMESTAMPTZ` in PostgreSQL.
4. **SQLite Concurrency Hygiene:**
   - Enable `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
   - Separate read pool (`MaxOpenConns(4)`) from a single-connection write pool (`MaxOpenConns(1)`) so concurrent reads and writes never trigger `SQLITE_BUSY`.
5. **Migration Layout:** `migrations/sqlite/` and `migrations/postgres/` share matching logical version numbers.

---

## 4. Financial Provider Layer (Plaid & SimpleFIN)

Users can mix **Plaid**, **SimpleFIN**, and **Manual / CSV** accounts in the same instance.

### Unified `Provider` Interface

```go
type Provider interface {
    Type() ProviderType // "plaid" | "simplefin" | "manual"
    Sync(ctx context.Context, conn Connection, cursor string) (*SyncResult, error)
}
```

A `SyncResult` returns normalized:
- **Accounts & Balances** (current, available, type/subtype, currency, timestamp)
- **Transactions** (added, modified, removed, pending flag, raw JSON)
- **Holdings & Securities** (ticker, CUSIP/ISIN, name, type, quantity, price, market value, optional cost basis)
- **Investment Transactions** (buy, sell, dividend, interest, fee, transfer, split)
- **Next Cursor & Health Status** (`healthy`, `needs_reauth`, `error`)

### Provider Differences & Strategy

| Capability | Plaid | SimpleFIN Bridge | Strategy |
|---|---|---|---|
| **Connection Setup** | `/link/token/create` → Plaid Link UI → `/item/public_token/exchange` | Paste base64 Setup Token → single `POST` claim → permanent Access URL | Provider-specific connect flows; credentials encrypted identically with AES-256-GCM. |
| **Transactions Sync** | Cursor-based `/transactions/sync` | Date-windowed `GET /accounts?start-date=<ts>&pending=1` | Store cursor for Plaid; poll rolling 30–60 day window with idempotent upsert for SimpleFIN. |
| **Brokerage Holdings** | First-class `/investments/holdings/get` | Optional `holdings` array (institution-dependent) | Ingest SimpleFIN holdings when present; allow manual/CSV fallback otherwise. |
| **Investment Activity** | First-class `/investments/transactions/get` | Reported in regular transaction stream | Map Plaid natively; normalize SimpleFIN brokerage cash flows via rules. |
| **Sync Frequency** | Every 6–12h + optional webhook | Strict rate limits (1–2×/day max + cooldown) | Per-provider rate limiter & configurable schedule. |
| **Re-authentication** | `ITEM_LOGIN_REQUIRED` → Plaid Link Update Mode | Fix login in SimpleFIN Bridge UI; next sync recovers | Surface status badge + one-click re-auth / retry. |

### Reconciliation & Non-Destructive Sync

- **Pending → Posted Promotion:**
  - *Plaid:* Match via `pending_transaction_id` to upgrade the existing row in place.
  - *SimpleFIN:* Match posted rows against open pending rows on `(account_id, amount_cents, date ±5 days, normalized description similarity)`.
  - Preserves user edits (category, split, tags, notes) made while pending.
- **Never Overwrite User Edits:** Separate provider fields (`original_description`, `merchant_name`) from user fields (`display_name`, `category_id`, `notes`, `user_modified_at`).
- **Transfer Auto-Linking:** Match opposite-sign equal amounts across owned accounts within ±3 days via `transfer_pair_id` and mark `type = 'transfer'`.

---

## 5. Core Data Model

- **Connections & Audit:** `provider_connections`, `sync_runs`
- **Accounts & Net Worth:** `accounts`, `balance_snapshots` (`UNIQUE(account_id, snapshot_date)`)
- **Transactions, Splits, Tags & Rules:** `transactions`, `transaction_splits`, `tags`, `transaction_tags`, `rules`
- **Budgets & Rollovers:** `category_groups`, `categories`, `budget_periods` (`UNIQUE(category_id, month)`)
- **Investments:** `securities`, `holdings_snapshots` (`UNIQUE(account_id, security_id, snapshot_date)`), `investment_transactions`
- **Auth & Settings:** `users`, `sessions`, `app_settings`

### Deterministic Rollover Formula (Mint/Monarch Style)

- Missing `budget_periods` row for month `M` inherits `budgeted_cents` from the most recent prior month.
- `spent(M)` = net outflows (expenses minus refunds) assigned to the category in month `M` (respecting splits and `is_excluded_from_budget`).
- `carry_in(M)`:
  - If `rollover_override_cents` is set → use it.
  - Else if `rollover_enabled` → `available(M-1)` (clamped to `>= 0` when `rollover_allow_negative = false`, and `<= rollover_cap_cents` if set).
  - Else → `0`.
- `available(M) = carry_in(M) + budgeted(M) - spent(M)`.

---

## 5b. Automated Recurring Transactions & Projected Balances

- **Recurring Rules (`recurring_rules`):** Support `daily`, `weekly`, `biweekly`, `semimonthly` (two days per month, default 1st & 15th), `monthly`, `quarterly`, and `yearly` schedules with configurable `interval_count`, `start_date`/`end_date`, month-end clamping (e.g., 31st → Feb 28/29 → Mar 31), and optional `transfer_account_id` for dual-account transfers (e.g., rent/savings transfers, credit card payments).
- **Two Execution Modes:**
  - `auto_post = true`: Background scheduler runs at startup and hourly, automatically creating posted transactions (plus paired opposite-sign transfer transactions when `transfer_account_id` is set), updating manual account balances and daily `balance_snapshots`, recording a `posted` row in `recurring_occurrences`, and advancing `next_due_date`.
  - `auto_post = false`: Projected schedule only—great for synced Plaid/SimpleFIN accounts. Phase 2 will automatically reconcile incoming synced transactions against upcoming occurrences within `match_merchant_pattern` and `match_amount_tolerance_cents` tolerances.
- **Projected Balances Engine (`internal/recurring`):**
  - Expands all active rules across a configurable horizon (default 90 days, up to 365 days), excluding occurrences already marked `posted`, `matched`, or `skipped` so projections never double-count.
  - Produces day-by-day running balance curves per account and net cash totals, applying `-amount_cents` to `transfer_account_id` when configured.
  - Computes 30 / 60 / 90-day projected balances and flags each account's **lowest balance ("low-water mark")** date and amount to catch overdrafts before they happen.

---

## 6. Security & Self-Hosting Design

1. **Encryption at Rest:** Encrypt provider credentials (Plaid `access_token`, SimpleFIN Access URL) using **AES-256-GCM** with random 12-byte nonces. Load key from `APP_ENCRYPTION_KEY` or `APP_ENCRYPTION_KEY_FILE`. Production mode refuses to boot without an explicit key.
2. **Secret Redaction:** Sensitive credential strings use `crypto.RedactedString` implementing `fmt.Stringer`, `slog.LogValuer`, and `json.Marshaler` returning `[REDACTED]`.
3. **Authentication & CSRF:**
   - Argon2id password hashing + HTTP-only `SameSite=Lax` (`Secure` in production) session cookies (token stored SHA-256 hashed in DB).
   - Mutating `/api/v1/*` requests require `X-Requested-With: fetch` to mitigate cross-site request forgery.
   - Optional trusted reverse-proxy header mode (`AUTH_TRUSTED_HEADER=Remote-User`) for Authelia / Authentik / Tailscale setups.
4. **Distroless Runtime & Healthcheck:**
   - Runs as `nonroot:nonroot` (`65532:65532`) in `gcr.io/distroless/static-debian12:nonroot`.
   - Binary provides `-healthcheck` flag executing `GET http://127.0.0.1:<PORT>/api/v1/health` (exit `0` on HTTP `200`, `1` otherwise) for Docker `HEALTHCHECK`.
   - Uses named Docker volume `money_data:/data` by default to preserve `65532:65532` ownership automatically.
5. **Backups & Portability:** Daily SQLite online backup (`VACUUM INTO`) planned for Phase 5; CSV import ships in Phase 1.

---

## 7. Svelte 5 PWA Design

- **Build & Embedding:** Built via Vite (`web/dist/`) and embedded directly into the Go binary via `//go:embed all:dist`.
- **Service Worker (`vite-plugin-pwa` / Workbox):**
  - Precaches static app shell (HTML/JS/CSS/icons) for fast launch.
  - Strictly enforces **`NetworkOnly`** for `/api/*` so financial data is never written to browser Cache Storage on disk.
  - Displays a non-intrusive offline status banner when connectivity is lost.
- **Responsive Mobile-First Shell:**
  - Fixed bottom navigation bar on mobile with `env(safe-area-inset-bottom)` padding.
  - Sidebar navigation on desktop (`md+`).
  - `viewport-fit=cover` and `display: standalone` for native-like mobile experience.
- **Self-Hosted PWA Notes:**
  - HTTPS is required for service worker install outside `localhost` (use Tailscale Serve, Caddy, Traefik, etc.).
  - **Plaid OAuth on iOS standalone PWA:** Major OAuth banks can pop out into Safari during redirect. Phase 2 will expose `/connect/plaid/oauth` (`receivedRedirectUri`) and show a hint to link OAuth banks from a standard browser tab if running in iOS standalone mode.

---

## 8. Phased Implementation Roadmap

| Phase | Scope | Exit Criteria |
|---|---|---|
| **Phase 1: Foundation & Core Ledger** | Repo scaffold, SQLite + Postgres migrations, `Store` interface, AES-GCM cipher, Argon2id auth, manual accounts/balance snapshots, transactions CRUD, CSV import, recurring rules, auto-posting scheduler, projected balances, Svelte 5 PWA shell, distroless Dockerfile. | Build & test pass; single binary serves embedded PWA and persists data cleanly. |
| **Phase 2: Provider Sync (SimpleFIN → Plaid)** | `Provider` interface, scheduler + `sync_runs` audit, SimpleFIN claim & sync, Plaid Link (+ Update Mode & OAuth route) & `/transactions/sync`, pending→posted reconciliation, transfer auto-linking, recurring occurrence matching against synced transactions. | Real accounts sync on schedule without duplicates or clobbering user edits. |
| **Phase 3: Budgets & Rules Engine** | Category groups, monthly targets, deterministic rollover calculation, split transactions, tags, auto-categorization rules with dry-run & retroactive apply, automated recurring-bill pattern detection from history. | Full monthly budgeting workflow with rollovers and automated rules. |
| **Phase 4: Brokerage & Net Worth Analytics** | Plaid `/investments/*`, SimpleFIN holdings parsing, manual holdings, securities classification, `holdings_snapshots`, balance history backfill, ECharts Investments & Net Worth views. | Accurate holdings, asset allocation, dividends, and net worth trend charts. |
| **Phase 5: Hardening & Postgres Support** | Scheduled `VACUUM INTO` backups, Plaid webhooks, optional TOTP, Postgres `Store` implementation tested alongside SQLite in CI. | Production-ready self-hostable release supporting both SQLite and PostgreSQL. |
