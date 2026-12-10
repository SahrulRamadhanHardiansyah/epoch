import { useEffect, useState, type ReactNode } from "react";
import { toast } from "sonner";
import {
  FolderOpen,
  Settings2,
  Trash2,
  Monitor,
  Moon,
  Sun,
  Database,
  TerminalSquare,
  Boxes,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { useApp } from "@/store/app";
import type { Settings, StorageStats } from "@/types";
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge, Button, Input, Label, Spinner, Switch } from "@/components/ui/primitives";
import { Note } from "@/components/common/bits";
import { cn, formatBytes, formatNumber, shortPath } from "@/lib/utils";

const THEMES: { id: Settings["theme"]; label: string; icon: ReactNode }[] = [
  { id: "dark", label: "Dark", icon: <Moon className="size-3" /> },
  { id: "light", label: "Light", icon: <Sun className="size-3" /> },
  { id: "system", label: "System", icon: <Monitor className="size-3" /> },
];

function parseLimit(raw: string, fallback: number): number {
  const value = Number(raw.replace(/\D/g, ""));
  if (!Number.isFinite(value) || value < 100) return fallback;
  return Math.min(value, 5_000_000);
}

export function SettingsModal() {
  const settings = useApp((s) => s.settings);
  const appInfo = useApp((s) => s.appInfo);
  const setSettings = useApp((s) => s.setSettings);
  const setModal = useApp((s) => s.setModal);
  const [stats, setStats] = useState<StorageStats | null>(null);
  const [limit, setLimit] = useState(String(settings.rowSnapshotLimit));
  const [cleaning, setCleaning] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api
      .getStorageStats()
      .then((s) => {
        if (!cancelled) setStats(s);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);

  const save = (patch: Partial<Settings>) => {
    void setSettings({ ...settings, ...patch });
  };

  const cleanup = async () => {
    setCleaning(true);
    try {
      const report = await api.garbageCollect();
      toast.success("Storage cleaned", { description: report.message });
      setStats(await api.getStorageStats());
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setCleaning(false);
    }
  };

  const tools = appInfo?.tools ?? [];

  return (
    <Dialog open onOpenChange={(open) => (!open ? setModal(null) : undefined)}>
      <DialogContent widthClass="max-w-xl" className="max-h-[86vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Settings2 className="size-4 text-blue-400" />
            Settings
          </DialogTitle>
          <DialogDescription>
            Epoch keeps everything on this computer. Nothing leaves your machine unless you
            connect to a remote database.
          </DialogDescription>
        </DialogHeader>

        <DialogBody className="space-y-5">
          <section className="space-y-2">
            <Label>Appearance</Label>
            <div className="flex items-center gap-1 rounded-md border border-line bg-app p-0.5">
              {THEMES.map((theme) => (
                <button
                  key={theme.id}
                  type="button"
                  onClick={() => save({ theme: theme.id })}
                  className={cn(
                    "flex h-7 flex-1 items-center justify-center gap-1.5 rounded text-[11px]",
                    settings.theme === theme.id
                      ? "bg-elevated text-ink shadow-sm"
                      : "text-ink-subtle hover:text-ink-muted",
                  )}
                >
                  {theme.icon}
                  {theme.label}
                </button>
              ))}
            </div>
            <div className="flex items-center justify-between rounded-md border border-line bg-app px-3 py-2">
              <div>
                <p className="text-[11px] text-ink-muted">Compact sidebar</p>
                <p className="text-[10px] text-ink-subtle">Narrower navigation for small screens.</p>
              </div>
              <Switch
                checked={settings.compactSidebar}
                onCheckedChange={(v) => save({ compactSidebar: v })}
              />
            </div>
          </section>

          <section className="space-y-2">
            <Label>Behavior</Label>
            <div className="divide-y divide-line rounded-md border border-line bg-app">
              <div className="flex items-center justify-between px-3 py-2">
                <div>
                  <p className="text-[11px] text-ink-muted">Close to system tray</p>
                  <p className="text-[10px] text-ink-subtle">
                    Keep Epoch running in the background when the window closes.
                  </p>
                </div>
                <Switch
                  checked={settings.closeToTray}
                  onCheckedChange={(v) => save({ closeToTray: v })}
                />
              </div>
              <div className="flex items-center justify-between px-3 py-2">
                <div>
                  <p className="text-[11px] text-ink-muted">Detect databases on launch</p>
                  <p className="text-[10px] text-ink-subtle">
                    Scan Docker and local ports when Epoch starts.
                  </p>
                </div>
                <Switch
                  checked={settings.autoDetectOnBoot}
                  onCheckedChange={(v) => save({ autoDetectOnBoot: v })}
                />
              </div>
              <div className="flex items-center justify-between gap-4 px-3 py-2">
                <div>
                  <p className="text-[11px] text-ink-muted">Row capture limit</p>
                  <p className="text-[10px] text-ink-subtle">
                    Maximum rows sampled per table. Schema is always captured in full.
                  </p>
                </div>
                <div className="flex items-center gap-1.5">
                  <Input
                    value={limit}
                    onChange={(e) => setLimit(e.target.value)}
                    onBlur={() => {
                      const next = parseLimit(limit, settings.rowSnapshotLimit);
                      setLimit(String(next));
                      save({ rowSnapshotLimit: next });
                    }}
                    inputMode="numeric"
                    className="h-7 w-24 text-right font-mono text-[11px]"
                  />
                  <span className="text-[10px] text-ink-subtle">rows</span>
                </div>
              </div>
            </div>
          </section>

          <section className="space-y-2">
            <Label>Storage</Label>
            <div className="rounded-md border border-line bg-app p-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <Database className="size-3.5 text-ink-subtle" />
                  <span className="text-[11px] text-ink-muted">
                    {stats ? formatBytes(stats.snapshotBytes) : "—"} in snapshots
                  </span>
                </div>
                <Button variant="secondary" size="sm" onClick={() => void cleanup()} disabled={cleaning}>
                  {cleaning ? <Spinner className="size-3" /> : <Trash2 />}
                  Clean up
                </Button>
              </div>
              <div className="mt-2 grid grid-cols-3 gap-2 text-[10px] text-ink-subtle">
                <span>{stats ? formatNumber(stats.snapshotCount) : "—"} snapshots</span>
                <span>{stats ? formatNumber(stats.connectionCount) : "—"} connections</span>
                <span>
                  {stats ? `${formatBytes(stats.diskFreeBytes)} free` : "—"}
                </span>
              </div>
              {stats?.orphanedFiles ? (
                <p className="mt-2 text-[10px] text-amber-400">
                  {formatNumber(stats.orphanedFiles)} orphaned files can be removed.
                </p>
              ) : null}
              <p className="mt-2 truncate font-mono text-[10px] text-ink-subtle/70" title={appInfo?.dataDir}>
                {appInfo ? shortPath(appInfo.dataDir, 64) : "—"}
              </p>
              <div className="mt-2 flex gap-1.5">
                <Button
                  variant="ghost"
                  size="xs"
                  onClick={() => appInfo && void api.revealInFileManager(appInfo.dataDir)}
                >
                  <FolderOpen /> Data folder
                </Button>
                <Button
                  variant="ghost"
                  size="xs"
                  onClick={() => appInfo && void api.revealInFileManager(appInfo.snapshotsDir)}
                >
                  <FolderOpen /> Snapshots
                </Button>
              </div>
            </div>
          </section>

          <section className="space-y-2">
            <Label>Environment</Label>
            <div className="space-y-1.5 rounded-md border border-line bg-app p-3 font-mono text-[10px]">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-ink-subtle">
                  <Boxes className="size-3" /> Docker
                </span>
                <span className={appInfo?.dockerOk ? "text-emerald-400" : "text-ink-subtle"}>
                  {appInfo?.dockerOk
                    ? `running · ${appInfo.dockerVersion}`
                    : appInfo?.dockerError
                      ? "not available"
                      : "not detected"}
                </span>
              </div>
              {tools.length > 0 ? (
                <div className="flex flex-wrap gap-1 pt-1">
                  {tools.map((tool) => (
                    <Badge key={tool.name} variant="mono" title={tool.path}>
                      {tool.name}
                      {tool.version ? ` ${tool.version.split(" ")[0]}` : ""}
                    </Badge>
                  ))}
                </div>
              ) : (
                <span className="flex items-center gap-1.5 text-ink-subtle">
                  <TerminalSquare className="size-3" /> No client binaries found — Epoch will use
                  docker exec when needed.
                </span>
              )}
            </div>
          </section>

          <section className="flex items-center justify-between border-t border-line pt-3">
            <div>
              <p className="text-[11px] text-ink-muted">Epoch {appInfo?.version ?? "0.1.0"}</p>
              <p className="text-[10px] text-ink-subtle">
                {appInfo?.os ?? "windows"} · Wails · Local-first
              </p>
            </div>
            <Note>Credentials are encrypted with a key bound to this Windows account.</Note>
          </section>
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}
