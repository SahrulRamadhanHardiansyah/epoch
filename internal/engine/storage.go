package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"epoch/internal/config"
	"epoch/internal/models"
)

// Stats reports storage usage for the status bar and settings screen.
func (e *Engine) Stats() (models.StorageStats, error) {
	snapDir, err := config.SnapshotsDir()
	if err != nil {
		return models.StorageStats{}, err
	}
	dbPath, err := config.DBPath()
	if err != nil {
		return models.StorageStats{}, err
	}
	return e.store.Stats(snapDir, dbPath)
}

// GarbageCollect removes unreferenced snapshot files and interrupted writes.
func (e *Engine) GarbageCollect() (int, int64, error) {
	snapDir, err := config.SnapshotsDir()
	if err != nil {
		return 0, 0, err
	}
	known := map[string]bool{}
	rows, err := e.store.AllSnapshotFiles()
	if err != nil {
		return 0, 0, err
	}
	for _, row := range rows {
		if row.FilePath != "" {
			known[filepath.Clean(row.FilePath)] = true
		}
		if row.MetaPath != "" {
			known[filepath.Clean(row.MetaPath)] = true
		}
	}
	entries, err := os.ReadDir(snapDir)
	if err != nil {
		return 0, 0, err
	}
	removed := 0
	var freed int64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(snapDir, entry.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() {
				continue
			}
			path := filepath.Join(dir, file.Name())
			if known[filepath.Clean(path)] {
				continue
			}
			// Only delete files Epoch could have created.
			name := file.Name()
			if !strings.HasSuffix(name, ".sql.gz") && !strings.HasSuffix(name, ".meta.json") &&
				!strings.HasSuffix(name, ".part") && !strings.HasSuffix(name, ".tmp") &&
				!strings.HasPrefix(name, "epoch-sqlite-") {
				continue
			}
			if info, err := file.Info(); err == nil {
				freed += info.Size()
			}
			if err := os.Remove(path); err == nil {
				removed++
			}
		}
	}
	return removed, freed, nil
}

// DeleteSnapshot removes a snapshot and its files from disk.
func (e *Engine) DeleteSnapshot(snapshotID string) error {
	snap, err := e.store.GetSnapshot(snapshotID)
	if err != nil {
		return err
	}
	var branch models.Branch
	if b, berr := e.store.GetBranch(snap.BranchID); berr == nil {
		branch = b
	}
	if branch.IsActive && branch.HeadSnapshotID == snap.ID {
		return errors.New("this snapshot is the active branch head — create a newer snapshot before deleting it")
	}
	if err := e.store.DeleteSnapshotRow(snapshotID); err != nil {
		return err
	}
	_ = os.Remove(snap.File)
	_ = os.Remove(snap.Meta)
	return nil
}

// DeleteConnection removes a tracked connection and all of its snapshots.
func (e *Engine) DeleteConnection(ctx context.Context, connectionID string) error {
	if _, err := e.store.GetConnection(connectionID); err != nil {
		return err
	}
	lock := e.connectionLock(connectionID)
	lock.Lock()
	defer lock.Unlock()
	if err := e.store.DeleteConnection(connectionID); err != nil {
		return err
	}
	dir, err := config.ConnectionSnapshotDir(connectionID)
	if err == nil {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("connection removed, but its snapshots could not be deleted: %w", err)
		}
	}
	return nil
}

// PruneAutoBackups keeps the newest N automatic safety snapshots per connection
// and deletes older ones plus their files.
func (e *Engine) PruneAutoBackups(ctx context.Context, connectionID string, keep int) (int, int64, error) {
	if keep < 0 {
		keep = 0
	}
	snaps, err := e.store.ListSnapshots(connectionID, "")
	if err != nil {
		return 0, 0, err
	}
	var autos []models.Snapshot
	for _, snap := range snaps {
		if snap.IsAutoBackup {
			autos = append(autos, snap)
		}
	}
	// ListSnapshots is newest-first.
	sort.SliceStable(autos, func(i, j int) bool { return autos[i].CreatedAt > autos[j].CreatedAt })
	deleted := 0
	var freed int64
	for i, snap := range autos {
		if i < keep {
			continue
		}
		var branch models.Branch
		if b, berr := e.store.GetBranch(snap.BranchID); berr == nil {
			branch = b
		}
		if branch.IsActive && branch.HeadSnapshotID == snap.ID {
			continue
		}
		if err := e.DeleteSnapshot(snap.ID); err != nil {
			continue
		}
		deleted++
		freed += snap.SizeBytes
	}
	return deleted, freed, nil
}
