---
name: frontend-ui
description: 'Visual UI in apps/web — React 19 components, shadcn/ui on Radix (per-primitive @radix-ui packages), Tailwind 4 semantic tokens from src/styles.css, Poppins, the app shell (sidebar, topbar, mobile Sheet), the DataTable on TanStack Table v8 with pagination, column settings, pinning, row selection, virtualization, and table reports (CSV / print), status pills, dialogs, ConfirmDialog, sonner toasts through jotai atoms, empty/loading/error states, responsive layout, a11y, print, and splitting large components. Use when building or restyling a page, table, form layout, dialog, card, KPI, or badge; when a native control (select, date input, confirm(), title tooltip) or a missing component comes up; when a component grows past 400 lines; or when the user says "rapikan tampilan", "bikin tabel", "tambah kolom", "infinite scroll", "dialog", "responsive", "warna", "komponen terlalu besar", "pecah komponen".'
---

# Frontend — UI, Components, and Design System

**Design source of truth:** `docs/DESIGN.md` (rules `DS-xxx`, tokens in its front matter) and
`docs/design.rules.json` (the same rules, machine-readable, loaded by `.design-config.ts`). Read
`DESIGN.md` before UI work and cite `DS-xxx` IDs in reviews. FU01 maps to DS-N01–N05; FU02 maps
to DS-C01–C07.

Only rules with `"enforcement": "gated"` are machine-checked: `src/test/arch/palette.arch.test.ts`
(DS-C01, DS-C03, DS-C04, DS-T01) and the `frontend-verify` step 6 greps on added lines. Every
other rule is a review rule. Do not claim more automation than that.

`frontend-design` decides the pattern of a screen before this skill builds it: the floorplan,
dialog or page, action placement, the message channel, and the wording (FU10; DS-F, DS-G, DS-O,
DS-B, DS-M, DS-W). Load it first for a new screen or a change to its layout, filters, table
toolbar, or row actions.

shadcn primitives in `src/components/ui/` are the only primitive layer (FU01). Their source
lives in the repo, tuned to the tokens in `src/styles.css` (FU02). Feature components in
`src/features/<module>/components/` compose them. Shared composites live in `src/components/`
(`layout/`, `providers/`, `auth/can.tsx`, `route-error.tsx`).

React patterns (component skeleton, effects, keys, context, hydration):
`frontend-dev-flow/references/react.md`. Read it before you write a component.

## Principles

- Operational blue identity, information-dense screens: compact tables, clear borders, flat
  surfaces (DS-E01).
- Mobile-first, full width. Page root: `flex w-full flex-col gap-5`. Never `max-w-* mx-auto` on
  pages; dialogs, sheets, and popovers may limit width (FU03, DS-L01).
- Light theme only. No `.dark` class, no theme toggle, no `next-themes` until the dark-mode task
  in `docs/DESIGN.md` → Theming is approved.
- Keep the `dark` custom variant on the `.dark` class in `styles.css`, so OS dark mode never styles a light UI (L253).
- Display only. Business rules stay in the backend. Data shaping stays in services, query
  factories, feature hooks, or pure helpers (FA01, FA04).
- Components take typed props and render. They call feature hooks, never a service (FA02).
- Format money with `formatCurrencyAmount`; Intl currency style adds `,00` to IDR (L136).

## Native control ban (FU01)

No native browser controls in `src/features/**` or `src/app/**` (DS-N01). Use the shadcn
replacement from the DS-N02 map (`references/components.md` → "Native control map"). A raw
`<table>` is banned too: use `DataTable` or the `Table*` parts. The file-input exception
(DS-N03): `<input type="file">` only when hidden and triggered by a `Button` or `Label`.
Never use a `title` attribute as a tooltip; use CSS truncation or the shadcn `Tooltip` (L010).

`docs/DESIGN.md` → Known Deviations lists old violations. Do not copy them; fix one when you
touch its file. `frontend-verify` step 6c flags new ones on added lines.

**Missing component** (DS-N04): check `src/components/ui/` and the DESIGN.md inventory → copy it
from the shadcn registry into `src/components/ui/<name>.tsx` with its `@radix-ui/react-*`
dependency and retune it to the tokens (the repo has no `components.json`, so copy the source by
hand) → else compose a new primitive from existing ones in `src/components/ui/`, never inside a
feature. Never add another UI kit (MUI, Ant Design, Chakra, Mantine, `react-select`,
`react-datepicker`). A new primitive follows DS-N05: tokens only, keyboard and
`focus-visible` ring, `className` through `cn()`, no business logic.

## Tokens and type

Token values and the utility map: `references/design-tokens.md`. Short form:
- Semantic utilities only: `bg-primary`, `text-muted-foreground`, `border-border`,
  `border-success/25 bg-success/10 text-success`. No `blue-500`, `slate-*`, hex, `rgb()`, or
  `style={{ color }}` (DS-C01, DS-C02). Avoid `bg-white` / `text-white` / `bg-black` (DS-C06).
