import { toast } from "sonner";
import {
  Camera,
  GitFork,
  History,
  Trash2,
  GitCompareArrows,
  ChevronRight,
  Clock,
  FileArchive,
  TriangleAlert,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { useApp } from "@/store/app";
import type { Snapshot } from "@/types";
import { Badge, Button, Separator } from "@/components/ui/primitives";
import { CopyButton, Note } from "@/components/common/bits";
import { Tooltip } from "@/components/ui/menu";
import {
  formatBytes,
  formatDateTime,
  formatDuration,
  formatNumber,
  formatRelative,
  truncationNote,
} from "@/lib/utils";

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-2">
      <dt className="text-[10px] uppercase tracking-wider text-ink-subtle">{label}</dt>
      <dd className="font-mono text-[11px] text-ink-muted">{value}</dd>
    </div>
  );
}

export function SnapshotInspector({
  snapshot,
  onRestore,
  onBranch,
}: {
  snapshot: Snapshot;
  onRestore: (snapshot: Snapshot) => void;
  onBranch: () => void;
}) {
  const snapshots = useApp((s) => s.snapshots);
  const branches = useApp((s) => s.branches);
  const startDiff = useApp((s) => s.startDiff);
  const setFocusedSnapshot = useApp((s) => s.setFocusedSnapshot);
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);
  const refreshBranches = useApp((s) => s.refreshBranches);

  const parent = snapshots.find((s) => s.id === snapshot.parentId);
  const isHead = branches.some((b) => b.isActive && b.headSnapshotId === snapshot.id);

  const remove = async () => {
    const confirmed = window.confirm(
      "Delete this snapshot?\n\nThe archive is removed from this computer. Other snapshots are not affected.",
    );
    if (!confirmed) return;
    try {
      await api.deleteSnapshot(snapshot.id);
      toast.success("Snapshot deleted");
      if (snapshot.id === useApp.getState().focusedSnapshotId) setFocusedSnapshot(null);
      await Promise.all([refreshSnapshots(), refreshBranches()]);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <aside className="flex w-[340px] shrink-0 flex-col border-l border-line bg-panel">
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-line px-3">
        <span className="text-[10px] font-medium uppercase tracking-wider text-ink-subtle">
          Snapshot
        </span>
        <span className="flex items-center gap-1">
          <code className="rounded bg-app px-1.5 py-0.5 font-mono text-[10px] text-blue-400">
            {snapshot.shortId}
          </code>
          <CopyButton value={snapshot.id} label="Copy full hash" />
        </span>
      </div>

      <div className="flex-1 overflow-y-auto">
        <div className="space-y-1 px-4 py-3">
          <p className="text-[13px] font-medium leading-snug text-ink">
            {snapshot.message || <span className="text-ink-subtle">No message</span>}
          </p>
          <p className="text-[11px] text-ink-subtle">
            {formatDateTime(snapshot.createdAt)} · {formatRelative(snapshot.createdAt)}
          </p>
          <div className="flex flex-wrap items-center gap-1 pt-1">
            <Badge variant="outline">{snapshot.branchName}</Badge>
            {snapshot.isAutoBackup ? <Badge variant="warning">AUTO SAFETY</Badge> : null}
            {isHead ? <Badge variant="primary">HEAD</Badge> : null}
            {snapshot.metadataOnly ? <Badge variant="mono">SCHEMA ONLY</Badge> : null}
            {snapshot.rowsTruncated ? (
              <Tooltip label={truncationNote(snapshot)}>
                <Badge variant="warning" className="cursor-default">
                  PARTIAL ROWS
                </Badge>
              </Tooltip>
            ) : null}
          </div>
        </div>

        <div className="space-y-1.5 border-y border-line bg-app/50 px-4 py-3">
          <Stat label="Tables" value={formatNumber(snapshot.tableCount)} />
          <Stat label="Rows" value={formatNumber(snapshot.rowCount)} />
          <Stat label="Archive" value={formatBytes(snapshot.sizeBytes)} />
          <Stat label="Captured in" value={formatDuration(snapshot.durationMs)} />
          <Stat label="Engine" value={snapshot.engine} />
        </div>

        {snapshot.rowsTruncated ? (
          <div className="flex items-start gap-1.5 border-b border-line px-4 py-2.5">
            <TriangleAlert className="mt-px size-3 shrink-0 text-amber-400/90" />
            <p className="text-[10px] leading-relaxed text-ink-subtle">
              {truncationNote(snapshot)}
            </p>
          </div>
        ) : null}

        <div className="space-y-2 px-4 py-3">
          <div className="flex items-center justify-between text-[11px]">
            <span className="flex items-center gap-1.5 text-ink-subtle">
              <Clock className="size-3" /> Parent
            </span>
            {parent ? (
              <button
                type="button"
                onClick={() => setFocusedSnapshot(parent.id)}
                className="flex items-center gap-0.5 font-mono text-[10px] text-blue-400 hover:text-blue-300"
              >
                {parent.shortId}
                <ChevronRight className="size-3" />
              </button>
            ) : (
              <span className="font-mono text-[10px] text-ink-subtle">root</span>
            )}
          </div>
          <div className="flex items-center justify-between text-[11px]">
            <span className="flex items-center gap-1.5 text-ink-subtle">
              <FileArchive className="size-3" /> Archive file
            </span>
            <span
              className="max-w-[180px] truncate font-mono text-[10px] text-ink-subtle"
              title={snapshot.file}
            >
              {snapshot.file ? snapshot.file.split(/[\\/]/).pop() : "—"}
            </span>
          </div>
        </div>

        <div className="space-y-1.5 px-4 pb-4">
          <Button
            variant="primary"
            size="md"
            className="w-full"
            onClick={() => startDiff(snapshot.id, "LIVE")}
          >
            <GitCompareArrows />
            Compare with live database
          </Button>
          <div className="grid grid-cols-2 gap-1.5">
            <Button variant="secondary" size="md" onClick={() => onRestore(snapshot)}>
              <History />
              Restore
            </Button>
            <Button variant="secondary" size="md" onClick={onBranch}>
              <GitFork />
              Branch here
            </Button>
          </div>
          {isHead ? (
            <Note className="pt-1">This snapshot is the head of {snapshot.branchName}.</Note>
          ) : null}
          <div className="pt-1">
            <Button
              variant="destructive-ghost"
              size="sm"
              className="w-full justify-start"
              onClick={() => void remove()}
            >
              <Trash2 />
              Delete snapshot
            </Button>
          </div>
        </div>

        <Separator />
        <div className="flex items-start gap-2 px-4 py-3">
          <Camera className="mt-px size-3 shrink-0 text-ink-subtle" />
          <p className="text-[10px] leading-relaxed text-ink-subtle">
            Snapshots are gzip-compressed SQL dumps stored under your Epoch data folder. Restore
            always keeps a safety copy of the current state.
          </p>
        </div>
      </div>
    </aside>
  );
}
