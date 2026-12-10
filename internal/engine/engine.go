// Package engine implements Epoch's git-like database operations: snapshots,
// restores, branches, diffs and ERD generation.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"epoch/internal/config"
	"epoch/internal/db"
	"epoch/internal/models"
	"epoch/internal/store"
)

// Engine coordinates all database operations. One instance lives for the app's
// lifetime.
type Engine struct {
	store *store.Store
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// New builds an engine backed by the metadata store.
func New(st *store.Store) *Engine {
	return &Engine{store: st, locks: make(map[string]*sync.Mutex)}
}

// Store exposes the metadata store to the app layer.
func (e *Engine) Store() *store.Store { return e.store }

// connectionLock serialises mutating operations per connection.
func (e *Engine) connectionLock(connectionID string) *sync.Mutex {
	e.mu.Lock()
	defer e.mu.Unlock()
	lock, ok := e.locks[connectionID]
	if !ok {
		lock = &sync.Mutex{}
		e.locks[connectionID] = lock
	}
	return lock
}

// password resolves the stored secret for a connection.
func (e *Engine) password(connectionID string) (string, error) {
	return e.store.Password(connectionID, config.Decrypt)
}

// openLive opens the live database for a tracked connection.
func (e *Engine) openLive(ctx context.Context, conn models.Connection) (db.Runner, error) {
	password, err := e.password(conn.ID)
	if err != nil {
		return nil, fmt.Errorf("read stored credentials: %w", err)
	}
	return db.Open(ctx, conn, password)
}

// Health probes a connection without mutating anything.
func (e *Engine) Health(ctx context.Context, conn models.Connection) models.Health {
	start := time.Now()
	out := models.Health{
		ConnectionID: conn.ID,
		State:        models.HealthUnknown,
		CheckedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	password, err := e.password(conn.ID)
	if err != nil {
		out.State = models.HealthError
		out.Message = err.Error()
		return out
	}
	runner, err := db.Open(ctx, conn, password)
	if err != nil {
		out.State = models.HealthOffline
		out.Message = err.Error()
		out.LatencyMs = time.Since(start).Milliseconds()
		return out
	}
	defer runner.Close()
	if _, err := runner.Query(ctx, "SELECT 1"); err != nil {
		out.State = models.HealthError
		out.Message = err.Error()
		out.LatencyMs = time.Since(start).Milliseconds()
		return out
	}
	version, verr := runner.Version(ctx)
	if verr != nil {
		version = ""
	}
	out.State = models.HealthConnected
	out.Version = version
	out.Message = "Connected"
	out.LatencyMs = time.Since(start).Milliseconds()
	return out
}

// snapshotPaths returns the payload and metadata paths for a new snapshot.
func (e *Engine) snapshotPaths(connectionID, snapshotID string) (sqlPath, metaPath string, err error) {
	dir, err := config.ConnectionSnapshotDir(connectionID)
	if err != nil {
		return "", "", err
	}
	ext := ".sql.gz"
	return filepath.Join(dir, snapshotID+ext), filepath.Join(dir, snapshotID+".meta.json"), nil
}

// writeMeta serialises the schema snapshot next to the payload.
func writeMeta(path string, snap *models.SchemaSnapshot) (int64, error) {
	payload, err := json.Marshal(snap)
	if err != nil {
		return 0, fmt.Errorf("encode snapshot metadata: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return 0, fmt.Errorf("write snapshot metadata: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return 0, fmt.Errorf("publish snapshot metadata: %w", err)
	}
	return int64(len(payload)), nil
}

// readMeta loads a snapshot's cached schema.
func readMeta(path string) (*models.SchemaSnapshot, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("snapshot metadata is missing on disk: %w", err)
	}
	var snap models.SchemaSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return nil, fmt.Errorf("snapshot metadata is corrupted: %w", err)
	}
	return &snap, nil
}

// ErrRemoteWriteBlocked is returned when a destructive operation was attempted
// on a remote database without the typed confirmation.
var ErrRemoteWriteBlocked = errors.New("remote database writes require an explicit typed confirmation")

// requireRemoteConfirmation enforces the safety guardrail.
func requireRemoteConfirmation(conn models.Connection, confirm string) error {
	if !conn.SourceType.IsRemote() {
		return nil
	}
	if conn.Engine == models.EngineSQLite {
		return nil
	}
	if confirm != conn.Database {
		return ErrRemoteWriteBlocked
	}
	return nil
}

// sideLabel summarises a snapshot for diff headers.
func sideLabel(snap models.Snapshot, totalRows int64, tables int) models.DiffSide {
	return models.DiffSide{
		ID:         snap.ID,
		Label:      snap.Message,
		Subtitle:   snap.ShortID + " · " + snap.BranchName,
		CreatedAt:  snap.CreatedAt,
		TotalRows:  totalRows,
		TableCount: tables,
	}
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
