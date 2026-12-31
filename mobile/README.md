# CashCache Mobile

Native iOS & Android app for **CashCache**, built with React Native, Expo SDK 58, Expo Router, and TypeScript (zero WebViews).

Shares API client logic, formatters, investment helpers, and TypeScript models with the web app via `@cashcache/core`.

## Features

- **Server Setup & Device Auth**: Connects to any self-hosted CashCache instance (`https://cashcache.example.com` or local LAN/localhost in dev), verifies `GET /api/v1/meta`, and authenticates using Bearer device tokens (`POST /api/v1/auth/device/login`) stored in hardware-backed `expo-secure-store`.
- **Security & Privacy**: Optional Face ID / Touch ID / Android Biometric unlock (`expo-local-authentication`), automatic privacy shield overlay when backgrounded, and global privacy mask (`••••`).
- **Top Header & Slide-Over Hamburger Drawer**: Matches the mobile web app with CashCache's nested-C logo, screen title, quick privacy-mask toggle, avatar shortcut, and a grouped slide-over drawer containing Theme, Privacy Mask, Lock Now, and Sign Out.
- **7 Native Screens**:
  - **Overview**: Net worth hero card, monthly cash flow & budget summary, missing-info items, recent transactions with tap-to-categorize sheet.
  - **Transactions**: Infinite-scroll `FlatList`, search bar, type/status filter chips, quick-add FAB, tap-to-categorize sheet.
  - **Budgets**: Month selector, category groups with progress bars and rollover indicators, tap-to-edit monthly target modal.
  - **Recurring & Forecast**: 30-day cash projection, 90-day low-water mark by account, and upcoming bills & income events.
  - **Net Worth**: Interactive `react-native-svg` area/line trend chart (`3M`, `6M`, `1Y`, `ALL`), grouped accounts list, manual balance snapshot modal.
  - **Investments**: Portfolio totals with one-tap quote refresh, benchmark comparison (`^GSPC`, `VTI`, `QQQ`, `VT`, `BND`), and holdings list with `$0`-capable cost basis override modal.
  - **Settings & Devices**: Appearance, privacy mask, Face ID / biometric lock, connected mobile devices with revoke, and account/server actions.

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
