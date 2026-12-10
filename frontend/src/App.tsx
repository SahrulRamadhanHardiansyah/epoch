import { useEffect } from "react";
import { toast, Toaster } from "sonner";
import { AlertTriangle, RefreshCw } from "lucide-react";
import { onEvent } from "@/lib/api";
import { activeConnection, useApp } from "@/store/app";
import type { Health, WorkspaceView } from "@/types";
import { Button, Spinner } from "@/components/ui/primitives";
import { Sidebar } from "@/components/layout/Sidebar";
import { Topbar } from "@/components/layout/Topbar";
import { Statusbar } from "@/components/layout/Statusbar";
import { DiscoveryView } from "@/components/onboarding/DiscoveryView";
import { TimelineView } from "@/components/timeline/TimelineView";
import { DiffView } from "@/components/diff/DiffView";
import { ERDView } from "@/components/erd/ERDView";
import { AddConnectionModal } from "@/components/modals/AddConnectionModal";
import { SaveSnapshotModal } from "@/components/modals/SaveSnapshotModal";
import { NewBranchModal } from "@/components/modals/NewBranchModal";
import { SettingsModal } from "@/components/modals/SettingsModal";

function BootScreen({ error, onRetry }: { error?: string; onRetry?: () => void }) {
  return (
    <div className="grid h-screen w-screen place-items-center bg-app">
      <div className="flex w-full max-w-sm flex-col items-center px-6 text-center">
        <svg viewBox="0 0 24 24" className="size-10" aria-hidden>
          <rect x="0.75" y="0.75" width="22.5" height="22.5" rx="5.5" fill="#121216" stroke="#2e2e34" />
          <path d="M5 15.2h14" stroke="#3f3f46" strokeWidth="1.5" strokeLinecap="round" />
          <circle cx="8.1" cy="15.2" r="1.55" fill="#52525b" />
          <circle cx="12" cy="15.2" r="1.9" fill="#3b82f6" />
          <circle cx="15.9" cy="15.2" r="1.55" fill="#a1a1aa" />
          <path d="M12 13.3c.6-2.6 2-4.1 4.1-4.5" stroke="#10b981" strokeWidth="1.35" fill="none" strokeLinecap="round" />
          <circle cx="16.6" cy="8.6" r="1.15" fill="#10b981" />
        </svg>
        <p className="mt-3 text-sm font-semibold tracking-tight text-ink">Epoch</p>
        {error ? (
          <>
            <p className="mt-1 flex items-center gap-1.5 text-[11px] text-rose-400">
              <AlertTriangle className="size-3" /> Startup failed
            </p>
            <p className="mt-2 max-h-40 overflow-y-auto whitespace-pre-wrap rounded border border-line bg-panel p-2 text-left font-mono text-[10px] leading-relaxed text-ink-subtle">
              {error}
            </p>
            {onRetry ? (
              <Button variant="secondary" size="md" className="mt-3" onClick={onRetry}>
                <RefreshCw /> Retry
              </Button>
            ) : null}
          </>
        ) : (
          <p className="mt-1 text-[11px] text-ink-subtle">Opening your local store…</p>
        )}
        {!error ? <Spinner className="mt-4 size-4 text-ink-subtle" /> : null}
      </div>
    </div>
  );
}

export default function App() {
  const booted = useApp((s) => s.booted);
  const bootError = useApp((s) => s.bootError);
  const boot = useApp((s) => s.boot);
  const bootBusy = useApp((s) => s.busy.boot);
  const connections = useApp((s) => s.connections);
  const view = useApp((s) => s.view);
  const modal = useApp((s) => s.modal);
  const notice = useApp((s) => s.notice);
  const setNotice = useApp((s) => s.setNotice);
  const setHealth = useApp((s) => s.setHealth);
  const setView = useApp((s) => s.setView);
  const setModal = useApp((s) => s.setModal);

  useEffect(() => {
    void boot();
  }, [boot]);

  useEffect(() => {
    const offHealth = onEvent<Health>("connection:health", (health) => {
      if (health && health.connectionId) setHealth(health);
    });
    return offHealth;
  }, [setHealth]);

  useEffect(() => {
    if (!notice) return;
    toast(notice);
    setNotice(null);
  }, [notice, setNotice]);

  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      const typing =
        event.target instanceof HTMLElement &&
        (event.target.tagName === "INPUT" ||
          event.target.tagName === "TEXTAREA" ||
          event.target.isContentEditable);

      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
        if (typing) return;
        event.preventDefault();
        if (activeConnection(useApp.getState()) && !useApp.getState().modal) {
          setModal("save-snapshot");
        }
        return;
      }

      const map: Record<string, WorkspaceView> = { "1": "timeline", "2": "diff", "3": "erd" };
      const next = map[event.key];
      if (!next) return;

      // Ctrl+1/2/3 (and bare 1/2/3 while not typing) switch workspace views.
      if (event.ctrlKey || event.metaKey) {
        event.preventDefault();
        setView(next);
        return;
      }
      if (event.altKey) return;
      if (typing || modal) return;
      event.preventDefault();
      setView(next);
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [modal, setModal, setView]);

  if (!booted) {
    return <BootScreen error={bootError || undefined} onRetry={bootBusy ? undefined : () => void boot()} />;
  }

  const hasConnections = connections.length > 0;

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-app text-ink">
      <div className="flex min-h-0 flex-1">
        <Sidebar />
        <main className="flex min-w-0 flex-1 flex-col">
          {hasConnections ? <Topbar /> : null}
          <div className="min-h-0 flex-1">
            {!hasConnections ? (
              <DiscoveryView />
            ) : view === "timeline" ? (
              <TimelineView />
            ) : view === "diff" ? (
              <DiffView />
            ) : (
              <ERDView />
            )}
          </div>
          <Statusbar />
        </main>
      </div>

      {modal === "add-connection" ? <AddConnectionModal /> : null}
      {modal === "save-snapshot" ? <SaveSnapshotModal /> : null}
      {modal === "new-branch" ? <NewBranchModal /> : null}
      {modal === "settings" ? <SettingsModal /> : null}

      <Toaster
        position="bottom-right"
        theme="dark"
        offset={36}
        toastOptions={{
          style: {
            background: "#141417",
            border: "1px solid #27272a",
            color: "#e9e9ee",
            fontSize: "12px",
            borderRadius: "8px",
            boxShadow: "0 16px 48px -12px rgba(0,0,0,0.9)",
          },
          className: "font-sans",
        }}
      />
    </div>
  );
}
