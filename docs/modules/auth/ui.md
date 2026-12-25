# Auth — UI (change 2026-12-23: session persistence)

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/me/sessions/` (the card and its hooks),
`apps/web/src/features/auth/` (the login notices). Routes: `/account`
(`apps/web/src/app/(application)/account/index.tsx`) renders `MeProfilePage` with `SessionsCard`.
The employee app shows `SessionsCard` on its own page `/me/devices` (`apps/web/src/app/(employee)/me/devices.tsx`, `EmployeeDevicesPage`).
The menu Akun (`/me`) links to it [changed 2026-12-25, schedule BR65].
The login page is `/login`.
QA report: `docs/qa/2026-12-23-session-persistence.md` (not written yet: QA tasks T16–T19 are open).

Rows of the module README: `SP-BR1`–`SP-BR22`, `SP-AC1`–`SP-AC22`. API: [api.md](api.md). Flow: [flow.md](flow.md).

## Task and floorplan decisions (`frontend-design` steps 1–7)

1. **Task.** An account holder sees where their account is signed in and ends one session or all other sessions. It happens rarely: after a lost
   phone, a new phone, or a doubt. A second task: the person sees why the app signed them out.
2. **Floorplan.** The card "Perangkat Aktif" is a section of the existing page "Profil Saya" (`/account`, DS-F01), and a page of its own in the employee app (`/me/devices`). It is not a list report: it has a handful of rows,
   no filter, no sort, no paging. The login notice is an `Alert` on the existing sign-in page.
3. **Side panel or page?** None. Ending a session is a decision, so it uses a confirm dialog (DS-F04: a `Dialog` is for decisions). There is no create or edit form.
4. **Layout.** The card spans the full width under the two existing columns (`md:col-span-3`). Each row shows what the user needs to
   recognize a device: label, place, last use. One row is marked "Perangkat ini".
5. **Actions.** No primary action in this card (the page keeps its own). Row action: "Akhiri Sesi", `outline`. Card header action: "Akhiri Semua Sesi Lain", `outline`.
   The `destructive` variant is only the confirm button inside the dialog (DS-B01).
6. **States.** Loading, error, one-session, many-sessions, step-up needed, uncertain outcome. See `States`.
7. **Wording.** Indonesian, sentence case in messages, title case in labels (DS-W02). New glossary terms are in `Glossary additions`.

List loading mode (FD04): **no paging, no infinite scroll.** The API returns every live session of the account in one answer. Decided by the ARC
answer of 2026-12-23 ("list in Profil Saya"). If OI1 of `api.md` adds a cap, the cap stays below 21 rows. No URL state.

## Screen flow

```mermaid
flowchart LR
  menu["Account menu: Profil Saya"] --> me["/me Profil Saya"]
  me -->|"Akhiri Sesi (row)"| one{{"Confirm: Akhiri sesi ini?"}}
  me -->|"Akhiri Semua Sesi Lain"| all{{"Confirm: Akhiri semua sesi lain?"}}
  one -->|"password needed"| one
  one -->|"Akhiri Sesi"| me
  all -->|"Akhiri Semua Sesi Lain"| me
  any["Any page, session ended"] -->|"401 with a reason"| login["/login?notice=reason"]
  login -->|"Masuk"| dash["Dashboard"]
```

Entry point: every role. Under an act-as session the card is **hidden** (SP-BR22; the API answers 403 `ACT_AS_BLOCKED`).

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/account` (`features/me/components/index.tsx`) and `/me/devices` (employee app) | Adds the card "Perangkat Aktif" | none (own account, S05) | end one session, end all other sessions (none; step-up by password) | implemented |
| `/login` (existing, `app/(auth)/login.tsx`) | Adds five session-ended notices | public | – | implemented |

## Elements

### Card "Perangkat Aktif" on `/account` and `/me/devices`

Floorplan: object page section (card). Phone below 768 px: one column, each session is a stacked block. Desktop from `md`: one row per session, three columns.

```wireframe
Pengaturan Akun @primary
Profil | Kata Sandi | Tanda Tangan
Perangkat Aktif | Akhiri Semua Sesi Lain @muted
Chrome di Android  Perangkat ini @primary | 103.10.x.x | Terakhir dipakai 2 menit lalu | Berakhir 23 Mar 2027
Safari di iPhone | 182.2.x.x | Terakhir dipakai 3 hari lalu | Berakhir 20 Mar 2027 | Akhiri Sesi @muted
Chrome di Windows | 114.5.x.x | Terakhir dipakai 6 hari lalu | Berakhir 11 Feb 2027 | Akhiri Sesi @muted
```

Phone layout of one row (stacked, no table):

