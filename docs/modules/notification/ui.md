# Notification (bell) — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/me/notification/`. Placement:
`apps/web/src/components/layout/topbar.tsx` (no route). QA report: the termin-tracking S4 report in `docs/qa/`.

## Screen flow

```mermaid
flowchart LR
  shell["Any page: topbar"] -->|"Bell (Notifikasi)"| pop{{"Notification popover"}}
  pop -->|"Click a notification"| detail["/purchase/tracking/$poSlug"]
  pop -->|"Esc or click outside"| shell
```

Entry point: a holder of `purchase:tracking:write` sees the bell on every page of the application shell.

## Screens

| Place | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| Topbar bell + popover | Unread count and the latest notifications | none (self-service); shown to `purchase:tracking:write` holders (UX only) | mark read on click (own rows) | implemented |

## Elements

### Topbar → bell

Floorplan: app shell control (no floorplan of its own; DS-F01 does not apply to a shell control). The bell sits on
the right side of the topbar, before the avatar menu (`topbar.tsx:68-69`). It is an icon-only `Button` (`ghost`, `icon`)
with `aria-label="Notifikasi"` and a `Tooltip` "Notifikasi" (DS-B05).

```wireframe
Breadcrumb @muted                                   [Bell (3)] @ghost [Avatar]
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Bell button | - | opens the popover | shown only with `purchase:tracking:write` (`usePermissions().has`) | AC38 |
| Unread badge | `unread_count`; hidden at 0; "99+" above 99 | refresh → `GET /api/app/me/notifications/unread-count` every 60 s and on window focus | own rows (BR32) | AC37, AC38 |

### Popover `Notifikasi`

Floorplan: popover list (shadcn `Popover`, width about 360 px, height capped with scroll). Newest first. Unread rows
show a dot and a medium font weight; read rows use the muted text color. No action in the header ("mark all read" is
out of scope).

```wireframe
Notifikasi @title
• Pembayaran tercatat, cek PO Tracking produksi @row
  PO-IMP-202703-000123 · USD 2.000,00 · 5 Mar 2027 10.12 @muted
  Pembayaran tercatat, cek PO Tracking produksi @row
  PO-LOC-202703-000045 · Rp 600.000,00 · 4 Mar 2027 15.40 @muted
(loading more...) @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| List | per row: `message`, `po.po_number`, `payment.amount`, `payment.currency`, `created_at`, `read_at` (unread when null) | load → `GET /api/app/me/notifications?page&take=50`; next page on scroll (`use-load-more-sentinel`) | own rows, readable categories (BR32) | AC37, AC39 |
| Row click | - | `POST /api/app/me/notifications/:slug/read` (skipped when `read_at` is set or in act-as, AC45), then navigate to `/purchase/tracking/$poSlug` with `po.slug`; the popover closes | own row | AC38 |
| Empty | "Belum ada notifikasi." | - | - | - |
| Load error | "Notifikasi gagal dimuat." with `Coba lagi` | refetch the list | - | - |

The navigation does not wait for the mark read. A failed mark read shows no toast; the row stays unread and the next
refresh shows the server state. The list and the count refetch after a successful mark read.

## Permission matrix

| Action (permission) | Purchasing with tracking write | Account without tracking write |
|---|---|---|
| See the bell (UX only; `purchase:tracking:write`) | allow | deny |
| List, count, and mark read own notifications (self-service, own rows, readable categories) | allow | allow (the API answers; it receives no notification) |
| Mark read another account's notification | deny (404) | deny (404) |
| Mark read in an act-as session (`forbidActAs`) | deny (403) | deny (403) |

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Notification popover | infinite with auto-load on scroll | 50 | default of `nextListPage` (`MAX_LIST_WINDOW`) | 30 s; count polls every 60 s | 2026-12-11, user (A6: latest 50, older on scroll) |

No URL state: the popover is not a page.

## Forms

None. Mark read sends no body.

## States

- Loading: a skeleton of 3 rows in the popover. The badge shows nothing until the count loads.
- Count error: the badge stays hidden; the next poll tries again. No toast.
- Lost category read (AC39): the row is not in the list and not in the count.
- The query for the count overrides the global `refetchOnWindowFocus: false` (`apps/web/src/lib/query.ts:7`) with `true`.
