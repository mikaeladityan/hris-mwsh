# Employee app — visual design

Status: implemented (2026-12-25, plans [attendance](../../plans/2026-12-25-attendance-mobile-redesign.md) and
[employee home](../../plans/2026-12-25-employee-home.md)). The file stays in this folder, because the look started with Absensi.

This file owns the look of the **employee app**: each page of the route group `(employee)`, under `/me`. The `ui.md` of
each module owns the behavior, data, and text of its pages. Read this file before you add or change an employee page.

## Which design file applies

| Screen | Route group | File |
|---|---|---|
| Employee app: Beranda, Jadwal, Absensi, Pengumuman, Akun, and their pages | `(employee)`: `/me`, `/me/*` | This file, on top of [docs/DESIGN.md](../../DESIGN.md) |
| Backoffice: each other page, with `/account` | `(application)` | [docs/DESIGN.md](../../DESIGN.md) only |

A rule of this file never applies to the backoffice. A shared component gets its employee look from the two marks below,
or from a prop such as `compact`. Do not change the default look of a shared component for the employee app.

| Mark | Set by | Gives |
|---|---|---|
| `data-shell="employee"` | `EmployeeShell`, on its column and on `body` | The look of buttons and form fields, also in a dialog |
| `.attendance-surface` | Each page in scope, and its `SheetContent` | The radius, the hero tokens, and the card look |

## Scope

| In scope | Out of scope |
|---|---|
| `/me/home` (Beranda, schedule BR64), `/me/attendance` (Absensi), `/me` (Akun) and its pages (schedule BR65), `/me/schedule` (Jadwal), `/me/announcements` and its detail (Pengumuman), `/me/notifications`, `/me/privacy-notice` | The backoffice |
| The punch flow: Lokasi, Foto, Konfirmasi, Catatan | The bottom navigation and the content of the shell alert: schedule `ui.md` |
| `/me/attendance/history` and the sheet Rincian Hari | The bell popover of the backoffice, which has its own list component |
| Buttons and form fields of each employee page | |

**Authority.** [docs/DESIGN.md](../../DESIGN.md) stays the design system of HRIS, and this file does not change it.
Every `DS-xxx` rule still binds these screens. The table "Differences" lists the only values that differ.

## Direction

The employee opens the screen for a few seconds, on a phone, often outdoors. The screen answers three questions
in order: when do I work, am I ready to punch, and what is recorded.

- **One dark panel at the top.** It carries the day, the planned hours, and the location. On Beranda it carries the name and the position. Nothing else is dark.
- **One signature: the shift bar.** It draws the planned hours and the recorded hours on one line.
- **One primary action.** It stays in reach of the thumb, above the bottom navigation.

The reference is the mobile layout of Mekari Talenta: a colored header block, white cards, and large touch rows.
HRIS keeps its own blue palette, Poppins, and shadcn/ui. No color, logo, or illustration of the reference is copied.

## Differences from docs/DESIGN.md

| Topic | Backoffice value | Value here | How |
|---|---|---|---|
| Radius (DS-S01) | 6 px | 16 px | `.attendance-surface` sets `--radius: 1rem`. Classes stay `rounded-md`. No `rounded-xl`, no `rounded-[…]` |
| Card edge (DS-E01, DS-E02) | Border, flat | `bg-card shadow-card`, no border | `shadow-card` exists and DS-E02 allows it |
| Smallest text | 9 px | 12 px (`text-xs`) | Utility classes |
| Section title | Uppercase, 12 px | Sentence case, 16 px, semibold | Utility classes |
| Touch height | 32 to 40 px | 44 px minimum, 48 px for the primary action | `min-h-11`, `h-12` |
| Button | 4 px corners | 16 px corners | `data-shell="employee"` in `styles.css` |
| Form field | 36 px high, 4 px corners, 14 px text | 48 px high, 12 px corners, 16 px text | `data-shell="employee"` in `styles.css` |
| Field label | Uppercase, 10 px, extra bold, muted | Sentence case, 14 px, medium, `foreground` | `data-shell="employee"` in `styles.css` |

The class `.attendance-surface` goes on the root element of each screen in scope. A sheet renders in a portal, so its
`SheetContent` needs the class too. An element without the class keeps the backoffice values.

## Color

Use the semantic tokens of `apps/web/src/styles.css`. Four tokens are new. They exist only inside `.attendance-surface`.

| Token | Value | Use | Contrast on `hero` |
|---|---|---|---|
| `--hero` | `#253e51` (approved palette) | The dark panel | – |
| `--hero-foreground` | `#ffffff` | Main text on the panel | 11.13 |
| `--hero-muted` | `#cbdae6` (approved palette) | Date, location, icons on the panel | 7.80 |
| `--hero-success` | `#a9e2c4` | "Titik absen siap", "Di dalam titik absen" | 7.61 |

State colors on a white card follow DS-C08. Every state also has its text, so color is never the only signal.

