package engine

import (
	"fmt"
	"sort"
	"strings"

	"epoch/internal/models"
)

// diffSchema compares table structure and returns only changed tables.
func diffSchema(base, target *models.SchemaSnapshot) (models.SchemaDiff, []string) {
	out := models.SchemaDiff{Tables: []models.TableDiff{}}
	var warnings []string
	baseTables := indexTables(base.Tables)
	targetTables := indexTables(target.Tables)

	names := make([]string, 0, len(targetTables)+len(baseTables))
	seen := map[string]bool{}
	for name := range baseTables {
		names = append(names, name)
		seen[name] = true
	}
	for name := range targetTables {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		baseTable, targetTable := baseTables[name], targetTables[name]
		switch {
		case baseTable == nil:
			out.Tables = append(out.Tables, models.TableDiff{
				Name:           name,
				Kind:           models.DiffAdded,
				Columns:        allColumns(targetTable, models.DiffAdded),
				IndexesAdded:   targetTable.Indexes,
				ForeignKeysAdded: targetTable.ForeignKeys,
				TargetRowCount: targetTable.RowCount,
			})
			out.TablesAdded++
		case targetTable == nil:
			out.Tables = append(out.Tables, models.TableDiff{
				Name:          name,
				Kind:          models.DiffRemoved,
				Columns:       allColumns(baseTable, models.DiffRemoved),
				IndexesRemoved: baseTable.Indexes,
				ForeignKeysRemoved: baseTable.ForeignKeys,
				BaseRowCount:  baseTable.RowCount,
			})
			out.TablesRemoved++
		default:
			diff := diffTableStructure(*baseTable, *targetTable)
			if len(diff.Columns) == 0 && len(diff.IndexesAdded) == 0 &&
				len(diff.IndexesRemoved) == 0 && len(diff.ForeignKeysAdded) == 0 &&
				len(diff.ForeignKeysRemoved) == 0 {
				continue
			}
			out.TablesModified++
			out.Tables = append(out.Tables, diff)
		}
	}
	if base.Partial || target.Partial {
		warnings = append(warnings, "Some tables could not be fully read; the comparison is partial.")
	}
	return out, warnings
}

func allColumns(table *models.Table, kind models.DiffKind) []models.ColumnDiff {
	out := make([]models.ColumnDiff, 0, len(table.Columns))
	for _, col := range table.Columns {
		c := col
		entry := models.ColumnDiff{Name: c.Name, Kind: kind, Changes: []string{}}
		if kind == models.DiffAdded {
			entry.Target = &c
		} else {
			entry.Base = &c
		}
		out = append(out, entry)
	}
	return out
}

