package db

import (
	"context"
	"fmt"
	"strings"

	"epoch/internal/models"
)

func inspectMySQL(ctx context.Context, runner Runner, database string, opts InspectOptions) (*models.SchemaSnapshot, error) {
	snap := &models.SchemaSnapshot{Engine: models.EngineMySQL, Database: database}
	if database == "" {
		return nil, errNoDatabase
	}
	dbLit := quoteLiteral(models.EngineMySQL, database)

	tableRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT TABLE_NAME, COALESCE(TABLE_ROWS, 0)
		 FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = %s AND TABLE_TYPE = 'BASE TABLE'
		 ORDER BY TABLE_NAME`, dbLit))
	if err != nil {
		return nil, fmt.Errorf("read MySQL tables: %w", err)
	}

	tables := make([]models.Table, 0, len(tableRes.Rows))
	index := make(map[string]*models.Table, len(tableRes.Rows))
	for _, row := range tableRes.Rows {
		if len(row) < 1 || row[0] == nil {
			continue
		}
		name := *row[0]
		t := models.Table{Name: name, RowCount: numericOrZero(cellAt(row, 1))}
		tables = append(tables, t)
	}
	if len(tables) == 0 {
		snap.Tables = tables
		return snap, nil
	}

	colRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT,
		        COLUMN_KEY, ORDINAL_POSITION, EXTRA
		 FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = %s
		 ORDER BY TABLE_NAME, ORDINAL_POSITION`, dbLit))
	if err != nil {
		return nil, fmt.Errorf("read MySQL columns: %w", err)
	}
	for i := range tables {
		index[tables[i].Name] = &tables[i]
	}
	for _, row := range colRes.Rows {
		if len(row) < 8 || row[0] == nil || row[1] == nil {
			continue
		}
		t, ok := index[*row[0]]
		if !ok {
			continue
		}
		t.Columns = append(t.Columns, models.Column{
			Name:         *row[1],
			DataType:     stringOrEmpty(row[2]),
			Nullable:     strings.EqualFold(stringOrEmpty(row[3]), "YES"),
			Default:      row[4],
			IsPrimaryKey: strings.EqualFold(stringOrEmpty(row[5]), "PRI"),
			Ordinal:      int(numericOrZero(row[6])),
			Extra:        stringOrEmpty(row[7]),
		})
	}

	idxRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT TABLE_NAME, INDEX_NAME, NON_UNIQUE, SEQ_IN_INDEX, COLUMN_NAME, INDEX_TYPE
		 FROM information_schema.STATISTICS
		 WHERE TABLE_SCHEMA = %s
		 ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX`, dbLit))
	if err != nil {
		return nil, fmt.Errorf("read MySQL indexes: %w", err)
	}
	type idxKey struct{ table, name string }
	idxMap := map[idxKey]*models.Index{}
	idxOrder := map[string][]idxKey{}
	for _, row := range idxRes.Rows {
		if len(row) < 5 || row[0] == nil || row[1] == nil {
			continue
		}
		key := idxKey{*row[0], *row[1]}
		entry, ok := idxMap[key]
		if !ok {
			entry = &models.Index{
				Name:    *row[1],
				Unique:  numericOrZero(row[2]) == 0,
				Primary: strings.EqualFold(*row[1], "PRIMARY"),
				Method:  stringOrEmpty(cellAt(row, 5)),
			}
			idxMap[key] = entry
			idxOrder[key.table] = append(idxOrder[key.table], key)
		}
		if row[4] != nil {
			entry.Columns = append(entry.Columns, *row[4])
		}
	}
	for i := range tables {
		for _, key := range idxOrder[tables[i].Name] {
			tables[i].Indexes = append(tables[i].Indexes, *idxMap[key])
		}
	}

	fkRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_NAME,
		        k.REFERENCED_COLUMN_NAME, k.ORDINAL_POSITION,
		        COALESCE(r.DELETE_RULE, ''), COALESCE(r.UPDATE_RULE, '')
		 FROM information_schema.KEY_COLUMN_USAGE k
		 LEFT JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		   ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
		  AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
		 WHERE k.TABLE_SCHEMA = %s AND k.REFERENCED_TABLE_NAME IS NOT NULL
		 ORDER BY k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, dbLit))
	if err != nil {
		return nil, fmt.Errorf("read MySQL foreign keys: %w", err)
	}
	fkMap := map[string]*models.ForeignKey{}
	fkOrder := map[string][]string{}
	for _, row := range fkRes.Rows {
		if len(row) < 5 || row[0] == nil || row[1] == nil {
			continue
		}
		table, name := *row[0], *row[1]
		key := table + "\x00" + name
		fk, ok := fkMap[key]
		if !ok {
			fk = &models.ForeignKey{
				Name:     name,
				RefTable: stringOrEmpty(row[3]),
				OnDelete: stringOrEmpty(row[6]),
				OnUpdate: stringOrEmpty(row[7]),
			}
			fkMap[key] = fk
			fkOrder[table] = append(fkOrder[table], key)
		}
		if row[2] != nil {
			fk.Columns = append(fk.Columns, *row[2])
		}
		if row[4] != nil {
			fk.RefColumns = append(fk.RefColumns, *row[4])
		}
	}
	for i := range tables {
		for _, key := range fkOrder[tables[i].Name] {
			tables[i].ForeignKeys = append(tables[i].ForeignKeys, *fkMap[key])
		}
	}

	tables = filterRequested(tables, opts.OnlyTables)
	if opts.IncludeRows {
		var total int64
		for i := range tables {
			if err := loadRows(ctx, runner, &tables[i], opts.RowLimit, false); err != nil {
				// Permission denied on one table must not abort the snapshot;
				// record it and continue with structure only.
				tables[i].RowsTruncated = true
				snap.Partial = true
			}
			total += tables[i].RowCount
		}
		snap.TotalRows = total
	}
	sortTables(tables)
	snap.Tables = tables
	return snap, nil
}

func cellAt(row []*string, i int) *string {
	if i < 0 || i >= len(row) {
		return nil
	}
	return row[i]
}
