package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"epoch/internal/executil"
	"epoch/internal/models"
)

// openMySQL connects over TCP using the go-sql-driver.
func openMySQL(ctx context.Context, conn models.Connection, password string) (Runner, error) {
	cfg := mysqldriver.NewConfig()
	cfg.User = conn.Username
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", conn.Host, conn.Port)
	cfg.DBName = conn.Database
	cfg.ParseTime = true
	cfg.Timeout = 6 * time.Second
	cfg.ReadTimeout = 15 * time.Minute
	cfg.WriteTimeout = 15 * time.Minute
	cfg.InterpolateParams = false
	cfg.MultiStatements = false
	cfg.AllowNativePasswords = true
	cfg.Loc = time.UTC
	if conn.UseSSL {
		cfg.TLSConfig = "skip-verify"
	}
	connector, err := mysqldriver.NewConnector(cfg)
	if err != nil {
		return nil, fmt.Errorf("configure MySQL connection: %w", err)
	}
	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(3)
	pool.SetMaxIdleConns(1)
	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		_ = pool.Close()
		return nil, friendlyNetworkError(err, conn)
	}
	return &sqlRunner{pool: pool, engine: models.EngineMySQL, conn: conn}, nil
}

// friendlyNetworkError turns driver noise into something actionable.
func friendlyNetworkError(err error, conn models.Connection) error {
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "access denied"):
		return fmt.Errorf("access denied for user %q — check the username and password", conn.Username)
	case strings.Contains(lower, "unknown database"):
		return fmt.Errorf("database %q does not exist on this server", conn.Database)
	case strings.Contains(lower, "connection refused"), strings.Contains(lower, "no connection could be made"):
		return fmt.Errorf("nothing is listening on %s — is the database running?", conn.Target())
	case strings.Contains(lower, "i/o timeout"), strings.Contains(lower, "deadline exceeded"):
		return fmt.Errorf("timed out connecting to %s — check host, port and firewall", conn.Target())
	case strings.Contains(lower, "tls"), strings.Contains(lower, "certificate"):
		return fmt.Errorf("TLS negotiation failed: %s", msg)
	case strings.Contains(lower, "password authentication failed"), strings.Contains(lower, "role"):
		return fmt.Errorf("authentication failed for user %q", conn.Username)
	}
	return err
}

// sqlRunner implements Runner for the database/sql drivers (MySQL + Postgres).
type sqlRunner struct {
	pool   *sql.DB
	engine models.Engine
	conn   models.Connection
}

func (r *sqlRunner) Engine() models.Engine { return r.engine }
func (r *sqlRunner) Close() error          { return r.pool.Close() }

