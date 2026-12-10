package engine

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"epoch/internal/binarylocator"
	"epoch/internal/executil"
	"epoch/internal/models"

	_ "modernc.org/sqlite"
)

// dumpSpec describes how to produce a logical dump on stdout.
type dumpSpec struct {
	program string
	args    []string
	env     map[string]string
	// retryable flags are removed one at a time when the client rejects them.
	retryable map[string]bool
}

// dumpToFile streams a compressed dump into dest.
func (e *Engine) dumpToFile(ctx context.Context, conn models.Connection, password, dest string, timeout time.Duration) (int64, error) {
	if conn.Engine == models.EngineSQLite {
		return e.dumpSQLite(ctx, conn, dest)
	}
	spec, err := dumpSpecFor(conn, password)
	if err != nil {
		return 0, err
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, fmt.Errorf("create snapshot file: %w", err)
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}
	gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)

	args := append([]string{}, spec.args...)
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		res, runErr := e.runDump(cctx, spec.program, args, spec.env, gz)
		if runErr == nil {
			lastErr = nil
			break
		}
		lastErr = errors.New(executil.ErrorText(res, runErr))
		if stripped, ok := stripUnsupportedOption(args, spec.retryable, res.Stderr); ok {
			args = stripped
			continue
		}
		break
	}
	if err := gz.Close(); err != nil && lastErr == nil {
		lastErr = err
	}
	if lastErr != nil {
		cleanup()
		return 0, fmt.Errorf("dump failed: %w", lastErr)
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return 0, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return 0, fmt.Errorf("publish snapshot file: %w", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// runDump executes the dump program writing stdout into w.
func (e *Engine) runDump(ctx context.Context, program string, args []string, env map[string]string, w io.Writer) (executil.Result, error) {
	// docker exec commands are launched through the docker binary; everything
	// else resolves to an absolute path.
	if program == "docker" {
		return executil.Stream(ctx, "docker", args, env, nil, w)
	}
	return executil.Stream(ctx, program, args, env, nil, w)
}

// dumpSpecFor resolves the client binary and builds argv for the engine.
func dumpSpecFor(conn models.Connection, password string) (dumpSpec, error) {
	switch conn.Engine {
	case models.EngineMySQL:
		return mysqlDumpSpec(conn, password)
	case models.EnginePostgres:
		return postgresDumpSpec(conn, password)
	}
	return dumpSpec{}, fmt.Errorf("dumping %s is not supported", conn.Engine)
}

var mysqldumpRetryable = map[string]bool{
	"--set-gtid-purged=OFF": true,
	"--column-statistics=0": true,
	"--no-tablespaces":      true,
	"--events":              true,
	"--routines":            true,
	"--triggers":            true,
}

func mysqlDumpSpec(conn models.Connection, password string) (dumpSpec, error) {
	common := []string{
		"--single-transaction",
		"--quick",
		"--skip-lock-tables",
		"--default-character-set=utf8mb4",
		"--routines",
		"--triggers",
		"--events",
		"--hex-blob",
		"--set-gtid-purged=OFF",
		"--no-tablespaces",
	}
	if conn.SourceType == models.SourceDocker {
		if conn.DockerContainer == "" {
			return dumpSpec{}, errors.New("docker container name is missing")
		}
		args := []string{"exec", "-e", "MYSQL_PWD=" + password, conn.DockerContainer, "mysqldump"}
		args = append(args, "-u"+conn.Username)
		args = append(args, common...)
		args = append(args, conn.Database)
		return dumpSpec{program: "docker", args: args, retryable: mysqldumpRetryable}, nil
	}
	bin, ok := binarylocator.FindAny("mysqldump", "mariadb-dump")
	if !ok {
		return dumpSpec{}, errors.New("mysqldump was not found. Install the MySQL client tools, " +
			"or connect to a Docker container so Epoch can use docker exec")
	}
	args := []string{
		"--host=" + conn.Host,
		fmt.Sprintf("--port=%d", conn.Port),
		"--user=" + conn.Username,
		"--protocol=TCP",
		"--column-statistics=0",
	}
	args = append(args, common...)
	args = append(args, conn.Database)
	return dumpSpec{
		program:   bin.Path,
		args:      args,
		env:       map[string]string{"MYSQL_PWD": password},
		retryable: mysqldumpRetryable,
	}, nil
}

var pgDumpRetryable = map[string]bool{
	"--no-tablespaces": true,
}

func postgresDumpSpec(conn models.Connection, password string) (dumpSpec, error) {
	common := []string{
		"--no-owner",
		"--no-privileges",
		"--clean",
		"--if-exists",
		"--format=plain",
		"--encoding=UTF8",
	}
	if conn.SourceType == models.SourceDocker {
		if conn.DockerContainer == "" {
			return dumpSpec{}, errors.New("docker container name is missing")
		}
		args := []string{"exec", "-e", "PGPASSWORD=" + password, conn.DockerContainer, "pg_dump"}
		args = append(args, "-U", conn.Username, "-d", conn.Database)
		args = append(args, common...)
		return dumpSpec{program: "docker", args: args, retryable: pgDumpRetryable}, nil
	}
	bin, ok := binarylocator.Find("pg_dump")
	if !ok {
		return dumpSpec{}, errors.New("pg_dump was not found. Install PostgreSQL client tools, " +
			"or connect to a Docker container so Epoch can use docker exec")
	}
	args := []string{
		"--host=" + conn.Host,
		fmt.Sprintf("--port=%d", conn.Port),
		"--username=" + conn.Username,
		"--dbname=" + conn.Database,
	}
	args = append(args, common...)
	return dumpSpec{
		program:   bin,
		args:      args,
		env:       map[string]string{"PGPASSWORD": password},
		retryable: pgDumpRetryable,
	}, nil
}

// stripUnsupportedOption removes the first argv token whose flag name appears in
// the client's error text ("unknown option", "unrecognized", ...).
func stripUnsupportedOption(args []string, retryable map[string]bool, stderr string) ([]string, bool) {
	lower := strings.ToLower(stderr)
	if !strings.Contains(lower, "unknown") && !strings.Contains(lower, "unrecognized") &&
		!strings.Contains(lower, "invalid option") && !strings.Contains(lower, "not supported") {
		return nil, false
	}
	for i, arg := range args {
		flag := arg
		if eq := strings.IndexByte(flag, '='); eq >= 0 {
			flag = flag[:eq]
		}
		if !retryable[arg] && !retryable[flag] {
			continue
		}
		out := make([]string, 0, len(args)-1)
		out = append(out, args[:i]...)
		out = append(out, args[i+1:]...)
		return out, true
	}
	return nil, false
}

// dumpSQLite copies the database through VACUUM INTO for a consistent, compact
// payload, then gzips it.
func (e *Engine) dumpSQLite(ctx context.Context, conn models.Connection, dest string) (int64, error) {
	path := conn.FilePath
	if path == "" {
		path = conn.Host
	}
	if path == "" {
		return 0, errors.New("SQLite connection has no file path")
	}
	if _, err := os.Stat(path); err != nil {
		return 0, fmt.Errorf("SQLite file is missing: %w", err)
	}
	tmpDir, err := os.MkdirTemp(filepath.Dir(dest), "epoch-sqlite-")
	if err != nil {
		return 0, fmt.Errorf("prepare SQLite snapshot: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	vacuumed := filepath.Join(tmpDir, "snapshot.db")

	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(8000)"
	pool, err := sql.Open("sqlite", dsn)
	if err != nil {
		return 0, fmt.Errorf("open SQLite file: %w", err)
	}
	vacuumCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	query := "VACUUM INTO '" + strings.ReplaceAll(filepath.ToSlash(vacuumed), "'", "''") + "'"
	_, vacuumErr := pool.ExecContext(vacuumCtx, query)
	_ = pool.Close()
	if vacuumErr != nil {
		// A locked/active database may reject VACUUM INTO; fall back to copying
		// the main file plus a checkpoint attempt.
		if err := copySQLiteFallback(ctx, path, vacuumed); err != nil {
			return 0, fmt.Errorf("SQLite snapshot failed: %v", vacuumErr)
		}
	}

	src, err := os.Open(vacuumed)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if _, err := io.Copy(gz, src); err != nil {
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return 0, fmt.Errorf("compress SQLite snapshot: %w", err)
	}
	if err := gz.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return 0, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return 0, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// copySQLiteFallback checkpoints WAL and copies the main file.
func copySQLiteFallback(ctx context.Context, src, dst string) error {
	pool, err := sql.Open("sqlite", "file:"+filepath.ToSlash(src)+"?_pragma=busy_timeout(5000)")
	if err == nil {
		_, _ = pool.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
		_ = pool.Close()
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}
