---
version: alpha
name: HRIS Operational UI
description: >-
  Bahasa visual frontend HRIS (apps/web) — identitas biru operasional, layout
  padat informasi, flat dengan border jelas, dibangun di atas layer shadcn/ui.
  Token di bawah adalah mirror dari apps/web/src/styles.css (light theme).
colors:
  background: "#F5F8FA"
  foreground: "#19293B"
  card: "#FFFFFF"
  card-foreground: "#19293B"
  popover: "#FFFFFF"
  popover-foreground: "#19293B"
  primary: "#416E8B"
  primary-foreground: "#FFFFFF"
  secondary: "#CBDAE6"
  secondary-foreground: "#19293B"
  muted: "#E8F0F5"
  muted-foreground: "#526B7C"
  accent: "#CBDAE6"
  accent-foreground: "#253E51"
  destructive: "#C0392B"
  destructive-foreground: "#FFFFFF"
  border: "#CBDAE6"
  input: "#B8CCD9"
  ring: "#6F9FBC"
  sidebar: "#19293B"
  sidebar-foreground: "#EDF4F8"
  sidebar-accent: "#6F9FBC"
  success: "#167249"
  success-foreground: "#FFFFFF"
  warning: "#8A5900"
  warning-foreground: "#FFFFFF"
  info: "#416E8B"
  info-foreground: "#FFFFFF"
typography:
  page-heading:
    fontFamily: Poppins
    fontSize: 1.5rem
    fontWeight: 700
    letterSpacing: -0.025em
  dialog-heading:
    fontFamily: Poppins
    fontSize: 1rem
    fontWeight: 700
  body:
    fontFamily: Poppins
    fontSize: 0.875rem
    fontWeight: 400
  table-cell:
    fontFamily: Poppins
    fontSize: 0.875rem
    fontWeight: 700
  form-label:
    fontFamily: Poppins
    fontSize: 10px
    fontWeight: 800
  kpi-label:
    fontFamily: Poppins
    fontSize: 10px
    fontWeight: 900
    letterSpacing: 0.1em
  kpi-value:
    fontFamily: Poppins
    fontSize: 1.5rem
    fontWeight: 700
    fontFeature: '"tnum" 1'
  status-badge:
    fontFamily: Poppins
    fontSize: 9px
    fontWeight: 900
    letterSpacing: 0.1em
  table-header:
    fontFamily: Poppins
    fontSize: 9px
    fontWeight: 700
  numeric:
    fontFamily: Poppins
    fontSize: 0.875rem
    fontFeature: '"tnum" 1, "ss01" 1'
rounded:
  sm: 4px
  md: 6px
  lg: 8px
  full: 9999px
spacing:
  xs: 4px
  sm: 8px
  md: 16px
  lg: 20px
  xl: 24px
  control-filter: 36px
  control-default: 40px
components:
  page:
    backgroundColor: "{colors.background}"
    textColor: "{colors.foreground}"
    typography: "{typography.body}"
  card:
    backgroundColor: "{colors.card}"
    textColor: "{colors.card-foreground}"
    rounded: "{rounded.md}"
    padding: 16px
  popover:
    backgroundColor: "{colors.popover}"
    textColor: "{colors.popover-foreground}"
    rounded: "{rounded.md}"
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.primary-foreground}"
    rounded: "{rounded.md}"
    height: 40px
  button-secondary:
    backgroundColor: "{colors.secondary}"
    textColor: "{colors.secondary-foreground}"
    rounded: "{rounded.md}"
    height: 40px
  button-ghost-hover:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.accent-foreground}"
  button-destructive:
    backgroundColor: "{colors.destructive}"
    textColor: "{colors.destructive-foreground}"
    rounded: "{rounded.md}"
  button-success:
    backgroundColor: "{colors.success}"
    textColor: "{colors.success-foreground}"
    rounded: "{rounded.md}"
  button-warning:
    backgroundColor: "{colors.warning}"
    textColor: "{colors.warning-foreground}"
    rounded: "{rounded.md}"
  button-info:
    backgroundColor: "{colors.info}"
    textColor: "{colors.info-foreground}"
    rounded: "{rounded.md}"
  input-filter:
    backgroundColor: "{colors.card}"
    textColor: "{colors.foreground}"
    rounded: "{rounded.md}"
    height: 36px
  table-header:
    backgroundColor: "{colors.muted}"
    textColor: "{colors.muted-foreground}"
    typography: "{typography.table-header}"
  status-badge-neutral:
    backgroundColor: "{colors.muted}"
    textColor: "{colors.muted-foreground}"
    typography: "{typography.status-badge}"
    rounded: "{rounded.full}"
  sidebar:
    backgroundColor: "{colors.sidebar}"
    textColor: "{colors.sidebar-foreground}"
    width: 256px
  sidebar-item-active:
    backgroundColor: "{colors.sidebar}"
    textColor: "{colors.sidebar-accent}"
---

# HRIS Frontend Design System

> **Status dokumen:** versi pertama, dibuat 2026-10-14 dari inventaris kode
> `apps/web` pada `main` @ `1b4bbcff`. Format mengikuti spesifikasi
> [DESIGN.md](https://github.com/google-labs-code/design.md) (Google Labs,
> status *alpha*): YAML front matter = token yang bisa dibaca mesin, body
> markdown = aturan dan alasan untuk manusia dan agent AI.
>
> **Otoritas nilai:** `apps/web/src/styles.css` tetap satu-satunya sumber nilai
> warna layar. YAML di atas adalah *mirror*. Bila keduanya berbeda,
> `styles.css` yang benar, dan DESIGN.md wajib disinkronkan di PR yang sama.
>
> **Status enforcement:** hanya aturan bertanda **[GATED]** yang dicek mesin
> saat ini (`src/test/arch/palette.arch.test.ts`). Aturan lain ditegakkan lewat
> code review (`frontend-code-review`). Versi machine-readable setiap aturan
> ada di `docs/design.rules.json` (ID, severity, scope, enforcement), dibaca
> secara typed lewat `.design-config.ts` untuk tooling ke depan. Keberadaan
> file itu **bukan** berarti aturan sudah divalidasi otomatis — cek field
> `enforcement` (`gated` vs `review`).

Setiap aturan punya ID stabil (`DS-xxx`) supaya bisa dirujuk di review, spec,
dan nanti di `design.rules.json`. Kata **WAJIB / DILARANG** bersifat blocking
di code review; **SEBAIKNYA** bersifat advisory.

## Overview

HRIS adalah sistem informasi SDM (lihat `docs/product-context.md`).
UI-nya alat kerja harian untuk data karyawan, akses, pengaturan, dan master
data — bukan landing page. Karakter visualnya:

- **Biru operasional** — palet lima warna biru (`#19293B` `#253E51` `#416E8B`
  `#6F9FBC` `#CBDAE6`), status tetap memakai hijau/amber/merah semantik.
- **Padat informasi** — tabel dan form compact; tipografi kecil-tebal untuk
  label, angka tabular untuk nilai.
- **Flat dengan border jelas** — hierarki dibentuk border dan surface, bukan
  bayangan dekoratif.
- **Mobile-first, full-width** — konten utama mengisi lebar tersedia.
- **shadcn/ui sebagai satu-satunya layer komponen** — semua kontrol interaktif
  berasal dari `apps/web/src/components/ui/` (Radix UI + Tailwind v4 + cva).
