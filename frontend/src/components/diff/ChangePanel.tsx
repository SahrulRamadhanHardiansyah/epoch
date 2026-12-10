import { useState, type ReactNode } from "react";
import { ArrowRight, CirclePlus, CircleMinus, PencilLine, KeyRound, Layers } from "lucide-react";
import type {
  ColumnDiff,
  DiffKind,
  RowDiff,
  RowValues,
  TableDataDiff,
  TableDiff,
} from "@/types";
import { Badge } from "@/components/ui/primitives";
import { cn, formatNumber } from "@/lib/utils";

const KIND_LABEL: Record<DiffKind, string> = {
  added: "added",
  removed: "removed",
  modified: "modified",
  same: "unchanged",
  "type-changed": "type changed",
};

function kindClass(kind: DiffKind): string {
  switch (kind) {
    case "added":
      return "text-emerald-400";
    case "removed":
      return "text-rose-400";
    case "modified":
    case "type-changed":
      return "text-amber-400";
    default:
      return "text-ink-subtle";
  }
}

/**
 * Go marshals empty slices as `null`, so every slice on a diff payload may be
 * absent — reading `.length` straight off it crashed the whole Diff view.
 */
function list<T>(value: T[] | null | undefined): T[] {
  return Array.isArray(value) ? value : [];
}

function cellText(value: string | null | undefined): string {
  if (value === null || value === undefined) return "NULL";
  if (value === "") return "empty";
  return value.length > 72 ? `${value.slice(0, 69)}…` : value;
}

function Value({ value, tone }: { value: string | null | undefined; tone?: "old" | "new" }) {
  const isNull = value === null || value === undefined;
  return (
    <span
      className={cn(
        "break-all font-mono text-[10.5px]",
        isNull
          ? "italic text-ink-subtle/70"
          : tone === "old"
            ? "text-rose-300/80 line-through decoration-rose-400/40"
            : tone === "new"
              ? "text-emerald-300"
              : "text-ink-muted",
      )}
    >
      {cellText(value)}
    </span>
  );
}

function RowKey({ values, keys }: { values: RowValues; keys: string[] | null | undefined }) {
  // A dropped table has no columns left, so `primaryKey` arrives as null.
  const cols = list(keys).length > 0 ? list(keys) : Object.keys(values).slice(0, 2);
  return (
    <span className="flex items-center gap-1.5 text-[10px] text-ink-subtle">
      <KeyRound className="size-2.5 shrink-0" />
      <span className="truncate font-mono">
        {cols.map((col) => `${col}=${values[col] ?? "NULL"}`).join(", ")}
      </span>
    </span>
  );
}

function GroupHeader({
  icon,
  label,
  count,
  tone,
}: {
  icon: ReactNode;
  label: string;
  count: number;
  tone: "added" | "removed" | "modified";
}) {
  return (
    <div className="flex items-center gap-1.5 border-b border-line px-2.5 py-1.5">
      <span
        className={cn(
          tone === "added" && "text-emerald-400",
          tone === "removed" && "text-rose-400",
          tone === "modified" && "text-amber-400",
        )}
      >
        {icon}
      </span>
      <span className="text-[10px] font-medium uppercase tracking-wider text-ink-muted">
        {label}
      </span>
      <span className="font-mono text-[10px] text-ink-subtle">{formatNumber(count)}</span>
    </div>
  );
}

const PAGE = 12;

function AddedRows({ diff }: { diff: TableDataDiff }) {
  const [expanded, setExpanded] = useState(false);
  const rows = diff.added ?? [];
  if (rows.length === 0) return null;
  const shown = expanded ? rows : rows.slice(0, PAGE);
  return (
    <div className="overflow-hidden rounded-md border border-line">
      <GroupHeader
        icon={<CirclePlus className="size-3" />}
        label="Rows added"
        count={diff.addedCount}
        tone="added"
      />
      <div className="divide-y divide-line/70">
        {shown.map((row, index) => (
          <div key={index} className="space-y-1 px-2.5 py-1.5">
            {row.new ? <RowKey values={row.new} keys={diff.primaryKey} /> : null}
            <div className="flex flex-wrap gap-x-3 gap-y-0.5">
              {row.new
                ? Object.entries(row.new)
                    .slice(0, 6)
                    .map(([column, value]) => (
                      <span key={column} className="text-[10px]">
                        <span className="text-ink-subtle">{column}=</span>
                        <Value value={value} tone="new" />
                      </span>
                    ))
                : null}
              {row.new && Object.keys(row.new).length > 6 ? (
                <span className="text-[10px] text-ink-subtle">
                  +{Object.keys(row.new).length - 6} columns
                </span>
              ) : null}
            </div>
          </div>
        ))}
      </div>
      {rows.length > PAGE ? (
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="w-full border-t border-line px-2.5 py-1 text-left text-[10px] text-blue-400 hover:bg-elevated/40"
        >
          {expanded ? "Show fewer" : `Show ${formatNumber(rows.length - PAGE)} more`}
        </button>
      ) : null}
    </div>
  );
}

