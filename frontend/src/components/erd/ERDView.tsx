import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Background,
  BackgroundVariant,
  MarkerType,
  MiniMap,
  ReactFlow,
  ReactFlowProvider,
  useNodesState,
  useReactFlow,
  useStore,
  type Edge,
  type Node,
} from "@xyflow/react";
import dagre from "@dagrejs/dagre";
import "@xyflow/react/dist/style.css";
import { toast } from "sonner";
import {
  Download,
  Maximize2,
  Minus,
  Network,
  Plus,
  RefreshCw,
  Rows3,
  Search,
  TriangleAlert,
  Unplug,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { useApp } from "@/store/app";
import type { ERDGraph } from "@/types";
import { Badge, Button, Input, Spinner } from "@/components/ui/primitives";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tooltip } from "@/components/ui/menu";
import { cn, formatNumber, plural } from "@/lib/utils";
import {
  downloadDataUrl,
  exportFilename,
  renderDiagram,
  type ErdExportFormat,
} from "@/lib/erdExport";
import {
  NODE_WIDTH,
  TableNode,
  compactNodeHeight,
  tableNodeHeight,
  type TableNodeType,
} from "./TableNode";

const LIVE = "LIVE";
const COMPACT_KEY = "epoch:erd-compact";
/** Graphs larger than this start collapsed so the overview stays scannable. */
const COMPACT_THRESHOLD = 30;

const nodeTypes = { table: TableNode };

/**
 * React Flow paints its own chrome (canvas, dots, minimap, edge labels) from
 * props instead of our Tailwind variables, so the ERD keeps an explicit palette
 * per theme. Node cards themselves use `bg-panel` / `border-line`, which follow
 * the CSS variables as long as `colorMode` matches the app theme.
 */
type Palette = {
  canvas: string;
  dots: string;
  edge: string;
  edgeArrow: string;
  edgeLabel: string;
  labelBg: string;
  minimapBg: string;
  minimapMask: string;
  minimapNode: string;
  minimapJoin: string;
};

const PALETTES: Record<"dark" | "light", Palette> = {
  dark: {
    canvas: "#09090b",
    dots: "#26262b",
    edge: "#3f3f46",
    edgeArrow: "#52525b",
    edgeLabel: "#71717a",
    labelBg: "#09090b",
    minimapBg: "#0f0f12",
    minimapMask: "rgba(9,9,11,0.72)",
    minimapNode: "#52525b",
    minimapJoin: "#a78bfa",
  },
  light: {
    canvas: "#fafafa",
    dots: "#d4d4d8",
    edge: "#a1a1aa",
    edgeArrow: "#71717a",
    edgeLabel: "#52525b",
    labelBg: "#fafafa",
    minimapBg: "#ffffff",
    minimapMask: "rgba(250,250,250,0.7)",
    minimapNode: "#a1a1aa",
    minimapJoin: "#7c3aed",
  },
};

/** Resolves the app theme ("dark" | "light" | "system") into a concrete mode. */
function useResolvedTheme(): "dark" | "light" {
  const theme = useApp((s) => s.settings.theme);
  const [systemLight, setSystemLight] = useState(
    () => typeof window !== "undefined" && !!window.matchMedia?.("(prefers-color-scheme: light)").matches,
  );

  useEffect(() => {
    if (theme !== "system" || typeof window === "undefined" || !window.matchMedia) return;
    const media = window.matchMedia("(prefers-color-scheme: light)");
    const onChange = () => setSystemLight(media.matches);
    onChange();
    media.addEventListener("change", onChange);
    return () => media.removeEventListener("change", onChange);
  }, [theme]);

  if (theme === "light") return "light";
  if (theme === "dark") return "dark";
  return systemLight ? "light" : "dark";
}

function storedCompactPreference(): boolean | null {
  try {
    const raw = window.localStorage.getItem(COMPACT_KEY);
    return raw === null ? null : raw === "1";
  } catch {
    return null;
  }
}