// diffTableStructure compares columns, indexes and foreign keys of one table.
func diffTableStructure(base, target models.Table) models.TableDiff {
	diff := models.TableDiff{
		Name:           target.Name,
		Kind:           models.DiffSame,
		Columns:        []models.ColumnDiff{},
		IndexesAdded:   []models.Index{},
		IndexesRemoved: []models.Index{},
		ForeignKeysAdded:   []models.ForeignKey{},
		ForeignKeysRemoved: []models.ForeignKey{},
		BaseRowCount:   base.RowCount,
		TargetRowCount: target.RowCount,
	}
	baseCols := make(map[string]models.Column, len(base.Columns))
	for _, c := range base.Columns {
		baseCols[c.Name] = c
	}
	targetCols := make(map[string]models.Column, len(target.Columns))
	for _, c := range target.Columns {
		targetCols[c.Name] = c
	}

	var names []string
	seen := map[string]bool{}
	for name := range baseCols {
		names = append(names, name)
		seen[name] = true
	}
	for name := range targetCols {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		bc, hasBase := baseCols[name]
		tc, hasTarget := targetCols[name]
		switch {
		case !hasBase && hasTarget:
			c := tc
			diff.Columns = append(diff.Columns, models.ColumnDiff{
				Name:   name,
				Kind:   models.DiffAdded,
				Target: &c,
			})
		case hasBase && !hasTarget:
			c := bc
			diff.Columns = append(diff.Columns, models.ColumnDiff{
				Name:  name,
				Kind:  models.DiffRemoved,
				Base:  &c,
			})
		default:
			changes := columnChanges(bc, tc)
			if len(changes) == 0 {
				continue
			}
			b, t := bc, tc
			diff.Columns = append(diff.Columns, models.ColumnDiff{
				Name:    name,
				Kind:    models.DiffModified,
				Base:    &b,
				Target:  &t,
				Changes: changes,
			})
		}
	}

	baseIdx := make(map[string]models.Index, len(base.Indexes))
	for _, idx := range base.Indexes {
		baseIdx[idx.Name] = idx
	}
	targetIdx := make(map[string]models.Index, len(target.Indexes))
	for _, idx := range target.Indexes {
		targetIdx[idx.Name] = idx
	}
	for name, idx := range targetIdx {
		prev, ok := baseIdx[name]
		if !ok {
			diff.IndexesAdded = append(diff.IndexesAdded, idx)
			continue
		}
		if prev.Unique != idx.Unique || strings.Join(prev.Columns, ",") != strings.Join(idx.Columns, ",") {
			diff.IndexesRemoved = append(diff.IndexesRemoved, prev)
			diff.IndexesAdded = append(diff.IndexesAdded, idx)
		}
	}
	for name, idx := range baseIdx {
		if _, ok := targetIdx[name]; !ok {
			diff.IndexesRemoved = append(diff.IndexesRemoved, idx)
		}
	}
	sort.SliceStable(diff.IndexesAdded, func(i, j int) bool {
		return diff.IndexesAdded[i].Name < diff.IndexesAdded[j].Name
	})
	sort.SliceStable(diff.IndexesRemoved, func(i, j int) bool {
		return diff.IndexesRemoved[i].Name < diff.IndexesRemoved[j].Name
	})

	baseFK := make(map[string]models.ForeignKey, len(base.ForeignKeys))
	for _, fk := range base.ForeignKeys {
		baseFK[fk.Name] = fk
	}
	targetFK := make(map[string]models.ForeignKey, len(target.ForeignKeys))
	for _, fk := range target.ForeignKeys {
		targetFK[fk.Name] = fk
	}
	for name, fk := range targetFK {
		prev, ok := baseFK[name]
		if !ok {
			diff.ForeignKeysAdded = append(diff.ForeignKeysAdded, fk)
			continue
		}
		if prev.RefTable != fk.RefTable || strings.Join(prev.Columns, ",") != strings.Join(fk.Columns, ",") {
			diff.ForeignKeysRemoved = append(diff.ForeignKeysRemoved, prev)
			diff.ForeignKeysAdded = append(diff.ForeignKeysAdded, fk)
		}
	}
	for name, fk := range baseFK {
		if _, ok := targetFK[name]; !ok {
			diff.ForeignKeysRemoved = append(diff.ForeignKeysRemoved, fk)
		}
	}
	sort.SliceStable(diff.ForeignKeysAdded, func(i, j int) bool {
		return diff.ForeignKeysAdded[i].Name < diff.ForeignKeysAdded[j].Name
	})
	sort.SliceStable(diff.ForeignKeysRemoved, func(i, j int) bool {
		return diff.ForeignKeysRemoved[i].Name < diff.ForeignKeysRemoved[j].Name
	})

	if len(diff.Columns) > 0 || len(diff.IndexesAdded) > 0 || len(diff.IndexesRemoved) > 0 ||
		len(diff.ForeignKeysAdded) > 0 || len(diff.ForeignKeysRemoved) > 0 {
		diff.Kind = models.DiffModified
	}
	return diff
}

// columnChanges lists the human-readable differences between two columns.
func columnChanges(base, target models.Column) []string {
	var changes []string
	if base.DataType != target.DataType {
		changes = append(changes, fmt.Sprintf("type %s → %s", base.DataType, target.DataType))
	}
	if base.Nullable != target.Nullable {
		if target.Nullable {
			changes = append(changes, "nullable changed to YES")
		} else {
			changes = append(changes, "nullable changed to NO")
		}
	}
	if !sameCell(base.Default, target.Default) {
		changes = append(changes, fmt.Sprintf("default %s → %s", displayCell(base.Default), displayCell(target.Default)))
	}
	if base.IsPrimaryKey != target.IsPrimaryKey {
		if target.IsPrimaryKey {
			changes = append(changes, "part of primary key")
		} else {
			changes = append(changes, "removed from primary key")
		}
	}
	if base.Extra != target.Extra {
		changes = append(changes, fmt.Sprintf("extra %q → %q", base.Extra, target.Extra))
	}
	return changes
}

func sameCell(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func displayCell(cell *string) string {
	if cell == nil {
		return "NULL"
	}
	value := *cell
	if value == "" {
		return "''"
	}
	if len(value) > 40 {
		return "'" + value[:40] + "…'"
	}
	return "'" + value + "'"
}