function RemovedRows({ diff }: { diff: TableDataDiff }) {
  const [expanded, setExpanded] = useState(false);
  const rows = diff.removed ?? [];
  if (rows.length === 0) return null;
  const shown = expanded ? rows : rows.slice(0, PAGE);
  return (
    <div className="overflow-hidden rounded-md border border-line">
      <GroupHeader
        icon={<CircleMinus className="size-3" />}
        label="Rows removed"
        count={diff.removedCount}
        tone="removed"
      />
      <div className="divide-y divide-line/70">
        {shown.map((row, index) => (
          <div key={index} className="px-2.5 py-1.5">
            {row.old ? <RowKey values={row.old} keys={diff.primaryKey} /> : null}
          </div>
        ))}
      </div>
      {rows.length > PAGE ? (
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="w-full border-t border-line px-2.5 py-1 text-left text-[10px] text-blue-400 hover:bg-elevated/40"
        >
          {expanded ? "Show fewer" : `Show ${formatNumber(rows.length - PAGE)} more`}
        </button>
      ) : null}
    </div>
  );
}

function ModifiedRows({ diff }: { diff: TableDataDiff }) {
  const [expanded, setExpanded] = useState(false);
  const rows = diff.modified ?? [];
  if (rows.length === 0) return null;
  const shown = expanded ? rows : rows.slice(0, PAGE);
  return (
    <div className="overflow-hidden rounded-md border border-line">
      <GroupHeader
        icon={<PencilLine className="size-3" />}
        label="Rows modified"
        count={diff.modifiedCount}
        tone="modified"
      />
      <div className="divide-y divide-line/70">
        {shown.map((row: RowDiff, index: number) => (
          <div key={index} className="space-y-1 px-2.5 py-2">
            {row.old ? <RowKey values={row.old} keys={diff.primaryKey} /> : null}
            <div className="space-y-1">
              {(row.cells ?? []).slice(0, 8).map((cell) => (
                <div key={cell.column} className="flex flex-wrap items-baseline gap-1.5">
                  <span className="min-w-[90px] text-[10px] text-ink-subtle">{cell.column}</span>
                  <Value value={cell.old} tone="old" />
                  <ArrowRight className="size-2.5 shrink-0 text-ink-subtle" />
                  <Value value={cell.new} tone="new" />
                </div>
              ))}
              {(row.cells?.length ?? 0) > 8 ? (
                <span className="text-[10px] text-ink-subtle">
                  +{formatNumber((row.cells?.length ?? 0) - 8)} more columns changed
                </span>
              ) : null}
            </div>
          </div>
        ))}
      </div>
      {rows.length > PAGE ? (
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="w-full border-t border-line px-2.5 py-1 text-left text-[10px] text-blue-400 hover:bg-elevated/40"
        >
          {expanded ? "Show fewer" : `Show ${formatNumber(rows.length - PAGE)} more`}
        </button>
      ) : null}
    </div>
  );
}

