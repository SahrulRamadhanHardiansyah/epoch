import { create } from "zustand";
import { api, errorMessage } from "@/lib/api";
import type {
  AppInfo,
  Branch,
  Connection,
  ConnectionConfig,
  Health,
  Settings,
  Snapshot,
  WorkspaceView,
} from "@/types";

export type ModalKind =
  | "add-connection"
  | "save-snapshot"
  | "restore"
  | "new-branch"
  | "settings"
  | "about"
  | null;

type BusyKey = "boot" | "scan" | "snapshot" | "restore" | "branch" | "diff" | "erd";

interface AppStore {
  booted: boolean;
  bootError: string;
  appInfo: AppInfo | null;
  settings: Settings;
  connections: Connection[];
  health: Record<string, Health>;
  activeConnectionId: string | null;
  branches: Branch[];
  snapshots: Snapshot[];
  view: WorkspaceView;
  modal: ModalKind;
  /** Snapshot the user is inspecting/diffing/comparing. */
  focusedSnapshotId: string | null;
  /** Diff selection: base snapshot id and target ("LIVE" or snapshot id). */
  diffBaseId: string | null;
  diffTargetId: string;
  /** Prefilled values when adding a connection from a detected database. */
  draft: Partial<ConnectionConfig> | null;
  busy: Record<BusyKey, boolean>;
  notice: string | null;

  boot: () => Promise<void>;
  refreshConnections: () => Promise<void>;
  selectConnection: (connectionId: string) => Promise<void>;
  refreshBranches: () => Promise<void>;
  refreshSnapshots: (branchId?: string) => Promise<void>;
  setView: (view: WorkspaceView) => void;
  setModal: (modal: ModalKind) => void;
  setBusy: (key: BusyKey, value: boolean) => void;
  setHealth: (health: Health) => void;
  setSettings: (settings: Settings) => Promise<void>;
  setFocusedSnapshot: (snapshotId: string | null) => void;
  setDiffTargets: (baseId: string | null, targetId: string) => void;
  setDraft: (draft: Partial<ConnectionConfig> | null) => void;
  /** Jump to the diff view comparing a snapshot with the live database. */
  startDiff: (baseSnapshotId: string, targetId?: string) => void;
  setNotice: (notice: string | null) => void;
}

const ACTIVE_KEY = "epoch:activeConnection";
const VIEW_KEY = "epoch:view";

const DEFAULT_SETTINGS: Settings = {
  theme: "dark",
  closeToTray: false,
  autoDetectOnBoot: true,
  rowSnapshotLimit: 20000,
  compactSidebar: false,
};

function storedActiveId(): string | null {
  try {
    return window.localStorage.getItem(ACTIVE_KEY);
  } catch {
    return null;
  }
}

function storedView(): WorkspaceView {
  try {
    const view = window.localStorage.getItem(VIEW_KEY);
    if (view === "timeline" || view === "diff" || view === "erd") return view;
  } catch {
    /* ignore */
  }
  return "timeline";
}

function persist(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    /* storage may be unavailable; not fatal */
  }
}

