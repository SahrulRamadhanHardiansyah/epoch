import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import {
  Boxes,
  Database,
  FilePlus2,
  Globe,
  HardDrive,
  Plus,
  Radar,
  RefreshCw,
  Server,
  Upload,
  Check,
} from "lucide-react";
import { api, errorMessage, onEvent } from "@/lib/api";
import { useApp } from "@/store/app";
import type { DetectedDB, ScanResult, SQLiteFile } from "@/types";
import { Badge, Button, Spinner } from "@/components/ui/primitives";
import { EngineGlyph, Note } from "@/components/common/bits";
import { cn, ENGINE_LABEL, formatBytes, formatNumber, plural } from "@/lib/utils";

type DropPayload = string[] | { paths?: string[] } | undefined;

function extractPaths(payload: DropPayload): string[] {
  if (!payload) return [];
  if (Array.isArray(payload)) return payload;
  return payload.paths ?? [];
}

export function DiscoveryView() {
  const connections = useApp((s) => s.connections);
  const refreshConnections = useApp((s) => s.refreshConnections);
  const selectConnection = useApp((s) => s.selectConnection);
  const setModal = useApp((s) => s.setModal);
  const setBusy = useApp((s) => s.setBusy);
  const setDraft = useApp((s) => s.setDraft);

  const [scan, setScan] = useState<ScanResult | null>(null);
  const [scanning, setScanning] = useState(true);
  const [scanError, setScanError] = useState("");
  const [choices, setChoices] = useState<Record<string, string>>({});
  const [adding, setAdding] = useState<string | null>(null);
  const [sqlite, setSqlite] = useState<SQLiteFile | null>(null);
  const [sqliteBusy, setSqliteBusy] = useState(false);
  const mounted = useRef(true);

  const runScan = useCallback(async () => {
    setScanning(true);
    setScanError("");
    setBusy("scan", true);
    try {
      const result = await api.detectLocalDatabases();
      if (!mounted.current) return;
      setScan(result);
      const next: Record<string, string> = {};
      result.databases.forEach((db) => {
        next[db.key] = db.database || db.databases[0] || "";
      });
      setChoices(next);
    } catch (e) {
      if (mounted.current) setScanError(errorMessage(e));
    } finally {
      if (mounted.current) {
        setScanning(false);
        setBusy("scan", false);
      }
    }
  }, [setBusy]);

  useEffect(() => {
    mounted.current = true;
    void runScan();
    return () => {
      mounted.current = false;
    };
  }, [runScan]);

  const track = async (db: DetectedDB) => {
    const database = choices[db.key] || db.database || db.databases[0] || "";
    if (!database && db.engine !== "sqlite") {
      toast.error("Pick a database first.");
      return;
    }
    const config = {
      id: "",
      name: db.suggestedName || db.name || database,
      engine: db.engine,
      sourceType: db.sourceType,
      host: db.host || "127.0.0.1",
      port: db.port,
      username: db.username || "root",
      password: "",
      database,
      dockerContainer: db.dockerContainer,
      filePath: "",
      useSsl: false,
    };
    setAdding(db.key);
    try {
      const saved = await api.saveConnection(config);
      toast.success(`${saved.name} added`, {
        description: `${ENGINE_LABEL[saved.engine]} · ${saved.database}`,
      });
      await refreshConnections();
      await selectConnection(saved.id);
    } catch (e) {
      // Most detections cannot be opened without credentials (Docker root
      // passwords, hosted servers). Hand the user a prefilled form instead of
      // a dead end.
      setDraft(config);
      setModal("add-connection");
      toast.error("Epoch needs credentials for this database.", {
        description: errorMessage(e),
      });
    } finally {
      setAdding(null);
    }
  };

  const browseSqlite = async () => {
    setSqliteBusy(true);
    try {
      const file = await api.chooseSQLiteFile();
      if (file.path) setSqlite(file);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setSqliteBusy(false);
    }
  };

  const addSqlite = async () => {
    if (!sqlite?.path) return;
    const name =
      sqlite.path
        .split(/[\\/]/)
        .pop()
        ?.replace(/\.(db|sqlite3?|db3)$/i, "") || "SQLite database";
    try {
      const saved = await api.saveConnection({
        id: "",
        name,
        engine: "sqlite",
        sourceType: "local",
        host: sqlite.path,
        port: 0,
        username: "",
        password: "",
        database: "",
        dockerContainer: "",
        filePath: sqlite.path,
        useSsl: false,
      });
      toast.success(`${saved.name} added`);
      await refreshConnections();
      await selectConnection(saved.id);
      setSqlite(null);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  useEffect(() => {
    const off = onEvent<DropPayload>("files:dropped", (payload) => {
      const paths = extractPaths(payload);
      const candidate = paths.find((p) => /\.(db|sqlite3?|db3)$/i.test(p));
      if (!candidate) return;
      void api
        .inspectSQLiteFile(candidate)
        .then((file) => {
          if (file.valid) {
            setSqlite(file);
          } else {
            toast.error(file.error || "That file is not a readable SQLite database.");
          }
        })
        .catch((e: unknown) => toast.error(errorMessage(e)));
    });
    return off;
  }, []);

  const detected = scan?.databases ?? [];
  const fresh = detected.filter((db) => !db.alreadyTracked);
  const tracked = detected.filter((db) => db.alreadyTracked);

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto w-full max-w-3xl px-8 py-10">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h1 className="text-[19px] font-semibold tracking-tight text-ink">
              {connections.length === 0 ? "Connect your first database" : "Add a database"}
            </h1>
            <p className="mt-1 max-w-lg text-xs leading-relaxed text-ink-muted">
              Epoch looks for Docker containers, servers already running on this machine, and
              SQLite files. Nothing is uploaded — snapshots stay on your computer.
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <Button variant="outline" size="md" onClick={() => void browseSqlite()} disabled={sqliteBusy}>
              {sqliteBusy ? <Spinner className="size-3" /> : <FilePlus2 />}
              SQLite file
            </Button>
            <Button variant="secondary" size="md" onClick={() => setModal("add-connection")}>
              <Plus /> Add manually
            </Button>
          </div>
        </div>

        <div className="mt-6 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Radar className={cn("size-3.5 text-ink-subtle", scanning && "animate-pulse")} />
            <span className="text-[11px] font-medium uppercase tracking-wider text-ink-subtle">
              Found on this machine
            </span>
            {scan ? (
              <span className="font-mono text-[10px] text-ink-subtle/70">
                {plural(fresh.length, "database")} · {Math.round(scan.durationMs)} ms
              </span>
            ) : null}
          </div>
          <Button variant="ghost" size="xs" onClick={() => void runScan()} disabled={scanning}>
            <RefreshCw className={cn(scanning && "animate-spin")} /> Scan again
          </Button>
        </div>

        <div className="mt-2 overflow-hidden rounded-lg border border-line bg-panel">
          {scanning && !scan ? (
            <div className="space-y-2 p-3">
              {[0, 1, 2].map((index) => (
                <div key={index} className="h-12 animate-pulse rounded-md bg-elevated/50" />
              ))}
            </div>
          ) : scanError ? (
            <div className="flex items-start gap-2 p-4 text-[11px] leading-relaxed text-rose-300">
              <Server className="mt-px size-3.5 shrink-0" />
              <div>
                <p>Could not scan for local databases.</p>
                <p className="mt-0.5 text-ink-subtle">{scanError}</p>
                <Button variant="secondary" size="sm" className="mt-2" onClick={() => setModal("add-connection")}>
                  Add a connection manually
                </Button>
              </div>
            </div>
          ) : fresh.length === 0 && tracked.length === 0 ? (
            <div className="px-4 py-5">
              <div className="flex items-start gap-2.5">
                <Database className="mt-0.5 size-4 text-ink-subtle" />
                <div>
                  <p className="text-xs font-medium text-ink">Nothing detected yet</p>
                  <p className="mt-1 text-[11px] leading-relaxed text-ink-subtle">
                    Start your database (Docker Desktop, XAMPP, Laragon, or a native service),
                    then scan again. If it listens on a non-standard port, add it manually.
                  </p>
                </div>
              </div>
            </div>
          ) : (
            <div className="divide-y divide-line">
              {[...fresh, ...tracked].map((db) => (
                <DetectedRow
                  key={db.key}
                  db={db}
                  selected={choices[db.key] ?? ""}
                  onSelect={(database) => setChoices((c) => ({ ...c, [db.key]: database }))}
                  busy={adding === db.key}
                  onTrack={() => void track(db)}
                />
              ))}
            </div>
          )}
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2 text-[10px] text-ink-subtle">
          {scan?.dockerVersion ? (
            <Badge variant="mono">docker {scan.dockerVersion}</Badge>
          ) : (
            <Badge variant="outline">docker not detected</Badge>
          )}
          {scan?.tools.slice(0, 6).map((tool) => (
            <Badge key={tool.name} variant="mono" title={tool.path}>
              {tool.name}
            </Badge>
          ))}
          {scan?.stacks.map((stack) => (
            <Badge key={stack.name} variant="primary" title={stack.root}>
              {stack.name}
            </Badge>
          ))}
        </div>

        <div className="mt-8 grid grid-cols-2 gap-3">
          <div
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              const file = e.dataTransfer.files?.[0];
              if (file) {
                const path = (file as File & { path?: string }).path;
                if (path) {
                  void api.inspectSQLiteFile(path).then((f) => setSqlite(f)).catch(() => undefined);
                }
              }
            }}
            className={cn(
              "rounded-lg border border-dashed p-4 transition-colors",
              sqlite
                ? "border-emerald-500/35 bg-emerald-500/[0.04]"
                : "border-line bg-panel hover:border-line-strong",
            )}
          >
            <div className="flex items-center gap-2">
              <Upload className="size-3.5 text-ink-subtle" />
              <span className="text-[11px] font-medium text-ink">SQLite file</span>
            </div>
            {sqlite ? (
              <div className="mt-2 space-y-1">
                <p className="truncate font-mono text-[10px] text-ink-muted" title={sqlite.path}>
                  {sqlite.path}
                </p>
                <p className="text-[10px] text-ink-subtle">
                  {formatBytes(sqlite.sizeBytes)} · {plural(sqlite.tableCount, "table")}
                  {sqlite.valid ? (
                    <span className="ml-1 text-emerald-400">readable</span>
                  ) : (
                    <span className="ml-1 text-rose-400">not a SQLite database</span>
                  )}
                </p>
                <div className="flex gap-1.5 pt-1">
                  <Button variant="primary" size="xs" onClick={() => void addSqlite()} disabled={!sqlite.valid}>
                    <Check /> Add database
                  </Button>
                  <Button variant="ghost" size="xs" onClick={() => setSqlite(null)}>
                    Clear
                  </Button>
                </div>
              </div>
            ) : (
              <>
                <p className="mt-2 text-[11px] leading-relaxed text-ink-subtle">
                  Drop a .db / .sqlite file here, or browse for it. Epoch copies it atomically —
                  safe even while another app is using it.
                </p>
                <Button variant="ghost" size="xs" className="mt-1 -ml-1" onClick={() => void browseSqlite()}>
                  <HardDrive /> Browse files
                </Button>
              </>
            )}
          </div>

          <button
            type="button"
            onClick={() => setModal("add-connection")}
            className="group rounded-lg border border-line bg-panel p-4 text-left transition-colors hover:border-line-strong"
          >
            <div className="flex items-center gap-2">
              <Globe className="size-3.5 text-ink-subtle" />
              <span className="text-[11px] font-medium text-ink">Remote server</span>
            </div>
            <p className="mt-2 text-[11px] leading-relaxed text-ink-subtle">
              Hosted MySQL, MariaDB or PostgreSQL. Remote restores require typing the database
              name to confirm — no accidental overwrites.
            </p>
            <span className="mt-1 inline-flex items-center gap-1 text-[10px] text-blue-400 group-hover:text-blue-300">
              Add connection <Plus className="size-3" />
            </span>
          </button>
        </div>

        <div className="mt-8 flex items-start gap-2 border-t border-line pt-4">
          <Boxes className="mt-px size-3.5 text-ink-subtle" />
          <Note>
            Docker containers are read through <span className="font-mono">docker exec</span> when
            client binaries are missing, so you don't need mysql or psql installed. Credentials are
            encrypted at rest and never leave this machine.
          </Note>
        </div>
      </div>
    </div>
  );
}