function SchemaSection({ diff }: { diff: TableDiff }) {
  const changedColumns = list(diff.columns).filter((c) => c.kind !== "same");
  const hasIndexes = list(diff.indexesAdded).length + list(diff.indexesRemoved).length > 0;
  const hasKeys = list(diff.foreignKeysAdded).length + list(diff.foreignKeysRemoved).length > 0;
  if (changedColumns.length === 0 && !hasIndexes && !hasKeys) return null;

  return (
    <div className="overflow-hidden rounded-md border border-line">
      <div className="flex items-center gap-1.5 border-b border-line px-2.5 py-1.5">
        <Layers className="size-3 text-amber-400" />
        <span className="text-[10px] font-medium uppercase tracking-wider text-ink-muted">
          Schema
        </span>
        <Badge variant="warning" className="ml-1">
          {KIND_LABEL[diff.kind]}
        </Badge>
      </div>
      {changedColumns.length > 0 ? (
        <div className="divide-y divide-line/70">
          {changedColumns.map((column: ColumnDiff) => (
            <div key={column.name} className="flex flex-wrap items-center gap-2 px-2.5 py-1.5">
              <code className="font-mono text-[11px] text-ink">{column.name}</code>
              <Badge
                variant={
                  column.kind === "added" ? "success" : column.kind === "removed" ? "danger" : "warning"
                }
              >
                {KIND_LABEL[column.kind]}
              </Badge>
              <span className="flex items-center gap-1 font-mono text-[10px] text-ink-subtle">
                {column.base ? (
                  <span className={column.kind === "removed" ? "text-rose-300" : ""}>
                    {column.base.dataType}
                  </span>
                ) : null}
                {column.base && column.target ? <ArrowRight className="size-2.5" /> : null}
                {column.target ? (
                  <span className={column.kind !== "removed" ? "text-emerald-300" : ""}>
                    {column.target.dataType}
                  </span>
                ) : null}
              </span>
              {list(column.changes).length > 0 ? (
                <span className="text-[10px] text-ink-subtle">{list(column.changes).join(", ")}</span>
              ) : null}
            </div>
          ))}
        </div>
      ) : null}
      {hasIndexes || hasKeys ? (
        <div className="space-y-1 border-t border-line px-2.5 py-1.5 text-[10px] text-ink-muted">
          {list(diff.indexesAdded).map((index) => (
            <p key={`ia-${index.name}`}>
              <span className={kindClass("added")}>+ index</span> <code>{index.name}</code>{" "}
              <span className="text-ink-subtle">{index.columns.join(", ")}</span>
            </p>
          ))}
          {list(diff.indexesRemoved).map((index) => (
            <p key={`ir-${index.name}`}>
              <span className={kindClass("removed")}>− index</span> <code>{index.name}</code>
            </p>
          ))}
          {list(diff.foreignKeysAdded).map((fk) => (
            <p key={`fa-${fk.name}`}>
              <span className={kindClass("added")}>+ fk</span> <code>{fk.name}</code>{" "}
              <span className="text-ink-subtle">
                {fk.columns.join(", ")} → {fk.refTable}.{fk.refColumns.join(", ")}
              </span>
            </p>
          ))}
          {list(diff.foreignKeysRemoved).map((fk) => (
            <p key={`fr-${fk.name}`}>
              <span className={kindClass("removed")}>− fk</span> <code>{fk.name}</code>
            </p>
          ))}
        </div>
      ) : null}
    </div>
  );
}

export function ChangePanel({
  tableDiff,
  dataDiff,
}: {
  tableDiff: TableDiff | null;
  dataDiff: TableDataDiff | null;
}) {
  if (!tableDiff && !dataDiff) {
    return (
      <div className="grid h-full place-items-center">
        <p className="text-xs text-ink-subtle">Select a table to inspect its changes.</p>
      </div>
    );
  }

  const nothing =
    (!tableDiff ||
      (tableDiff.kind === "same" &&
        list(tableDiff.columns).every((c) => c.kind === "same") &&
        list(tableDiff.indexesAdded).length === 0 &&
        list(tableDiff.indexesRemoved).length === 0)) &&
    (!dataDiff ||
      (dataDiff.addedCount === 0 && dataDiff.removedCount === 0 && dataDiff.modifiedCount === 0));

  return (
    <div className="space-y-4 px-4 py-4">
      <div className="flex items-baseline justify-between">
        <div>
          <h2 className="text-sm font-semibold tracking-tight text-ink">
            {tableDiff?.name ?? dataDiff?.table}
          </h2>
          <p className="mt-0.5 text-[10px] text-ink-subtle">
            {tableDiff ? `${formatNumber(tableDiff.baseRowCount)} → ${formatNumber(tableDiff.targetRowCount)} rows` : null}
            {dataDiff ? ` · ${formatNumber(dataDiff.comparedRows)} rows compared` : ""}
          </p>
        </div>
        {dataDiff?.truncated ? (
          <Badge variant="warning">truncated at 500 changes</Badge>
        ) : null}
      </div>

      {dataDiff?.primaryKeyMissing ? (
        <p className="rounded border border-amber-500/25 bg-amber-500/[0.06] px-2.5 py-1.5 text-[10px] text-amber-300">
          No primary key — rows are matched by a content hash, so modified rows appear as
          add + remove.
        </p>
      ) : null}

      {nothing ? (
        <p className="text-xs text-ink-subtle">This table is identical in both states.</p>
      ) : (
        <>
          {tableDiff ? <SchemaSection diff={tableDiff} /> : null}
          {dataDiff ? (
            <div className="space-y-2">
              <p className="text-[10px] font-medium uppercase tracking-wider text-ink-subtle">Rows</p>
              <AddedRows diff={dataDiff} />
              <RemovedRows diff={dataDiff} />
              <ModifiedRows diff={dataDiff} />
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