```wireframe
Safari di iPhone
182.2.x.x
Terakhir dipakai 3 hari lalu
Masuk 22 Des 2026, berakhir 20 Mar 2027
Akhiri Sesi @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Card header "Perangkat Aktif" | count in the helper text: "3 perangkat masuk" | read → `GET /api/app/me/sessions` | none | SP-AC13 |
| Row | `device_label`, `last_ip`, `last_seen_at` (relative, "2 menit lalu"), `started_at`, `expires_at` (absolute end, `d MMM yyyy`) | – | none | SP-AC13 |
| Badge "Perangkat ini" | `current` | – | none | SP-AC13 |
| "Akhiri Sesi" (row, not on the current row) | – | → confirm dialog → `DELETE /api/app/me/sessions/{id}` | none; step-up | SP-AC14, SP-AC15 |
| "Akhiri Semua Sesi Lain" (header; hidden when no other session) | – | → confirm dialog → `DELETE /api/app/me/sessions` | none; step-up | SP-AC15 |
| Current row | – | no action: the person leaves this device with the account menu "Keluar" | – | – |

Rules:
- The current row is first. Other rows sort by `last_seen_at`, newest first (API order).
- Show the IP as the API sends it (the API shortens the last block, see `api.md`). Do not show the user agent or any token.
- A row never truncates the device label. Secondary text (IP, dates) may wrap.
- When no other session exists, the card shows only the current row and the line "Tidak ada perangkat lain yang masuk." (DS-G06: a plain statement, no illustration).
- Relative time uses `date-fns` with the `id` locale. A value older than 7 days shows the absolute date (DS-T03).

### Dialog "Akhiri sesi ini?" (one session)

Floorplan: confirm dialog (`ConfirmDialog`). Destroys a live session; the other device must sign in again, so it is confirmed (DS-M03).

```wireframe
Akhiri sesi ini?
Perangkat "Safari di iPhone" akan keluar dan perlu masuk lagi. Tindakan ini tidak dapat dibatalkan.
Kata Sandi
Batal @muted | Akhiri Sesi @danger
```

| Element | Behavior | Endpoint | AC |
|---|---|---|---|
| Body text | names the device label from the row | – | – |
| Field "Kata Sandi" | shown **only** when `step_up_valid_until` of the list answer is empty or past. Hidden otherwise | `POST /api/app/me/reauth` first, then the delete | SP-AC15 |
| "Batal" | closes, changes nothing | – | – |
| "Akhiri Sesi" (`destructive`) | busy state on the footer button only (DS-M04). On success: close, toast "Sesi diakhiri", refresh the list | `DELETE /api/app/me/sessions/{id}` | SP-AC14 |

Error handling in the same dialog:

| Case | What the user sees |
|---|---|
| Wrong password (401 from reauth) | Error at the field: "Kata sandi salah." The dialog stays open. The session of this device stays (BFF `keepSessionOn401`) |
| 429 | `Alert` (error) in the dialog body: "Terlalu banyak percobaan. Coba lagi beberapa menit lagi." |
| 403 `REAUTH_REQUIRED` (the window ended between list and click) | The field "Kata Sandi" appears; the footer stays. No error text |
| 404 (the session ended already, or its ID is unknown) | Close the dialog, toast "Sesi sudah berakhir", refresh the list |
| Answer lost (timeout, no readable answer) | DS-M07: warning `Alert` "Status belum pasti", the footer primary becomes "Kirim Ulang". A repeat is safe: a second end answers 404, shown as "Sesi sudah berakhir" |
| 5xx | `errorAtom` toast, the dialog stays |

### Dialog "Akhiri semua sesi lain?"

```wireframe
Akhiri semua sesi lain?
2 perangkat lain akan keluar dan perlu masuk lagi. Perangkat ini tetap masuk.
Kata Sandi
Batal @muted | Akhiri Semua Sesi Lain @danger
```

Same rules and errors as the single dialog. The count comes from the list. Success toast: "2 sesi diakhiri". Under 1 count the button is not shown.

### Session-ended notice on `/login`

Floorplan: the existing sign-in page. The notice is an inline `Alert` above the form (DS-M01: page status). It closes when the user types or after a successful sign-in.
It has no close button: it is a lasting status of this page load (DS-M01). The `notice` search value is an enum, never free text (FS04).

| `notice` value | Severity | Title | Body |
|---|---|---|---|
| `idle` | information | Sesi berakhir | Sesi Anda berakhir karena lama tidak dipakai. Masuk lagi untuk melanjutkan. |
| `expired` | information | Sesi berakhir | Sesi Anda sudah mencapai batas waktu. Masuk lagi untuk melanjutkan. |
| `ended` | information | Sesi diakhiri | Sesi ini diakhiri dari perangkat lain. Masuk lagi untuk melanjutkan. |
| `password_changed` | information | Kata sandi diubah | Kata sandi Anda diubah. Masuk lagi dengan kata sandi baru. |
| `security` | warning | Sesi dihentikan demi keamanan | Sesi Anda dihentikan demi keamanan. Masuk lagi. Jika bukan Anda yang memakai perangkat ini, ganti kata sandi Anda. |
| `inactive` (exists) | as built | as built | as built |

Rules:
- No notice shows a number of days. The sign-in page is public, so it must not tell a visitor the idle limit.
- No notice shows the account email, IP, or the other device name.
- A redirect with a `notice` is a hard navigation. A form the user was filling is lost. A write that got the 401 was **not** applied (the API refused it), so no uncertain-outcome strip is needed.
- The `notice` list in `login.tsx` gets five new enum values; `rate_limited`, `account_changed`, and `inactive` stay.

### Notification of a reuse stop

The in-app notification and the web push of `SESSION_REUSE_DETECTED` use the existing notification list. Title "Sesi dihentikan demi keamanan", body "Sesi di <device label> dihentikan. Jika bukan Anda, ganti kata sandi." No IP. It links to `/me`.

## Permission matrix

All cells are `allow` for the signed-in account on its own sessions; `deny` under act-as. The routes use no permission key (S01, S05).

| Action | Account (own) | Account under act-as |
|---|---|---|
| read own sessions | allow | deny (card hidden) |
| end one other session (step-up) | allow | deny |
| end all other sessions (step-up) | allow | deny |
| see the login notice | allow | – |

## Forms

| Form | Fields (form schema in `packages/shared/src/me/`) | Server errors mapped | Status |
|---|---|---|---|
| step-up in both dialogs | `password` | 401 → field "Kata sandi salah."; 422 → field; 429 → dialog `Alert` | implemented |

The schema is `RequestMeReauthSchema` (`password`, required, max length as the sign-in schema). It follows `frontend-forms`: wrapper field, no `z.coerce`, the mutation hook named `useFormMeReauth`
and the end actions `useActionMeSessionEnd`, `useActionMeSessionEndOthers`, each `<ResponseDTO, ApiClientError, RequestDTO>`.

## States

| Region | State | Behavior |
|---|---|---|
| Card | Loading | `Skeleton` rows, 3 lines (DS-G06). Only the card waits, not the page (DS-M04) |
| Card | Error (the list fails) | `Alert` (error) in the card: "Daftar perangkat belum bisa dimuat." and the action "Coba Lagi". The rest of the page works |
| Card | One session | The current row and the line "Tidak ada perangkat lain yang masuk." |
| Card | Many sessions | All rows; the header action shows |
| Card | Act-as session | The card is not rendered |
| Row | Ending | The row button shows the busy state; the other rows stay usable |
| Dialog | Step-up needed / not needed | The field shows or hides by `step_up_valid_until` |
| Dialog | Uncertain outcome | DS-M07 |
| Login | Notice | One `Alert` per page load |

A list that the user keeps open after a remote end of the **current** session gets a 401 on the next call. The app then goes to `/login?notice=ended` (SP-BR17).

## Accessibility and device notes

- Rows are a list (`ul` with `li`), not a table; a screen reader reads the device label first. The badge "Perangkat ini" has text, not only color (DS-C08).
- Row and header buttons keep a 44 px touch height on a phone. Dialog footers stack on a phone with the forward path on top (DS footer rule).
- Time and date values have an accessible text ("23 Maret 2027") and the visible short form.
- Focus moves into the dialog on open and returns to the button on close. A focus trap is the `Dialog` default.
- The installed PWA on iOS has its own cookie jar: the first screen on the home-screen app is the sign-in page. No help text is needed.

## Glossary additions (to apply in `docs/DESIGN.md` and `docs/design.rules.json` together, plan T12)

| Meaning | UI term | Do not write |
|---|---|---|
| Session of one signed-in device | Sesi | Session, Login |
| Device that holds a session | Perangkat | Device, Gadget |
| The list of sessions | Perangkat Aktif | Active Devices, Sesi Aktif |
| End a session of another device | Akhiri Sesi | Logout, Kick, Keluarkan |
| Sign in / sign out of this device | Masuk / Keluar | Login, Logout |

DS-W01 gets one verb: **Akhiri** (end a Sesi). "Keluarkan" keeps its meaning (a link or an unsaved line), so it is not used here.

## Open points for the plan

- The `/me` page title: the account menu says "Profil Saya", the `h1` says "Pengaturan Akun". This change does not rename either. Mention the mismatch in the change report only.
- The list answer needs one more field, `step_up_valid_until` (api.md). The contract task T4 adds it.

---

# Change 2026-12-24: account activation and reset by link (implemented)

Rows: AA-BR1 to AA-BR20, AA-AC1 to AA-AC28 in [README.md](README.md). API: [api.md](api.md). Flow: [flow.md](flow.md) → Account links. Feature code:
`apps/web/src/features/auth/` (the public page and its hooks), the shared dialog in `apps/web/src/components/account-link/` (used by `employee` and `user`; a feature
may not import another feature, so the shared part lives in `components/`), `apps/web/src/features/employee/` (list, detail, bulk). QA report: `docs/qa/<YYYY-MM-DD>-account-activation.md`
(not written yet). Floorplan and wording follow `docs/DESIGN.md` → Screen Patterns (DS-F, DS-G, DS-O, DS-B, DS-M, DS-W) and the skill `frontend-design`.

## AA Screen design decisions (`frontend-design` steps 1–7)

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Dialog "Tautan Akun" (new, shared) | HR makes one link for one account and hands it over by hand; per new hire and per forgotten password | Dialog that shows a value to copy once (DS-M02 exception) | – (no form) | Salin Tautan | DS-F04, DS-B01, DS-M02 |
| Confirm "Buat tautan baru?" (new) | HR replaces a live link; rare | Dialog: a decision | – | Buat Tautan Baru | DS-W04, DS-M03 |
| Confirm "Batalkan tautan?" (new) | HR voids a live link; rare | Dialog: a business cancellation | – | Batalkan Tautan (destructive variant) | DS-W04 exception, DS-B03 |
| Public page `/aktivasi` (new) | A person sets a first or a new password from a link; once per account, then rarely | Single form page without the shell (as `/me/change-password`) | Page, 2 fields | Simpan Kata Sandi | DS-F04, DS-O01 |
| `/employee` list (touched) | HR finds the accounts that wait for activation and makes links for up to 200; after an import, weekly | List report, paged (Q13), a checkbox column | – | + Tambah Karyawan (unchanged); the selection menu "Aksi" is not primary | DS-F02, DS-G05, DS-B02 |
| Confirm "Buat tautan untuk N karyawan?" (new) | HR checks the counts before a run | Dialog: a decision with counts | – | Buat Tautan | DS-G05, DS-W04 |
| Bulk result `/employee/account-links/result` (new) | HR reads who got a link and downloads the list; after each run | Result page: title, summary `Alert`, table. Not a list report: no filter, no paging, no URL state | – | Unduh Daftar Tautan (CSV) | DS-F01, DS-B01 |
| `/employee/$id` group "Akun" (touched) | HR sees the account state and makes or voids a link; daily after hiring | Same object page, group "Akun" | – | none (secondary buttons "Buat Tautan", "Batalkan Tautan") | DS-F03, DS-B01 |
| `/user` list row menu (touched, module `user`) | An administrator makes a link for an account with no employee; rare | Existing list report, row menu | – | none | DS-G04 |
| `/login` (touched) | The person sees that the password is saved | Existing sign-in page, two more notices | – | unchanged | DS-M01 |

Recommendation: the link dialog is a dialog, not a panel or a page. The reason: it has no form, it shows one value that exists only now, and the user must act on it (copy or send) before it
closes (DS-F04: a `Dialog` is for decisions and confirmations; DS-M02 allows a dialog for a value the user must copy once). The bulk result is a page, not a dialog, because it holds up to 200 rows and a
download.

List modes (user decisions 2026-12-24, design batch 1 Q2 and Q3):

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Employees list (touched) | paged, as today | 25 (ADR 0026) | – | 30 s | 2026-12-22, user (Q13) |
| Bulk result table | full list, no paging; at most 200 rows (the run cap) | – | – | none: it is not a query; it lives in memory | 2026-12-24, user |

Selection (user decision 2026-12-24, Q3): rows are selected on the paged `/employee` list. A "Pilih semua hasil filter" action selects up to 200 rows that match the filters, not only the page.
When the filters match more than 200 rows, it selects the first 200 in the sort order and says so. The selection (a set of ids, at most 200) **survives a page change** (aa3-s0-F3): HR can tick rows on two pages and run one preview and one bulk call. A tick beyond 200 is refused with the toast "Maksimal 200 karyawan per proses." The selection clears when a filter or the sort changes (the ids may no longer match the view), and on leaving the list. The count line "<k> dipilih" and a "Hapus Pilihan" button keep the hidden rows visible to the user (DS-G05).

## AA Screen flow

```mermaid
flowchart LR
  list["/employee list"] -->|"row, select, Aksi: Buat Tautan Akun"| bconf{{"Confirm: Buat tautan untuk N karyawan?"}}
  bconf -->|"Buat Tautan"| result["/employee/account-links/result"]
  result -->|"Unduh Daftar Tautan (CSV)"| result
  result -->|"Kembali ke Daftar Karyawan"| list
  list -->|"row"| detail["/employee/$id group Akun"]
  detail -->|"Buat Tautan"| dlg{{"Dialog: Tautan Akun"}}
  detail -->|"Buat Tautan, link is live"| rep{{"Confirm: Buat tautan baru?"}}
  rep -->|"Buat Tautan Baru"| dlg
  detail -->|"Batalkan Tautan"| void{{"Confirm: Batalkan tautan?"}}
  void -->|"Batalkan Tautan"| detail
  dlg -->|"Kirim lewat WhatsApp"| wa(["WhatsApp (outside HRIS)"])
  person(["Person opens the link"]) --> page["/aktivasi#t=..."]
  page -->|"Simpan Kata Sandi"| login["/login?notice=link_done"]
