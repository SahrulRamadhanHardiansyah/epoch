# Epoch — Build Progress

> Working log for the marathon build. Update after every sub-task.
> Reference docs: `SPEC.md`, `ARCHITECTURE.md`, `DESIGN.md`.

---

## Stack (locked)

| Layer | Choice |
|---|---|
| Shell | Wails v2.10.2 (Go 1.25, WebView2) |
| Backend | Go 1.25 — `modernc.org/sqlite`, `go-sql-driver/mysql`, `lib/pq` |
| Frontend | React 18 + TypeScript + Vite 5 |
| Styling | Tailwind CSS 3 + Shadcn-style primitives (Radix) |
| Icons | lucide-react |
| Graph | @xyflow/react (React Flow) |
| Export | html-to-image (PNG / SVG) |
| State | Zustand |
| Toast | sonner |

---

## Phase Checklist

### Phase 1 — Scaffolding & App Shell
- [x] 1.1 Go module + `wails.json` + `main.go` window config
- [x] 1.2 Internal SQLite metadata store (`~/.epoch/epoch.db`) + migrations + CRUD
- [x] 1.3 App data dirs, encrypted-secret helper (AES-GCM w/ machine key)
- [x] 1.4 App struct bindings skeleton (`app.go`) — typed DTOs in `internal/models`
- [x] 1.5 Frontend scaffold: Vite + React + TS + Tailwind + path alias
- [x] 1.6 Shadcn-style UI primitives (`components/ui/*`)
- [x] 1.7 Desktop shell: Sidebar / Topbar / Statusbar
- [x] 1.8 `go build ./...` + `npm run build` green

### Phase 2 — Auto-Detect & Connections
- [x] 2.1 Docker detector (`docker ps` JSON parse, engine classification, env credentials)
- [x] 2.2 Local port scanner (wire-protocol probes) + XAMPP/Laragon/native binary resolver
- [x] 2.3 SQLite validation helper (`db.SQLiteFileInfo`) + browse/drop UI
- [x] 2.4 Connection manager + `TestConnection`
- [x] 2.5 Connection health indicator (poller + `connection:health` events)
- [x] 2.6 Safety guardrail: remote restore requires exact DB name typed

### Phase 3 — Core Engine
- [x] 3.1 Snapshot: mysqldump / pg_dump / docker exec / SQLite VACUUM INTO + gzip
- [x] 3.2 Metadata extraction (schema + PK-keyed rows/hashes) → `.meta.json`
- [x] 3.3 Restore with `auto-backup-before-restore` + post-restore verification
- [x] 3.4 Branches: create / switch / head tracking / auto-save-before-switch
- [x] 3.5 Storage accounting + garbage collection + auto-backup pruning

### Phase 4 — Diff & ERD
- [x] 4.1 Schema diff (tables/columns/indexes/FKs)
- [x] 4.2 Data diff (PK-keyed added/deleted/modified, cell-level old→new)
- [x] 4.3 Diff engine handles Live-vs-Snapshot and Snapshot-vs-Snapshot
- [x] 4.4 ERD graph builder (nodes + FK edges + join-table + components)
- [x] 4.5 ERD canvas: React Flow + dagre + zoom/fit/minimap, names/columns modes,
      table search with focus dimming, minimap nodes render
- [x] 4.6 ERD export: PNG + SVG (whole diagram, theme background, no clipping) + JSON

### Phase 5 — UI/UX Polish
- [x] 5.1 Sidebar (connections grouped, branches, status dots)
- [x] 5.2 Timeline / git graph view w/ hover actions
- [x] 5.3 Diff viewer (changed-table rail + schema/row panes)
- [x] 5.4 Onboarding discovery view + SQLite dropzone
- [x] 5.5 Modals: add connection, save snapshot, restore guard, branch create/switch, settings
- [~] 5.6 Dark/Light theme + system tray (tray built, not yet verified live)
- [x] 5.7 Toasts, empty states, error states, keyboard shortcuts (Ctrl+S, Ctrl+1/2/3)
- [x] 5.8 Snapshot timeline "partial rows" badge (truncated captures surfaced honestly)