- Solid status surfaces take their own foreground: `bg-success text-success-foreground` (DS-C04).
- Poppins everywhere (`@fontsource/poppins` in `__root.tsx`). `font-mono` is tabular Poppins.
  Comparable numbers use `tabular-nums` (DS-T02).
- Never call `toLocaleString()` or `Intl.NumberFormat()` without a locale (L017, verify-greps 6h).
- For a Radix size variable, use `style={{ width: "var(--radix-...)" }}`, not `w-[--x]` (Tailwind 4, L047, verify-greps 6i).
- Format values with `@/lib/utils` (`formatWib`, `formatNumber`, `formatQuantity`,
  `formatCurrency`) and `@/lib/utils/currency` (`formatCurrencyAmount`, `formatIdr`,
  `formatUnitPrice`) (FD08).
- Format a decimal quantity with `formatQuantity`; `formatNumber` drops every fraction digit (L340).
- Never use a domain code as a select sentinel; prefix real option values so no code equals it (L335).

## App shell

`src/app/(application)/route.tsx` renders the shell around the `Outlet`. Its `beforeLoad` guard
belongs to `frontend-route` and `frontend-auth`.

- Desktop: `Sidebar` in an `aside` from `lg`, `w-64`, collapsible to a `w-16` icon rail with
  ⌘B / Ctrl+B (state in `localStorage` key `flamboyan.sidebar.collapsed`).
- Mobile: the same `Sidebar` inside a `Sheet` with an `sr-only` `SheetTitle` (DS-L03).
- `Topbar` shows the menu trigger and the page title from `usePageTitle("...")`
  (`@/components/providers/page-title`). Call it once in each page component.
- `main`: `flex-1 overflow-auto p-4 md:p-6`, no max width.
- Navigation items live in `src/components/layout/sidebar.config.ts` with a `perm:` gate
  (`frontend-auth`). Hiding is UX only (FS01). Place a new menu in the group of its workflow
  step (DS-L06).
- Give every sidebar item whose url redirects to another path an `activeOn` rule for the target path (L060).
  `src/test/layout/sidebar.redirect-active.test.ts` checks every link.
- `RootProvider` (`@/components/providers`) mounts the jotai provider, `ErrorToastProvider`,
  `NotificationToastProvider`, and `<Toaster />` once. Features set `notificationAtom` /
  `errorAtom` (`@/shared/store`); they do not call `toast` inside feature hooks.

## Tables

`DataTable` (`@/components/ui/table/data`) on TanStack Table v8: `references/data-table.md`.
- Build a screen from its `wireframe` block in `docs/modules/<module>/ui.md` when one exists. To
  compare layouts first, render cards with `design-board`.
- One core, three loading modes: `references/data-table.md` → One core, three modes. The user
  picks the mode per screen; `ui.md` records it. Never pick one silently (`frontend-dev-flow` preflight).
  - Latch a fetch started from a browser observer in a ref; `isFetching` state arrives one render late (L255).
- Sorting, filtering, and paging go through the URL to the API (FU06). Sortable headers use
  `SortableHeader` with the `sortBy` / `sortOrder` from the TableState hook.
- Every header and body cell has row and column borders. Header sticky `bg-muted`,
  `text-[9px] uppercase`. The table scrolls inside its container (FU03, DS-L05).
- Status cells use a pill with labels from `<feature>.labels.ts` (FU07).
- Columns live in `features/<module>/components/table/columns.tsx`.
- In a flex filter row, give `MonthPicker` and `MonthRangePicker` a fixed width; the trigger defaults to `w-full` (L388).

## Shared composites

`references/components.md` lists the inventory with paths: `Can`, `ConfirmDialog`,
`DialogAlert`, `StatusPill`, `InfoCard` / `InfoTile` / `InfoField`, `TableSkeleton`,
`RouteError`, `GenericReportActions`, form wrappers. Reuse them. A pattern used twice becomes a
shared component (`src/components/ui/` for primitives, `src/components/` for composites).

- When a `CardHeader` uses `flex flex-col`, add `items-stretch`; its base `items-start` keeps children content-wide (L332).
- When `Card` header and content set their own vertical padding, add `gap-0 py-0`; the base `Card` has `py-5 gap-4` (L332).

## States (FU04)

Every data view shows loading, empty, and error states.
Errors: `frontend-api-client` SKILL §6 Error mapping owns which API result shows where. This table owns the loading, empty, and success states.

| State | Where | Component |
|---|---|---|
| Route loading | Route `pendingComponent` (`frontend-route`) | `TableSkeleton` or `Skeleton` blocks |
| Query loading in a list | `isLoading` from the `use<X>Query` hook (no cached result); a refetch keeps the table (DS-M04) | `TableSkeleton` (`@/components/ui/usage/table.skeleton`) |
| Empty | Inside the table body or the page | Indonesian message, with a create action when the user may create |
| Mutation success | `onSuccess` of the feature hook | `notificationAtom` toast |
| Pending submit | Submit or confirm button | `disabled` while pending, label "Menyimpan..." |
| Infinite list | Last row of the table (`DataTable` `loadMore`) | `aria-live="polite"` count, sentinel, "Muat lagi" fallback |

