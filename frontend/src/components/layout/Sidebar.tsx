import { useMemo, useState } from "react";
import {
  Check,
  GitBranch,
  HardDrive,
  MoreHorizontal,
  Plus,
  RefreshCw,
  Settings2,
  Trash2,
  Radar,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { cn, formatBytes, plural, SOURCE_LABEL } from "@/lib/utils";
import { activeConnection, connectionGroups, useApp } from "@/store/app";
import type { Branch, Connection } from "@/types";
import { Badge, Button, Spinner } from "@/components/ui/primitives";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Tooltip,
} from "@/components/ui/menu";
import { EngineGlyph, HealthDot, SectionLabel } from "@/components/common/bits";
import { SwitchBranchModal } from "@/components/modals/SwitchBranchModal";

function LogoMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-[19px] shrink-0" aria-hidden>
      <rect x="0.75" y="0.75" width="22.5" height="22.5" rx="5.5" fill="#121216" stroke="#2e2e34" strokeWidth="1" />
      <path d="M5 15.2h14" stroke="#3f3f46" strokeWidth="1.5" strokeLinecap="round" />
      <circle cx="8.1" cy="15.2" r="1.55" fill="#52525b" />
      <circle cx="12" cy="15.2" r="1.9" fill="#3b82f6" />
      <circle cx="15.9" cy="15.2" r="1.55" fill="#a1a1aa" />
      <path d="M12 13.3c.6-2.6 2-4.1 4.1-4.5" stroke="#10b981" strokeWidth="1.35" fill="none" strokeLinecap="round" />
      <circle cx="16.6" cy="8.6" r="1.15" fill="#10b981" />
    </svg>
  );
}

function connectionSubtitle(conn: Connection): string {
  if (conn.engine === "sqlite") {
    const parts = conn.filePath.split(/[\\/]/);
    return parts[parts.length - 1] ?? conn.filePath;
  }
  if (conn.sourceType === "docker") {
    return conn.port > 0 ? `${conn.dockerContainer} · :${conn.port}` : conn.dockerContainer;
  }
  return `${conn.host}:${conn.port}`;
}