- **Screen patterns adapted from SAP Fiori** — page types, action placement,
  messages, and wording follow [Screen Patterns](#screen-patterns). HRIS
  keeps its own font, palette, and components. Skill: `frontend-design`.

DILARANG menulis nama deployment/organisasi sebagai identitas produk di UI, token, atau nama komponen.

## Colors

### Token semantik (light theme — diimplementasikan)

Komponen hanya boleh memakai utility semantik di bawah, yang dipetakan lewat
`@theme inline` di `styles.css`.

| Peran | Utility | Nilai light |
| --- | --- | --- |
| Canvas | `bg-background`, `text-foreground` | `#F5F8FA` / `#19293B` |
| Card / panel | `bg-card`, `text-card-foreground` | `#FFFFFF` / `#19293B` |
| Popover / menu | `bg-popover`, `text-popover-foreground` | `#FFFFFF` / `#19293B` |
| Aksi utama | `bg-primary`, `text-primary`, `text-primary-foreground` | `#416E8B` / `#FFFFFF` |
| Surface halus | `bg-muted`, `bg-secondary`, `bg-accent` | `#E8F0F5`, `#CBDAE6`, `#CBDAE6` |
| Teks sekunder | `text-muted-foreground` | `#526B7C` |
| Border / input / focus | `border-border`, `border-input`, `ring-ring` | `#CBDAE6`, `#B8CCD9`, `#6F9FBC` |
| Sidebar | `bg-sidebar`, `text-sidebar-foreground`, `text-sidebar-accent` | `#19293B`, `#EDF4F8`, `#6F9FBC` |
| Sukses | `bg-success`, `text-success`, `border-success/25` | `#167249` |
| Peringatan | `bg-warning`, `text-warning`, `border-warning/25` | `#8A5900` |
| Informasi | `bg-info`, `text-info`, `border-info/25` | `#416E8B` |
| Bahaya | `bg-destructive`, `text-destructive`, `border-destructive/25` | `#C0392B` |

Kontras (WCAG 2.x, dihitung 2026-10-14): semua pasangan teks/surface di atas
≥ 4.5:1 (terendah `muted-foreground` di atas `muted` = 4.85:1).

### Aturan warna

- **DS-C01 [GATED]** DILARANG palet bernama Tailwind (`slate-*`, `zinc-*`,
  `gray-*`, `blue-*`, `emerald-*`, `amber-*`, `red-*`, dst.) di UI layar.
- **DS-C02** DILARANG literal hex/`rgb()`/`rgba()`/`hsl()` di komponen,
  termasuk di `style={{}}` dan arbitrary value (`bg-[#…]`). Warna baru →
  tambah token di `styles.css` dulu.
- **DS-C03 [GATED]** DILARANG identitas lama `gold`, `gold-soft`, Zinc.
- **DS-C04 [GATED]** Surface solid semantik dipasangkan dengan foreground
  miliknya sendiri: `bg-success` ↔ `text-success-foreground`, bukan
  `text-primary-foreground`.
- **DS-C05** Makna status menang atas warna brand: sukses tetap hijau,
  peringatan amber, bahaya merah — lewat token semantik.
- **DS-C06** SEBAIKNYA hindari `bg-white`/`text-white`/`bg-black`; pakai
  `bg-card`, `text-primary-foreground`, dsb. Ini juga syarat dark mode
  (lihat [Theming](#theming-light--dark-mode)).
- **DS-C07** Varian transparan memakai modifier opacity token
  (`bg-primary/10`, `border-info/25`), bukan warna baru.
- **DS-C08** A semantic color carries one meaning. Map the states: negative
  → `destructive`, critical → `warning`, positive → `success`, information →
  `info`, neutral → `border-border bg-muted text-muted-foreground`. One state
  per element. Never use a status color as decoration.

## Typography

**Poppins adalah satu-satunya font.** `font-sans` dan `font-mono` sama-sama
Poppins; `font-mono` berarti *angka tabular* (`tnum`), bukan monospace.

| Pemakaian | Class |
| --- | --- |
| Judul halaman | `text-2xl font-bold tracking-tight` |
| Judul dialog | `text-base font-bold text-foreground` |
| Body / teks sekunder | `text-sm` / `text-sm text-muted-foreground` |
| Sel utama tabel | `text-sm font-bold text-foreground` |
| Metadata tabel | `text-[9px] text-muted-foreground` |
| Label form | `text-[10px] font-extrabold uppercase text-muted-foreground` |
| Label KPI | `text-[10px] font-black uppercase tracking-widest` |
| Nilai KPI | `text-2xl font-bold tabular-nums text-foreground` |
| Badge status | `text-[9px] font-black uppercase tracking-widest` |
| Header tabel | `text-[9px] uppercase` |
| Angka / kode / uang | `font-mono tabular-nums` |

- **DS-T01 [GATED]** DILARANG font lain (Geist Mono, Inter, monospace
  sistem). Kontrak dicek di `palette.arch.test.ts`.
- **DS-T02** Angka yang dibandingkan per kolom (qty, harga, total) WAJIB
  `tabular-nums` dan rata kanan di tabel.
- **DS-T03** Teks UI berbahasa Indonesia; tanggal diformat dengan
  `date-fns` locale `id`.

## Layout

Skala spacing mengikuti Tailwind (kelipatan 4px).

- **App shell:** `flex h-screen w-full overflow-hidden bg-background`.
  Sidebar desktop `hidden w-64 shrink-0 lg:block`; main
  `flex-1 overflow-auto p-4 md:p-6`.
- **Root halaman:** `flex w-full flex-col gap-5` (atau `gap-6`).
- **Filter row:** `flex flex-col gap-4 rounded-md border border-border
  bg-muted/50 p-4 md:flex-row md:items-center md:justify-between`; kiri =
  search + filter, kanan = bulk action. Tombol reset hanya
  muncul saat filter aktif. Kontrol filter `h-9 text-xs bg-card`.
  Place the create action in the page header, beside the title, with or
  without the
  [category and status tab pattern](#list-header-with-category-and-status-tabs)
  (DS-F02).

Aturan:

- **DS-L01** DILARANG `max-w-* mx-auto` pada konten halaman utama. Lebar
  terbatas hanya untuk dialog, sheet, popover, dan form di dalamnya.
- **DS-L02** Mobile-first: tulis style dasar untuk layar kecil, lalu tambahkan
  override `sm` → `md` → `lg` → `xl`. Breakpoint sidebar desktop = `lg`.
- **DS-L03** Sidebar mobile WAJIB memakai shadcn `Sheet` dengan `SheetTitle`
  `sr-only` — bukan drawer buatan sendiri.
- **DS-L04** Elemen topbar yang tidak esensial disembunyikan di layar kecil.
- **DS-L05** Tidak boleh ada horizontal scroll pada level halaman; tabel lebar
  di-scroll di dalam containernya sendiri.
- **DS-L06** Grup sidebar mengikuti urutan alur kerja: Dashboard (tanpa
  label) → grup fitur menurut alur kerja → Administrasi. Menu baru masuk ke grup langkah alur
  kerjanya. Halaman akun sendiri (Profil Saya, Daftar Alamat) ada di menu
  profil (avatar sidebar dan topbar), bukan di grup sidebar. Daftar
  referensi yang dipakai lintas alur masuk `Data master`. Maksimal satu
  level cabang di bawah label grup. Label grup memakai nama yang dikenal
  user, bukan label abstrak seperti "Core" atau "System". Sumber: `apps/web/src/components/layout/sidebar.config.ts`;
  urutan grup dan batas kedalaman dicek di
  `apps/web/src/test/layout/sidebar.permissions.test.ts`.
- **DS-L07** Responsive behavior uses the Tailwind breakpoints: base below
  768px, `md` from 768px, `lg` from 1024px, `xl` from 1280px. Form columns:
  1 at base, up to 2 from `md`, up to 3 from `lg`. A form dialog SHOULD be
  full screen below `sm` (640px). Page padding belongs to the app shell
  (`p-4 md:p-6`), not to a feature. The Fiori sizes (S, M, L, XL) are a
  reference only; these breakpoints win. **HRIS** (user decision 2026-11-30):
  a filter dialog may show its filters in two columns by the width of its
  own body (container query `@md`, 28rem), so a narrow pane also gets two
  columns; one column stays on a phone.

## Elevation & Depth

- **DS-E01** Default flat: hierarki = `border border-border` + perbedaan
  surface (`bg-background` → `bg-card` → `bg-muted`).
- **DS-E02** Bayangan hanya `shadow-card` (card yang perlu terangkat) atau
  `shadow-elevated` (overlay). DILARANG `shadow-[…]` dengan warna literal.
  Pengecualian tunggal: indikator item aktif sidebar
  `shadow-[inset_2px_0_0_var(--sidebar-accent)]` (memakai variabel token).
- **DS-E03** Layer z-index mengikuti primitive shadcn (overlay Radix, toaster
  `z-[100]`). Jangan menaikkan z-index manual untuk "memenangkan" dialog.
- **DS-E04** Elevation follows the container type. Page content and tables
  are flat (DS-E01). A card that must lift may use `shadow-card` (DS-E02).
  Menus, popovers, toasts, dialogs, and sheets take the shadow of their
  primitive. Feature code never adds another shadow to lift an element.

## Shapes

| Elemen | Radius |
| --- | --- |
| Card, panel, input, button, popover | `rounded-md` (6px, `--radius`) |
| Icon button | `size-8 rounded-md` |
| Status pill / badge | `rounded-full px-2 py-0.5` |

- **DS-S01** Radius berasal dari `--radius` (`rounded-sm|md|lg`); DILARANG
  `rounded-[…]` arbitrary.

## Components

### Inventaris layer shadcn (`apps/web/src/components/ui/`)

| Kebutuhan | Pakai |
| --- | --- |
| Tombol / link aksi | `Button` (`variant`: default, destructive, outline, secondary, ghost, link, success, info, warning; `size`: xs, sm, default, lg, icon) |
| Input teks / angka | `Input`, `InputGroup`; dalam form: `InputForm` (`form/input.tsx`) |
| Textarea | `Textarea`; dalam form: `TextareaForm` (`form/text.area.tsx`) |
| Select tunggal | `Select`; dalam form: `SelectForm`; filter: `SelectFilter` (`form/select.tsx`) |
| Multi select | `MultiSelectForm` (`form/multi.select.tsx`) |
| Combobox / search + create | `Command` + `Popover`; `EnhancedCreatableCombobox` (`form/createable.combobox.tsx`) |
| Tanggal / rentang tanggal | `DatePickerForm`, `DateRangePickerFilter` (`form/date-picker.tsx`) — `Calendar` + `Popover` |
| Bulan / rentang bulan | `MonthPicker`, `MonthRangePicker` |
| Checkbox | `Checkbox`; dalam form: `CheckboxForm` |
| Radio group | `RadioGroup` and `RadioGroupItem` (`radio-group.tsx`) |
| Toggle on/off | `Switch` |
| Satu pilihan bergaya tombol, boleh dikosongkan | `ToggleGroup` (`toggle-group.tsx`, `type="single"`) |
| Slider / range | `Slider`; dalam form: `SliderForm`, `RangeSliderForm` |
| Dialog / modal | `Dialog`; konfirmasi: `ConfirmDialog` (`dialog/dialog.confirm.tsx`); alert: `DialogAlert` |
| Panel samping / drawer | `Sheet` |
| Menu aksi | `DropdownMenu` |
| Tooltip | `Tooltip` |
| Tabs | `Tabs` |
| Expand/collapse | `Collapsible` |
| Progress | `Progress` |
| Area scroll terbatas | `ScrollArea` |
| Notifikasi | `toast()` dari `sonner` (wrapper `Toaster` di `sonner.tsx`) |
| Tabel data | `DataTable` (`table/data.tsx`) + `SortableHeader`; tabel statis kecil: `Table*` (`table.tsx`) |
| Status | `StatusPill`, `Badge` |
| Info / KPI | `Card`, `InfoCard`, `InfoTile`, `InfoField` |
| Loading | `Skeleton`, `TableSkeleton` (`usage/table.skeleton.tsx`) |
| Lainnya | `Alert`, `Avatar`, `Kbd`, `Label`, `Separator`, `Progress`, `ComingSoon` |
| Form wrapper | `Form` (`form/main.tsx`) dengan `methods={form}` (react-hook-form) |

### Larangan UI native browser (STRICT)

Native UI browser tampil berbeda di tiap browser/OS, tidak mengikuti token,
tidak bisa di-theme (dark mode), dan sulit dikontrol aksesibilitasnya. Karena
itu:

- **DS-N01** DILARANG merender kontrol native browser di `src/features/**`
  dan `src/app/**`. Elemen HTML interaktif mentah hanya boleh muncul **di
  dalam** primitive `src/components/ui/**`.
- **DS-N02** Peta pengganti wajib:

| DILARANG (native) | WAJIB (shadcn) |
| --- | --- |
| `<select>`, `<option>`, `<datalist>` | `Select` / `SelectForm` / `SelectFilter`; pencarian → `Command` + `Popover` |
| `<input type="date\|month\|week\|datetime-local\|time">` | `DatePickerForm`, `DateRangePickerFilter`, `MonthPicker`, `MonthRangePicker` (time: lihat DS-N04) |
| `<input type="checkbox">` | `Checkbox` / `CheckboxForm`; toggle → `Switch` |
| `<input type="radio">` | `RadioGroup` shadcn |
| `<input type="range">` | `Slider` / `SliderForm` / `RangeSliderForm` |
| `<input type="color">` | Tidak ada use case; ajukan dulu (DS-N04) |
| `<button>` mentah | `Button` dengan `variant`/`size`; kartu yang bisa diklik → `Button variant="ghost"` atau `asChild` |
| `<input>`, `<textarea>` mentah | `Input` / `InputForm`, `Textarea` / `TextareaForm` |
| `<dialog>`, `window.alert()`, `window.confirm()`, `window.prompt()` | `Dialog`, `ConfirmDialog`, `DialogAlert`, `Sheet`; pesan singkat → `toast()` |
| `<details>` / `<summary>` | `Collapsible` |
| `<progress>`, `<meter>` | `Progress` |
| Atribut `title="…"` sebagai tooltip | `Tooltip`; nama aksesibel → `aria-label` |
| `<table>` mentah | `DataTable` atau `Table*` |
| Bubble validasi browser (`required`, `pattern`, `min`, `max` tanpa pesan form) | Validasi Zod + react-hook-form, pesan via `text-destructive`; `<form noValidate>` |
| Context menu browser yang dibajak manual | `DropdownMenu` (atau shadcn `ContextMenu`, lewat DS-N04) |

- **DS-N03 — Pengecualian file input.** Browser tidak punya alternatif untuk
  dialog pemilih file OS, jadi `<input type="file">` boleh ada **hanya** jika
  disembunyikan (`className="hidden"` atau `sr-only`) dan dipicu lewat
  `Button`/`Label` shadcn atau dropzone yang dibangun dari primitive shadcn.
  Tombol "Choose file" bawaan browser DILARANG tampil.
- **DS-N04 — Komponen belum ada? Tetap shadcn.** Urutan wajib:
  1. Cek inventaris di atas — mungkin sudah ada wrapper.
  2. Cek registry resmi shadcn/ui (mis. `radio-group`, `alert-dialog`,
     `toggle-group`, `accordion`, `context-menu`, `hover-card`, `breadcrumb`,
     `pagination`, `drawer`, `input-otp`). Tambahkan ke
     `apps/web/src/components/ui/<nama>.tsx` dengan dependensi Radix-nya,
     lalu sesuaikan ke token proyek (tanpa hex, `rounded-md`, Poppins).
     Repo belum punya `components.json`; bila CLI `bunx shadcn@latest add`
     belum bisa dipakai, salin source resmi secara manual.
  3. Bila registry tidak punya, **komposisikan** dari primitive shadcn yang
     ada (`Popover`, `Command`, `Dialog`, `Button`, `Input`, …) sebagai
     komponen baru di `components/ui/` — bukan di dalam feature.
  4. DILARANG UI kit pihak ketiga lain (MUI, Ant Design, Chakra, Mantine,
     `react-select`, `react-datepicker`, dll.) dan DILARANG fallback ke
     native.
- **DS-N05** Primitive baru di `components/ui/` WAJIB: memakai token
  semantik saja, mendukung keyboard + focus ring (`focus-visible:ring-*`),
  meneruskan `className` via `cn()`, dan tidak memuat logika bisnis.

### Pola kanonis

**Sidebar** — container `bg-sidebar text-sidebar-foreground`; item idle
`text-sidebar-foreground/65 hover:bg-sidebar-foreground/[0.04]`; item aktif
`bg-sidebar-accent/15 text-sidebar-accent
shadow-[inset_2px_0_0_var(--sidebar-accent)]`.

**Card & KPI** — `Card` dengan `rounded-md border border-border`, `p-4`–`p-6`.
Ikon KPI di surface `bg-primary/10 text-primary ring-primary/20` (atau
padanan status). Hint KPI `text-[10px] text-muted-foreground`.

**Data table** — `DataTable`; setiap sel header dan body WAJIB punya border
baris dan kolom. Header sticky `bg-muted`, `text-[9px] uppercase
text-muted-foreground`. Kolom sortable memakai `SortableHeader`.

#### List header with category and status tabs

Use this pattern when one operational list has both a category and a lifecycle
status. Show only the groups the feature needs. Keep search and other filters
in the filter row below the tabs. The example uses a target domain (pattern).

```text
Pengajuan Cuti                                     [+ Ajukan Cuti]
Kelola pengajuan cuti dan pantau persetujuannya.

Jenis      [ Tahunan | Sakit | Khusus ]
Draf | Menunggu Persetujuan | Disetujui | Ditolak | Dibatalkan | Semua
────
[ Cari karyawan ] [ Periode ] [ Filter (2) ] [ Reset ]
List content
```

| Part | Treatment |
| --- | --- |
| Title and description | Use natural casing and `text-2xl font-bold tracking-tight text-primary` on the `h1`. Use `text-sm text-muted-foreground` for a short task description. Keep the inherited Poppins font. |
| Primary action | Place one primary action beside the title on desktop. Move it below the description on narrow screens. Keep the feature's existing permission checks. |
| Category | Add a visible label. Use a compact group with `bg-card` and `border-border`. Pair the active `bg-primary` with `text-primary-foreground`. |
| Lifecycle status | Use a separate flat tab row. Mark the active status with `text-primary` and a primary underline. Use semantic status colors for badges in the list. |

Compose the groups with `Tabs`, `TabsList`, and `TabsTrigger`. Give each group
its own accessible name. Preserve keyboard navigation and visible focus.
Allow each tab row to scroll within its own container. Keep the page full width
and prevent horizontal page overflow (DS-L01, DS-L02, DS-L05, DS-A02).

Keep category and status in the URL. Keep permission and data logic in the
feature. For new screens, keep the header usable during a filter change.
Show loading in the list region while the new result arrives.

Before review, check both groups at desktop width and at 390px. Check selection
with the keyboard and browser Back. Simulate a slow response to check that the
header stays visible and the list does not show rows under the wrong filter.

**Status badge**

```tsx
<span className={cn(
    "rounded-full border px-2 py-0.5 text-[9px] font-black uppercase tracking-widest",
    status === "PAID" && "border-success/25 bg-success/10 text-success",
    status === "OVERDUE" && "border-destructive/25 bg-destructive/10 text-destructive",
    status === "PENDING" && "border-warning/25 bg-warning/10 text-warning",
    status === "DRAFT" && "border-border bg-muted text-muted-foreground",
)}>
    {status}
</span>
```

**Header dialog**

```tsx
<DialogHeader className="flex flex-row items-center gap-3">
    <div className="rounded-md bg-primary/10 p-2.5">
        <Icon className="size-5 text-primary" />
    </div>
    <div>
        <DialogTitle className="text-base font-bold text-foreground">Tambah Data</DialogTitle>
        <p className="text-[11px] text-muted-foreground">Lengkapi informasi berikut</p>
    </div>
</DialogHeader>
```

**Form** — selalu `<Form methods={form}>`; field memakai wrapper `*Form`
(`InputForm`, `SelectForm`, `DatePickerForm`, …). Error: `text-destructive` +
`border-destructive`. Aksi:

| Aksi | Varian `Button` |
| --- | --- |
| CTA utama | `default` (`bg-primary`) |
| Simpan | `success` |
| Edit / info | `outline` + `border-info/25 text-info hover:bg-info/10` |
| Hapus | `destructive` (selalu lewat `ConfirmDialog`) |

Varian `teal` dan `rose` di `button.tsx` adalah alias legacy (= `success` /
`destructive`); DILARANG dipakai di kode baru.

**State wajib** — setiap view data menangani: loading (`Skeleton` /
`TableSkeleton`), kosong (pesan + aksi bila relevan), error (`Alert` atau
`toast` destructive), dan disabled saat mutation pending.

## Screen Patterns

Page types, action placement, messages, and wording, adapted from the SAP Fiori
for Web design guidelines (v1.154) to this stack. The skill `frontend-design`
explains how to apply these rules and holds the detail tables. **MUST** and
**MUST NOT** block a code review, like WAJIB and DILARANG. **SHOULD** is
advisory, like SEBAIKNYA. A paragraph marked **HRIS** is a project decision that
replaces the Fiori rule.

The rules apply to new screens and to screens a change touches. An older
screen that differs is a Known Deviation.

### Floorplans

- **DS-F01** Every screen MUST name one floorplan: list report, worklist,
  object page, wizard, overview page, or initial page. Record it in the module
  `ui.md` or in the plan. A Fast-tier change has neither; it states the
  floorplan in its change report.
- **DS-F02** A list report MUST show, top to bottom: the title, optional tabs,
  the filter row, the table. Its primary action, when the user has one, sits
  beside the title, not in the filter row. A worklist MUST NOT have a filter
  row; it uses tabs with counts.
- **DS-F03** An object page MUST keep one layout for display, edit, and create.
  Its header shows the object name or code and the status. A key-fact group
  shows at most 5 label and value pairs.
- **DS-F04** Create and edit that is not a wizard (DS-F05) MUST use a side
  panel (`Sheet`, from the right) when the form has 8 fields or fewer, one
  group, and no line items or sub-objects. Otherwise use an object page. A
  `Dialog` is for decisions and confirmations, not for create or edit forms.
  **HRIS** (user decision 2026-11-28): this replaces the Fiori dialog for small
  create and edit forms. **HRIS** (user decision 2026-11-30): a side panel may
  also hold one fixed list of fields with no add or remove.
- **DS-F05** A wizard MUST have 3 to 8 steps and end with a read-only summary.
  The user submits only from the summary. A wizard that belongs to the list
  that opens it runs in a side panel (`Sheet`); a stand-alone wizard is a page.
- **DS-F06** Every page MUST have one `h1`. Keep the title, status, and page
  actions visible during scroll. A list report may scroll its header with the
  page when the screen design calls for it.

### Lists and tables

- **DS-G01** A filter change MUST apply at once. Search, filters, tab, and
  sort live in the URL; the `paged` mode also keeps `page` and `take` there
  (FD04). The reset action shows only while a filter is active. **HRIS** (user
  decision 2026-11-30): a list may group its filters in a filter dialog behind
  one "Filter" button with the active count. The dialog edits a draft and
  applies it on "Terapkan"; "Reset Semua" and "Batal" sit beside it. The search
  box stays in the filter row and applies at once.
- **DS-G02** The identifier MUST be the first data column, in bold, after the
  selection column when the table has one. The user cannot hide it.
- **DS-G03** Text, codes, and status MUST align left. Numbers and amounts align
  right (DS-T02). A header aligns like its cells.
- **DS-G04** Keep the action column last. Default to one `DropdownMenu` for
  multiple actions on a list report row. Put the main action first in the menu.
  Use a direct button when the view offers one row action or the task needs
  one-click access.
  A row MUST show at most two action buttons. Put any remaining actions in the
  menu. Place destructive menu actions at the bottom with a separator when
  other actions are present. Confirm a row delete. Hide actions the user cannot use.
- **DS-G05** A row checkbox MUST NOT be disabled. Disable a bulk action when no
  selected row qualifies. A partial run MUST warn first with the counts.
- **DS-G06** Each empty case MUST have its own text: no object yet, no search
  or filter result, load failed, filter required. MUST NOT show a generic
  "Tidak ada data".

### Objects and forms

- **DS-O01** Labels MUST sit above their fields. The form wrapper renders the
  required mark; never type an asterisk. Use one column on a phone and in a
  side panel.
- **DS-O02** Choose the control by option count: radio group up to 8 visible
  options, select for 2 to 12, combobox for 13 to about 200, combobox with
  server search above that. A switch applies at once to one setting or object.
  A checkbox saves with the form. For a bulk boolean change, use a select in a
  side panel. Show the affected count. Preselect "Pertahankan Nilai" for mixed values.
- **DS-O03** Hide a control the user can never use. Show a value that is never
  editable as plain text. Disable a control only when the way to enable it is
  obvious.
- **DS-O04** The whole form MUST validate on save. A field message sits at the
  field and says how to fix the value. MUST NOT disable the save action because
  the form is invalid; disable it only while required data loads or the
  mutation is pending.
- **DS-O05** A long page form in edit or create mode MUST warn before "Batal"
  or in-app navigation drops unsaved changes. A side-panel form with changed
  data MUST ask before it closes ("Batal", Esc, a click outside, or in-app
  navigation): "Buang perubahan?" with "Buang" and "Batal". Skip the warning
  when nothing changed. Build the guard with the `useBlocker` recipe of
  `frontend-forms`; the side-panel guard is `usePanelGuard` (user decision 2026-11-28).
- **DS-O06** Deleting a saved object MUST go through `ConfirmDialog` and name
  the object type and its code, or the count for several. MUST NOT promise an
  undo.

### Actions

- **DS-B01** A page MUST have at most one primary action, counted across header
  and footer. A dialog has at most one. **HRIS:** the save action uses the
  `success` variant and counts as that primary action.
- **DS-B02** Finishing actions (save, create, cancel) MUST sit in the footer of
  the page or dialog. Other page actions sit in the header at the right. Table
  actions sit in one toolbar above the column headings. Put the title and counts
  on the left. Keep result and selection counts distinct. Put actions for
  selected rows next to the selection count. Group reload, column settings,
  export, and overflow on the right of the active list, in that order.
  Follow DS-B06 in Trash. Separate permanent cleanup with a divider when it shares
  the toolbar with other actions.
  **HRIS** (user decision 2026-11-30): "CSV" and "Print PDF" are direct buttons
  in that export place and report all filtered rows. With selected rows, the
  same buttons read "CSV (<n>)" and "Print PDF (<n>)" and report only the
  selected rows; export lives in one place. One selection menu "Aksi" beside the
  count holds the bulk actions only. "Lainnya" holds the other data actions
  (import, sync).
  A report uses the visible table columns, in table order; a CSV that must
  import again also keeps its required import columns.
  Row actions sit in the row.
- **DS-B03** A semantic button variant (`success`, `destructive`, `warning`)
  MUST carry its meaning only. A decision pair such as "Setujui" / "Tolak" has
  no other primary action beside it.
- **DS-B04** When space runs out, secondary actions SHOULD move into a menu
  named "Lainnya" from the right. Keep available create, add, delete, and main
  actions visible in page and table toolbars. Follow DS-B06 in Trash.
- **DS-B05** An icon-only button SHOULD serve only an action every user knows.
  It always has an `aria-label` and a `Tooltip` (DS-A03).
- **DS-B06** A Trash view MUST limit data actions to deleted records.
  Hide create, import, sync, export, print, column settings, and routine reload.
  Keep search, filters, view navigation, and a retry action on load failure.
  Show "Kosongkan Sampah" on the right with the list controls when cleanup is supported and permitted.
  Confirm the full scope of permanent cleanup, including records outside the filter when applicable.
  Show permitted "Pulihkan" and "Hapus Permanen" actions per row where supported.
  Enable row selection only when the user can run a supported bulk Trash action.
  Clear selection when the user switches views.
  Keep Trash row actions visible regardless of saved column preferences for the active list.

### Messages and states

- **DS-M01** Choose the channel by the situation: success with no reply
  needed → toast; field problem → at the field; page or section status →
  `Alert`; decision or acknowledgment → dialog. **HRIS:** an error that belongs
  to no field and needs no decision may use the `errorAtom` toast.
- **DS-M02** MUST NOT confirm success with a dialog. Exception: a dialog that
  shows a value the user must copy once, such as a new API key. MUST NOT use a
  toast for a warning or a decision.
- **DS-M03** Confirm only an action that destroys saved data, cannot be undone,
  or loses unsaved work. MUST NOT confirm a routine, reversible action.
- **DS-M04** A busy state MUST cover only the region that waits. Show one busy
  state per region. Never block the app shell for a page load.
- **DS-M05** An operation that can run longer than 10 seconds SHOULD show
  progress and a way to leave. Run it in a worker and poll its status.
- **DS-M06** A form field has one validation state at a time. It returns to
  neutral after a valid entry. MUST NOT show a validation state on a read-only
  field or in display mode. A business status and a page message keep their
  semantic color in every mode (DS-C08).
- **DS-M07** A save whose answer was lost MUST show an uncertain outcome, never
  a failure. Keep the dialog or side panel open and its fields read-only. Show a warning
  `Alert` at the top of the body: title "Status penyimpanan belum pasti", body
  "Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk
  memastikan. Data tidak akan tersimpan dua kali.", and "Periksa Data". The
  footer primary becomes "Kirim Ulang". A close asks "Tutup tanpa memastikan
  status?" with the verbs "Tutup" and "Batal". When the save is confirmed but
  the refresh fails, show the success toast, close the dialog or side panel, and show the
  warning `Alert` "<Objek> tersimpan. Data terbaru gagal dimuat." with "Muat
  Ulang" on the screen that stays. Never show an error toast for that refresh.
  Reference: the tracking shipment sheet (FS12).

### Writing

- **DS-W01** Action labels MUST keep one meaning each: Buat (new document or
  process object), Tambah (new master-data record, or an item into a list),
  Simpan (changes to an existing object), Terapkan (settings, or a sub-item
  its parent form saves), Ajukan (approval flow), Hapus (saved object),
  Keluarkan (link or unsaved line), Buang (unsaved changes), Akhiri (end a
  Sesi of another Perangkat), Batal (stop a dialog), Tutup (dismiss a message). The finishing action of a create form
  repeats the create verb of its object ("Tambah" or "Buat"); an edit form
  uses "Simpan". Kirim Ulang (send the same save again after an uncertain
  outcome, DS-M07). **HRIS:** the split of "Buat" and "Tambah" follows the
  existing screens.
- **DS-W02** Titles, tabs, menu items (navigation and actions), buttons, field
  labels, and column headers SHOULD use title case. Messages, descriptions,
  placeholders, empty states, and confirmation questions use sentence case.
  An ellipsis marks wait text only.
- **DS-W03** An error message MUST say what happened and what to do. It shows
  no error code or API field name. A success toast SHOULD name the object and
  the result ("Jabatan dibuat") without "berhasil".
- **DS-W04** A confirmation MUST ask the action as a question ("Hapus jabatan
  Kepala HR?") in its title or its description. Its buttons are the action verb
  and "Batal". Exception: a business cancellation uses "Batalkan <objek>" and
  "Kembali". MUST NOT use "Ya", "Tidak", "OK", or "Apakah Anda yakin".
- **DS-W05** An empty state MUST have a headline that names the business
  object, one short description, and an action when the user may act.
- **DS-W06** UI text MUST use Indonesian words. Exception: a loanword in the
  Glossary below (Email, Status, Parameter, Notifikasi, NIK, BPJS). Do: "Kata
  Sandi", "Unggah Foto", label "Email". Don't: "Password", "Upload Foto",
  "Email Address".
- **DS-W07** One business meaning MUST have one name in every label, title,
  toast, and message. Use the Glossary term. Add a new term to the Glossary
  before you use it. Do: "Akun" for the login record, "Pengguna" for the
  profile of the person who uses an Akun ("Profil Pengguna"), "Karyawan" for
  the person employed ("Data Karyawan"). Don't: "User" or "Pegawai" beside
  "Akun", "Pengguna", and "Karyawan". Pengguna is not Karyawan: one is the
  login profile, the other is the HR record.
- **DS-W08** User text MUST NOT show a developer word: ID, UUID, null,
  payload, field, endpoint, token, request, server, an HTTP status code, or an
  API key name. Use the business word. Do: "Isi nama depan atau nama belakang."
  Don't: "Minimal satu field harus diisi", "Data contoh — endpoint backend belum
  tersedia".
- **DS-W09** A message MUST NOT be generic. Each case names the object and the
  action that failed. A fallback for an unknown error names that action and one
  next step. The UI MUST NOT show an API message that is not Indonesian or not
  reviewed. Do: "Alamat tidak dapat disimpan. Coba lagi. Jika tetap gagal,
  hubungi administrator." Don't: "Terjadi kesalahan. Silakan coba lagi.", a raw
  `as_of must be a date YYYY-MM-DD`, "Tidak ada data ditemukan."
- **DS-W10** Write plain standard Indonesian (EYD V, KBBI). One idea per
  sentence: at most 20 words for an instruction and 25 for a description. Use
  the direct form. MUST NOT use "Silakan", "Mohon", slang, or an English verb.
  Do: "Isi email.", "Ubah Alamat". Don't: "Silakan isi email.", "Update Alamat".
  **HRIS:** "Memperbarui data…" stays as wait text for a refresh; it is not an
  edit label.
- **DS-W11** The same event MUST have the same wording on every screen. This
  rule covers titles and success toasts. An error message follows DS-W03 and
  DS-W09: "<Objek> tidak dapat <kata kerja>. <Langkah berikutnya>", for example
  "Jenis kontrak tidak dapat dihapus karena dipakai kontrak. Pilih
  Nonaktifkan." (Source: `docs/modules/organization/README.md` AC23: a contract
  type used by a contract returns 409 on delete, and deactivate succeeds.) The
  title is the action verb plus the object ("Ubah Divisi"). The toast is the
  object plus the verb in the passive form, with no "berhasil" ("Divisi
  diubah"). Pairs: Tambah → "ditambahkan", Buat → "dibuat", Ubah → "diubah",
  Hapus → "dihapus", Unggah → "diunggah", Ajukan → "diajukan", Setujui →
  "disetujui", Tolak → "ditolak", Batalkan → "dibatalkan", Akhiri →
  "diakhiri" (toast "Sesi diakhiri"). The edit verb is
  "Ubah", never "Update" or "Perbarui". Test: take the title, swap its verb
  for the passive form, and you get the toast. Do: title "Hapus Divisi",
  toast "Divisi dihapus". Don't: title "Update Profil" with toast "Profil
  berhasil diperbarui"; title "Hapus Permanen" (no object) with toast "Divisi
  dihapus secara permanen" (a second wording for the same event).

#### Glossary (UI terms)

One term per meaning. Where `docs/product-context.md` → Domain Vocabulary
defines a meaning, this table repeats it and never changes it. A row for a
term that vocabulary does not define yet (Hak Akses, Kata Sandi, Nonaktif,
Unggah, Ubah, Log Aktivitas, Pengaturan, Persetujuan, Kontrak, Cuti, Absensi,
Notifikasi) records the UI label in use; move it to the vocabulary when its
module is designed. A term in "Do not write" violates DS-W07. Add a row when a
module adds a term.

Casing: the table shows the label form (title case, DS-W02). Inside a message
sentence the same term uses sentence case: label "Kata Sandi", message "Kata
sandi saat ini salah."

| Meaning | UI term | Do not write |
| --- | --- | --- |
| Account (login record) | Akun | User, Account |
| User (profile of the person who uses an Akun: name, photo, phone, address, signature; not the HR record) | Pengguna | User |
| Employee | Karyawan | Pegawai, Staf |
| Division (unit in the division tree) | Divisi | Departemen |
| Position (level with a `rank`, can span divisions) | Posisi | Jabatan for a Posisi |
| Role (unique Divisi + Posisi pair that holds permission keys) | Jabatan | Role, Posisi for a Jabatan |
| Company (legal entity, one level of the organization structure; not a tenant) | Perusahaan | Company, Tenant |
| Location (work place of one company) | Lokasi | Location, Cabang |
| Employee type | Tipe Karyawan | Jenis Karyawan |
| Permission key (the access a Jabatan holds) | Hak Akses | Permission, Izin |
| Password | Kata Sandi | Password, Sandi |
| Inactive (active flag off) | Nonaktif | Disabled, Mati |
| Employee status SUSPENDED | Ditangguhkan (employee only) | Nonaktif for an employee |
| Upload | Unggah | Upload |
| Change saved data | Ubah (button); "<Objek> diubah" (toast) | Update, Edit, Perbarui |
| Activity log | Log Aktivitas | Activity Log, Riwayat Aktivitas |
| Settings | Pengaturan | Settings |
| Approval | Persetujuan | Approval |
| Contract / Leave / Attendance | Kontrak / Cuti / Absensi | Contract, Leave |
| Notification | Notifikasi | Notification |
| Weekly plan of a location (grid: employees × days; shifts or WFO/WFA) | Jadwal Mingguan | Roster, Jadwal Toko, Papan |
| Named block of work hours (loanword) | Shift | Giliran, Sif |
| Named weekly work hours that many people share | Pola Kerja | Pola, Template |
| Link from a Pola Kerja to a target for a period | Penetapan Pola | Assignment |
| Unsaved plan, not yet submitted | Konsep | Draft |
| Repeating N-week template that fills Jadwal Mingguan | Siklus | Rotasi, Template Siklus |
| Planned work place of one day: office or anywhere (abbreviations, like NIK) | Tempat Kerja: WFO, WFA | Lokasi Kerja, Work From Home |
| Allowed area of a WFA day (list in Data Master) | Area WFA | Zona WFA |
| Work arrangement of a person (Data Master list; not the day value) | Mode Kerja | Tempat Kerja for a Mode Kerja |
| Session of one signed-in device | Sesi | Session, Login |
| Device that holds a Sesi | Perangkat | Device, Gadget |
| The list of Sesi of an Akun | Perangkat Aktif | Active Devices, Sesi Aktif |
| End a Sesi of another Perangkat | Akhiri Sesi | Logout, Kick, Keluarkan |
| Sign in / sign out of this Perangkat | Masuk / Keluar | Login, Logout |
| One-time link that lets a person set a Kata Sandi | Tautan Akun (generic); Tautan Aktivasi (first Kata Sandi); Tautan Reset Kata Sandi (new Kata Sandi) | Link, Undangan, Token |
| Make the link | Buat Tautan; toast "Tautan dibuat" | Generate, Kirim Undangan |
| Void the live link | Batalkan Tautan; toast "Tautan dibatalkan" | Hapus Tautan, Cabut |
| An Akun whose owner never set a Kata Sandi | Belum Diaktivasi | Belum Aktif, Pending |
| Filter and column that show the state of an Akun | Status Akun | Status for an Akun state (Aktif also names the Karyawan state) |

## Do's and Don'ts

| Do | Don't |
| --- | --- |
| `bg-card text-card-foreground border-border` | `bg-white text-slate-900 border-gray-200` |
| `<Button variant="ghost" size="icon">` | `<button className="p-1 hover:bg-…">` |
| `<SelectFilter …>` | `<select><option>…</option></select>` |
| `<DatePickerForm …>` | `<input type="date">` |
| `<ConfirmDialog …>` sebelum hapus | `if (window.confirm("Hapus?"))` |
| `<Tooltip>` + `aria-label` | `<span title="Detail">` |
| `<Progress value={n}>` | `<progress value={n}>` |
| `<Collapsible>` | `<details><summary>` |
| Input file tersembunyi + `<Button>` pemicu | Tombol "Choose file" bawaan browser |
| Tambah token di `styles.css` lalu pakai utility-nya | `style={{ color: "#416e8b" }}` |
| Konten `w-full` mobile-first | `max-w-5xl mx-auto` di root halaman |
| `font-mono tabular-nums` untuk angka | Font monospace sistem |
| Komponen baru dari registry shadcn ke `components/ui/` | `react-select`, MUI, Ant Design |

## Theming: Light & Dark Mode

> **Status: TARGET — belum diimplementasikan.** UI saat ini light-only, dan
> skill `frontend-ui` masih melarang `.dark`, toggle tema, dan
> `next-themes`. Bagian ini adalah rencana yang sudah dicek kelayakannya,
> bukan izin untuk menulis kode dark mode. Implementasi butuh task terpisah
> yang disetujui, dan skill harus diperbarui di task itu juga.

### Kelayakan (dicek 2026-10-14)

Dark mode **layak** dengan biaya rendah, karena:

- Semua warna komponen sudah lewat CSS variable (`@theme inline` →
  `var(--…)`), dan tidak ada literal hex di `.tsx` di luar print.
- Hanya 4 pemakaian `bg/text/border-white|black` di luar print
  (`login-form.tsx`, `sidebar.tsx`, `sidebar-nav.tsx`, `signature-card.tsx`).
- Hal yang perlu diubah: `Toaster` di `sonner.tsx` di-hardcode
  `theme="light"`; `--canvas-glow` dan `--shadow-*-value` di `styles.css`
  memakai `rgba()` literal (boleh, tapi perlu nilai versi dark); scrollbar dan
  `::selection` sudah memakai token.

### Mekanisme yang direncanakan

1. `styles.css`: tambahkan
   `@custom-variant dark (&:where(.dark, .dark *));` (Tailwind v4) dan blok
   `.dark { … }` yang mendefinisikan ulang **variabel yang sama**. Nama token
   tidak berubah, jadi komponen tidak perlu disentuh.
2. Kelas `.dark` di `<html>`, diset oleh script inline kecil di `<head>`
   (`__root.tsx`) sebelum paint, dari preferensi tersimpan atau
   `prefers-color-scheme` → mencegah flash. Pilihan: `light` | `dark` |
   `system`. `next-themes` tidak diperlukan (aplikasi bukan Next.js).
3. Set `color-scheme: light` / `color-scheme: dark` pada `:root` / `.dark`
   supaya scrollbar dan autofill browser ikut.
4. `Toaster` membaca tema aktif, bukan `theme="light"`.
5. Toggle di topbar/user menu memakai `DropdownMenu` shadcn (bukan native).
6. Print/PDF tetap grayscale terang di kedua tema (DS-P01).

### Usulan token dark (draft)

Diturunkan dari palet biru yang sama. Kontras teks dihitung 2026-10-14; semua
pasangan teks ≥ 4.5:1. Nilai final wajib diverifikasi visual di browser saat
implementasi.

| Token | Light (sekarang) | Dark (usulan) | Catatan kontras |
| --- | --- | --- | --- |
| `--background` | `#F5F8FA` | `#0F1A26` | fg 14.97:1 |
| `--foreground` | `#19293B` | `#E6EEF4` | |
| `--card` / `--popover` | `#FFFFFF` | `#152230` | fg 13.73:1 |
| `--card-foreground` / `--popover-foreground` | `#19293B` | `#E6EEF4` | |
| `--primary` | `#416E8B` | `#6F9FBC` | teks di card 5.65:1 |
| `--primary-foreground` | `#FFFFFF` | `#0F1A26` | 6.15:1 |
| `--secondary` | `#CBDAE6` | `#253E51` | |
| `--secondary-foreground` | `#19293B` | `#E6EEF4` | 9.49:1 |
| `--muted` | `#E8F0F5` | `#1C2D3D` | |
| `--muted-foreground` | `#526B7C` | `#9FB4C4` | di card 7.52:1, di muted 6.57:1 |
| `--accent` | `#CBDAE6` | `#253E51` | |
| `--accent-foreground` | `#253E51` | `#CBDAE6` | 7.80:1 |
| `--destructive` | `#C0392B` | `#F07167` | teks di card 5.57:1 |
| `--destructive-foreground` | `#FFFFFF` | `#0F1A26` | 6.07:1 |
| `--border` | `#CBDAE6` | `#2A4255` | dekoratif |
| `--input` | `#B8CCD9` | `#56788F` | di card 3.44:1 (≥ 3:1 WCAG 1.4.11) |
| `--ring` | `#6F9FBC` | `#6F9FBC` | |
| `--sidebar` | `#19293B` | `#0B141E` | |
| `--sidebar-foreground` | `#EDF4F8` | `#EDF4F8` | 16.68:1 |
| `--sidebar-accent` | `#6F9FBC` | `#6F9FBC` | 6.50:1 |
| `--success` | `#167249` | `#4CC38A` | teks di card 7.27:1 |
| `--success-foreground` | `#FFFFFF` | `#0F1A26` | 7.93:1 |
| `--warning` | `#8A5900` | `#E0A83A` | teks di card 7.54:1 |
| `--warning-foreground` | `#FFFFFF` | `#0F1A26` | 8.22:1 |
| `--info` | `#416E8B` | `#8DB8D3` | teks di card 7.62:1 |
| `--info-foreground` | `#FFFFFF` | `#0F1A26` | 8.30:1 |

Di dark mode, foreground surface solid (`*-foreground`) berubah dari putih
ke gelap. Karena itu DS-C04 dan DS-C06 penting: kode yang memakai
`text-white` di atas `bg-primary` akan rusak, sedangkan
`text-primary-foreground` otomatis benar.

### Syarat sebelum dark mode dianggap selesai

- [ ] Skill `frontend-ui` dan bagian "Light-only UI" diperbarui.
- [ ] `palette.arch.test.ts` mengecek kedua blok token.
- [ ] 4 pemakaian `white/black` dimigrasikan ke token.
- [ ] Bukti visual browser (screenshot light + dark) untuk shell, tabel,
  form, dialog, toast, dan sidebar.
- [ ] Tidak ada flash tema saat SSR/hydration.

## Fiori Visual Alignment (target)

> **Status: TARGET — not implemented.** These items need changes to
> `styles.css` and to shared primitives. They are not rules yet and have no
> `DS-xxx` id. A separate, approved `feature/` task makes them binding; it
> updates this file, `design.rules.json`, `frontend-ui`, and `frontend-design`
> in the same PR. Until then, follow the Typography and Layout tables above.
> Do not apply a target in a feature file.

| Item | Target | Today |
| --- | --- | --- |
| Content density | One density per page. Compact controls (32px rows and toolbar controls) on desktop. Touch targets of 44px or more on touch devices. The font size does not change with density. | `Button` `sm` 32px and `default` 40px; `Input` 40px; filter controls 36px; no density rule |
| Minimum text size | No UI text below 12px. 12px only for secondary text: metadata, units, timestamps. | `text-[9px]`, `text-[10px]`, `text-[11px]` in table headers, badges, metadata, and form labels |
| Neutral token | A dedicated `neutral` semantic token pair. | The `muted` pair serves the neutral state (DS-C08) |
| Overlay shadows | Overlay primitives use the shadow tokens (DS-E02). | `Dialog`, `Sheet`, `Popover`, `DropdownMenu` use Tailwind `shadow-md` / `shadow-lg` |

Size of the text change, measured on `main` @ `94d93237`: about 1,200 lines in
more than 250 files under `apps/web/src`. Most are feature files, not shared
primitives.

## Accessibility

- **DS-A01** Kontras teks ≥ 4.5:1 (teks besar ≥ 3:1); boundary kontrol input
  SEBAIKNYA ≥ 3:1.
- **DS-A02** Semua kontrol bisa dioperasikan keyboard dan punya focus ring
  yang terlihat (`focus-visible:ring-*` dari token `ring`/`primary`).
- **DS-A03** Tombol ikon WAJIB punya `aria-label`. Ikon dekoratif
  `aria-hidden`.
- **DS-A04** Dialog/Sheet WAJIB punya `DialogTitle`/`SheetTitle` (boleh
  `sr-only`).
- **DS-A05** Status tidak boleh hanya dibedakan lewat warna — selalu ada teks
  label.

## Print & PDF Exception

- **DS-P01** Keep the print base neutral grayscale. Literal black, white, and slate
  remain allowed in `src/components/ui/print-report.tsx`,
  `src/lib/utils/print-report.ts`, and `@media print` rules.
- Print tables use strong borders, repeating headers, A4 landscape, zebra rows,
  and a three-column signature block.

## Verification Checklist

Untuk setiap perubahan UI di `apps/web`:

- [ ] Hanya token semantik; tidak ada palet bernama, hex, atau Gold/Zinc.
- [ ] Tidak ada kontrol native browser di feature/app (DS-N01–N03).
- [ ] Komponen yang belum ada ditambahkan lewat DS-N04, bukan dibuat ad-hoc.
- [ ] Poppins; angka `tabular-nums`.
- [ ] Tabel ber-border penuh; layout full-width dan mobile-first.
- [ ] Loading, empty, error, dan disabled state ditangani.
- [ ] Screen patterns followed: floorplan, at most one primary action, message
  channel, wording and glossary terms (DS-F, DS-G, DS-O, DS-B, DS-M, DS-W; skill
  `frontend-design`).
- [ ] Komponen ≤ 400 baris (F003, advisory; pakai `frontend-ui` → Splitting a large component).
- [ ] Print base stays neutral grayscale.
- [ ] Dari `apps/web`: `bun run test src/test/arch/palette.arch.test.ts` dan
  `bun run check`.
- [ ] Bukti browser/visual (screenshot mobile + desktop) dicatat di PR/report.

## Known Deviations

Inventaris kode `main` @ `1b4bbcff` (2026-10-14) yang melanggar aturan di atas.
Ini utang lama: jangan ditiru, perbaiki saat file tersebut disentuh, dan
jangan menambah yang baru.

| Aturan | Lokasi |
| --- | --- |
| DS-N02 `<details>` | `features/rbac/position/components/permission-change-summary.tsx` |
| DS-N02 `<button>` mentah | `features/auth/components/login-form.tsx` |
| DS-N02 validasi browser | `Form` (`form/main.tsx`) belum men-set `noValidate`, sementara `InputForm` meneruskan prop `required` ke `<input>` |
| DS-C06 `white/black` | `login-form.tsx`, `sidebar.tsx`, `sidebar-nav.tsx`, `signature-card.tsx` |
| DS-A01 kontras input | `--input` light `#B8CCD9` di card = 1.66:1 (< 3:1) |
| DS-F, DS-G, DS-O, DS-B, DS-M (screen patterns, added 2026-11-11) | Screens built before these rules were not audited. Check a screen against them when a change touches it |
| DS-W03 "berhasil" in success toasts (recount 2026-12-23) | 7 strings: `features/rbac/division/use.division.ts:43`, `:51`; `features/rbac/position/use.position.ts:45`; `features/user/use.user.ts:51`, `:64`, `:87`, `:97`. The "Berhasil memperbarui ..." toasts in `features/me/use.me.ts:28`, `:44`, `features/me/address/use.address.ts:35`, and `features/me/signature/use.signature.ts:22` use a capital "Berhasil" and fall under the same rule |
| DS-W04 confirm label "Ya, <aksi>" (recount 2026-12-23) | No hit: every `confirmLabel` is a verb ("Hapus", "Buang"). "Ya" and "Tidak" remain only as boolean values in a table cell or fact (`features/settings/parameter/parameter-value.ts:167`) |
| DS-W06 English words (added 2026-12-23) | `features/auth/components/login-form.tsx:69` ("Email Address"), `:79`; `features/settings/approval/components/approve-dialog.tsx:24`, `:117`; `features/me/components/index.tsx:278`, `:285`; `features/me/signature/components/signature-card.tsx:99` ("Upload"); `features/me/use.me.ts:44`; `features/me/signature/use.signature.ts:22` |
| DS-W07 "User" and mixed terms (added 2026-12-23) | `features/user/use.user.ts:51`, `:112`; `features/user/components/index.tsx:49`, `:92`; `features/dashboard/components/dashboard-page.tsx:49`, `:57`, `:65`; `components/layout/sidebar.config.ts:72` ("Manajemen User"); "Password" vs "Kata Sandi" across `features/auth`, `features/me`, `features/settings/approval`; "izin" for "Hak Akses": `features/rbac/role/components/permission-scope-panel.tsx:35`, `features/rbac/role/components/permissions-dialog.tsx:77`; English "act-as": `features/me/act-as/components/act-as-target-table.tsx:94` |
| DS-W08 developer words (added 2026-12-23) | `features/user/components/dialogs/edit-profile.tsx:26` ("field"); `components/dashboard/kpi-card.tsx:57` ("endpoint backend"); `packages/shared/src/settings/change.schema.ts:8` |
| DS-W09 generic or unreviewed message (added 2026-12-23) | `lib/utils/error.ts:45`, `:55`; `features/me/components/index.tsx:312`; `features/me/address/components/index.tsx:305`; `components/route-error.tsx:11`, `:19`; `components/providers/error.tsx:31`; `components/table-load-error.tsx:10`; `components/ui/form/createable.combobox.tsx:203`; the raw API message in `components/providers/error.tsx:28` (the title at `:31` is generic too); English API message `apps/api/internal/modules/organization/assignment_handler.go:16` |
| DS-W10 "Silakan", "Update" (added 2026-12-23) | "Silakan": `features/auth/components/login-page.tsx:29`, `:53`; `features/rbac/position/use.position.ts:68`; `components/table-load-error.tsx:10`; the two fallbacks of DS-W09. "Update": `features/user/use.user.ts:64`; `features/me/use.me.ts:28`; `features/me/address/use.address.ts:35` |
| DS-W11 edit verb "Perbarui", title and toast mismatch (added 2026-12-23) | "diperbarui" toasts: `features/organization/use.organization.ts:170`; `features/rbac/role/use.role.ts:48`, `:51`; `features/rbac/position/use.position.ts:45`, `:48`; `features/rbac/division/use.division.ts:51`, `:54`; `features/employee/use.employee-form.ts:63`; `features/user/use.user.ts:64`; `features/me/use.me.ts:28`; `features/me/address/use.address.ts:35`. "Gagal memperbarui" error texts: `features/rbac/role/use.role.ts:51`, `features/rbac/position/use.position.ts:48`, `features/rbac/division/use.division.ts:54`. Title without object: `features/user/use.user.ts:112` ("Hapus Permanen"); title "Ganti Jabatan" with toast "diubah": `features/user/use.user.ts:87` |
| DS-F02 create action in the filter row | List screens that place it there; not audited |
| DS-E02 Tailwind `shadow-md` / `shadow-lg` in overlay primitives | `components/ui/dialog.tsx`, `sheet.tsx`, `popover.tsx`, `dropdown-menu.tsx`, `select.tsx`, `tooltip.tsx` (target: Fiori Visual Alignment) |
| DS-G06 generic "Tidak ada data" (recount 2026-12-23) | `components/ui/table/data-table-grid.tsx:287`. Other "Tidak ada ..." strings name an object and stay |
| DS-O05 no unsaved-change guard | Long page forms built before the rule drop changes silently |
| DS-O02 mass edit in a `Dialog` (rule changed 2026-11-28) | `components/ui/dialog/bulk-others-dialog.tsx` and its callers. Move it to a side panel when touched |
| DS-F04 create or edit in a `Dialog` (rule changed 2026-11-28) | Every create and edit dialog built before 2026-11-28. Move it to a side panel when its file is touched |
| DS-M07 lost answer shown as a failure (added 2026-11-25) | Every write dialog built before 2026-11-25. Adopt DS-M07 and FS12 when such a dialog is touched |

## Change Process

1. Perubahan nilai token: ubah `styles.css` **dan** front matter DESIGN.md di
   PR yang sama; perbarui `palette.arch.test.ts` bila nilai yang dikunci
   berubah.
2. Aturan baru: beri ID `DS-xxx` baru (jangan pakai ulang ID lama), tambahkan
   entri yang sama di `docs/design.rules.json`, dan tulis status [GATED] /
   `"enforcement": "gated"` hanya jika sudah ada test/lint yang menegakkannya.
3. Pengecualian per kasus dicatat di spec/plan fitur beserta alasannya, lalu
   ditambahkan ke tabel Known Deviations.
4. Selaraskan skill `frontend-ui` dan `frontend-design` bila aturan di sini berubah.
