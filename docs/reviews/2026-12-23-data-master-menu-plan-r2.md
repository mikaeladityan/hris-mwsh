# Data Master menu DESIGN+PLAN review, round 2

- Stage: DESIGN+PLAN (Standard tier, one combined review), delta `b8fc6ad..21744f5`
- Reviewed commit: `21744f5` (`feature/data-master-menu`)
- Reviewer: Codex CLI, `gpt-6.3-astra`, effort `high` (user choice 2026-12-23), `codex exec -s read-only`
- Author: Claude Code (`claude-opus-5-6`)

## Reply and dispositions

Verdict: REVISE

Summary: [Certain] Sepuluh dari 12 temuan putaran pertama sudah ditangani. F2 dan F12 belum sepenuhnya selesai. Delta juga menambahkan dua ketidaktepatan dokumentasi.

Findings:
- id: F2
  severity: medium
  rule: FD04, L268
  path: docs/plans/2026-12-23-data-master-menu.md:47
  evidence: `master-data-list.tsx:32-33` menempatkan `useDebouncedUrlInput` pada komponen induk. N3 hanya memberikan `key={list}` kepada baris filter dan tabel. Timer milik induk tetap berjalan saat kedua anak dipasang ulang. AC61 pada `docs/modules/settings/README.md:271` juga belum memeriksa penghapusan `company_id` dan pemulihan status dari `active: false`.
  fix: Pindahkan hook pencarian ke komponen filter yang memiliki `key={list}`. Uji perpindahan sebelum 500 ms dan setelah pencarian tersimpan. Periksa URL tujuan setelah timer selesai, termasuk penghapusan `company_id` dan pemulihan `active: true`.
  disposition: accepted: the keyed child owns the debounce hook (N3); AC61 names `company_id`, the status, and the delay.

- id: F12
  severity: low
  rule: L227, docs/conventions/discovery.md §2
  path: docs/modules/settings/README.md:463
  evidence: Referensi “Select → When to Use” belum memiliki URL. URL pada baris tersebut menunjuk ke List Report. `docs/conventions/discovery.md:93` meminta judul dan URL setiap sumber.
  fix: Tambahkan URL sumber Select pada referensi tersebut.
  disposition: accepted: URL added.

- id: F13
  severity: low
  rule: DS-F02
  path: docs/modules/organization/ui.md:85
  evidence: Pernyataan “the lookup returns every type” mengabaikan batas halaman. `contract-type-list.tsx:21-22,33` meminta maksimal 100 baris. `apps/api/internal/modules/organization/queries.sql:119-125` menerapkan `LIMIT` dan `OFFSET`. Jika terdapat 101 jenis kontrak, permintaan pertama hanya mengambil 100.
  fix: Nyatakan bahwa layar mempertahankan lookup satu halaman hingga 100 jenis kontrak, termasuk jenis aktif dan nonaktif.
  disposition: accepted: the text names the limit of 100.

- id: F14
  severity: low
  rule: -
  path: docs/plans/2026-12-23-data-master-menu.md:83
  evidence: Delta baris 164–167 mengubah bukti self-review SA untuk commit `65560ce` menjadi AC52–AC61. AC60 dan AC61 baru ditambahkan pada delta putaran kedua, baris 30–31. Bukti tersebut mengatribusikan pemeriksaan kedua AC kepada commit sebelumnya.
  fix: Pertahankan cakupan historis AC52–AC59. Tambahkan baris self-review terpisah untuk AC60–AC61 dengan commit yang memuat keduanya.
  disposition: accepted: the first row keeps AC52–AC59; a new row covers AC60 and AC61.

Coverage: [Certain] Seluruh 287 baris delta `b8fc6ad` → `21744f546a717c625618b316d67ce3e311bbc106` dan seluruh disposisi F1–F12. Saya memeriksa klaim terkait rute dinamis, debounce, judul, izin, pencarian menu, pengelompokan tab, bukti QA, floorplan, referensi sumber, dan ledger. F1, F3–F11 sudah ditangani pada tingkat desain dan rencana.

Limitations: Tinjauan statis terbatas pada delta dan berkas pendukung klaimnya. Saya tidak menjalankan Git, tes, gate, atau browser. Saya tidak memverifikasi sumber SAP eksternal maupun identitas commit secara mandiri. Tidak ada berkas yang diubah, dibuat, atau dihapus.