export const useApp = create<AppStore>((set, get) => ({
  booted: false,
  bootError: "",
  appInfo: null,
  settings: DEFAULT_SETTINGS,
  connections: [],
  health: {},
  activeConnectionId: null,
  branches: [],
  snapshots: [],
  view: storedView(),
  modal: null,
  focusedSnapshotId: null,
  diffBaseId: null,
  diffTargetId: "LIVE",
  draft: null,
  busy: {
    boot: false,
    scan: false,
    snapshot: false,
    restore: false,
    branch: false,
    diff: false,
    erd: false,
  },
  notice: null,

  boot: async () => {
    if (get().busy.boot) return;
    set((state) => ({ busy: { ...state.busy, boot: true }, bootError: "" }));
    try {
      const [settings, appInfo, connections] = await Promise.all([
        api.getSettings().catch(() => DEFAULT_SETTINGS),
        api.getAppInfo(),
        api.getConnections(),
      ]);
      applyTheme(settings.theme);
      set({ settings, appInfo, connections, booted: true });

      const remembered = storedActiveId();
      const preferred =
        connections.find((c) => c.id === remembered) ?? connections[0] ?? null;
      if (preferred) {
        await get().selectConnection(preferred.id);
      }
    } catch (error) {
      set({ bootError: errorMessage(error) });
    } finally {
      set((state) => ({ busy: { ...state.busy, boot: false } }));
    }
  },

  refreshConnections: async () => {
    try {
      const connections = await api.getConnections();
      set({ connections });
      const active = get().activeConnectionId;
      if (active && !connections.some((c) => c.id === active)) {
        const next = connections[0]?.id ?? null;
        set({ activeConnectionId: next, branches: [], snapshots: [], focusedSnapshotId: null });
        if (next) await get().selectConnection(next);
      }
      if (!active && connections[0]) {
        await get().selectConnection(connections[0].id);
      }
    } catch (error) {
      set({ notice: errorMessage(error) });
    }
  },

  selectConnection: async (connectionId) => {
    persist(ACTIVE_KEY, connectionId);
    set({
      activeConnectionId: connectionId,
      branches: [],
      snapshots: [],
      focusedSnapshotId: null,
    });
    await Promise.all([get().refreshBranches(), get().refreshSnapshots()]);
  },

  refreshBranches: async () => {
    const connectionId = get().activeConnectionId;
    if (!connectionId) return;
    try {
      const branches = await api.getBranches(connectionId);
      if (get().activeConnectionId !== connectionId) return;
      set({ branches });
    } catch (error) {
      set({ notice: errorMessage(error) });
    }
  },

  refreshSnapshots: async (branchId) => {
    const connectionId = get().activeConnectionId;
    if (!connectionId) return;
    try {
      const snapshots = await api.getSnapshots(connectionId, branchId ?? "");
      if (get().activeConnectionId !== connectionId) return;
      const focused = get().focusedSnapshotId;
      set({
        snapshots,
        focusedSnapshotId:
          focused && snapshots.some((s) => s.id === focused)
            ? focused
            : snapshots[0]?.id ?? null,
      });
    } catch (error) {
      set({ notice: errorMessage(error) });
    }
  },

  setView: (view) => {
    persist(VIEW_KEY, view);
    set({ view });
  },
  setModal: (modal) => set({ modal }),
  setBusy: (key, value) =>
    set((state) => ({ busy: { ...state.busy, [key]: value } })),
  setHealth: (health) =>
    set((state) => ({ health: { ...state.health, [health.connectionId]: health } })),
  setSettings: async (settings) => {
    set({ settings });
    applyTheme(settings.theme);
    try {
      await api.saveSettings(settings);
    } catch (error) {
      set({ notice: errorMessage(error) });
    }
  },
  setFocusedSnapshot: (snapshotId) => set({ focusedSnapshotId: snapshotId }),
  setDiffTargets: (baseId, targetId) => set({ diffBaseId: baseId, diffTargetId: targetId }),
  setDraft: (draft) => set({ draft }),
  startDiff: (baseSnapshotId, targetId = "LIVE") => {
    set({ diffBaseId: baseSnapshotId, diffTargetId: targetId, view: "diff" });
    persist(VIEW_KEY, "diff");
  },
  setNotice: (notice) => set({ notice }),
}));

function applyTheme(theme: Settings["theme"]) {
  const root = document.documentElement;
  const resolved =
    theme === "system"
      ? window.matchMedia("(prefers-color-scheme: light)").matches
        ? "light"
        : "dark"
      : theme;
  root.classList.toggle("light", resolved === "light");
  root.classList.toggle("dark", resolved === "dark");
}

// ---------- derived selectors ----------

export function activeConnection(state: AppStore): Connection | null {
  return state.connections.find((c) => c.id === state.activeConnectionId) ?? null;
}

export function activeBranch(state: AppStore): Branch | null {
  const conn = activeConnection(state);
  if (!conn) return null;
  return state.branches.find((b) => b.id === conn.activeBranchId) ?? null;
}

export function connectionHealth(state: AppStore, id: string): Health | undefined {
  return state.health[id];
}

export function connectionGroups(connections: Connection[]): {
  docker: Connection[];
  local: Connection[];
  remote: Connection[];
} {
  return {
    docker: connections.filter((c) => c.sourceType === "docker"),
    local: connections.filter((c) => c.sourceType === "local"),
    remote: connections.filter((c) => c.sourceType === "remote"),
  };
}
