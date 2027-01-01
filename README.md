<p>
  <img src="web/public/favicon.svg" alt="CashCache logo" width="64" height="64" />
</p>

# CashCache

A self-hosted personal finance platform shipped as a single static Go binary with an embedded Svelte 5 Progressive Web App (PWA) and a native iOS/Android companion app (React Native / Expo), designed to run in a minimal distroless container behind HTTPS.

> **Disclaimer:** Tax, mortgage, investment, and retirement calculators provide estimates for personal planning only and are not licensed financial, legal, or tax advice.

## Screenshots

*Captured from CashCache's built-in synthetic Demo Household.*

![CashCache Dashboard](docs/screenshots/dashboard.png)

| Recurring & Cash-Flow Runway | Investments & Portfolio | Mobile PWA |
| --- | --- | --- |
| ![CashCache Recurring](docs/screenshots/recurring.png) | ![CashCache Investments](docs/screenshots/investments.png) | ![CashCache Mobile Dashboard](docs/screenshots/mobile-dashboard.png) |

## Features

- **Account Aggregation & Sync:** Connect **Plaid** (transactions + investments, OAuth redirect, optional webhooks, pause/resume sync, `/item/remove`), **SimpleFIN Bridge**, **OFX/QFX & CSV imports**, and manual accounts. Non-destructive sync promotes pending rows to posted, preserves user edits, checks balance drift & reconciliation, pairs transfers automatically (including ±5d suggestions), and caches institution icons offline.
- **Customizable Dashboard & Onboarding:** Per-user rearrangeable, hideable, width-customizable Dashboard synced between Web and Mobile, Monthly CFO Briefing summary, actionable missing-info checklist, and first-run onboarding with a removable Demo Household.
- **Budgets, Ledger & Rules:** Category groups with monthly targets, quarterly/annual cadences, sinking funds, and deterministic rollovers; review queue with merchant normalization, aliases, and insights; dedicated **Cash Back & Rewards** income categorization; split transactions, tags, multi-condition auto-categorization rules (full create/edit, dry-run preview, retroactive apply); select-then-apply category picker; a thumb-friendly mobile bottom action sheet & desktop `⋯` action menu for quick editing, tagging, splitting, merchant insights, and recurring linking; and an infinite-scroll transaction ledger.
- **Recurring & Cash-Flow Projections:** Flexible recurring schedules (`daily`, `weekly`, `biweekly`, `semimonthly`, `monthly`, `quarterly`, `yearly`) with auto-post or projected-only modes, `30D–1Y` projected Liquid Cash & Net Worth curves, compact Account Runway table with per-account sparklines, creating/linking recurring rules directly from transactions, mortgage & transfer recurring detection, and prompted 1-click amount updates when bills change.
- **Net Worth, Real Estate & Mortgages:** Daily balance snapshots, partial ownership percentages, optional **RentCast** property valuation refreshes, linked mortgage equity tracking, and a mortgage rate/refinance evaluator.
- **Investments, Tax Lots & Analytics:** Holdings snapshots, FIFO / SpecID tax lots with 30-day wash-sale warnings, brokerage CSV imports (Fidelity, Vanguard, Schwab, IBKR), portfolio XIRR, automated daily stock/ETF market quotes with ticker lookup, portfolio vs. benchmark comparison (S&P 500, VTI, QQQ, VT, BND), manual cost-basis overrides, asset allocation & target drift, tax-aware rebalancing, federal + US state tax profile, quantified tax insights (cash sweep, tax-loss harvesting, asset location), built-in plus opt-in automatic Yahoo Finance fund expense-ratio lookup, fee drag analysis, forward dividend calendar, per-holding drill-down, and time-filtered activity.
- **Long-Term Retirement Planner & ACA Estimator:** Monte Carlo simulator with optional logarithmic scale, side-by-side scenario comparison, 1928–2025 historical sequence-of-returns backtest, Roth conversion & ACA/IRMAA cliff optimizer, partner & children expense modeling, Social Security estimator, glide path, and a 2026 ACA Pre-Medicare Healthcare Estimator with optional **CMS HealthCare.gov Marketplace API** lookups (owner-configured in Settings or via env var).
- **Opt-In Credit Card Rewards Optimizer:** Disabled by default per user; ships with a curated catalog of 31 popular US credit cards plus optional owner-triggered or scheduled **OpenCard DB** (`cards-all.json`) auto-sync, custom card rules/caps/merchant exclusions, missed-rewards audits, annual-fee ROI, Best Card cheat sheet, and per-transaction estimated rewards in the ledger.
- **Reports, Vault & Privacy:** Cash flow, Sankey diagram, top merchants, category trends, budget forecasts, financial health, net worth trends, unified date-range picker (including YTD & Custom), DEK-encrypted Household Document Vault, Web Push alerts with quiet hours and per-device lock-screen privacy mode, WebAuthn Passkeys (Face ID / Touch ID) sign-in, per-device App Lock with background privacy shield, one-click balance privacy mask, owner-only **External Internet Services & Privacy** controls in Settings (individually toggle or 1-click disable all keyless outbound lookups — market quotes, opt-in fund expense ratios, Freddie Mac mortgage rates, and institution icons — for strict offline/air-gapped deployments), and light/dark themes.
- **Native Mobile Companion (`mobile/`):** Cross-platform Expo / React Native iOS & Android app sharing TypeScript types and API client logic via `@cashcache/core` and the OpenAPI 3.1 contract (`api/openapi.yaml`).

