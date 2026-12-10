package db

import (
	"context"
	"fmt"
	"strings"

	"epoch/internal/models"
)

func inspectPostgres(ctx context.Context, runner Runner, database string, opts InspectOptions) (*models.SchemaSnapshot, error) {
	snap := &models.SchemaSnapshot{Engine: models.EnginePostgres, Database: database}
	const schema = "public"

	tableRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = %s AND table_type = 'BASE TABLE'
		 ORDER BY table_name`, quoteLiteral(models.EnginePostgres, schema)))
	if err != nil {
		return nil, fmt.Errorf("read PostgreSQL tables: %w", err)
	}
	tables := make([]models.Table, 0, len(tableRes.Rows))
	for _, row := range tableRes.Rows {
		if len(row) == 0 || row[0] == nil {
			continue
		}
		tables = append(tables, models.Table{Name: *row[0]})
	}
	if len(tables) == 0 {
		snap.Tables = tables
		return snap, nil
	}
	index := make(map[string]*models.Table, len(tables))
	for i := range tables {
		index[tables[i].Name] = &tables[i]
	}

	colRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT c.table_name, c.column_name, c.data_type, c.is_nullable, c.column_default,
		        c.ordinal_position, c.character_maximum_length, c.numeric_precision,
		        c.numeric_scale, c.udt_name
		 FROM information_schema.columns c
		 WHERE c.table_schema = %s
		 ORDER BY c.table_name, c.ordinal_position`, quoteLiteral(models.EnginePostgres, schema)))
	if err != nil {
		return nil, fmt.Errorf("read PostgreSQL columns: %w", err)
	}
	for _, row := range colRes.Rows {
		if len(row) < 10 || row[0] == nil || row[1] == nil {
			continue
		}
		t, ok := index[*row[0]]
		if !ok {
			continue
		}
		t.Columns = append(t.Columns, models.Column{
			Name:     *row[1],
			DataType: pgTypeLabel(stringOrEmpty(row[2]), row[6], row[7], row[8], stringOrEmpty(row[9])),
			Nullable: strings.EqualFold(stringOrEmpty(row[3]), "YES"),
			Default:  row[4],
			Ordinal:  int(numericOrZero(row[5])),
		})
	}

	pkRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT tc.table_name, kcu.column_name, kcu.ordinal_position
		 FROM information_schema.table_constraints tc
		 JOIN information_schema.key_column_usage kcu
		   ON kcu.constraint_name = tc.constraint_name
		  AND kcu.constraint_schema = tc.constraint_schema
		  AND kcu.table_name = tc.table_name
		 WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = %s
		 ORDER BY tc.table_name, kcu.ordinal_position`, quoteLiteral(models.EnginePostgres, schema)))
	if err != nil {
		return nil, fmt.Errorf("read PostgreSQL primary keys: %w", err)
	}
	for _, row := range pkRes.Rows {
		if len(row) < 2 || row[0] == nil || row[1] == nil {
			continue
		}
		if t, ok := index[*row[0]]; ok {
			markPrimaryKey(t, *row[1])
		}
	}

	idxRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT t.relname AS table_name, i.relname AS index_name, ix.indisunique,
		        a.attname AS column_name, k.ord
		 FROM pg_index ix
		 JOIN pg_class i ON i.oid = ix.indexrelid
		 JOIN pg_class t ON t.oid = ix.indrelid
		 JOIN pg_namespace n ON n.oid = t.relnamespace
		 JOIN unnest(ix.indkey) WITH ORDINALITY AS k(attnum, ord) ON TRUE
		 LEFT JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum
		 WHERE n.nspname = %s AND t.relkind = 'r'
		 ORDER BY t.relname, i.relname, k.ord`, quoteLiteral(models.EnginePostgres, schema)))
	if err != nil {
		return nil, fmt.Errorf("read PostgreSQL indexes: %w", err)
	}
	type idxKey struct{ table, name string }
	idxMap := map[idxKey]*models.Index{}
	idxOrder := map[string][]idxKey{}
	for _, row := range idxRes.Rows {
		if len(row) < 4 || row[0] == nil || row[1] == nil {
			continue
		}
		key := idxKey{*row[0], *row[1]}
		entry, ok := idxMap[key]
		if !ok {
			entry = &models.Index{
				Name:    *row[1],
				Unique:  boolFromCell(row[2]),
				Primary: strings.HasSuffix(*row[1], "_pkey"),
				Method:  "btree",
			}
			idxMap[key] = entry
			idxOrder[key.table] = append(idxOrder[key.table], key)
		}
		if row[3] != nil {
			entry.Columns = append(entry.Columns, *row[3])
		}
	}
	for i := range tables {
		for _, key := range idxOrder[tables[i].Name] {
			tables[i].Indexes = append(tables[i].Indexes, *idxMap[key])
		}
	}

	fkRes, err := runner.Query(ctx, fmt.Sprintf(
		`SELECT con.conname, t.relname AS table_name, a.attname AS column_name,
		        rt.relname AS ref_table, ra.attname AS ref_column,
		        con.confdeltype, con.confupdtype
		 FROM pg_constraint con
		 JOIN pg_class t ON t.oid = con.conrelid
		 JOIN pg_class rt ON rt.oid = con.confrelid
		 JOIN pg_namespace n ON n.oid = t.relnamespace
		 JOIN unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord) ON TRUE
		 JOIN unnest(con.confkey) WITH ORDINALITY AS rk(attnum, ord) ON rk.ord = k.ord
		 JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum
		 JOIN pg_attribute ra ON ra.attrelid = rt.oid AND ra.attnum = rk.attnum
		 WHERE con.contype = 'f' AND n.nspname = %s
		 ORDER BY t.relname, con.conname, k.ord`, quoteLiteral(models.EnginePostgres, schema)))
	if err != nil {
		return nil, fmt.Errorf("read PostgreSQL foreign keys: %w", err)
	}
	fkMap := map[string]*models.ForeignKey{}
	fkOrder := map[string][]string{}
	for _, row := range fkRes.Rows {
		if len(row) < 5 || row[1] == nil || row[0] == nil {
			continue
		}
		table, name := *row[1], *row[0]
		key := table + "\x00" + name
		fk, ok := fkMap[key]
		if !ok {
			fk = &models.ForeignKey{
				Name:     name,
				RefTable: stringOrEmpty(row[3]),
				OnDelete: pgAction(stringOrEmpty(row[5])),
				OnUpdate: pgAction(stringOrEmpty(row[6])),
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
			// Get an exact count first for progress, then the rows.
			if res, err := runner.Query(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s.%s",
				quoteIdent(models.EnginePostgres, schema), quoteIdent(models.EnginePostgres, tables[i].Name))); err == nil {
				tables[i].RowCount = numericOrZero(res.Cell(0, 0))
				tables[i].RowCountExact = true
			}
			if err := loadRows(ctx, runner, &tables[i], opts.RowLimit, false); err != nil {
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

func markPrimaryKey(t *models.Table, column string) {
	for i := range t.Columns {
		if t.Columns[i].Name == column {
			t.Columns[i].IsPrimaryKey = true
			return
		}
	}
}

// pgTypeLabel renders a human type such as varchar(255) / numeric(10,2).
func pgTypeLabel(dataType string, charLen, precision, scale *string, udt string) string {
	switch strings.ToLower(dataType) {
	case "character varying", "varchar":
		if charLen != nil {
			return "varchar(" + *charLen + ")"
		}
		return "varchar"
	case "character":
		if charLen != nil {
			return "char(" + *charLen + ")"
		}
		return "char"
	case "numeric", "decimal":
		if precision != nil && scale != nil {
			return "numeric(" + *precision + "," + *scale + ")"
		}
		return "numeric"
	case "array":
		if udt != "" {
			return strings.TrimPrefix(udt, "_") + "[]"
		}
		return "array"
	case "user-defined":
		if udt != "" {
			return udt
		}
		return dataType
	}
	return dataType
}

// pgAction maps confdeltype/confupdtype codes to words.
func pgAction(code string) string {
	switch code {
	case "a":
		return "NO ACTION"
	case "r":
		return "RESTRICT"
	case "c":
		return "CASCADE"
	case "n":
		return "SET NULL"
	case "d":
		return "SET DEFAULT"
	}
	return ""
}
