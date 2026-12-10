// Package models holds the data-transfer objects shared between the Go engine
// and the React frontend. Every type here is JSON-tagged because Wails marshals
// these structs directly into the WebView bridge.
package models

// Engine identifies the database dialect Epoch talks to.
type Engine string

const (
	EngineMySQL    Engine = "mysql"
	EnginePostgres Engine = "postgres"
	EngineSQLite   Engine = "sqlite"
)

// SourceType identifies where a database lives.
type SourceType string

const (
	SourceDocker SourceType = "docker"
	SourceLocal  SourceType = "local"
	SourceRemote SourceType = "remote"
)

// IsRemote reports whether writing to this source must be guarded.
func (s SourceType) IsRemote() bool { return s == SourceRemote }

// DisplayName returns a human label for the engine.
func (e Engine) DisplayName() string {
	switch e {
	case EngineMySQL:
		return "MySQL"
	case EnginePostgres:
		return "PostgreSQL"
	case EngineSQLite:
		return "SQLite"
	default:
		return string(e)
	}
}

// Valid reports whether the engine is supported.
func (e Engine) Valid() bool {
	switch e {
	case EngineMySQL, EnginePostgres, EngineSQLite:
		return true
	}
	return false
}

// Connection is a tracked database as stored in ~/.epoch/epoch.db. The password
// is never part of this DTO; it is stored encrypted and only decrypted inside
// the engine right before a connection is opened.
type Connection struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Engine          Engine     `json:"engine"`
	SourceType      SourceType `json:"sourceType"`
	Host            string     `json:"host"`
	Port            int        `json:"port"`
	Username        string     `json:"username"`
	Database        string     `json:"database"`
	DockerContainer string     `json:"dockerContainer"`
	FilePath        string     `json:"filePath"`
	UseSSL          bool       `json:"useSsl"`
	ActiveBranchID  string     `json:"activeBranchId"`
	CreatedAt       string     `json:"createdAt"`
	HasPassword     bool       `json:"hasPassword"`
}

// Target returns the host:port pair used in the status bar.
func (c Connection) Target() string {
	if c.Engine == EngineSQLite {
		return c.FilePath
	}
	if c.Port > 0 {
		return c.Host + ":" + itoa(c.Port)
	}
	return c.Host
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// ConnectionConfig is the writable payload for creating or updating a
// connection. Password is optional on update: empty means "keep existing".
type ConnectionConfig struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Engine          Engine     `json:"engine"`
	SourceType      SourceType `json:"sourceType"`
	Host            string     `json:"host"`
	Port            int        `json:"port"`
	Username        string     `json:"username"`
	Password        string     `json:"password"`
	Database        string     `json:"database"`
	DockerContainer string     `json:"dockerContainer"`
	FilePath        string     `json:"filePath"`
	UseSSL          bool       `json:"useSsl"`
}

// TestConnectionResult is returned by TestConnection so the UI can show a
// meaningful message instead of a bare boolean.
type TestConnectionResult struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	Version   string `json:"version"`
	LatencyMs int64  `json:"latencyMs"`
	Databases []string `json:"databases"`
}

// HealthState is the connection health shown as a status dot.
type HealthState string

const (
	HealthConnected HealthState = "connected"
	HealthOffline   HealthState = "offline"
	HealthError     HealthState = "error"
	HealthUnknown   HealthState = "unknown"
)

// Health is a lightweight connection probe result.
type Health struct {
	ConnectionID string      `json:"connectionId"`
	State        HealthState `json:"state"`
	Message      string      `json:"message"`
	Version      string      `json:"version"`
	LatencyMs    int64       `json:"latencyMs"`
	CheckedAt    string      `json:"checkedAt"`
}

// DiscoverySource describes how a database was found, for the onboarding list.
type DiscoverySource string

const (
	DiscoveryDocker DiscoverySource = "docker"
	DiscoveryPort   DiscoverySource = "port"
	DiscoveryBinary DiscoverySource = "binary"
)

// DetectedDB is one auto-discovered database candidate.
type DetectedDB struct {
	Key              string          `json:"key"`
	Engine           Engine          `json:"engine"`
	SourceType       SourceType      `json:"sourceType"`
	Source           DiscoverySource `json:"source"`
	Name             string          `json:"name"`
	Host             string          `json:"host"`
	Port             int             `json:"port"`
	Username         string          `json:"username"`
	Database         string          `json:"database"`
	DockerContainer  string          `json:"dockerContainer"`
	Image            string          `json:"image"`
	Status           string          `json:"status"`
	Version          string          `json:"version"`
	Databases        []string        `json:"databases"`
	SuggestedName    string          `json:"suggestedName"`
	AlreadyTracked   bool            `json:"alreadyTracked"`
	Notes            string          `json:"notes"`
}

