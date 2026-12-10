import type { Branch, Snapshot } from "@/types";

export const ROW_HEIGHT = 64;
const LANE_WIDTH = 14;
const PAD_LEFT = 10;

export const BRANCH_COLORS = [
  "#3b82f6",
  "#10b981",
  "#a78bfa",
  "#f59e0b",
  "#22d3ee",
  "#f472b6",
];

export function branchColor(index: number): string {
  return BRANCH_COLORS[index % BRANCH_COLORS.length];
}

export function laneWidth(branchCount: number): number {
  return PAD_LEFT * 2 + Math.max(1, branchCount) * LANE_WIDTH;
}

/**
 * Git-style lane graph drawn as one SVG behind the snapshot rows. Lanes are
 * assigned per branch; parent links that cross lanes are drawn as curves.
 */
export function SnapshotGraph({
  snapshots,
  branches,
  focusedId,
}: {
  snapshots: Snapshot[];
  branches: Branch[];
  focusedId: string | null;
}) {
  const lanes = new Map<string, number>();
  branches.forEach((branch, index) => lanes.set(branch.id, index));
  // Snapshots on an unknown branch fall into the last lane rather than vanishing.
  const fallbackLane = Math.max(0, branches.length - 1);

  const laneOf = (snapshot: Snapshot): number =>
    lanes.get(snapshot.branchId) ?? fallbackLane;

  const indexById = new Map<string, number>();
  snapshots.forEach((snapshot, index) => indexById.set(snapshot.id, index));

  const x = (lane: number) => PAD_LEFT + lane * LANE_WIDTH + LANE_WIDTH / 2;
  const y = (row: number) => row * ROW_HEIGHT + ROW_HEIGHT / 2;
  const width = laneWidth(branches.length);
  const height = snapshots.length * ROW_HEIGHT;

  const segments: { lane: number; from: number; to: number }[] = [];
  const laneRows = new Map<number, number[]>();
  snapshots.forEach((snapshot, row) => {
    const lane = laneOf(snapshot);
    const list = laneRows.get(lane) ?? [];
    list.push(row);
    laneRows.set(lane, list);
  });
  laneRows.forEach((rows, lane) => {
    segments.push({ lane, from: rows[0], to: rows[rows.length - 1] });
  });

  const curves: { from: Snapshot; to: Snapshot; color: string }[] = [];
  snapshots.forEach((snapshot) => {
    if (!snapshot.parentId) return;
    const parent = snapshots[indexById.get(snapshot.parentId) ?? -1];
    if (!parent) return;
    if (laneOf(parent) === laneOf(snapshot)) return;
    curves.push({
      from: snapshot,
      to: parent,
      color: branchColor(laneOf(snapshot)),
    });
  });

  return (
    <svg
      width={width}
      height={height}
      viewBox={`0 0 ${width} ${height}`}
      className="pointer-events-none absolute left-0 top-0"
      aria-hidden
    >
      {segments.map((segment) => (
        <line
          key={`seg-${segment.lane}`}
          x1={x(segment.lane)}
          y1={y(segment.from)}
          x2={x(segment.lane)}
          y2={y(segment.to)}
          stroke={branchColor(segment.lane)}
          strokeOpacity={0.28}
          strokeWidth={1.5}
        />
      ))}

      {curves.map((curve, index) => {
        const fromRow = indexById.get(curve.from.id) ?? 0;
        const toRow = indexById.get(curve.to.id) ?? 0;
        const x1 = x(laneOf(curve.from));
        const y1 = y(fromRow);
        const x2 = x(laneOf(curve.to));
        const y2 = y(toRow);
        return (
          <path
            key={`curve-${index}`}
            d={`M ${x1} ${y1} C ${x1} ${y1 + ROW_HEIGHT / 2}, ${x2} ${y2 - ROW_HEIGHT / 2}, ${x2} ${y2}`}
            fill="none"
            stroke={curve.color}
            strokeOpacity={0.35}
            strokeWidth={1.2}
          />
        );
      })}

      {snapshots.map((snapshot, row) => {
        const lane = laneOf(snapshot);
        const cx = x(lane);
        const cy = y(row);
        const color = branchColor(lane);
        const focused = snapshot.id === focusedId;
        const head = branches.find((b) => b.headSnapshotId === snapshot.id);
        return (
          <g key={snapshot.id}>
            {focused || head ? (
              <circle
                cx={cx}
                cy={cy}
                r={6.5}
                fill="#09090b"
                stroke={color}
                strokeOpacity={focused ? 0.8 : 0.35}
                strokeWidth={1.2}
              />
            ) : null}
            <circle cx={cx} cy={cy} r={focused ? 3.6 : 3} fill={color} />
            {snapshot.isAutoBackup ? (
              <circle cx={cx} cy={cy} r={5.5} fill="none" stroke="#f59e0b" strokeOpacity={0.3} />
            ) : null}
          </g>
        );
      })}
    </svg>
  );
}