| State | Token |
|---|---|
| Berjalan, Sedang Bekerja, Berikutnya | `primary` |
| Selesai, Lengkap | `muted-foreground` |
| Terlambat, Pulang cepat | `warning` |
| Lupa Absen Pulang, Tidak Hadir | `destructive` |

`warning` and `destructive` name a record state. The text never suggests a sanction (AC24).

## Typography

Poppins only (DS-T01). Every time and count uses `tabular-nums`.

| Role | Class |
|---|---|
| Planned hours on the panel | `text-3xl font-semibold tracking-tight` |
| Recorded time, month count | `text-xl font-semibold` |
| Section title | `text-base font-semibold` |
| Row title | `text-sm font-semibold` |
| Body, date, location | `text-sm` |
| Label, bar times | `text-xs` |

## Spacing

- Base unit 4 px. Page gap `gap-5`. Title to card `gap-2.5`. Card padding `p-4`.
- The gap between two touch targets is 8 px or more.
- The layout works from 360 px to 430 px without a horizontal scroll, and with text at 200%.

## Components

### Hero panel

`bg-hero text-hero-foreground rounded-md p-5`. Order: date and work mode chip, planned hours, location, zone state.

- On Beranda the panel carries the name and the position. The date, hours, work mode, location, and action are in the white card that overlaps it.
- The planned hours are the large text. A split day adds the number of periods under them.
- The API sends no server clock, and the screen never shows the phone clock. So the panel has **no live clock**.
- A day without a plan shows no planned hours. The reason line of the action bar explains the day.
- A zone state that is not positive uses `text-hero-muted`, never the green token.
- The fingerprint arcs are decoration: `aria-hidden`, `text-ring`, opacity 0.2, clipped by the panel.

### Shift bar

One line for one period. It is a drawing of values that the API sends. It never computes a status.

| Part | Source | Look |
|---|---|---|
| Track | One hour before the planned start to one hour after the planned end, wider when a record is outside | `bg-muted` |
| Planned | `planned_start_at` to `planned_end_at` | `bg-ring/50` |
| Recorded | `effective_in_at` to `effective_out_at` | `bg-primary`, or `bg-warning` when `late_minutes` is above 0 |
| Clock In only | `effective_in_at` without `effective_out_at` | A dot at the start time, no fill |

- An open period shows the dot, not a growing fill. A fill needs the present time, and the API does not send it.
- The bar is `aria-hidden`. The times beside it are the accessible content.
- A shift over midnight works, because the bar uses instants and not clock hours.

### Alert of the shell

An alert of the shell floats over the page. It never pushes the page down and never changes the dark panel.

- Place: `absolute` at the top of the column, 12 px from the edges, `bg-card shadow-elevated`. The slot takes no tap beside the alert.
- It has an action link and a close button of 44 px, because it lies on the page head. One alert at a time.
- A message about one screen stays in that screen, for example the reason line of the action bar.

### Empty card on Beranda

A card of Beranda keeps its place when it has no row. It shows an icon, one short sentence, and its link. A failed read has its own
sentence, so an employee never reads "nothing" for data that did not load.

### Cards and rows

- Card: `bg-card shadow-card rounded-md`. No card inside a card. Rows in one card use `divide-y divide-border`.
- "Waktu Hari Ini" is one card with the columns Masuk, Pulang, and Istirahat. A split day repeats the Masuk and Pulang
  columns for each period, with the label "Periode n".
- `Mulai Istirahat` is a full-width secondary button in that card. `Riwayat` is a link beside the section title.
- A tappable row is one button with a minimum height of 56 px.

### Page head

Transparent, with no border. It shows the title (`text-2xl font-semibold`), the bell, and a back link on a page below a menu
item. It scrolls with the page. On Beranda the title is hidden and the bell sits on the hero panel.

### Buttons

Use `Button` of `@/components/ui/button`. The mark gives the corners and the touch height, so no page sets them.

| Use | Variant | Size and place |
|---|---|---|
| The primary action of the page or dialog: Simpan, Tambah Alamat, Absen Masuk | `default` (blue) | `h-12 text-base`, full width |
| A secondary action: Unggah Foto, Akhiri Sesi | `outline` | 44 px high, `text-sm` |
| Batal in a dialog | `ghost` | Left of the primary action, `h-12 text-base` |
| A destructive confirmation | `destructive` | In its confirm dialog only |

- `success` (green) is not a save button here. Green names a state.
- One form has one save button. Its label is `Simpan`, and `Menyimpan...` while it saves.
- An icon-only button is 44 x 44 px and has an `aria-label`.

### Form fields

Use `InputForm` and the other wrappers of `@/components/ui/form`. The mark gives their look.

- One column. Two short fields can share a row, as Kota and Provinsi do.
- The gap between two fields is 16 px. The label is above the field. A required field has the red mark of the wrapper.
- The field text is 16 px. iOS zooms the page into a field with smaller text.
- The helper text is `text-xs text-muted-foreground` below the field. An error replaces nothing: it shows between the two.
- Fields that belong together are one form, also when the API has more than one request. Profil Saya is the example: the
  name, the phone numbers, and the username have one button (schedule BR65).
