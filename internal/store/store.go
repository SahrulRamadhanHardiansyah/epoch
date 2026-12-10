// Package store persists Epoch's own metadata (connections, branches,
// snapshots, settings) in a local SQLite database.
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"epoch/internal/models"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the internal metadata database.
type Store struct {
	db   *sql.DB
	path string
}

// Open opens (creating if needed) the metadata database at path and runs
// migrations.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(8000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open metadata database: %w", err)
	}
	// modernc's driver is safe with concurrent readers, but a single writer
	// keeps things predictable on Windows file locking.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open metadata database: %w", err)
	}
	s := &Store{db: db, path: path}
	if err := applyMigrations(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

// NewID returns a random 24-char hex identifier.
func NewID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// NewShortID returns a random 12-char hex identifier used for snapshot hashes.
func NewShortID() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())[:12]
	}
	return hex.EncodeToString(buf)
}

// Now returns the canonical RFC3339 timestamp used throughout the store.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }

func normalizeEngine(e models.Engine) models.Engine {
	switch strings.ToLower(string(e)) {
	case "mysql", "mariadb":
		return models.EngineMySQL
	case "postgres", "postgresql", "pg":
		return models.EnginePostgres
	case "sqlite", "sqlite3":
		return models.EngineSQLite
	}
	return e
}

const connectionColumns = `id, name, engine, source_type, host, port, username,
	db_name, docker_container, file_path, use_ssl, active_branch_id, created_at,
	CASE WHEN password_enc = '' THEN 0 ELSE 1 END`

// ListConnections returns every tracked connection, newest first.
func (s *Store) ListConnections() ([]models.Connection, error) {
	rows, err := s.db.Query(`SELECT ` + connectionColumns + ` FROM connections ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list connections: %w", err)
	}
	defer rows.Close()
	out := make([]models.Connection, 0, 8)
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetConnection returns one connection by id.
func (s *Store) GetConnection(id string) (models.Connection, error) {
	row := s.db.QueryRow(`SELECT `+connectionColumns+` FROM connections WHERE id = ?`, id)
	c, err := scanConnection(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Connection{}, fmt.Errorf("%w: connection %s", ErrNotFound, id)
	}
	return c, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConnection(sc scanner) (models.Connection, error) {
	var (
		c          models.Connection
		engine     string
		sourceType string
		useSSL     int
		hasPass    int
	)
	if err := sc.Scan(&c.ID, &c.Name, &engine, &sourceType, &c.Host, &c.Port,
		&c.Username, &c.Database, &c.DockerContainer, &c.FilePath, &useSSL,
		&c.ActiveBranchID, &c.CreatedAt, &hasPass); err != nil {
		return models.Connection{}, err
	}
	c.Engine = normalizeEngine(models.Engine(engine))
	c.SourceType = models.SourceType(sourceType)
	c.UseSSL = useSSL == 1
	c.HasPassword = hasPass == 1
	return c, nil
}

// Password returns the decrypted password for a connection.
func (s *Store) Password(connectionID string, decrypt func(string) (string, error)) (string, error) {
	var enc string
	err := s.db.QueryRow(`SELECT password_enc FROM connections WHERE id = ?`, connectionID).Scan(&enc)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: connection %s", ErrNotFound, connectionID)
	}
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return decrypt(enc)
}

// PasswordEnc returns the raw encrypted password blob (export/debug only).
func (s *Store) PasswordEnc(connectionID string) (string, error) {
	var enc string
	err := s.db.QueryRow(`SELECT password_enc FROM connections WHERE id = ?`, connectionID).Scan(&enc)
	if err != nil {
		return "", err
	}
	return enc, nil
}

// SaveConnection inserts or updates a connection. When passwordEnc is empty on
// update, the previous secret is preserved.
func (s *Store) SaveConnection(cfg models.ConnectionConfig, passwordEnc string) (models.Connection, error) {
	now := Now()
	engine := normalizeEngine(cfg.Engine)
	existing, err := s.GetConnection(cfg.ID)
	isNew := errors.Is(err, ErrNotFound)
	if err != nil && !isNew {
		return models.Connection{}, err
	}
	if cfg.ID == "" {
		cfg.ID = NewID()
		isNew = true
	}
	if isNew {
		_, err = s.db.Exec(`INSERT INTO connections
			(id, name, engine, source_type, host, port, username, password_enc,
			 db_name, docker_container, file_path, use_ssl, active_branch_id, created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			cfg.ID, strings.TrimSpace(cfg.Name), string(engine), string(cfg.SourceType),
			cfg.Host, cfg.Port, cfg.Username, passwordEnc, cfg.Database,
			cfg.DockerContainer, cfg.FilePath, boolInt(cfg.UseSSL), "", now)
	} else {
		active := existing.ActiveBranchID
		if passwordEnc == "" {
			passwordEnc, _ = s.PasswordEnc(cfg.ID)
		}
		_, err = s.db.Exec(`UPDATE connections SET
			name = ?, engine = ?, source_type = ?, host = ?, port = ?, username = ?,
			password_enc = ?, db_name = ?, docker_container = ?, file_path = ?,
			use_ssl = ?, active_branch_id = ?
			WHERE id = ?`,
			strings.TrimSpace(cfg.Name), string(engine), string(cfg.SourceType),
			cfg.Host, cfg.Port, cfg.Username, passwordEnc, cfg.Database,
			cfg.DockerContainer, cfg.FilePath, boolInt(cfg.UseSSL), active, cfg.ID)
	}
	if err != nil {
		return models.Connection{}, fmt.Errorf("save connection: %w", err)
	}
	return s.GetConnection(cfg.ID)
}

// DeleteConnection removes a connection and cascades branches/snapshots.
func (s *Store) DeleteConnection(id string) error {
	res, err := s.db.Exec(`DELETE FROM connections WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete connection: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: connection %s", ErrNotFound, id)
	}
	return nil
}

// CountConnections returns the number of tracked connections.
func (s *Store) CountConnections() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM connections`).Scan(&n)
	return n
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fileURL is used for sqlite DSNs elsewhere; kept here to avoid duplicate logic.
func fileURL(path string) string {
	return "file:" + url.PathEscape(filepath.ToSlash(path))
}