function DetectedRow({
  db,
  selected,
  onSelect,
  busy,
  onTrack,
}: {
  db: DetectedDB;
  selected: string;
  onSelect: (database: string) => void;
  busy: boolean;
  onTrack: () => void;
}) {
  const subtitle =
    db.sourceType === "docker"
      ? `${db.dockerContainer}${db.port ? ` · :${db.port}` : ""}${db.image ? ` · ${db.image}` : ""}`
      : db.engine === "sqlite"
        ? db.notes || db.name
        : `${db.host}:${db.port}`;

  return (
    <div className="flex items-center gap-3 px-3 py-2.5">
      <EngineGlyph engine={db.engine} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5">
          <span className="truncate text-xs font-medium text-ink">
            {db.suggestedName || db.name}
          </span>
          <Badge variant="outline">{ENGINE_LABEL[db.engine]}</Badge>
          {db.version ? <span className="font-mono text-[9px] text-ink-subtle">{db.version}</span> : null}
          {db.sourceType === "docker" ? <Badge variant="mono">docker</Badge> : null}
          {db.status && !/^(up|running)/i.test(db.status) ? (
            <Badge variant="warning">{db.status}</Badge>
          ) : null}
        </div>
        <p className="mt-0.5 truncate font-mono text-[10px] text-ink-subtle">{subtitle}</p>
      </div>

      {db.databases.length > 1 ? (
        <div className="flex max-w-[240px] flex-wrap justify-end gap-1">
          {db.databases.slice(0, 3).map((database) => (
            <button
              key={database}
              type="button"
              onClick={() => onSelect(database)}
              className={cn(
                "rounded border px-1.5 py-0.5 font-mono text-[10px]",
                selected === database
                  ? "border-blue-500/40 bg-blue-500/10 text-blue-300"
                  : "border-line bg-app text-ink-muted hover:text-ink",
              )}
            >
              {database}
            </button>
          ))}
          {db.databases.length > 3 ? (
            <span className="self-center font-mono text-[10px] text-ink-subtle">
              +{formatNumber(db.databases.length - 3)}
            </span>
          ) : null}
        </div>
      ) : selected ? (
        <span className="flex items-center gap-1 font-mono text-[10px] text-ink-subtle">
          <Database className="size-3" />
          {selected}
        </span>
      ) : null}

      {db.alreadyTracked ? (
        <Badge variant="success" className="gap-1">
          <Check className="size-2.5" /> Tracked
        </Badge>
      ) : (
        <Button variant="secondary" size="sm" onClick={onTrack} disabled={busy}>
          {busy ? <Spinner className="size-3" /> : <Plus />}
          Track
        </Button>
      )}
    </div>
  );
}
