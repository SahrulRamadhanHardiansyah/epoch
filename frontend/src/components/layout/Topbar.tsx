import { useState } from "react";
import {
  Camera,
  ChevronDown,
  GitBranch,
  RefreshCw,
  Database,
} from "lucide-react";
import { useApp } from "@/store/app";
import { api, errorMessage } from "@/lib/api";
import type { Branch, WorkspaceView } from "@/types";
import { cn, ENGINE_LABEL, healthDotClass } from "@/lib/utils";
import { Badge, Button, Spinner } from "@/components/ui/primitives";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  DropdownMenu,
  DropdownMenuCheckItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Tooltip,
} from "@/components/ui/menu";
import { EngineGlyph, KeyHint } from "@/components/common/bits";
import { SwitchBranchModal } from "@/components/modals/SwitchBranchModal";

const VIEWS: { id: WorkspaceView; label: string; hint: string }[] = [
  { id: "timeline", label: "Timeline", hint: "Snapshot history" },
  { id: "diff", label: "Diff", hint: "Compare two states" },
  { id: "erd", label: "Schema", hint: "Entity relationship diagram" },
];

export function Topbar() {
  const connections = useApp((s) => s.connections);
  const activeId = useApp((s) => s.activeConnectionId);
  const conn = connections.find((c) => c.id === activeId) ?? null;
  const health = useApp((s) => (conn ? s.health[conn.id] : undefined));
  const branches = useApp((s) => s.branches);
  const view = useApp((s) => s.view);
  const setView = useApp((s) => s.setView);
  const setModal = useApp((s) => s.setModal);
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);
  const setHealth = useApp((s) => s.setHealth);
  const setNotice = useApp((s) => s.setNotice);
  const branch = branches.find((b) => b.isActive) ?? null;

  const [pendingBranch, setPendingBranch] = useState<Branch | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  if (!conn) {
    return (
      <header className="flex h-11 shrink-0 items-center border-b border-line bg-panel px-4">
        <span className="flex items-center gap-2 text-xs text-ink-muted">
          <Database className="size-3.5 text-ink-subtle" />
          Epoch
        </span>
        <span className="ml-2 text-[11px] text-ink-subtle">
          {connections.length === 0 ? "No database selected" : "Select a database"}
        </span>
      </header>
    );
  }

  const refresh = async () => {
    setRefreshing(true);
    try {
      const [h] = await Promise.all([
        api.refreshHealth(conn.id),
        refreshSnapshots(),
      ]);
      setHealth(h);
    } catch (error) {
      setNotice(errorMessage(error));
    } finally {
      setRefreshing(false);
    }
  };

  const healthState = health?.state ?? "unknown";
  const latency = health?.latencyMs ?? 0;

  return (
    <header className="flex h-11 shrink-0 items-center gap-3 border-b border-line bg-panel px-3">
      <div className="flex min-w-0 items-center gap-2">
        <EngineGlyph engine={conn.engine} size="sm" />
        <span className="max-w-[220px] truncate text-[13px] font-medium tracking-tight text-ink">
          {conn.name}
        </span>
        {conn.sourceType === "remote" ? <Badge variant="remote">REMOTE</Badge> : null}
        <span className="hidden font-mono text-[10px] text-ink-subtle lg:inline">
          {ENGINE_LABEL[conn.engine]}
        </span>
      </div>

      {branch ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className={cn(
                "flex h-6 items-center gap-1.5 rounded border border-line bg-app px-1.5",
                "text-[11px] text-ink-muted hover:border-line-strong hover:text-ink",
              )}
            >
              <GitBranch className="size-3 text-ink-subtle" />
              <span className="max-w-[140px] truncate font-medium">{branch.name}</span>
              <ChevronDown className="size-3 text-ink-subtle" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="min-w-[220px]">
            <DropdownMenuLabel>Branches</DropdownMenuLabel>
            {branches.map((b) => (
              <DropdownMenuCheckItem
                key={b.id}
                checked={b.isActive}
                onSelect={() => {
                  if (!b.isActive) setPendingBranch(b);
                }}
              >
                <span className="flex-1 truncate">{b.name}</span>
                <span className="font-mono text-[10px] text-ink-subtle">{b.snapshotCount}</span>
              </DropdownMenuCheckItem>
            ))}
            <DropdownMenuSeparator />
            <DropdownMenuCheckItem
              checked={false}
              onSelect={() => setModal("new-branch")}
            >
              <GitBranch className="text-ink-subtle" /> New branch…
            </DropdownMenuCheckItem>
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}

      <div className="mx-auto flex items-center">
        <Tabs value={view} onValueChange={(v) => setView(v as WorkspaceView)}>
          <TabsList>
            {VIEWS.map((item) => (
              <TabsTrigger key={item.id} value={item.id} title={item.hint}>
                {item.label}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      </div>

      <div className="flex items-center gap-1.5">
        <Tooltip
          label={
            health
              ? `${health.message || healthState}${latency ? ` · ${latency} ms` : ""}${
                  health.version ? ` · ${health.version}` : ""
                }`
              : "Connection status unknown"
          }
        >
          <span className="mr-1 flex items-center gap-1.5 rounded px-1.5 py-1 text-[10px] text-ink-subtle">
            <span
              className={cn("size-1.5 rounded-full", healthDotClass(healthState))}
              aria-hidden
            />
            <span className="hidden xl:inline">
              {healthState === "connected"
                ? latency > 0
                  ? `${latency} ms`
                  : "Online"
                : healthState === "error"
                  ? "Error"
                  : healthState === "offline"
                    ? "Offline"
                    : "…"}
            </span>
          </span>
        </Tooltip>

        <Tooltip label="Refresh">
          <Button
            variant="ghost"
            size="icon"
            onClick={() => void refresh()}
            aria-label="Refresh"
            disabled={refreshing}
          >
            {refreshing ? <Spinner className="size-3" /> : <RefreshCw className="size-3.5" />}
          </Button>
        </Tooltip>

        <Button
          variant="primary"
          size="sm"
          onClick={() => setModal("save-snapshot")}
          className="ml-0.5"
        >
          <Camera />
          Save snapshot
          <KeyHint keys={["Ctrl", "S"]} />
        </Button>
      </div>

      <span className="sr-only">{connections.length} known connections</span>

      {pendingBranch ? (
        <SwitchBranchModal
          branch={pendingBranch}
          onClose={() => setPendingBranch(null)}
          onSwitched={async () => setPendingBranch(null)}
        />
      ) : null}
    </header>
  );
}