func (r *sqlRunner) Query(ctx context.Context, query string) (*ResultSet, error) {
	rows, err := r.pool.QueryContext(ctx, query)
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

func (r *sqlRunner) QueryRows(ctx context.Context, table string, columns []string, limit int) ([]models.Row, bool, error) {
	if len(columns) == 0 {
		return nil, false, errors.New("table has no columns")
	}
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = quoteIdent(r.engine, c)
	}
	query := fmt.Sprintf("SELECT %s FROM %s LIMIT %d",
		strings.Join(quoted, ", "), quoteIdent(r.engine, table), limit+1)
	rows, err := r.pool.QueryContext(ctx, query)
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

func (r *sqlRunner) Version(ctx context.Context) (string, error) {
	query := "SELECT VERSION()"
	if r.engine == models.EnginePostgres {
		query = pgVersionSQL
	}
	res, err := r.Query(ctx, query)
	if err != nil {
		return "", err
	}
	if row := res.First(); len(row) > 0 && row[0] != nil {
		v := *row[0]
		if r.engine == models.EnginePostgres {
			return compactPGVersion(v), nil
		}
		// MariaDB reports "5.5.5-10.11.6-MariaDB"; trim that legacy prefix.
		if strings.HasPrefix(v, "5.5.5-") {
			v = strings.TrimPrefix(v, "5.5.5-")
		}
		return v, nil
	}
	return "", errors.New("server did not report a version")
}

func (r *sqlRunner) Databases(ctx context.Context) ([]string, error) {
	query := "SHOW DATABASES"
	if r.engine == models.EnginePostgres {
		query = "SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname"
	}
	res, err := r.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, row := range res.Rows {
		if len(row) == 0 || row[0] == nil {
			continue
		}
		name := *row[0]
		switch strings.ToLower(name) {
		case "information_schema", "performance_schema", "mysql", "sys", "template0", "template1":
			continue
		}
		out = append(out, name)
	}
	return out, nil
}

// ---------- docker exec mode (container without a published port) ----------

// mysqlExec talks to a container through `docker exec` so snapshots work even
// when the port is not published.
type mysqlExec struct {
	container string
	user      string
	password  string
	database  string
}

func newMySQLExec(conn models.Connection, password string) (Runner, error) {
	if conn.DockerContainer == "" {
		return nil, errors.New("docker container is required for port-less connections")
	}
	return &mysqlExec{
		container: conn.DockerContainer,
		user:      conn.Username,
		password:  password,
		database:  conn.Database,
	}, nil
}

func (m *mysqlExec) Engine() models.Engine { return models.EngineMySQL }
func (m *mysqlExec) Close() error          { return nil }

func (m *mysqlExec) run(ctx context.Context, extraArgs []string, query string) (string, error) {
	args := []string{"exec", "-e", "MYSQL_PWD=" + m.password, m.container, "mysql",
		"-u" + m.user, "-N", "-B", "--raw"}
	if m.database != "" {
		args = append(args, "-D", m.database)
	}
	args = append(args, extraArgs...)
	args = append(args, "-e", query)
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := executil.Run(cctx, "docker", args, nil, nil)
	if err != nil {
		return "", fmt.Errorf("docker exec mysql: %s", executil.ErrorText(res, err))
	}
	return res.Stdout, nil
}

func (m *mysqlExec) Query(ctx context.Context, query string) (*ResultSet, error) {
	out, err := m.run(ctx, nil, query)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	rs := &ResultSet{}
	for _, line := range lines {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		row := make([]*string, len(fields))
		for i, f := range fields {
			if f == "NULL" {
				continue
			}
			v := f
			row[i] = &v
		}
		rs.Rows = append(rs.Rows, row)
	}
	if len(rs.Rows) > 0 {
		rs.Columns = make([]string, len(rs.Rows[0]))
		for i := range rs.Columns {
			rs.Columns[i] = strconv.Itoa(i)
		}
	}
	return rs, nil
}

func (m *mysqlExec) QueryRows(ctx context.Context, table string, columns []string, limit int) ([]models.Row, bool, error) {
	pairs := make([]string, 0, len(columns)*2)
	for _, c := range columns {
		pairs = append(pairs, quoteLiteral(models.EngineMySQL, c), quoteIdent(models.EngineMySQL, c))
	}
	query := fmt.Sprintf("SELECT JSON_OBJECT(%s) FROM %s LIMIT %d",
		strings.Join(pairs, ", "), quoteIdent(models.EngineMySQL, table), limit+1)
	out, err := m.run(ctx, nil, query)
	if err != nil {
		return nil, false, err
	}
	rows := make([]models.Row, 0, 256)
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "NULL" {
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return nil, false, fmt.Errorf("decode row JSON: %w", err)
		}
		row := models.Row{Values: make(map[string]*string, len(columns))}
		for _, col := range columns {
			row.Values[col] = jsonValueToCell(raw[col])
		}
		rows = append(rows, row)
		if len(rows) > limit {
			return rows[:limit], true, nil
		}
	}
	return rows, false, nil
}

func (m *mysqlExec) Version(ctx context.Context) (string, error) {
	out, err := m.run(ctx, nil, "SELECT VERSION()")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (m *mysqlExec) Databases(ctx context.Context) ([]string, error) {
	out, err := m.run(ctx, nil, "SHOW DATABASES")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		switch strings.ToLower(line) {
		case "", "information_schema", "performance_schema", "mysql", "sys", "database":
			continue
		}
		names = append(names, line)
	}
	return names, nil
}

// jsonValueToCell converts a JSON value to the canonical string form.
func jsonValueToCell(raw json.RawMessage) *string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return &s
		}
	}
	s := string(raw)
	return &s
}
