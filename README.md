# Epoch

**Git for local and remote databases.** Snapshot MySQL/MariaDB, PostgreSQL and SQLite
databases, track them on branches, see exactly what changed before you restore, and
export the schema as a diagram — from one Windows desktop app.

Wails v2 (Go 1.25) · React 18 + TypeScript · Tailwind + Radix · React Flow · a single
`.exe`, no server, no cloud.

![Epoch snapshot timeline](docs/screenshots/timeline.png)

---

## Why it exists

Restoring a database by hand means finding the right dump, hoping it is current, and
discovering what changed only after it is too late. Epoch makes that a reversible,
reviewable operation:

- **Snapshot** — a compressed, verified copy of schema *and* rows.
- **Diff** — the exact schema and cell-level changes between any two states.
- **Restore** — one click, always preceded by a hidden safety snapshot.
- **Branch** — experiment on a copy of history without moving `main`.

---

## Features

### Universal auto-detect

Epoch scans on launch and finds what you actually have:

| Source | How it is found |
|---|---|
| Docker | `docker ps` parsed for `mysql`, `mariadb`, `postgres`; ports, env credentials and health read from the container |
| XAMPP / Laragon / native | Loopback port probe (`3306`, `3307`, `5432`, …) plus client-binary discovery in common install roots |
| SQLite | File picker, or drag-and-drop any `.db` / `.sqlite` / `.sqlite3` file |

Engine detection uses the wire protocol, so a database on a non-standard port
(`mysql_db` on `3307`, Postgres on `6432`) is identified correctly instead of being
guessed from the port number. Containers without a published port still work through
`docker exec`.

### Snapshots you can trust

- `mysqldump --single-transaction --routines --triggers`, `pg_dump`, `docker exec`, or an
  atomic SQLite copy — gzip-compressed, with a JSON metadata sidecar.
- Per-table row capture is capped (`rowSnapshotLimit`, default 20 000). Tables that hit
  the cap are counted, persisted, and surfaced as a **`PARTIAL ROWS`** badge on the
  timeline card and in the snapshot inspector, with a tooltip explaining the cap. A
  partial snapshot never masquerades as a complete backup.
- Archives written before truncation was recorded are back-filled from their sidecar on
  first listing, so older history stays honest too.

### Visual diff

Compare snapshot ↔ live or snapshot ↔ snapshot:

- **Schema** — added/removed/modified tables, columns with old → new types, index and
  foreign-key changes.
- **Rows** — added (green), removed (red), modified with cell-level `old → new` values.
- Tables without a primary key are diffed by content hash and say so explicitly instead
  of silently reporting edits as delete + insert.

![Visual diff between two snapshots](docs/screenshots/visual-diff.png)

### Interactive ERD

React Flow canvas laid out with dagre, from the live database or any snapshot.

![Interactive dark-mode ERD](docs/screenshots/erd-dark.png)

- Primary/foreign keys marked, join tables highlighted, isolated tables called out.
- Above ~30 tables cards collapse to a compact header so a large schema stays scannable;
  **Find table…** focuses one card and dims everything unrelated. The minimap draws every
  node and the zoom badge turns amber below 40 %.
- **Export PNG** and **Export SVG** render the *entire* diagram — not just the visible
  viewport — on the current theme's canvas colour (`#09090b` dark, `#fafafa` light) with
  padding so no card or edge label is clipped. PNG rasterises at up to 2× for legibility.
  JSON export remains for tooling.

### Branching

Create a branch from any snapshot and switch between them. Switching replays the branch
head onto the live database and saves the current state first, so the switch is itself
reversible.

### Remote safety guardrails

Remote connections carry a permanent red `REMOTE` badge, and restoring one requires typing
the exact database name. The check lives in the engine (`ErrRemoteWriteBlocked`), not just
the UI — a frontend bug cannot bypass it.

### Desktop ergonomics

System tray, connection health dots polled every 20 s, `Ctrl+S` to snapshot,
`Ctrl+1/2/3` for Timeline / Diff / Schema, `Esc` to close dialogs, toasts for every
background operation.

---

## Quick start

1. Run `Epoch.exe`.
2. Epoch scans for databases. Pick one and press **Track** — Docker databases open a
   prefilled form where you usually only confirm the root password.
3. Press **Save snapshot** (`Ctrl+S`) with a message like *"before migrating orders"*.
4. Change something in your database.
5. Open **Diff** to see exactly what changed.
6. **Restore** any snapshot if the change was a mistake — a safety snapshot is taken
   first, every time.

## Where data lives

| Path | Contents |
|---|---|
| `~/.epoch/epoch.db` | Metadata: connections, branches, snapshots, settings |
| `~/.epoch/snapshots/<conn>/` | Gzip dumps + `.meta.json` sidecars |
| `~/.epoch/secret.key` | AES-256-GCM key bound to the Windows user profile |
| `~/.epoch/logs/` | App log |

Set `EPOCH_DATA_DIR` to redirect everything (tests and the screenshot tools use this).
Deleting that folder resets Epoch; your databases are untouched.

Credentials are encrypted with AES-256-GCM rather than the OS keychain, which keeps the
build CGO-free and portable — a deliberate trade-off noted in `PROGRESS.md`.

---

## Build from source

Requirements: Go 1.25+, Node 20+, and the
[Wails CLI](https://wails.io/docs/gettingstarted/installation) v2.10.x. WebView2 ships with
Windows 10/11.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2

git clone https://github.com/SahrulRamadhanHardiansyah/epoch.git
cd epoch

# Verify
go vet ./...
go test ./...
cd frontend && npx tsc --noEmit && npm run build && cd ..

# Production binary -> build/bin/Epoch.exe
wails build -clean

# Optional Windows installer (requires NSIS' makensis on PATH)
wails build -clean -nsis
```

Development loop: `wails dev` (Vite hot reload).

### Repository layout

```
main.go                  Wails window, embedded assets, tray
app.go                   Bound API surface the React app calls
internal/models          DTOs, mirrored in frontend/src/types.ts
internal/store           SQLite metadata store + append-only migrations
internal/detector        Docker / port / client-binary discovery
internal/db              Per-engine connection and schema/row introspection
internal/engine          Snapshot, restore, branch, diff, ERD, storage
internal/config          Paths + AES-GCM secret handling
frontend/src             React app (Zustand store, typed API facade, UI)
tools/                   Dev-only: seed demo data, dump fixtures, preview, ERD dump, icons
```

### Tests and UI verification

```bash
go test ./...                 # unit + hermetic suites
EPOCH_LIVE=1 go test ./...    # live end-to-end against Docker MySQL/Postgres
cd frontend && npm run build  # typecheck + bundle
```

Live suites expect a MySQL container on `127.0.0.1:3307` (root/root) and create their own
throwaway connection in a temporary `EPOCH_DATA_DIR`.

For UI work without booting Wails: `tools/dumpfixtures` writes the engine's real JSON
payloads and `node tools/preview.mjs` serves the production bundle against them in a plain
browser. That is how the screenshots above were produced and verified.

## Known limits

- PostgreSQL introspection covers the `public` schema only.
- Row capture is capped per table; truncated snapshots are badged as partial.
- Tables without a primary key diff by content hash, so edits appear as add + remove.
- Local servers with neither client binaries nor a container cannot be dumped yet
  (`mysqldump`/`pg_dump` are required outside the Docker path).
- Windows only (Wails tray and WebView2 assumptions).
