// Command dumpfixtures runs Epoch's own engine against a throwaway EPOCH_DATA_DIR
// and writes the exact JSON payloads the React UI receives from Wails (snapshots,
// branches, diff, ERD, storage). Screenshots and harness runs then render real
// engine output — the same data the live app binds — with no guessing about
// DTO shapes. Development tool, never shipped.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"epoch/internal/engine"
	"epoch/internal/models"
	"epoch/internal/store"
)

func main() {
	root := os.Getenv("EPOCH_DATA_DIR")
	out := os.Getenv("FIXTURE_OUT")
	if root == "" || out == "" {
		fatal("EPOCH_DATA_DIR and FIXTURE_OUT must be set")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		fatal("create fixture dir: " + err.Error())
	}
	st, err := store.Open(filepath.Join(root, "epoch.db"))
	must("open store", err)
	defer st.Close()
	eng := engine.New(st)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	conns, err := st.ListConnections()
	must("list connections", err)
	if len(conns) == 0 {
		fatal("no connections in this EPOCH_DATA_DIR")
	}
	conn := conns[0]
	snaps, err := eng.GetSnapshots(conn.ID, "")
	must("snapshots", err)
	branches, err := eng.GetBranches(conn.ID)
	must("branches", err)
	health := eng.Health(ctx, conn)
	stats, err := eng.Stats()
	must("stats", err)
	settings, err := st.Settings()
	must("settings", err)
	info := models.AppInfo{
		Version:      "0.1.0",
		DataDir:      root,
		SnapshotsDir: filepath.Join(root, "snapshots"),
		OS:           "windows/amd64",
	}

	write(out, "connections.json", conns)
	write(out, "snapshots.json", snaps)
	write(out, "branches.json", branches)
	write(out, "health.json", health)
	write(out, "storage.json", stats)
	write(out, "settings.json", settings)
	write(out, "appinfo.json", info)

	if len(snaps) >= 2 {
		base, target := snaps[1], snaps[0]
		diff, err := eng.CompareSnapshots(ctx, conn.ID, base.ID, target.ID)
		must("diff", err)
		write(out, "diff.json", diff)
		fmt.Printf("diff: %s -> %s\n", base.ShortID, target.ShortID)
	}
	erd, err := eng.GetERDData(ctx, conn.ID, snaps[0].ID)
	must("erd", err)
	write(out, "erd.json", erd)
	fmt.Printf("wrote fixtures to %s (%d snapshots, %d tables)\n", out, len(snaps), len(erd.Tables))
}

func write(dir, name string, value any) {
	payload, err := json.MarshalIndent(value, "", "  ")
	must("encode "+name, err)
	must("write "+name, os.WriteFile(filepath.Join(dir, name), payload, 0o644))
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func must(what string, err error) {
	if err != nil {
		fatal(what + ": " + err.Error())
	}
}