- A field that is locked stays visible and disabled, and its helper text tells when it opens again.

### Menu rows

Akun is a list of links. Each row has an icon tile, a label, and a chevron, and is at least 52 px high (`MenuRow`). A form is never on
the menu page. It has its own page.

### Day cards (Jadwal)

- Today is the hero panel. Each other day is one white card. A day off or a day without a plan is a `bg-muted` card with no shadow.
- Order in a card: date and work mode chip, hours, then break and area. The hours are `HH:MM - HH:MM`, as on Beranda.
- A planned day has no visible status badge: the hours say it. The status stays as `sr-only` text.
- A split day shows the first start to the last end, then one line for each period.
- The date strip shows seven days from today. Today is filled with `primary`. A dot marks a planned day. A tap moves to the card of the day.

### Grouped list and reading page (Pengumuman, Pemberitahuan)

- One section title and one card for each group. Rows use `divide-y`. An empty group has no title.
- A row that waits for the employee has an icon tile and a semibold title. The count beside the title has a `+` while more rows can follow.
- A state is an icon and text in one line: due date `warning`, overdue `destructive` with its badge, confirmed `success`.
- Pemberitahuan is one card. An unread row has a dot, a semibold title, and the text in `foreground`. A chevron shows only on a row with a link.
- A detail page (an announcement, the privacy notice) has one card for the title and facts and one card for the text. Its action is in the action bar.

### Action bar

Sticky at the bottom, `bg-background`, one button `h-12 w-full rounded-md text-base`. A disabled button keeps its
reason line under it. A completed day keeps its text and shows no button.

### Punch flow

- Three progress segments sit under the title. The text "Langkah 1 dari 3" stays, because color alone says nothing.
- **Lokasi:** concentric rings around a pin, then the accuracy as text. The rings are not a map and claim no position.
- **Foto:** the preview fills the width. The shutter is the primary button.
- **Konfirmasi:** one card with three rows: time, location, photo.
- The actions of each step sit at the bottom: secondary left, primary right and wider.

### History

- A month select, then one card with three counts: Lengkap, Terlambat, Lupa Pulang. The counts are days.
- The existing summary line (days, late minutes, break minutes) stays under the counts.
- One card holds every day row: date and weekday, times, status, and one shift bar for each period.

## States

Keep each loading, empty, and error state of [ui.md](ui.md). A skeleton has the shape of the final card, so the
layout does not jump.

## Motion

These rules are for the employee app only. The backoffice has no motion of this section.
The values are the `--motion-*` properties of `[data-shell="employee"]` in `apps/web/src/styles.css`.

A motion must do one job: show where a thing comes from, show a direction, or confirm an action. Add no other motion.

| Motion | Job | Values |
|---|---|---|
| Panel from below, dialog, and overlay | Shows where the panel comes from and goes to | In 240 ms, out 180 ms |
| Punch step | Shows the direction: forward from the right, back from the left | 180 ms, 16 px and fade |
| Progress segment | Shows the progress | 240 ms |
| Location result | Marks the end of the wait | 180 ms, once |
| Stored punch | Confirms the record: the bar fills or the mark appears, and the time fades in | 500 ms, 240 ms, 180 ms |
| Privacy alert | Shows that it lies over the page | In 180 ms, out 120 ms, 8 px and fade |
| Press | Answers the touch | 120 ms: a button to 0.98, a shortcut icon to 0.94. A row changes its color only |
| Location rings | Shows that the position loads | Pulse while it loads |

Rules:

- Animate only `opacity`, `translate`, `scale`, and `clip-path`. Never animate a size or a position of the layout.
- Write each animation in CSS, inside `prefers-reduced-motion: no-preference`. With reduced motion, a state changes at once.
- Code that waits for an exit must also work without an animation.
- A leaving panel takes no tap. It keeps its content until it is gone.
- The stored punch moves only after the server stored a punch in this page. A page load moves no record.
- The camera, the send button, and a message never wait for an animation.
- Do not animate a page change, the bottom navigation, a list, or a number that counts up. No bounce.

## Source of the rules

| Guide | Used | Not used |
|---|---|---|
| UI/UX Pro Max | Touch size and spacing, contrast, one icon family, text beside color | Its generated palette, font pair, and page pattern do not fit HRIS |
| Expo native UI | Safe areas, `gap` over margin, tabular numbers, no jump from loading to content | SF Symbols, native controls: HRIS is a web app |
| Vercel React Native | Native-feeling sheet for a short flow | React Native code rules: HRIS is a web app |

## Review checklist

- [ ] No `rounded-xl`, `rounded-[…]`, hex value, or named Tailwind color in a component.
- [ ] `.attendance-surface` is on the page root and on each `SheetContent` in scope.
- [ ] No backoffice screen changes. `/account` looks the same as before.
- [ ] Buttons and fields have no own radius or height class, except `h-12` on the primary action.
- [ ] One form has one save button, blue and full width.
- [ ] One primary action on each screen. Every touch target is 44 px or higher.
- [ ] No time comes from the phone clock.
- [ ] 360 px width and 200% text show no clipped text.
