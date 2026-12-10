import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { KeyRound, Link2, Table2 } from "lucide-react";
import type { ERDColumn, ERDTable } from "@/types";
import { cn, formatNumber, plural } from "@/lib/utils";

export type TableNodeType = Node<{ table: ERDTable; compact?: boolean }, "table">;

export const NODE_WIDTH = 232;
export const HEADER_HEIGHT = 34;
export const ROW_HEIGHT = 20;

export function tableNodeHeight(table: ERDTable): number {
  return HEADER_HEIGHT + Math.max(1, table.columns.length) * ROW_HEIGHT + (table.isJoinTable ? 18 : 0) + 6;
}

/** Height of a collapsed card: header plus the 1px borders. */
export function compactNodeHeight(): number {
  return HEADER_HEIGHT + 2;
}

function ColumnRow({ column }: { column: ERDColumn }) {
  return (
    <div className="flex h-5 items-center gap-1.5 px-2.5">
      <span className="flex w-3 shrink-0 justify-center">
        {column.isPrimaryKey ? (
          <KeyRound className="size-2.5 text-amber-400" />
        ) : column.isForeignKey ? (
          <Link2 className="size-2.5 text-sky-400" />
        ) : null}
      </span>
      <span
        className={cn(
          "min-w-0 flex-1 truncate font-mono text-[10px]",
          column.isPrimaryKey ? "text-ink" : "text-ink-muted",
        )}
      >
        {column.name}
      </span>
      <span className="shrink-0 font-mono text-[9px] uppercase text-ink-subtle/80">
        {column.dataType.replace(/\(.*\)/, "").slice(0, 14)}
      </span>
      {column.nullable ? (
        <span className="w-1 shrink-0 text-center text-[9px] text-ink-subtle/40">?</span>
      ) : (
        <span className="w-1 shrink-0" />
      )}
    </div>
  );
}

export function TableNode({ data, selected }: NodeProps<TableNodeType>) {
  const { table, compact } = data;
  return (
    <div
      style={{ width: NODE_WIDTH }}
      className={cn(
        "overflow-hidden rounded-md border bg-panel font-sans shadow-[0_8px_24px_-12px_rgba(0,0,0,0.9)]",
        selected ? "border-blue-500/70 ring-1 ring-blue-500/20" : "border-line",
      )}
    >
      <Handle
        type="target"
        position={Position.Left}
        className="!size-1.5 !border-0 !bg-zinc-600 opacity-0"
      />
      <div
        style={{ height: HEADER_HEIGHT }}
        className={cn(
          "flex items-center gap-1.5 border-b border-line px-2.5",
          compact && "border-b-0",
          table.isJoinTable ? "bg-violet-500/[0.07]" : "bg-elevated/70",
        )}
      >
        <Table2 className="size-3 shrink-0 text-ink-subtle" />
        <span className="min-w-0 flex-1 truncate text-[11px] font-medium text-ink">{table.name}</span>
        {compact ? (
          <span className="shrink-0 font-mono text-[9px] text-ink-subtle/80">
            {plural(table.columns.length, "col")}
          </span>
        ) : null}
        <span className="shrink-0 font-mono text-[9px] text-ink-subtle">
          {formatNumber(table.rowCount)}
        </span>
      </div>

      {compact ? null : (
        <>
          <div className="py-0.5">
            {table.columns.length === 0 ? (
              <div className="px-2.5 py-1 text-[10px] italic text-ink-subtle">No columns</div>
            ) : (
              table.columns.map((column) => <ColumnRow key={column.name} column={column} />)
            )}
          </div>

          {table.isJoinTable ? (
            <div className="border-t border-line px-2.5 py-1 text-[9px] uppercase tracking-wider text-violet-300/70">
              join table
            </div>
          ) : null}
        </>
      )}

      <Handle
        type="source"
        position={Position.Right}
        className="!size-1.5 !border-0 !bg-zinc-600 opacity-0"
      />
    </div>
  );
}
