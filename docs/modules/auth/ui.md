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
| `/account` (`features/me/components/index.tsx`) and `/me/devices` (employee app) | Adds the card "Perangkat Aktif" | none (own account, S05) | end one session, end all other sessions (none; step-up by password) | planned |
| `/login` (existing, `app/(auth)/login.tsx`) | Adds five session-ended notices | public | – | planned |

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
| step-up in both dialogs | `password` | 401 → field "Kata sandi salah."; 422 → field; 429 → dialog `Alert` | planned |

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
