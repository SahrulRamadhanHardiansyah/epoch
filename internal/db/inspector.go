package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"epoch/internal/models"
)

// InspectOptions controls how much data is captured.
type InspectOptions struct {
	RowLimit    int
	IncludeRows bool
	// OnlyTables restricts introspection to these table names (ERD refresh).
	OnlyTables []string
}

// Inspect reads the schema (and optionally all rows) of a live database.
func Inspect(ctx context.Context, runner Runner, database string, opts InspectOptions) (*models.SchemaSnapshot, error) {
	if opts.RowLimit <= 0 {
		opts.RowLimit = 20000
	}
	var (
		snap *models.SchemaSnapshot
		err  error
	)
	start := time.Now()
	switch runner.Engine() {
	case models.EngineMySQL:
		snap, err = inspectMySQL(ctx, runner, database, opts)
	case models.EnginePostgres:
		snap, err = inspectPostgres(ctx, runner, database, opts)
	case models.EngineSQLite:
		snap, err = inspectSQLite(ctx, runner, opts)
	default:
		return nil, fmt.Errorf("inspection not implemented for %s", runner.Engine())
	}
	if err != nil {
		return nil, err
	}
	if snap.CapturedAt == "" {
		snap.CapturedAt = time.Now().UTC().Format(time.RFC3339)
	}
	snap.RowLimit = opts.RowLimit
	snap.Engine = runner.Engine()
	if snap.Database == "" {
		snap.Database = database
	}
	_ = start
	return snap, nil
}

// loadRows captures table data and computes stable keys/hashes.
func loadRows(ctx context.Context, runner Runner, table *models.Table, limit int, onlyRowless bool) error {
	if onlyRowless {
		return nil
	}
	columns := make([]string, len(table.Columns))
	for i, c := range table.Columns {
		columns[i] = c.Name
	}
	if len(columns) == 0 {
		return nil
	}
	rows, truncated, err := runner.QueryRows(ctx, table.Name, columns, limit)
	if err != nil {
		return err
	}
	pk := table.PrimaryKey()
	for i := range rows {
		rows[i].Key = buildRowKey(pk, rows[i].Values)
		rows[i].Hash = buildRowHash(table.Columns, rows[i].Values)
	}
	if len(rows) > limit {
		rows = rows[:limit]
		truncated = true
	}
	table.Rows = rows
	table.RowsTruncated = truncated
	if !truncated {
		table.RowCount = int64(len(rows))
		table.RowCountExact = true
	}
	return nil
}

// buildRowKey joins primary-key values into a stable identity.
func buildRowKey(pk []string, values map[string]*string) string {
	if len(pk) == 0 {
		return ""
	}
	parts := make([]string, len(pk))
	for i, col := range pk {
		v, ok := values[col]
		if !ok || v == nil {
			parts[i] = "\x00NULL"
			continue
		}
		parts[i] = *v
	}
	return strings.Join(parts, "\x1f")
}

// buildRowHash hashes the ordered column/value pairs so PK-less tables can be
// compared by content.
func buildRowHash(columns []models.Column, values map[string]*string) string {
	h := sha256.New()
	for _, col := range columns {
		h.Write([]byte(col.Name))
		h.Write([]byte{0x1e})
		if v, ok := values[col.Name]; ok && v != nil {
			h.Write([]byte(*v))
		} else {
			h.Write([]byte{0x00})
		}
		h.Write([]byte{0x1f})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// tableByName indexes tables for diff/ERD consumers.
func tableByName(tables []models.Table) map[string]models.Table {
	out := make(map[string]models.Table, len(tables))
	for _, t := range tables {
		out[t.Name] = t
	}
	return out
}

// sortTables keeps output deterministic.
func sortTables(tables []models.Table) {
	sort.SliceStable(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
}

// columnNames extracts ordered column names.
func columnNames(t models.Table) []string {
	out := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = c.Name
	}
	return out
}

// filterRequested drops tables the caller did not ask for.
func filterRequested(tables []models.Table, only []string) []models.Table {
	if len(only) == 0 {
		return tables
	}
	want := make(map[string]bool, len(only))
	for _, name := range only {
		want[name] = true
	}
	out := make([]models.Table, 0, len(only))
	for _, t := range tables {
		if want[t.Name] {
			out = append(out, t)
		}
	}
	return out
}
