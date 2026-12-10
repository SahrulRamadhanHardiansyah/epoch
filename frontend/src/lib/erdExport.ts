import { toPng, toSvg } from "html-to-image";
import {
  NODE_WIDTH,
  compactNodeHeight,
  tableNodeHeight,
  type TableNodeType,
} from "@/components/erd/TableNode";

export type ErdExportFormat = "png" | "svg";

/** Breathing room around the diagram so shadows and arrowheads never clip. */
const PADDING = 48;
/** Longest exported edge in pixels; larger schemas scale down from here. */
const MAX_EDGE = 4096;
/** Raster budget: PNGs are rendered at up to 2x while staying under this. */
const MAX_PIXELS = 16_000_000;

export type ExportLayout = {
  width: number;
  height: number;
  /** CSS transform that maps diagram coordinates onto the export canvas. */
  transform: string;
};

function nodeSize(node: TableNodeType): { width: number; height: number } {
  return {
    width: NODE_WIDTH,
    height: node.data.compact ? compactNodeHeight() : tableNodeHeight(node.data.table),
  };
}

/**
 * Fits every node into an export canvas. Bounds are derived from the layout
 * coordinates and the exact node heights, not from React Flow's measured DOM,
 * so an export never drops half a card at the edge.
 */
export function exportLayout(nodes: TableNodeType[]): ExportLayout | null {
  if (nodes.length === 0) return null;
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const node of nodes) {
    const size = nodeSize(node);
    minX = Math.min(minX, node.position.x);
    minY = Math.min(minY, node.position.y);
    maxX = Math.max(maxX, node.position.x + size.width);
    maxY = Math.max(maxY, node.position.y + size.height);
  }
  const contentWidth = maxX - minX + PADDING * 2;
  const contentHeight = maxY - minY + PADDING * 2;
  const scale = Math.min(1, MAX_EDGE / Math.max(contentWidth, contentHeight));
  return {
    width: Math.max(1, Math.round(contentWidth * scale)),
    height: Math.max(1, Math.round(contentHeight * scale)),
    transform:
      `translate(${(-minX + PADDING) * scale}px, ${(-minY + PADDING) * scale}px) ` +
      `scale(${scale})`,
  };
}

/**
 * Renders the live React Flow viewport to a PNG or SVG data URL with the app
 * theme's canvas colour baked in, so exports match what is on screen.
 */
export async function renderDiagram(
  viewport: HTMLElement,
  nodes: TableNodeType[],
  format: ErdExportFormat,
  backgroundColor: string,
): Promise<{ dataUrl: string; width: number; height: number }> {
  const layout = exportLayout(nodes);
  if (!layout) throw new Error("There is nothing to export yet.");
  // PNG stays crisp on retina/high-DPI printing without exploding past the
  // raster budget; vector output is resolution-independent already.
  const pixelRatio =
    format === "png"
      ? Math.max(1, Math.min(2, Math.sqrt(MAX_PIXELS / (layout.width * layout.height))))
      : 1;
  const options = {
    backgroundColor,
    width: layout.width,
    height: layout.height,
    pixelRatio,
    cacheBust: true,
    style: {
      width: `${layout.width}px`,
      height: `${layout.height}px`,
      transform: layout.transform,
      transformOrigin: "top left",
    },
  };
  const dataUrl =
    format === "png"
      ? await toPng(viewport, options)
      : await toSvg(viewport, options);
  return { dataUrl, width: layout.width, height: layout.height };
}

/** Hands a data URL to the browser's downloader. */
export function downloadDataUrl(dataUrl: string, filename: string): void {
  const link = document.createElement("a");
  link.href = dataUrl;
  link.download = filename;
  link.rel = "noopener";
  document.body.appendChild(link);
  link.click();
  link.remove();
}

/** File stem shared by every export of one diagram. */
export function exportFilename(database: string, source: string, extension: string): string {
  const safe = (database || "schema").replace(/[^a-zA-Z0-9._-]+/g, "-");
  const tag = source === "LIVE" ? "live" : source.slice(0, 7);
  return `${safe}-${tag}-erd.${extension}`;
}