// ToolInfo describes a discovered client binary (mysqldump, psql, ...).
type ToolInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Source  string `json:"source"` // path|docker|xampp|laragon|scoop|choco|programfiles
}

// AppInfo is the static environment snapshot shown in About.
type AppInfo struct {
	Version      string     `json:"version"`
	DataDir      string     `json:"dataDir"`
	SnapshotsDir string     `json:"snapshotsDir"`
	OS           string     `json:"os"`
	Tools        []ToolInfo `json:"tools"`
	DockerOK     bool       `json:"dockerOk"`
	DockerVersion string    `json:"dockerVersion"`
	DockerError  string     `json:"dockerError"`
}

// Branch is a named line of snapshots for a connection.
type Branch struct {
	ID             string `json:"id"`
	ConnectionID   string `json:"connectionId"`
	Name           string `json:"name"`
	HeadSnapshotID string `json:"headSnapshotId"`
	CreatedAt      string `json:"createdAt"`
	SnapshotCount  int    `json:"snapshotCount"`
	IsActive       bool   `json:"isActive"`
}

// Snapshot is one captured database state.
type Snapshot struct {
	ID           string `json:"id"`
	ShortID      string `json:"shortId"`
	ConnectionID string `json:"connectionId"`
	BranchID     string `json:"branchId"`
	BranchName   string `json:"branchName"`
	ParentID     string `json:"parentId"`
	Message      string `json:"message"`
	SizeBytes    int64  `json:"sizeBytes"`
	TableCount   int    `json:"tableCount"`
	RowCount     int64  `json:"rowCount"`
	// TruncatedTables counts tables whose rows were cut at RowLimit while
	// capturing. RowsTruncated is the flag the UI badges on: a snapshot with
	// partial rows must never look like a complete backup.
	TruncatedTables int  `json:"truncatedTables"`
	RowsTruncated   bool `json:"rowsTruncated"`
	RowLimit        int  `json:"rowLimit"`
	// RowsTruncatedKnown is false for archives captured before truncation was
	// persisted; the engine fills the flag from the meta sidecar once.
	RowsTruncatedKnown bool `json:"-"`
	IsAutoBackup bool   `json:"isAutoBackup"`
	MetadataOnly bool   `json:"metadataOnly"`
	CreatedAt    string `json:"createdAt"`
	File         string `json:"file"`
	Meta         string `json:"meta"`
	DurationMs   int64  `json:"durationMs"`
	Engine       Engine `json:"engine"`
}

// Column describes one table column.
type Column struct {
	Name         string  `json:"name"`
	DataType     string  `json:"dataType"`
	Nullable     bool    `json:"nullable"`
	Default      *string `json:"default"`
	IsPrimaryKey bool    `json:"isPrimaryKey"`
	Ordinal      int     `json:"ordinal"`
	Extra        string  `json:"extra"`
}

// Index describes one table index.
type Index struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Primary bool     `json:"primary"`
	Columns []string `json:"columns"`
	Method  string   `json:"method"`
}

// ForeignKey describes one foreign-key constraint.
type ForeignKey struct {
	Name       string   `json:"name"`
	Columns    []string `json:"columns"`
	RefTable   string   `json:"refTable"`
	RefColumns []string `json:"refColumns"`
	OnDelete   string   `json:"onDelete"`
	OnUpdate   string   `json:"onUpdate"`
}

// Row is a single table row captured for diffing. Values are strings because
// the diff UI only needs stable textual comparison; nil means SQL NULL.
type Row struct {
	Key    string             `json:"key"`
	Hash   string             `json:"hash"`
	Values map[string]*string `json:"values"`
}

// Table is a captured table: structure plus (optionally) rows.
type Table struct {
	Name          string       `json:"name"`
	RowCount      int64        `json:"rowCount"`
	RowCountExact bool         `json:"rowCountExact"`
	Columns       []Column     `json:"columns"`
	Indexes       []Index      `json:"indexes"`
	ForeignKeys   []ForeignKey `json:"foreignKeys"`
	Rows          []Row        `json:"rows"`
	RowsTruncated bool         `json:"rowsTruncated"`
}

// PrimaryKey returns the PK column names in ordinal order.
func (t Table) PrimaryKey() []string {
	out := make([]string, 0, 2)
	for _, c := range t.Columns {
		if c.IsPrimaryKey {
			out = append(out, c.Name)
		}
	}
	return out
}

// HasRows reports whether row data was captured.
func (t Table) HasRows() bool { return len(t.Rows) > 0 }

