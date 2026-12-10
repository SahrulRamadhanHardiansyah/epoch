// Types mirror the Go DTOs in internal/models. Keep the JSON field names in
// sync — the bridge marshals these structs verbatim.

export type Engine = "mysql" | "postgres" | "sqlite";
export type SourceType = "docker" | "local" | "remote";
export type HealthState = "connected" | "offline" | "error" | "unknown";
export type DiffKind = "added" | "removed" | "modified" | "same" | "type-changed";

export interface Connection {
  id: string;
  name: string;
  engine: Engine;
  sourceType: SourceType;
  host: string;
  port: number;
  username: string;
  database: string;
  dockerContainer: string;
  filePath: string;
  useSsl: boolean;
  activeBranchId: string;
  createdAt: string;
  hasPassword: boolean;
}

export interface ConnectionConfig {
  id: string;
  name: string;
  engine: Engine;
  sourceType: SourceType;
  host: string;
  port: number;
  username: string;
  password: string;
  database: string;
  dockerContainer: string;
  filePath: string;
  useSsl: boolean;
}

export interface TestConnectionResult {
  ok: boolean;
  message: string;
  version: string;
  latencyMs: number;
  databases: string[];
}

export interface Health {
  connectionId: string;
  state: HealthState;
  message: string;
  version: string;
  latencyMs: number;
  checkedAt: string;
}

export interface DetectedDB {
  key: string;
  engine: Engine;
  sourceType: SourceType;
  source: "docker" | "port" | "binary";
  name: string;
  host: string;
  port: number;
  username: string;
  database: string;
  dockerContainer: string;
  image: string;
  status: string;
  version: string;
  databases: string[];
  suggestedName: string;
  alreadyTracked: boolean;
  notes: string;
}

export interface ToolInfo {
  name: string;
  path: string;
  version: string;
  source: string;
}

export interface StackInfo {
  name: string;
  root: string;
  mysql: string;
  dataDir: string;
}

export interface ScanResult {
  databases: DetectedDB[];
  tools: ToolInfo[];
  stacks: StackInfo[];
  dockerVersion: string;
  dockerError: string;
  scannedAt: string;
  durationMs: number;
}

export interface AppInfo {
  version: string;
  dataDir: string;
  snapshotsDir: string;
  os: string;
  tools: ToolInfo[];
  dockerOk: boolean;
  dockerVersion: string;
  dockerError: string;
}

export interface Branch {
  id: string;
  connectionId: string;
  name: string;
  headSnapshotId: string;
  createdAt: string;
  snapshotCount: number;
  isActive: boolean;
}

export interface Snapshot {
  id: string;
  shortId: string;
  connectionId: string;
  branchId: string;
  branchName: string;
  parentId: string;
  message: string;
  sizeBytes: number;
  tableCount: number;
  rowCount: number;
  /** Tables whose rows were cut at `rowLimit` during capture. */
  truncatedTables: number;
  rowsTruncated: boolean;
  rowLimit: number;
  isAutoBackup: boolean;
  metadataOnly: boolean;
  createdAt: string;
  file: string;
  meta: string;
  durationMs: number;
  engine: Engine;
}

export interface Column {
  name: string;
  dataType: string;
  nullable: boolean;
  default: string | null;
  isPrimaryKey: boolean;
  ordinal: number;
  extra: string;
}

export interface IndexInfo {
  name: string;
  unique: boolean;
  primary: boolean;
  columns: string[];
  method: string;
}

export interface ForeignKey {
  name: string;
  columns: string[];
  refTable: string;
  refColumns: string[];
  onDelete: string;
  onUpdate: string;
}

export type RowValues = Record<string, string | null>;

export interface Row {
  key: string;
  hash: string;
  values: RowValues;
}

export interface Table {
  name: string;
  rowCount: number;
  rowCountExact: boolean;
  columns: Column[];
  indexes: IndexInfo[];
  foreignKeys: ForeignKey[];
  rows: Row[];
  rowsTruncated: boolean;
}

