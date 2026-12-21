# Design Tokens — `src/styles.css`

`apps/web/src/styles.css` is the only source of screen color values. `docs/DESIGN.md` front
matter documents the same values. A change to a token value changes both files in one commit,
and updates `src/test/arch/palette.arch.test.ts` when a locked value changes (DESIGN.md →
Change Process).

## Structure

- `@theme inline` maps each CSS variable to a Tailwind color (`--color-primary: var(--primary)`),
  the radius scale, the fonts, and the two shadows.
- `:root` holds the light values. There is no `.dark` block; dark mode is a target only.
- `@layer base` sets the border and outline color, the body canvas (`--canvas-glow`), Poppins,
  tabular figures for `.font-mono`, scrollbars, and selection.

## Approved palette

Never hardcode these values in components. They exist only in `styles.css`.

| Source color | Semantic role |
|---|---|
| `#19293B` | Foreground and sidebar |
| `#253E51` | Strong emphasis (`accent-foreground`) |
| `#416E8B` | Primary action and information |
| `#6F9FBC` | Focus ring and active sidebar accent |
| `#CBDAE6` | Border, secondary, and subtle surface |

Status colors: success `#167249`, warning `#8A5900`, destructive `#C0392B`, info = primary.

## Utility map

| Purpose | Utilities |
|---|---|
| Canvas / card | `bg-background`, `bg-card`, `text-card-foreground` |
| Text hierarchy | `text-foreground`, `text-muted-foreground` |
| Borders / inputs | `border-border`, `border-input`, `ring-ring` |
| Primary action | `bg-primary`, `text-primary`, `text-primary-foreground` |
| Subtle surface | `bg-muted`, `bg-secondary`, `bg-accent` |
| Success | `bg-success`, `text-success`, `border-success/25`, `text-success-foreground` |
| Warning | `bg-warning`, `text-warning`, `border-warning/25`, `text-warning-foreground` |
| Information | `bg-info`, `text-info`, `border-info/25`, `text-info-foreground` |
| Danger | `bg-destructive`, `text-destructive`, `border-destructive/25`, `text-destructive-foreground` |
| Sidebar | `bg-sidebar`, `text-sidebar-foreground`, `text-sidebar-accent` |
| Shadow | `shadow-card`, `shadow-elevated` only (DS-E02) |

Color rules (DS-C01–C07):
1. No named Tailwind palettes (`slate-*`, `zinc-*`, `gray-*`, `blue-*`, `emerald-*`, `amber-*`,
   `red-*`, ...) in screen UI. Gated by `palette.arch.test.ts`.
2. No hex, `rgb()`, `rgba()`, `hsl()`, `oklch()`, `style={{ color }}`, or `bg-[#…]`. Add a token to
   `styles.css` first. `frontend-verify` 6b flags new literals.
3. Solid semantic surfaces take their own foreground (`bg-success` ↔ `text-success-foreground`).
4. Status meaning beats brand color: success green, warning amber, danger red.
5. Avoid `bg-white`, `text-white`, `bg-black`; use `bg-card`, `text-primary-foreground`.
6. Transparency comes from token opacity (`bg-primary/10`, `border-info/25`), never a new color. If a tint gives text below 4.5:1, change the tint value before the plan; a doc note guards nothing (L442).
7. Never reintroduce `gold`, `gold-soft`, or the Gold/Zinc identity (DS-C03, gated).

## Fonts — Poppins via `@fontsource/poppins`

`src/app/__root.tsx` imports weights 400, 500, 600, and 700. `--font-sans` and `--font-mono`
both resolve to Poppins (DS-T01, gated). `font-mono` means tabular Poppins, not a monospace face.

## Typography and density

| Use | Classes |
|---|---|
| Page heading | `text-2xl font-bold tracking-tight` |
| Dialog heading | `text-base font-bold text-foreground` |
| Main table cell | `text-sm font-bold text-foreground` |
| Secondary text | `text-sm text-muted-foreground` |
| Form label | `text-[10px] font-extrabold uppercase text-muted-foreground` |
| KPI label | `text-[10px] font-black uppercase tracking-widest` |
| Status pill | `text-[9px] font-black uppercase tracking-widest` |
| Table header | `text-[9px] uppercase` |
| Code / number | `font-mono tabular-nums` |

Shape and density (DS-S01, DS-E01):
- Radius from `--radius` (0.375rem): `rounded-sm`, `rounded-md`, `rounded-lg`. Status pills
  `rounded-full`. No `rounded-[…]`, no `rounded-xl` and larger.
- Cards and panels: `rounded-md border border-border`, `p-4` to `p-6`.
- Inputs and buttons: shadcn default `rounded-md`; filters use `h-9 text-xs`.
- Icon buttons: `size-8 rounded-md`. Pills: `rounded-full px-2 py-0.5`.
- Main content: `flex w-full flex-col gap-5` (or `gap-6`).
- Flat by default: hierarchy comes from borders and surface steps (`bg-background` → `bg-card`
  → `bg-muted`). The only arbitrary shadow is the sidebar active item
  `shadow-[inset_2px_0_0_var(--sidebar-accent)]`.
- No manual z-index escalation over Radix overlays (DS-E03).

## Print exception

DS-P01: print output stays neutral grayscale and may use literal black, white, and gray. The
exception covers only:
- `src/components/ui/print-report.tsx`
- `src/lib/utils/print-report.ts` (`renderCanonicalPrintHtml`, `renderDocumentPrintHtml`)
- `@media print` rules

Print tables need strong borders, repeating headers, A4 landscape, zebra rows, and a
three-column signature block. Never apply the screen palette to print output. Feature print
builders (`features/**/<x>-print.ts`) build HTML strings: pass every interpolated value through
the file's `escapeHtml` (FS03).
