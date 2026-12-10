// Command seed populates an isolated EPOCH_DATA_DIR with a demo connection and
// snapshots so the UI can be exercised end-to-end without touching the user's
// real ~/.epoch store. Development tool, not shipped in the app.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"epoch/internal/config"
	"epoch/internal/engine"
	"epoch/internal/models"
	"epoch/internal/store"
)

func main() {
	if os.Getenv("EPOCH_DATA_DIR") == "" {
		fmt.Fprintln(os.Stderr, "EPOCH_DATA_DIR must be set")
		os.Exit(1)
	}

	dbPath, err := config.DBPath()
	must("resolve data dir", err)
	st, err := store.Open(dbPath)
	must("open store", err)
	defer st.Close()

	encrypted, err := config.Encrypt("root")
	must("encrypt password", err)

	cfg := models.ConnectionConfig{
		Name:            "inventaris_aset_db",
		Engine:          models.EngineMySQL,
		SourceType:      models.SourceDocker,
		Host:            "127.0.0.1",
		Port:            3307,
		Username:        "root",
		Database:        "inventaris_aset_db",
		DockerContainer: "mysql_db",
	}
	conn, err := st.SaveConnection(cfg, encrypted)
	must("save connection", err)
	if _, err := st.EnsureDefaultBranch(conn.ID); err != nil {
		must("ensure branch", err)
	}

	eng := engine.New(st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	first, err := eng.CreateSnapshot(ctx, conn.ID, "Before asset import")
	must("snapshot 1", err)
	fmt.Printf("snapshot %s: %d tables, %d rows\n", first.ShortID, first.TableCount, first.RowCount)

	time.Sleep(1500 * time.Millisecond)
	second, err := eng.CreateSnapshot(ctx, conn.ID, "After duplicate cleanup")
	must("snapshot 2", err)
	fmt.Printf("snapshot %s: %d tables, %d rows\n", second.ShortID, second.TableCount, second.RowCount)

	if _, err := st.CreateBranch(conn.ID, "experiment/reporting", first.ID); err != nil {
		must("create branch", err)
	}
	fmt.Println("seeded", dbPath)
}

func must(what string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", what, err)
		os.Exit(1)
	}
}
