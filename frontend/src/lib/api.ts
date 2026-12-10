import type {
  AppInfo,
  Branch,
  BranchSwitchReport,
  CleanupReport,
  Connection,
  ConnectionConfig,
  DiffResult,
  ERDGraph,
  Health,
  RestoreReport,
  ScanResult,
  Settings,
  Snapshot,
  SQLiteFile,
  StorageStats,
  TestConnectionResult,
} from "@/types";

/**
 * Wails injects `window.go.main.App` with one function per bound method. We call
 * it through a typed facade instead of the generated files so the frontend can
 * be type-checked and built independently of `wails generate`.
 */
type BridgeFn = (...args: unknown[]) => Promise<unknown>;
type Bridge = Record<string, BridgeFn>;

export class BackendUnavailable extends Error {
  constructor() {
    super("Epoch's backend is not connected. Start the app with `wails dev` or `wails build`.");
    this.name = "BackendUnavailable";
  }
}

function bridge(): Bridge {
  const root = window as unknown as { go?: { main?: { App?: Bridge } } };
  const app = root.go?.main?.App;
  if (!app) throw new BackendUnavailable();
  return app;
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const app = bridge();
  const fn = app[method];
  if (typeof fn !== "function") {
    throw new Error(`Backend method ${method} is missing. Rebuild the Go binary.`);
  }
  try {
    return (await fn(...args)) as T;
  } catch (error) {
    throw new Error(errorMessage(error));
  }
}

export function errorMessage(error: unknown): string {
  if (typeof error === "string") return error;
  if (error instanceof Error) return error.message;
  if (error && typeof error === "object" && "message" in error) {
    const message = (error as { message?: unknown }).message;
    if (typeof message === "string") return message;
  }
  return "Something went wrong.";
}

export function backendConnected(): boolean {
  const root = window as unknown as { go?: { main?: { App?: unknown } } };
  return Boolean(root.go?.main?.App);
}

// ---------- window.runtime helpers (Wails injects this global) ----------

type RuntimeEvents = {
  EventsOn?: (name: string, callback: (...data: unknown[]) => void) => () => void;
  EventsOff?: (name: string) => void;
};

function runtime(): RuntimeEvents | undefined {
  return (window as unknown as { runtime?: RuntimeEvents }).runtime;
}

/** Subscribe to a Go-emitted event. Returns an unsubscribe function. */
export function onEvent<T>(name: string, handler: (payload: T) => void): () => void {
  const rt = runtime();
  if (!rt?.EventsOn) return () => undefined;
  const cancel = rt.EventsOn(name, (...data: unknown[]) => {
    handler(data[0] as T);
  });
  return () => {
    if (typeof cancel === "function") cancel();
    else rt.EventsOff?.(name);
  };
}

// ---------- API surface ----------

export const api = {
  getAppInfo: () => call<AppInfo>("GetAppInfo"),
  detectLocalDatabases: () => call<ScanResult>("DetectLocalDatabases"),
  inspectSQLiteFile: (path: string) => call<SQLiteFile>("InspectSQLiteFile", path),
  chooseSQLiteFile: () => call<SQLiteFile>("ChooseSQLiteFile"),

  getConnections: () => call<Connection[]>("GetConnections"),
  testConnection: (config: ConnectionConfig) =>
    call<TestConnectionResult>("TestConnection", config),
  saveConnection: (config: ConnectionConfig) =>
    call<Connection>("SaveConnection", config),
  deleteConnection: (id: string) => call<void>("DeleteConnection", id),
  getConnectionHealth: (id: string) => call<Health>("GetConnectionHealth", id),
  refreshHealth: (id: string) => call<Health>("RefreshHealth", id),

  createSnapshot: (connectionId: string, message: string) =>
    call<Snapshot>("CreateSnapshot", connectionId, message),
  getSnapshots: (connectionId: string, branchId: string) =>
    call<Snapshot[]>("GetSnapshots", connectionId, branchId),
  restoreSnapshot: (connectionId: string, snapshotId: string, confirmName: string) =>
    call<RestoreReport>("RestoreSnapshot", connectionId, snapshotId, confirmName),
  deleteSnapshot: (snapshotId: string) => call<void>("DeleteSnapshot", snapshotId),

  getBranches: (connectionId: string) => call<Branch[]>("GetBranches", connectionId),
  createBranch: (connectionId: string, name: string, fromSnapshotId: string) =>
    call<Branch>("CreateBranch", connectionId, name, fromSnapshotId),
  switchBranch: (
    connectionId: string,
    branchId: string,
    saveCurrent: boolean,
    confirmName: string,
  ) =>
    call<BranchSwitchReport>(
      "SwitchBranch",
      connectionId,
      branchId,
      saveCurrent,
      confirmName,
    ),
  renameBranch: (branchId: string, name: string) =>
    call<void>("RenameBranch", branchId, name),
  deleteBranch: (branchId: string) => call<void>("DeleteBranch", branchId),

  compareSnapshots: (connectionId: string, baseId: string, targetId: string) =>
    call<DiffResult>("CompareSnapshots", connectionId, baseId, targetId),
  getERDData: (connectionId: string, snapshotId: string) =>
    call<ERDGraph>("GetERDData", connectionId, snapshotId),

  getStorageStats: () => call<StorageStats>("GetStorageStats"),
  garbageCollect: () => call<CleanupReport>("GarbageCollect"),
  pruneAutoBackups: (connectionId: string, keep: number) =>
    call<CleanupReport>("PruneAutoBackups", connectionId, keep),

  getSettings: () => call<Settings>("GetSettings"),
  saveSettings: (settings: Settings) => call<void>("SaveSettings", settings),

  revealInFileManager: (path: string) => call<void>("RevealInFileManager", path),
};
