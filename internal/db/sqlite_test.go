package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestSQLiteFileInfoRejectsMissingFile(t *testing.T) {
	info := SQLiteFileInfo(filepath.Join(t.TempDir(), "nope.db"))
	if info.Valid {
		t.Fatal("missing file reported as valid")
	}
	if !strings.Contains(info.Error, "cannot be read") {
		t.Fatalf("unexpected error copy: %q", info.Error)
	}
}

func TestSQLiteFileInfoRejectsDirectory(t *testing.T) {
	info := SQLiteFileInfo(t.TempDir())
	if info.Valid {
		t.Fatal("directory reported as valid")
	}
	if !strings.Contains(info.Error, "folder") {
		t.Fatalf("unexpected error copy: %q", info.Error)
	}
}

func TestSQLiteFileInfoRejectsNonSQLiteFile(t *testing.T) {
	path := writeFile(t, "notes.db", []byte("just some text, definitely not sqlite\n"))
	info := SQLiteFileInfo(path)
	if info.Valid {
		t.Fatal("text file reported as a sqlite database")
	}
	if !strings.Contains(info.Error, "SQLite database") {
		t.Fatalf("unexpected error copy: %q", info.Error)
	}
	if info.SizeBytes == 0 {
		t.Fatal("size should be reported even when the file is not a database")
	}
}

func TestSQLiteFileInfoTruncatedHeader(t *testing.T) {
	path := writeFile(t, "tiny.db", []byte("SQLite"))
	info := SQLiteFileInfo(path)
	if info.Valid {
		t.Fatal("truncated header reported as valid")
	}
	if !strings.Contains(info.Error, "header") {
		t.Fatalf("unexpected error copy: %q", info.Error)
	}
}

func TestSQLiteFileInfoReadsRealDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "real.db")
	pool, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := pool.Exec(`CREATE TABLE kategori (id INTEGER PRIMARY KEY, nama TEXT);
		CREATE TABLE master_barang (id INTEGER PRIMARY KEY, nama TEXT);`); err != nil {
		pool.Close()
		t.Fatalf("create tables: %v", err)
	}
	if err := pool.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	info := SQLiteFileInfo(path)
	if !info.Valid {
		t.Fatalf("real database rejected: %q", info.Error)
	}
	if info.TableCount != 2 {
		t.Fatalf("TableCount = %d, want 2", info.TableCount)
	}
	if info.Name != "real.db" {
		t.Fatalf("Name = %q", info.Name)
	}
	if info.SizeBytes == 0 {
		t.Fatal("SizeBytes not populated")
	}
}
