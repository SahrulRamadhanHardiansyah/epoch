package engine

import (
	"encoding/json"
	"reflect"
	"testing"

	"epoch/internal/models"
)

func str(s string) *string { return &s }

func column(name, dataType string, pk bool) models.Column {
	return models.Column{Name: name, DataType: dataType, IsPrimaryKey: pk, Ordinal: 1}
}

func row(key, hash string, values map[string]*string) models.Row {
	return models.Row{Key: key, Hash: hash, Values: values}
}

func snapshot(db string, tables ...models.Table) *models.SchemaSnapshot {
	var total int64
	for _, table := range tables {
		total += table.RowCount
	}
	return &models.SchemaSnapshot{
		Engine:    models.EngineMySQL,
		Database:  db,
		Tables:    tables,
		TotalRows: total,
	}
}

func side(id string, snap *models.SchemaSnapshot) models.DiffSide {
	return models.DiffSide{ID: id, Label: id, TableCount: len(snap.Tables), TotalRows: snap.TotalRows}
}

func TestComputeDiffIdentical(t *testing.T) {
	table := models.Table{
		Name:     "kategori",
		RowCount: 1,
		Columns:  []models.Column{column("id_kategori", "int", true)},
		Rows:     []models.Row{row("1", "h1", map[string]*string{"id_kategori": str("1")})},
	}
	base := snapshot("db", table)
	target := snapshot("db", table)

	diff := ComputeDiff(base, target, side("base", base), side("target", target))

	if diff.Summary.RowsAdded != 0 || diff.Summary.RowsRemoved != 0 || diff.Summary.RowsModified != 0 {
		t.Fatalf("identical snapshots produced row deltas: %+v", diff.Summary)
	}
	if diff.Summary.TablesAdded != 0 || diff.Summary.TablesRemoved != 0 || diff.Summary.TablesModified != 0 {
		t.Fatalf("identical snapshots produced table deltas: %+v", diff.Summary)
	}
	for _, td := range diff.Data {
		if len(td.Added)+len(td.Removed)+len(td.Modified) != 0 {
			t.Fatalf("table %s reported deltas: %+v", td.Table, td)
		}
	}
}

func TestComputeDiffRowChanges(t *testing.T) {
	columns := []models.Column{
		column("id", "int", true),
		column("nama", "varchar(64)", false),
	}
	baseTable := models.Table{
		Name:     "kategori",
		RowCount: 3,
		Columns:  columns,
		Rows: []models.Row{
			row("1", "h1", map[string]*string{"id": str("1"), "nama": str("Laptop")}),
			row("2", "h2", map[string]*string{"id": str("2"), "nama": str("Monitor")}),
			row("3", "h3", map[string]*string{"id": str("3"), "nama": str("Printer")}),
		},
	}
	targetTable := models.Table{
		Name:     "kategori",
		RowCount: 3,
		Columns:  columns,
		Rows: []models.Row{
			row("1", "h1", map[string]*string{"id": str("1"), "nama": str("Laptop")}),
			row("2", "h2b", map[string]*string{"id": str("2"), "nama": str("Monitor LED")}),
			row("4", "h4", map[string]*string{"id": str("4"), "nama": str("Scanner")}),
		},
	}
	base := snapshot("db", baseTable)
	target := snapshot("db", targetTable)

	diff := ComputeDiff(base, target, side("base", base), side("target", target))

	if diff.Summary.RowsAdded != 1 || diff.Summary.RowsRemoved != 1 || diff.Summary.RowsModified != 1 {
		t.Fatalf("unexpected summary: %+v", diff.Summary)
	}
	if diff.Summary.TotalRowDelta != 0 {
		t.Fatalf("total row delta = %d, want 0", diff.Summary.TotalRowDelta)
	}

	var data *models.TableDataDiff
	for i := range diff.Data {
		if diff.Data[i].Table == "kategori" {
			data = &diff.Data[i]
		}
	}
	if data == nil {
		t.Fatal("table data diff missing for kategori")
	}
	if len(data.Added) != 1 || data.Added[0].Key != "4" {
		t.Fatalf("added rows = %+v", data.Added)
	}
	if len(data.Removed) != 1 || data.Removed[0].Key != "3" {
		t.Fatalf("removed rows = %+v", data.Removed)
	}
	if len(data.Modified) != 1 {
		t.Fatalf("modified rows = %+v", data.Modified)
	}
	modified := data.Modified[0]
	if modified.Key != "2" {
		t.Fatalf("modified key = %q, want 2", modified.Key)
	}
	if len(modified.Cells) != 1 || modified.Cells[0].Column != "nama" {
		t.Fatalf("cell diffs = %+v", modified.Cells)
	}
	if modified.Cells[0].Old == nil || *modified.Cells[0].Old != "Monitor" {
		t.Fatalf("cell old value = %v", modified.Cells[0].Old)
	}
	if modified.Cells[0].New == nil || *modified.Cells[0].New != "Monitor LED" {
		t.Fatalf("cell new value = %v", modified.Cells[0].New)
	}
}