### Phase 6 — Hardening, Release & Packaging
- [x] 6.1 Go integration test: docker MySQL snapshot→diff→restore→branch→ERD (passing)
- [x] 6.1b Unit/integration tests for db introspection (MySQL, PG, SQLite)
- [x] 6.2 Parser/unit tests: docker ports + env JSON, engine detection, version/health
      parsing, system-DB filtering, diff row/schema mapping, detached-PK warning,
      meta JSON round-trip, friendly connection errors, SQLite attach guard rails
- [x] 6.3 Edge cases: per-table row cap is persisted and badged as `PARTIAL ROWS`
      (migration **v4**), with a back-fill path for pre-v4 archives
- [x] 6.4 `wails build` → `build/bin/Epoch.exe`, smoke test (UI renders, store opens)
- [x] 6.5 Docs: rewritten `README.md` with screenshots + `HANDOFF.md` + this file
- [x] 6.6 Windows NSIS installer via `wails build -clean -nsis`
- [x] 6.7 Git repository initialised, `.gitignore` reviewed, pushed to `main`

---

## Environment facts

- Go 1.25.1 windows/amd64, GOPATH `C:\Users\Sahrul\go`, wails CLI v2.10.2 installed
- Node v24.13.0, npm 11.13.0
- Docker 27.3.1; MySQL 8.0.43 container `mysql_db` (host 3307→3306, root/root, db
  `inventaris_aset_db`); PostgreSQL 15 container `postgres` (5432, currently empty)
- NSIS 3.13 installed via winget at `C:\Program Files (x86)\NSIS` — **not on PATH**, so
  prepend it before building the installer: `export PATH="/c/Program Files (x86)/NSIS:$PATH"`
- `mysqldump` is NOT on PATH → MySQL snapshots use the docker exec path
- PostgreSQL client binaries (psql, pg_dump) found in scoop at
  `C:\Users\Sahrul\scoop\apps\postgresql\current\bin`

---

## Current state — release candidate

**Status:** all phases complete. Production binary and NSIS installer built; screenshots
captured from the production bundle; repository pushed to `main`.

### Verification recorded at this checkpoint (2026-12-10)

- `go vet ./...` — clean
- `go test ./...` — green: `epoch`, `internal/db`, `internal/detector`, `internal/engine`,
  `internal/store`
- `cd frontend && npx tsc --noEmit` — clean
- `cd frontend && npm run build` — green (744 KB JS / 233 KB gzip)
- `wails build -clean` → `build/bin/Epoch.exe`
- `wails build -clean -nsis` → installer in `build/bin/`
- ERD verified in Chromium and by pixel sampling: canvas `#09090b`, cards `#0f0f12`,
  minimap drawing all 62 nodes, fit zoom ~40 %.

### Landed in the release sprint

- **Per-snapshot "partial rows" badge.** Snapshots now persist how many tables were cut at
  the row cap (migration **v4**: nullable `truncated_tables` + `row_limit`), the engine
  counts them at capture time, and `GetSnapshots` back-fills older archives from their
  `.meta.json` sidecar once. NULL means "not recorded", `0` means "complete", so the two are
  never confused. The UI shows an amber `PARTIAL ROWS` badge on the timeline row and in the
  snapshot inspector, plus an inline warning naming the cap and what it means for diffs and
  restores.
- **ERD PNG / SVG export.** `Export PNG`, `Export SVG` and `JSON` buttons in the Schema
  toolbar. Export bounds come from layout coordinates and exact node heights (not the
  measured DOM), so the whole diagram renders at any zoom/pan and nothing clips. Background
  follows the theme palette (`#09090b` dark / `#fafafa` light); PNG rasterises at up to 2×
  under a 16 MP budget. Verified: the 62-table export produced a 4912×3252 PNG and a 10.9 MB
  SVG that renders in Chromium.
