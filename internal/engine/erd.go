package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"epoch/internal/db"
	"epoch/internal/models"
)

// GetERDData builds the entity-relationship graph for a snapshot or the live
// database (snapshotID "" or "LIVE").
func (e *Engine) GetERDData(ctx context.Context, connectionID, snapshotID string) (models.ERDGraph, error) {
	conn, err := e.store.GetConnection(connectionID)
	if err != nil {
		return models.ERDGraph{}, err
	}
	source := "Live database"
	var meta *models.SchemaSnapshot
	if snapshotID == "" || strings.EqualFold(snapshotID, "LIVE") {
		runner, err := e.openLive(ctx, conn)
		if err != nil {
			return models.ERDGraph{}, err
		}
		meta, err = db.Inspect(ctx, runner, conn.Database, db.InspectOptions{IncludeRows: false})
		_ = runner.Close()
		if err != nil {
			return models.ERDGraph{}, fmt.Errorf("read live database structure: %w", err)
		}
	} else {
		snap, err := e.store.GetSnapshot(snapshotID)
		if err != nil {
			return models.ERDGraph{}, err
		}
		if snap.ConnectionID != conn.ID {
			return models.ERDGraph{}, fmt.Errorf("snapshot belongs to a different connection")
		}
		meta, err = readMeta(snap.Meta)
		if err != nil {
			return models.ERDGraph{}, err
		}
		source = "Snapshot " + snap.ShortID
	}
	graph := BuildERD(meta, source)
	return graph, nil
}

// BuildERD converts a schema snapshot into nodes and foreign-key edges.
func BuildERD(snap *models.SchemaSnapshot, source string) models.ERDGraph {
	graph := models.ERDGraph{
		Database:    snap.Database,
		Source:      source,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Tables:      []models.ERDTable{},
		Edges:       []models.ERDEdge{},
		Isolated:    []string{},
	}
	tableIndex := make(map[string]*models.Table, len(snap.Tables))
	for i := range snap.Tables {
		tableIndex[snap.Tables[i].Name] = &snap.Tables[i]
	}

	for _, table := range snap.Tables {
		fkCols := map[string]bool{}
		for _, fk := range table.ForeignKeys {
			for _, col := range fk.Columns {
				fkCols[col] = true
			}
		}
		cols := make([]models.ERDColumn, 0, len(table.Columns))
		for _, col := range table.Columns {
			cols = append(cols, models.ERDColumn{
				Name:         col.Name,
				DataType:     col.DataType,
				IsPrimaryKey: col.IsPrimaryKey,
				IsForeignKey: fkCols[col.Name],
				Nullable:     col.Nullable,
			})
		}
		graph.Tables = append(graph.Tables, models.ERDTable{
			Name:        table.Name,
			RowCount:    table.RowCount,
			Columns:     cols,
			IsJoinTable: isJoinTable(table, fkCols),
		})
	}

	seenEdges := map[string]bool{}
	for _, table := range snap.Tables {
		for _, fk := range table.ForeignKeys {
			if _, ok := tableIndex[fk.RefTable]; !ok {
				continue
			}
			key := table.Name + "\x00" + fk.Name
			if seenEdges[key] {
				continue
			}
			seenEdges[key] = true
			graph.Edges = append(graph.Edges, models.ERDEdge{
				ID:           "fk:" + table.Name + ":" + fk.Name,
				Source:       table.Name,
				Target:       fk.RefTable,
				SourceColumn: strings.Join(fk.Columns, ","),
				TargetColumn: strings.Join(fk.RefColumns, ","),
				OnDelete:     fk.OnDelete,
			})
		}
	}
	sort.SliceStable(graph.Edges, func(i, j int) bool {
		return graph.Edges[i].ID < graph.Edges[j].ID
	})

	// Connected components drive the layout order and colour grouping.
	groups := components(graph)
	for i := range graph.Tables {
		graph.Tables[i].Group = groups[graph.Tables[i].Name]
	}
	for _, t := range graph.Tables {
		if !hasEdge(graph, t.Name) {
			graph.Isolated = append(graph.Isolated, t.Name)
		}
	}
	sort.Strings(graph.Isolated)
	return graph
}

// isJoinTable detects pure many-to-many link tables.
func isJoinTable(table models.Table, fkCols map[string]bool) bool {
	if len(table.Columns) < 2 {
		return false
	}
	fkCount := 0
	for _, col := range table.Columns {
		if fkCols[col.Name] {
			fkCount++
			continue
		}
		if !col.IsPrimaryKey {
			return false
		}
	}
	return fkCount >= 2
}

func hasEdge(graph models.ERDGraph, name string) bool {
	for _, e := range graph.Edges {
		if e.Source == name || e.Target == name {
			return true
		}
	}
	return false
}

// components assigns a group index to each table via BFS over FK edges.
func components(graph models.ERDGraph) map[string]int {
	adjacency := map[string][]string{}
	for _, edge := range graph.Edges {
		adjacency[edge.Source] = append(adjacency[edge.Source], edge.Target)
		adjacency[edge.Target] = append(adjacency[edge.Target], edge.Source)
	}
	out := make(map[string]int, len(graph.Tables))
	group := 0
	// Visit in a stable order so group numbers are deterministic.
	names := make([]string, 0, len(graph.Tables))
	for _, t := range graph.Tables {
		names = append(names, t.Name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, done := out[name]; done {
			continue
		}
		queue := []string{name}
		out[name] = group
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			for _, next := range adjacency[current] {
				if _, seen := out[next]; seen {
					continue
				}
				out[next] = group
				queue = append(queue, next)
			}
		}
		group++
	}
	return out
}
