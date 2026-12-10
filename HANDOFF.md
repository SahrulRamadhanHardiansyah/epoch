# Epoch — Handoff

Checkpoint: 2026-12-09. Read `PROGRESS.md` first, then `SPEC.md` / `ARCHITECTURE.md` /
`DESIGN.md`, then this file.

## What Epoch is

Windows desktop app ("git for databases"): detects MySQL/MariaDB/PostgreSQL/SQLite
databases, takes compressed restorable snapshots, tracks them on git-like branches,
diffs schema + row-level changes, restores with a safety backup, and renders an ERD.

Stack: Wails v2.10.2, Go 1.25, React 18 + TypeScript + Vite 5 + Tailwind 3,
Zustand, Radix primitives, React Flow (@xyflow/react) + dagre, sonner.

## State: everything compiles, binary built

```bash
cd C:/Users/Sahrul/Desktop/Epoch
go build ./... && go test ./...
cd frontend && npx tsc --noEmit && npm run build
cd .. && "$HOME/go/bin/wails" build -clean -platform windows/amd64   # -> build/bin/Epoch.exe
EPOCH_LIVE=1 go test . -run TestAppBindingsLive -v                    # hits Docker MySQL
```

Last verified (2026-12-10 08:14): all green; `Epoch.exe` 16.5 MB; live ERD on the seeded
store: 62 tables / 82 relationships / 14 isolated, compact mode at 38 % fit, canvas
`#09090b`, cards `#0f0f12`, minimap drawing 62 node blocks.

## Environment

- Docker 27.3.1; MySQL container `mysql_db` at `127.0.0.1:3307` (root/root, db
  `inventaris_aset_db`); Postgres container `postgres` at 5432.
- `mysqldump` is not on PATH; MySQL dumps go through `docker exec`. `psql`/`pg_dump`
  live in `~/scoop/apps/postgresql/current/bin`.
- Wails needs `frontend/dist` for the `//go:embed all:frontend/dist`. Always build the
  frontend before `go build ./...` after UI changes.
- Tests are hermetic unless `EPOCH_LIVE=1`; the live suites create/delete their own
  connection in a temp `EPOCH_DATA_DIR`.

## How to drive the real UI (learned the hard way)

- `tools/seed` fills an isolated data dir with a demo connection + 2 snapshots +
  branch, so you can exercise the app without touching `~/.epoch`:

  ```bash
  export EPOCH_DATA_DIR="C:/Users/Sahrul/AppData/Local/hermes/cache/scratch/epoch_demo"
  mkdir -p "$EPOCH_DATA_DIR" && go run ./tools/seed
  EPOCH_DATA_DIR="$EPOCH_DATA_DIR" ./build/bin/Epoch.exe &
  ```

- **Fastest ground truth for the React UI: the browser harness, not screenshots.**
  `npm run build`, then serve `frontend/dist` (`python -m http.server 5199`) and open
  `harness.html`, which is `dist/index.html` with a stub script that fakes
  `window.go.main.App` + `window.runtime`. `tools/erddump` writes the real 62-table
  ERD graph to JSON for the stub. With that you can read `getComputedStyle`, count
  minimap rects, and take CDP screenshots of the exact production bundle without
  launching Wails. Generator: `$TMPDIR/harness/make_harness.sh` (re-run after every
  `npm run build`, which wipes `dist`).
- Screenshots of the *window* are useful for layout, but pixel-sample them with Pillow
  before making colour claims, and remember a minimized window can still be captured
  (PrintWindow) yet cannot be clicked (Win32 iconic sentinel) — relaunch the exe to
  trigger the single-instance `WindowUnminimise` handler instead of stealing focus.
- `computer_use` needs a first `capture(mode='som')` to populate elements; then click
  by `element` index (TabItems are `Timeline` / `Diff` / `Schema`). Its coordinates are
  native desktop pixels, not screenshot pixels.
- `SendKeys`/`process(write)` are unreliable against the WebView. Prefer element clicks.
  Scroll-wheel input needs `delivery_mode='foreground'` on the `wailsWindow` class.
- Killing the app before `wails build` avoids file-lock failures:
  `powershell -Command "Stop-Process -Name Epoch -Force"`.
- If Docker Desktop has been restarted, `docker ps` and the live ERD fail with
  "nothing is listening on 127.0.0.1:3307" — that copy is the intended one; snapshots
  (meta-only) still render the ERD from disk.

## React Flow pitfalls (cost a whole session once)