```

Entry points: HR (`employee:manage`) from `/employee` and `/employee/$id`; an administrator (`user:update`) from the `/user` row menu; the person from the link text (public). The user dialog and the
confirm dialogs are the same shared components.

## AA Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/aktivasi` (`app/(auth)/aktivasi.tsx`) | Public page; the token is in the URL fragment | public | Simpan Kata Sandi (the link itself) | implemented |
| `/employee/account-links/result` (`app/(application)/employee/account-links/result.tsx`) | Result of one bulk run, in memory only | `employee:manage` | Unduh Daftar Tautan (CSV), per-row WhatsApp button, Kembali ke Daftar Karyawan | implemented |
| `/employee` (touched) | Checkbox column, menu "Aksi", filter "Status Akun", column "Status Akun" | `employee:read` | Buat Tautan Akun (`employee:manage`) | implemented |
| `/employee/$id` (touched) | Group "Akun": state, Buat Tautan, Batalkan Tautan | `employee:read` | `employee:manage` | implemented |
| `/user` (touched) | Row action "Buat Tautan Akun" replaces "Reset Kata Sandi" | `user:read` | `user:update` | implemented |
| `/login` (touched) | Two new notices | public | – | implemented |

## AA Elements

### Dialog "Tautan Akun" (shared, `components/account-link/`)

