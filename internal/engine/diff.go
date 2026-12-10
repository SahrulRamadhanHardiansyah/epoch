package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"epoch/internal/db"
	"epoch/internal/models"
)

// maxDeltasPerTable caps the payload a single table can send to the UI.
const maxDeltasPerTable = 500

// CompareSnapshots diffs two snapshots, or a snapshot against the live
// database when targetID is "LIVE".
func (e *Engine) CompareSnapshots(ctx context.Context, connectionID, baseID, targetID string) (models.DiffResult, error) {
	conn, err := e.store.GetConnection(connectionID)
	if err != nil {
		return models.DiffResult{}, err
	}
	start := time.Now()
	baseSide, baseMeta, err := e.loadCompareSide(ctx, conn, baseID)
	if err != nil {
		return models.DiffResult{}, err
	}
	targetSide, targetMeta, err := e.loadCompareSide(ctx, conn, targetID)
	if err != nil {
		return models.DiffResult{}, err
	}
	result := ComputeDiff(baseMeta, targetMeta, baseSide, targetSide)
	result.Summary.DurationMs = time.Since(start).Milliseconds()
	result.Summary.SizeDelta = 0
	return result, nil
}

// loadCompareSide loads a snapshot's metadata or captures live metadata.
func (e *Engine) loadCompareSide(ctx context.Context, conn models.Connection, id string) (models.DiffSide, *models.SchemaSnapshot, error) {
	if strings.EqualFold(id, "LIVE") {
		settings, _ := e.store.Settings()
		limit := settings.RowSnapshotLimit
		if limit <= 0 {
			limit = 20000
		}
		runner, err := e.openLive(ctx, conn)
		if err != nil {
			return models.DiffSide{}, nil, err
		}
		defer runner.Close()
		meta, err := db.Inspect(ctx, runner, conn.Database, db.InspectOptions{
			RowLimit:    limit,
			IncludeRows: true,
		})
		if err != nil {
			return models.DiffSide{}, nil, fmt.Errorf("read live database: %w", err)
		}
		side := models.DiffSide{
			ID:         "LIVE",
			Label:      "Live database",
			Subtitle:   conn.Name + " · current state",
			CreatedAt:  nowRFC3339(),
			TotalRows:  meta.TotalRows,
			TableCount: len(meta.Tables),
		}
		return side, meta, nil
	}
	snap, err := e.store.GetSnapshot(id)
	if err != nil {
		return models.DiffSide{}, nil, err
	}
	if snap.ConnectionID != conn.ID {
		return models.DiffSide{}, nil, errors.New("snapshot belongs to a different connection")
	}
	meta, err := readMeta(snap.Meta)
	if err != nil {
		return models.DiffSide{}, nil, err
	}
	side := models.DiffSide{
		ID:         snap.ID,
		Label:      snap.Message,
		Subtitle:   snap.ShortID + " · " + snap.BranchName,
		CreatedAt:  snap.CreatedAt,
		TotalRows:  meta.TotalRows,
		TableCount: len(meta.Tables),
	}
	return side, meta, nil
}

// ComputeDiff is the pure schema+data comparison used by tests and the app.
func ComputeDiff(base, target *models.SchemaSnapshot, baseSide, targetSide models.DiffSide) models.DiffResult {
	result := models.DiffResult{
		Base:   baseSide,
		Target: targetSide,
		Schema: models.SchemaDiff{},
		Data:   []models.TableDataDiff{},
	}
	schema, warnings := diffSchema(base, target)
	result.Schema = schema
	result.Warnings = append(result.Warnings, warnings...)

	baseTables := indexTables(base.Tables)
	targetTables := indexTables(target.Tables)
	var names []string
	for name := range targetTables {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		baseTable := baseTables[name]
		targetTable := targetTables[name]
		if baseTable == nil {
			// New table: every row is an addition.
			dataDiff := diffAddedTable(name, targetTable)
			if dataDiff != nil {
				result.Data = append(result.Data, *dataDiff)
			}
			continue
		}
		dataDiff := diffTableRows(*baseTable, *targetTable)
		if dataDiff != nil {
			result.Data = append(result.Data, *dataDiff)
		}
	}

	// Removed tables should be visible in the data pane too.
	var removedNames []string
	for name := range baseTables {
		if targetTables[name] == nil {
			removedNames = append(removedNames, name)
		}
	}
	sort.Strings(removedNames)
	for _, name := range removedNames {
		table := baseTables[name]
		diff := models.TableDataDiff{
			Table:        name,
			Removed:      []models.RowDiff{},
			RemovedCount: int(table.RowCount),
			Truncated:    true,
		}
		if len(table.Rows) > 0 {
			diff.Removed = make([]models.RowDiff, 0, len(table.Rows))
			for _, row := range table.Rows {
				diff.Removed = append(diff.Removed, models.RowDiff{
					Kind: models.DiffRemoved,
					Key:  row.Key,
					Old:  row.Values,
				})
			}
			diff.RemovedCount = len(table.Rows)
		}
		result.Data = append(result.Data, diff)
	}

	result.Summary.TablesAdded = schema.TablesAdded
	result.Summary.TablesRemoved = schema.TablesRemoved
	result.Summary.TablesModified = schema.TablesModified
	var hashOnly []string
	for _, td := range result.Data {
		result.Summary.RowsAdded += td.AddedCount
		result.Summary.RowsRemoved += td.RemovedCount
		result.Summary.RowsModified += td.ModifiedCount
		if td.PrimaryKeyMissing {
			hashOnly = append(hashOnly, td.Table)
		}
	}
	// Editing a row without a primary key changes its content hash, so the diff
	// can only report a delete plus an insert. Say so instead of letting the
	// user puzzle over it.
	if len(hashOnly) > 0 {
		sort.Strings(hashOnly)
		result.Warnings = append(result.Warnings, fmt.Sprintf(
			"%d %s without a primary key: rows are matched by content hash, so edits show up as a removal plus an addition (%s).",
			len(hashOnly), pluralWord(len(hashOnly), "table"), strings.Join(hashOnly, ", "),
		))
	}
	for _, t := range schema.Tables {
		for _, c := range t.Columns {
			if c.Kind != models.DiffSame {
				result.Summary.ColumnsChanged++
			}
		}
	}
	result.Summary.TotalRowDelta = result.Summary.RowsAdded - result.Summary.RowsRemoved
	return result
}

// pluralWord returns "table" or "tables" for the given count.
func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func indexTables(tables []models.Table) map[string]*models.Table {
	out := make(map[string]*models.Table, len(tables))
	for i := range tables {
		out[tables[i].Name] = &tables[i]
	}
	return out
}
