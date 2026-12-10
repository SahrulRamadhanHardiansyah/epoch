import { useEffect, useMemo, useState, type ReactNode } from "react";
import { toast } from "sonner";
import {
  Boxes,
  Eye,
  EyeOff,
  FolderOpen,
  HardDrive,
  Plug,
  Server,
  ShieldCheck,
  Globe,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { useApp } from "@/store/app";
import type { ConnectionConfig, DetectedDB, Engine, SourceType, TestConnectionResult } from "@/types";
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge, Button, Field, Input, Spinner, Switch } from "@/components/ui/primitives";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Note } from "@/components/common/bits";
import { cn, ENGINE_LABEL, formatNumber } from "@/lib/utils";

const DEFAULT_PORT: Record<Engine, number> = { mysql: 3306, postgres: 5432, sqlite: 0 };

const SOURCES: { id: SourceType; label: string; icon: ReactNode; blurb: string }[] = [
  { id: "docker", label: "Docker", icon: <Boxes className="size-3.5" />, blurb: "A container on this machine" },
  { id: "local", label: "Local", icon: <HardDrive className="size-3.5" />, blurb: "A server running on this machine" },
  { id: "remote", label: "Remote", icon: <Globe className="size-3.5" />, blurb: "A hosted or LAN server" },
];

