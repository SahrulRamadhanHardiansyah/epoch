import { useEffect, useMemo, useState, type ReactNode } from "react";
import {
  ArrowLeftRight,
  ArrowRight,
  Camera,
  GitCompareArrows,
  Layers,
  TriangleAlert,
  CirclePlus,
  CircleMinus,
  PencilLine,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { useApp } from "@/store/app";
import type { DiffKind, DiffResult, Snapshot } from "@/types";
import { Badge, Button, Spinner } from "@/components/ui/primitives";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Note } from "@/components/common/bits";
import { cn, formatDuration, formatNumber, formatRelative } from "@/lib/utils";
import { ChangePanel } from "./ChangePanel";

export const LIVE = "LIVE";

type TableEntry = {
  name: string;
  schemaKind: DiffKind | null;
  columnChanges: number;
  added: number;
  removed: number;
  modified: number;
};

function entryWeight(entry: TableEntry): number {
  return (
    (entry.schemaKind === "added" || entry.schemaKind === "removed" ? 10 : 0) +
    entry.columnChanges * 2 +
    entry.added +
    entry.removed +
    entry.modified
  );
}

export function DiffView() {
  const conn = useApp((s) => s.connections.find((c) => c.id === s.activeConnectionId) ?? null);
  const snapshots = useApp((s) => s.snapshots);
  const branch = useApp((s) => s.branches.find((b) => b.isActive));
  const storeBase = useApp((s) => s.diffBaseId);
  const storeTarget = useApp((s) => s.diffTargetId);
  const setDiffTargets = useApp((s) => s.setDiffTargets);
  const setModal = useApp((s) => s.setModal);

  const [baseId, setBaseId] = useState(storeBase ?? "");
  const [targetId, setTargetId] = useState(storeTarget || LIVE);
  const [result, setResult] = useState<DiffResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState<string | null>(null);

  useEffect(() => {
    if (!baseId && snapshots.length > 0) {
      const fallback = snapshots[1]?.id ?? snapshots[0].id;
      setBaseId(fallback);
    }
  }, [baseId, snapshots]);

  useEffect(() => {
    if (!conn || !baseId || !targetId) return;
    if (baseId === targetId) {
      setError("Pick two different states to compare.");
      setResult(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError("");
    api
      .compareSnapshots(conn.id, baseId, targetId)
      .then((r) => {
        if (cancelled) return;
        setResult(r);
        setDiffTargets(baseId, targetId);
      })
      .catch((e: unknown) => {
        if (!cancelled) {
          setResult(null);
          setError(errorMessage(e));
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [conn, baseId, targetId, setDiffTargets]);

  const entries = useMemo<TableEntry[]>(() => {
    if (!result) return [];
    const map = new Map<string, TableEntry>();
    // Every slice may arrive as null: Go marshals empty slices that way.
    (result.schema?.tables ?? []).forEach((table) => {
      map.set(table.name, {
        name: table.name,
        schemaKind: table.kind,
        columnChanges: (table.columns ?? []).filter((c) => c.kind !== "same").length,
        added: 0,
        removed: 0,
        modified: 0,
      });
    });
    (result.data ?? []).forEach((diff) => {
      const entry =
        map.get(diff.table) ??
        ({
          name: diff.table,
          schemaKind: null,
          columnChanges: 0,
          added: 0,
          removed: 0,
          modified: 0,
        } satisfies TableEntry);
      entry.added = diff.addedCount;
      entry.removed = diff.removedCount;
      entry.modified = diff.modifiedCount;
      map.set(diff.table, entry);
    });
    return [...map.values()]
      .filter((entry) => entryWeight(entry) > 0)
      .sort((a, b) => entryWeight(b) - entryWeight(a) || a.name.localeCompare(b.name));
  }, [result]);

  useEffect(() => {
    if (entries.length === 0) {
      setSelected(null);
      return;
    }
    if (!selected || !entries.some((entry) => entry.name === selected)) {
      setSelected(entries[0].name);
    }
  }, [entries, selected]);

  const baseSnapshot = snapshots.find((s) => s.id === baseId);
  const targetSnapshot = snapshots.find((s) => s.id === targetId);

  if (!conn) return null;

  if (snapshots.length === 0) {
    return (
      <div className="grid h-full place-items-center px-6">
        <div className="max-w-sm text-center">
          <GitCompareArrows className="mx-auto size-5 text-ink-subtle" />
          <p className="mt-2 text-sm font-medium text-ink">Nothing to compare yet</p>
          <p className="mt-1 text-xs leading-relaxed text-ink-subtle">
            Save a snapshot first. Then you can compare it against the live database or any other
            snapshot to see exactly which tables, columns and rows changed.
          </p>
          <Button variant="primary" size="md" className="mt-4" onClick={() => setModal("save-snapshot")}>
            <Camera /> Save snapshot
          </Button>
        </div>
      </div>
    );
  }

  const swap = () => {
    if (targetId === LIVE) return;
    setBaseId(targetId);
    setTargetId(baseId);
  };

  const tableDiff = result?.schema.tables?.find((t) => t.name === selected) ?? null;
  const dataDiff = result?.data?.find((d) => d.table === selected) ?? null;
  const summary = result?.summary;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line bg-panel/60 px-3">
        <StateSelect
          label="Base"
          value={baseId}
          onChange={setBaseId}
          snapshots={snapshots}
          allowLive={false}
        />
        <div className="flex items-center gap-0.5">
          <ArrowRight className="size-3 text-ink-subtle" />
        </div>
        <StateSelect
          label="Compare to"
          value={targetId}
          onChange={setTargetId}
          snapshots={snapshots}
          allowLive
        />
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={swap}
          disabled={targetId === LIVE}
          aria-label="Swap sides"
          title={targetId === LIVE ? "Live is always the right side" : "Swap"}
        >
          <ArrowLeftRight className="size-3.5" />
        </Button>

        {loading ? (
          <span className="flex items-center gap-1.5 text-[10px] text-ink-subtle">
            <Spinner className="size-3" /> Comparing…
          </span>
        ) : null}

        <div className="ml-auto flex items-center gap-1.5">
          {summary ? (
            <>
              <SummaryChip
                tone="added"
                icon={<CirclePlus className="size-3" />}
                value={summary.tablesAdded}
                label="tables"
              />
              <SummaryChip
                tone="removed"
                icon={<CircleMinus className="size-3" />}
                value={summary.tablesRemoved}
                label="tables"
              />
              <SummaryChip
                tone="modified"
                icon={<PencilLine className="size-3" />}
                value={summary.tablesModified}
                label="tables"
              />
              <span className="mx-1 h-3 w-px bg-line" />
              <span className="font-mono text-[10px] text-ink-subtle">
                {summary.rowsAdded > 0 ? `+${formatNumber(summary.rowsAdded)} ` : ""}
                {summary.rowsRemoved > 0 ? `−${formatNumber(summary.rowsRemoved)} ` : ""}
                {summary.rowsModified > 0 ? `~${formatNumber(summary.rowsModified)} ` : ""}
                rows
              </span>
            </>
          ) : null}
          {result ? (
            <span className="font-mono text-[10px] text-ink-subtle/60">
              {formatDuration(summary?.durationMs ?? 0)}
            </span>
          ) : null}
        </div>
      </div>

      {error ? (
        <div className="flex items-center gap-2 border-b border-rose-500/20 bg-rose-500/[0.06] px-3 py-2 text-[11px] text-rose-300">
          <TriangleAlert className="size-3.5 shrink-0" />
          {error}
        </div>
      ) : null}

      {result && result.warnings && result.warnings.length > 0 ? (
        <div className="border-b border-amber-500/20 bg-amber-500/[0.05] px-3 py-2">
          {result.warnings.map((warning) => (
            <p key={warning} className="flex items-start gap-1.5 text-[10px] leading-relaxed text-amber-300">
              <TriangleAlert className="mt-px size-3 shrink-0" />
              {warning}
            </p>
          ))}
        </div>
      ) : null}

      <div className="flex min-h-0 flex-1">
        <div className="flex w-56 shrink-0 flex-col border-r border-line bg-panel/40">
          <div className="flex h-8 items-center justify-between border-b border-line px-3">
            <span className="text-[10px] font-medium uppercase tracking-wider text-ink-subtle">
              Changed tables
            </span>
            <span className="font-mono text-[10px] text-ink-subtle">{entries.length}</span>
          </div>
          <div className="flex-1 overflow-y-auto p-1.5">
            {loading && !result ? (
              <div className="space-y-1.5 p-1">
                {Array.from({ length: 6 }).map((_, index) => (
                  <div key={index} className="h-6 animate-pulse rounded bg-elevated/60" />
                ))}
              </div>
            ) : entries.length === 0 && result ? (
              <p className="px-2 py-3 text-[11px] leading-relaxed text-ink-subtle">
                No changes between these states.
              </p>
            ) : (
              entries.map((entry) => (
                <button
                  key={entry.name}
                  type="button"
                  onClick={() => setSelected(entry.name)}
                  className={cn(
                    "flex w-full items-center gap-1.5 rounded px-2 py-1.5 text-left",
                    selected === entry.name
                      ? "bg-elevated text-ink"
                      : "text-ink-muted hover:bg-elevated/50 hover:text-ink",
                  )}
                >
                  <span className="min-w-0 flex-1 truncate font-mono text-[11px]">{entry.name}</span>
                  {entry.schemaKind === "added" ? <Badge variant="success">new</Badge> : null}
                  {entry.schemaKind === "removed" ? <Badge variant="danger">dropped</Badge> : null}
                  {entry.schemaKind === "modified" || entry.schemaKind === "type-changed" ? (
                    <Layers className="size-3 text-amber-400" />
                  ) : null}
                  <span className="flex shrink-0 items-center gap-1 font-mono text-[10px]">
                    {entry.added > 0 ? <span className="text-emerald-400">+{entry.added}</span> : null}
                    {entry.removed > 0 ? <span className="text-rose-400">−{entry.removed}</span> : null}
                    {entry.modified > 0 ? <span className="text-amber-400">~{entry.modified}</span> : null}
                  </span>
                </button>
              ))
            )}
          </div>
          {result ? (
            <div className="border-t border-line px-3 py-2 text-[10px] leading-relaxed text-ink-subtle">
              <p className="truncate" title={baseSnapshot?.message}>
                {baseSnapshot ? `${baseSnapshot.shortId} ${formatRelative(baseSnapshot.createdAt)}` : "—"}
              </p>
              <p className="truncate" title={targetSnapshot?.message ?? "Live database"}>
                {targetSnapshot
                  ? `${targetSnapshot.shortId} ${formatRelative(targetSnapshot.createdAt)}`
                  : `live · ${branch?.name ?? "current branch"}`}
              </p>
            </div>
          ) : null}
        </div>

        <div className="min-w-0 flex-1 overflow-y-auto bg-app">
          {result && entries.length === 0 ? (
            <div className="grid h-full place-items-center px-6">
              <div className="text-center">
                <p className="text-sm font-medium text-ink">No differences</p>
                <p className="mt-1 max-w-xs text-xs leading-relaxed text-ink-subtle">
                  Schema and row data are identical between {baseSnapshot?.shortId ?? "base"} and{" "}
                  {targetSnapshot?.shortId ?? "the live database"}.
                </p>
                <div className="mt-3 flex justify-center gap-4 font-mono text-[10px] text-ink-subtle">
                  <span>{formatNumber(result.base.totalRows)} rows</span>
                  <span>{baseSnapshot?.engine.toUpperCase() ?? ""}</span>
                </div>
              </div>
            </div>
          ) : result ? (
            <ChangePanel tableDiff={tableDiff} dataDiff={dataDiff} />
          ) : !loading && !error ? (
            <div className="grid h-full place-items-center">
              <Note>Choose two states above to compare.</Note>
            </div>
          ) : null}
        </div>
      </div>
    </div>
  );
}

function StateSelect({
  label,
  value,
  onChange,
  snapshots,
  allowLive,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  snapshots: Snapshot[];
  allowLive: boolean;
}) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="text-[10px] uppercase tracking-wider text-ink-subtle">{label}</span>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger className="h-7 w-[240px] text-[11px]">
          <SelectValue placeholder="Select a state" />
        </SelectTrigger>
        <SelectContent>
          {allowLive ? (
            <SelectItem value={LIVE}>
              <span className="flex items-center gap-1.5">
                <span className="size-1.5 rounded-full bg-emerald-400" />
                Live database
              </span>
            </SelectItem>
          ) : null}
          {snapshots.map((snapshot) => (
            <SelectItem key={snapshot.id} value={snapshot.id}>
              <span className="flex items-center gap-1.5">
                <span className="font-mono text-blue-400">{snapshot.shortId}</span>
                <span className="max-w-[150px] truncate text-ink-muted">
                  {snapshot.message || "Snapshot"}
                </span>
              </span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

function SummaryChip({
  tone,
  icon,
  value,
  label,
}: {
  tone: "added" | "removed" | "modified";
  icon: ReactNode;
  value: number;
  label: string;
}) {
  if (value === 0) return null;
  return (
    <span
      className={cn(
        "flex items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[10px]",
        tone === "added" && "border-emerald-500/25 bg-emerald-500/10 text-emerald-400",
        tone === "removed" && "border-rose-500/25 bg-rose-500/10 text-rose-400",
        tone === "modified" && "border-amber-500/25 bg-amber-500/10 text-amber-400",
      )}
    >
      {icon}
      {formatNumber(value)}
      <span className="hidden font-sans text-[9px] opacity-70 xl:inline">{label}</span>
    </span>
  );
}
