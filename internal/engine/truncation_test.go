package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"epoch/internal/models"
)

// A snapshot must know how many tables were cut at the row cap; the meta
// sidecar is the only record older archives have.
func TestMetaTruncationCountsCappedTables(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snapshot.meta.json")
	payload, err := json.Marshal(models.SchemaSnapshot{
		Database: "inventaris",
		RowLimit: 5000,
		Tables: []models.Table{
			{Name: "assets", RowsTruncated: true},
			{Name: "users"},
			{Name: "audit_log", RowsTruncated: true},
		},
	})
	if err != nil {
		t.Fatalf("encode meta: %v", err)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write meta: %v", err)
	}

	tables, limit, ok := metaTruncation(path)
	if !ok {
		t.Fatal("metaTruncation reported the sidecar unreadable")
	}
	if tables != 2 {
		t.Errorf("truncated tables = %d, want 2", tables)
	}
	if limit != 5000 {
		t.Errorf("row limit = %d, want 5000", limit)
	}
}

func TestMetaTruncationMissingSidecar(t *testing.T) {
	if _, _, ok := metaTruncation(filepath.Join(t.TempDir(), "gone.json")); ok {
		t.Fatal("missing sidecar must report !ok instead of guessing")
	}
}

// Complete captures (no truncated tables) must not be reported as partial.
func TestMetaTruncationCompleteCapture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "complete.meta.json")
	payload, err := json.Marshal(models.SchemaSnapshot{
		RowLimit: 20000,
		Tables:   []models.Table{{Name: "assets", RowCount: 12}},
	})
	if err != nil {
		t.Fatalf("encode meta: %v", err)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write meta: %v", err)
	}
	tables, _, ok := metaTruncation(path)
	if !ok || tables != 0 {
		t.Fatalf("tables = %d ok = %v, want 0 true", tables, ok)
	}
}
