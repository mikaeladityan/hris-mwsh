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

## Web Push device control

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
error "Notifikasi perangkat gagal diaktifkan. Coba lagi."; device limit "Batas 3 perangkat tercapai. Matikan notifikasi di perangkat lain."; key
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

## Quiet hours page (implemented, plan `docs/plans/2026-12-24-notification-quiet-hours.md`)

Rules: [`quiet-hours.md`](quiet-hours.md) BR49 to BR58. Feature code: `apps/web/src/features/settings/quiet-hours/`
(the page saves a Settings parameter version, so it lives beside the parameter feature). Route:
`apps/web/src/app/(application)/system-settings/quiet-hours/`. The tab belongs to the Settings shell
(`docs/modules/settings/ui.md` → delta "Tab Jam Tenang").

### Screen flow (quiet hours)

Entry point: the tab "Jam Tenang" of the shell "Pengaturan", for every account with `settings:read`.

```mermaid
flowchart LR
  shell["/system-settings (tabs)"] -->|"tab Jam Tenang"| page["/system-settings/quiet-hours"]
  page -->|"Simpan"| page
  page -->|"link Lihat Riwayat Versi"| detail["/system-settings/parameters/notification.quiet_hours"]
```

### Screen design decisions (quiet hours)

| Decision | Choice | Source |
|---|---|---|
| Task | A maker sets the daily window in which a device push waits; rarely (a few times a year) | BR49, BR57 |
| Placement | A tab "Jam Tenang" in the Settings shell, route `/system-settings/quiet-hours`, guard `settings:read` (user, 2026-12-24, option 1) | BR57; DS-F01 |
| Floorplan | One page of the Settings shell. It has a summary region for the current value and one form region. The page is not a list, so no list mode applies | DS-F01, DS-F03 |
| Create or edit | A page form with one field group (four fields) and a period group (two fields). It is a page, not a side panel, because the page is the only content of the tab | DS-F04 |
| Primary action | "Simpan" in the form footer, one only. "Setel Ulang" is a ghost button that returns the form to the current value | DS-B01, DS-B02 |
| Save path | The existing version route of Settings (`POST /api/app/settings/parameters/notification.quiet_hours/versions`, scope `global`). No new endpoint. The value is not sensitive, so the answer is 201 and no approval exists | BR13, BR49 |
| Messages | Success toast "Versi dijadwalkan"; field errors under the field; a lost answer follows DS-M07 with "Kirim Ulang" and the same `idempotency_key` | DS-M01, DS-M07; Settings AB7 |
| Time zone control | The IANA combobox of the location form (`apps/web/src/features/settings/master-data/time-zones.ts`, Indonesian zones first) | DRY (guideline 3) |
| Time control | The shadcn `Input` with `type="time"` and `step` of 60 seconds; the value is `HH:MM` in 24 hours | DS-N01 |

### Page `/system-settings/quiet-hours`

