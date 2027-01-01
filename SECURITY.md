# Security Policy

## Supported Versions

Security fixes are applied to the latest commit on the `main` branch and the most recent release.

| Version | Supported |
| --- | --- |
| `main` / latest | Yes |
| Older commits | No |

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Instead, report vulnerabilities privately through **GitHub Security Advisories** using the **Report a vulnerability** button on the repository's **Security** tab.

When reporting, please include:

- A clear description of the vulnerability and its potential impact.
- Step-by-step reproduction instructions or a minimal proof of concept.
- The affected commit SHA or configuration (e.g., SQLite vs. PostgreSQL, reverse-proxy setup).
- Any suggested remediation, if known.

We aim to acknowledge reports within **72 hours**, provide an initial assessment within **7 days**, and coordinate a fix before public disclosure.

## Security Architecture

CashCache is designed for self-hosting with a minimal attack surface:

- **Encryption at Rest:** Envelope encryption ([`internal/crypto/envelope.go`](internal/crypto/envelope.go), [`internal/crypto/secret.go`](internal/crypto/secret.go)) uses a 32-byte master key-encryption key (KEK) from `APP_ENCRYPTION_KEY` / `APP_ENCRYPTION_KEY_FILE` with AES-256-GCM to wrap per-user data-encryption keys (DEKs). Per-user DEKs encrypt provider credentials (Plaid `access_token`, SimpleFIN Access URL) and TOTP secrets. Derived system subkeys protect Web Push VAPID keys and subscription keys. Sensitive values are wrapped in `crypto.RedactedString` to prevent accidental logging or JSON serialization. Master keys can be rotated atomically via `/cashcache -rotate-kek -new-key-file=...`.
- **Authentication & Sessions:** Passwords are hashed with **Argon2id**. Session tokens are stored SHA-256 hashed in the database and delivered via `HttpOnly`, `SameSite=Lax`, and `Secure` (in production) cookies. Optional TOTP MFA and **WebAuthn Passkeys** (ES256, User Verification required, `signCount` rollback/clone detection, single-use challenges) are supported. `AUTH_TRUSTED_HEADER` is refused at startup unless `TRUSTED_PROXY_CIDRS` is explicitly set.
- **HTTP Hardening, CSRF & Rate Limiting:** API and app responses set strict security headers (`Content-Security-Policy` with no `'unsafe-inline'` in `script-src`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and `Strict-Transport-Security` when `COOKIE_SECURE=true`). Mutating `/api/v1/*` requests require `X-Requested-With: fetch` and pass `Sec-Fetch-Site` checks. Bounded fixed-window rate limiters protect authentication, setup, TOTP, and passkey endpoints. The PWA service worker uses `NetworkOnly` for `/api/*` so financial responses are never persisted to browser Cache Storage.
- **SSRF Protection:** [`internal/netguard`](internal/netguard/netguard.go) validates outbound dial targets and blocks private/RFC 1918, loopback, link-local, CGNAT, and IPv6 ULA addresses for SimpleFIN claims, Web Push endpoints, and institution icon fetches.
- **Outbound Network & Privacy Controls:** Owner-only **External Internet Services & Privacy** toggles in Settings let you individually enable or disable each keyless outbound lookup (Yahoo Finance market quotes, opt-in Yahoo Finance fund expense ratios, Freddie Mac mortgage rates, and institution icons) — or disable all of them in one click for air-gapped deployments.
- **Minimal Container Runtime:** Production images run on `gcr.io/distroless/static-debian12:nonroot` (UID/GID `65532`) with no shell or package manager.

## Production Hardening Checklist

- Prefer file-based secrets (`APP_ENCRYPTION_KEY_FILE`, `PLAID_SECRET_FILE`, `PLAID_WEBHOOK_SECRET_FILE`, `RENTCAST_API_KEY_FILE`, `CMS_MARKETPLACE_API_KEY_FILE`) with `chmod 600` over plaintext environment variables where supported.
- Review **Settings → External Internet Services & Privacy** and disable any outbound data sources not needed in your environment.
- Run behind HTTPS with `APP_ENV=production` and `COOKIE_SECURE=true`.
- Explicitly set `WEBAUTHN_RP_ID` and `WEBAUTHN_ALLOWED_ORIGINS` (e.g., `cashcache.example.com` and `https://cashcache.example.com`).
- Explicitly set `TRUSTED_PROXY_CIDRS` to your reverse proxy IP or subnet (required whenever `AUTH_TRUSTED_HEADER` is enabled).
- Set `PLAID_WEBHOOK_SECRET` if you expose `POST /api/v1/webhooks/plaid` to the internet.
- Protect the host volume containing your database and automated SQLite backups (`<DATA_DIR>/backups/`) with full-disk or encrypted offsite backups. Provider credentials, TOTP secrets, and push keys are encrypted at rest with AES-256-GCM, while financial ledger rows (balances, transactions, categories) remain queryable in SQL tables.
