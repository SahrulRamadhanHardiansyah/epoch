import { useState } from "react";
import { toast } from "sonner";
import { GitBranch, ShieldAlert } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { activeConnection, useApp } from "@/store/app";
import type { Branch, BranchSwitchReport } from "@/types";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@/components/ui/dialog";
import { Badge, Input, Spinner } from "@/components/ui/primitives";
import { Note } from "@/components/common/bits";
import { cn } from "@/lib/utils";

export function SwitchBranchModal({
  branch,
  onClose,
  onSwitched,
}: {
  branch: Branch;
  onClose: () => void;
  onSwitched: (report: BranchSwitchReport) => void | Promise<void>;
}) {
  const conn = activeConnection(useApp.getState());
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);
  const refreshBranches = useApp((s) => s.refreshBranches);
  const [saveCurrent, setSaveCurrent] = useState(true);
  const [confirmName, setConfirmName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (!conn) return null;
  const isRemote = conn.sourceType === "remote";
  const confirmed = !isRemote || confirmName.trim() === conn.database;

  const submit = async () => {
    if (!confirmed || busy) return;
    setBusy(true);
    setError("");
    try {
      const report = await api.switchBranch(
        conn.id,
        branch.id,
        saveCurrent,
        confirmName.trim(),
      );
      toast.success(
        report.skipped
          ? `Already on ${report.branchName}`
          : `Switched to ${report.branchName}`,
        { description: report.message },
      );
      await Promise.all([refreshBranches(), refreshSnapshots()]);
      await onSwitched(report);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <AlertDialog open onOpenChange={(open) => (!open ? onClose() : undefined)}>
      <AlertDialogContent widthClass="max-w-md">
        <div className="space-y-1 border-b border-line px-5 py-4">
          <AlertDialogTitle className="flex items-center gap-2">
            <GitBranch className="size-4 text-blue-400" />
            Switch to {branch.name}?
          </AlertDialogTitle>
          <AlertDialogDescription>
            Epoch replays the branch head onto{" "}
            <span className="font-medium text-ink">{conn.name}</span>, replacing the current
            tables and rows.
          </AlertDialogDescription>
        </div>

        <div className="space-y-4 px-5 py-4">
          <label className="flex items-start gap-2.5">
            <input
              type="checkbox"
              checked={saveCurrent}
              onChange={(e) => setSaveCurrent(e.target.checked)}
              className="mt-0.5 size-3.5 accent-blue-600"
            />
            <span className="text-xs leading-5 text-ink-muted">
              Save the current state as a snapshot first
              <span className="block text-[11px] text-ink-subtle">
                Recommended — you can always come back.
              </span>
            </span>
          </label>

          {isRemote ? (
            <div
              className={cn(
                "space-y-2 rounded-md border border-rose-500/30 bg-rose-500/[0.06] p-3",
              )}
            >
              <div className="flex items-center gap-1.5 text-[11px] font-medium text-rose-300">
                <ShieldAlert className="size-3.5" />
                Remote database
                <Badge variant="remote">{conn.database}</Badge>
              </div>
              <p className="text-[11px] leading-relaxed text-ink-muted">
                Type the database name to confirm. Existing tables on the server will be
                overwritten.
              </p>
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

          {error ? <p className="text-[11px] text-rose-400">{error}</p> : null}
          <Note>
            A hidden safety snapshot is taken automatically before any branch switch.
          </Note>
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-line bg-elevated/40 px-5 py-3">
          <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            disabled={!confirmed || busy}
            onClick={(e) => {
              e.preventDefault();
              void submit();
            }}
            className="min-w-[92px]"
          >
            {busy ? <Spinner className="size-3 text-white" /> : null}
            {busy ? "Switching…" : "Switch branch"}
          </AlertDialogAction>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