## Quick Start (Docker / Podman Compose)

1. Clone the repository and copy the environment template:
   ```bash
   git clone https://github.com/yourcashcache/cashcache.git
   cd cashcache
   cp .env.example .env
   ```

2. Generate a 32-byte encryption key and set `APP_ENCRYPTION_KEY` in `.env` (or mount `APP_ENCRYPTION_KEY_FILE` as a secret file with `chmod 600`):
   ```bash
   openssl rand -hex 32
   ```

3. Start the container using the pre-built multi-arch image (`linux/amd64`, `linux/arm64`):
   ```bash
   docker compose pull && docker compose up -d
   ```
   Or build locally from source instead:
   ```bash
   docker compose up -d --build
   ```
   The included `docker-compose.yml` uses a named volume (`cashcache_data:/data`), which automatically preserves the distroless `nonroot` (`65532:65532`) ownership. If you switch to a host bind mount (`./data:/data`), set ownership first:
   ```bash
   mkdir -p ./data && chown -R 65532:65532 ./data
   ```

4. Open the app over HTTPS (or `http://localhost:8080` for local testing) to create the initial owner account.

## Configuration

All runtime configuration is supplied via environment variables parsed in [`internal/config/config.go`](internal/config/config.go).

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port inside the container/process. |
| `APP_ENV` | `development` | Set to `production` to require an explicit encryption key and enable secure cookie defaults. |
| `DATA_DIR` | `./data` | Directory for the SQLite database, automated backups, and cached assets. |
| `DATABASE_URL` | `sqlite://<DATA_DIR>/cashcache.db` (auto-uses legacy `money.db` if present) | Database DSN (`sqlite://...` or `postgres://...` / `postgresql://...`). |
| `APP_ENCRYPTION_KEY` | *(required in prod)* | 32-byte master key encoded as 64 hex chars or base64. Auto-generated to `.dev-encryption-key` in development only. |
| `APP_ENCRYPTION_KEY_FILE` | *(unset)* | Path to a file containing the 32-byte master key (recommended in production; `chmod 600`). |
| `COOKIE_SECURE` | `true` in prod, `false` in dev | Marks session cookies `Secure` and enables `Strict-Transport-Security`. |
| `TRUSTED_PROXY_CIDRS` | Loopback + RFC 1918 | Comma-separated IPs/CIDRs trusted for forwarded headers. **Must be explicitly set** when `AUTH_TRUSTED_HEADER` is enabled. |
| `AUTH_TRUSTED_HEADER` | *(unset)* | Optional reverse-proxy auth header (e.g., `Remote-User` from Authelia/Authentik/Tailscale). |
| `WEBAUTHN_RP_ID` | Derived from request host | Recommended in production to pin WebAuthn relying-party ID (e.g., `cashcache.example.com`). |
| `WEBAUTHN_ALLOWED_ORIGINS` | Derived from request host | Comma-separated allowed WebAuthn origins (e.g., `https://cashcache.example.com`). |
| `SYNC_INTERVAL_HOURS` | `12` | Scheduled provider sync interval in hours (`0` disables scheduled sync). |
| `MARKET_DATA_ENABLED` | `true` | Enables automated daily stock/ETF quotes and benchmark comparisons via Yahoo Finance chart API. |
| `MARKET_DATA_INTERVAL_HOURS` | `6` | Scheduled market quote refresh interval in hours (`0` disables scheduled refreshes). |
| `BACKUP_RETENTION_DAYS` | `14` | Daily SQLite `VACUUM INTO` backup retention in days (`0` disables scheduled backups). |
| `PLAID_CLIENT_ID` | *(unset)* | Optional Plaid API client ID. |
| `PLAID_SECRET` | *(unset)* | Optional Plaid API secret. |
| `PLAID_SECRET_FILE` | *(unset)* | File-based alternative to `PLAID_SECRET`. |
| `PLAID_ENV` | `sandbox` | Plaid environment (`sandbox`, `development`, or `production`). |
| `PLAID_REDIRECT_URI` | *(unset)* | Optional Plaid OAuth redirect URI (e.g., `https://cashcache.example.com/connect/plaid/oauth`). |
| `PLAID_WEBHOOK_URL` | *(unset)* | Optional publicly reachable URL for Plaid webhooks. |
| `PLAID_WEBHOOK_SECRET` | *(unset)* | Optional shared secret validated on `POST /api/v1/webhooks/plaid` (`X-Webhook-Secret` header or `?secret=`). |
| `PLAID_WEBHOOK_SECRET_FILE` | *(unset)* | File-based alternative to `PLAID_WEBHOOK_SECRET`. |
| `RENTCAST_API_KEY` | *(unset)* | Optional RentCast API key for automated property valuation refreshes. |
| `RENTCAST_API_KEY_FILE` | *(unset)* | File-based alternative to `RENTCAST_API_KEY`. |
| `CMS_MARKETPLACE_API_KEY` | *(unset)* | Optional CMS HealthCare.gov Marketplace API key for live county/ZIP 2026 ACA Silver benchmarks (can also be set encrypted in Settings by the owner). |
| `CMS_MARKETPLACE_API_KEY_FILE` | *(unset)* | File-based alternative to `CMS_MARKETPLACE_API_KEY`. |
| `VAPID_SUBJECT` | Derived from `PLAID_REDIRECT_URI` if HTTPS | Contact URL or `mailto:` address for Web Push VAPID claims (e.g., `https://cashcache.example.com`). |

