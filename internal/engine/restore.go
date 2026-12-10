package engine

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"epoch/internal/binarylocator"
	"epoch/internal/db"
	"epoch/internal/executil"
	"epoch/internal/models"
)

// RestoreOptions controls rollback behaviour.
type RestoreOptions struct {
	// ConfirmName must equal the database name for remote connections.
	ConfirmName string
	// SkipSafetyBackup disables the automatic pre-restore snapshot. The UI only
	// uses this for branch switches that already verified the live state.
	SkipSafetyBackup bool
}

// RestoreSnapshot reverts a live database to a stored snapshot. A hidden
// safety snapshot is captured first unless the caller opts out.
func (e *Engine) RestoreSnapshot(ctx context.Context, connectionID, snapshotID string, opts RestoreOptions) (models.RestoreReport, error) {
	conn, err := e.store.GetConnection(connectionID)
	if err != nil {
		return models.RestoreReport{}, err
	}
	if err := requireRemoteConfirmation(conn, opts.ConfirmName); err != nil {
		return models.RestoreReport{}, err
	}
	snap, err := e.store.GetSnapshot(snapshotID)
	if err != nil {
		return models.RestoreReport{}, err
	}
	if snap.ConnectionID != conn.ID {
		return models.RestoreReport{}, errors.New("snapshot belongs to a different connection")
	}
	lock := e.connectionLock(conn.ID)
	lock.Lock()
	defer lock.Unlock()
	return e.restoreLocked(ctx, conn, snap, opts)
}

// restoreLocked performs the restore while the connection lock is held.
func (e *Engine) restoreLocked(ctx context.Context, conn models.Connection, snap models.Snapshot, opts RestoreOptions) (models.RestoreReport, error) {
	start := time.Now()
	report := models.RestoreReport{SnapshotID: snap.ID, ConnectionID: conn.ID}

	if !opts.SkipSafetyBackup {
		backup, err := e.createSnapshotLocked(ctx, conn, SnapshotOptions{
			Message:    "auto-backup-before-restore",
			BranchID:   conn.ActiveBranchID,
			AutoBackup: true,
		})
		if err != nil {
			return report, fmt.Errorf("create safety backup before restore: %w", err)
		}
		report.BackupSnapshot = backup.ID
	}

	password, err := e.password(conn.ID)
	if err != nil {
		return report, err
	}
	if err := e.restorePayload(ctx, conn, password, snap); err != nil {
		return report, err
	}

	// Verify the result instead of trusting the client's exit code.
	runner, err := db.Open(ctx, conn, password)
	if err != nil {
		return report, fmt.Errorf("restore finished but the database could not be reopened: %w", err)
	}
	tables, rows, countErr := countLive(ctx, runner, conn.Database)
	_ = runner.Close()
	if countErr != nil {
		return report, fmt.Errorf("restore finished but verification failed: %w", countErr)
	}
	report.Tables = tables
	report.Rows = rows
	report.DurationMs = time.Since(start).Milliseconds()
	expected := -1
	if meta, err := readMeta(snap.Meta); err == nil {
		expected = len(meta.Tables)
	}
	report.Verified = expected < 0 || tables == expected
	if report.Verified {
		report.Message = fmt.Sprintf("Restored %d tables · %d rows", tables, rows)
	} else {
		report.Message = fmt.Sprintf("Restore finished, but the database has %d tables while the snapshot recorded %d", tables, expected)
	}
	return report, nil
}

// restorePayload dispatches to the engine-specific restore routine.
func (e *Engine) restorePayload(ctx context.Context, conn models.Connection, password string, snap models.Snapshot) error {
	if conn.Engine == models.EngineSQLite {
		return restoreSQLite(ctx, conn, snap)
	}
	return restoreSQL(ctx, conn, password, snap)
}

