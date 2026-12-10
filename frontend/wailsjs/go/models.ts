export namespace detector {
	
	export class StackInfo {
	    name: string;
	    root: string;
	    mysql: string;
	    dataDir: string;
	
	    static createFrom(source: any = {}) {
	        return new StackInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.root = source["root"];
	        this.mysql = source["mysql"];
	        this.dataDir = source["dataDir"];
	    }
	}
	export class ScanResult {
	    databases: models.DetectedDB[];
	    tools: models.ToolInfo[];
	    stacks: StackInfo[];
	    dockerVersion: string;
	    dockerError: string;
	    scannedAt: string;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.databases = this.convertValues(source["databases"], models.DetectedDB);
	        this.tools = this.convertValues(source["tools"], models.ToolInfo);
	        this.stacks = this.convertValues(source["stacks"], StackInfo);
	        this.dockerVersion = source["dockerVersion"];
	        this.dockerError = source["dockerError"];
	        this.scannedAt = source["scannedAt"];
	        this.durationMs = source["durationMs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace models {
	
	export class ToolInfo {
	    name: string;
	    path: string;
	    version: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new ToolInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.version = source["version"];
	        this.source = source["source"];
	    }
	}
	export class AppInfo {
	    version: string;
	    dataDir: string;
	    snapshotsDir: string;
	    os: string;
	    tools: ToolInfo[];
	    dockerOk: boolean;
	    dockerVersion: string;
	    dockerError: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.dataDir = source["dataDir"];
	        this.snapshotsDir = source["snapshotsDir"];
	        this.os = source["os"];
	        this.tools = this.convertValues(source["tools"], ToolInfo);
	        this.dockerOk = source["dockerOk"];
	        this.dockerVersion = source["dockerVersion"];
	        this.dockerError = source["dockerError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Branch {
	    id: string;
	    connectionId: string;
	    name: string;
	    headSnapshotId: string;
	    createdAt: string;
	    snapshotCount: number;
	    isActive: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Branch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.connectionId = source["connectionId"];
	        this.name = source["name"];
	        this.headSnapshotId = source["headSnapshotId"];
	        this.createdAt = source["createdAt"];
	        this.snapshotCount = source["snapshotCount"];
	        this.isActive = source["isActive"];
	    }
	}
	export class BranchSwitchReport {
	    branchId: string;
	    branchName: string;
	    restoredFromSnapshotId: string;
	    backupSnapshotId: string;
	    skipped: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new BranchSwitchReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branchId = source["branchId"];
	        this.branchName = source["branchName"];
	        this.restoredFromSnapshotId = source["restoredFromSnapshotId"];
	        this.backupSnapshotId = source["backupSnapshotId"];
	        this.skipped = source["skipped"];
	        this.message = source["message"];
	    }
	}
	export class CellDiff {
	    column: string;
	    old?: string;
	    new?: string;
	
	    static createFrom(source: any = {}) {
	        return new CellDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.old = source["old"];
	        this.new = source["new"];
	    }
	}
	export class CleanupReport {
	    removedFiles: number;
	    removedRows: number;
	    freedBytes: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new CleanupReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.removedFiles = source["removedFiles"];
	        this.removedRows = source["removedRows"];
	        this.freedBytes = source["freedBytes"];
	        this.message = source["message"];
	    }
	}
	export class Column {
	    name: string;
	    dataType: string;
	    nullable: boolean;
	    default?: string;
	    isPrimaryKey: boolean;
	    ordinal: number;
	    extra: string;
	
	    static createFrom(source: any = {}) {
	        return new Column(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.nullable = source["nullable"];
	        this.default = source["default"];
	        this.isPrimaryKey = source["isPrimaryKey"];
	        this.ordinal = source["ordinal"];
	        this.extra = source["extra"];
	    }
	}
	export class ColumnDiff {
	    name: string;
	    kind: string;
	    base?: Column;
	    target?: Column;
	    changes: string[];
	
	    static createFrom(source: any = {}) {
	        return new ColumnDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.base = this.convertValues(source["base"], Column);
	        this.target = this.convertValues(source["target"], Column);
	        this.changes = source["changes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Connection {
	    id: string;
	    name: string;
	    engine: string;
	    sourceType: string;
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
	
	    static createFrom(source: any = {}) {
	        return new Connection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.engine = source["engine"];
	        this.sourceType = source["sourceType"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.database = source["database"];
	        this.dockerContainer = source["dockerContainer"];
	        this.filePath = source["filePath"];
	        this.useSsl = source["useSsl"];
	        this.activeBranchId = source["activeBranchId"];
	        this.createdAt = source["createdAt"];
	        this.hasPassword = source["hasPassword"];
	    }
	}
	export class ConnectionConfig {
	    id: string;
	    name: string;
	    engine: string;
	    sourceType: string;
	    host: string;
	    port: number;
	    username: string;
	    password: string;
	    database: string;
	    dockerContainer: string;
	    filePath: string;
	    useSsl: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.engine = source["engine"];
	        this.sourceType = source["sourceType"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.password = source["password"];
	        this.database = source["database"];
	        this.dockerContainer = source["dockerContainer"];
	        this.filePath = source["filePath"];
	        this.useSsl = source["useSsl"];
	    }
	}
	export class DetectedDB {
	    key: string;
	    engine: string;
	    sourceType: string;
	    source: string;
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
	
	    static createFrom(source: any = {}) {
	        return new DetectedDB(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.engine = source["engine"];
	        this.sourceType = source["sourceType"];
	        this.source = source["source"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.database = source["database"];
	        this.dockerContainer = source["dockerContainer"];
	        this.image = source["image"];
	        this.status = source["status"];
	        this.version = source["version"];
	        this.databases = source["databases"];
	        this.suggestedName = source["suggestedName"];
	        this.alreadyTracked = source["alreadyTracked"];
	        this.notes = source["notes"];
	    }
	}
	export class DiffSummary {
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
	
	    static createFrom(source: any = {}) {
	        return new DiffSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tablesAdded = source["tablesAdded"];
	        this.tablesRemoved = source["tablesRemoved"];
	        this.tablesModified = source["tablesModified"];
	        this.columnsChanged = source["columnsChanged"];
	        this.rowsAdded = source["rowsAdded"];
	        this.rowsRemoved = source["rowsRemoved"];
	        this.rowsModified = source["rowsModified"];
	        this.totalRowDelta = source["totalRowDelta"];
	        this.sizeDelta = source["sizeDelta"];
	        this.durationMs = source["durationMs"];
	    }
	}
	export class string {
	
	
	    static createFrom(source: any = {}) {
	        return new string(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	
	    }
	}
	export class RowDiff {
	    kind: string;
	    key: string;
	    old: Record<string, string>;
	    new: Record<string, string>;
	    cells: CellDiff[];
	    primaryKeyMissing: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RowDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.old = source["old"];
	        this.new = source["new"];
	        this.cells = this.convertValues(source["cells"], CellDiff);
	        this.primaryKeyMissing = source["primaryKeyMissing"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableDataDiff {
	    table: string;
	    primaryKey: string[];
	    added: RowDiff[];
	    removed: RowDiff[];
	    modified: RowDiff[];
	    addedCount: number;
	    removedCount: number;
	    modifiedCount: number;
	    truncated: boolean;
	    primaryKeyMissing: boolean;
	    comparedRows: number;
	
	    static createFrom(source: any = {}) {
	        return new TableDataDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.primaryKey = source["primaryKey"];
	        this.added = this.convertValues(source["added"], RowDiff);
	        this.removed = this.convertValues(source["removed"], RowDiff);
	        this.modified = this.convertValues(source["modified"], RowDiff);
	        this.addedCount = source["addedCount"];
	        this.removedCount = source["removedCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.truncated = source["truncated"];
	        this.primaryKeyMissing = source["primaryKeyMissing"];
	        this.comparedRows = source["comparedRows"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ForeignKey {
	    name: string;
	    columns: string[];
	    refTable: string;
	    refColumns: string[];
	    onDelete: string;
	    onUpdate: string;
	
	    static createFrom(source: any = {}) {
	        return new ForeignKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.columns = source["columns"];
	        this.refTable = source["refTable"];
	        this.refColumns = source["refColumns"];
	        this.onDelete = source["onDelete"];
	        this.onUpdate = source["onUpdate"];
	    }
	}
	export class Index {
	    name: string;
	    unique: boolean;
	    primary: boolean;
	    columns: string[];
	    method: string;
	
	    static createFrom(source: any = {}) {
	        return new Index(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.unique = source["unique"];
	        this.primary = source["primary"];
	        this.columns = source["columns"];
	        this.method = source["method"];
	    }
	}
	export class TableDiff {
	    name: string;
	    kind: string;
	    columns: ColumnDiff[];
	    indexesAdded: Index[];
	    indexesRemoved: Index[];
	    foreignKeysAdded: ForeignKey[];
	    foreignKeysRemoved: ForeignKey[];
	    baseRowCount: number;
	    targetRowCount: number;
	
	    static createFrom(source: any = {}) {
	        return new TableDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.columns = this.convertValues(source["columns"], ColumnDiff);
	        this.indexesAdded = this.convertValues(source["indexesAdded"], Index);
	        this.indexesRemoved = this.convertValues(source["indexesRemoved"], Index);
	        this.foreignKeysAdded = this.convertValues(source["foreignKeysAdded"], ForeignKey);
	        this.foreignKeysRemoved = this.convertValues(source["foreignKeysRemoved"], ForeignKey);
	        this.baseRowCount = source["baseRowCount"];
	        this.targetRowCount = source["targetRowCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SchemaDiff {
	    tables: TableDiff[];
	    tablesAdded: number;
	    tablesRemoved: number;
	    tablesModified: number;
	
	    static createFrom(source: any = {}) {
	        return new SchemaDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tables = this.convertValues(source["tables"], TableDiff);
	        this.tablesAdded = source["tablesAdded"];
	        this.tablesRemoved = source["tablesRemoved"];
	        this.tablesModified = source["tablesModified"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DiffSide {
	    id: string;
	    label: string;
	    subtitle: string;
	    createdAt: string;
	    totalRows: number;
	    tableCount: number;
	
	    static createFrom(source: any = {}) {
	        return new DiffSide(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.subtitle = source["subtitle"];
	        this.createdAt = source["createdAt"];
	        this.totalRows = source["totalRows"];
	        this.tableCount = source["tableCount"];
	    }
	}
	export class DiffResult {
	    base: DiffSide;
	    target: DiffSide;
	    schema: SchemaDiff;
	    data: TableDataDiff[];
	    summary: DiffSummary;
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new DiffResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.base = this.convertValues(source["base"], DiffSide);
	        this.target = this.convertValues(source["target"], DiffSide);
	        this.schema = this.convertValues(source["schema"], SchemaDiff);
	        this.data = this.convertValues(source["data"], TableDataDiff);
	        this.summary = this.convertValues(source["summary"], DiffSummary);
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ERDColumn {
	    name: string;
	    dataType: string;
	    isPrimaryKey: boolean;
	    isForeignKey: boolean;
	    nullable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ERDColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.isPrimaryKey = source["isPrimaryKey"];
	        this.isForeignKey = source["isForeignKey"];
	        this.nullable = source["nullable"];
	    }
	}
	export class ERDEdge {
	    id: string;
	    source: string;
	    target: string;
	    sourceColumn: string;
	    targetColumn: string;
	    onDelete: string;
	
	    static createFrom(source: any = {}) {
	        return new ERDEdge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.source = source["source"];
	        this.target = source["target"];
	        this.sourceColumn = source["sourceColumn"];
	        this.targetColumn = source["targetColumn"];
	        this.onDelete = source["onDelete"];
	    }
	}
	export class ERDTable {
	    name: string;
	    rowCount: number;
	    columns: ERDColumn[];
	    isJoinTable: boolean;
	    group: number;
	
	    static createFrom(source: any = {}) {
	        return new ERDTable(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.rowCount = source["rowCount"];
	        this.columns = this.convertValues(source["columns"], ERDColumn);
	        this.isJoinTable = source["isJoinTable"];
	        this.group = source["group"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ERDGraph {
	    database: string;
	    source: string;
	    generatedAt: string;
	    tables: ERDTable[];
	    edges: ERDEdge[];
	    isolated: string[];
	
	    static createFrom(source: any = {}) {
	        return new ERDGraph(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.database = source["database"];
	        this.source = source["source"];
	        this.generatedAt = source["generatedAt"];
	        this.tables = this.convertValues(source["tables"], ERDTable);
	        this.edges = this.convertValues(source["edges"], ERDEdge);
	        this.isolated = source["isolated"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Health {
	    connectionId: string;
	    state: string;
	    message: string;
	    version: string;
	    latencyMs: number;
	    checkedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Health(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionId = source["connectionId"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.version = source["version"];
	        this.latencyMs = source["latencyMs"];
	        this.checkedAt = source["checkedAt"];
	    }
	}
	
	export class RestoreReport {
	    snapshotId: string;
	    connectionId: string;
	    backupSnapshotId: string;
	    tables: number;
	    rows: number;
	    durationMs: number;
	    verified: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new RestoreReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.snapshotId = source["snapshotId"];
	        this.connectionId = source["connectionId"];
	        this.backupSnapshotId = source["backupSnapshotId"];
	        this.tables = source["tables"];
	        this.rows = source["rows"];
	        this.durationMs = source["durationMs"];
	        this.verified = source["verified"];
	        this.message = source["message"];
	    }
	}
	
	export class SQLiteFile {
	    path: string;
	    name: string;
	    sizeBytes: number;
	    valid: boolean;
	    tableCount: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.sizeBytes = source["sizeBytes"];
	        this.valid = source["valid"];
	        this.tableCount = source["tableCount"];
	        this.error = source["error"];
	    }
	}
	
	export class Settings {
	    theme: string;
	    minimizeToTray: boolean;
	    closeToTray: boolean;
	    autoDetectOnBoot: boolean;
	    rowSnapshotLimit: number;
	    compactSidebar: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.minimizeToTray = source["minimizeToTray"];
	        this.closeToTray = source["closeToTray"];
	        this.autoDetectOnBoot = source["autoDetectOnBoot"];
	        this.rowSnapshotLimit = source["rowSnapshotLimit"];
	        this.compactSidebar = source["compactSidebar"];
	    }
	}
	export class Snapshot {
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
	    truncatedTables: number;
	    rowsTruncated: boolean;
	    rowLimit: number;
	    isAutoBackup: boolean;
	    metadataOnly: boolean;
	    createdAt: string;
	    file: string;
	    meta: string;
	    durationMs: number;
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.shortId = source["shortId"];
	        this.connectionId = source["connectionId"];
	        this.branchId = source["branchId"];
	        this.branchName = source["branchName"];
	        this.parentId = source["parentId"];
	        this.message = source["message"];
	        this.sizeBytes = source["sizeBytes"];
	        this.tableCount = source["tableCount"];
	        this.rowCount = source["rowCount"];
	        this.truncatedTables = source["truncatedTables"];
	        this.rowsTruncated = source["rowsTruncated"];
	        this.rowLimit = source["rowLimit"];
	        this.isAutoBackup = source["isAutoBackup"];
	        this.metadataOnly = source["metadataOnly"];
	        this.createdAt = source["createdAt"];
	        this.file = source["file"];
	        this.meta = source["meta"];
	        this.durationMs = source["durationMs"];
	        this.engine = source["engine"];
	    }
	}
	export class StorageStats {
	    rootDir: string;
	    snapshotBytes: number;
	    databaseBytes: number;
	    snapshotCount: number;
	    connectionCount: number;
	    orphanedFiles: number;
	    diskFreeBytes: number;
	    diskTotalBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new StorageStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rootDir = source["rootDir"];
	        this.snapshotBytes = source["snapshotBytes"];
	        this.databaseBytes = source["databaseBytes"];
	        this.snapshotCount = source["snapshotCount"];
	        this.connectionCount = source["connectionCount"];
	        this.orphanedFiles = source["orphanedFiles"];
	        this.diskFreeBytes = source["diskFreeBytes"];
	        this.diskTotalBytes = source["diskTotalBytes"];
	    }
	}
	
	
	export class TestConnectionResult {
	    ok: boolean;
	    message: string;
	    version: string;
	    latencyMs: number;
	    databases: string[];
	
	    static createFrom(source: any = {}) {
	        return new TestConnectionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.message = source["message"];
	        this.version = source["version"];
	        this.latencyMs = source["latencyMs"];
	        this.databases = source["databases"];
	    }
	}

}