```wireframe
Pengaturan @sidebar | Parameter | Persetujuan | Workflow | Template | Jam Tenang @primary
Jam Tenang Notifikasi @primary | Lihat Riwayat Versi @muted
Nilai Saat Ini: Aktif, 22.00 sampai 06.00 (Asia/Jakarta) | Versi berikutnya mulai 2026-12-30 @muted
Aktif @switch | Mulai @input | Selesai @input | Zona Waktu @select
Berlaku Mulai @input | Alasan @input
Dampak: versi yang diakhiri atau diganti @table
Setel Ulang @muted | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Summary "Nilai Saat Ini" | `value` of the version with status Berlaku at the global scope (`enabled`, `start`, `end`, `time_zone`), formatted as "Aktif, 22.00 sampai 06.00 (<zona>)" or "Tidak aktif"; "Belum diatur" when no version exists | `GET /api/app/settings/parameters/notification.quiet_hours/versions?scope_level=global&status=effective&take=1` | `settings:read` | AC84, AC93 |
| Summary "Versi berikutnya" | `effective_from` and `value` of the earliest version with status Terjadwal, when one exists. The list is ordered by `effective_from` descending, so the page reads every page of `status=scheduled` (`take=100`, `nextListPage`) and keeps the smallest `effective_from` | `GET /api/app/settings/parameters/notification.quiet_hours/versions?scope_level=global&status=scheduled&take=100&page=n` | `settings:read` | AC94 |
| Info `Alert` | Fixed text: "Push yang jatuh pada jam tenang ditunda sampai jam tenang selesai. Jika jam tenang berakhir tepat pada atau setelah batas waktu pengiriman, push tidak dikirim. Notifikasi di lonceng tetap masuk." | – | `settings:read` | AC78, AC79, AC91 |
| Aktif (switch) | `enabled` | form field | `settings:manage` + `company:access:all` | AC86 |
| Mulai, Selesai (time inputs) | `start`, `end` | form fields; the helper text under Selesai says "Boleh lewat tengah malam." | same | AC81, AC88 |
| Zona Waktu (combobox) | `time_zone`; options: `timeZoneOptions()` of `time-zones.ts` (Indonesian zones first, then the zones of `Intl.supportedValuesOf("timeZone")` that have an area) plus the area-less names `UTC`, `EST5EDT`, `CST6CDT`, `MST7MDT`, and `PST8PDT` at the end as suggestions. The field also takes free entry: a typed name that is not in the list is accepted when it matches the schema pattern and is not `Local` (for example `GMT`); the server `Check` then loads the name and decides (BR50, AC95). A name that the server cannot load gives the form-level 422 of BR60. The quiet-hours form builds its own list; the location form keeps its list, because a location zone must have an area (data.md of Settings, CHECK) | form field | same | AC82, AC88, AC95 |
| Berlaku Mulai (date picker) | `earliest_effective_from` is the lower bound and the default (`GET /api/app/settings/parameters/notification.quiet_hours`) | form field | same | AC86, AC94 |
| Alasan (textarea, required) | – | form field | same | AC86 |
| Dampak (read-only section) | `affected_versions[]` (`effective_from`, `effective_to`, `value`, `change`: Diakhiri or Diganti); no account count (global scope has none) | `GET /api/app/settings/parameters/notification.quiet_hours/impact?scope_level=global&effective_from` after each change of Berlaku Mulai; not a gate, "Simpan" stays enabled (DS-O04) | `settings:manage` | AC96 |
| Simpan | `scope_level` `global`, `value`, `effective_from`, `reason`, `idempotency_key` | `POST /api/app/settings/parameters/notification.quiet_hours/versions` | `settings:manage` + `company:access:all` (service check, Settings BR27) | AC86, AC87, AC88 |
| Setel Ulang | – | resets the form to the current value; asks "Buang perubahan?" when the form changed (DS-O05) | – | – |
| Link "Lihat Riwayat Versi" | – | → `/system-settings/parameters/notification.quiet_hours`, where a maker corrects or cancels a scheduled version | `settings:read` | – |

A viewer without the change permission sees the summary and the `Alert`. The fields show the current
value as read-only text, and the footer has no "Simpan" (AC93). The form fields start with the
current value; when `enabled` is false, the time and zone fields stay editable so a maker can prepare a window.
Errors (BR60, decision 2026-12-24: form level, the smaller change): the form schema of `packages/shared`
checks the time format of `start` and `end`, that they differ, and the form of `time_zone` (the schema pattern, and
not `Local`) in the browser, and shows each error under its field. It cannot load a zone, so a pattern-valid name that
the server refuses, such as `Mars/Base`, is sent. The API 422 for a bad value carries the location `value` and a generic message (`service_version.go:205`); it names no inner field,
so the page shows that message in an `Alert` at the top of the form and maps it to no field. The `Check` hook
of Settings gets no field location. `422` on `effective_from` and `reason` maps to those fields, as in the Settings
version form. `403` shows the toast "Anda tidak punya akses untuk mengubah jam tenang."; `409` shows a toast and reloads.

### States (quiet hours)

| Region | Loading | Empty | Error | No permission |
|---|---|---|---|---|
| Summary | line skeleton | "Belum diatur. Push dikirim tanpa jam tenang." | `Alert` "Nilai jam tenang gagal dimuat." + "Coba Lagi" | route guard (`settings:read`) |
| Form | field skeleton | – (the form always shows) | `Alert` "Form gagal dimuat." + "Coba Lagi"; a server 422 on `value`: `Alert` at the top of the form with the server message | read-only text, no "Simpan" |
| Dampak | section skeleton | "Isi Berlaku Mulai untuk melihat dampak." | "Dampak gagal dimuat. Perubahan tetap bisa disimpan." | section hidden |

## Permission matrix (quiet hours)

| Action | Viewer (`settings:read`) | Maker (+ `settings:manage`) | Group maker (+ `company:access:all`) | Other account |
|---|---|---|---|---|
| Open the tab and read the value | allow | allow | allow | deny (route guard) |
| Save a new version | deny | deny | allow | deny |

The parameter is global, so a save needs both keys (Settings BR27, AC33). The page shows the form and "Simpan"
only when the account holds both keys (`settings-access.ts`). Any other account with `settings:read` sees the
read-only view. The API stays the authority and answers 403 (AC87 pattern).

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
