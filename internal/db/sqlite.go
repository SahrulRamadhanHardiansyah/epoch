package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"epoch/internal/models"

	_ "modernc.org/sqlite"
)

// openSQLite opens a .db/.sqlite file with query-only enforcement.
func openSQLite(ctx context.Context, conn models.Connection) (Runner, error) {
	path := conn.FilePath
	if path == "" {
		// Legacy rows may store the path in host; be forgiving.
		path = conn.Host
	}
	if path == "" {
		return nil, errors.New("no SQLite file selected")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("SQLite file not found: %s", path)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder, not a SQLite file", path)
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(1)"
	pool, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open SQLite file: %w", err)
	}
	pool.SetMaxOpenConns(2)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("SQLite file could not be opened (is it locked or encrypted?): %v", err)
	}
	// Never write through this handle: snapshots use their own connection.
	if _, err := pool.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("enable SQLite query-only mode: %w", err)
	}
	return &sqliteRunner{pool: pool, path: path}, nil
}

type sqliteRunner struct {
	pool *sql.DB
	path string
}

func (s *sqliteRunner) Engine() models.Engine { return models.EngineSQLite }
func (s *sqliteRunner) Close() error          { return s.pool.Close() }

func (s *sqliteRunner) Query(ctx context.Context, query string) (*ResultSet, error) {
	rows, err := s.pool.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := &ResultSet{Columns: cols, Rows: make([][]*string, 0, 32)}
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]*string, len(cols))
		for i, v := range values {
			row[i] = formatValue(v)
		}
		out.Rows = append(out.Rows, row)
	}
	return out, rows.Err()
}

func (s *sqliteRunner) QueryRows(ctx context.Context, table string, columns []string, limit int) ([]models.Row, bool, error) {
	if len(columns) == 0 {
		return nil, false, errors.New("table has no columns")
	}
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = quoteIdent(models.EngineSQLite, c)
	}
	query := fmt.Sprintf("SELECT %s FROM %s LIMIT %d",
		strings.Join(quoted, ", "), quoteIdent(models.EngineSQLite, table), limit+1)
	rows, err := s.pool.QueryContext(ctx, query)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := make([]models.Row, 0, 256)
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, false, err
		}
		row := models.Row{Values: make(map[string]*string, len(columns))}
		for i, col := range columns {
			row.Values[col] = formatValue(values[i])
		}
		out = append(out, row)
		if len(out) > limit {
			return out[:limit], true, nil
		}
	}
	return out, false, rows.Err()
}

func (s *sqliteRunner) Version(ctx context.Context) (string, error) {
	res, err := s.Query(ctx, "SELECT sqlite_version()")
	if err != nil {
		return "", err
	}
	if row := res.First(); len(row) > 0 && row[0] != nil {
		return *row[0], nil
	}
	return "", errors.New("SQLite did not report a version")
}

func (s *sqliteRunner) Databases(ctx context.Context) ([]string, error) {
	return []string{filepath.Base(s.path)}, nil
}

// SQLiteFileInfo validates a dropped/picked file without tracking it.
func SQLiteFileInfo(path string) models.SQLiteFile {
	out := models.SQLiteFile{Path: path, Name: filepath.Base(path)}
	info, err := os.Stat(path)
	if err != nil {
		out.Error = "File cannot be read"
		return out
	}
	if info.IsDir() {
		out.Error = "That is a folder, not a database file"
		return out
	}
	out.SizeBytes = info.Size()
	head := make([]byte, 16)
	f, err := os.Open(path)
	if err != nil {
		out.Error = "File cannot be opened (permission denied?)"
		return out
	}
	defer f.Close()
	n, _ := f.Read(head)
	if n < 16 || string(head[:16]) != "SQLite format 3\x00" {
		out.Error = "Not a SQLite database (missing file header)"
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	pool, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(2000)")
	if err != nil {
		out.Error = "SQLite file could not be opened"
		return out
	}
	defer pool.Close()
	var count int
	err = pool.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&count)
	if err != nil {
		out.Error = "SQLite schema could not be read (file may be locked or encrypted)"
		return out
	}
	out.Valid = true
	out.TableCount = count
	return out
}