export function AddConnectionModal() {
  const connections = useApp((s) => s.connections);
  const setModal = useApp((s) => s.setModal);
  const refreshConnections = useApp((s) => s.refreshConnections);
  const selectConnection = useApp((s) => s.selectConnection);

  const draft = useApp((s) => s.draft);
  const setDraft = useApp((s) => s.setDraft);

  const [sourceType, setSourceType] = useState<SourceType>(draft?.sourceType ?? "docker");
  const [engine, setEngine] = useState<Engine>(draft?.engine ?? "mysql");
  const [name, setName] = useState(draft?.name ?? "");
  const [host, setHost] = useState(draft?.host || "127.0.0.1");
  const [port, setPort] = useState(draft?.port || 3306);
  const [username, setUsername] = useState(draft?.username || "root");
  const [password, setPassword] = useState(draft?.password ?? "");
  const [database, setDatabase] = useState(draft?.database ?? "");
  const [container, setContainer] = useState(draft?.dockerContainer ?? "");
  const [filePath, setFilePath] = useState(draft?.filePath ?? "");
  const [useSsl, setUseSsl] = useState(draft?.useSsl ?? false);
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [testing, setTesting] = useState(false);
  const [test, setTest] = useState<TestConnectionResult | null>(null);
  const [detected, setDetected] = useState<DetectedDB[]>([]);
  const [error, setError] = useState("");

  const isSqlite = engine === "sqlite";

  useEffect(() => {
    return () => {
      setDraft(null);
    };
  }, [setDraft]);

  useEffect(() => {
    let cancelled = false;
    api
      .detectLocalDatabases()
      .then((scan) => {
        if (!cancelled) setDetected(scan.databases);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);

  const dockerPicks = useMemo(
    () => detected.filter((d) => d.sourceType === "docker").slice(0, 6),
    [detected],
  );
  const localPicks = useMemo(
    () => detected.filter((d) => d.sourceType === "local" && d.source === "port").slice(0, 6),
    [detected],
  );

  const config: ConnectionConfig = {
    id: "",
    name: name.trim() || database || container || (isSqlite ? "SQLite database" : ""),
    engine,
    sourceType: isSqlite ? "local" : sourceType,
    host: isSqlite ? filePath : host.trim(),
    port: isSqlite ? 0 : Number(port) || 0,
    username: isSqlite ? "" : username.trim(),
    password: isSqlite ? "" : password,
    database: isSqlite ? "" : database.trim(),
    dockerContainer: sourceType === "docker" ? container.trim() : "",
    filePath: isSqlite ? filePath : "",
    useSsl,
  };

  const pickDetected = (db: DetectedDB) => {
    setSourceType(db.sourceType === "remote" ? "remote" : db.sourceType);
    setEngine(db.engine);
    setHost(db.host || "127.0.0.1");
    setPort(db.port || DEFAULT_PORT[db.engine]);
    setUsername(db.username || "root");
    setContainer(db.dockerContainer);
    setDatabase(db.database ?? "");
    setName(db.suggestedName || db.name);
    setTest(null);
  };

  const changeEngine = (next: Engine) => {
    setEngine(next);
    setTest(null);
    if (next === "sqlite") {
      setSourceType("local");
      return;
    }
    setPort(DEFAULT_PORT[next]);
  };

  const runTest = async () => {
    setTesting(true);
    setTest(null);
    setError("");
    try {
      const result = await api.testConnection(config);
      setTest(result);
      if (result.ok && !database && result.databases.length > 0) {
        setDatabase(result.databases[0]);
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setTesting(false);
    }
  };

  const browse = async () => {
    try {
      const file = await api.chooseSQLiteFile();
      if (!file.path) return;
      setFilePath(file.path);
      setEngine("sqlite");
      setName(file.name.replace(/\.(db|sqlite3?|db3)$/i, ""));
      setTest({
        ok: file.valid,
        message: file.error || `Found ${formatNumber(file.tableCount)} tables`,
        version: "SQLite",
        latencyMs: 0,
        databases: [],
      });
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const valid = isSqlite
    ? Boolean(filePath)
    : Boolean(host.trim() && port > 0 && database.trim() && (sourceType !== "docker" || container.trim()));

  const submit = async () => {
    if (!valid || busy) return;
    setBusy(true);
    setError("");
    try {
      const saved = await api.saveConnection(config);
      toast.success(`${saved.name} added`, {
        description: `${ENGINE_LABEL[saved.engine]} · ${saved.database || saved.filePath}`,
      });
      await refreshConnections();
      await selectConnection(saved.id);
      setModal(null);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const duplicate = connections.some(
    (c) =>
      (config.database && c.database === config.database && c.host === config.host && c.port === config.port) ||
      (isSqlite && filePath && c.filePath === filePath),
  );

  return (
    <Dialog open onOpenChange={(open) => (!open && !busy ? setModal(null) : undefined)}>
      <DialogContent widthClass="max-w-xl" className="max-h-[86vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Plug className="size-4 text-blue-400" />
            Add a database
          </DialogTitle>
          <DialogDescription>
            Epoch stores snapshots on this computer. Your database is only read when you take a
            snapshot or restore one.
          </DialogDescription>
        </DialogHeader>

        <DialogBody>
          <div className="flex items-center gap-1.5">
            <Select value={engine} onValueChange={(v) => changeEngine(v as Engine)}>
              <SelectTrigger className="w-[150px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="mysql">MySQL / MariaDB</SelectItem>
                <SelectItem value="postgres">PostgreSQL</SelectItem>
                <SelectItem value="sqlite">SQLite file</SelectItem>
              </SelectContent>
            </Select>
            {!isSqlite ? (
              <div className="flex flex-1 items-center gap-1 rounded-md border border-line bg-app p-0.5">
                {SOURCES.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => {
                      setSourceType(item.id);
                      setTest(null);
                    }}
                    className={cn(
                      "flex h-6 flex-1 items-center justify-center gap-1.5 rounded text-[11px]",
                      sourceType === item.id
                        ? "bg-elevated text-ink"
                        : "text-ink-subtle hover:text-ink-muted",
                    )}
                    title={item.blurb}
                  >
                    {item.icon}
                    {item.label}
                  </button>
                ))}
              </div>
            ) : (
              <Badge variant="mono" className="ml-auto">
                single file
              </Badge>
            )}
          </div>

          {isSqlite ? (
            <div className="space-y-2">
              <Field label="Database file" hint=".db · .sqlite · .sqlite3">
                <div className="flex gap-1.5">
                  <Input
                    value={filePath}
                    onChange={(e) => setFilePath(e.target.value)}
                    placeholder="C:\\path\\to\\database.db"
                    className="font-mono text-[11px]"
                    spellCheck={false}
                  />
                  <Button variant="secondary" onClick={() => void browse()}>
                    <FolderOpen /> Browse
                  </Button>
                </div>
              </Field>
              <Note>
                Epoch snapshots the file atomically — keep the app running is not required, but
                writes during a snapshot are retried.
              </Note>
            </div>
          ) : (
            <>
              {sourceType === "docker" && dockerPicks.length > 0 ? (
                <div className="space-y-1.5">
                  <p className="text-[10px] uppercase tracking-wider text-ink-subtle">
                    Found containers
                  </p>
                  <div className="flex flex-wrap gap-1">
                    {dockerPicks.map((db) => (
                      <button
                        key={db.key}
                        type="button"
                        onClick={() => pickDetected(db)}
                        className={cn(
                          "flex items-center gap-1.5 rounded border px-1.5 py-1 text-[10px]",
                          container === db.dockerContainer
                            ? "border-blue-500/40 bg-blue-500/10 text-blue-300"
                            : "border-line bg-app text-ink-muted hover:border-line-strong hover:text-ink",
                        )}
                      >
                        <Boxes className="size-3" />
                        <span className="font-medium">{db.dockerContainer}</span>
                        <span className="font-mono text-ink-subtle">:{db.port}</span>
                        {db.version ? (
                          <span className="font-mono text-ink-subtle/70">{db.version}</span>
                        ) : null}
                      </button>
                    ))}
                  </div>
                </div>
              ) : null}

              {sourceType === "local" && localPicks.length > 0 ? (
                <div className="space-y-1.5">
                  <p className="text-[10px] uppercase tracking-wider text-ink-subtle">
                    Listening on this machine
                  </p>
                  <div className="flex flex-wrap gap-1">
                    {localPicks.map((db) => (
                      <button
                        key={db.key}
                        type="button"
                        onClick={() => pickDetected(db)}
                        className="flex items-center gap-1.5 rounded border border-line bg-app px-1.5 py-1 text-[10px] text-ink-muted hover:border-line-strong hover:text-ink"
                      >
                        <Server className="size-3" />
                        <span className="font-mono">
                          {db.host}:{db.port}
                        </span>
                        <span>{ENGINE_LABEL[db.engine]}</span>
                      </button>
                    ))}
                  </div>
                </div>
              ) : null}

              <div className="grid grid-cols-2 gap-2">
                {sourceType === "docker" ? (
                  <Field label="Container" className="col-span-2">
                    <Input
                      value={container}
                      onChange={(e) => setContainer(e.target.value)}
                      placeholder="mysql_db"
                      className="font-mono"
                      spellCheck={false}
                    />
                  </Field>
                ) : (
                  <Field label="Host">
                    <Input
                      value={host}
                      onChange={(e) => setHost(e.target.value)}
                      placeholder="127.0.0.1 or db.example.com"
                      className="font-mono"
                      spellCheck={false}
                    />
                  </Field>
                )}
                <Field label="Port">
                  <Input
                    value={port || ""}
                    onChange={(e) => setPort(Number(e.target.value.replace(/\D/g, "")) || 0)}
                    inputMode="numeric"
                    className="font-mono"
                  />
                </Field>
                <Field label="Username">
                  <Input
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder="root"
                    className="font-mono"
                    spellCheck={false}
                    autoComplete="off"
                  />
                </Field>
              </div>

              <div className="grid grid-cols-2 gap-2">
                <Field label="Password" hint="encrypted at rest">
                  <div className="relative">
                    <Input
                      type={showPassword ? "text" : "password"}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder="••••••••"
                      className="pr-8 font-mono"
                      autoComplete="new-password"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword((v) => !v)}
                      className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-ink-subtle hover:text-ink"
                      aria-label={showPassword ? "Hide password" : "Show password"}
                    >
                      {showPassword ? <EyeOff className="size-3" /> : <Eye className="size-3" />}
                    </button>
                  </div>
                </Field>
                <Field label="Database">
                  <Input
                    value={database}
                    onChange={(e) => setDatabase(e.target.value)}
                    placeholder={test?.databases[0] ?? "database name"}
                    className="font-mono"
                    spellCheck={false}
                  />
                </Field>
              </div>

              {test && test.databases.length > 0 ? (
                <div className="flex flex-wrap gap-1">
                  {test.databases.slice(0, 8).map((db) => (
                    <button
                      key={db}
                      type="button"
                      onClick={() => setDatabase(db)}
                      className={cn(
                        "rounded border px-1.5 py-0.5 font-mono text-[10px]",
                        database === db
                          ? "border-blue-500/40 bg-blue-500/10 text-blue-300"
                          : "border-line bg-app text-ink-muted hover:text-ink",
                      )}
                    >
                      {db}
                    </button>
                  ))}
                </div>
              ) : null}

              <div className="flex items-center justify-between rounded-md border border-line bg-app px-3 py-2">
                <div className="flex items-center gap-2">
                  <ShieldCheck className="size-3.5 text-ink-subtle" />
                  <div>
                    <p className="text-[11px] text-ink-muted">Require TLS / SSL</p>
                    <p className="text-[10px] text-ink-subtle">
                      {sourceType === "remote"
                        ? "Enable for hosted databases that require encrypted connections."
                        : "Usually off for local and Docker databases."}
                    </p>
                  </div>
                </div>
                <Switch checked={useSsl} onCheckedChange={setUseSsl} />
              </div>

              <Field label="Name in Epoch" hint="optional">
                <Input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder={database || container || "Production orders"}
                />
              </Field>
            </>
          )}

          {test ? (
            <div
              className={cn(
                "rounded-md border p-2.5 text-[11px]",
                test.ok
                  ? "border-emerald-500/25 bg-emerald-500/[0.06] text-emerald-300"
                  : "border-rose-500/30 bg-rose-500/[0.06] text-rose-300",
              )}
            >
              <p className="font-medium">
                {test.ok ? "Connected" : "Connection failed"}
                {test.version ? ` · ${test.version}` : ""}
                {test.latencyMs > 0 ? ` · ${test.latencyMs} ms` : ""}
              </p>
              <p className="mt-0.5 text-ink-muted">{test.message}</p>
              {test.databases.length > 0 ? (
                <p className="mt-1 font-mono text-[10px] text-ink-subtle">
                  {formatNumber(test.databases.length)} databases available
                </p>
              ) : null}
            </div>
          ) : null}

          {duplicate ? (
            <p className="text-[11px] text-amber-400">
              A connection to this database already exists.
            </p>
          ) : null}
          {error ? <p className="text-[11px] leading-relaxed text-rose-400">{error}</p> : null}
        </DialogBody>

        <DialogFooter className="justify-between">
          <Button variant="ghost" size="md" onClick={() => void runTest()} disabled={testing}>
            {testing ? <Spinner className="size-3" /> : <Plug />}
            Test connection
          </Button>
          <div className="flex items-center gap-2">
            <Button variant="secondary" size="md" onClick={() => setModal(null)} disabled={busy}>
              Cancel
            </Button>
            <Button
              variant="primary"
              size="md"
              onClick={() => void submit()}
              disabled={!valid || busy || duplicate}
            >
              {busy ? <Spinner className="size-3 text-white" /> : null}
              {busy ? "Saving…" : "Add database"}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