// restoreSQL pipes a compressed logical dump through the native client.
func restoreSQL(ctx context.Context, conn models.Connection, password string, snap models.Snapshot) error {
	file, err := os.Open(snap.File)
	if err != nil {
		return fmt.Errorf("snapshot payload is missing: %w", err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("snapshot payload is corrupted: %w", err)
	}
	defer gz.Close()

	prefix, err := restorePrefix(ctx, conn, password)
	if err != nil {
		return err
	}

	var (
		program string
		args    []string
		env     map[string]string
	)
	switch conn.Engine {
	case models.EngineMySQL:
		if conn.SourceType == models.SourceDocker {
			program = "docker"
			args = []string{"exec", "-i", "-e", "MYSQL_PWD=" + password, conn.DockerContainer,
				"mysql", "-u" + conn.Username, "--default-character-set=utf8mb4"}
			if conn.Database != "" {
				args = append(args, "-D", conn.Database)
			}
		} else {
			bin, ok := binarylocator.FindAny("mysql", "mariadb")
			if !ok {
				return errors.New("the mysql client was not found; install MySQL client tools or use a Docker connection")
			}
			program = bin.Path
			args = []string{
				"--host=" + conn.Host,
				fmt.Sprintf("--port=%d", conn.Port),
				"--user=" + conn.Username,
				"--protocol=TCP",
				"--default-character-set=utf8mb4",
				conn.Database,
			}
			env = map[string]string{"MYSQL_PWD": password}
		}
	case models.EnginePostgres:
		if conn.SourceType == models.SourceDocker {
			program = "docker"
			args = []string{"exec", "-i", "-e", "PGPASSWORD=" + password, conn.DockerContainer,
				"psql", "-U", conn.Username, "-d", conn.Database, "-v", "ON_ERROR_STOP=1",
				"-q", "--no-psqlrc", "-P", "pager=off"}
		} else {
			bin, ok := binarylocator.Find("psql")
			if !ok {
				return errors.New("psql was not found; install PostgreSQL client tools or use a Docker connection")
			}
			program = bin
			args = []string{
				"--host=" + conn.Host,
				fmt.Sprintf("--port=%d", conn.Port),
				"--username=" + conn.Username,
				"--dbname=" + conn.Database,
				"-v", "ON_ERROR_STOP=1",
				"-q", "--no-psqlrc",
				"-P", "pager=off",
			}
			env = map[string]string{"PGPASSWORD": password}
		}
	default:
		return fmt.Errorf("restoring %s is not supported", conn.Engine)
	}

	stdin := io.MultiReader(strings.NewReader(prefix), gz, strings.NewReader(restoreSuffix(conn.Engine)))
	restoreCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	res, runErr := executil.Stream(restoreCtx, program, args, env, stdin, io.Discard)
	if runErr != nil {
		return fmt.Errorf("restore failed: %s", executil.ErrorText(res, runErr))
	}
	if warning := strings.TrimSpace(res.Stderr); warning != "" && len(warning) > 0 {
		// psql prints NOTICE/WARNING lines on success; keep them out of the UI
		// unless they indicate a real problem.
		lower := strings.ToLower(warning)
		if strings.Contains(lower, "error") && !strings.Contains(lower, "notice") {
			return fmt.Errorf("restore reported errors: %s", truncate(warning, 600))
		}
	}
	return nil
}

// restorePrefix drops existing tables (MySQL) so the snapshot is authoritative.
func restorePrefix(ctx context.Context, conn models.Connection, password string) (string, error) {
	if conn.Engine != models.EngineMySQL {
		return "SET client_min_messages = warning;\n", nil
	}
	runner, err := db.Open(ctx, conn, password)
	if err != nil {
		return "", err
	}
	defer runner.Close()
	res, err := runner.Query(ctx, "SELECT TABLE_NAME FROM information_schema.TABLES "+
		"WHERE TABLE_SCHEMA = "+quoteSQL(conn.Database)+" AND TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME")
	if err != nil {
		return "", fmt.Errorf("list existing tables before restore: %w", err)
	}
	var names []string
	for _, row := range res.Rows {
		if len(row) > 0 && row[0] != nil {
			names = append(names, *row[0])
		}
	}
	var sb strings.Builder
	sb.WriteString("SET FOREIGN_KEY_CHECKS = 0;\n")
	sb.WriteString("SET UNIQUE_CHECKS = 0;\n")
	sb.WriteString("SET SQL_MODE = 'NO_AUTO_VALUE_ON_ZERO';\n")
	for start := 0; start < len(names); start += 100 {
		end := start + 100
		if end > len(names) {
			end = len(names)
		}
		quoted := make([]string, 0, end-start)
		for _, name := range names[start:end] {
			quoted = append(quoted, "`"+strings.ReplaceAll(name, "`", "``")+"`")
		}
		sb.WriteString("DROP TABLE IF EXISTS ")
		sb.WriteString(strings.Join(quoted, ", "))
		sb.WriteString(";\n")
	}
	sb.WriteString("SET FOREIGN_KEY_CHECKS = 1;\n")
	return sb.String(), nil
}

func restoreSuffix(engine models.Engine) string {
	if engine == models.EngineMySQL {
		return "\nSET FOREIGN_KEY_CHECKS = 1;\n"
	}
	return ""
}

func quoteSQL(value string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), "'", "''") + "'"
}