export interface SchemaSnapshot {
  engine: Engine;
  database: string;
  capturedAt: string;
  tables: Table[];
  totalRows: number;
  partial: boolean;
  truncated: boolean;
  rowLimit: number;
  readOnlyCopy: boolean;
}

export interface ColumnDiff {
  name: string;
  kind: DiffKind;
  base: Column | null;
  target: Column | null;
  changes: string[];
}

export interface TableDiff {
  name: string;
  kind: DiffKind;
  columns: ColumnDiff[];
  indexesAdded: IndexInfo[];
  indexesRemoved: IndexInfo[];
  foreignKeysAdded: ForeignKey[];
  foreignKeysRemoved: ForeignKey[];
  baseRowCount: number;
  targetRowCount: number;
}

export interface CellDiff {
  column: string;
  old: string | null;
  new: string | null;
}

export interface RowDiff {
  kind: DiffKind;
  key: string;
  old: RowValues | null;
  new: RowValues | null;
  cells: CellDiff[] | null;
  primaryKeyMissing: boolean;
}

export interface TableDataDiff {
  table: string;
  primaryKey: string[];
  added: RowDiff[] | null;
  removed: RowDiff[] | null;
  modified: RowDiff[] | null;
  addedCount: number;
  removedCount: number;
  modifiedCount: number;
  truncated: boolean;
  primaryKeyMissing: boolean;
  comparedRows: number;
}

export interface SchemaDiff {
  tables: TableDiff[] | null;
  tablesAdded: number;
  tablesRemoved: number;
  tablesModified: number;
}

export interface DiffSummary {
  tablesAdded: number;
  tablesRemoved: number;
  tablesModified: number;
  columnsChanged: number;
  rowsAdded: number;
  rowsRemoved: number;
  rowsModified: number;
  totalRowDelta: number;
  sizeDelta: number;
  durationMs: number;
}

export interface DiffSide {
  id: string;
  label: string;
  subtitle: string;
  createdAt: string;
  totalRows: number;
  tableCount: number;
}

export interface DiffResult {
  base: DiffSide;
  target: DiffSide;
  schema: SchemaDiff;
  data: TableDataDiff[];
  summary: DiffSummary;
  warnings: string[] | null;
}

export interface ERDColumn {
  name: string;
  dataType: string;
  isPrimaryKey: boolean;
  isForeignKey: boolean;
  nullable: boolean;
}

export interface ERDTable {
  name: string;
  rowCount: number;
  columns: ERDColumn[];
  isJoinTable: boolean;
  group: number;
}

export interface ERDEdge {
  id: string;
  source: string;
  target: string;
  sourceColumn: string;
  targetColumn: string;
  onDelete: string;
}

export interface ERDGraph {
  database: string;
  source: string;
  generatedAt: string;
  tables: ERDTable[];
  edges: ERDEdge[];
  isolated: string[] | null;
}

export interface StorageStats {
  rootDir: string;
  snapshotBytes: number;
  databaseBytes: number;
  snapshotCount: number;
  connectionCount: number;
  orphanedFiles: number;
  diskFreeBytes: number;
  diskTotalBytes: number;
}

export interface Settings {
  theme: "dark" | "light" | "system";
  closeToTray: boolean;
  autoDetectOnBoot: boolean;
  rowSnapshotLimit: number;
  compactSidebar: boolean;
}

export interface RestoreReport {
  snapshotId: string;
  connectionId: string;
  backupSnapshotId: string;
  tables: number;
  rows: number;
  durationMs: number;
  verified: boolean;
  message: string;
}

export interface BranchSwitchReport {
  branchId: string;
  branchName: string;
  restoredFromSnapshotId: string;
  backupSnapshotId: string;
  skipped: boolean;
  message: string;
}

export interface SQLiteFile {
  path: string;
  name: string;
  sizeBytes: number;
  valid: boolean;
  tableCount: number;
  error: string;
}

export interface CleanupReport {
  removedFiles: number;
  removedRows: number;
  freedBytes: number;
  message: string;
}

export type WorkspaceView = "timeline" | "diff" | "erd";
