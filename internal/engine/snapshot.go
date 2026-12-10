package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"epoch/internal/db"
	"epoch/internal/models"
	"epoch/internal/store"
)

// SnapshotOptions controls snapshot creation.
type SnapshotOptions struct {
	Message      string
	BranchID     string
	AutoBackup   bool
	MetadataOnly bool
	RowLimit     int
}

// CreateSnapshot captures the current state of a connection on its active
// branch.
func (e *Engine) CreateSnapshot(ctx context.Context, connectionID, message string) (models.Snapshot, error) {
	conn, err := e.store.GetConnection(connectionID)
	if err != nil {
		return models.Snapshot{}, err
	}
	return e.CreateSnapshotFor(ctx, conn, SnapshotOptions{Message: message})
}

// CreateSnapshotFor captures a snapshot for an already-loaded connection.
func (e *Engine) CreateSnapshotFor(ctx context.Context, conn models.Connection, opts SnapshotOptions) (models.Snapshot, error) {
	lock := e.connectionLock(conn.ID)
	lock.Lock()
	defer lock.Unlock()
	return e.createSnapshotLocked(ctx, conn, opts)
}

func (e *Engine) createSnapshotLocked(ctx context.Context, conn models.Connection, opts SnapshotOptions) (models.Snapshot, error) {
	start := time.Now()
	branch, err := e.branchFor(conn, opts.BranchID)
	if err != nil {
		return models.Snapshot{}, err
	}
	settings, err := e.store.Settings()
	if err != nil {
		settings = models.DefaultSettings()
	}
	rowLimit := opts.RowLimit
	if rowLimit <= 0 {
		rowLimit = settings.RowSnapshotLimit
	}
	password, err := e.password(conn.ID)
	if err != nil {
		return models.Snapshot{}, err
	}

	// Metadata is captured before the dump so a permission error surfaces
	// before we spend minutes writing a large file.
	runner, err := db.Open(ctx, conn, password)
	if err != nil {
		return models.Snapshot{}, err
	}
	schema, err := db.Inspect(ctx, runner, conn.Database, db.InspectOptions{
		RowLimit:    rowLimit,
		IncludeRows: !opts.MetadataOnly,
	})
	closeErr := runner.Close()
	if err != nil {
		return models.Snapshot{}, fmt.Errorf("read database structure: %w", err)
	}
	if closeErr != nil {
		return models.Snapshot{}, closeErr
	}

	snapshotID := store.NewShortID()
	sqlPath, metaPath, err := e.snapshotPaths(conn.ID, snapshotID)
	if err != nil {
		return models.Snapshot{}, err
	}
	size, err := e.dumpToFile(ctx, conn, password, sqlPath, 30*time.Minute)
	if err != nil {
		return models.Snapshot{}, err
	}
	if opts.MetadataOnly {
		// Metadata-only snapshots intentionally keep the payload so Restore
		// still works; the flag only skips row capture.
	}
	if _, err := writeMeta(metaPath, schema); err != nil {
		_ = os.Remove(sqlPath)
		return models.Snapshot{}, err
	}

	message := strings.TrimSpace(opts.Message)
	if message == "" {
		if opts.AutoBackup {
			message = "auto-backup-before-restore"
		} else {
			message = "Snapshot " + time.Now().Format("02 Jan 15:04")
		}
	}
	truncatedTables := 0
	for _, table := range schema.Tables {
		if table.RowsTruncated {
			truncatedTables++
		}
	}
	parent := branch.HeadSnapshotID
	snap := models.Snapshot{
		ID:           snapshotID,
		ShortID:      snapshotID[:7],
		ConnectionID: conn.ID,
		BranchID:     branch.ID,
		BranchName:   branch.Name,
		ParentID:     parent,
		Message:      message,
		SizeBytes:    size,
		TableCount:   len(schema.Tables),
		RowCount:     schema.TotalRows,
		// Metadata-only captures skip rows by design, so nothing is "partial";
		// every other capture records exactly which tables hit the cap.
		TruncatedTables:    truncatedTables,
		RowsTruncated:      truncatedTables > 0,
		RowsTruncatedKnown: true,
		RowLimit:           rowLimit,
		IsAutoBackup:       opts.AutoBackup,
		MetadataOnly:       opts.MetadataOnly,
		CreatedAt:          nowRFC3339(),
		File:               sqlPath,
		Meta:               metaPath,
		DurationMs:         time.Since(start).Milliseconds(),
		Engine:             conn.Engine,
	}
	if err := e.store.InsertSnapshot(snap); err != nil {
		_ = os.Remove(sqlPath)
		_ = os.Remove(metaPath)
		return models.Snapshot{}, err
	}
	return snap, nil
}

