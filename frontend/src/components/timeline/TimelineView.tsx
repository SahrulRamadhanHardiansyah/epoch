import { useMemo, useState } from "react";
import {
  Camera,
  ChevronDown,
  GitBranch,
  GitCompareArrows,
  History,
  Info,
  Search,
  MoreHorizontal,
  GitFork,
  Trash2,
  Filter,
} from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage } from "@/lib/api";
import { useApp } from "@/store/app";
import type { Snapshot } from "@/types";
import { Badge, Button } from "@/components/ui/primitives";
import {
  DropdownMenu,
  DropdownMenuCheckItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Tooltip,
} from "@/components/ui/menu";
import { formatBytes, formatNumber, formatRelative, plural, truncationNote } from "@/lib/utils";
import { branchColor, laneWidth, ROW_HEIGHT, SnapshotGraph } from "./SnapshotGraph";
import { SnapshotInspector } from "./SnapshotInspector";
import { RestoreModal } from "@/components/modals/RestoreModal";
import { KeyHint } from "@/components/common/bits";

export function TimelineView() {
  const snapshots = useApp((s) => s.snapshots);
  const branches = useApp((s) => s.branches);
  const activeId = useApp((s) => s.activeConnectionId);
  const focusedId = useApp((s) => s.focusedSnapshotId);
  const setFocusedSnapshot = useApp((s) => s.setFocusedSnapshot);
  const startDiff = useApp((s) => s.startDiff);
  const setModal = useApp((s) => s.setModal);
  const setDiffTargets = useApp((s) => s.setDiffTargets);
  const setView = useApp((s) => s.setView);
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);
  const refreshBranches = useApp((s) => s.refreshBranches);

  const [branchFilter, setBranchFilter] = useState<string>("all");
  const [query, setQuery] = useState("");
  const [restoring, setRestoring] = useState<Snapshot | null>(null);

  const conn = useApp.getState().connections.find((c) => c.id === activeId) ?? null;

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return snapshots.filter((snapshot) => {
      if (branchFilter !== "all" && snapshot.branchId !== branchFilter) return false;
      if (!q) return true;
      return (
        snapshot.message.toLowerCase().includes(q) ||
        snapshot.shortId.toLowerCase().includes(q) ||
        snapshot.branchName.toLowerCase().includes(q)
      );
    });
  }, [snapshots, branchFilter, query]);

  const focused =
    visible.find((s) => s.id === focusedId) ?? visible[0] ?? null;
  const gutter = laneWidth(branches.length) + 6;
  const filterBranch = branches.find((b) => b.id === branchFilter);

  const deleteSnapshot = async (snapshot: Snapshot) => {
    if (!window.confirm(`Delete snapshot ${snapshot.shortId}? This removes the archive only.`)) return;
    try {
      await api.deleteSnapshot(snapshot.id);
      toast.success("Snapshot deleted");
      await Promise.all([refreshSnapshots(), refreshBranches()]);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  if (!conn) return null;

  return (
    <div className="flex h-full min-h-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line bg-panel/60 px-3">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex h-6 items-center gap-1.5 rounded border border-line bg-app px-2 text-[11px] text-ink-muted hover:text-ink"
              >
                <Filter className="size-3 text-ink-subtle" />
                {filterBranch ? (
                  <span className="flex items-center gap-1.5">
                    <span
                      className="size-1.5 rounded-full"
                      style={{ backgroundColor: branchColor(branches.indexOf(filterBranch)) }}
                    />
                    {filterBranch.name}
                  </span>
                ) : (
                  "All branches"
                )}
                <ChevronDown className="size-3 text-ink-subtle" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start">
              <DropdownMenuLabel>Show history from</DropdownMenuLabel>
              <DropdownMenuCheckItem
                checked={branchFilter === "all"}
                onSelect={() => setBranchFilter("all")}
              >
                All branches
              </DropdownMenuCheckItem>
              <DropdownMenuSeparator />
              {branches.map((branch) => (
                <DropdownMenuCheckItem
                  key={branch.id}
                  checked={branchFilter === branch.id}
                  onSelect={() => setBranchFilter(branch.id)}
                >
                  <span className="flex-1 truncate">{branch.name}</span>
                  <span className="font-mono text-[10px] text-ink-subtle">
                    {branch.snapshotCount}
                  </span>
                </DropdownMenuCheckItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          <div className="relative">
            <Search className="pointer-events-none absolute left-2 top-1/2 size-3 -translate-y-1/2 text-ink-subtle" />
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search messages and hashes"
              className="h-6 w-56 rounded border border-line bg-app pl-7 pr-2 text-[11px] text-ink placeholder:text-ink-subtle/70 focus:border-blue-500/50 focus:outline-none"
              spellCheck={false}
            />
          </div>

          <span className="ml-auto flex items-center gap-2 text-[10px] text-ink-subtle">
            {visible.length !== snapshots.length ? (
              <span>
                {visible.length} of {snapshots.length}
              </span>
            ) : (
              <span>{plural(snapshots.length, "snapshot")}</span>
            )}
            <span className="text-ink-subtle/40">·</span>
            <span>newest first</span>
          </span>
        </div>

        {visible.length === 0 ? (
          <EmptyTimeline
            hasSnapshots={snapshots.length > 0}
            onSave={() => setModal("save-snapshot")}
            onClear={() => {
              setQuery("");
              setBranchFilter("all");
            }}
          />
        ) : (
          <div className="relative min-h-0 flex-1 overflow-y-auto">
            <div className="relative" style={{ minHeight: visible.length * ROW_HEIGHT }}>
              <SnapshotGraph snapshots={visible} branches={branches} focusedId={focused?.id ?? null} />
              {visible.map((snapshot, index) => {
                const head = branches.find(
                  (b) => b.isActive && b.headSnapshotId === snapshot.id,
                );
                const isFocused = snapshot.id === focused?.id;
                return (
                  <div
                    key={snapshot.id}
                    role="button"
                    tabIndex={0}
                    onClick={() => setFocusedSnapshot(snapshot.id)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") setFocusedSnapshot(snapshot.id);
                    }}
                    className={
                      "group relative flex cursor-default items-center gap-2 pr-2 transition-colors " +
                      (isFocused
                        ? "bg-blue-500/[0.055]"
                        : "hover:bg-elevated/30")
                    }
                    style={{ height: ROW_HEIGHT, paddingLeft: gutter + 4 }}
                  >
                    {isFocused ? (
                      <span className="absolute left-0 top-0 h-full w-px bg-blue-500" />
                    ) : null}
                    <div className="min-w-0 flex-1 py-2">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-[12.5px] font-medium text-ink">
                          {snapshot.message || (
                            <span className="font-normal italic text-ink-subtle">
                              No message
                            </span>
                          )}
                        </span>
                        {head ? <Badge variant="primary">HEAD</Badge> : null}
                        {snapshot.isAutoBackup ? (
                          <Badge variant="warning">AUTO SAFETY</Badge>
                        ) : null}
                        {snapshot.metadataOnly ? <Badge variant="mono">SCHEMA</Badge> : null}
                      </div>
                      <div className="mt-1 flex items-center gap-1.5 font-mono text-[10px] text-ink-subtle">
                        <span className="text-blue-400/80">{snapshot.shortId}</span>
                        <span className="text-ink-subtle/40">·</span>
                        <span className="flex items-center gap-1">
                          <GitBranch className="size-2.5" />
                          {snapshot.branchName}
                        </span>
                        <span className="text-ink-subtle/40">·</span>
                        <span>{formatNumber(snapshot.tableCount)} tables</span>
                        <span className="text-ink-subtle/40">·</span>
                        <span>{formatNumber(snapshot.rowCount)} rows</span>
                        {snapshot.rowsTruncated ? (
                          <Tooltip label={truncationNote(snapshot)}>
                            <Badge
                              variant="warning"
                              className="cursor-default px-1 py-0 text-[9px] leading-4"
                            >
                              PARTIAL ROWS
                            </Badge>
                          </Tooltip>
                        ) : null}
                        <span className="text-ink-subtle/40">·</span>
                        <span>{formatBytes(snapshot.sizeBytes)}</span>
                      </div>
                    </div>

                    <span className="shrink-0 text-[10px] text-ink-subtle/80">
                      {formatRelative(snapshot.createdAt)}
                    </span>

                    <div className="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
                      <Tooltip label="Compare with live">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label="Compare with live"
                          onClick={(e) => {
                            e.stopPropagation();
                            startDiff(snapshot.id, "LIVE");
                          }}
                        >
                          <GitCompareArrows className="size-3.5" />
                        </Button>
                      </Tooltip>
                      <Tooltip label="Restore this snapshot">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label="Restore"
                          onClick={(e) => {
                            e.stopPropagation();
                            setRestoring(snapshot);
                          }}
                        >
                          <History className="size-3.5" />
                        </Button>
                      </Tooltip>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label="More actions"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <MoreHorizontal className="size-3.5" />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          <DropdownMenuLabel>
                            {snapshot.shortId} · {snapshot.branchName}
                          </DropdownMenuLabel>
                          <DropdownMenuItem
                            onSelect={() => {
                              setDiffTargets(snapshots[index + 1]?.id ?? snapshot.id, snapshot.id);
                              setView("diff");
                            }}
                          >
                            <Info /> Show changes from previous
                          </DropdownMenuItem>
                          <DropdownMenuItem
                            onSelect={() => {
                              setFocusedSnapshot(snapshot.id);
                              setModal("new-branch");
                            }}
                          >
                            <GitFork /> Branch from here
                          </DropdownMenuItem>
                          <DropdownMenuSeparator />
                          <DropdownMenuItem tone="danger" onSelect={() => void deleteSnapshot(snapshot)}>
                            <Trash2 /> Delete snapshot
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        )}
      </div>

      {focused ? (
        <SnapshotInspector
          snapshot={focused}
          onRestore={setRestoring}
          onBranch={() => {
            setFocusedSnapshot(focused.id);
            setModal("new-branch");
          }}
        />
      ) : null}

      {restoring ? (
        <RestoreModal
          snapshot={restoring}
          onClose={() => setRestoring(null)}
          onDone={() => setRestoring(null)}
        />
      ) : null}
    </div>
  );
}

function EmptyTimeline({
  hasSnapshots,
  onSave,
  onClear,
}: {
  hasSnapshots: boolean;
  onSave: () => void;
  onClear: () => void;
}) {
  if (hasSnapshots) {
    return (
      <div className="grid flex-1 place-items-center px-6">
        <div className="max-w-sm text-center">
          <p className="text-sm font-medium text-ink">No snapshots match</p>
          <p className="mt-1 text-xs leading-relaxed text-ink-subtle">
            Try a different search term or show all branches.
          </p>
          <Button variant="secondary" size="md" className="mt-4" onClick={onClear}>
            Clear filters
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="grid flex-1 place-items-center px-6">
      <div className="w-full max-w-md">
        <div className="mb-4 flex items-center gap-2">
          <span className="grid size-8 place-items-center rounded-md border border-line bg-panel">
            <Camera className="size-4 text-ink-subtle" />
          </span>
          <div>
            <p className="text-sm font-medium text-ink">Your timeline is empty</p>
            <p className="text-[11px] text-ink-subtle">This is the starting point of your history.</p>
          </div>
        </div>
        <p className="text-xs leading-relaxed text-ink-muted">
          A snapshot is a compressed copy of the schema and rows. Save one before running a
          migration, importing data, or editing risky tables — then restore it in one click if
          anything breaks.
        </p>
        <div className="mt-4 flex items-center gap-2">
          <Button variant="primary" size="md" onClick={onSave}>
            <Camera />
            Save first snapshot
            <KeyHint keys={["Ctrl", "S"]} />
          </Button>
          <span className="text-[10px] text-ink-subtle">Takes a few seconds for small databases.</span>
        </div>
        <div className="mt-6 space-y-2 border-t border-line pt-4 text-[11px] text-ink-subtle">
          <p className="flex items-center gap-2">
            <History className="size-3" /> Restore any snapshot in one click
          </p>
          <p className="flex items-center gap-2">
            <GitCompareArrows className="size-3" /> See schema and row changes before restoring
          </p>
          <p className="flex items-center gap-2">
            <GitBranch className="size-3" /> Branch history to experiment safely
          </p>
        </div>
      </div>
    </div>
  );
}
