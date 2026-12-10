package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"epoch/internal/executil"
	"epoch/internal/models"
)

// openPostgres connects over TCP using lib/pq.
func openPostgres(ctx context.Context, conn models.Connection, password string) (Runner, error) {
	sslmode := "disable"
	if conn.UseSSL {
		sslmode = "require"
	}
	hostPort := net.JoinHostPort(conn.Host, strconv.Itoa(conn.Port))
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(conn.Username, password),
		Host:     hostPort,
		Path:     "/" + conn.Database,
		RawQuery: "sslmode=" + sslmode + "&connect_timeout=6&application_name=epoch",
	}
	pool, err := sql.Open("postgres", u.String())
	if err != nil {
		return nil, fmt.Errorf("configure PostgreSQL connection: %w", err)
	}
	pool.SetMaxOpenConns(3)
	pool.SetMaxIdleConns(1)
	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		_ = pool.Close()
		return nil, friendlyNetworkError(err, conn)
	}
	return &sqlRunner{pool: pool, engine: models.EnginePostgres, conn: conn}, nil
}

// postgresExec wraps psql inside a container.
type postgresExec struct {
	container string
	user      string
	password  string
	database  string
}

func newPostgresExec(conn models.Connection, password string) (Runner, error) {
	if conn.DockerContainer == "" {
		return nil, errors.New("docker container is required for port-less connections")
	}
	return &postgresExec{
		container: conn.DockerContainer,
		user:      conn.Username,
		password:  password,
		database:  conn.Database,
	}, nil
}

func (p *postgresExec) Engine() models.Engine { return models.EnginePostgres }
func (p *postgresExec) Close() error          { return nil }

func (p *postgresExec) run(ctx context.Context, query string) (string, error) {
	db := p.database
	if db == "" {
		db = "postgres"
	}
	args := []string{"exec", "-e", "PGPASSWORD=" + p.password, p.container,
		"psql", "-U", p.user, "-d", db, "-At", "-v", "ON_ERROR_STOP=1",
		"-F", "\u241f", "-P", "null=\\N", "-c", query}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	res, err := executil.Run(cctx, "docker", args, nil, nil)
	if err != nil {
		return "", fmt.Errorf("docker exec psql: %s", executil.ErrorText(res, err))
	}
	return res.Stdout, nil
}

func (p *postgresExec) Query(ctx context.Context, query string) (*ResultSet, error) {
	out, err := p.run(ctx, query)
	if err != nil {
		return nil, err
	}
	rs := &ResultSet{}
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\u241f")
		row := make([]*string, len(fields))
		for i, f := range fields {
			if f == `\N` {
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

func (p *postgresExec) QueryRows(ctx context.Context, table string, columns []string, limit int) ([]models.Row, bool, error) {
	pairs := make([]string, 0, len(columns)*2)
	for _, c := range columns {
		pairs = append(pairs, quoteLiteral(models.EnginePostgres, c), quoteIdent(models.EnginePostgres, c))
	}
	query := fmt.Sprintf(`SELECT json_build_object(%s)::text FROM %s.%s LIMIT %d`,
		strings.Join(pairs, ", "), quoteIdent(models.EnginePostgres, "public"),
		quoteIdent(models.EnginePostgres, table), limit+1)
	out, err := p.run(ctx, query)
	if err != nil {
		return nil, false, err
	}
	rows := make([]models.Row, 0, 256)
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == `\N` {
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

func (p *postgresExec) Version(ctx context.Context) (string, error) {
	out, err := p.run(ctx, "SELECT version()")
	if err != nil {
		return "", err
	}
	return compactPGVersion(out), nil
}

func (p *postgresExec) Databases(ctx context.Context) ([]string, error) {
	out, err := p.run(ctx, "SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == `\N` {
			continue
		}
		names = append(names, line)
	}
	return names, nil
}

func compactPGVersion(raw string) string {
	v := strings.TrimSpace(raw)
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "postgresql ") {
		rest := v[len("PostgreSQL "):]
		if i := strings.IndexByte(rest, ' '); i > 0 {
			return rest[:i]
		}
		return rest
	}
	if i := strings.IndexByte(v, ' '); i > 0 && len(v[:i]) < 24 {
		return v[:i]
	}
	return v
}

// pgVersionSQL is used by the TCP runner (VERSION() is MySQL-specific).
const pgVersionSQL = "SELECT version()"
