import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import * as LabelPrimitive from "@radix-ui/react-label";
import * as SeparatorPrimitive from "@radix-ui/react-separator";
import * as SwitchPrimitive from "@radix-ui/react-switch";
import { cn } from "@/lib/utils";

// ---------- Button ----------

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-md font-medium transition-colors " +
    "disabled:pointer-events-none disabled:opacity-45 focus-visible:outline-none focus-visible:ring-1 " +
    "focus-visible:ring-blue-500/70 [&_svg]:size-3.5 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        primary:
          "bg-blue-600 text-white hover:bg-blue-500 active:bg-blue-700 border border-blue-500/40",
        secondary:
          "bg-elevated text-ink border border-line hover:bg-[#222226] hover:border-line-strong light:hover:bg-zinc-100",
        outline:
          "border border-line text-ink-muted hover:text-ink hover:bg-elevated",
        ghost: "text-ink-muted hover:text-ink hover:bg-elevated",
        destructive:
          "bg-rose-600 text-white hover:bg-rose-500 active:bg-rose-700 border border-rose-500/40",
        "destructive-ghost":
          "text-rose-400 hover:bg-rose-500/10 hover:text-rose-300 border border-transparent",
        link: "text-blue-400 hover:text-blue-300 underline-offset-4 hover:underline",
      },
      size: {
        xs: "h-6 px-2 text-[11px] rounded",
        sm: "h-7 px-2.5 text-xs",
        md: "h-8 px-3 text-xs",
        lg: "h-9 px-4 text-sm",
        icon: "h-7 w-7 p-0",
        "icon-sm": "h-6 w-6 p-0 rounded",
      },
    },
    defaultVariants: { variant: "secondary", size: "sm" },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, type = "button", ...props }, ref) => (
    <button
      ref={ref}
      type={type}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  ),
);
Button.displayName = "Button";

export { buttonVariants };

// ---------- Badge ----------

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded border px-1.5 py-px text-[10px] font-medium leading-4 tracking-wide",
  {
    variants: {
      variant: {
        default: "border-line bg-elevated text-ink-muted",
        outline: "border-line text-ink-subtle",
        primary: "border-blue-500/25 bg-blue-500/10 text-blue-400",
        success: "border-emerald-500/25 bg-emerald-500/10 text-emerald-400",
        warning: "border-amber-500/25 bg-amber-500/10 text-amber-400",
        danger: "border-rose-500/30 bg-rose-500/10 text-rose-400",
        remote: "border-rose-500/40 bg-rose-500/15 text-rose-300 font-semibold",
        mono: "border-line bg-elevated font-mono text-ink-subtle",
      },
    },
    defaultVariants: { variant: "default" },
  },
);

export function Badge({
  className,
  variant,
  ...props
}: React.HTMLAttributes<HTMLSpanElement> & VariantProps<typeof badgeVariants>) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}

// ---------- Input ----------

export const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => (
    <input
      ref={ref}
      className={cn(
        "h-8 w-full rounded-md border border-line bg-app px-2.5 text-[13px] text-ink",
        "placeholder:text-ink-subtle/70 focus-visible:border-blue-500/60 focus-visible:outline-none",
        "focus-visible:ring-1 focus-visible:ring-blue-500/20 disabled:opacity-50",
        "font-normal",
        className,
      )}
      {...props}
    />
  ),
);
Input.displayName = "Input";

// ---------- Textarea ----------

export const Textarea = React.forwardRef<
  HTMLTextAreaElement,
  React.TextareaHTMLAttributes<HTMLTextAreaElement>
>(({ className, ...props }, ref) => (
  <textarea
    ref={ref}
    className={cn(
      "w-full resize-none rounded-md border border-line bg-app px-2.5 py-2 text-[13px] text-ink",
      "placeholder:text-ink-subtle/70 focus-visible:border-blue-500/60 focus-visible:outline-none",
      "focus-visible:ring-1 focus-visible:ring-blue-500/20",
      className,
    )}
    {...props}
  />
));
Textarea.displayName = "Textarea";

// ---------- Label ----------

export const Label = React.forwardRef<
  React.ElementRef<typeof LabelPrimitive.Root>,
  React.ComponentPropsWithoutRef<typeof LabelPrimitive.Root>
>(({ className, ...props }, ref) => (
  <LabelPrimitive.Root
    ref={ref}
    className={cn("text-[11px] font-medium uppercase tracking-wider text-ink-subtle", className)}
    {...props}
  />
));
Label.displayName = "Label";

// ---------- Field wrapper ----------

export function Field({
  label,
  hint,
  htmlFor,
  children,
  className,
}: {
  label: string;
  hint?: React.ReactNode;
  htmlFor?: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("space-y-1.5", className)}>
      <div className="flex items-baseline justify-between gap-3">
        <Label htmlFor={htmlFor}>{label}</Label>
        {hint ? <span className="text-[11px] text-ink-subtle">{hint}</span> : null}
      </div>
      {children}
    </div>
  );
}

// ---------- Separator ----------

export const Separator = React.forwardRef<
  React.ElementRef<typeof SeparatorPrimitive.Root>,
  React.ComponentPropsWithoutRef<typeof SeparatorPrimitive.Root>
>(({ className, orientation = "horizontal", decorative = true, ...props }, ref) => (
  <SeparatorPrimitive.Root
    ref={ref}
    decorative={decorative}
    orientation={orientation}
    className={cn(
      "shrink-0 bg-line",
      orientation === "horizontal" ? "h-px w-full" : "h-full w-px",
      className,
    )}
    {...props}
  />
));
Separator.displayName = "Separator";

// ---------- Switch ----------

export const Switch = React.forwardRef<
  React.ElementRef<typeof SwitchPrimitive.Root>,
  React.ComponentPropsWithoutRef<typeof SwitchPrimitive.Root>
>(({ className, ...props }, ref) => (
  <SwitchPrimitive.Root
    ref={ref}
    className={cn(
      "peer inline-flex h-[18px] w-8 shrink-0 cursor-pointer items-center rounded-full border border-line",
      "transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-blue-500/60",
      "data-[state=checked]:bg-blue-600 data-[state=checked]:border-blue-500/50",
      "data-[state=unchecked]:bg-zinc-700/60 disabled:cursor-not-allowed disabled:opacity-50",
      className,
    )}
    {...props}
  >
    <SwitchPrimitive.Thumb
      className={cn(
        "pointer-events-none block h-3.5 w-3.5 rounded-full bg-white shadow-sm ring-0",
        "transition-transform data-[state=checked]:translate-x-[15px] data-[state=unchecked]:translate-x-[1px]",
      )}
    />
  </SwitchPrimitive.Root>
));
Switch.displayName = "Switch";

// ---------- Kbd ----------

export function Kbd({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <kbd
      className={cn(
        "inline-flex h-[18px] min-w-[18px] items-center justify-center rounded border border-line",
        "bg-elevated px-1 font-mono text-[10px] text-ink-subtle",
        className,
      )}
    >
      {children}
    </kbd>
  );
}

// ---------- Spinner ----------

export function Spinner({ className }: { className?: string }) {
  return (
    <span
      role="status"
      aria-label="Loading"
      className={cn(
        "inline-block size-3.5 animate-spin rounded-full border-[1.5px] border-current border-t-transparent",
        className,
      )}
    />
  );
}

// ---------- Tooltip-style hint (native, no JS) ----------

export function Hint({ text, children }: { text: string; children: React.ReactElement }) {
  return (
    <span title={text} className="contents">
      {children}
    </span>
  );
}
