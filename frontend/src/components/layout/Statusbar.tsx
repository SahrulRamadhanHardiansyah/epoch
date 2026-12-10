import { useEffect, useMemo, useState } from "react";
import { HardDrive, GitCommitHorizontal, CircleDot } from "lucide-react";
import { activeBranch, useApp } from "@/store/app";
import { api } from "@/lib/api";
import { cn, formatBytes, ENGINE_LABEL, SOURCE_LABEL } from "@/lib/utils";

export function Statusbar() {
  const activeId = useApp((s) => s.activeConnectionId);
  const connections = useApp((s) => s.connections);
  const snapshots = useApp((s) => s.snapshots);
  const health = useApp((s) => (activeId ? s.health[activeId] : undefined));
  const [diskFree, setDiskFree] = useState<number | null>(null);

  const conn = useMemo(
    () => connections.find((c) => c.id === activeId) ?? null,
    [connections, activeId],
  );
  const branch = activeBranch(useApp.getState());
  const head = snapshots[0];
  const totalBytes = snapshots.reduce((sum, s) => sum + s.sizeBytes, 0);

  useEffect(() => {
    let cancelled = false;
    api
      .getStorageStats()
      .then((stats) => {
        if (!cancelled) setDiskFree(stats.diskFreeBytes ?? null);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [snapshots.length]);

  return (
    <footer className="flex h-6 shrink-0 items-center gap-4 border-t border-line bg-panel px-3 font-mono text-[10px] text-ink-subtle">
      {conn ? (
        <>
          <span className="flex items-center gap-1.5">
            <CircleDot className="size-2.5 text-ink-subtle/70" />
            {ENGINE_LABEL[conn.engine]}
            {health?.version ? ` ${health.version}` : ""}
          </span>
          <span className="text-ink-subtle/50">/</span>
          <span className="max-w-[280px] truncate">
            {SOURCE_LABEL[conn.sourceType]}
            {conn.sourceType === "docker" && conn.dockerContainer
              ? ` · ${conn.dockerContainer}`
              : conn.engine === "sqlite"
                ? ""
                : ` · ${conn.host}:${conn.port}`}
          </span>
          {branch ? (
            <>
              <span className="text-ink-subtle/50">/</span>
              <span className="flex items-center gap-1">
                <GitCommitHorizontal className="size-2.5" />
                {branch.name}
                {head ? (
                  <span className="text-ink-subtle/60">@{head.shortId}</span>
                ) : null}
              </span>
            </>
          ) : null}
        </>
      ) : (
        <span>Ready</span>
      )}

      <div className="ml-auto flex items-center gap-4">
        <span className={cn(snapshots.length === 0 && "text-ink-subtle/50")}>
          {snapshots.length} snapshot{snapshots.length === 1 ? "" : "s"}
        </span>
        <span className="flex items-center gap-1">
          <HardDrive className="size-2.5" />
          {formatBytes(totalBytes)} stored
        </span>
        {diskFree !== null ? (
          <span className="hidden md:inline">{formatBytes(diskFree)} free</span>
        ) : null}
        <span className="hidden text-ink-subtle/50 lg:inline">Local-first · encrypted credentials</span>
      </div>
    </footer>
  );
}
