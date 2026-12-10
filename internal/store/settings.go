package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"epoch/internal/models"
)

const settingsKey = "ui"

// Settings loads persisted UI/runtime preferences, falling back to defaults.
func (s *Store) Settings() (models.Settings, error) {
	def := models.DefaultSettings()
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("read settings: %w", err)
	}
	got := def
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		return def, nil // corrupt prefs should never block startup
	}
	if got.Theme != "dark" && got.Theme != "light" && got.Theme != "system" {
		got.Theme = def.Theme
	}
	if got.RowSnapshotLimit < 100 {
		got.RowSnapshotLimit = def.RowSnapshotLimit
	}
	return got, nil
}

// SaveSettings persists the preference bag.
func (s *Store) SaveSettings(settings models.Settings) error {
	payload, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	_, err = s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, string(payload))
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

// Stats aggregates storage numbers for the status bar and settings screen.
func (s *Store) Stats(snapshotsDir, dbPath string) (models.StorageStats, error) {
	out := models.StorageStats{RootDir: snapshotsDir, ConnectionCount: s.CountConnections()}
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(size_bytes),0), COUNT(*) FROM snapshots`).
		Scan(&out.SnapshotBytes, &out.SnapshotCount)
	if info, err := os.Stat(dbPath); err == nil {
		out.DatabaseBytes = info.Size()
	}
	// Snapshot files are compressed dumps; size_bytes already tracks them, but a
	// sweeper will remove files that no row references.
	if entries, err := os.ReadDir(snapshotsDir); err == nil {
		known := make(map[string]bool)
		rows, err := s.AllSnapshotFiles()
		if err == nil {
			for _, r := range rows {
				known[filepath.Clean(r.FilePath)] = true
				known[filepath.Clean(r.MetaPath)] = true
			}
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			sub := filepath.Join(snapshotsDir, entry.Name())
			files, err := os.ReadDir(sub)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() {
					continue
				}
				if !known[filepath.Clean(filepath.Join(sub, f.Name()))] {
					out.OrphanedFiles++
				}
			}
		}
	}
	free, total := diskSpace(snapshotsDir)
	out.DiskFreeBytes, out.DiskTotalBytes = free, total
	return out, nil
}
