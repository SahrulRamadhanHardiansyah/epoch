package store

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"epoch/internal/models"
)

var branchNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,63}$`)

// ValidateBranchName enforces git-like branch naming rules.
func ValidateBranchName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("branch name is required")
	}
	if !branchNamePattern.MatchString(name) {
		return errors.New("use letters, numbers, dots, dashes, underscores or slashes (max 64 chars)")
	}
	if strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") ||
		strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock") {
		return fmt.Errorf("branch name %q is not allowed", name)
	}
	if strings.EqualFold(name, "HEAD") {
		return errors.New(`"HEAD" is reserved`)
	}
	return nil
}

// EnsureDefaultBranch creates the "main" branch when a connection has none and
// marks it active.
func (s *Store) EnsureDefaultBranch(connectionID string) (models.Branch, error) {
	conn, err := s.GetConnection(connectionID)
	if err != nil {
		return models.Branch{}, err
	}
	if conn.ActiveBranchID != "" {
		if b, err := s.GetBranch(conn.ActiveBranchID); err == nil {
			return b, nil
		}
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM branches WHERE connection_id = ?`, connectionID).Scan(&count); err != nil {
		return models.Branch{}, fmt.Errorf("count branches: %w", err)
	}
	if count == 0 {
		b := models.Branch{
			ID:           NewID(),
			ConnectionID: connectionID,
			Name:         "main",
			CreatedAt:    Now(),
		}
		if _, err := s.db.Exec(`INSERT INTO branches (id, connection_id, name, head_snapshot_id, created_at)
			VALUES (?,?,?,?,?)`, b.ID, b.ConnectionID, b.Name, "", b.CreatedAt); err != nil {
			return models.Branch{}, fmt.Errorf("create default branch: %w", err)
		}
		if _, err := s.db.Exec(`UPDATE connections SET active_branch_id = ? WHERE id = ?`, b.ID, connectionID); err != nil {
			return models.Branch{}, fmt.Errorf("activate default branch: %w", err)
		}
		conn.ActiveBranchID = b.ID
	}
	var id string
	if err := s.db.QueryRow(`SELECT id FROM branches WHERE connection_id = ? ORDER BY created_at ASC LIMIT 1`, connectionID).Scan(&id); err != nil {
		return models.Branch{}, fmt.Errorf("load branch: %w", err)
	}
	if conn.ActiveBranchID != id {
		if _, err := s.db.Exec(`UPDATE connections SET active_branch_id = ? WHERE id = ?`, id, connectionID); err != nil {
			return models.Branch{}, fmt.Errorf("set active branch: %w", err)
		}
	}
	return s.GetBranch(id)
}

const branchColumns = `b.id, b.connection_id, b.name, b.head_snapshot_id, b.created_at,
	(SELECT COUNT(*) FROM snapshots s WHERE s.branch_id = b.id),
	CASE WHEN c.active_branch_id = b.id THEN 1 ELSE 0 END`

// ListBranches returns all branches for a connection.
func (s *Store) ListBranches(connectionID string) ([]models.Branch, error) {
	rows, err := s.db.Query(`SELECT `+branchColumns+`
		FROM branches b JOIN connections c ON c.id = b.connection_id
		WHERE b.connection_id = ? ORDER BY b.created_at ASC`, connectionID)
	if err != nil {
		return nil, fmt.Errorf("list branches: %w", err)
	}
	defer rows.Close()
	out := make([]models.Branch, 0, 4)
	for rows.Next() {
		b, err := scanBranch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBranch returns one branch.
func (s *Store) GetBranch(id string) (models.Branch, error) {
	row := s.db.QueryRow(`SELECT `+branchColumns+`
		FROM branches b JOIN connections c ON c.id = b.connection_id
		WHERE b.id = ?`, id)
	b, err := scanBranch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Branch{}, fmt.Errorf("%w: branch %s", ErrNotFound, id)
	}
	return b, err
}

func scanBranch(sc scanner) (models.Branch, error) {
	var (
		b      models.Branch
		active int
	)
	if err := sc.Scan(&b.ID, &b.ConnectionID, &b.Name, &b.HeadSnapshotID, &b.CreatedAt,
		&b.SnapshotCount, &active); err != nil {
		return models.Branch{}, err
	}
	b.IsActive = active == 1
	return b, nil
}

// CreateBranch creates a branch pointing at headSnapshotID (may be empty).
func (s *Store) CreateBranch(connectionID, name, headSnapshotID string) (models.Branch, error) {
	name = strings.TrimSpace(name)
	if err := ValidateBranchName(name); err != nil {
		return models.Branch{}, err
	}
	if _, err := s.GetConnection(connectionID); err != nil {
		return models.Branch{}, err
	}
	if headSnapshotID != "" {
		snap, err := s.GetSnapshot(headSnapshotID)
		if err != nil {
			return models.Branch{}, fmt.Errorf("source snapshot: %w", err)
		}
		if snap.ConnectionID != connectionID {
			return models.Branch{}, errors.New("source snapshot belongs to another connection")
		}
	}
	b := models.Branch{
		ID:             NewID(),
		ConnectionID:   connectionID,
		Name:           name,
		HeadSnapshotID: headSnapshotID,
		CreatedAt:      Now(),
	}
	_, err := s.db.Exec(`INSERT INTO branches (id, connection_id, name, head_snapshot_id, created_at)
		VALUES (?,?,?,?,?)`, b.ID, b.ConnectionID, b.Name, b.HeadSnapshotID, b.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return models.Branch{}, fmt.Errorf("a branch named %q already exists", name)
		}
		return models.Branch{}, fmt.Errorf("create branch: %w", err)
	}
	return s.GetBranch(b.ID)
}

// SetActiveBranch points the connection at a branch.
func (s *Store) SetActiveBranch(connectionID, branchID string) error {
	b, err := s.GetBranch(branchID)
	if err != nil {
		return err
	}
	if b.ConnectionID != connectionID {
		return errors.New("branch does not belong to this connection")
	}
	if _, err := s.db.Exec(`UPDATE connections SET active_branch_id = ? WHERE id = ?`, branchID, connectionID); err != nil {
		return fmt.Errorf("switch branch: %w", err)
	}
	return nil
}

// RenameBranch renames a branch (main cannot be renamed while others exist? it can).
func (s *Store) RenameBranch(branchID, name string) error {
	if err := ValidateBranchName(name); err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE branches SET name = ? WHERE id = ?`, strings.TrimSpace(name), branchID)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("a branch named %q already exists", name)
		}
		return fmt.Errorf("rename branch: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: branch %s", ErrNotFound, branchID)
	}
	return nil
}

// DeleteBranch removes a branch, refusing the last remaining branch.
func (s *Store) DeleteBranch(branchID string) error {
	b, err := s.GetBranch(branchID)
	if err != nil {
		return err
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM branches WHERE connection_id = ?`, b.ConnectionID).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return errors.New("a connection must keep at least one branch")
	}
	conn, err := s.GetConnection(b.ConnectionID)
	if err != nil {
		return err
	}
	if conn.ActiveBranchID == branchID {
		return errors.New("switch to another branch before deleting this one")
	}
	if _, err := s.db.Exec(`DELETE FROM branches WHERE id = ?`, branchID); err != nil {
		return fmt.Errorf("delete branch: %w", err)
	}
	return nil
}
