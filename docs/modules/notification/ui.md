# Notification (bell) — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/me/notification/`. Placement:
`apps/web/src/components/layout/topbar.tsx` (no route).

## Screen flow

```mermaid
flowchart LR
  shell["Any page: topbar"] -->|"Bell (Notifikasi)"| pop{{"Notification popover"}}
  pop -->|"Click a notification with an in-app link"| target["The linked page"]
  pop -->|"Esc or click outside"| shell
```

Entry point: every signed-in account sees the bell on every page of the application shell.

## Topbar bell

```wireframe
Breadcrumb @muted                                   [Bell (3)] @ghost [Avatar]
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Bell button | - | opens the popover | none (self-service) | AC38 |
| Unread badge | `unread_count`; hidden at 0; "99+" above 99 | refresh → `GET /api/app/me/notifications/unread-count` every 60 s and on window focus | own rows (BR32) | AC39 |

### Popover `Notifikasi`

Floorplan: popover list (shadcn `Popover`, height capped with scroll). Newest first. Unread rows show a dot and a
medium font weight; read rows use the muted text color. No action in the header.

```wireframe
Notifikasi @title
• Perubahan pengaturan menunggu persetujuan @row
  Cuti tahunan · Divisi Keuangan @muted
  5 Mar 2027 10.12 @muted
(loading more...) @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| List | per row: `title`, `message`, `created_at`, `read_at` (unread when null) | load → `GET /api/app/me/notifications?page&take=50`; next page on scroll | own rows (BR32) | AC39 |
| Row click | - | `POST /api/app/me/notifications/{slug}/read` (skipped when `read_at` is set or in act-as, AC45), then open `link` when it is an in-app path; the popover closes | own row | AC38, AC45 |
| Empty | "Belum ada notifikasi." | - | - | - |
| Load error | "Notifikasi gagal dimuat." with `Coba lagi` | refetch the list | - | - |

## Permission matrix

| Action | Signed-in account | Act-as session |
|---|---|---|
| See the bell, list, and count own notifications | allow | allow (the target's rows) |
| Mark read own notification | allow | deny: the UI sends no request; the API answers 403 `ACT_AS_BLOCKED` |
| Mark read another account's notification | deny (404) | deny |

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `staleTime` | Decided |
|---|---|---|---|---|
| Notification popover | infinite with auto-load on scroll | 50 | 30 s; count polls every 60 s | 2026-12-11, user |

No URL state: the popover is not a page.
