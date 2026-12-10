package store

import (
	"database/sql"
	"errors"
	"fmt"

	"epoch/internal/models"
)

// InsertSnapshot records a snapshot and advances its branch head atomically.
func (s *Store) InsertSnapshot(snap models.Snapshot) error {
	if snap.ID == "" {
		return errors.New("snapshot id is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin snapshot insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var branchConn string
	if err := tx.QueryRow(`SELECT connection_id FROM branches WHERE id = ?`, snap.BranchID).Scan(&branchConn); err != nil {
		return fmt.Errorf("load branch for snapshot: %w", err)
	}
	if branchConn != snap.ConnectionID {
		return errors.New("branch does not belong to snapshot connection")
	}
	_, err = tx.Exec(`INSERT INTO snapshots
		(id, connection_id, branch_id, parent_id, message, file_path, meta_path,
		 size_bytes, table_count, row_count, is_auto_backup, created_at,
		 duration_ms, engine, metadata_only, truncated_tables, row_limit)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		snap.ID, snap.ConnectionID, snap.BranchID, snap.ParentID, snap.Message,
		snap.File, snap.Meta, snap.SizeBytes, snap.TableCount,
		snap.RowCount, boolInt(snap.IsAutoBackup), snap.CreatedAt,
		snap.DurationMs, string(snap.Engine), boolInt(snap.MetadataOnly),
		truncatedTablesArg(snap), snap.RowLimit)
	if err != nil {
		return fmt.Errorf("insert snapshot: %w", err)
	}
	if _, err := tx.Exec(`UPDATE branches SET head_snapshot_id = ? WHERE id = ?`, snap.ID, snap.BranchID); err != nil {
		return fmt.Errorf("advance branch head: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit snapshot insert: %w", err)
	}
	return nil
}

// SnapshotPaths carries the on-disk locations for a snapshot.
const snapshotColumns = `s.id, s.connection_id, s.branch_id, s.parent_id, s.message,
	s.size_bytes, s.table_count, s.row_count, s.is_auto_backup, s.created_at,
	COALESCE(b.name, ''), s.file_path, s.meta_path,
	s.duration_ms, s.engine, s.metadata_only, s.truncated_tables, s.row_limit`

// truncatedTablesArg keeps "truncation not recorded" (SQL NULL) distinct from
// "nothing was truncated" (0), so archives written before migration 4 can be
// backfilled from their meta sidecar exactly once.
func truncatedTablesArg(snap models.Snapshot) any {
	if !snap.RowsTruncatedKnown {
		return nil
	}
	return snap.TruncatedTables
}

// UpdateSnapshotTruncation persists the truncation summary derived from a
// snapshot's meta sidecar.
func (s *Store) UpdateSnapshotTruncation(id string, truncatedTables, rowLimit int) error {
	if _, err := s.db.Exec(`UPDATE snapshots
		SET truncated_tables = ?, row_limit = CASE WHEN ? > 0 THEN ? ELSE row_limit END
		WHERE id = ?`, truncatedTables, rowLimit, rowLimit, id); err != nil {
		return fmt.Errorf("record snapshot truncation: %w", err)
	}
	return nil
}

func scanSnapshot(sc scanner) (models.Snapshot, error) {
	var (
		snap     models.Snapshot
		auto     int
		metaOnly int
		engine   string
		// NULL for archives captured before truncation was persisted.
		truncated sql.NullInt64
	)
	if err := sc.Scan(&snap.ID, &snap.ConnectionID, &snap.BranchID, &snap.ParentID,
		&snap.Message, &snap.SizeBytes, &snap.TableCount, &snap.RowCount, &auto,
		&snap.CreatedAt, &snap.BranchName, &snap.File, &snap.Meta,
		&snap.DurationMs, &engine, &metaOnly, &truncated, &snap.RowLimit); err != nil {
		return models.Snapshot{}, err
	}
	snap.IsAutoBackup = auto == 1
	snap.MetadataOnly = metaOnly == 1
	snap.Engine = models.Engine(engine)
	snap.ShortID = shortID(snap.ID)
	if truncated.Valid {
		snap.TruncatedTables = int(truncated.Int64)
		snap.RowsTruncated = snap.TruncatedTables > 0
		snap.RowsTruncatedKnown = true
	}
	return snap, nil
}

func shortID(id string) string {
	if len(id) > 7 {
		return id[:7]
	}
	return id
}

// ListSnapshots returns snapshots for a connection; an empty branchID means all
// branches. Newest first.
func (s *Store) ListSnapshots(connectionID, branchID string) ([]models.Snapshot, error) {
	query := `SELECT ` + snapshotColumns + ` FROM snapshots s
		LEFT JOIN branches b ON b.id = s.branch_id
		WHERE s.connection_id = ?`
	args := []any{connectionID}
	if branchID != "" {
		query += ` AND s.branch_id = ?`
		args = append(args, branchID)
	}
	query += ` ORDER BY s.created_at DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	defer rows.Close()
	out := make([]models.Snapshot, 0, 16)
	for rows.Next() {
		snap, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

// GetSnapshot returns one snapshot.
func (s *Store) GetSnapshot(id string) (models.Snapshot, error) {
	row := s.db.QueryRow(`SELECT `+snapshotColumns+` FROM snapshots s
		LEFT JOIN branches b ON b.id = s.branch_id WHERE s.id = ?`, id)
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Snapshot{}, fmt.Errorf("%w: snapshot %s", ErrNotFound, id)
	}
	if err != nil {
		return models.Snapshot{}, err
	}
	return snap, nil
}

// LatestSnapshot returns the newest snapshot on a branch, or ErrNotFound.
func (s *Store) LatestSnapshot(connectionID, branchID string) (models.Snapshot, error) {
	row := s.db.QueryRow(`SELECT `+snapshotColumns+` FROM snapshots s
		LEFT JOIN branches b ON b.id = s.branch_id
		WHERE s.connection_id = ? AND s.branch_id = ?
		ORDER BY s.created_at DESC LIMIT 1`, connectionID, branchID)
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Snapshot{}, fmt.Errorf("%w: no snapshot on branch", ErrNotFound)
	}
	return snap, err
}

// PreviousSnapshot returns the newest snapshot strictly older than id.
func (s *Store) PreviousSnapshot(connectionID, branchID, id string) (models.Snapshot, error) {
	var created string
	if err := s.db.QueryRow(`SELECT created_at FROM snapshots WHERE id = ?`, id).Scan(&created); err != nil {
		return models.Snapshot{}, err
	}
	row := s.db.QueryRow(`SELECT `+snapshotColumns+` FROM snapshots s
		LEFT JOIN branches b ON b.id = s.branch_id
		WHERE s.connection_id = ? AND s.branch_id = ? AND s.created_at < ?
		ORDER BY s.created_at DESC LIMIT 1`, connectionID, branchID, created)
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Snapshot{}, ErrNotFound
	}
	return snap, err
}

// CountSnapshots returns how many snapshots a connection has.
func (s *Store) CountSnapshots(connectionID string) int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM snapshots WHERE connection_id = ?`, connectionID).Scan(&n)
	return n
}

// SnapshotStorage totals bytes stored for a connection.
func (s *Store) SnapshotStorage(connectionID string) (bytes int64, count int) {
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(size_bytes),0), COUNT(*) FROM snapshots WHERE connection_id = ?`, connectionID).
		Scan(&bytes, &count)
	return bytes, count
}