- **`colorMode` owns a class name we also use.** React Flow v12 writes `light`/`dark`
  onto `.react-flow`; our palette defines `.light` with `--panel: #ffffff`. Passing the
  wrong mode turns every table card white while the canvas stays dark. Always pass
  `colorMode={resolvedTheme}`; never hardcode `#09090b` in the component, use the
  `PALETTES` map.
- **The minimap reads `node.measured`.** That field is only written back through
  `onNodesChange`, so nodes must live in `useNodesState` — a static `nodes` prop gives
  an empty minimap and a `fitView` that guesses dimensions.
- Node cards are sized from `tableNodeHeight()` / `compactNodeHeight()`; keep those in
  sync with `TableNode` or dagre spacing drifts.

## Open work (priority order)

1. **Snapshot truncation badge.** Per-table row caps are flagged in the meta file and in
   the diff pane, but the timeline still prints a plain row count. Add a derived
   `rowsTruncated` to the snapshot DTO (read from meta when listing) and show a subtle
   "partial rows" badge in `SnapshotInspector` / the timeline card.
2. **Packaging:** `wails build -nsis` and README screenshots.
3. **ERD extras:** PNG/SVG export (JSON only today), optionally persisted node positions.

## Test map

| Suite | Covers |
|---|---|
| `internal/detector/docker_test.go` | `pickPorts` (ipv4/ipv6/no-port/multi-port), `engineFromImage`, env JSON + `KEY=VALUE` edge cases, system-DB filtering, `compactVersion`, `healthFromStatus` |
| `internal/engine/diff_test.go` | row add/remove/modify with cell deltas, table lifecycle, detached-PK hash identity + warning, `SchemaSnapshot` meta JSON round-trip |
| `internal/engine/dump_test.go` | docker `exec` dump argv, password never in argv, missing container name, unsupported engine, missing-binary guidance |
| `internal/db/mysql_test.go` | friendly auth/refused/timeout/TLS/unknown-database copy |
| `internal/db/sqlite_test.go` | missing file, folder, non-SQLite file, truncated header, real DB attach |
| `internal/store/branches_test.go` | branch-name validation |
| `app_live_test.go`, `internal/engine/e2e_live_test.go` | `EPOCH_LIVE=1` end-to-end against Docker MySQL |

## Known limits (already documented in README)

- PostgreSQL introspection is `public` schema only.
- Row capture capped at `rowSnapshotLimit` (default 20 000), truncated tables flagged.
- Tables without a primary key diff by content hash (edits become add + remove).
- Windows only.

## Gotchas

- Migrations are append-only in `internal/store/migrations.go`; current max is **v3**
  (`metadata_only`). Never edit an existing migration — add a new one.
- `snapshotColumns` and `scanSnapshot` must stay in sync with `InsertSnapshot`.
- Bound methods that emit Wails events must go through `App.emit`; raw
  `wailsruntime.EventsEmit` kills the process when no runtime context exists.
- Remote restores require typing the database name — enforced in the engine, keep it.
- Never commit editor-generated `unique_id`/`project.godot` churn (this repo is not
  Godot; ignore that line if you have it from another project).

---

## Paste-ready prompt for the next session

> Work in `C:\Users\Sahrul\Desktop\Epoch` (Wails v2 + Go 1.25 + React/TS).
> Read `PROGRESS.md` and `HANDOFF.md` first. Everything builds; `build/bin/Epoch.exe`
> is current (2026-12-10) and the ERD canvas/minimap are verified dark.
>
> Task 1: expose per-snapshot truncation. The meta file flags `rowsTruncated` per table
> and the diff pane already says "truncated at 500 changes", but the timeline shows a
> plain row count. Derive a `rowsTruncated` field when listing snapshots (no migration
> edit — append a new migration if you need a column) and show a subtle badge in
> `SnapshotInspector` + the timeline card.
>
> Task 2: `wails build -nsis` and capture README screenshots from the seeded store
> (Timeline, Diff with a real change, Schema in compact + focused mode).
>
> Task 3 (optional): ERD PNG/SVG export, persisted node positions.
>
> Verification loop: `go build ./... && go test ./...`, `cd frontend && npx tsc --noEmit
> && npm run build`, then `wails build -clean`. For UI ground truth prefer the browser
> harness (`$TMPDIR/harness/make_harness.sh` after each frontend build) — it renders the
> production bundle with stubbed bindings and lets you read computed styles; window
> screenshots still need Pillow pixel sampling.
>
> Constraints: never touch `~/.epoch` (use a temp `EPOCH_DATA_DIR`), never edit an
> applied migration, keep `INSERT`/`scanSnapshot` column lists in sync, route all Wails
> event emission through `App.emit`, and pass `colorMode` to React Flow instead of
> hardcoding canvas colours.
