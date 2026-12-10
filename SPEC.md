# Epoch — Product Specification (SPEC.md)

## 1. Overview
**Epoch** is a lightweight, cross-platform desktop application ("Git for Databases") built with **Wails (Go + React)**. It allows developers and students to take instant snapshots of their databases, switch between database branches, visually inspect schema/data diffs, rollback safely with one click, and view auto-generated ERDs—without touching the terminal.

## 2. Target Audience & Core Principles
- **Zero-Terminal UX:** Double-click `.exe` / app binary to launch. No CLI setup required for daily use.
- **Beginner-Friendly, Pro-Capable:** Clear, human-readable labels alongside standard Git concepts so both students (SMK/college) and senior developers understand it within 10 seconds.
- **Safety First:** Built-in guardrails to prevent accidental overwrites on remote/production databases.

## 3. Supported Databases (MVP Scope)
1. **MySQL / MariaDB** (Priority 1 — XAMPP, Laragon, Docker, Native, Remote)
2. **SQLite** (Priority 1 — Local `.db` / `.sqlite` files via file picker or drag-and-drop)
3. **PostgreSQL** (Priority 2 — Docker, Native, Remote)

## 4. Core Features

### 4.1 Universal Auto-Detect & Connection Manager
- **Docker Auto-Detect:** Automatically runs `docker ps` to detect running `mysql`, `mariadb`, and `postgres` containers, extracting container names, exposed ports, and status. Uses `docker exec` for dump/restore operations so local host binaries are not required.
- **Local Native / XAMPP / Laragon Auto-Detect:**
  - Scans common local ports (`3306`, `3307`, `5432`) for active database services.
  - Auto-discovers `mysqldump`, `mysql`, `pg_dump`, and `psql` binaries from system `PATH` and common Windows installation paths (`C:\xampp\mysql\bin`, `C:\laragon\bin\mysql\*`, etc.).
- **SQLite Quick-Attach:** Drag-and-drop any `.db`/`.sqlite` file directly into the app window to start tracking it.
- **Remote Server Connection:** Manual form supporting Host, Port, Username, Password, Database Name, and SSL toggle.
  - **Safety Guardrail:** Remote connections are permanently tagged with a prominent red `REMOTE` badge. Restoring/rolling back a remote database requires typing the exact database name in a confirmation modal.

### 4.2 Snapshot Management (`git commit`)
- One-click **Save Snapshot** with a short message (e.g., *"Before testing checkout flow"*).
- Captures both **Schema** (tables, columns, indexes, foreign keys) and **Data** (all rows).
- Compresses snapshot payload using `gzip` / `zstd` for minimal disk usage.
- Displays a clean chronological timeline / Git-like graph of snapshots with timestamp, size, and branch indicator.

### 4.3 1-Click Rollback (`git reset / checkout`)
- Selecting any previous snapshot and clicking **Restore** reverts the target database to that exact state.
- **Auto-Backup Before Restore:** Before executing any restore, Epoch automatically creates a hidden safety snapshot (`auto-backup-before-restore`) so the user can undo a rollback if they made a mistake.

### 4.4 Database Branching (`git branch`)
- Users can create isolated branches (e.g., `dev-experiments`, `demo-ready`, `empty-seed`) from any snapshot.
- Switching branches automatically saves the current state (or prompts to save) and restores the target branch's latest snapshot into the active database.

### 4.5 Visual Schema & Data Diff (`git diff`)
- Compare any two snapshots, OR compare the **Live Database** against the **Latest Snapshot**.
- **Schema Diff:** Highlights added/removed/modified tables and columns.
- **Data Diff:** Highlights added rows (Green), deleted rows (Red), and modified cell values (Amber, showing `old -> new`).

### 4.6 Interactive ERD Visualizer
- Automatically parses table structures and foreign key relationships from the live database or any selected snapshot.
- Renders an interactive, zoomable Entity-Relationship Diagram (ERD) canvas using **React Flow**, with an option to export as PNG/SVG.

### 4.7 Desktop Quality-of-Life Features
- **System Tray Support:** Option to minimize to the system tray for quick access.
- **Connection Health Indicator:** Real-time dot indicator (Green = Connected, Gray = Offline, Red = Error).