// DeleteSnapshotRow removes a snapshot row. Branch heads that pointed at it are
// rewound to the snapshot's parent so history stays coherent.
func (s *Store) DeleteSnapshotRow(id string) error {
	var branchID, parentID string
	err := s.db.QueryRow(`SELECT branch_id, parent_id FROM snapshots WHERE id = ?`, id).Scan(&branchID, &parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: snapshot %s", ErrNotFound, id)
	}
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM snapshots WHERE id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE branches SET head_snapshot_id = ? WHERE id = ? AND head_snapshot_id = ?`, parentID, branchID, id); err != nil {
		return err
	}
	return tx.Commit()
}

// AllSnapshotFiles returns the recorded payload and metadata paths of every
// snapshot, used by garbage collection.
func (s *Store) AllSnapshotFiles() ([]SnapshotFileRow, error) {
	rows, err := s.db.Query(`SELECT id, connection_id, file_path, meta_path FROM snapshots`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SnapshotFileRow
	for rows.Next() {
		var r SnapshotFileRow
		if err := rows.Scan(&r.ID, &r.ConnectionID, &r.FilePath, &r.MetaPath); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SnapshotFileRow is a minimal on-disk reference.
type SnapshotFileRow struct {
	ID           string
	ConnectionID string
	FilePath     string
	MetaPath     string
}

// ConnectionSnapshotFiles returns payload paths for one connection (for delete).
func (s *Store) ConnectionSnapshotFiles(connectionID string) ([]SnapshotFileRow, error) {
	rows, err := s.db.Query(`SELECT id, connection_id, file_path, meta_path FROM snapshots WHERE connection_id = ?`, connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SnapshotFileRow
	for rows.Next() {
		var r SnapshotFileRow
		if err := rows.Scan(&r.ID, &r.ConnectionID, &r.FilePath, &r.MetaPath); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
