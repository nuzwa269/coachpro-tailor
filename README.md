# Coachpro Tailor

Offline shop management for tailors (Windows desktop): customers, measurements,
orders with receipts and cutting slips, work stages, workers' piece-rate ledger,
expenses, reports, backups, Urdu + English. Sold per computer with offline licence keys.

## Layout
- `cmd/coachpro` – the shop app (Go + WebView2 window, single exe).
- `cmd/keygen` – the seller's Key Maker (never shipped to shops).
- `cmd/devserver` – runs either UI in a normal browser for testing (`go run ./cmd/devserver`, or `-keygen DIR`).
- `internal/store` – SQLite database (pure Go, modernc.org/sqlite), schema, queries.
- `internal/api` – all app actions, roles, licence gating, backup/restore.
- `internal/license` – Ed25519 licence keys, machine code, trial/grace/lock policy.
- `internal/keygen` – seller key file (AES-GCM + PBKDF2), key issuing, sales register, exe preparing.
- `internal/winhost` – local server with per-launch token + WebView2 window, file dialogs.
- `web/static` – shop UI (vanilla JS modules, Urdu/English strings in `js/strings.js`).
- `web/keygen/ui` – Key Maker UI.
- `installer/CoachproTailor.iss` – Inno Setup script; `docs/` – user and seller guides.

## Build
`./build.sh` (needs Go and go-winres). Output in `dist/`.

## Licence model
The shop exe carries an empty 32-byte public-key slot. The Key Maker writes the
seller's Ed25519 public key into a copy of the exe ("Prepare app"). Keys are
`CPT-…` base32 of (type, machine code, dates, shop name) + signature, bound to the
machine code. Trial 14 days; after expiry 14 days read-only with a warning, then
fully locked (only the key screen). Data is never deleted.
