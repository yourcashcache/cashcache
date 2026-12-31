# CashCache Mobile

Native iOS & Android app for **CashCache**, built with React Native, Expo SDK 58, Expo Router, and TypeScript (zero WebViews).

Shares API client logic, formatters, investment helpers, and TypeScript models with the web app via `@cashcache/core`.

## Features

- **Server Setup & Device Auth**: Connects to any self-hosted CashCache instance (`https://cashcache.example.com` or local LAN/localhost in dev), verifies `GET /api/v1/meta`, and authenticates using Bearer device tokens (`POST /api/v1/auth/device/login`) stored in hardware-backed `expo-secure-store`.
- **Security & Privacy**: Optional Face ID / Touch ID / Android Biometric unlock (`expo-local-authentication`), automatic privacy shield overlay when backgrounded, and global privacy mask (`••••`).
- **Top Header & Slide-Over Hamburger Drawer**: Matches the mobile web app with CashCache's nested-C logo, screen title, quick privacy-mask toggle, avatar shortcut, and a grouped slide-over drawer containing Theme, Privacy Mask, Lock Now, and Sign Out.
- **Full 12-View Native Parity** (zero WebViews):
  - **Dashboard (`Overview`)**: Net worth hero card, monthly cash flow & budget summary, unhealthy connection banner, alerts, tappable missing-info links, upcoming recurring preview, and recent transactions with full edit/tags/splits sheet.
  - **Net Worth**: Interactive `react-native-svg` area/line trend chart (`1M`, `3M`, `6M`, `YTD`, `1Y`, `ALL`), historical backfill button, grouped accounts list, and manual balance snapshot modal.
  - **Reports**: Cash flow summary & grouped Income vs. Spending bar chart, Financial Health (runway, debt-to-asset, housing ratio, FIRE progress), period-over-period comparison & category movers, spending by category, top merchants, fixed vs. discretionary mix & subscriptions, budget forecast, outliers, and tag rollup.
  - **Budgets**: Month selector, Auto-Fill from historical averages, `+ Cat` / category group creation, uncategorized spend warning, rollover badges & full rollover configuration/override modal.
  - **Transactions**: Infinite-scroll `FlatList`, search, date range / account / type / status filters, Auto-Categorize button, quick-add FAB, and full edit sheet (display name, category, tags, splits, exclude from budget, delete).
  - **Recurring**: 3 sub-tabs (**Forecast** with 90-day projected balance curve + Post/Skip actions, **Rules** CRUD with auto-post toggle, **Detect** recurring suggestions with one-tap creation).
  - **Accounts**: Grouped accounts with net assets/liabilities totals, Add/Edit/Delete Account, balance snapshots, RentCast property valuation refresh, and native **Mortgage Refi Evaluator** (FRED 30Y/15Y/10Y rates, breakeven, payoff vs. invest).
  - **Investments**: 4 sub-tabs (**Overview** with dual-line benchmark comparison `^GSPC`/`VTI`/`QQQ`/`VT`/`BND`, allocation bars & tax-aware rebalancing targets; **Analytics** with tax profile, concentration, cash-sweep after-tax comparisons, TLH & wash-sale checks, charitable lots, YTD tax & fee drag overrides; **Holdings** with ticker auto-lookup, `$0`-capable basis overrides & full Holding Detail modal; **Activity** with 12M dividend forecast bar chart, yields/YoC, time/type/account-filtered activity with ticker/shares/price/fees & Log Activity modal).
  - **Goals & Planning**: Savings goals CRUD plus the full **Retirement Planner** (Monte Carlo P10/P50/P90 trajectory with Linear/Log & Real/Nominal toggles, sensitivities, tax-advantage contribution waterfall, asset location, RMD strategy, early-retirement bridge, children summary, and full profile editor).
  - **Connections**: Plaid & SimpleFIN connection management, Add SimpleFIN token modal, auto-sync toggle, Sync/Full History triggers, sync run history modal, purge data, and delete options.
  - **Rules & Tags**: Automated categorization rules CRUD with multi-condition builder, dry-run preview modal, apply all, and color-coded tag management.
  - **Settings**: Preferences & privacy, Tax Profile editor, full Notification Preferences, Security (change password, 2FA TOTP setup/enable/disable, revoke other browser sessions), Connected Mobile Devices with revoke, Owner Admin (SQLite backups & household users), and account/server actions.

## Local Development

From the **repository root** (npm workspaces):

```bash
# 1. Install workspace dependencies
npm install

# 2. Type-check core & mobile
npx tsc --noEmit -p packages/core/tsconfig.json
npx tsc --noEmit -p mobile/tsconfig.json

# 3. Start Expo dev server
npm start --workspace=cashcache-mobile
```

Then press `i` for iOS Simulator, `a` for Android Emulator, or scan the QR code with **Expo Go (SDK 58)** or an Expo development build.

> **macOS note:** If this repository lives on a mounted network/external share (e.g. `/Volumes/...`), clone a local copy onto your Mac's SSD before running `npm install` and Expo so macOS gets native binaries and fast Metro file watching.

> **Note**: When connecting to a local HTTP backend (e.g., `http://192.168.1.50:8080` or `http://localhost:8080`), plain HTTP is allowed on local/private hosts. Non-local hosts require `https://`.

## Building Native Binaries (EAS)

```bash
cd mobile

# Install EAS CLI if needed
npm install -g eas-cli
eas login

# Development client (internal testing)
eas build --profile development --platform all

# Preview APK / internal iOS build
eas build --profile preview --platform android
eas build --profile preview --platform ios

# Production App Store / Play Store artifacts
eas build --profile production --platform ios
eas build --profile production --platform android
```

## CI / GitHub Actions

In GitHub Actions, type-checking runs automatically via:

```bash
npx tsc --noEmit -p mobile/tsconfig.json
```

For automated store/preview builds, configure an `EXPO_TOKEN` repository secret and run:

```yaml
- uses: expo/expo-github-action@v8
  with:
    eas-version: latest
    token: ${{ secrets.EXPO_TOKEN }}
- run: eas build --profile preview --platform all --non-interactive
  working-directory: mobile
```

## Bundle Identifiers & Scheme

- **App Name**: CashCache
- **Bundle ID (iOS)**: `com.cashcache.app`
- **Package Name (Android)**: `com.cashcache.app`
- **URL Scheme**: `cashcache://`
