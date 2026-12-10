# Epoch — Technical Architecture (ARCHITECTURE.md)

## 1. Tech Stack
- **Desktop Framework:** Wails v2 (Go backend + WebView2/WebKit frontend)
- **Backend:** Go 1.22+
  - Internal Metadata DB: `modernc.org/sqlite` (pure Go, no CGO required for easy cross-compilation)
  - DB Drivers: `github.com/go-sql-driver/mysql`, `github.com/lib/pq`
- **Frontend:** React 18 + TypeScript + Vite
  - Styling: Tailwind CSS + Shadcn UI (Radix UI primitives)
  - Icons: `lucide-react`
  - Canvas / Graphs: `@xyflow/react` (React Flow) for ERD & Branch Graph
  - State Management: Zustand

## 2. Project Directory Structure
```text
epoch/
├── main.go                     # Wails entry point, window & tray config
├── app.go                      # Wails bound methods (API exposed to React)
├── internal/
│   ├── config/                 # App data dir (~/.epoch/) & binary path resolver
│   ├── detector/               # Auto-detect engines
│   │   ├── docker.go           # `docker ps` parser & `docker exec` wrapper
│   │   ├── local.go            # Port scanner & XAMPP/Laragon binary finder
│   │   └── detector.go         # Unified discovery aggregator
│   ├── db/                     # Live database introspection
│   │   ├── inspector.go        # Fetch tables, columns, FKs, row hashes
│   │   ├── mysql.go
│   │   ├── postgres.go
│   │   └── sqlite.go
│   ├── engine/                 # Core Git-like database engine
│   │   ├── snapshot.go         # Dump, compress, and restore logic
│   │   ├── branch.go           # Branch creation & switching
│   │   └── diff.go             # Schema & row-level diff calculator
│   └── store/                  # Internal SQLite metadata store
│       ├── store.go
│       └── migrations.go
├── frontend/
│   ├── src/
│   │   ├── components/
│   │   │   ├── ui/             # Shadcn UI base components
│   │   │   ├── layout/         # Sidebar, Topbar, Statusbar
│   │   │   ├── timeline/       # Snapshot list & Git-like graph
│   │   │   ├── diff/           # Visual Schema & Data Diff viewer
│   │   │   ├── erd/            # React Flow interactive ERD canvas
│   │   │   └── modals/         # Add Connection, Remote Safety Confirm
│   │   ├── store/              # Zustand state stores
│   │   ├── App.tsx
│   │   └── main.tsx
│   ├── package.json
│   └── tailwind.config.js
└── wails.json
```

## 3. Local Storage Layout (`~/.epoch/`)
```text
~/.epoch/
├── epoch.db                    # Internal SQLite DB for connections, branches, commits
└── snapshots/
    └── <connection_id>/
        ├── <snapshot_hash>.sql.gz      # Compressed SQL dump (or .db.gz for SQLite)
        └── <snapshot_hash>.meta.json   # Cached schema + row checksums for fast Diff/ERD
```

## 4. Internal SQLite Schema (`epoch.db`)
- **`connections`**: `id`, `name`, `engine` (`mysql`|`postgres`|`sqlite`), `source_type` (`docker`|`local`|`remote`), `host`, `port`, `username`, `password_enc`, `db_name`, `docker_container`, `file_path`, `use_ssl`, `active_branch_id`, `created_at`
- **`branches`**: `id`, `connection_id`, `name`, `head_snapshot_id`, `created_at`
- **`snapshots`**: `id` (short hash), `connection_id`, `branch_id`, `parent_id`, `message`, `file_path`, `meta_path`, `size_bytes`, `table_count`, `row_count`, `is_auto_backup`, `created_at`

## 5. Snapshot, Restore & Diff Mechanics
1. **Snapshot Creation:**
   - **SQLite:** Atomic file copy + `gzip` compression.
   - **MySQL (Local/Remote):** Execute `mysqldump --single-transaction --routines --triggers` and stream stdout into `gzip` writer.
   - **MySQL (Docker):** Execute `docker exec <container> mysqldump ...` and stream stdout into `gzip` writer.
   - **Metadata Extraction:** Simultaneously query `INFORMATION_SCHEMA` (or `sqlite_master`) to save table schemas, foreign keys, and primary-key-indexed row JSON/hashes into `.meta.json`.
2. **Restore Execution:**
   - Automatically trigger a hidden snapshot (`is_auto_backup = true`) first.
   - Decompress target `.sql.gz` and pipe directly into `mysql` / `psql` / `docker exec -i <container> mysql` (or overwrite `.db` file for SQLite).
3. **Diff Engine:**
   - Load `.meta.json` from Snapshot A and Snapshot B (or generate live metadata in-memory for Live vs Snapshot).
   - Compare tables/columns for **Schema Diff**.
   - Compare rows by Primary Key (fallback to row hash if no PK) to output `ADDED`, `DELETED`, and `MODIFIED` records with exact column deltas.

## 6. Wails Go-to-React Bindings (`app.go`)
Expose clean, typed methods on the `App` struct so Wails auto-generates TypeScript bindings:
- `DetectLocalDatabases() ([]DetectedDB, error)`
- `TestConnection(cfg ConnectionConfig) (bool, string)`
- `SaveConnection(cfg ConnectionConfig) (Connection, error)`
- `GetConnections() ([]Connection, error)`
- `CreateSnapshot(connID string, message string) (Snapshot, error)`
- `RestoreSnapshot(connID string, snapshotID string) error`
- `GetSnapshots(connID string, branchID string) ([]Snapshot, error)`
- `CreateBranch(connID string, name string, fromSnapshotID string) (Branch, error)`
- `SwitchBranch(connID string, branchID string) error`
- `CompareSnapshots(connID string, baseID string, targetID string) (DiffResult, error)` *(use `"LIVE"` as `targetID` for live DB)*
- `GetERDData(connID string, snapshotID string) (ERDGraph, error)`