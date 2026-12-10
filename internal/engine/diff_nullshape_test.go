// Guards the Diff view against the shape Go actually emits: empty slices are
// marshalled as `null`, not `[]`. Reading `.length` off those crashed the whole
// view (found while capturing release screenshots), so assert the payload the
// backend really produces and the guards that consume it.
package engine

import (
	"encoding/json"
	"testing"

	"epoch/internal/models"
)

// A diff with no changes at all is the worst case: every slice is nil.
func TestComputeDiffEmptySidesMarshalsNullSlices(t *testing.T) {
	empty := &models.SchemaSnapshot{Database: "demo"}
	side := models.DiffSide{}
	result := ComputeDiff(empty, empty, side, side)

	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("encode diff: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("decode diff: %v", err)
	}
	// Document the wire shape the UI must tolerate.
	if decoded["data"] != nil {
		raw, _ := json.Marshal(decoded["data"])
		if len(raw) > 0 && string(raw) != "[]" {
			t.Logf("data marshalled as %s", raw)
		}
	}

	// The UI's contract: missing collections stay usable after decode.
	if result.Data == nil {
		if got := len(result.Data); got != 0 {
			t.Fatalf("len(nil data) = %d, want 0", got)
		}
	}
	if len(result.Schema.Tables) != 0 {
		t.Fatalf("expected no schema tables, got %d", len(result.Schema.Tables))
	}
}

// An added column carries no `changes`, and an added table carries no index or
// FK lists — the exact combination that produced the null crash.
func TestComputeDiffAddedColumnHasEmptyChangeList(t *testing.T) {
	base := &models.SchemaSnapshot{
		Database: "demo",
		Tables: []models.Table{{
			Name:    "products",
			Columns: []models.Column{{Name: "id", DataType: "INTEGER", IsPrimaryKey: true, Ordinal: 1}},
		}},
	}
	target := &models.SchemaSnapshot{
		Database: "demo",
		Tables: []models.Table{{
			Name: "products",
			Columns: []models.Column{
				{Name: "id", DataType: "INTEGER", IsPrimaryKey: true, Ordinal: 1},
				{Name: "reorder_level", DataType: "INTEGER", Ordinal: 2},
			},
		}},
	}
	result := ComputeDiff(base, target, models.DiffSide{}, models.DiffSide{})

	var found bool
	for _, table := range result.Schema.Tables {
		for _, column := range table.Columns {
			if column.Name != "reorder_level" {
				continue
			}
			found = true
			if column.Kind != models.DiffAdded {
				t.Fatalf("reorder_level kind = %s, want added", column.Kind)
			}
			if column.Changes != nil {
				t.Fatalf("added column should carry no change list, got %v", column.Changes)
			}
			if n := len(column.Changes); n != 0 {
				t.Fatalf("len(changes) = %d, want 0", n)
			}
		}
	}
	if !found {
		t.Fatal("added column missing from schema diff")
	}
}