// branchFor resolves the branch to use, creating the default one on demand.
func (e *Engine) branchFor(conn models.Connection, branchID string) (models.Branch, error) {
	if branchID == "" {
		branchID = conn.ActiveBranchID
	}
	if branchID == "" {
		return e.store.EnsureDefaultBranch(conn.ID)
	}
	branch, err := e.store.GetBranch(branchID)
	if err != nil {
		return models.Branch{}, err
	}
	if branch.ConnectionID != conn.ID {
		return models.Branch{}, errors.New("branch belongs to another connection")
	}
	return branch, nil
}

// GetSnapshots lists snapshots, optionally filtered by branch.
func (e *Engine) GetSnapshots(connectionID, branchID string) ([]models.Snapshot, error) {
	if connectionID == "" {
		return nil, errors.New("connection id is required")
	}
	snaps, err := e.store.ListSnapshots(connectionID, branchID)
	if err != nil {
		return nil, err
	}
	for i := range snaps {
		if snaps[i].Engine == "" {
			if conn, err := e.store.GetConnection(connectionID); err == nil {
				snaps[i].Engine = conn.Engine
			}
		}
		e.resolveTruncation(&snaps[i])
	}
	return snaps, nil
}

// resolveTruncation fills the partial-row summary for archives captured before
// truncation was persisted. The meta sidecar is read at most once per snapshot:
// the derived value is written back, so later listings stay cheap.
func (e *Engine) resolveTruncation(snap *models.Snapshot) {
	if snap.RowsTruncatedKnown {
		return
	}
	// Metadata-only captures skip rows on purpose; nothing was cut short.
	if snap.MetadataOnly || snap.Meta == "" {
		snap.RowsTruncatedKnown = true
		return
	}
	tables, limit, ok := metaTruncation(snap.Meta)
	if !ok {
		// An unreadable sidecar must not be guessed at: leave the flag
		// unknown so the UI never claims full coverage it cannot verify.
		return
	}
	snap.TruncatedTables = tables
	snap.RowsTruncated = tables > 0
	snap.RowsTruncatedKnown = true
	if snap.RowLimit <= 0 {
		snap.RowLimit = limit
	}
	if err := e.store.UpdateSnapshotTruncation(snap.ID, tables, snap.RowLimit); err != nil {
		// Listing still works; the next call simply re-reads the sidecar.
		return
	}
}

// metaTruncationSummary decodes only the fields needed to count partial tables.
type metaTruncationSummary struct {
	RowLimit int `json:"rowLimit"`
	Tables   []struct {
		RowsTruncated bool `json:"rowsTruncated"`
	} `json:"tables"`
}

// metaTruncation reports how many tables were cut at the row limit and which
// limit applied. ok is false when the sidecar is missing or unreadable.
func metaTruncation(path string) (tables int, rowLimit int, ok bool) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()
	var summary metaTruncationSummary
	if err := json.NewDecoder(bufio.NewReaderSize(file, 32*1024)).Decode(&summary); err != nil {
		return 0, 0, false
	}
	for _, table := range summary.Tables {
		if table.RowsTruncated {
			tables++
		}
	}
	return tables, summary.RowLimit, true
}

// LoadSnapshotMeta returns the cached schema for a snapshot.
func (e *Engine) LoadSnapshotMeta(snapshotID string) (*models.SchemaSnapshot, error) {
	snap, err := e.store.GetSnapshot(snapshotID)
	if err != nil {
		return nil, err
	}
	return readMeta(snap.Meta)
}
