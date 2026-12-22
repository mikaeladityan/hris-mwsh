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

## Screen design decisions

| Decision | Choice | Source |
|---|---|---|
| Floorplan | The bell opens a popover list; no page. The popover keeps one region for the list and one footer region for the Web Push control | DS-F01; FD04 |
| Actions | A row click is the only list action. The footer has at most one outline button and never a primary one | DS-B01 |
| Messages | Toast for a result or an error; `Alert` for a region status | DS-M01 |
| Web Push control | Decided in full under "Screen design decisions (push control)" below | BR36, BR45, BR46 |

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

## Web Push device control (planned)

Added by the Web Push job (plan: [2026-12-22-web-push](../../plans/2026-12-22-web-push.md)). The control sits in the footer of the popover
`Notifikasi`. It is not a page and not a dialog. Requirements: BR36, BR45, BR46. Client code: `apps/web/src/features/me/notification/`
(the control, the browser Push helpers) and a plain service worker file `apps/web/public/sw.js`.

### Screen flow (push)

```mermaid
flowchart LR
  pop{{"Popover Notifikasi (footer)"}} -->|"Aktifkan Notifikasi Perangkat"| prompt["Browser permission prompt"]
  prompt -->|"allow"| on["Footer: aktif"]
  prompt -->|"block"| denied["Footer: diblokir"]
  on -->|"Matikan Notifikasi Perangkat"| off["Footer: mati"]
  off --> pop
  os["OS notification"] -->|"click"| target["Linked page (window focus or new window)"]
```

### Screen design decisions (push control)

| Decision | Choice | Source |
|---|---|---|
| Task | An account turns device notifications on or off for the browser it uses. Rare, once per device. | BR36, BR45 |
| Floorplan | A footer region of the existing popover list. No new screen, no new route (DS-F01 holds: the popover is a list) | `frontend-design` step 2; Q4 |
| Panel or page | Neither. One button and one status line need no form | `object-and-form.md` side-panel test |
| Actions | One action at a time: `Aktifkan Notifikasi Perangkat` or `Matikan Notifikasi Perangkat`. Variant `outline`, never primary (DS-B01) | DS-B01 |
| Confirm | None. Both actions are reversible (DS-M03) | DS-M03 |
| Messages | Result and error: toast. Status of the region (install guidance, blocked permission): an `Alert` in the footer (DS-M01) | DS-M01, DS-M02 |
| Busy | The button shows a loading state; the list above stays usable (DS-M04) | DS-M04 |
| Lost answer | No DS-M07 dialog. The register call is an upsert, so the user taps again | BR38 |
| Permission prompt | Only inside the click handler. Never on load | web.dev Permission UX; WebKit |
| Act-as | The control is hidden. The browser subscription of the actor stays untouched | BR36, AC54 |

### Region states

| State | When | Shows |
|---|---|---|
| hidden | Browser has no Push support; or `GET /me/push/config` says `enabled: false`; or act-as | nothing |
| checking | The browser subscription and the server row are being compared | one `Skeleton` line |
| ios-install | iOS or iPadOS, not opened from the Home Screen | `Alert`: "Untuk menerima notifikasi di iPhone atau iPad, tambahkan HRIS ke Layar Utama: ketuk Bagikan, lalu Tambah ke Layar Utama. Buka HRIS dari ikon itu." No button |
| denied | `Notification.permission` is `denied` | `Alert`: "Notifikasi diblokir di browser ini. Izinkan notifikasi untuk HRIS di pengaturan situs, lalu muat ulang halaman." No button |
| off | Permission `default` or `granted`, and this browser has no row | helper text "Terima notifikasi di perangkat ini saat HRIS tertutup." and the button `Aktifkan Notifikasi Perangkat` |
| on | This browser has a row of this account | text "Notifikasi perangkat aktif." and the button `Matikan Notifikasi Perangkat` |

Toasts: success on enable "Notifikasi perangkat diaktifkan."; success on disable "Notifikasi perangkat dimatikan.";
error "Notifikasi perangkat gagal diaktifkan. Coba lagi."; device limit "Batas 10 perangkat tercapai. Matikan notifikasi di perangkat lain."; key
mismatch "Pengaturan notifikasi berubah. Muat ulang halaman, lalu coba lagi."