// SchemaSnapshot is the cached metadata for one snapshot (or the live DB).
type SchemaSnapshot struct {
	Engine       Engine  `json:"engine"`
	Database     string  `json:"database"`
	CapturedAt   string  `json:"capturedAt"`
	Tables       []Table `json:"tables"`
	TotalRows    int64   `json:"totalRows"`
	Partial      bool    `json:"partial"`
	Truncated    bool    `json:"truncated"`
	RowLimit     int     `json:"rowLimit"`
	ReadOnlyCopy bool    `json:"readOnlyCopy"`
}

// Diff kinds.
type DiffKind string

const (
	DiffAdded    DiffKind = "added"
	DiffRemoved  DiffKind = "removed"
	DiffModified DiffKind = "modified"
	DiffSame     DiffKind = "same"
	DiffTypeChanged DiffKind = "type-changed"
)

// ColumnDiff describes a column-level schema change.
type ColumnDiff struct {
	Name     string   `json:"name"`
	Kind     DiffKind `json:"kind"`
	Base     *Column  `json:"base"`
	Target   *Column  `json:"target"`
	Changes  []string `json:"changes"`
}

// TableDiff describes a table-level schema change.
type TableDiff struct {
	Name            string       `json:"name"`
	Kind            DiffKind     `json:"kind"`
	Columns         []ColumnDiff `json:"columns"`
	IndexesAdded    []Index      `json:"indexesAdded"`
	IndexesRemoved  []Index      `json:"indexesRemoved"`
	ForeignKeysAdded   []ForeignKey `json:"foreignKeysAdded"`
	ForeignKeysRemoved []ForeignKey `json:"foreignKeysRemoved"`
	BaseRowCount    int64        `json:"baseRowCount"`
	TargetRowCount  int64        `json:"targetRowCount"`
}

// CellDiff is one changed value in a modified row.
type CellDiff struct {
	Column string  `json:"column"`
	Old    *string `json:"old"`
	New    *string `json:"new"`
}

// RowDiff is one added, removed or modified row.
type RowDiff struct {
	Kind  DiffKind           `json:"kind"`
	Key   string             `json:"key"`
	Old   map[string]*string `json:"old"`
	New   map[string]*string `json:"new"`
	Cells []CellDiff         `json:"cells"`
	// PrimaryKeyMissing marks tables without a usable primary key; rows are
	// matched by full-row hash instead of by key.
	PrimaryKeyMissing bool `json:"primaryKeyMissing"`
}

// TableDataDiff groups row deltas for a table.
type TableDataDiff struct {
	Table            string    `json:"table"`
	PrimaryKey       []string  `json:"primaryKey"`
	Added            []RowDiff `json:"added"`
	Removed          []RowDiff `json:"removed"`
	Modified         []RowDiff `json:"modified"`
	AddedCount       int       `json:"addedCount"`
	RemovedCount     int       `json:"removedCount"`
	ModifiedCount    int       `json:"modifiedCount"`
	Truncated        bool      `json:"truncated"`
	PrimaryKeyMissing bool     `json:"primaryKeyMissing"`
	ComparedRows     int       `json:"comparedRows"`
}

// SchemaDiff groups the structure comparison.
type SchemaDiff struct {
	Tables       []TableDiff `json:"tables"`
	TablesAdded  int         `json:"tablesAdded"`
	TablesRemoved int        `json:"tablesRemoved"`
	TablesModified int       `json:"tablesModified"`
}

// DiffSummary powers the header pills in the Diff view.
type DiffSummary struct {
	TablesAdded      int   `json:"tablesAdded"`
	TablesRemoved    int   `json:"tablesRemoved"`
	TablesModified   int   `json:"tablesModified"`
	ColumnsChanged   int   `json:"columnsChanged"`
	RowsAdded        int   `json:"rowsAdded"`
	RowsRemoved      int   `json:"rowsRemoved"`
	RowsModified     int   `json:"rowsModified"`
	TotalRowDelta    int   `json:"totalRowDelta"`
	SizeDelta        int64 `json:"sizeDelta"`
	DurationMs       int64 `json:"durationMs"`
}

// DiffSide labels one side of a comparison.
type DiffSide struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Subtitle    string `json:"subtitle"`
	CreatedAt   string `json:"createdAt"`
	TotalRows   int64  `json:"totalRows"`
	TableCount  int    `json:"tableCount"`
}

// DiffResult is the full comparison payload.
type DiffResult struct {
	Base    DiffSide        `json:"base"`
	Target  DiffSide        `json:"target"`
	Schema  SchemaDiff      `json:"schema"`
	Data    []TableDataDiff `json:"data"`
	Summary DiffSummary     `json:"summary"`
	Warnings []string       `json:"warnings"`
}

