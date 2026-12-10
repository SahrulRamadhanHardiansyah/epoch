// Command erddump writes the ERD graph for a seeded snapshot as JSON so the
// frontend can be exercised in a plain browser harness. Temporary debug tool.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"epoch/internal/config"
	"epoch/internal/engine"
	"epoch/internal/store"
)

func main() {
	dbPath, err := config.DBPath()
	if err != nil {
		panic(err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		panic(err)
	}
	defer st.Close()

	conns, err := st.ListConnections()
	if err != nil {
		panic(err)
	}
	if len(conns) == 0 {
		panic("no connections")
	}
	conn := conns[0]
	snaps, err := st.ListSnapshots(conn.ID, "")
	if err != nil {
		panic(err)
	}
	if len(snaps) == 0 {
		panic("no snapshots")
	}
	eng := engine.New(st)
	graph, err := eng.GetERDData(context.Background(), conn.ID, snaps[len(snaps)-1].ID)
	if err != nil {
		panic(err)
	}
	out, err := json.Marshal(graph)
	if err != nil {
		panic(err)
	}
	path := os.Getenv("ERD_OUT")
	if path == "" {
		path = "erd.json"
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("wrote %s: %d tables, %d edges\n", path, len(graph.Tables), len(graph.Edges))
}
