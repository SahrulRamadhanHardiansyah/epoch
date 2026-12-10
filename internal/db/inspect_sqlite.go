package db

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"epoch/internal/models"
)

func inspectSQLite(ctx context.Context, runner Runner, opts InspectOptions) (*models.SchemaSnapshot, error) {
	snap := &models.SchemaSnapshot{Engine: models.EngineSQLite}
	tableRes, err := runner.Query(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("read SQLite tables: %w", err)
	}
	tables := make([]models.Table, 0, len(tableRes.Rows))
	for _, row := range tableRes.Rows {
		if len(row) == 0 || row[0] == nil {
			continue
		}
		tables = append(tables, models.Table{Name: *row[0]})
	}

	for i := range tables {
		t := &tables[i]
		quoted := quoteIdent(models.EngineSQLite, t.Name)

		if countRes, err := runner.Query(ctx, "SELECT COUNT(*) FROM "+quoted); err == nil {
			t.RowCount = numericOrZero(countRes.Cell(0, 0))
			t.RowCountExact = true
		}

		colRes, err := runner.Query(ctx, "PRAGMA table_info("+quoted+")")
		if err != nil {
			return nil, fmt.Errorf("read SQLite columns for %s: %w", t.Name, err)
		}
		for _, row := range colRes.Rows {
			// cid, name, type, notnull, dflt_value, pk
			if len(row) < 6 || row[1] == nil {
				continue
			}
			declType := stringOrEmpty(row[2])
			if declType == "" {
				declType = "ANY"
			}
			t.Columns = append(t.Columns, models.Column{
				Name:         *row[1],
				DataType:     strings.ToUpper(declType),
				Nullable:     numericOrZero(row[3]) == 0,
				Default:      row[4],
				IsPrimaryKey: numericOrZero(row[5]) > 0,
				Ordinal:      int(numericOrZero(row[0])) + 1,
				Extra:        pkOrder(row[5]),
			})
		}
		sort.SliceStable(t.Columns, func(a, b int) bool { return t.Columns[a].Ordinal < t.Columns[b].Ordinal })

		idxRes, err := runner.Query(ctx, "PRAGMA index_list("+quoted+")")
		if err == nil {
			for _, row := range idxRes.Rows {
				// seq, name, unique, origin, partial
				if len(row) < 5 || row[1] == nil {
					continue
				}
				idx := models.Index{
					Name:    *row[1],
					Unique:  numericOrZero(row[2]) == 1,
					Primary: strings.EqualFold(stringOrEmpty(row[3]), "pk"),
					Method:  "btree",
				}
				infoRes, ierr := runner.Query(ctx, "PRAGMA index_info("+quoteIdent(models.EngineSQLite, idx.Name)+")")
				if ierr == nil {
					for _, info := range infoRes.Rows {
						// seqno, cid, name
						if len(info) >= 3 && info[2] != nil {
							idx.Columns = append(idx.Columns, *info[2])
						}
					}
				}
				if idx.Primary {
					for _, col := range idx.Columns {
						markPrimaryKey(t, col)
					}
				}
				t.Indexes = append(t.Indexes, idx)
			}
		}

		fkRes, err := runner.Query(ctx, "PRAGMA foreign_key_list("+quoted+")")
		if err == nil {
			seen := map[int]*models.ForeignKey{}
			var order []int
			for _, row := range fkRes.Rows {
				// id, seq, table, from, to, on_update, on_delete, match
				if len(row) < 7 || row[0] == nil {
					continue
				}
				id := int(numericOrZero(row[0]))
				fk, ok := seen[id]
				if !ok {
					fk = &models.ForeignKey{
						Name:     fmt.Sprintf("fk_%s_%d", t.Name, id),
						RefTable: stringOrEmpty(row[2]),
						OnUpdate: stringOrEmpty(row[5]),
						OnDelete: stringOrEmpty(row[6]),
					}
					seen[id] = fk
					order = append(order, id)
				}
				if row[3] != nil {
					fk.Columns = append(fk.Columns, *row[3])
				}
				if row[4] != nil {
					fk.RefColumns = append(fk.RefColumns, *row[4])
				}
			}
			sort.Ints(order)
			for _, id := range order {
				t.ForeignKeys = append(t.ForeignKeys, *seen[id])
			}
		}
	}

	tables = filterRequested(tables, opts.OnlyTables)
	if opts.IncludeRows {
		var total int64
		for i := range tables {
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

func pkOrder(v *string) string {
	if v == nil {
		return ""
	}
	return "pk" + stringOrEmpty(v)
}
