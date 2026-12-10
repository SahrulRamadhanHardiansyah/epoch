package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"epoch/internal/models"
)

// TestLiveMySQL inspects the developer's Docker MySQL when EPOCH_LIVE=1.
func TestLiveMySQL(t *testing.T) {
	if os.Getenv("EPOCH_LIVE") != "1" {
		t.Skip("set EPOCH_LIVE=1 to run integration tests against local services")
	}
	conn := models.Connection{
		Engine:     models.EngineMySQL,
		SourceType: models.SourceLocal,
		Host:       "127.0.0.1",
		Port:       3307,
		Username:   "root",
		Database:   "inventaris_aset_db",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	runner, err := Open(ctx, conn, "root")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer runner.Close()
	version, err := runner.Version(ctx)
	if err != nil || version == "" {
		t.Fatalf("version: %v (%q)", err, version)
	}
	dbs, err := runner.Databases(ctx)
	if err != nil {
		t.Fatalf("databases: %v", err)
	}
	t.Logf("mysql %s databases=%d", version, len(dbs))
	snap, err := Inspect(ctx, runner, conn.Database, InspectOptions{RowLimit: 50, IncludeRows: true})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if len(snap.Tables) == 0 {
		t.Fatalf("expected tables in %s", conn.Database)
	}
	foundPK := false
	for _, table := range snap.Tables {
		if len(table.Columns) == 0 {
			t.Errorf("table %s has no columns", table.Name)
		}
		if len(table.PrimaryKey()) > 0 {
			foundPK = true
		}
		for _, row := range table.Rows {
			if row.Key == "" && len(table.PrimaryKey()) > 0 {
				t.Errorf("table %s row without key", table.Name)
			}
			if row.Hash == "" {
				t.Errorf("table %s row without hash", table.Name)
			}
		}
	}
	if !foundPK {
		t.Log("warning: no primary keys found")
	}
	t.Logf("inspected %d tables, %d rows total", len(snap.Tables), snap.TotalRows)
}

// TestLivePostgres inspects the Docker PostgreSQL when EPOCH_LIVE=1.
func TestLivePostgres(t *testing.T) {
	if os.Getenv("EPOCH_LIVE") != "1" {
		t.Skip("set EPOCH_LIVE=1 to run integration tests against local services")
	}
	conn := models.Connection{
		Engine:     models.EnginePostgres,
		SourceType: models.SourceLocal,
		Host:       "127.0.0.1",
		Port:       5432,
		Username:   "root",
		Database:   "postgres_db",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	runner, err := Open(ctx, conn, "root")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer runner.Close()
	version, err := runner.Version(ctx)
	if err != nil || version == "" {
		t.Fatalf("version: %v (%q)", err, version)
	}
	t.Logf("postgres version %s", version)
	snap, err := Inspect(ctx, runner, conn.Database, InspectOptions{RowLimit: 50, IncludeRows: true})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	t.Logf("inspected %d tables, %d rows", len(snap.Tables), snap.TotalRows)
}

// TestSQLiteInspect builds a small SQLite file and round-trips inspection.
func TestSQLiteInspect(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.db")
	pool, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT UNIQUE)`,
		`CREATE TABLE posts (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id), title TEXT)`,
		`INSERT INTO users (id, name, email) VALUES (1, 'Ada', 'ada@example.com'), (2, 'Grace', NULL)`,
		`INSERT INTO posts (id, user_id, title) VALUES (1, 1, 'Hello'), (2, 1, 'World')`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	pool.Close()

	ctx := context.Background()
	runner, err := Open(ctx, models.Connection{Engine: models.EngineSQLite, SourceType: models.SourceLocal, FilePath: path}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	snap, err := Inspect(ctx, runner, "sample.db", InspectOptions{RowLimit: 100, IncludeRows: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(snap.Tables))
	}
	users := snap.Tables[0]
	if users.Name != "posts" {
		users = snap.Tables[1]
	}
	if len(users.PrimaryKey()) != 1 || users.PrimaryKey()[0] != "id" {
		t.Fatalf("expected primary key id, got %v", users.PrimaryKey())
	}
	if len(users.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(users.Rows))
	}
	if snap.Tables[1].ForeignKeys == nil && snap.Tables[0].ForeignKeys == nil {
		t.Fatal("expected a foreign key on posts")
	}
	info := SQLiteFileInfo(path)
	if !info.Valid || info.TableCount != 2 {
		t.Fatalf("SQLiteFileInfo = %+v", info)
	}
}
