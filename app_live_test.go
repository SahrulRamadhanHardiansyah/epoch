package main

import (
	"context"
	"os"
	"testing"
	"time"

	"epoch/internal/models"
)

// TestAppBindingsLive drives the same surface the React app calls, against the
// Docker MySQL instance used by the other live tests. It is skipped unless
// EPOCH_LIVE=1 so the normal `go test ./...` stays hermetic.
func TestAppBindingsLive(t *testing.T) {
	if os.Getenv("EPOCH_LIVE") != "1" {
		t.Skip("set EPOCH_LIVE=1 to run live app binding tests")
	}

	t.Setenv("EPOCH_DATA_DIR", t.TempDir())

	app := NewApp()
	app.ctx = context.Background()
	if err := app.initialise(); err != nil {
		t.Fatalf("initialise: %v", err)
	}
	defer app.shutdown(context.Background())

	cfg := models.ConnectionConfig{
		Name:            "live-test",
		Engine:          models.EngineMySQL,
		SourceType:      models.SourceDocker,
		Host:            "127.0.0.1",
		Port:            3307,
		Username:        "root",
		Password:        "root",
		Database:        "inventaris_aset_db",
		DockerContainer: "mysql_db",
	}

	info, err := app.GetAppInfo()
	if err != nil {
		t.Fatalf("GetAppInfo: %v", err)
	}
	if info.Version == "" || info.DataDir == "" {
		t.Fatalf("incomplete app info: %+v", info)
	}
	t.Logf("app %s, data dir %s, docker=%v %s", info.Version, info.DataDir, info.DockerOK, info.DockerVersion)

	test, err := app.TestConnection(cfg)
	if err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if !test.OK {
		t.Fatalf("connection failed: %s", test.Message)
	}
	t.Logf("connected to %s in %d ms (%d databases)", test.Version, test.LatencyMs, len(test.Databases))

	conn, err := app.SaveConnection(cfg)
	if err != nil {
		t.Fatalf("SaveConnection: %v", err)
	}
	defer func() {
		if err := app.DeleteConnection(conn.ID); err != nil {
			t.Errorf("DeleteConnection: %v", err)
		}
	}()

	health, err := app.RefreshHealth(conn.ID)
	if err != nil {
		t.Fatalf("RefreshHealth: %v", err)
	}
	if health.State != models.HealthConnected {
		t.Fatalf("unexpected health state %q: %s", health.State, health.Message)
	}

	started := time.Now()
	snapshot, err := app.CreateSnapshot(conn.ID, "binding test")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if snapshot.TableCount == 0 || snapshot.SizeBytes == 0 {
		t.Fatalf("snapshot looks empty: %+v", snapshot)
	}
	t.Logf("snapshot %s: %d tables, %d rows, %d bytes in %d ms", snapshot.ShortID, snapshot.TableCount, snapshot.RowCount, snapshot.SizeBytes, snapshot.DurationMs)

	snapshots, err := app.GetSnapshots(conn.ID, "")
	if err != nil {
		t.Fatalf("GetSnapshots: %v", err)
	}
	if len(snapshots) != 1 || snapshots[0].ID != snapshot.ID {
		t.Fatalf("expected exactly the new snapshot, got %d", len(snapshots))
	}

	diff, err := app.CompareSnapshots(conn.ID, snapshot.ID, "LIVE")
	if err != nil {
		t.Fatalf("CompareSnapshots: %v", err)
	}
	t.Logf("diff base %s target %s: +%d/-%d/~%d rows, %d tables changed", diff.Base.Label, diff.Target.Label, diff.Summary.RowsAdded, diff.Summary.RowsRemoved, diff.Summary.RowsModified, diff.Summary.TablesModified)

	erd, err := app.GetERDData(conn.ID, "LIVE")
	if err != nil {
		t.Fatalf("GetERDData: %v", err)
	}
	if len(erd.Tables) == 0 {
		t.Fatal("ERD returned no tables")
	}
	t.Logf("erd: %d tables, %d edges, %d isolated", len(erd.Tables), len(erd.Edges), len(erd.Isolated))

	branches, err := app.GetBranches(conn.ID)
	if err != nil {
		t.Fatalf("GetBranches: %v", err)
	}
	if len(branches) != 1 || !branches[0].IsActive {
		t.Fatalf("expected one active default branch, got %+v", branches)
	}

	stats, err := app.GetStorageStats()
	if err != nil {
		t.Fatalf("GetStorageStats: %v", err)
	}
	if stats.SnapshotCount != 1 || stats.ConnectionCount != 1 {
		t.Fatalf("unexpected storage stats: %+v", stats)
	}

	settings, err := app.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	settings.RowSnapshotLimit = 5000
	if err := app.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	reloaded, err := app.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings after save: %v", err)
	}
	if reloaded.RowSnapshotLimit != 5000 {
		t.Fatalf("settings did not persist: %+v", reloaded)
	}

	t.Logf("binding test finished in %s", time.Since(started).Round(time.Millisecond))
}