Floorplan: dialog that shows a value to copy once. The title follows the purpose: "Tautan Aktivasi" (ACTIVATE) or "Tautan Reset Kata Sandi" (RESET). The purpose comes from the API answer, never from the button.

```wireframe
Tautan Aktivasi @primary
Alert (warning): Tautan ini hanya tampil sekarang. Setelah dialog ditutup, buat tautan baru untuk melihatnya lagi.
Karyawan: MDL202612220042 · Budi Santoso
Tautan: https://hris.example/aktivasi#t=... | Salin Tautan @primary
Berlaku sampai 31 Desember 2026, 10.00 @muted
Kirim lewat WhatsApp @muted
Tutup @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Opening call | – | `POST /api/app/employee/employees/{id}/account-link` (employee) or `POST /api/app/users/{id}/access-link` (no employee); the dialog opens busy and shows the link when the answer arrives | `employee:manage` or `user:update` | AA-AC3, AA-AC15 |
| Alert (warning) | fixed text | – | – | AA-AC2 |
| Subject line | `employee_number`, `full_name` (or the account email for a non-employee account) | from the page that opened the dialog | same | – |
| Tautan field (read-only) | link text: `APP_ORIGIN` + `/aktivasi#t=` + `token`, built by the BFF | – | same | AA-AC2 |
| Salin Tautan | – | writes the link to the clipboard; toast "Tautan disalin" | same | – |
| Berlaku sampai | `expires_at` | – | same | AA-AC3 |
| Kirim lewat WhatsApp | `whatsapp_number` (digits, or none) and the fixed message | opens `https://wa.me/<number>?text=<message>` in a new tab; hidden when `whatsapp_number` is empty | same | AA-AC18 |
| Tutup | – | closes the dialog and drops the link from memory | – | – |

