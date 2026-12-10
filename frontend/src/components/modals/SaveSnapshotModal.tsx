import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Camera, GitBranch } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { activeBranch, activeConnection, useApp } from "@/store/app";
import type { Snapshot } from "@/types";
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge, Button, Input, Label, Spinner } from "@/components/ui/primitives";
import { Note } from "@/components/common/bits";
import { formatNumber } from "@/lib/utils";

export function SaveSnapshotModal() {
  const conn = activeConnection(useApp.getState());
  const branch = activeBranch(useApp.getState());
  const settings = useApp((s) => s.settings);
  const snapshots = useApp((s) => s.snapshots);
  const setModal = useApp((s) => s.setModal);
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);
  const refreshBranches = useApp((s) => s.refreshBranches);
  const setFocusedSnapshot = useApp((s) => s.setFocusedSnapshot);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<Snapshot | null>(null);

  useEffect(() => {
    if (conn) {
      const suffix = snapshots.length === 0 ? "Initial snapshot" : "";
      setMessage(suffix);
    }
  }, [conn, snapshots.length]);

  if (!conn) return null;

  const submit = async () => {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const snapshot = await api.createSnapshot(conn.id, message.trim());
      setResult(snapshot);
      toast.success("Snapshot saved", {
        description: `${formatNumber(snapshot.tableCount)} tables · ${formatNumber(
          snapshot.rowCount,
        )} rows · ${snapshot.shortId}`,
      });
      await Promise.all([refreshSnapshots(), refreshBranches()]);
      setFocusedSnapshot(snapshot.id);
      window.setTimeout(() => setModal(null), 650);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => (!open && !busy ? setModal(null) : undefined)}>
      <DialogContent widthClass="max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Camera className="size-4 text-blue-400" />
            Save a snapshot
          </DialogTitle>
          <DialogDescription>
            Captures the full schema and data of {conn.name} into a compressed archive on
            this computer.
          </DialogDescription>
        </DialogHeader>

        <DialogBody>
          <div className="flex items-center gap-2 text-[11px] text-ink-subtle">
            <GitBranch className="size-3" />
            <span className="font-medium text-ink-muted">{branch?.name ?? "main"}</span>
            <span>·</span>
            <Badge variant="mono">{conn.engine}</Badge>
            {conn.sourceType === "remote" ? <Badge variant="remote">REMOTE</Badge> : null}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="snapshot-message">Message</Label>
            <Input
              id="snapshot-message"
              value={message}
              onChange={(e) => setMessage(e.target.value)}
              placeholder="What changed? e.g. before migrating orders"
              autoFocus
              maxLength={200}
              onKeyDown={(e) => {
                if (e.key === "Enter") void submit();
              }}
            />
            <Note>
              Optional, but a short note makes the timeline much easier to read later.
            </Note>
          </div>

          <div className="rounded-md border border-line bg-app p-3">
            <dl className="space-y-1.5 text-[11px]">
              <div className="flex justify-between">
                <dt className="text-ink-subtle">Database</dt>
                <dd className="font-mono text-ink-muted">{conn.database || "—"}</dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-ink-subtle">Row capture limit</dt>
                <dd className="font-mono text-ink-muted">
                  {formatNumber(settings.rowSnapshotLimit)} rows / table
                </dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-ink-subtle">Compression</dt>
                <dd className="font-mono text-ink-muted">gzip · best speed</dd>
              </div>
            </dl>
          </div>

          {error ? <p className="text-[11px] text-rose-400">{error}</p> : null}
          {result ? (
            <p className="text-[11px] text-emerald-400">
              Saved {result.shortId} in {Math.round(result.durationMs)} ms.
            </p>
          ) : null}
        </DialogBody>

        <DialogFooter>
          <Button variant="secondary" size="md" onClick={() => setModal(null)} disabled={busy}>
            Cancel
          </Button>
          <Button variant="primary" size="md" onClick={() => void submit()} disabled={busy}>
            {busy ? <Spinner className="size-3 text-white" /> : <Camera />}
            {busy ? "Capturing…" : "Save snapshot"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