// restoreSQLite atomically replaces the database file.
func restoreSQLite(ctx context.Context, conn models.Connection, snap models.Snapshot) error {
	target := conn.FilePath
	if target == "" {
		target = conn.Host
	}
	if target == "" {
		return errors.New("SQLite connection has no file path")
	}
	src, err := os.Open(snap.File)
	if err != nil {
		return fmt.Errorf("snapshot payload is missing: %w", err)
	}
	defer src.Close()
	gz, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("snapshot payload is corrupted: %w", err)
	}
	defer gz.Close()

	dir := filepath.Dir(target)
	tmpFile, err := os.CreateTemp(dir, ".epoch-restore-*.db")
	if err != nil {
		return fmt.Errorf("create temporary restore file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := io.Copy(tmpFile, gz); err != nil {
		cleanup()
		return fmt.Errorf("decompress snapshot: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		cleanup()
		return err
	}

	header := make([]byte, 16)
	check, err := os.Open(tmpPath)
	if err != nil {
		cleanup()
		return err
	}
	n, _ := check.Read(header)
	_ = check.Close()
	if n < 16 || string(header) != "SQLite format 3\x00" {
		cleanup()
		return errors.New("snapshot does not contain a valid SQLite database")
	}

	// Stale WAL sidecars would corrupt the restored database.
	for _, sidecar := range []string{target + "-wal", target + "-shm"} {
		_ = os.Remove(sidecar)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Rename(tmpPath, target+".epoch-new")
		cleanup()
		return fmt.Errorf("could not replace %s — close the application using it and retry: %w",
			filepath.Base(target), err)
	}
	return nil
}

// countLive returns exact table and row counts after a restore.
func countLive(ctx context.Context, runner db.Runner, database string) (tables int, rows int64, err error) {
	snap, err := db.Inspect(ctx, runner, database, db.InspectOptions{IncludeRows: false})
	if err != nil {
		return 0, 0, err
	}
	tables = len(snap.Tables)
	for _, table := range snap.Tables {
		quoted := quoteSQLIdent(runner.Engine(), table.Name)
		res, qerr := runner.Query(ctx, "SELECT COUNT(*) FROM "+quoted)
		if qerr != nil {
			continue
		}
		rows += numericCell(res.Cell(0, 0))
	}
	return tables, rows, nil
}

func quoteSQLIdent(engine models.Engine, name string) string {
	if engine == models.EnginePostgres {
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func numericCell(cell *string) int64 {
	if cell == nil {
		return 0
	}
	var n int64
	_, _ = fmt.Sscanf(strings.TrimSpace(*cell), "%d", &n)
	return n
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
