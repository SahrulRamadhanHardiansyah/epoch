import { useState } from "react";
import { toast } from "sonner";
import { History, ShieldAlert, ShieldCheck, TriangleAlert } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { activeConnection, useApp } from "@/store/app";
import type { RestoreReport, Snapshot } from "@/types";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@/components/ui/dialog";
import { Badge, Button, Input, Spinner } from "@/components/ui/primitives";
import { Note } from "@/components/common/bits";
import { formatDateTime, formatNumber, formatRelative } from "@/lib/utils";

export function RestoreModal({
  snapshot,
  onClose,
  onDone,
}: {
  snapshot: Snapshot;
  onClose: () => void;
  onDone?: () => void | Promise<void>;
}) {
  const conn = activeConnection(useApp.getState());
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);
  const refreshBranches = useApp((s) => s.refreshBranches);
  const [confirmName, setConfirmName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [report, setReport] = useState<RestoreReport | null>(null);

  if (!conn) return null;
  const isRemote = conn.sourceType === "remote";
  const confirmed = !isRemote || confirmName.trim() === conn.database;

  const submit = async () => {
    if (busy || !confirmed) return;
    setBusy(true);
    setError("");
    try {
      const result = await api.restoreSnapshot(conn.id, snapshot.id, confirmName.trim());
      setReport(result);
      toast.success("Snapshot restored", { description: result.message });
      await Promise.all([refreshSnapshots(), refreshBranches()]);
      await onDone?.();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <AlertDialog open onOpenChange={(open) => (!open && !busy ? onClose() : undefined)}>
      <AlertDialogContent widthClass="max-w-lg">
        <div className="space-y-1 border-b border-line px-5 py-4">
          <AlertDialogTitle className="flex items-center gap-2">
            <History className="size-4 text-amber-400" />
            {report ? "Restore complete" : "Restore this snapshot?"}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {report
              ? report.message
              : `${conn.name} will be rebuilt from the archive taken ${formatRelative(
                  snapshot.createdAt,
                )}.`}
          </AlertDialogDescription>
        </div>

        <div className="space-y-4 px-5 py-4">
          <div className="rounded-md border border-line bg-app p-3">
            <p className="text-xs font-medium text-ink">
              {snapshot.message || "Snapshot without a message"}
            </p>
            <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[10px] text-ink-subtle">
              <span className="text-blue-400/90">{snapshot.shortId}</span>
              <span>·</span>
              <span>{formatDateTime(snapshot.createdAt)}</span>
              <span>·</span>
              <span>{formatNumber(snapshot.tableCount)} tables</span>
              <span>·</span>
              <span>{formatNumber(snapshot.rowCount)} rows</span>
              <span>·</span>
              <span>{snapshot.branchName}</span>
              {snapshot.isAutoBackup ? <Badge variant="warning">AUTO BACKUP</Badge> : null}
            </div>
          </div>

          {!report ? (
            <div className="flex gap-2 rounded-md border border-amber-500/25 bg-amber-500/[0.05] p-3">
              <TriangleAlert className="mt-px size-3.5 shrink-0 text-amber-400" />
              <p className="text-[11px] leading-relaxed text-ink-muted">
                Current tables are dropped and recreated. Anything written after this
                snapshot will be lost — a hidden safety snapshot is captured first, so this
                step is reversible.
              </p>
            </div>
          ) : (
            <div className="flex gap-2 rounded-md border border-emerald-500/25 bg-emerald-500/[0.06] p-3">
              <ShieldCheck className="mt-px size-3.5 shrink-0 text-emerald-400" />
              <div className="text-[11px] leading-relaxed text-ink-muted">
                <p className="font-medium text-emerald-300">
                  {formatNumber(report.tables)} tables · {formatNumber(report.rows)} rows
                  restored in {Math.round(report.durationMs)} ms
                </p>
                <p className="mt-0.5 text-ink-subtle">
                  {report.verified
                    ? "Row counts verified against the snapshot metadata."
                    : "Restore finished but verification was partial."}
                  {report.backupSnapshotId
                    ? " A safety snapshot of the previous state is in your timeline."
                    : ""}
                </p>
              </div>
            </div>
          )}

          {isRemote && !report ? (
            <div className="space-y-2 rounded-md border border-rose-500/30 bg-rose-500/[0.06] p-3">
              <div className="flex items-center gap-1.5 text-[11px] font-medium text-rose-300">
                <ShieldAlert className="size-3.5" />
                Remote database — type
                <span className="font-mono text-rose-200">{conn.database}</span>
                to unlock
              </div>
              <Input
                value={confirmName}
                onChange={(e) => setConfirmName(e.target.value)}
                placeholder={conn.database}
                autoFocus
                spellCheck={false}
                className="font-mono"
                onKeyDown={(e) => {
                  if (e.key === "Enter") void submit();
                }}
              />
            </div>
          ) : null}

          {error ? <p className="text-[11px] leading-relaxed text-rose-400">{error}</p> : null}
          {!report ? (
            <Note>
              Tip: use Diff first if you want to see exactly what would change.
            </Note>
          ) : null}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-line bg-elevated/40 px-5 py-3">
          {report ? (
            <Button variant="primary" size="md" onClick={onClose}>
              Done
            </Button>
          ) : (
            <>
              <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
              <AlertDialogAction
                tone="danger"
                disabled={!confirmed || busy}
                onClick={(e) => {
                  e.preventDefault();
                  void submit();
                }}
                className="min-w-[120px]"
              >
                {busy ? <Spinner className="size-3 text-white" /> : <History className="size-3.5" />}
                {busy ? "Restoring…" : "Restore snapshot"}
              </AlertDialogAction>
            </>
          )}
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
