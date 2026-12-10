import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import type { Engine, HealthState, SourceType } from "@/types";

export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

// ---------- formatting ----------

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  const digits = value >= 100 || unit === 0 ? 0 : value >= 10 ? 1 : 2;
  return `${value.toFixed(digits)} ${units[unit]}`;
}

export function formatNumber(n: number): string {
  if (!Number.isFinite(n)) return "0";
  return new Intl.NumberFormat("en-US").format(n);
}

/**
 * Plain-language explanation for a snapshot flagged as partial. Kept here so
 * the timeline card, the inspector and any future caller say the same thing.
 */
export function truncationNote(snapshot: {
  truncatedTables: number;
  rowLimit: number;
}): string {
  const cap = snapshot.rowLimit > 0 ? formatNumber(snapshot.rowLimit) : "the configured";
  const tables =
    snapshot.truncatedTables === 1
      ? "1 table"
      : `${formatNumber(snapshot.truncatedTables)} tables`;
  return (
    `${tables} hit the ${cap}-row capture cap, so this snapshot holds partial rows. ` +
    "Diffs and restores only see the rows Epoch saved — raise the row capture " +
    "limit in Settings for a complete copy."
  );
}

export function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return "—";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(ms < 10_000 ? 1 : 0)} s`;
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.round((ms % 60_000) / 1000);
  return `${minutes}m ${seconds}s`;
}

export function formatDateTime(iso: string): string {
  const date = parseDate(iso);
  if (!date) return "—";
  return new Intl.DateTimeFormat(undefined, {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

export function formatTime(iso: string): string {
  const date = parseDate(iso);
  if (!date) return "—";
  return new Intl.DateTimeFormat(undefined, {
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

export function formatRelative(iso: string): string {
  const date = parseDate(iso);
  if (!date) return "—";
  const diff = Date.now() - date.getTime();
  const seconds = Math.round(diff / 1000);
  const formatter = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });
  if (Math.abs(seconds) < 60) return formatter.format(-seconds, "second");
  const minutes = Math.round(seconds / 60);
  if (Math.abs(minutes) < 60) return formatter.format(-minutes, "minute");
  const hours = Math.round(minutes / 60);
  if (Math.abs(hours) < 24) return formatter.format(-hours, "hour");
  const days = Math.round(hours / 24);
  if (Math.abs(days) < 30) return formatter.format(-days, "day");
  const months = Math.round(days / 30);
  if (Math.abs(months) < 12) return formatter.format(-months, "month");
  return formatter.format(-Math.round(months / 12), "year");
}

function parseDate(iso: string): Date | null {
  if (!iso) return null;
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? null : date;
}

export function plural(count: number, singular: string, pluralForm?: string): string {
  const word = count === 1 ? singular : pluralForm ?? `${singular}s`;
  return `${formatNumber(count)} ${word}`;
}

// ---------- domain labels ----------

export const ENGINE_LABEL: Record<Engine, string> = {
  mysql: "MySQL",
  postgres: "PostgreSQL",
  sqlite: "SQLite",
};

export const ENGINE_ABBR: Record<Engine, string> = {
  mysql: "MY",
  postgres: "PG",
  sqlite: "SQ",
};

export const ENGINE_TINT: Record<Engine, string> = {
  mysql: "text-amber-400 bg-amber-500/10 border-amber-500/20",
  postgres: "text-sky-400 bg-sky-500/10 border-sky-500/20",
  sqlite: "text-emerald-400 bg-emerald-500/10 border-emerald-500/20",
};

export const SOURCE_LABEL: Record<SourceType, string> = {
  docker: "Docker",
  local: "Local",
  remote: "Remote",
};

export function healthStateLabel(state: HealthState): string {
  switch (state) {
    case "connected":
      return "Connected";
    case "offline":
      return "Offline";
    case "error":
      return "Error";
    default:
      return "Unknown";
  }
}

export function healthDotClass(state: HealthState): string {
  switch (state) {
    case "connected":
      return "bg-emerald-500 shadow-[0_0_0_2px_rgba(16,185,129,0.14)]";
    case "offline":
      return "bg-zinc-500";
    case "error":
      return "bg-rose-500 shadow-[0_0_0_2px_rgba(244,63,94,0.14)]";
    default:
      return "bg-zinc-600";
  }
}

/** A connection is "remote" when the user marked it so, never inferred. */
export function isRemote(sourceType: SourceType): boolean {
  return sourceType === "remote";
}

export function shortPath(path: string, max = 48): string {
  if (path.length <= max) return path;
  const head = path.slice(0, Math.ceil(max / 2) - 1);
  const tail = path.slice(-Math.floor(max / 2));
  return `${head}…${tail}`;
}

export function parseTableKey(key: string): string[] {
  if (!key) return [];
  return key.split("\u001f");
}