The fixed message (DS-W10, one idea per sentence):
- ACTIVATE: "Halo <nama panggilan atau nama depan>. Ini tautan untuk mengatur kata sandi akun HRIS Anda: <tautan> Tautan berlaku sampai <tanggal dan jam>. Jangan teruskan tautan ini kepada siapa pun."
- RESET: "Halo <nama>. Ini tautan untuk mengatur ulang kata sandi akun HRIS Anda: <tautan> Tautan berlaku sampai <tanggal dan jam>. Jangan teruskan tautan ini kepada siapa pun."

Rules of the dialog:
- The link lives only in the component state of the open dialog. It is not a TanStack Query cache entry, not a jotai atom that outlives the dialog, and not in the URL. The mutation uses `gcTime: 0` and the hook clears its data on close (AA-BR13).
- A lost answer (DS-M07 case) cannot be replayed: the first link, if made, cannot be read again. The dialog shows an `Alert` (warning) "Tautan mungkin sudah dibuat, tetapi tidak terbaca." with the primary "Buat Tautan Baru". That button does **not** send a request. It loads the current state of the account (`GET` of the employee or user detail: `link_state`, `link_id`, `link_expires_at`) and opens the confirm below with that state on screen. Only the click on the confirm sends the `link_id` it shows as `replace_link_id`. So a link that another HR made before the reload is shown to this HR and needs a new decision; it is never replaced behind the click (aa2-s0-F3, aa2-s1-F1, aa2-s2-F1). If the reload shows no live link, the dialog issues without an id. If the API answers 409 `LINK_CHANGED` (a change after the confirm opened), the page reloads the state and shows the confirm again. The standard "Kirim Ulang" does not apply, because a resend would not give the same value.
- Close by Esc, a click outside, or "Tutup" never asks for a confirm: the warning at the top is the notice.
- Under an act-as session the buttons that open this dialog are hidden (AA-BR10).

### Confirm "Buat tautan baru?"

Shown before the dialog when a **fresh** state read says a link is live (`link_state` LIVE). The detail is loaded when the action is chosen, also from the `/user` list, whose rows have no `link_id` (aa2-s2-F1). Title "Buat tautan baru?". Description "Tautan yang berlaku sekarang berlaku sampai <tanggal>. Tautan itu akan berhenti berlaku." (the date is `link_expires_at` of the shown state). Buttons "Buat Tautan Baru" (primary) and "Batal". The call sends `replace_link_id` (the `link_id` of the state the page shows). Without it, the API answers 409 `LINK_ALREADY_LIVE`, and with a stale id it answers 409 `LINK_CHANGED`; in both cases the page reloads the state and shows this confirm again (a concurrent change by another HR).

### Confirm "Batalkan tautan?"

Shown by "Batalkan Tautan". Title "Batalkan tautan?". Description "Karyawan tidak dapat memakai tautan ini lagi. Kata sandi dan sesi tidak berubah." Buttons "Batalkan Tautan" (destructive variant) and "Kembali" (DS-W04 exception for a business cancellation). Success toast "Tautan dibatalkan" (no "berhasil"). Endpoint `DELETE /api/app/employee/employees/{id}/account-link?link_id=<id>` (or `DELETE /api/app/users/{id}/access-link?link_id=<id>`); the id is the `link_id` of the state that was on screen when the confirm opened. A 409 `LINK_CHANGED` (another HR replaced the link) reloads the state, shows "Tautan sudah berubah. Periksa status terbaru." and keeps the new link live; permission as above; AC: AA-AC8, AA-AC39.

### Public page `/aktivasi`

Floorplan: single form page without the shell, no sidebar, no account menu, no link to another page except "Ke Halaman Masuk" on a refused link. The `h1` is "Atur Kata Sandi" for both purposes (the page does not know the purpose before the submit: a pre-check would be an oracle, AA-BR6).

```wireframe
Atur Kata Sandi @primary
Alert (error, only after a refusal): Tautan tidak berlaku. Minta HR membuat tautan baru.
Kata sandi baru | Ulangi kata sandi baru
Pakai minimal 8 karakter dengan huruf, angka, dan simbol. @muted
Simpan Kata Sandi @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Token reader | the fragment `#t=<token>` of the URL; the page copies it to memory and removes the fragment with `history.replaceState` before any request | – | public | AA-AC26 |
| Kata sandi baru, Ulangi kata sandi baru | form fields (`@hris/shared` schema; the confirm field is client-only) | – | public | AA-AC12 |
| Simpan Kata Sandi | – | server function `linkRedeemFn` → `POST /api/auth/link/redeem` with `token` and `password` in the body | public (BFF credential) | AA-AC4, AA-AC5, AA-AC6 |
| Alert "Tautan tidak berlaku" | fixed text | shown for a missing fragment (no request) and for the uniform 404 after a **confirmed** refusal | – | AA-AC10 |
| Field errors | the server policy messages on "Kata sandi baru" (422) | – | – | AA-AC12 |
| Rate limit | 429: `Alert` (warning) "Terlalu banyak percobaan. Coba lagi beberapa menit lagi." | – | – | AA-AC11 |
| Service down | 503: `Alert` (warning) "Layanan sedang terganggu. Coba lagi sebentar lagi." The form stays and the token stays in memory (the link is not used) | – | – | AA-AC31 |
| Unknown outcome | A network error or a timeout after the send (no answer): `Alert` (warning) "Kami belum bisa memastikan kata sandi Anda tersimpan." Buttons "Coba Masuk" (→ `/login` in a new tab, `rel="noopener noreferrer"`, so this tab keeps the token for "Kirim Ulang") and "Kirim Ulang". A resend that gets 422 shows the form again with the field message; 429, 503, and other refusals show the warning on this screen. A second send that gets 404 shows the same "belum dapat dipastikan" text, not "Tautan tidak berlaku", because the first send may have won. The 404 body stays uniform; only the page knows a send was lost | – | – | AA-AC32 |
| Ke Halaman Masuk | – | → `/login` | – | – |

