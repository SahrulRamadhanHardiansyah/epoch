// Package db opens live database connections and introspects their structure
// and contents. Every engine is reduced to a Runner so the snapshot/diff/ERD
// engines stay dialect-agnostic.
package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"epoch/internal/models"
)

// ResultSet is a dialect-neutral query result. NULL is preserved as a nil.
type ResultSet struct {
	Columns []string
	Rows    [][]*string
}

// First returns the first row or nil.
func (r *ResultSet) First() []*string {
	if r == nil || len(r.Rows) == 0 {
		return nil
	}
	return r.Rows[0]
}

// Cell returns the value at row,col or nil when out of range.
func (r *ResultSet) Cell(row, col int) *string {
	first := r.First()
	if first == nil || col >= len(first) || len(r.Rows) <= row {
		return nil
	}
	return r.Rows[row][col]
}

// Runner is a live connection able to execute introspection SQL and stream rows.
type Runner interface {
	// Query runs a read-only statement and materialises the result.
	Query(ctx context.Context, query string) (*ResultSet, error)
	// QueryRows reads up to limit+1 rows of a table, returning whether the
	// result was truncated.
	QueryRows(ctx context.Context, table string, columns []string, limit int) ([]models.Row, bool, error)
	// Version returns the server version string.
	Version(ctx context.Context) (string, error)
	// Databases lists databases the user can see.
	Databases(ctx context.Context) ([]string, error)
	// Engine returns the dialect.
	Engine() models.Engine
	// Close releases the connection.
	Close() error
}

// Open connects to a tracked database using the decrypted password.
func Open(ctx context.Context, conn models.Connection, password string) (Runner, error) {
	switch conn.Engine {
	case models.EngineMySQL:
		if conn.SourceType == models.SourceDocker && conn.Port == 0 {
			return newMySQLExec(conn, password)
		}
		return openMySQL(ctx, conn, password)
	case models.EnginePostgres:
		if conn.SourceType == models.SourceDocker && conn.Port == 0 {
			return newPostgresExec(conn, password)
		}
		return openPostgres(ctx, conn, password)
	case models.EngineSQLite:
		return openSQLite(ctx, conn)
	default:
		return nil, fmt.Errorf("unsupported database engine %q", conn.Engine)
	}
}

// errNoDatabase is returned when a connection has no database selected.
var errNoDatabase = errors.New("no database selected")

// Ping verifies a connection and reports the version and latency.
func Ping(ctx context.Context, conn models.Connection, password string) (version string, latency time.Duration, err error) {
	start := time.Now()
	runner, err := Open(ctx, conn, password)
	if err != nil {
		return "", time.Since(start), err
	}
	defer runner.Close()
	if _, err := runner.Query(ctx, "SELECT 1"); err != nil {
		return "", time.Since(start), err
	}
	version, err = runner.Version(ctx)
	return version, time.Since(start), err
}

// ListDatabases returns the databases visible to the configured user.
func ListDatabases(ctx context.Context, conn models.Connection, password string) ([]string, error) {
	runner, err := Open(ctx, conn, password)
	if err != nil {
		return nil, err
	}
	defer runner.Close()
	return runner.Databases(ctx)
}

// ---------- shared helpers ----------

// formatValue renders a driver value as the canonical string used by diffs.
func formatValue(v any) *string {
	if v == nil {
		return nil
	}
	var s string
	switch value := v.(type) {
	case []byte:
		s = stringifyBytes(value)
	case string:
		s = value
	case time.Time:
		if value.Hour() == 0 && value.Minute() == 0 && value.Second() == 0 && value.Nanosecond() == 0 {
			s = value.Format("2006-01-02")
		} else {
			s = value.Format("2006-01-02 15:04:05.999999-07:00")
		}
	case bool:
		if value {
			s = "true"
		} else {
			s = "false"
		}
	case int64:
		s = strconv.FormatInt(value, 10)
	case int32:
		s = strconv.FormatInt(int64(value), 10)
	case int:
		s = strconv.Itoa(value)
	case uint64:
		s = strconv.FormatUint(value, 10)
	case float64:
		s = strconv.FormatFloat(value, 'g', -1, 64)
	case float32:
		s = strconv.FormatFloat(float64(value), 'g', -1, 32)
	default:
		s = fmt.Sprint(value)
	}
	return &s
}

// stringifyBytes keeps text readable; binary payloads become base64-ish markers
// so a diff never renders control characters.
func stringifyBytes(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) && isPrintable(b) {
		return string(b)
	}
	return "0x" + hexEncode(b)
}

func isPrintable(b []byte) bool {
	for _, c := range b {
		if c == '\n' || c == '\r' || c == '\t' {
			continue
		}
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

const hexDigits = "0123456789abcdef"

func hexEncode(b []byte) string {
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[i*2] = hexDigits[c>>4]
		out[i*2+1] = hexDigits[c&0x0f]
	}
	if len(out) > 256 {
		return string(out[:256]) + "…"
	}
	return string(out)
}

// quoteIdent quotes an identifier for MySQL/SQLite (backticks) or Postgres
// (double quotes).
func quoteIdent(engine models.Engine, ident string) string {
	if engine == models.EnginePostgres {
		return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(ident, "`", "``") + "`"
}

// quoteLiteral escapes a string literal for queries built without bind
// parameters (docker exec mode has no parameter channel).
func quoteLiteral(engine models.Engine, s string) string {
	if engine == models.EnginePostgres {
		escaped := strings.ReplaceAll(s, "'", "''")
		return "E'" + strings.ReplaceAll(escaped, `\`, `\\`) + "'"
	}
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, "'", "''")
	return "'" + escaped + "'"
}

// numericOrZero parses an int from a nullable cell.
func numericOrZero(v *string) int64 {
	if v == nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(*v), 10, 64)
	if err != nil {
		f, ferr := strconv.ParseFloat(*v, 64)
		if ferr != nil || math.IsNaN(f) {
			return 0
		}
		return int64(f)
	}
	return n
}

func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func boolFromCell(v *string) bool {
	if v == nil {
		return false
	}
	s := strings.ToLower(strings.TrimSpace(*v))
	return s == "1" || s == "t" || s == "true" || s == "yes" || s == "y"
}
