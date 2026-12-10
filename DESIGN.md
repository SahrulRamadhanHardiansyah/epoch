# Epoch — UI/UX Design Guidelines (DESIGN.md)

## 1. Design Philosophy (Anti-AI Slop)
Epoch must feel like a **native, precision-crafted desktop developer tool**—inspired by **Linear**, **TablePlus**, and **GitHub Desktop**.
- **NO "AI Slop":** Strictly forbid purple/neon gradients, oversized hero banners, marketing copy, excessive drop-shadows, floating blobs, or rounded-3xl web cards.
- **Information Density:** Clean, scannable, and purposeful. Every pixel should serve a function.
- **Desktop-Native Shell:** Fixed viewport (`h-screen w-screen overflow-hidden select-none` on chrome). No outer page scrollbars; only internal panels scroll independently.

## 2. Color Palette & Surfaces
Default to a crisp **Dark Mode** (with optional Light Mode toggle) using Tailwind's **Zinc** scale:
- **App Background:** `bg-zinc-950` (`#09090b`)
- **Sidebar & Panel Surfaces:** `bg-zinc-900` (`#18181b`)
- **Elevated / Hover States:** `bg-zinc-800/70` (`#27272a`)
- **Borders:** Subtle 1px solid dividers (`border-zinc-800`) instead of heavy shadows.
- **Primary Accent:** Crisp Blue (`blue-500` / `blue-600`) for primary actions (e.g., *Save Snapshot*).
- **Semantic Diff & Status Colors:**
  - Added / Connected: `emerald-500` (subtle tint `bg-emerald-500/10 text-emerald-400`)
  - Deleted / Remote Danger: `rose-500` (subtle tint `bg-rose-500/10 text-rose-400`)
  - Modified / Warning: `amber-500` (subtle tint `bg-amber-500/10 text-amber-400`)

## 3. Typography
- **UI Font:** `Inter` (or system sans-serif stack) for labels, navigation, and modals.
- **Data / Code Font:** `JetBrains Mono` (or `ui-monospace`) for table names, snapshot hashes (`#a4f92b`), SQL previews, ports, and diff values.
- **Sizing:** Compact desktop scale (`text-xs` = 12px for metadata/badges, `text-sm` = 13px–14px for body/lists, `text-base` = 16px for panel headers).

## 4. Layout Structure (3-Zone Desktop Shell)
1. **Left Sidebar (`w-64`, fixed):**
   - **Header:** App logo ("Epoch") + `+` button to add/scan connections.
   - **Connections List:** Grouped by source (`Docker`, `Local`, `Remote`). Each item shows engine icon, name, and a small status dot. Remote connections display a red `REMOTE` pill badge.
   - **Branches Section (for active connection):** Clean list of branches with active checkmark and `+ New Branch` button.
2. **Main Workspace (flex-1):**
   - **Top Toolbar (`h-12`, `border-b border-zinc-800`):**
     - Left: Active Database Name + Active Branch Selector.
     - Center: Segmented Tab Control (`Timeline` | `Diff` | `ERD`).
     - Right: Primary CTA button **`Save Snapshot`** (`Ctrl+S`).
   - **Content Area:**
     - **Timeline View:** Split or clean list showing commit-style timeline with vertical connecting line, snapshot message, hash, timestamp, table/row count, and hover actions (`Restore`, `Diff with Live`, `Branch from here`).
     - **Diff View:** Left mini-list of changed tables; right side shows side-by-side or unified color-coded schema & row changes.
     - **ERD View:** Full-bleed React Flow canvas with subtle dot grid (`#27272a`), clean table cards showing PK/FK icons, and smooth bezier relationship edges.
3. **Bottom Status Bar (`h-7`, `border-t border-zinc-800`, `text-xs text-zinc-400`):**
   - Left: Connection engine & source info (e.g., `MySQL 8.0 • Docker: laragon-mysql • :3306`).
   - Right: Last snapshot time & total storage used.

## 5. Beginner-Friendly UX & Safety Guardrails
- **Empty State / First Launch:** Immediately run `DetectLocalDatabases()`. Show a clean, welcoming card listing discovered local/Docker databases with a 1-click **"Track This Database"** button, plus a dropzone for SQLite files.
- **Clear Microcopy:** Pair Git terms with plain-language tooltips or subtitles (e.g., *Save Snapshot* = "Simpan titik aman database saat ini"; *Restore* = "Kembalikan database ke kondisi ini").
- **Remote Safety Modal:** Whenever `source_type === 'remote'` and the user clicks **Restore**, display a high-contrast warning modal requiring the user to type the exact database name before enabling the destructive button.
- **Instant Feedback:** Use non-intrusive bottom-right Toast notifications (via `sonner`) for snapshot completion, restore success, and errors.