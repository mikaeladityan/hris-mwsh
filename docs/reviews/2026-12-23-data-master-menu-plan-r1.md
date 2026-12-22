# Data Master menu DESIGN+PLAN review, round 1

- Stage: DESIGN+PLAN (Standard tier, one combined review)
- Reviewed commit: `b8fc6ad` (`feature/data-master-menu`)
- Reviewer: Codex CLI, `gpt-6.3-astra`, effort `high` (user choice 2026-12-23), `codex exec -s read-only`
- Author: Claude Code (`claude-opus-5-6`)

## Reply and dispositions

Verdict: REVISE

Summary: [Certain] Rencana melewatkan satu tes yang akan gagal untuk dua submenu baru. Ada juga celah pada perpindahan filter, judul halaman, breadcrumb izin, dan verifikasi QA. Struktur tiga grup dan pembagian delapan daftar konsisten dengan keputusan pengguna.

Findings:
- id: F1
  severity: high
  rule: L060, FQ05
  path: docs/plans/2026-12-23-data-master-menu.md:33
  evidence: `apps/web/src/test/layout/sidebar.redirect-active.test.ts:19-35` memeriksa setiap tujuan sidebar menggunakan nama berkas statis. `/master-data/companies` dan `/master-data/assignment-types` hanya mempunyai berkas `$list.tsx`. Keduanya akan gagal pada `expect(routeFile(url)).toBeDefined()`. T4 menjalankan tes tersebut, tetapi tidak mencantumkannya dalam daftar berkas yang boleh diubah.
  fix: Tambahkan tes tersebut ke T4. Dukung pencocokan rute dinamis dengan validasi nama daftar yang sah. Pertahankan kegagalan untuk URL yang tidak mempunyai rute.
  disposition: accepted: T4 lists the test; N4 says how it resolves a `$list` route.

- id: F2
  severity: medium
  rule: FD04, L268
  path: docs/plans/2026-12-23-data-master-menu.md:32
  evidence: `docs/modules/settings/ui.md:409-410` menetapkan bahwa perpindahan tab menghapus filter sebelumnya. `master-data-list.tsx:32-33` memakai `useDebouncedUrlInput`. `apps/web/src/shared/hooks.ts:20-49` hanya menyinkronkan input ketika nilai URL berubah. Ketik `Jakarta` pada Lokasi, lalu buka Perusahaan sebelum 500 ms. Jika kedua URL belum mempunyai `search`, input lama dapat diterapkan pada Perusahaan. Kedua tab memakai komponen rute `$list` yang sama.
  fix: Tentukan cara membatalkan pencarian tertunda saat daftar berubah. Tambahkan tes perpindahan sebelum 500 ms dan sesudah filter tersimpan. Periksa juga penghapusan `company_id` dan pemulihan `active: true`.
  disposition: accepted: AC61 added; N3 keys the filter row and the table by list.

- id: F3
  severity: medium
  rule: L268
  path: docs/plans/2026-12-23-data-master-menu.md:47
  evidence: N3 menghapus `usePageTitle` dari `ContractTypeList`. Pemindahan rute juga menghilangkan `SettingsShell`, yang memanggil `usePageTitle("Pengaturan")` pada baris 12. `components/providers/page-title.tsx:19-37` menyimpan judul sampai pemanggilan berikutnya. `components/layout/topbar.tsx:63-66` menampilkan nilai tersebut. Tanpa pengganti, pengguna yang berpindah dari Dashboard dapat melihat breadcrumb Dashboard pada Data Master.
  fix: Tetapkan pemilik `usePageTitle` pada header bersama. Tentukan judul sesuai grup aktif dan uji perubahan judul antarsubmenu, termasuk Jenis Kontrak.
  disposition: accepted: the shared header owns `usePageTitle` (N3); T3 tests it.

- id: F4
  severity: medium
  rule: BR38, L268
  path: docs/plans/2026-12-23-data-master-menu.md:48
  evidence: N4 hanya menetapkan perubahan `label` menjadi `Data Master`. `apps/web/src/features/rbac/permission/permission-scopes.ts:25` juga menyimpan `breadcrumb: ["Pengaturan", "Data Master"]`. `features/rbac/role/components/permission-scope-panel.tsx:46-47` menampilkan kedua properti secara terpisah. Perubahan label saja menyisakan jalur lama.
  fix: Tentukan breadcrumb baru dalam N4. Uji label dan breadcrumb yang dirender untuk `master-data:manage`.
  disposition: accepted: N4 names the breadcrumb; T4 tests both.

- id: F5
  severity: medium
  rule: FS01, L230
  path: docs/modules/settings/ui.md:117
  evidence: Baris Screens hanya mensyaratkan `company:access:all` untuk perusahaan baru. Baris Hapus pada `ui.md:430` hanya menyebut `master-data:manage`. Matriks pada baris 490–495 mensyaratkan kedua izin untuk menghapus perusahaan. `master-data-views.tsx:71-72` menerapkan aturan matriks melalui `canRemove: canCreate`.
  fix: Selaraskan Screens dan Elements dengan matriks untuk tindakan Tambah dan Hapus perusahaan. Pertahankan pemeriksaan izin yang sudah berlaku.
  disposition: accepted: Screens and Elements now match the matrix. Behavior is unchanged.

- id: F6
  severity: medium
  rule: L217, L234, L268
  path: docs/plans/2026-12-23-data-master-menu.md:32
  evidence: `apps/web/src/test/settings/master-data-list.test.tsx:204-214` memeriksa ketujuh pilihan lama dan perpindahan daftar. T3 hanya menyebut AC54–AC56. AC54 dan AC55 memeriksa dua grup. AC56 memeriksa tab Lokasi. AC59 hanya memeriksa hasil pencarian Penempatan. Tidak ada pemeriksaan yang disebut untuk urutan ketiga tab Penempatan atau keunikan seluruh delapan daftar menurut BR39.
  fix: Ganti cakupan tes select dengan tes parametrik ketiga grup. Periksa urutan, tujuan, tab pertama, dan keanggotaan setiap daftar tepat satu kali.
  disposition: accepted: parametric group test in T3; AC60 added.