## Accessibility (FU05)

- Every input has a label. The `*Form` wrappers render it; raw `Input` needs a `Label` or
  `aria-label`. Icon-only buttons have `aria-label` (DS-A03). Decorative icons get
  `aria-hidden`.
- Keyboard: every action is reachable with Tab. Radix traps focus in dialogs and sheets, and
  Escape closes them. Keep the `focus-visible:ring-*` styles (DS-A02). Make a read-only tooltip cell focusable (`tabIndex={0}`, `role="group"`); never use a disabled button as the trigger (L450).
- Dialogs and sheets have a `DialogTitle` / `SheetTitle`; `sr-only` is allowed (DS-A04).
- Reject a selection callback once its dialog starts closing. Radix keeps the content until the
  exit animation ends, so a second click or Enter still fires (L076).
- Set the cmdk `Command` and `CommandList` names through their `label` props. The empty root
  label overrides an input `aria-label`. Test the names with real primitives (L080).
- Color is never the only signal: add text or an icon (DS-A05).
- No a11y lint runs in `apps/web`. Review and the browser check enforce these rules.

## Print (DS-P01)

Print output stays neutral grayscale and may use literal black, white, and gray. The exception
covers only `src/components/ui/print-report.tsx`, `src/lib/utils/print-report.ts`, and
`@media print` rules. Print tables: strong borders, repeating headers, A4 landscape, zebra
rows, a three-column signature block. Feature print builders (`*-print.ts`) escape every
interpolated value (FS03). Details: `references/design-tokens.md` → "Print exception".

## Splitting a large component (FA08)

The limit is 400 lines per component file (F003, advisory warn). Split earlier when a component
mixes several sections, nests JSX deeper than four levels, or holds more than three `useState`
or two `useEffect`.
1. Logic first. Move state and data orchestration (search, filters, pagination, mutations)
   into the feature hooks in `use.<module>.ts` (`use<X>TableState`, `useForm<X>`,
   `useAction<X>`). URL state stays in the URL (FD04).
2. UI second. Move each visual section (header, filter row, table, summary, dialogs) into its
   own file in `features/<module>/components/`. `index.tsx` only orchestrates.
3. Replace long `if` / ternary chains with lookup tables (`Record<StatusDTO, ...>` in
   `<feature>.labels.ts`) and early returns.
4. Move column definitions into `components/table/columns.tsx` as a function that takes
   callbacks (`ChargeCategoryColumns({ sortBy, sortOrder, onSort, onEdit, onDelete })`).
5. Move non-trivial derived values into pure functions in the feature folder, so they get a
   logic test (FQ01). No `useEffect` to derive state (FT05).
6. Extract one piece at a time. Run `bun run --cwd apps/web typecheck` and the affected tests
   after each extraction.

Do not over-engineer: a readable 80-line component needs no split. Do not create a component
only to make a test possible. A reusable element moves to `src/components/`, not to another
feature.

## Verification

Presentation-only changes need no new component test. Record visual evidence with the matrix
and evidence format in `docs/testing/browser-ui.md`. Add a component test only for a behavior
risk such as permission gating or a keyboard flow (FQ02). Ask before running a browser (FQ06,
`frontend-testing`). Run the palette gate with
`bun run --cwd apps/web check:arch` (part of `bun run --cwd apps/web check`).

## Checklist

- [ ] Only `@/components/ui` primitives; no native controls or raw `<table>` (FU01, DS-N01–N04).
- [ ] Only semantic tokens; no palette classes, hex, or inline colors; no Gold/Zinc names (FU02).
- [ ] Mobile-first, full-width page root; table scrolls in its container (FU03).
- [ ] Loading, empty, and error states; "Muat lagi" and live count on infinite lists (FU04).
- [ ] Labels, accessible names, keyboard path, dialog titles (FU05).
- [ ] No client sort, filter, or pagination of API data (FU06).
- [ ] Enum labels from `labels.ts` typed with the shared enum (FU07).
- [ ] Every column with a renderer `header` has `meta.label` with the header text (FU09, F008).
- [ ] Indonesian UI text (FU08). Stable keys from ids (FT08). Component ≤ 400 lines (FA08).
- [ ] Screen patterns followed: floorplan, at most one primary action, message channel, wording (FU10,
      `frontend-design`).
- [ ] Print output stays grayscale (DS-P01).
- [ ] Visual evidence recorded, or "Browser verification: skipped — not requested".

## References

| File | Read when |
|---|---|
| `references/design-tokens.md` | Editing `src/styles.css`, choosing colors, type, radius, shadows; print |
| `references/data-table.md` | Building or changing a table, columns, sortable header, row selection, column settings, pinning, a loading mode, table reports, Trash views |
| `references/components.md` | Native control map; adding a shadcn component; using the shell, dialogs, pills, KPI cards, filter row, toasts |