## Database Options

- **SQLite (default):** Uses pure-Go `modernc.org/sqlite` (zero CGO) in WAL mode with separate read/write pools. When `BACKUP_RETENTION_DAYS > 0`, CashCache runs daily online backups (`VACUUM INTO`) into `<DATA_DIR>/backups/` and prunes expired snapshots.
- **PostgreSQL:** Set `DATABASE_URL=postgres://user:pass@host:5432/cashcache?sslmode=disable` (powered by `pgx/v5`). Both SQLite and PostgreSQL share matching versioned `goose` migrations in [`migrations/`](migrations/).

## Reverse Proxy & HTTPS

HTTPS is required by browsers outside `localhost` for **WebAuthn Passkeys**, **Web Push notifications**, and **installable PWA service workers**.

Example **Caddy** configuration with short upstream retries for low-downtime container restarts:

```caddyfile
cashcache.example.com {
    reverse_proxy 127.0.0.1:8080 {
        transport http {
            dial_timeout 500ms
        }
        lb_try_duration 15s
        lb_try_interval 200ms
    }
}
```

Set `APP_ENV=production`, `COOKIE_SECURE=true`, `WEBAUTHN_RP_ID=cashcache.example.com`, `WEBAUTHN_ALLOWED_ORIGINS=https://cashcache.example.com`, and an explicit `TRUSTED_PROXY_CIDRS` matching your proxy address or subnet.

## CLI Flags & Maintenance

The `/cashcache` binary provides maintenance flags in addition to running the HTTP server:

```bash
# Built-in container healthcheck (GET http://127.0.0.1:<PORT>/api/v1/health)
/cashcache -healthcheck

# Atomically re-wrap all per-user DEKs and system-encrypted secrets to a new master key
/cashcache -rotate-kek -new-key-file=/path/to/new-key

# Trigger a one-shot sync for a specific provider connection
/cashcache -sync-connection=<connection-id>
/cashcache -sync-connection=<connection-id> -full-history
```

When rotating `APP_ENCRYPTION_KEY`, back up your database first, run `-rotate-kek`, and then start the server configured with the new key.

## Local Development

Prerequisites: **Go 1.24+** and **Node.js 24+**.

```bash
# Backend API (terminal 1)
make dev-api

# Frontend Vite dev server (terminal 2)
make dev-web

# Type-check + form-label audit + production frontend build
cd web && npm run check && npm run build

# Full production binary (embeds web/dist)
make build

# Run Go tests with race detector
make test
```

If you run `go test ./...` before building the frontend, build `web/dist` once first so `//go:embed all:dist` in [`web/embed.go`](web/embed.go) has files to embed.

## Monorepo & Native Mobile App

The repository uses npm workspaces to keep web and mobile clients aligned with the Go backend:

- `packages/core/` (`@cashcache/core`): Shared TypeScript domain types, currency/date formatters, category packs, investment helpers, and typed API client.
- `web/`: Svelte 5 + Vite + Tailwind CSS Progressive Web App (embedded into the Go binary via `web/embed.go`).
- `mobile/`: Native React Native / Expo companion app for iOS and Android (see [`mobile/README.md`](mobile/README.md)).
- `api/openapi.yaml`: OpenAPI 3.1.0 specification contract-tested against all live `/api/v1` routes.

## Architecture, Security & Roadmap

- Architecture overview: [`docs/DESIGN.md`](docs/DESIGN.md)
- Security architecture, production hardening, and vulnerability reporting: [`SECURITY.md`](SECURITY.md)
- Upcoming priorities (multi-currency, non-US bank sync, multi-user households, crypto & alternative assets): [`ROADMAP.md`](ROADMAP.md)

## License

Licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. See [`LICENSE`](LICENSE) for the full text.
