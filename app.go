package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"epoch/internal/config"
	"epoch/internal/db"
	"epoch/internal/detector"
	"epoch/internal/engine"
	"epoch/internal/models"
	"epoch/internal/store"
)

// Version is stamped into the UI and the About panel.
const Version = "0.1.0"

// App is the Wails-bound application object.
type App struct {
	ctx context.Context

	mu      sync.RWMutex
	store   *store.Store
	engine  *engine.Engine
	health  map[string]models.Health
	ready   bool
	initErr string

	// runtimeReady is set only by the Wails startup hook. Emitting events with
	// any other context kills the process, so every emit goes through emit().
	runtimeReady bool
}

// emit publishes a Wails event when (and only when) a real runtime context is
// available. Tests and headless callers use the same bound methods safely.
func (a *App) emit(name string, data ...any) {
	a.mu.RLock()
	ok, ctx := a.runtimeReady, a.ctx
	a.mu.RUnlock()
	if !ok || ctx == nil {
		return
	}
	wailsruntime.EventsEmit(ctx, name, data...)
}

// NewApp builds an uninitialised app (the store opens on startup).
func NewApp() *App {
	return &App{health: make(map[string]models.Health)}
}

// startup is called by Wails once the window exists.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := a.initialise(); err != nil {
		a.mu.Lock()
		a.initErr = err.Error()
		a.mu.Unlock()
		_, _ = wailsruntime.MessageDialog(ctx, wailsruntime.MessageDialogOptions{
			Type:    wailsruntime.ErrorDialog,
			Title:   "Epoch could not start",
			Message: err.Error(),
		})
		return
	}
	wailsruntime.OnFileDrop(ctx, func(_, _ int, paths []string) {
		a.emit("files:dropped", paths)
	})
	a.mu.Lock()
	a.runtimeReady = true
	a.mu.Unlock()
	a.startTray()
	go a.healthLoop()
}

func (a *App) initialise() error {
	dbPath, err := config.DBPath()
	if err != nil {
		return err
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open Epoch's metadata database: %w", err)
	}
	a.mu.Lock()
	a.store = st
	a.engine = engine.New(st)
	a.ready = true
	a.mu.Unlock()
	return nil
}

// shutdown closes the metadata store cleanly.
func (a *App) shutdown(_ context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
		a.engine = nil
		a.ready = false
	}
}

func (a *App) ensureReady() error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !a.ready || a.store == nil || a.engine == nil {
		if a.initErr != "" {
			return errors.New(a.initErr)
		}
		return errors.New("Epoch is still starting up")
	}
	return nil
}

// healthLoop refreshes connection health every 20 seconds and emits events.
func (a *App) healthLoop() {
	// Let the window attach its event listeners first.
	time.Sleep(1200 * time.Millisecond)
	a.refreshAllHealth()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.refreshAllHealth()
		}
	}
}

func (a *App) refreshAllHealth() {
	if a.ensureReady() != nil {
		return
	}
	a.mu.RLock()
	st := a.store
	eng := a.engine
	a.mu.RUnlock()
	conns, err := st.ListConnections()
	if err != nil {
		return
	}
	for _, conn := range conns {
		ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
		health := eng.Health(ctx, conn)
		cancel()
		a.mu.Lock()
		a.health[conn.ID] = health
		a.mu.Unlock()
		a.emit("connection:health", health)
	}
}

// Where does the app live ----------------------------------------------------

// GetAppInfo reports version, paths and tooling.
func (a *App) GetAppInfo() (models.AppInfo, error) {
	if err := a.ensureReady(); err != nil {
		return models.AppInfo{}, err
	}
	root, err := config.RootDir()
	if err != nil {
		return models.AppInfo{}, err
	}
	snapDir, err := config.SnapshotsDir()
	if err != nil {
		return models.AppInfo{}, err
	}
	info := models.AppInfo{
		Version:      Version,
		DataDir:      root,
		SnapshotsDir: snapDir,
		OS:           runtime.GOOS + "/" + runtime.GOARCH,
		Tools:        detector.ToolInventory(a.ctx),
	}
	if v, err := detector.DockerAvailable(a.ctx); err == nil {
		info.DockerOK = true
		info.DockerVersion = v
	} else {
		info.DockerError = err.Error()
	}
	return info, nil
}

// Discovery ------------------------------------------------------------------

// DetectLocalDatabases scans Docker, loopback ports and installed stacks.
func (a *App) DetectLocalDatabases() (detector.ScanResult, error) {
	if err := a.ensureReady(); err != nil {
		return detector.ScanResult{}, err
	}
	conns, err := a.store.ListConnections()
	if err != nil {
		return detector.ScanResult{}, err
	}
	return detector.Scan(a.ctx, conns), nil
}

