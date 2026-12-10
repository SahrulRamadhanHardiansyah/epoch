package engine

import (
	"sort"

	"epoch/internal/models"
)

// diffAddedTable treats every row of a new table as an addition.
func diffAddedTable(name string, table *models.Table) *models.TableDataDiff {
	if table == nil {
		return nil
	}
	out := &models.TableDataDiff{
		Table:        name,
		PrimaryKey:   table.PrimaryKey(),
		Added:        []models.RowDiff{},
		Removed:      []models.RowDiff{},
		Modified:     []models.RowDiff{},
		AddedCount:   int(table.RowCount),
		ComparedRows: len(table.Rows),
	}
	if len(table.Rows) > 0 {
		out.AddedCount = len(table.Rows)
	}
	for i, row := range table.Rows {
		if i >= maxDeltasPerTable {
			out.Truncated = true
			break
		}
		out.Added = append(out.Added, models.RowDiff{
			Kind: models.DiffAdded,
			Key:  identity(row, len(out.PrimaryKey) > 0),
			New:  row.Values,
		})
	}
	return out
}

// diffTableRows compares two versions of a table by primary key (or row hash).
func diffTableRows(base, target models.Table) *models.TableDataDiff {
	pk := base.PrimaryKey()
	if len(pk) == 0 {
		pk = target.PrimaryKey()
	}
	hasPK := len(pk) > 0
	if len(base.Rows) == 0 && len(target.Rows) == 0 && base.RowCount == 0 && target.RowCount == 0 {
		return nil
	}
	out := &models.TableDataDiff{
		Table:             base.Name,
		PrimaryKey:        pk,
		Added:             []models.RowDiff{},
		Removed:           []models.RowDiff{},
		Modified:          []models.RowDiff{},
		PrimaryKeyMissing: !hasPK,
		ComparedRows:      len(base.Rows) + len(target.Rows),
	}
	// When rows were not captured on either side there is nothing to compare;
	// the UI shows this as "structure only".
	if len(base.Rows) == 0 || len(target.Rows) == 0 {
		if base.RowCount > 0 || target.RowCount > 0 {
			out.Truncated = true
		}
		return out
	}

	baseRows := make(map[string]models.Row, len(base.Rows))
	for _, row := range base.Rows {
		baseRows[identity(row, hasPK)] = row
	}
	targetRows := make(map[string]models.Row, len(target.Rows))
	for _, row := range target.Rows {
		targetRows[identity(row, hasPK)] = row
	}

	var addedKeys, removedKeys, modifiedKeys []string
	for key, row := range targetRows {
		prev, ok := baseRows[key]
		if !ok {
			addedKeys = append(addedKeys, key)
			continue
		}
		if prev.Hash != row.Hash {
			modifiedKeys = append(modifiedKeys, key)
		}
	}
	for key := range baseRows {
		if _, ok := targetRows[key]; !ok {
			removedKeys = append(removedKeys, key)
		}
	}
	sort.Strings(addedKeys)
	sort.Strings(removedKeys)
	sort.Strings(modifiedKeys)

	out.AddedCount = len(addedKeys)
	out.RemovedCount = len(removedKeys)
	out.ModifiedCount = len(modifiedKeys)

	for _, key := range addedKeys {
		if len(out.Added) >= maxDeltasPerTable {
			out.Truncated = true
			break
		}
		out.Added = append(out.Added, models.RowDiff{
			Kind: models.DiffAdded,
			Key:  key,
			New:  targetRows[key].Values,
		})
	}
	for _, key := range removedKeys {
		if len(out.Removed) >= maxDeltasPerTable {
			out.Truncated = true
			break
		}
		out.Removed = append(out.Removed, models.RowDiff{
			Kind: models.DiffRemoved,
			Key:  key,
			Old:  baseRows[key].Values,
		})
	}
	for _, key := range modifiedKeys {
		if len(out.Modified) >= maxDeltasPerTable {
			out.Truncated = true
			break
		}
		before, after := baseRows[key], targetRows[key]
		out.Modified = append(out.Modified, models.RowDiff{
			Kind:      models.DiffModified,
			Key:       key,
			Old:       before.Values,
			New:       after.Values,
			Cells:     cellDiffs(base.Columns, target.Columns, before.Values, after.Values),
		})
	}
	if base.RowsTruncated || target.RowsTruncated {
		out.Truncated = true
	}
	return out
}

// identity prefers the primary key, falling back to the content hash.
func identity(row models.Row, hasPK bool) string {
	if hasPK && row.Key != "" {
		return row.Key
	}
	return "hash:" + row.Hash
}

// cellDiffs lists changed columns between two row versions.
func cellDiffs(baseCols, targetCols []models.Column, before, after map[string]*string) []models.CellDiff {
	names := make([]string, 0, len(baseCols)+len(targetCols))
	seen := map[string]bool{}
	for _, c := range baseCols {
		if !seen[c.Name] {
			names = append(names, c.Name)
			seen[c.Name] = true
		}
	}
	for _, c := range targetCols {
		if !seen[c.Name] {
			names = append(names, c.Name)
			seen[c.Name] = true
		}
	}
	sort.Strings(names)
	out := make([]models.CellDiff, 0, 4)
	for _, name := range names {
		oldVal, hasOld := before[name]
		newVal, hasNew := after[name]
		if !hasOld && !hasNew {
			continue
		}
		if sameCell(oldVal, newVal) {
			continue
		}
		out = append(out, models.CellDiff{Column: name, Old: oldVal, New: newVal})
	}
	return out
}