export function Sidebar() {
  const connections = useApp((s) => s.connections);
  const activeId = useApp((s) => s.activeConnectionId);
  const health = useApp((s) => s.health);
  const branches = useApp((s) => s.branches);
  const snapshots = useApp((s) => s.snapshots);
  const settings = useApp((s) => s.settings);
  const selectConnection = useApp((s) => s.selectConnection);
  const setModal = useApp((s) => s.setModal);
  const refreshConnections = useApp((s) => s.refreshConnections);
  const refreshBranches = useApp((s) => s.refreshBranches);
  const setBusy = useApp((s) => s.setBusy);
  const setNotice = useApp((s) => s.setNotice);

  const [pendingBranch, setPendingBranch] = useState<Branch | null>(null);
  const [scanning, setScanning] = useState(false);

  const groups = useMemo(() => connectionGroups(connections), [connections]);
  const active = activeConnection(useApp.getState());
  const totalBytes = useMemo(
    () => snapshots.reduce((sum, snap) => sum + snap.sizeBytes, 0),
    [snapshots],
  );

  const scan = async () => {
    setScanning(true);
    setBusy("scan", true);
    try {
      const result = await api.detectLocalDatabases();
      setModal("add-connection");
      setNotice(
        result.databases.length === 0
          ? "No local databases were found. Start a database or add a remote connection."
          : `Found ${plural(result.databases.length, "database")}.`,
      );
    } catch (error) {
      setNotice(errorMessage(error));
    } finally {
      setScanning(false);
      setBusy("scan", false);
      await refreshConnections();
    }
  };

  const removeConnection = async (conn: Connection) => {
    const confirmed = window.confirm(
      `Remove "${conn.name}" from Epoch?\n\nThis deletes its snapshots and branches from this computer. The database itself is not touched.`,
    );
    if (!confirmed) return;
    try {
      await api.deleteConnection(conn.id);
      await refreshConnections();
    } catch (error) {
      setNotice(errorMessage(error));
    }
  };

  const renderConnections = (list: Connection[]) =>
    list.map((conn) => {
      const state = health[conn.id]?.state ?? "unknown";
      const isActive = conn.id === activeId;
      return (
        <div key={conn.id} className="group relative px-1.5">
          <button
            type="button"
            onClick={() => void selectConnection(conn.id)}
            className={cn(
              "flex w-full items-center gap-2 rounded px-1.5 py-1.5 text-left transition-colors",
              isActive
                ? "bg-elevated text-ink"
                : "text-ink-muted hover:bg-elevated/60 hover:text-ink",
            )}
          >
            <EngineGlyph engine={conn.engine} />
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-1.5">
                <span className="truncate text-xs font-medium">{conn.name}</span>
                {conn.sourceType === "remote" ? (
                  <Badge variant="remote" className="px-1 py-0 text-[9px]">
                    REMOTE
                  </Badge>
                ) : null}
              </span>
              <span className="mt-px block truncate font-mono text-[10px] text-ink-subtle">
                {connectionSubtitle(conn)}
              </span>
            </span>
            <HealthDot state={state} className="mr-5" />
          </button>
          <div className="absolute right-2 top-1/2 -translate-y-1/2 opacity-0 transition-opacity group-hover:opacity-100">
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${conn.name}`}>
                  <MoreHorizontal className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{SOURCE_LABEL[conn.sourceType]}</DropdownMenuLabel>
                <DropdownMenuItem
                  onSelect={() => {
                    void api.refreshHealth(conn.id).then(
                      (h) => useApp.getState().setHealth(h),
                      (error: unknown) => setNotice(errorMessage(error)),
                    );
                  }}
                >
                  <RefreshCw /> Check connection
                </DropdownMenuItem>
                {conn.engine === "sqlite" ? (
                  <DropdownMenuItem onSelect={() => void api.revealInFileManager(conn.filePath)}>
                    <HardDrive /> Show file
                  </DropdownMenuItem>
                ) : null}
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  tone="danger"
                  onSelect={() => void removeConnection(conn)}
                >
                  <Trash2 /> Remove from Epoch
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      );
    });

  return (
    <aside
      className={cn(
        "flex shrink-0 flex-col border-r border-line bg-panel",
        settings.compactSidebar ? "w-56" : "w-64",
      )}
    >
      <header className="flex h-12 items-center gap-2 border-b border-line px-3">
        <LogoMark />
        <span className="text-[13px] font-semibold tracking-tight text-ink">Epoch</span>
        <span className="rounded border border-line px-1 font-mono text-[9px] leading-4 text-ink-subtle">
          v0.1
        </span>
        <div className="ml-auto flex items-center gap-0.5">
          <Tooltip label="Scan for databases">
            <Button variant="ghost" size="icon-sm" onClick={() => void scan()} aria-label="Scan">
              {scanning ? <Spinner className="size-3" /> : <Radar className="size-3.5" />}
            </Button>
          </Tooltip>
          <Tooltip label="Add connection">
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={() => setModal("add-connection")}
              aria-label="Add connection"
            >
              <Plus className="size-4" />
            </Button>
          </Tooltip>
        </div>
      </header>

      <div className="flex-1 overflow-y-auto pb-4">
        {connections.length === 0 ? (
          <div className="px-4 py-6">
            <p className="text-xs font-medium text-ink">No databases yet</p>
            <p className="mt-1 text-[11px] leading-relaxed text-ink-subtle">
              Scan for local databases or add a remote server to start saving snapshots.
            </p>
          </div>
        ) : (
          <div className="mt-3 space-y-3">
            {groups.docker.length > 0 ? (
              <div>
                <SectionLabel className="mb-1">
                  <span className="flex items-center gap-1">Docker</span>
                </SectionLabel>
                {renderConnections(groups.docker)}
              </div>
            ) : null}
            {groups.local.length > 0 ? (
              <div>
                <SectionLabel className="mb-1">Local</SectionLabel>
                {renderConnections(groups.local)}
              </div>
            ) : null}
            {groups.remote.length > 0 ? (
              <div>
                <SectionLabel className="mb-1">Remote</SectionLabel>
                {renderConnections(groups.remote)}
              </div>
            ) : null}
          </div>
        )}

        {active ? (
          <div className="mt-5">
            <SectionLabel
              className="mb-1"
              action={
                <Tooltip label="New branch from current snapshot">
                  <button
                    type="button"
                    onClick={() => setModal("new-branch")}
                    className="grid size-5 place-items-center rounded text-ink-subtle hover:bg-elevated hover:text-ink"
                    aria-label="New branch"
                  >
                    <Plus className="size-3" />
                  </button>
                </Tooltip>
              }
            >
              Branches
            </SectionLabel>
            <div className="space-y-px px-1.5">
              {branches.map((branch) => (
                <button
                  key={branch.id}
                  type="button"
                  onClick={() => {
                    if (branch.isActive) return;
                    setPendingBranch(branch);
                  }}
                  className={cn(
                    "flex w-full items-center gap-2 rounded px-1.5 py-1 text-left text-xs",
                    branch.isActive
                      ? "text-ink"
                      : "text-ink-muted hover:bg-elevated/60 hover:text-ink",
                  )}
                >
                  <GitBranch className="size-3 shrink-0 text-ink-subtle" />
                  <span className="min-w-0 flex-1 truncate">{branch.name}</span>
                  <span className="font-mono text-[10px] text-ink-subtle">
                    {branch.snapshotCount}
                  </span>
                  {branch.isActive ? <Check className="size-3 text-blue-400" /> : null}
                </button>
              ))}
              {branches.length === 0 ? (
                <p className="px-1.5 py-1 text-[11px] text-ink-subtle">No branches yet</p>
              ) : null}
            </div>
          </div>
        ) : null}
      </div>

      <footer className="border-t border-line px-2 py-2">
        <div className="flex items-center justify-between">
          <button
            type="button"
            onClick={() => setModal("settings")}
            className="flex items-center gap-2 rounded px-1.5 py-1 text-[11px] text-ink-muted hover:bg-elevated hover:text-ink"
          >
            <Settings2 className="size-3.5" />
            Settings
          </button>
          <span className="flex items-center gap-1 font-mono text-[10px] text-ink-subtle">
            <HardDrive className="size-3" />
            {formatBytes(totalBytes)}
          </span>
        </div>
        <p className="mt-1 px-1.5 text-[10px] text-ink-subtle/70">
          {plural(snapshots.length, "snapshot")} · {plural(branches.length, "branch", "branches")}
        </p>
      </footer>

      {pendingBranch ? (
        <SwitchBranchModal
          branch={pendingBranch}
          onClose={() => setPendingBranch(null)}
          onSwitched={async () => {
            setPendingBranch(null);
            await Promise.all([refreshBranches(), refreshConnections()]);
          }}
        />
      ) : null}
    </aside>
  );
}