func TestComputeDiffTableLifecycle(t *testing.T) {
	columns := []models.Column{column("id", "int", true)}
	base := snapshot("db",
		models.Table{Name: "lama", RowCount: 2, Columns: columns, Rows: []models.Row{
			row("1", "h1", map[string]*string{"id": str("1")}),
			row("2", "h2", map[string]*string{"id": str("2")}),
		}},
	)
	target := snapshot("db",
		models.Table{Name: "baru", RowCount: 1, Columns: columns, Rows: []models.Row{
			row("9", "h9", map[string]*string{"id": str("9")}),
		}},
	)

	diff := ComputeDiff(base, target, side("base", base), side("target", target))

	if diff.Summary.TablesAdded != 1 || diff.Summary.TablesRemoved != 1 {
		t.Fatalf("table lifecycle summary = %+v", diff.Summary)
	}
	byName := map[string]models.TableDataDiff{}
	for _, td := range diff.Data {
		byName[td.Table] = td
	}
	added, ok := byName["baru"]
	if !ok || added.AddedCount != 1 {
		t.Fatalf("new table rows not reported: %+v", byName)
	}
	removed, ok := byName["lama"]
	if !ok || removed.RemovedCount != 2 {
		t.Fatalf("dropped table rows not reported: %+v", byName)
	}
	if len(removed.Removed) != 2 {
		t.Fatalf("dropped table should expose its rows, got %+v", removed.Removed)
	}
}

func TestComputeDiffWithoutPrimaryKeyUsesHash(t *testing.T) {
	columns := []models.Column{column("nama", "varchar(64)", false)}
	base := snapshot("db", models.Table{
		Name:     "log",
		RowCount: 2,
		Columns:  columns,
		Rows: []models.Row{
			row("", "aaa", map[string]*string{"nama": str("a")}),
			row("", "bbb", map[string]*string{"nama": str("b")}),
		},
	})
	target := snapshot("db", models.Table{
		Name:     "log",
		RowCount: 2,
		Columns:  columns,
		Rows: []models.Row{
			row("", "aaa", map[string]*string{"nama": str("a")}),
			row("", "ccc", map[string]*string{"nama": str("b edited")}),
		},
	})

	diff := ComputeDiff(base, target, side("base", base), side("target", target))

	var data *models.TableDataDiff
	for i := range diff.Data {
		if diff.Data[i].Table == "log" {
			data = &diff.Data[i]
		}
	}
	if data == nil {
		t.Fatal("missing log diff")
	}
	if !data.PrimaryKeyMissing {
		t.Fatal("PrimaryKeyMissing should be true for a table without a PK")
	}
	// Hash identity makes an edit indistinguishable from delete + insert.
	if data.AddedCount != 1 || data.RemovedCount != 1 {
		t.Fatalf("hash identity should report add+remove, got +%d -%d", data.AddedCount, data.RemovedCount)
	}
	if diff.Warnings == nil {
		t.Fatal("missing a warning about hash-only tables")
	}
}

func TestMetaJSONRoundTrip(t *testing.T) {
	defaultValue := "CURRENT_TIMESTAMP"
	original := models.SchemaSnapshot{
		Engine:       models.EngineMySQL,
		Database:     "inventaris_aset_db",
		CapturedAt:   "2026-12-09T10:00:00Z",
		TotalRows:    853,
		Partial:      false,
		Truncated:    true,
		RowLimit:     20000,
		ReadOnlyCopy: true,
		Tables: []models.Table{{
			Name:          "aset",
			RowCount:      144,
			RowCountExact: true,
			RowsTruncated: false,
			Columns: []models.Column{
				{Name: "kode_inventaris", DataType: "varchar(32)", IsPrimaryKey: true, Ordinal: 1},
				{Name: "dibuat", DataType: "datetime", Nullable: true, Default: &defaultValue, Ordinal: 2},
			},
			Indexes: []models.Index{{Name: "PRIMARY", Unique: true, Primary: true, Columns: []string{"kode_inventaris"}}},
			ForeignKeys: []models.ForeignKey{{
				Name: "fk_aset_ruang", Columns: []string{"id_ruang"},
				RefTable: "ruang", RefColumns: []string{"id_ruang"},
				OnDelete: "CASCADE", OnUpdate: "RESTRICT",
			}},
			Rows: []models.Row{{
				Key:  "INV-001",
				Hash: "abc123",
				Values: map[string]*string{
					"kode_inventaris": str("INV-001"),
					"dibuat":          nil,
				},
			}},
		}},
	}

	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded models.SchemaSnapshot
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(original, decoded) {
		t.Fatalf("meta JSON round-trip changed the payload\n original: %#v\n decoded: %#v", original, decoded)
	}
}