```wireframe
Notifikasi @title
• Perubahan pengaturan menunggu persetujuan @row
  5 Mar 2027 10.12 @muted
-----
Terima notifikasi di perangkat ini saat HRIS tertutup. @muted
Aktifkan Notifikasi Perangkat @outline
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Region visibility | `enabled` from push config; browser support; act-as flag | load → `GET /api/app/me/push/config` | none (self-service) | AC47, AC69 |
| Status check | `endpoint_hash` of the browser subscription | load → `GET /api/app/me/push/subscriptions/{endpoint_hash}` (200 on, 404 off) | own rows (BR36) | AC53, AC68 |
| Aktifkan Notifikasi Perangkat | – | permission prompt, subscribe with `public_key`, then `PUT /api/app/me/push/subscriptions` | none (self-service); refused in act-as | AC53, AC54, AC59 |
| Matikan Notifikasi Perangkat | – | browser unsubscribe, then `DELETE /api/app/me/push/subscriptions/{endpoint_hash}` | own rows; refused in act-as | AC68 |
| Install guidance, blocked guidance | – | none | – | AC69 |
| OS notification | `title`, `body`, `link` of the payload | click → focus a window and open `link`, or open the home page | – | AC66, AC67 |

### Behavior at app start (shell load)

Runs once per page load when the browser supports Push, the permission is `granted`, and the session is not act-as.
The browser keeps a local marker `hris:push:account` with the account slug that turned push on in this browser.

1. The browser has no subscription: nothing happens.
2. The marker equals the signed-in account and the status check answers 200: nothing happens.
3. The marker equals the signed-in account and `subscription.options.applicationServerKey` differs from the `public_key` of the config (VAPID key rotation): the app unsubscribes, subscribes with the new key, and registers it, silently (AC75). When the browser refuses a subscribe without a tap, the marker is cleared and the control shows the state `off`.
3b. The marker equals the signed-in account, the key is the same, and the status check answers 404: the app registers the subscription again, silently (rotated endpoint, A10).
4. The marker is empty or names another account: the app unsubscribes the browser subscription and clears the marker. This ends the push of the previous account on a shared browser (BR40, AB9).

The service worker only posts a `resync` message to open windows on `pushsubscriptionchange`. The page then runs steps 1 to 4.

### Service worker (BR43, BR44, BR47)

| Event | Behavior |
|---|---|
| `push` | Always calls `showNotification` once. Reads `title`, `body`, `link` from the JSON payload. A missing or malformed payload shows the generic title "Ada notifikasi baru di HRIS". Icon `/logo192.png` |
| `notificationclick` | Closes the notification. Keeps `link` only when it starts with one `/` and the second character is not `/` or `\`; otherwise uses `/`. When a window of this origin exists, focuses it and posts `{type: "navigate", link}`; the page navigates with `isInternalNavigationUrl`. Otherwise opens a new window |
| `pushsubscriptionchange` | Posts `{type: "resync"}` to open windows. Calls no API |

The worker has no `fetch` handler, no `caches` call, and no import. Scope `/`.

## Permission matrix

| Action | Signed-in account | Act-as session |
|---|---|---|
| See the bell, list, and count own notifications | allow | allow (the target's rows) |
| Mark read own notification | allow | deny: the UI sends no request; the API answers 403 `ACT_AS_BLOCKED` |
| Mark read another account's notification | deny (404) | deny |
| See the push control and its status | allow | deny: the control is hidden |
| Turn push on for this browser | allow | deny: the API answers 403 `ACT_AS_BLOCKED` |
| Turn push off for this browser | allow (own row) | deny: the API answers 403 `ACT_AS_BLOCKED` |
| Turn off another account's subscription | deny (404) | deny |

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `staleTime` | Decided |
|---|---|---|---|---|
| Notification popover | infinite with auto-load on scroll | 50 | 30 s; count polls every 60 s | 2026-12-11, user |

No URL state: the popover is not a page. Web Push adds no list screen, so it asks no new list loading mode.