- id: F7
  severity: medium
  rule: L217, AC59
  path: docs/plans/2026-12-23-data-master-menu.md:33
  evidence: `docs/modules/settings/README.md:269` menetapkan component test untuk hasil Cari menu. T4 mencantumkan `navigation-search.test.ts`, yang menguji fungsi katalog, dan `sidebar-nav.test.tsx`, yang merender sidebar. Komponen pencarian berada di `components/layout/menu-search.tsx:19-29,94-107`. Tes komponennya, `src/test/layout/menu-search.test.tsx`, tidak tercantum dalam T4.
  fix: Tambahkan `menu-search.test.tsx` ke T4. Ketik `mode kerja` dengan izin yang sesuai dan periksa hasil Penempatan. Periksa juga bahwa hasil tersebut hilang tanpa izin.
  disposition: accepted: `menu-search.test.tsx` is in T4, with and without the key.

- id: F8
  severity: medium
  rule: L379, L508
  path: docs/plans/2026-12-23-data-master-menu.md:38
  evidence: T9 menerima “an assertion or a screenshot”. `docs/qa/README.md:32-35` mensyaratkan assertion tersimpan untuk setiap klausa Expected sebelum PASS. T10 hanya menyebut judul tes per BR. `docs/qa/README.md:46-56` juga mensyaratkan cakupan AC, lokasi kode, berkas tes, dan pemeriksaan bukti keamanan.
  fix: Sesuaikan Verification T9–T11 dengan syarat PASS tersebut. Gunakan screenshot sebagai bukti pendukung. Cantumkan pemeriksaan cakupan BR dan AC serta status temuan keamanan.
  disposition: accepted: T9–T11 use the PASS conditions of `docs/qa/README.md`.

- id: F9
  severity: low
  rule: DS-F01
  path: docs/modules/organization/ui.md:16
  evidence: Baris keputusan Jenis Kontrak menentukan submenu dan tab. Baris 83–91 menentukan judul, tabel, dan panel. Dokumen dan rencana belum menamai floorplan untuk rute statis ini. `settings/ui.md:26` hanya menamai floorplan `$list`, sedangkan N2 mengecualikan `contract-types` dari `$list`.
  fix: Nyatakan `list report` sebagai floorplan Jenis Kontrak dan rujuk DS-F02.
  disposition: accepted: the floorplan is named.

- id: F10
  severity: low
  rule: -
  path: docs/modules/organization/ui.md:3
  evidence: Pembuka menyatakan “Every item is implemented”. Baris 16 dan 43 menyatakan jalur serta tab Jenis Kontrak masih `planned`.
  fix: Tambahkan pengecualian untuk baris `planned`, seperti pada `docs/modules/settings/ui.md:8-9`.
  disposition: accepted: the opening names the `planned` exception.

- id: F11
  severity: low
  rule: AGENTS.md — Coding guidelines 6
  path: docs/plans/2026-12-23-data-master-menu.md:32
  evidence: T3 mencantumkan `settings/employee-scope.test.tsx` sebagai berkas perubahan. Baris 2–4 berkas tersebut secara eksplisit memisahkan tes Data Master. Baris 84–159 hanya menguji dampak, pencarian target, dan filter versi parameter.
  fix: Keluarkan berkas tersebut dari daftar perubahan T3. Perintah verifikasi seluruh folder Settings tetap menjalankannya.
  disposition: accepted: the file left T3.

- id: F12
  severity: low
  rule: L227, docs/conventions/discovery.md §5
  path: docs/modules/settings/README.md:446
  evidence: Temuan pada baris 447–449 dan 452–455 menyebut berkas atau simbol tanpa nomor baris. Referensi praktik pada baris 457–458 tidak menyertakan URL. Catatan N2–N4 pada rencana juga tidak menyertakan lokasi kode awal sebagaimana disyaratkan `feature-plan/SKILL.md:193`.
  fix: Tambahkan referensi `path:line` untuk klaim kode, URL sumber praktik, dan referensi tugas pada catatan terkait.
  disposition: accepted: line numbers and URLs added. The SAP site answers 403 to scripts, so the text was read in the local copy.

Coverage: Diff lengkap untuk `b8fc6ada6f6c15bf913a6f35ec63929e8231153c` dan seluruh rencana T1–T12, N1–N4, Ownership, Execution Context, serta Ledger. Saya memeriksa BR38–BR40, AC52–AC59, Session 2026-12-23, Delta, kedua dokumen UI, AC22–AC23 Organization, alur layar, Elements, dan matriks izin. Saya memeriksa seluruh berkas sumber yang diminta, rute lama, konfigurasi Vitest, allowlist parity, seluruh tes yang disebut dalam rencana, serta pencarian referensi pada 258 berkas di `apps/web/src/test/`. Saya juga memeriksa provider judul, topbar, hook debounce, implementasi remount router, komponen pencarian, dan panel izin. Perintah T2–T4 sesuai dengan partisi Vitest untuk berkas yang disebut. Kedua matriks izin tidak memiliki sel kosong.

Limitations: Tinjauan statis berdasarkan diff yang diberikan dan berkas lokal. Saya tidak menjalankan Git, tes, gate, atau browser. Saya tidak memverifikasi keadaan `origin/main` maupun sumber SAP eksternal. Tidak ada berkas yang diubah, dibuat, atau dihapus.