// ERDColumn is a column rendered inside an ERD node.
type ERDColumn struct {
	Name         string `json:"name"`
	DataType     string `json:"dataType"`
	IsPrimaryKey bool   `json:"isPrimaryKey"`
	IsForeignKey bool   `json:"isForeignKey"`
	Nullable     bool   `json:"nullable"`
}

// ERDTable is one node in the diagram.
type ERDTable struct {
	Name       string      `json:"name"`
	RowCount   int64       `json:"rowCount"`
	Columns    []ERDColumn `json:"columns"`
	IsJoinTable bool       `json:"isJoinTable"`
	Group      int         `json:"group"`
}

// ERDEdge is one foreign-key relationship.
type ERDEdge struct {
	ID            string `json:"id"`
	Source        string `json:"source"`
	Target        string `json:"target"`
	SourceColumn  string `json:"sourceColumn"`
	TargetColumn  string `json:"targetColumn"`
	OnDelete      string `json:"onDelete"`
}

// ERDGraph is the full diagram payload.
type ERDGraph struct {
	Database    string     `json:"database"`
	Source      string     `json:"source"`
	GeneratedAt string     `json:"generatedAt"`
	Tables      []ERDTable `json:"tables"`
	Edges       []ERDEdge  `json:"edges"`
	Isolated    []string   `json:"isolated"`
}

// StorageStats powers the status bar storage readout.
type StorageStats struct {
	RootDir        string `json:"rootDir"`
	SnapshotBytes  int64  `json:"snapshotBytes"`
	DatabaseBytes  int64  `json:"databaseBytes"`
	SnapshotCount  int    `json:"snapshotCount"`
	ConnectionCount int   `json:"connectionCount"`
	OrphanedFiles  int    `json:"orphanedFiles"`
	DiskFreeBytes  int64  `json:"diskFreeBytes"`
	DiskTotalBytes int64  `json:"diskTotalBytes"`
}

// Settings is the persisted UI/runtime preference bag.
type Settings struct {
	Theme            string `json:"theme"`            // dark|light|system
	MinimizeToTray   bool   `json:"minimizeToTray"`
	CloseToTray      bool   `json:"closeToTray"`
	AutoDetectOnBoot bool   `json:"autoDetectOnBoot"`
	RowSnapshotLimit int    `json:"rowSnapshotLimit"`
	CompactSidebar   bool   `json:"compactSidebar"`
}

// DefaultSettings returns the shipped defaults.
func DefaultSettings() Settings {
	return Settings{
		Theme:            "dark",
		MinimizeToTray:   false,
		CloseToTray:      false,
		AutoDetectOnBoot: true,
		RowSnapshotLimit: 20000,
		CompactSidebar:   false,
	}
}

// RestoreReport summarises the outcome of a restore so the UI can show real
// verification instead of an optimistic toast.
type RestoreReport struct {
	SnapshotID     string `json:"snapshotId"`
	ConnectionID   string `json:"connectionId"`
	BackupSnapshot string `json:"backupSnapshotId"`
	Tables         int    `json:"tables"`
	Rows           int64  `json:"rows"`
	DurationMs     int64  `json:"durationMs"`
	Verified       bool   `json:"verified"`
	Message        string `json:"message"`
}

// BranchSwitchReport summarises a branch switch.
type BranchSwitchReport struct {
	BranchID       string `json:"branchId"`
	BranchName     string `json:"branchName"`
	RestoredFrom   string `json:"restoredFromSnapshotId"`
	BackupSnapshot string `json:"backupSnapshotId"`
	Skipped        bool   `json:"skipped"`
	Message        string `json:"message"`
}

// SQLiteFile is a drag-and-drop/file-picker candidate.
type SQLiteFile struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	SizeBytes  int64  `json:"sizeBytes"`
	Valid      bool   `json:"valid"`
	TableCount int    `json:"tableCount"`
	Error      string `json:"error"`
}

// TablePreview is used by the ERD/diff drill-down.
type TablePreview struct {
	Table   string             `json:"table"`
	Columns []string           `json:"columns"`
	Rows    []map[string]*string `json:"rows"`
	Total   int64              `json:"total"`
	Limit   int                `json:"limit"`
}

// CleanupReport summarises a storage cleanup.
type CleanupReport struct {
	RemovedFiles int    `json:"removedFiles"`
	RemovedRows  int    `json:"removedRows"`
	FreedBytes   int64  `json:"freedBytes"`
	Message      string `json:"message"`
}
