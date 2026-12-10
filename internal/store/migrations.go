package store

import (
	"database/sql"
	"fmt"
)

// migration is one ordered, idempotent schema step.
type migration struct {
	version int
	name    string
	stmts   []string
}

// migrations are applied in order inside a transaction; PRAGMA user_version
// records the highest applied version.
var migrations = []migration{
	{
		version: 1,
		name:    "core",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS connections (
				id                TEXT PRIMARY KEY,
				name              TEXT NOT NULL,
				engine            TEXT NOT NULL,
				source_type       TEXT NOT NULL,
				host              TEXT NOT NULL DEFAULT '',
				port              INTEGER NOT NULL DEFAULT 0,
				username          TEXT NOT NULL DEFAULT '',
				password_enc      TEXT NOT NULL DEFAULT '',
				db_name           TEXT NOT NULL DEFAULT '',
				docker_container  TEXT NOT NULL DEFAULT '',
				file_path         TEXT NOT NULL DEFAULT '',
				use_ssl           INTEGER NOT NULL DEFAULT 0,
				active_branch_id  TEXT NOT NULL DEFAULT '',
				created_at        TEXT NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS branches (
				id                TEXT PRIMARY KEY,
				connection_id     TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
				name              TEXT NOT NULL,
				head_snapshot_id  TEXT NOT NULL DEFAULT '',
				created_at        TEXT NOT NULL,
				UNIQUE(connection_id, name)
			)`,
			`CREATE TABLE IF NOT EXISTS snapshots (
				id             TEXT PRIMARY KEY,
				connection_id  TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
				branch_id      TEXT NOT NULL,
				parent_id      TEXT NOT NULL DEFAULT '',
				message        TEXT NOT NULL DEFAULT '',
				file_path      TEXT NOT NULL DEFAULT '',
				meta_path      TEXT NOT NULL DEFAULT '',
				size_bytes     INTEGER NOT NULL DEFAULT 0,
				table_count    INTEGER NOT NULL DEFAULT 0,
				row_count      INTEGER NOT NULL DEFAULT 0,
				is_auto_backup INTEGER NOT NULL DEFAULT 0,
				created_at     TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_snapshots_conn ON snapshots(connection_id, created_at DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_snapshots_branch ON snapshots(branch_id, created_at DESC)`,
			`CREATE TABLE IF NOT EXISTS settings (
				key   TEXT PRIMARY KEY,
				value TEXT NOT NULL
			)`,
		},
	},
	{
		version: 2,
		name:    "snapshot_stats",
		stmts: []string{
			`ALTER TABLE snapshots ADD COLUMN meta_bytes INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE snapshots ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE snapshots ADD COLUMN engine TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 3,
		name:    "snapshot_metadata_only",
		stmts: []string{
			`ALTER TABLE snapshots ADD COLUMN metadata_only INTEGER NOT NULL DEFAULT 0`,
		},
	},
	{
		version: 4,
		name:    "snapshot_truncation",
		stmts: []string{
			// NULL means "captured before Epoch recorded truncation"; a
			// non-NULL 0 means "every table was read in full".
			`ALTER TABLE snapshots ADD COLUMN truncated_tables INTEGER`,
			`ALTER TABLE snapshots ADD COLUMN row_limit INTEGER NOT NULL DEFAULT 0`,
		},
	},
}

func applyMigrations(db *sql.DB) error {
	var current int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		for _, stmt := range m.stmts {
			if _, err := tx.Exec(stmt); err != nil {
				_ = tx.Rollback()
				// A duplicated column from a partially applied migration must not
				// brick the app: detect and continue only for that case.
				if isDuplicateColumn(err) {
					continue
				}
				return fmt.Errorf("migration %d (%s): %w", m.version, m.name, err)
			}
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, m.version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("bump schema version %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
		current = m.version
	}
	return nil
}

func isDuplicateColumn(err error) bool {
	return err != nil && contains(err.Error(), "duplicate column name")
}

func contains(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
