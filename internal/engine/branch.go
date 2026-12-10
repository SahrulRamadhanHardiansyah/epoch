package engine

import (
	"context"
	"errors"
	"fmt"

	"epoch/internal/models"
)

// CreateBranch creates a branch pointing at a snapshot (defaults to the active
// branch head).
func (e *Engine) CreateBranch(ctx context.Context, connectionID, name, fromSnapshotID string) (models.Branch, error) {
	conn, err := e.store.GetConnection(connectionID)
	if err != nil {
		return models.Branch{}, err
	}
	if fromSnapshotID == "" {
		active, err := e.store.EnsureDefaultBranch(conn.ID)
		if err != nil {
			return models.Branch{}, err
		}
		fromSnapshotID = active.HeadSnapshotID
	}
	return e.store.CreateBranch(connectionID, name, fromSnapshotID)
}

// GetBranches lists branches for a connection, ensuring one exists.
func (e *Engine) GetBranches(connectionID string) ([]models.Branch, error) {
	if _, err := e.store.EnsureDefaultBranch(connectionID); err != nil {
		return nil, err
	}
	return e.store.ListBranches(connectionID)
}

// SwitchOptions controls branch switching.
type SwitchOptions struct {
	// SaveCurrent captures the live state on the current branch first.
	SaveCurrent bool
	// ConfirmName is required for remote connections.
	ConfirmName string
}

// SwitchBranch restores the target branch's head into the live database.
func (e *Engine) SwitchBranch(ctx context.Context, connectionID, branchID string, opts SwitchOptions) (models.BranchSwitchReport, error) {
	conn, err := e.store.GetConnection(connectionID)
	if err != nil {
		return models.BranchSwitchReport{}, err
	}
	target, err := e.store.GetBranch(branchID)
	if err != nil {
		return models.BranchSwitchReport{}, err
	}
	if target.ConnectionID != conn.ID {
		return models.BranchSwitchReport{}, errors.New("branch belongs to a different connection")
	}
	report := models.BranchSwitchReport{BranchID: target.ID, BranchName: target.Name}
	if conn.ActiveBranchID == target.ID {
		report.Skipped = true
		report.Message = "Already on branch " + target.Name
		return report, nil
	}
	if err := requireRemoteConfirmation(conn, opts.ConfirmName); err != nil {
		return report, err
	}
	if target.HeadSnapshotID == "" {
		if err := e.store.SetActiveBranch(conn.ID, target.ID); err != nil {
			return report, err
		}
		report.Skipped = true
		report.Message = "Switched to an empty branch; the live database was left untouched"
		return report, nil
	}

	lock := e.connectionLock(conn.ID)
	lock.Lock()
	defer lock.Unlock()

	// Switching branches rewrites the live database, so capture the current
	// state first when the user asked for it.
	if opts.SaveCurrent {
		backup, err := e.createSnapshotLocked(ctx, conn, SnapshotOptions{
			Message:  "auto-save-before-switch",
			BranchID: conn.ActiveBranchID,
		})
		if err != nil {
			return report, fmt.Errorf("save current state before switching: %w", err)
		}
		report.BackupSnapshot = backup.ID
	}

	snap, err := e.store.GetSnapshot(target.HeadSnapshotID)
	if err != nil {
		return report, fmt.Errorf("branch head snapshot is missing: %w", err)
	}
	restoreReport, err := e.restoreLocked(ctx, conn, snap, RestoreOptions{
		SkipSafetyBackup: opts.SaveCurrent,
	})
	if err != nil {
		return report, err
	}
	if report.BackupSnapshot == "" {
		report.BackupSnapshot = restoreReport.BackupSnapshot
	}
	if err := e.store.SetActiveBranch(conn.ID, target.ID); err != nil {
		return report, err
	}
	report.RestoredFrom = snap.ID
	report.Message = fmt.Sprintf("Branch %s restored from %s (%d tables · %d rows)",
		target.Name, snap.ShortID, restoreReport.Tables, restoreReport.Rows)
	return report, nil
}

// RenameBranch renames a branch.
func (e *Engine) RenameBranch(branchID, name string) error {
	return e.store.RenameBranch(branchID, name)
}

// DeleteBranch removes a branch that is not active.
func (e *Engine) DeleteBranch(branchID string) error {
	return e.store.DeleteBranch(branchID)
}

// SetActiveBranch points the connection at a branch without restoring (used by
// "compare against" and to detach after an empty branch switch).
func (e *Engine) SetActiveBranch(connectionID, branchID string) error {
	return e.store.SetActiveBranch(connectionID, branchID)
}
