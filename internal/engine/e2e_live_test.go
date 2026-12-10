package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"epoch/internal/config"
	"epoch/internal/models"
	"epoch/internal/store"
)

// dockerMySQL runs a SQL statement inside the developer's mysql_db container.
func dockerMySQL(t *testing.T, sql string) {
	t.Helper()
	cmd := exec.Command("docker", "exec", "-e", "MYSQL_PWD=root", "mysql_db", "mysql", "-uroot", "-e", sql)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("docker exec mysql: %v\n%s", err, out)
	}
}

// TestEngineDockerMySQLRoundTrip exercises the full snapshot → diff → restore
// pipeline through the docker exec path.
func TestEngineDockerMySQLRoundTrip(t *testing.T) {
	if os.Getenv("EPOCH_LIVE") != "1" {
		t.Skip("set EPOCH_LIVE=1 to run the docker MySQL round-trip")
	}
	dataDir := t.TempDir()
	t.Setenv(config.EnvDataDir, dataDir)

	dockerMySQL(t, "DROP DATABASE IF EXISTS epoch_test_db; CREATE DATABASE epoch_test_db;")
	dockerMySQL(t, `CREATE TABLE epoch_test_db.widgets (
		id INT PRIMARY KEY AUTO_INCREMENT,
		name VARCHAR(64) NOT NULL,
		price DECIMAL(10,2) NOT NULL DEFAULT 0,
		note TEXT NULL,
		CONSTRAINT uq_widget_name UNIQUE (name)
	) ENGINE=InnoDB;`)
	dockerMySQL(t, `CREATE TABLE epoch_test_db.widget_events (
		id INT PRIMARY KEY AUTO_INCREMENT,
		widget_id INT NOT NULL,
		label VARCHAR(32) NOT NULL,
		CONSTRAINT fk_widget FOREIGN KEY (widget_id) REFERENCES epoch_test_db.widgets(id) ON DELETE CASCADE
	) ENGINE=InnoDB;`)
	dockerMySQL(t, `INSERT INTO epoch_test_db.widgets (name, price, note) VALUES
		('alpha', 10.50, 'first'), ('beta', 20.00, NULL);`)
	dockerMySQL(t, `INSERT INTO epoch_test_db.widget_events (widget_id, label) VALUES (1,'created'),(2,'created');`)
	t.Cleanup(func() {
		dockerMySQL(t, "DROP DATABASE IF EXISTS epoch_test_db;")
	})

	st, err := store.Open(filepath.Join(dataDir, "epoch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	enc, err := config.Encrypt("root")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.SaveConnection(models.ConnectionConfig{
		Name:            "epoch_test_db",
		Engine:          models.EngineMySQL,
		SourceType:      models.SourceDocker,
		Host:            "127.0.0.1",
		Username:        "root",
		Database:        "epoch_test_db",
		DockerContainer: "mysql_db",
	}, enc)
	if err != nil {
		t.Fatal(err)
	}
	eng := New(st)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	health := eng.Health(ctx, conn)
	if health.State != models.HealthConnected {
		t.Fatalf("health = %+v", health)
	}

	first, err := eng.CreateSnapshot(ctx, conn.ID, "baseline")
	if err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	if first.SizeBytes <= 0 || first.TableCount != 2 {
		t.Fatalf("unexpected snapshot %+v", first)
	}
	if _, err := os.Stat(first.File); err != nil {
		t.Fatalf("snapshot payload missing: %v", err)
	}
	meta, err := readMeta(first.Meta)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Tables) != 2 || meta.TotalRows != 4 {
		t.Fatalf("meta tables=%d rows=%d", len(meta.Tables), meta.TotalRows)
	}
	for _, table := range meta.Tables {
		if table.Name == "widget_events" && len(table.ForeignKeys) != 1 {
			t.Fatalf("expected widget_events FK, got %+v", table.ForeignKeys)
		}
	}

	dockerMySQL(t, "INSERT INTO epoch_test_db.widgets (name, price) VALUES ('gamma', 99.99);")
	dockerMySQL(t, "UPDATE epoch_test_db.widgets SET price = 11.75 WHERE name = 'alpha';")

	second, err := eng.CreateSnapshot(ctx, conn.ID, "after changes")
	if err != nil {
		t.Fatalf("second snapshot: %v", err)
	}

	diff, err := eng.CompareSnapshots(ctx, conn.ID, first.ID, second.ID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if diff.Summary.RowsAdded != 1 || diff.Summary.RowsModified != 1 {
		t.Fatalf("expected 1 added and 1 modified row, got %+v", diff.Summary)
	}
	var widgets models.TableDataDiff
	for _, td := range diff.Data {
		if td.Table == "widgets" {
			widgets = td
		}
	}
	if len(widgets.Added) != 1 || widgets.Added[0].New["name"] == nil || *widgets.Added[0].New["name"] != "gamma" {
		t.Fatalf("added rows wrong: %+v", widgets.Added)
	}
	if len(widgets.Modified) != 1 || len(widgets.Modified[0].Cells) != 1 ||
		widgets.Modified[0].Cells[0].Column != "price" {
		t.Fatalf("modified rows wrong: %+v", widgets.Modified)
	}

	liveDiff, err := eng.CompareSnapshots(ctx, conn.ID, second.ID, "LIVE")
	if err != nil {
		t.Fatalf("live diff: %v", err)
	}
	if liveDiff.Summary.RowsAdded != 0 || liveDiff.Summary.RowsModified != 0 || liveDiff.Summary.RowsRemoved != 0 {
		t.Fatalf("live should match the latest snapshot, got %+v", liveDiff.Summary)
	}

	report, err := eng.RestoreSnapshot(ctx, conn.ID, first.ID, RestoreOptions{})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !report.Verified || report.Tables != 2 {
		t.Fatalf("restore report %+v", report)
	}
	if report.BackupSnapshot == "" {
		t.Fatal("expected a safety snapshot before restore")
	}
	out := runMySQLQuery(t, "SELECT COUNT(*) FROM epoch_test_db.widgets")
	if strings.TrimSpace(out) != "2" {
		t.Fatalf("expected 2 widgets after restore, got %q", out)
	}
	out = runMySQLQuery(t, "SELECT COUNT(*) FROM epoch_test_db.widget_events")
	if strings.TrimSpace(out) != "2" {
		t.Fatalf("expected 2 events after restore, got %q", out)
	}

	branch, err := eng.CreateBranch(ctx, conn.ID, "experiment", second.ID)
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	switchReport, err := eng.SwitchBranch(ctx, conn.ID, branch.ID, SwitchOptions{SaveCurrent: true})
	if err != nil {
		t.Fatalf("switch branch: %v", err)
	}
	if switchReport.Skipped {
		t.Fatalf("branch switch skipped: %+v", switchReport)
	}
	out = runMySQLQuery(t, "SELECT COUNT(*) FROM epoch_test_db.widgets")
	if strings.TrimSpace(out) != "3" {
		t.Fatalf("expected 3 widgets on experiment branch, got %q", out)
	}

	erd, err := eng.GetERDData(ctx, conn.ID, "LIVE")
	if err != nil {
		t.Fatalf("erd: %v", err)
	}
	if len(erd.Tables) != 2 || len(erd.Edges) != 1 {
		t.Fatalf("erd tables=%d edges=%d", len(erd.Tables), len(erd.Edges))
	}
}

func runMySQLQuery(t *testing.T, sql string) string {
	t.Helper()
	cmd := exec.Command("docker", "exec", "-e", "MYSQL_PWD=root", "mysql_db", "mysql", "-uroot", "-N", "-B", "-e", sql)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, out)
	}
	return string(out)
}
