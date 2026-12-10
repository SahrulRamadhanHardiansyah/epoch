import { useMemo, useState } from "react";
import { toast } from "sonner";
import { GitBranch, GitFork } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { activeConnection, useApp } from "@/store/app";
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button, Input, Label, Spinner } from "@/components/ui/primitives";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Note } from "@/components/common/bits";
import { cn, formatRelative } from "@/lib/utils";

const BRANCH_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,63}$/;

function validateName(raw: string): string {
  const name = raw.trim();
  if (!name) return "Give the branch a name.";
  if (!BRANCH_PATTERN.test(name)) {
    return "Use letters, numbers, dot, dash, underscore or slash. Must start with a letter or number.";
  }
  if (
    name.includes("..") ||
    name.includes("//") ||
    name.includes("@{") ||
    name.endsWith("/") ||
    name.endsWith(".") ||
    name.endsWith(".lock")
  ) {
    return "That name is not a valid branch name.";
  }
  if (name.toLowerCase() === "head") return "\"head\" is reserved.";
  return "";
}

export function NewBranchModal() {
  const conn = activeConnection(useApp.getState());
  const snapshots = useApp((s) => s.snapshots);
  const focusedId = useApp((s) => s.focusedSnapshotId);
  const branches = useApp((s) => s.branches);
  const setModal = useApp((s) => s.setModal);
  const refreshBranches = useApp((s) => s.refreshBranches);
  const refreshSnapshots = useApp((s) => s.refreshSnapshots);

  const defaultSource = useMemo(
    () => focusedId ?? snapshots[0]?.id ?? "",
    [focusedId, snapshots],
  );
  const [name, setName] = useState("");
  const [sourceId, setSourceId] = useState(defaultSource);
  const [switchAfter, setSwitchAfter] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [touched, setTouched] = useState(false);

  if (!conn) return null;
  const nameError = touched ? validateName(name) : "";
  const duplicate = branches.some((b) => b.name === name.trim());
  const canSubmit = !validateName(name) && !duplicate && !busy;

  const submit = async () => {
    if (!canSubmit) return;
    setBusy(true);
    setError("");
    try {
      const branch = await api.createBranch(conn.id, name.trim(), sourceId);
      toast.success(`Branch ${branch.name} created`, {
        description: sourceId
          ? `Starting at ${snapshots.find((s) => s.id === sourceId)?.shortId ?? "snapshot"}`
          : "Empty branch",
      });
      await refreshBranches();
      if (switchAfter && branch.headSnapshotId) {
        await api.switchBranch(conn.id, branch.id, true, "");
        await Promise.all([refreshBranches(), refreshSnapshots()]);
        toast.success(`Switched to ${branch.name}`);
      }
      setModal(null);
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
            <GitFork className="size-4 text-blue-400" />
            New branch
          </DialogTitle>
          <DialogDescription>
            Branches are lightweight pointers to snapshots. Create one to experiment without
            losing the current line of history.
          </DialogDescription>
        </DialogHeader>

        <DialogBody>
          <div className="space-y-1.5">
            <Label htmlFor="branch-name">Branch name</Label>
            <Input
              id="branch-name"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setTouched(true);
              }}
              placeholder="experiment/orders-v2"
              autoFocus
              spellCheck={false}
              className={cn("font-mono", nameError || duplicate ? "border-rose-500/50" : "")}
              onKeyDown={(e) => {
                if (e.key === "Enter") void submit();
              }}
            />
            {nameError ? (
              <p className="text-[11px] text-rose-400">{nameError}</p>
            ) : duplicate ? (
              <p className="text-[11px] text-rose-400">A branch with that name already exists.</p>
            ) : (
              <Note>Letters, numbers and . _ / - are allowed. Slash makes folders.</Note>
            )}
          </div>

          <div className="space-y-1.5">
            <Label>Start from</Label>
            <Select value={sourceId} onValueChange={setSourceId}>
              <SelectTrigger>
                <SelectValue placeholder="Current branch head" />
              </SelectTrigger>
              <SelectContent>
                {snapshots.map((snap) => (
                  <SelectItem key={snap.id} value={snap.id}>
                    {snap.shortId} · {snap.message || "Snapshot"} · {formatRelative(snap.createdAt)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Note>The branch head will point at this snapshot; nothing is written to the database.</Note>
          </div>

          <label className="flex items-start gap-2.5 rounded-md border border-line bg-app p-2.5">
            <input
              type="checkbox"
              checked={switchAfter}
              onChange={(e) => setSwitchAfter(e.target.checked)}
              className="mt-0.5 size-3.5 accent-blue-600"
              disabled={!sourceId}
            />
            <span className="text-[11px] leading-4 text-ink-muted">
              Switch to this branch after creating it
              <span className="block text-[10px] text-ink-subtle">
                Restores the snapshot into {conn.name} and saves the current state first.
              </span>
            </span>
          </label>

          {error ? <p className="text-[11px] text-rose-400">{error}</p> : null}
        </DialogBody>

        <DialogFooter>
          <Button variant="secondary" size="md" onClick={() => setModal(null)} disabled={busy}>
            Cancel
          </Button>
          <Button variant="primary" size="md" onClick={() => void submit()} disabled={!canSubmit}>
            {busy ? <Spinner className="size-3 text-white" /> : <GitBranch />}
            {busy ? "Creating…" : "Create branch"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