On 200 the page goes to `/login?notice=link_done`, or `/login?notice=link_done_pending` when `account_active` is false (AA-BR8). A redeem opens no session, so the user signs in on the next screen.
The page sets `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, loads no third-party script, font, or image, and carries no analytics (AA-BR9). The route has no loader, so the server render holds no token.
After a confirmed refusal (404 with no earlier lost send) the page drops the token from memory, hides the form, and shows only the `Alert` and the button "Ke Halaman Masuk" (one outcome; aa-s2-F13).

### `/login` notices (touched)

| `notice` value | Severity | Title | Body |
|---|---|---|---|
| `link_done` | information | Kata sandi disimpan | Masuk dengan nomor karyawan atau email dan kata sandi baru. |
| `link_done_pending` | information | Kata sandi disimpan | Akun Anda aktif pada tanggal masuk. Setelah itu, masuk dengan nomor karyawan atau email. |

No date, email, or name shows (the page is public; the same rule as the session notices). The two values join `LOGIN_NOTICES` in `apps/web/src/features/auth/login-notice.ts`.

### `/login` form (touched, LF-BR1, LF-BR2)

- Field error on "Email, nomor karyawan, atau username": "Email, nomor karyawan, atau username tidak boleh berisi spasi" when white space is inside the value. Edge white space is trimmed and gives no error.
- The button "Masuk ke Sistem" is disabled in the server HTML and enabled once the page is ready. The form has `method="post"`, so a native submit never puts a value in the URL.

### `/employee` list (touched)

Floorplan: list report, paged. The wireframe shows the added parts only.

```wireframe
Daftar Karyawan @primary | Aksi (3 dipilih) @muted | Lainnya @muted | + Tambah Karyawan @primary
Cari nama atau nomor | Perusahaan | Status | Divisi | Lokasi | Status Akun
[ ] Nomor | Nama | Perusahaan | Divisi | Posisi | Lokasi | Status | Status Akun @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Checkbox column (first, before the Nomor column; DS-G02) | row selection | the selection is in memory; the checkbox is never disabled (DS-G05) | shown only for `employee:manage` | AA-AC19 |
| Selection count and "Pilih semua hasil filter" | count of selected rows; the capped count | selects up to 200 ids of the filtered list: `GET /api/app/employee/employees/selection?<same filters>` answers the ids, the total, and whether the answer is capped ([employee/api.md](../employee/api.md)) | `employee:manage` | AA-AC19 |
| Menu "Aksi" (next to the count; **disabled** with 0 selected, DS-G05) | item "Buat Tautan Akun" | opens "Buat tautan untuk N karyawan?" | `employee:manage` | AA-AC19, AA-AC20 |
| Filter "Status Akun" | options: Belum Diaktivasi, Tautan Berlaku, Tautan Kedaluwarsa, Aktif | `account_state` in the list query and the URL (FD04) | `employee:read` (a holder of `employee:import` has it by dependency) | AA-AC28 |
| Column "Status Akun" | the list field `account_state` (flat; the list row has no `account` object) as a badge (text and color, DS-C08): `NOT_ACTIVATED` "Belum diaktivasi", `LINK_LIVE` "Tautan berlaku", `LINK_EXPIRED` "Tautan kedaluwarsa", `ACTIVATED` "Aktif". The badge has no date. An activated account with a live reset link shows "Aktif" in the list; the second line shows on the detail only (aa2-s0-F7) | – | `employee:read` | AA-AC28 |

Confirm dialog "Buat tautan untuk N karyawan?": description "<n> karyawan dipilih. Karyawan yang sudah punya tautan berlaku, sudah aktif, atau tidak bisa masuk akan dilewati. Hasilnya tampil sekali." Buttons "Buat Tautan" and "Batal". A selection of more than 200 cannot occur
(the "Pilih semua hasil filter" cap and a per-row limit); the API refuses 201 or more with 422 as a second layer.
The dialog shows the eligible count before the confirm: "<k> dari <n> dapat dibuatkan tautan." One source for every kind of selection (select-all, checkbox, across pages): when the dialog opens it calls `POST /api/app/employee/account-links/preview` with the exact selected ids, and `k` is `eligible` of the answer. The rule is the bulk rule, so the scope (checked first) and the own account count as skips, which `account_state` cannot show (aa2-s0-F6, aa2-s1-F2). While the call runs the button is busy. When `eligible` is 0 the button "Buat Tautan" is disabled and the text says "Tidak ada karyawan yang dapat dibuatkan tautan." (DS-G05). The API still checks again at issue time and stays the authority.

### Bulk result `/employee/account-links/result`

Floorplan: result page. Title "Hasil Pembuatan Tautan". The data comes from the one answer of the run and lives in a jotai atom `accountLinkRunAtom` (memory only). The atom is cleared **whenever the route `/employee/account-links/result` unmounts** (any exit: "Kembali", a sidebar link, the browser back button, a new run), when the session identity changes (logout, a new login, a refresh that ends the session), and on a reload. The route clears the atom in its unmount effect, so a return through the browser history shows the empty state "Hasil tidak tersedia" (aa-s2-F1, AA-AC22).
**One download per result.** "Unduh Daftar Tautan (CSV)" starts one file build and then disables with the label "Daftar sudah diunduh". A double click makes one file. The per-row WhatsApp buttons stay while the page is open (aa-s2-F2).

