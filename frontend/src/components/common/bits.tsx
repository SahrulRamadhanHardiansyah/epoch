import * as React from "react";
import { Check, Copy } from "lucide-react";
import type { Engine, HealthState } from "@/types";
import { cn, ENGINE_ABBR, ENGINE_LABEL, healthDotClass, healthStateLabel } from "@/lib/utils";
import { Tooltip } from "@/components/ui/menu";

/** Compact square glyph used beside connection names. */
export function EngineGlyph({
  engine,
  className,
  size = "md",
}: {
  engine: Engine;
  className?: string;
  size?: "sm" | "md";
}) {
  return (
    <span
      title={ENGINE_LABEL[engine]}
      className={cn(
        "grid shrink-0 place-items-center rounded border font-mono font-semibold tracking-tighter",
        size === "sm" ? "size-4 text-[8px]" : "size-5 text-[9px]",
        engine === "mysql" && "border-amber-500/25 bg-amber-500/10 text-amber-400",
        engine === "postgres" && "border-sky-500/25 bg-sky-500/10 text-sky-400",
        engine === "sqlite" && "border-emerald-500/25 bg-emerald-500/10 text-emerald-400",
        className,
      )}
    >
      {ENGINE_ABBR[engine]}
    </span>
  );
}

export function HealthDot({
  state,
  className,
  withLabel = false,
}: {
  state: HealthState;
  className?: string;
  withLabel?: boolean;
}) {
  const dot = (
    <span
      aria-label={healthStateLabel(state)}
      className={cn("inline-block size-1.5 rounded-full", healthDotClass(state), className)}
    />
  );
  if (!withLabel) return dot;
  return (
    <span className="inline-flex items-center gap-1.5 text-[11px] text-ink-subtle">
      {dot}
      {healthStateLabel(state)}
    </span>
  );
}

export function SectionLabel({
  children,
  action,
  className,
}: {
  children: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex items-center justify-between px-3", className)}>
      <span className="text-[10px] font-medium uppercase tracking-[0.08em] text-ink-subtle">
        {children}
      </span>
      {action}
    </div>
  );
}

export function CopyButton({
  value,
  label = "Copy",
  className,
  size = "icon-sm",
}: {
  value: string;
  label?: string;
  className?: string;
  size?: "icon-sm" | "sm";
}) {
  const [copied, setCopied] = React.useState(false);
  const timer = React.useRef<number | null>(null);

  React.useEffect(
    () => () => {
      if (timer.current) window.clearTimeout(timer.current);
    },
    [],
  );

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      timer.current = window.setTimeout(() => setCopied(false), 1400);
    } catch {
      setCopied(false);
    }
  };

  return (
    <Tooltip label={copied ? "Copied" : label}>
      <button
        type="button"
        onClick={copy}
        className={cn(
          "inline-flex items-center gap-1 rounded border border-transparent text-ink-subtle",
          "hover:border-line hover:bg-elevated hover:text-ink",
          size === "icon-sm" ? "size-6 justify-center" : "h-6 px-1.5 text-[10px]",
          className,
        )}
        aria-label={label}
      >
        {copied ? <Check className="size-3 text-emerald-400" /> : <Copy className="size-3" />}
        {size === "sm" ? (copied ? "Copied" : label) : null}
      </button>
    </Tooltip>
  );
}

/** Muted inline note used under forms and in empty panels. */
export function Note({ children, className }: { children: React.ReactNode; className?: string }) {
  return <p className={cn("text-[11px] leading-relaxed text-ink-subtle", className)}>{children}</p>;
}

/** Thin full-width divider that matches panel borders. */
export function HRow({ className }: { className?: string }) {
  return <div className={cn("h-px w-full bg-line", className)} />;
}

export function KeyHint({ keys }: { keys: string[] }) {
  return (
    <span className="flex items-center gap-1">
      {keys.map((key) => (
        <kbd
          key={key}
          className="inline-flex h-4 min-w-4 items-center justify-center rounded border border-line bg-app px-1 font-mono text-[9px] text-ink-subtle"
        >
          {key}
        </kbd>
      ))}
    </span>
  );
}
