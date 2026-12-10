package store

import (
	"path/filepath"
	"testing"

	"epoch/internal/models"
)

// Migration 4 stores truncation stats with a NULL "not recorded" state so
// pre-migration archives can be backfilled instead of silently looking full.
func TestSnapshotTruncationRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "epoch.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	conn, err := st.SaveConnection(models.ConnectionConfig{
		Name:       "demo",
		Engine:     models.EngineSQLite,
		SourceType: models.SourceLocal,
		FilePath:   filepath.Join(t.TempDir(), "demo.db"),
	}, "")
	if err != nil {
		t.Fatalf("save connection: %v", err)
	}
	branch, err := st.EnsureDefaultBranch(conn.ID)
	if err != nil {
		t.Fatalf("default branch: %v", err)
	}

	known := models.Snapshot{
		ID:                 "aaaaaaaaaaaa",
		ConnectionID:       conn.ID,
		BranchID:           branch.ID,
		CreatedAt:          Now(),
		TruncatedTables:    4,
		RowsTruncated:      true,
		RowsTruncatedKnown: true,
		RowLimit:           20000,
	}
	legacy := models.Snapshot{
		ID:           "bbbbbbbbbbbb",
		ConnectionID: conn.ID,
		BranchID:     branch.ID,
		CreatedAt:    Now(),
	}
	for _, snap := range []models.Snapshot{known, legacy} {
		if err := st.InsertSnapshot(snap); err != nil {
			t.Fatalf("insert %s: %v", snap.ID, err)
		}
	}

	snaps, err := st.ListSnapshots(conn.ID, "")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	byID := make(map[string]models.Snapshot, len(snaps))
	for _, snap := range snaps {
		byID[snap.ID] = snap
	}

	got := byID["aaaaaaaaaaaa"]
	if !got.RowsTruncatedKnown || !got.RowsTruncated || got.TruncatedTables != 4 || got.RowLimit != 20000 {
		t.Fatalf("known snapshot = %+v, want 4 truncated tables at a 20000 limit", got)
	}

	old := byID["bbbbbbbbbbbb"]
	if old.RowsTruncatedKnown {
		t.Fatal("legacy snapshot must stay unknown until its sidecar is read")
	}

	if err := st.UpdateSnapshotTruncation(old.ID, 1, 5000); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	refreshed, err := st.GetSnapshot(old.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !refreshed.RowsTruncated || refreshed.TruncatedTables != 1 || refreshed.RowLimit != 5000 {
		t.Fatalf("backfilled snapshot = %+v, want 1 truncated table at a 5000 limit", refreshed)
	}
}