```wireframe
‹ Daftar Karyawan | Hasil Pembuatan Tautan @primary | Unduh Daftar Tautan (CSV) @primary
Alert (info): 5 karyawan dipilih. 2 tautan dibuat, 3 dilewati. Daftar tautan hanya tersedia di halaman ini.
Table: Nomor | Nama | Hasil | Berlaku Sampai | WhatsApp @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Summary `Alert` | counts of selected, created, skipped, failed | – | `employee:manage` | AA-AC20 |
| Table row | `employee_number`, `full_name`, `result` ("Tautan dibuat", "Dilewati: <alasan>", "Gagal: coba buat lagi"), `expires_at` | – | `employee:manage` | AA-AC20, AA-AC21 |
| Row button "Kirim lewat WhatsApp" | `whatsapp_number` | opens `https://wa.me/...`; hidden without a number or for a skipped row | `employee:manage` | AA-AC18 |
| Unduh Daftar Tautan (CSV) | file name `daftar-tautan-<YYYYMMDD-HHmm>.csv`; columns Nomor, Nama, Divisi, Nomor HP, Tautan, Berlaku Sampai | client-side file build from the atom (see the threat note below) | `employee:manage` | AA-AC22 |
| Kembali ke Daftar Karyawan | – | → `/employee` (the unmount clears the atom) | – | – |
| Empty state (reload or direct visit) | headline "Hasil tidak tersedia", description "Daftar tautan tidak dapat dibuka lagi. Buat tautan baru dari Daftar Karyawan." (DS-G06) | action "Ke Daftar Karyawan" | – | AA-AC22 |

Skip reasons (Indonesian, from the API `skip_reason` enum): `ALREADY_ACTIVE` "Akun sudah aktif", `ACCOUNT_SUSPENDED` "Akun ditangguhkan", `EMPLOYEE_INACTIVE` "Karyawan nonaktif", `RESIGN_DATE_SET` "Tanggal keluar terisi", `OWN_ACCOUNT` "Akun Anda sendiri", `LINK_LIVE` "Tautan masih berlaku", `OUT_OF_SCOPE` "Karyawan tidak ditemukan", `NO_ACCOUNT` "Karyawan belum punya akun".

The CSV (user decision 2026-12-24, Q1: no new dependency, CSV not XLSX): UTF-8 with the BOM bytes `EF BB BF`, CRLF line ends, RFC 4180 quoting, and a leading `'` on a text cell that starts with `=`, `+`, `-`, `@`, tab, or CR
(the rule of `export-csv`). The file is built in the browser from the atom and saved with a `Blob` and an anchor `download`. The links never reach the BFF disk or a server log. Threat note (AA-AB13, R3): the file holds live links, so it is as
sensitive as the links; it is a one-time download, and the page says so in the `Alert`. The existing `exportToCSV` in `components/ui/table/export.ts` has no formula escaping and uses LF, so the feature does **not** use it; the plan adds a small tested function
`apps/web/src/lib/csv-file.ts` (BOM, CRLF, escaping) and does not edit `exportToCSV` (no caller; mention as dead code).

### `/employee/$id` group "Akun" (touched)

Adds to the group "Akun" of the existing detail page ([employee/ui.md](../employee/ui.md) → Detail). The existing "Isi Email" and "Aktifkan Kembali Akun" stay.