function layout(
  graph: ERDGraph,
  palette: Palette,
  compact: boolean,
): { nodes: TableNodeType[]; edges: Edge[] } {
  const g = new dagre.graphlib.Graph();
  g.setDefaultEdgeLabel(() => ({}));
  g.setGraph({
    rankdir: "LR",
    nodesep: compact ? 12 : 24,
    ranksep: compact ? 72 : 120,
    marginx: 48,
    marginy: 48,
  });

  const names = new Set(graph.tables.map((table) => table.name));
  const heightOf = (table: ERDGraph["tables"][number]) =>
    compact ? compactNodeHeight() : tableNodeHeight(table);

  graph.tables.forEach((table) => {
    g.setNode(table.name, { width: NODE_WIDTH, height: heightOf(table) });
  });

  const validEdges = graph.edges.filter(
    (edge) =>
      names.has(edge.source) && names.has(edge.target) && edge.source !== edge.target,
  );
  const seen = new Set<string>();
  validEdges.forEach((edge) => {
    const key = `${edge.source}->${edge.target}`;
    if (seen.has(key)) return;
    seen.add(key);
    g.setEdge(edge.source, edge.target);
  });

  dagre.layout(g);

  const nodes: TableNodeType[] = graph.tables.map((table) => {
    const point = g.node(table.name) as { x: number; y: number } | undefined;
    const height = heightOf(table);
    return {
      id: table.name,
      type: "table",
      position: {
        x: (point?.x ?? 0) - NODE_WIDTH / 2,
        y: (point?.y ?? 0) - height / 2,
      },
      data: { table, compact },
      style: { width: NODE_WIDTH },
    };
  });

  const edges: Edge[] = validEdges.map((edge, index) => ({
    id: edge.id || `edge-${index}`,
    source: edge.source,
    target: edge.target,
    type: "smoothstep",
    style: { stroke: palette.edge, strokeWidth: 1.1 },
    markerEnd: { type: MarkerType.ArrowClosed, width: 14, height: 14, color: palette.edgeArrow },
    label: edge.sourceColumn === edge.targetColumn ? edge.sourceColumn : undefined,
    labelStyle: {
      fill: palette.edgeLabel,
      fontSize: 9,
      fontFamily: "JetBrains Mono, monospace",
    },
    labelBgStyle: { fill: palette.labelBg, fillOpacity: 0.9 },
  }));

  return { nodes, edges };
}

function EmptyDiagram({ message }: { message: string }) {
  return (
    <div className="grid h-full place-items-center px-6">
      <div className="max-w-sm text-center">
        <Network className="mx-auto size-5 text-ink-subtle" />
        <p className="mt-2 text-sm font-medium text-ink">No tables to draw</p>
        <p className="mt-1 text-xs leading-relaxed text-ink-subtle">{message}</p>
      </div>
    </div>
  );
}