// InspectSQLiteFile validates a dropped or picked SQLite file.
func (a *App) InspectSQLiteFile(path string) (models.SQLiteFile, error) {
	if strings.TrimSpace(path) == "" {
		return models.SQLiteFile{}, errors.New("no file selected")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return models.SQLiteFile{}, err
	}
	return db.SQLiteFileInfo(abs), nil
}

// ChooseSQLiteFile opens the native file picker.
func (a *App) ChooseSQLiteFile() (models.SQLiteFile, error) {
	if a.ctx == nil {
		return models.SQLiteFile{}, errors.New("window is not ready yet")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Choose a SQLite database",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "SQLite databases (*.db, *.sqlite, *.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil {
		return models.SQLiteFile{}, err
	}
	if path == "" {
		return models.SQLiteFile{}, nil
	}
	return db.SQLiteFileInfo(path), nil
}

// Connections ----------------------------------------------------------------

// GetConnections lists tracked connections.
func (a *App) GetConnections() ([]models.Connection, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	conns, err := a.store.ListConnections()
	if err != nil {
		return nil, err
	}
	for i := range conns {
		if _, err := a.store.EnsureDefaultBranch(conns[i].ID); err == nil {
			if refreshed, err := a.store.GetConnection(conns[i].ID); err == nil {
				conns[i] = refreshed
			}
		}
	}
	return conns, nil
}

// TestConnection opens a connection and reports a useful message.
func (a *App) TestConnection(cfg models.ConnectionConfig) (models.TestConnectionResult, error) {
	if err := a.ensureReady(); err != nil {
		return models.TestConnectionResult{}, err
	}
	normalised, err := normaliseConfig(cfg)
	if err != nil {
		return models.TestConnectionResult{OK: false, Message: err.Error()}, nil
	}
	start := time.Now()
	runner, err := db.Open(a.ctx, connectionFromConfig(normalised), normalised.Password)
	if err != nil {
		return models.TestConnectionResult{OK: false, Message: err.Error(), LatencyMs: time.Since(start).Milliseconds()}, nil
	}
	defer runner.Close()
	if _, err := runner.Query(a.ctx, "SELECT 1"); err != nil {
		return models.TestConnectionResult{OK: false, Message: err.Error(), LatencyMs: time.Since(start).Milliseconds()}, nil
	}
	version, _ := runner.Version(a.ctx)
	databases, _ := runner.Databases(a.ctx)
	message := "Connected"
	if version != "" {
		message = "Connected · " + version
	}
	return models.TestConnectionResult{
		OK:        true,
		Message:   message,
		Version:   version,
		LatencyMs: time.Since(start).Milliseconds(),
		Databases: databases,
	}, nil
}

// SaveConnection inserts or updates a connection and verifies it first.
func (a *App) SaveConnection(cfg models.ConnectionConfig) (models.Connection, error) {
	if err := a.ensureReady(); err != nil {
		return models.Connection{}, err
	}
	normalised, err := normaliseConfig(cfg)
	if err != nil {
		return models.Connection{}, err
	}
	// Validate before persisting: a broken connection clutters the sidebar.
	test, err := a.TestConnection(normalised)
	if err != nil {
		return models.Connection{}, err
	}
	if !test.OK {
		return models.Connection{}, errors.New(test.Message)
	}
	encrypted := ""
	if normalised.Password != "" {
		encrypted, err = config.Encrypt(normalised.Password)
		if err != nil {
			return models.Connection{}, err
		}
	}
	conn, err := a.store.SaveConnection(normalised, encrypted)
	if err != nil {
		return models.Connection{}, err
	}
	if _, err := a.store.EnsureDefaultBranch(conn.ID); err != nil {
		return models.Connection{}, err
	}
	return a.store.GetConnection(conn.ID)
}

// DeleteConnection removes a connection and its snapshots.
func (a *App) DeleteConnection(connectionID string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	if err := a.engine.DeleteConnection(a.ctx, connectionID); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.health, connectionID)
	a.mu.Unlock()
	return nil
}

// GetConnectionHealth returns the cached health of a connection.
func (a *App) GetConnectionHealth(connectionID string) (models.Health, error) {
	if err := a.ensureReady(); err != nil {
		return models.Health{}, err
	}
	a.mu.RLock()
	health, ok := a.health[connectionID]
	a.mu.RUnlock()
	if !ok {
		conn, err := a.store.GetConnection(connectionID)
		if err != nil {
			return models.Health{}, err
		}
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()
		health = a.engine.Health(ctx, conn)
		a.mu.Lock()
		a.health[connectionID] = health
		a.mu.Unlock()
	}
	return health, nil
}

// RefreshHealth forces an immediate health probe.
func (a *App) RefreshHealth(connectionID string) (models.Health, error) {
	if err := a.ensureReady(); err != nil {
		return models.Health{}, err
	}
	conn, err := a.store.GetConnection(connectionID)
	if err != nil {
		return models.Health{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	health := a.engine.Health(ctx, conn)
	a.mu.Lock()
	a.health[connectionID] = health
	a.mu.Unlock()
	a.emit("connection:health", health)
	return health, nil
}

// Snapshots ------------------------------------------------------------------

// CreateSnapshot captures the live database on its active branch.
func (a *App) CreateSnapshot(connectionID, message string) (models.Snapshot, error) {
	if err := a.ensureReady(); err != nil {
		return models.Snapshot{}, err
	}
	return a.engine.CreateSnapshot(a.ctx, connectionID, message)
}

// GetSnapshots lists snapshots (all branches when branchID is empty).
func (a *App) GetSnapshots(connectionID, branchID string) ([]models.Snapshot, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	return a.engine.GetSnapshots(connectionID, branchID)
}

// RestoreSnapshot rolls a database back to a snapshot.
func (a *App) RestoreSnapshot(connectionID, snapshotID, confirmName string) (models.RestoreReport, error) {
	if err := a.ensureReady(); err != nil {
		return models.RestoreReport{}, err
	}
	return a.engine.RestoreSnapshot(a.ctx, connectionID, snapshotID, engine.RestoreOptions{ConfirmName: confirmName})
}

// DeleteSnapshot removes a non-head snapshot.
func (a *App) DeleteSnapshot(snapshotID string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	return a.engine.DeleteSnapshot(snapshotID)
}

// Branches -------------------------------------------------------------------

// GetBranches lists branches for a connection.
func (a *App) GetBranches(connectionID string) ([]models.Branch, error) {
	if err := a.ensureReady(); err != nil {
		return nil, err
	}
	return a.engine.GetBranches(connectionID)
}

// CreateBranch creates a branch from a snapshot.
func (a *App) CreateBranch(connectionID, name, fromSnapshotID string) (models.Branch, error) {
	if err := a.ensureReady(); err != nil {
		return models.Branch{}, err
	}
	return a.engine.CreateBranch(a.ctx, connectionID, name, fromSnapshotID)
}

// SwitchBranch restores the target branch's head into the live database.
func (a *App) SwitchBranch(connectionID, branchID string, saveCurrent bool, confirmName string) (models.BranchSwitchReport, error) {
	if err := a.ensureReady(); err != nil {
		return models.BranchSwitchReport{}, err
	}
	return a.engine.SwitchBranch(a.ctx, connectionID, branchID, engine.SwitchOptions{
		SaveCurrent: saveCurrent,
		ConfirmName: confirmName,
	})
}

// RenameBranch renames a branch.
func (a *App) RenameBranch(branchID, name string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	return a.engine.RenameBranch(branchID, name)
}

// DeleteBranch removes a branch that is not active.
func (a *App) DeleteBranch(branchID string) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	return a.engine.DeleteBranch(branchID)
}

// Diff & ERD -----------------------------------------------------------------

// CompareSnapshots diffs two snapshots, or a snapshot against "LIVE".
func (a *App) CompareSnapshots(connectionID, baseID, targetID string) (models.DiffResult, error) {
	if err := a.ensureReady(); err != nil {
		return models.DiffResult{}, err
	}
	return a.engine.CompareSnapshots(a.ctx, connectionID, baseID, targetID)
}

// GetERDData builds the ERD graph for a snapshot or "LIVE".
func (a *App) GetERDData(connectionID, snapshotID string) (models.ERDGraph, error) {
	if err := a.ensureReady(); err != nil {
		return models.ERDGraph{}, err
	}
	return a.engine.GetERDData(a.ctx, connectionID, snapshotID)
}

// Storage & settings ---------------------------------------------------------

// GetStorageStats reports disk usage.
func (a *App) GetStorageStats() (models.StorageStats, error) {
	if err := a.ensureReady(); err != nil {
		return models.StorageStats{}, err
	}
	return a.engine.Stats()
}

// GarbageCollect removes unreferenced snapshot files.
func (a *App) GarbageCollect() (models.CleanupReport, error) {
	if err := a.ensureReady(); err != nil {
		return models.CleanupReport{}, err
	}
	removed, freed, err := a.engine.GarbageCollect()
	if err != nil {
		return models.CleanupReport{}, err
	}
	return models.CleanupReport{
		RemovedFiles: removed,
		FreedBytes:   freed,
		Message:      fmt.Sprintf("Removed %d orphaned files", removed),
	}, nil
}

// PruneAutoBackups keeps the newest N automatic safety snapshots.
func (a *App) PruneAutoBackups(connectionID string, keep int) (models.CleanupReport, error) {
	if err := a.ensureReady(); err != nil {
		return models.CleanupReport{}, err
	}
	removed, freed, err := a.engine.PruneAutoBackups(a.ctx, connectionID, keep)
	if err != nil {
		return models.CleanupReport{}, err
	}
	return models.CleanupReport{
		RemovedRows: removed,
		FreedBytes:  freed,
		Message:     fmt.Sprintf("Pruned %d automatic backups", removed),
	}, nil
}

// GetSettings returns persisted preferences.
func (a *App) GetSettings() (models.Settings, error) {
	if err := a.ensureReady(); err != nil {
		return models.DefaultSettings(), err
	}
	return a.store.Settings()
}

// SaveSettings persists preferences.
func (a *App) SaveSettings(settings models.Settings) error {
	if err := a.ensureReady(); err != nil {
		return err
	}
	if settings.RowSnapshotLimit < 100 {
		settings.RowSnapshotLimit = 100
	}
	if settings.RowSnapshotLimit > 500000 {
		settings.RowSnapshotLimit = 500000
	}
	return a.store.SaveSettings(settings)
}

// RevealInFileManager opens the OS file browser at a path.
func (a *App) RevealInFileManager(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("nothing to reveal")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("path does not exist: %w", err)
	}
	switch runtime.GOOS {
	case "windows":
		if info.IsDir() {
			return exec.Command("explorer", path).Start()
		}
		return exec.Command("explorer", "/select,", path).Start()
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	default:
		dir := path
		if !info.IsDir() {
			dir = filepath.Dir(path)
		}
		return exec.Command("xdg-open", dir).Start()
	}
}

// Helpers --------------------------------------------------------------------

// normaliseConfig trims and validates a connection payload.
func normaliseConfig(cfg models.ConnectionConfig) (models.ConnectionConfig, error) {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Host = strings.TrimSpace(cfg.Host)
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.Database = strings.TrimSpace(cfg.Database)
	cfg.DockerContainer = strings.TrimSpace(cfg.DockerContainer)
	cfg.FilePath = strings.TrimSpace(cfg.FilePath)
	if cfg.Name == "" {
		if cfg.Database != "" {
			cfg.Name = cfg.Database
		} else if cfg.Engine == models.EngineSQLite {
			cfg.Name = filepath.Base(cfg.FilePath)
		} else {
			return cfg, errors.New("give this connection a name")
		}
	}
	if !cfg.Engine.Valid() {
		return cfg, errors.New("choose a supported database engine")
	}
	switch cfg.SourceType {
	case models.SourceDocker, models.SourceLocal, models.SourceRemote:
	default:
		return cfg, errors.New("choose a connection type")
	}
	if cfg.Engine == models.EngineSQLite {
		if cfg.FilePath == "" {
			return cfg, errors.New("choose a SQLite file")
		}
		abs, err := filepath.Abs(cfg.FilePath)
		if err != nil {
			return cfg, err
		}
		cfg.FilePath = abs
		cfg.SourceType = models.SourceLocal
		cfg.Database = filepath.Base(abs)
		return cfg, nil
	}
	if cfg.SourceType == models.SourceDocker {
		if cfg.DockerContainer == "" {
			return cfg, errors.New("docker container name is required")
		}
		cfg.Host = "127.0.0.1"
	} else {
		if cfg.Host == "" {
			cfg.Host = "127.0.0.1"
		}
	}
	if cfg.Port <= 0 {
		if cfg.Engine == models.EngineMySQL {
			cfg.Port = 3306
		} else {
			cfg.Port = 5432
		}
	}
	if cfg.Port > 65535 {
		return cfg, errors.New("port must be between 1 and 65535")
	}
	if cfg.Username == "" {
		if cfg.Engine == models.EnginePostgres {
			cfg.Username = "postgres"
		} else {
			cfg.Username = "root"
		}
	}
	return cfg, nil
}

// connectionFromConfig converts a validated config into a connection DTO usable
// by the db package before it has been persisted.
func connectionFromConfig(cfg models.ConnectionConfig) models.Connection {
	return models.Connection{
		ID:              cfg.ID,
		Name:            cfg.Name,
		Engine:          cfg.Engine,
		SourceType:      cfg.SourceType,
		Host:            cfg.Host,
		Port:            cfg.Port,
		Username:        cfg.Username,
		Database:        cfg.Database,
		DockerContainer: cfg.DockerContainer,
		FilePath:        cfg.FilePath,
		UseSSL:          cfg.UseSSL,
	}
}