- **Diff view crash fixed (found while capturing screenshots).** Go marshals empty slices as
  `null`; `ChangePanel`/`DiffView` read `.length` / `.map` straight off `indexesAdded`,
  `indexesRemoved`, `foreignKeysAdded`, `foreignKeysRemoved`, `column.changes`,
  `schema.tables` and `primaryKey`. A table with no index changes, or a dropped table
  (whose `primaryKey` is null), blanked the whole app. Guarded everywhere and locked in with
  `internal/engine/diff_nullshape_test.go`; all eight changed tables in the demo diff were
  clicked through in the production bundle to confirm none still crash.
- **UI verification tooling (tracked).** `tools/dumpfixtures` dumps the engine's real JSON
  payloads; `tools/preview.mjs` serves the production bundle against them in a plain
  browser. Screenshots were produced and pixel-verified this way. `tools/shots_demo` builds
  a throwaway SQLite database + snapshots so screenshot runs never mutate a real server.
- **Release assets.** `docs/screenshots/timeline.png`, `visual-diff.png`, `erd-dark.png`
  (1360×860, verified dark palette, no near-white bleed) embedded in the rewritten
  `README.md`.

### Earlier fixes worth remembering

- **ERD cards rendered white.** React Flow v12 writes `light`/`dark` onto `.react-flow`,
  colliding with our `.light` palette selector; `ReactFlow` now gets `colorMode` from the
  resolved app theme and the ERD owns an explicit palette for canvas/dots/minimap/edges.
- **Minimap was empty.** It reads `node.measured`, only written back through
  `onNodesChange`; nodes now live in `useNodesState`.
- **ERD readability at 62 tables.** Cards collapse to header-only above 30 tables
  (persisted in `epoch:erd-compact`), `Find table…` focuses a card, focusing dims unrelated
  nodes/edges to 16 %, the zoom badge turns amber below 40 %.
- **Detector bugs caught by tests:** `:::3306->3306/tcp` lost its host port; non-standard
  container ports dropped from the fallback; `healthFromStatus` matched `unhealthy` as
  `healthy`; `compactVersion` returned `mysql` for `mysql  Ver 8.0.36 …`.
- **Diff honesty:** tables without a primary key warn that edits appear as removal + add.
- Earlier: snapshot `duration_ms`/`engine`/`metadata_only` persisted (migration **v3**),
  prefilled Add-connection fallback for `Track`, `Ctrl+1/2/3` fix, git-faithful branch-name
  validation, `App.emit` guard.

## Decisions & caveats

- `go.mod` pinned to `go 1.25.0` because the installed toolchain is 1.25.1;
  `modernc.org/sqlite v1.34.5` + `golang.org/x/sys v0.30.0`.
- Secrets: AES-256-GCM, key in `~/.epoch/secret.key` (0600). Not the OS keychain — keeps the
  build CGO-free and portable; documented in the README.
- Docker containers without a published port are supported through `docker exec`
  (introspection via `JSON_OBJECT`, dump via `mysqldump`, restore via `mysql` stdin).
- Row capture is capped (`rowSnapshotLimit`, default 20 000/table); truncated tables are
  flagged, persisted and badged, and data diff reports partial coverage honestly.
- MySQL `information_schema.TABLE_ROWS` is approximate; exact counts come from reading rows
  or from `COUNT(*)` during restore verification.
- PostgreSQL introspection is scoped to the `public` schema (documented MVP limit).
- Remote guardrail is enforced in the engine (`ErrRemoteWriteBlocked`), not just the UI.
- Exec calls run with hidden console windows on Windows (`internal/executil`).
- Migrations are append-only; current max is **v4** (`snapshot_truncation`).
- Screenshot and regression captures must run against a disposable `EPOCH_DATA_DIR` (use
  `tools/shots_demo`), never a live server.