function ERDInner() {
  const conn = useApp((s) => s.connections.find((c) => c.id === s.activeConnectionId) ?? null);
  const snapshots = useApp((s) => s.snapshots);
  const resolvedTheme = useResolvedTheme();
  const palette = PALETTES[resolvedTheme];

  const [source, setSource] = useState(LIVE);
  const [graph, setGraph] = useState<ERDGraph | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [reloadKey, setReloadKey] = useState(0);
  const [query, setQuery] = useState("");
  const [focus, setFocus] = useState<string | null>(null);
  const [compact, setCompact] = useState<boolean | null>(null);
  const [exporting, setExporting] = useState<ErdExportFormat | null>(null);
  const canvasRef = useRef<HTMLDivElement | null>(null);
  const [nodes, setNodes, onNodesChange] = useNodesState<TableNodeType>([]);
  const { zoomIn, zoomOut, fitView } = useReactFlow();
  const zoom = useStore((s) => Math.round(s.transform[2] * 100) / 100);
  const firstLayout = useRef(true);

  useEffect(() => {
    if (!conn) return;
    let cancelled = false;
    setLoading(true);
    setError("");
    api
      .getERDData(conn.id, source)
      .then((result) => {
        if (!cancelled) setGraph(result);
      })
      .catch((e: unknown) => {
        if (!cancelled) {
          setGraph(null);
          setError(errorMessage(e));
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [conn, source, reloadKey]);

  // Collapse big schemas by default; an explicit user choice always wins.
  useEffect(() => {
    if (!graph) return;
    setCompact((current) => current ?? storedCompactPreference() ?? graph.tables.length > COMPACT_THRESHOLD);
    setFocus(null);
  }, [graph]);

  const dense = compact ?? false;

  // Nodes live in React Flow state: the library measures every card and writes
  // `measured` back through onNodesChange, which is what the minimap and a
  // precise fit view read. A plain prop array never receives those dimensions,
  // so the minimap used to render an empty box.
  const placed = useMemo(
    () => (graph ? layout(graph, palette, dense) : null),
    [graph, palette, dense],
  );
  useEffect(() => {
    setNodes(placed?.nodes ?? []);
  }, [placed, setNodes]);

  // Re-fit when the card style flips, since every node changes size.
  useEffect(() => {
    if (firstLayout.current) {
      firstLayout.current = false;
      return;
    }
    const timer = window.setTimeout(() => void fitView({ padding: 0.14, duration: 240 }), 120);
    return () => window.clearTimeout(timer);
  }, [dense, fitView]);

  const neighbors = useMemo(() => {
    if (!focus || !graph) return null;
    const linked = new Set<string>([focus]);
    graph.edges.forEach((edge) => {
      if (edge.source === focus) linked.add(edge.target);
      if (edge.target === focus) linked.add(edge.source);
    });
    return linked;
  }, [focus, graph]);

  const renderNodes = useMemo(() => {
    if (!neighbors) return nodes;
    return nodes.map((node) =>
      neighbors.has(node.id) ? node : { ...node, style: { ...node.style, opacity: 0.16 } },
    );
  }, [nodes, neighbors]);

  const renderEdges = useMemo(() => {
    const source_edges = placed?.edges ?? [];
    if (!focus) return source_edges;
    return source_edges.map((edge) =>
      edge.source === focus || edge.target === focus
        ? edge
        : { ...edge, style: { ...edge.style, opacity: 0.08 } },
    );
  }, [placed, focus]);

  const onInit = useCallback(() => {
    window.setTimeout(() => fitView({ padding: 0.14, duration: 240 }), 60);
  }, [fitView]);

  const matches = useMemo(() => {
    const term = query.trim().toLowerCase();
    if (!term || !graph) return [];
    return graph.tables.filter((table) => table.name.toLowerCase().includes(term)).slice(0, 8);
  }, [query, graph]);

  const focusTable = useCallback(
    (name: string) => {
      setQuery("");
      setFocus(name);
      void fitView({ nodes: [{ id: name }], duration: 420, maxZoom: 1.2, padding: 2.4 });
    },
    [fitView],
  );

  const toggleCompact = () => {
    const next = !dense;
    setCompact(next);
    setFocus(null);
    try {
      window.localStorage.setItem(COMPACT_KEY, next ? "1" : "0");
    } catch {
      /* localStorage can be unavailable; the toggle still works for this session */
    }
  };

  const exportJson = () => {
    if (!graph) return;
    const blob = new Blob([JSON.stringify(graph, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    downloadDataUrl(url, exportFilename(graph.database, source, "json"));
    window.setTimeout(() => URL.revokeObjectURL(url), 0);
  };

  /**
   * Exports the whole diagram, not just the visible viewport: bounds come from
   * the layout, so a zoomed-in or panned canvas still yields every table.
   */
  const exportImage = async (format: ErdExportFormat) => {
    if (!graph) return;
    const viewport = canvasRef.current?.querySelector<HTMLElement>(".react-flow__viewport");
    if (!viewport) {
      toast.error("The diagram is still rendering. Try again in a moment.");
      return;
    }
    setExporting(format);
    try {
      const { dataUrl, width, height } = await renderDiagram(
        viewport,
        nodes,
        format,
        palette.canvas,
      );
      downloadDataUrl(dataUrl, exportFilename(graph.database, source, format));
      toast.success(`Exported ${format.toUpperCase()}`, {
        description: `${width}×${height}px · ${plural(graph.tables.length, "table")}`,
      });
    } catch (e) {
      toast.error(`Could not export ${format.toUpperCase()}`, {
        description: errorMessage(e),
      });
    } finally {
      setExporting(null);
    }
  };

  if (!conn) return null;
  const sourceSnapshot = snapshots.find((snap) => snap.id === source);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line bg-panel/60 px-3">
        <span className="flex items-center gap-1.5 text-[12px] font-medium text-ink">
          <Network className="size-3.5 text-ink-subtle" />
          {graph?.database || conn.database || "Schema"}
        </span>
        {source === LIVE ? (
          <Badge variant="success">live</Badge>
        ) : (
          <Badge variant="mono">{sourceSnapshot?.shortId ?? source.slice(0, 7)}</Badge>
        )}
        {graph ? (
          <span className="font-mono text-[10px] text-ink-subtle">
            {plural(graph.tables.length, "table")} · {plural(graph.edges.length, "relationship")}
            {graph.isolated && graph.isolated.length > 0
              ? ` · ${graph.isolated.length} isolated`
              : ""}
          </span>
        ) : null}

        {graph && graph.tables.length > 0 ? (
          <div className="relative ml-2">
            <Search className="pointer-events-none absolute left-2 top-1/2 size-3 -translate-y-1/2 text-ink-subtle" />
            <Input
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && matches[0]) focusTable(matches[0].name);
                if (event.key === "Escape") setQuery("");
              }}
              placeholder="Find table…"
              spellCheck={false}
              aria-label="Find table"
              className="h-7 w-[168px] pl-7 font-mono text-[11px]"
            />
            {matches.length > 0 ? (
              <div className="absolute left-0 top-8 z-20 w-[248px] overflow-hidden rounded-md border border-line bg-panel py-1 shadow-xl">
                {matches.map((table) => (
                  <button
                    key={table.name}
                    type="button"
                    onMouseDown={(event) => event.preventDefault()}
                    onClick={() => focusTable(table.name)}
                    className="flex w-full items-center gap-2 px-2.5 py-1 text-left text-[11px] hover:bg-elevated"
                  >
                    <span className="min-w-0 flex-1 truncate font-mono text-ink">{table.name}</span>
                    <span className="shrink-0 font-mono text-[10px] text-ink-subtle">
                      {plural(table.columns.length, "col")}
                    </span>
                  </button>
                ))}
              </div>
            ) : null}
          </div>
        ) : null}

        <div className="ml-auto flex items-center gap-1.5">
          <Tooltip label={dense ? "Show all columns" : "Show table names only"}>
            <Button
              variant={dense ? "secondary" : "ghost"}
              size="sm"
              onClick={toggleCompact}
              disabled={!graph || graph.tables.length === 0}
              aria-pressed={dense}
            >
              <Rows3 /> {dense ? "Names" : "Columns"}
            </Button>
          </Tooltip>
          <Select value={source} onValueChange={setSource}>
            <SelectTrigger className="h-7 w-[178px] text-[11px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={LIVE}>Live database</SelectItem>
              {snapshots.map((snapshot) => (
                <SelectItem key={snapshot.id} value={snapshot.id}>
                  <span className="font-mono text-blue-400">{snapshot.shortId}</span>
                  <span className="ml-2 text-ink-muted">{snapshot.message || "Snapshot"}</span>
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Tooltip label="Reload schema">
            <Button variant="ghost" size="icon" onClick={() => setReloadKey((k) => k + 1)} aria-label="Reload">
              {loading ? <Spinner className="size-3" /> : <RefreshCw className="size-3.5" />}
            </Button>
          </Tooltip>
          <span className="toolbar-sep" />
          <Tooltip label="Export the whole diagram as a PNG image">
            <Button
              variant="secondary"
              size="sm"
              onClick={() => void exportImage("png")}
              disabled={!graph || exporting !== null}
              aria-label="Export PNG"
            >
              {exporting === "png" ? <Spinner className="size-3" /> : <Download />}
              PNG
            </Button>
          </Tooltip>
          <Tooltip label="Export the whole diagram as an SVG file">
            <Button
              variant="secondary"
              size="sm"
              onClick={() => void exportImage("svg")}
              disabled={!graph || exporting !== null}
              aria-label="Export SVG"
            >
              {exporting === "svg" ? <Spinner className="size-3" /> : <Download />}
              SVG
            </Button>
          </Tooltip>
          <Tooltip label="Export the raw graph data as JSON">
            <Button variant="ghost" size="sm" onClick={exportJson} disabled={!graph}>
              <Download />
              JSON
            </Button>
          </Tooltip>
        </div>
      </div>

      <div
        ref={canvasRef}
        className="relative min-h-0 flex-1 bg-app"
        style={{ backgroundColor: palette.canvas }}
      >
        {graph && nodes.length > 0 ? (
          <ReactFlow
            nodes={renderNodes}
            edges={renderEdges}
            nodeTypes={nodeTypes}
            onNodesChange={onNodesChange}
            onInit={onInit}
            onNodeClick={(_, node) => setFocus(node.id)}
            onPaneClick={() => setFocus(null)}
            colorMode={resolvedTheme}
            minZoom={0.12}
            maxZoom={1.8}
            nodesConnectable={false}
            elementsSelectable
            proOptions={{ hideAttribution: true }}
            style={{ background: palette.canvas }}
            fitView
            fitViewOptions={{ padding: 0.14 }}
            className="epoch-flow"
          >
            <Background
              variant={BackgroundVariant.Dots}
              gap={18}
              size={1}
              color={palette.dots}
              bgColor={palette.canvas}
            />
            <MiniMap
              pannable
              zoomable
              nodeColor={(node) => {
                const table = (node as Node<{ table: { isJoinTable: boolean } }>).data?.table;
                return table?.isJoinTable ? palette.minimapJoin : palette.minimapNode;
              }}
              maskColor={palette.minimapMask}
              bgColor={palette.minimapBg}
              nodeStrokeWidth={0}
              className="!bottom-3 !right-3 !rounded-md !border !border-line !bg-panel"
              style={{ width: 168, height: 112 }}
            />
          </ReactFlow>
        ) : loading ? (
          <div className="grid h-full place-items-center">
            <span className="flex items-center gap-2 text-[11px] text-ink-subtle">
              <Spinner className="size-3.5" /> Reading schema…
            </span>
          </div>
        ) : error ? (
          <div className="grid h-full place-items-center px-6">
            <div className="max-w-sm text-center">
              <TriangleAlert className="mx-auto size-5 text-rose-400" />
              <p className="mt-2 text-sm font-medium text-ink">Could not read the schema</p>
              <p className="mt-1 text-xs leading-relaxed text-ink-subtle">{error}</p>
              <Button variant="secondary" size="md" className="mt-3" onClick={() => setReloadKey((k) => k + 1)}>
                <RefreshCw /> Try again
              </Button>
            </div>
          </div>
        ) : (
          <EmptyDiagram
            message={
              source === LIVE
                ? "The live database has no tables yet. Save a snapshot after creating some."
                : "This snapshot does not contain any tables."
            }
          />
        )}

        {graph && nodes.length > 0 ? (
          <div className="absolute bottom-3 left-3 flex items-center gap-0.5 rounded-md border border-line bg-panel/95 p-0.5 shadow-lg backdrop-blur">
            <Tooltip label="Zoom out">
              <Button variant="ghost" size="icon-sm" onClick={() => void zoomOut({ duration: 180 })} aria-label="Zoom out">
                <Minus className="size-3.5" />
              </Button>
            </Tooltip>
            <Tooltip label="Fit to screen">
              <Button variant="ghost" size="icon-sm" onClick={() => void fitView({ padding: 0.14, duration: 240 })} aria-label="Fit">
                <Maximize2 className="size-3.5" />
              </Button>
            </Tooltip>
            <Tooltip label="Zoom in">
              <Button variant="ghost" size="icon-sm" onClick={() => void zoomIn({ duration: 180 })} aria-label="Zoom in">
                <Plus className="size-3.5" />
              </Button>
            </Tooltip>
            <span
              className={cn(
                "select-none border-l border-line px-1.5 font-mono text-[10px] tabular-nums",
                zoom < 0.4 ? "text-amber-400/90" : "text-ink-subtle",
              )}
              title={zoom < 0.4 ? "Zoom in or use Find table to read names" : "Current zoom"}
            >
              {Math.round(zoom * 100)}%
            </span>
          </div>
        ) : null}

        {focus ? (
          <div className="absolute bottom-3 right-3 z-10 mr-[184px] flex items-center gap-2 rounded-md border border-line bg-panel/95 px-2 py-1 text-[10px] text-ink-muted backdrop-blur">
            <span className="font-mono text-ink">{focus}</span>
            <span className="text-ink-subtle">· {neighbors ? neighbors.size - 1 : 0} linked</span>
            <button
              type="button"
              onClick={() => setFocus(null)}
              className="rounded border border-line px-1 text-[10px] text-ink-subtle hover:text-ink"
            >
              clear
            </button>
          </div>
        ) : null}

        {graph && graph.tables.length > 0 ? (
          <div className="pointer-events-none absolute right-3 top-3 flex flex-col items-end gap-1 text-[10px] text-ink-subtle">
            <span className="rounded border border-line bg-panel/90 px-1.5 py-0.5">
              <span className="mr-1 inline-block size-1.5 rounded-full bg-amber-400 align-middle" />
              primary key
            </span>
            <span className="rounded border border-line bg-panel/90 px-1.5 py-0.5">
              <span className="mr-1 inline-block size-1.5 rounded-full bg-sky-400 align-middle" />
              foreign key
            </span>
            {graph.isolated && graph.isolated.length > 0 ? (
              <span className="flex items-center gap-1 rounded border border-line bg-panel/90 px-1.5 py-0.5">
                <Unplug className="size-2.5" />
                {formatNumber(graph.isolated.length)} isolated
              </span>
            ) : null}
          </div>
        ) : null}
      </div>
    </div>
  );
}

export function ERDView() {
  return (
    <ReactFlowProvider>
      <ERDInner />
    </ReactFlowProvider>
  );
}