```wireframe
Akun: Email | Status Akun | Nomor Telepon
Status: Tautan berlaku sampai 31 Desember 2026, 10.00
Buat Tautan @muted | Batalkan Tautan @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Field "Status Akun" | the state line of AA-BR18, from `account.link_state`, `account.link_id`, `account.link_purpose`, `account.link_expires_at`, `account.activated_at` | `GET /api/app/employee/employees/:id` | `employee:read` | AA-AC28 |
| Buat Tautan (secondary, hidden for the own employee, for a final employee, and for a suspended account) | – | opens the dialog, or the confirm when a link is live (the call sends `replace_link_id`) | `employee:manage` | AA-AC3, AA-AC8, AA-AC15 |
| Batalkan Tautan (secondary; shown only while a link is live) | – | `DELETE /api/app/employee/employees/{id}/account-link` | `employee:manage` | AA-AC8 |

State lines (AA-BR18, sentence case in a message, no developer word):
The text does not name the purpose, so it is the same string for an activation link and a reset link (aa-s2-F14; AA-AC28 uses these strings):
- No link, not activated: "Belum diaktivasi".
- Link live, not activated: "Tautan berlaku sampai <tanggal>".
- Link expired, not activated: "Tautan kedaluwarsa".
- Activated: "Aktif sejak <tanggal>"; with a live reset link, a second line "Tautan berlaku sampai <tanggal>"; with an expired reset link, a second line "Tautan kedaluwarsa".

After the create of an employee the page opens the detail with the toast "Karyawan dibuat" and, for an unactivated account, an information `Alert` in the group: "Akun belum bisa dipakai masuk. Buat tautan aktivasi dan kirim ke karyawan." The old message about the default password goes away (employee `ui.md` delta).

### `/user` row menu (touched; module `user`)

The row menu action "Reset Kata Sandi" becomes "Buat Tautan Akun". It opens the same dialog through `POST /api/app/users/{id}/access-link`. It is hidden for an account that belongs to an employee (UA-BR3: the employee screen owns it)
and for the own account. Detail in [user/ui.md](../user/ui.md).

## AA Permission matrix

| Action | HR (`employee:manage`, company scope) | Administrator (`user:update`, user scope) | Holder of `employee:read` or `employee:import` only | Holder of `user:read` or `user:create` only | Holder of none of these | Person with a link | Act-as session |
|---|---|---|---|---|---|---|---|
| Make or replace a link of an employee account | allow | deny | deny | deny | deny | – | deny |
| Make or replace a link of an account with no employee | deny | allow | deny | deny | deny | – | deny |
| Void a live link (same split as above) | allow (employee account) | allow (other account) | deny | deny | deny | – | deny |
| Run a bulk run and download the CSV | allow | deny | deny | deny | deny | – | deny |
| See the account state on the employee detail, filter and column "Status Akun" on `/employee` | allow | deny unless it also holds `employee:read` | allow (`employee:import` depends on `employee:read`) | deny | deny | – | per the account's own keys |
| See the account state line in the Edit Profil dialog of `/user` (opens from the row menu, which needs `user:update`; user decision 2026-12-25) | deny unless it also holds `user:update` | allow | deny | deny | deny | – | per the account's own keys |
| Open `/aktivasi` and set a password | allow (public) | allow (public) | allow (public) | allow (public) | allow (public) | allow | allow (public) |
| Make a link for the own account | deny | deny | deny | deny | deny | – | deny |

`<Can>`, the sidebar, and route guards are UX only. `RequirePerm` (S01) decides.

## AA Forms

| Form | Fields (form schema in `packages/shared/src/auth/`) | Server errors mapped | Status |
|---|---|---|---|
| Public page | `password`, `password_confirm` (client-only check: equal) | 422 → field "Kata sandi baru" with the policy message; 404 → `Alert` and the form hides; 429 → `Alert` | implemented |

Schema `RequestAuthLinkRedeemSchema` follows `frontend-forms`: wrapper fields, no `z.coerce`. The token is not a form field: the page adds it from memory when it builds the request body. The mutation hook is `useFormAuthLinkRedeem`
`<ResponseDTO, ApiClientError, RequestDTO>`; the dialog hooks are `useActionAccountLinkIssue`, `useActionAccountLinkVoid`, `useActionAccountLinkBulk` (no form: they have no fields).

## AA States

| Region | State | Behavior |
|---|---|---|
| Dialog | Busy | The dialog is open with a spinner in the body; no link shows until the answer arrives (DS-M04) |
| Dialog | Error 403, 404, 409 | `Alert` (error) with the sentence of DS-W09: "Tautan tidak dapat dibuat. <alasan>." 409 `ACCOUNT_SUSPENDED`: "Akun ditangguhkan. Aktifkan akun lebih dulu." 404: "Karyawan tidak ditemukan." |
| Dialog | Lost answer | `Alert` (warning) and the primary "Buat Tautan Baru" (above) |
| Dialog | 429, 503 | 429: "Terlalu banyak permintaan. Coba lagi beberapa menit lagi." 503: "Layanan sedang terganggu. Tidak ada tautan yang dibuat." |
| Bulk | Running | The confirm dialog shows a busy state on its button; the run is one call (at most 200 short transactions, no River job, DS-M05) |
| Bulk | Failed call, **confirmed** (the API answered 4xx or 429 or 503 before any link: 422, 403, 429, 503) | Toast error "Tautan tidak dapat dibuat. Coba lagi." The selection stays: nothing was made, a retry is safe |
| Bulk | Unknown outcome (a network error, a timeout, or a 5xx other than 503, so some links may exist) | No "coba lagi". `Alert` (warning), shown on the list: "Hasil belum diketahui. Sebagian tautan mungkin sudah dibuat dan tidak dapat dibaca lagi. Buka filter Status Akun > Tautan Berlaku, lalu buat ulang tautan yang belum terkirim." with the button "Lihat Tautan Berlaku" (sets the filter). The selection clears. A retry is not offered because a second run would skip the accounts that now hold a live link (flow.md → Bulk run; aa-s2-F7) |
| Result page | Reload, or return by history, or a new session | Empty state of DS-G06 (above) |
| Public page | Missing fragment | `Alert` and no form |
| Public page | 404, 429, 422, 503, unknown outcome | As in Elements |
| List | Selection of rows on several pages | The selection holds only ids, bounded by 200, and survives a page change; a filter or sort change and leaving the list clear it. "Pilih semua hasil filter" replaces it |

## AA Accessibility and device notes

- The public page is used on a phone first. One column, 44 px touch height, the password fields have the correct `autocomplete="new-password"`, and a show-password toggle with an `aria-label` (a toggle is allowed here: it is a form, not an automated test target; L429 concerns QA tools).
- The link field is a read-only `Input` that selects its text on focus, so a person can copy it by hand when the clipboard API is blocked.
- The WhatsApp button is an anchor with `rel="noopener noreferrer"` and `target="_blank"`. The URL holds only the number and the message.
- The state badge has text, not only color. Focus returns to the button that opened a dialog.

## AA Glossary additions (apply to `docs/DESIGN.md` and `docs/design.rules.json` together, plan task)

| Meaning | UI term | Do not write |
|---|---|---|
| One-time link that lets a person set a password | Tautan Akun (generic); Tautan Aktivasi (first password); Tautan Reset Kata Sandi (new password) | Link, Undangan, Token |
| Make the link | Buat Tautan; toast "Tautan dibuat" | Generate, Kirim Undangan |
| Void the live link | Batalkan Tautan; toast "Tautan dibatalkan" | Hapus Tautan, Cabut |
| An account whose owner never set a password | Belum Diaktivasi | Belum Aktif, Pending |
| An account whose owner set a password | "Aktif sejak <tanggal>" in the state line; filter option "Aktif". `Aktif` also names the employee state, so the filter and the column are named "Status Akun" | – |

`Akun belum diaktivasi` is a different thing from the employee state `PRE_ONBOARDING` ("Pra-onboarding" as in `employee/ui.md`): one is the account, the other is the employee. DS-W07: do not mix them.

## AA Open points for the plan

- The shared dialog lives in `components/account-link/`; `employee` and `user` features import it, and the arch test for cross-feature imports must allow `components/`.
- `csv-file.ts` is a new shared function; the plan names its unit tests (formula escape, BOM, CRLF).
- The BFF builds the link from `APP_ORIGIN`; the dev value is `http://localhost:3001`. The plan adds a unit test that the link has the fragment form and never a query or path token.
