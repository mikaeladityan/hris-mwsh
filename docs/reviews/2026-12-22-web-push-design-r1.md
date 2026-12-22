# DESIGN review r1 — web-push (notification)

- Reviewed commit: bda8b42
- Reviewer: Codex CLI 0.179.0, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: w1 (notification README, modules README), w2 (ui.md, api.md), w3 (data.md, flow.md), w4 (settings README and auth flow.md deltas)
- w4 first run answered BLOCKED (long-file output was cut); rerun with `sed -n` ranges; the BLOCKED reply is treated as unread.
- Round verdict: REVISE (2 high, 6 medium, 1 low reported; dispositions below)

## Slice w1

```text
Verdict: REVISE  
Summary: [Certain] Slice ini memuat keputusan yang berisiko mengirim push ke akun yang tidak lagi memiliki notifikasi. Aturan retensi saat subscription hilang juga bertentangan dengan kriteria uji.

Findings:
- id: w1-F1
  severity: high
  rule: D14
  path: docs/modules/notification/README.md:BR38, AC58, AB10
  evidence: BR38 memindahkan endpoint yang dimiliki akun lain ke pendaftar baru. AC58 menyebut push lama untuk P1 tidak boleh terkirim, tetapi tidak menetapkan pembatalan pekerjaan tertunda atau perilaku saat P1 sudah memasukkan pekerjaan ke antrean. Skenario: P1 membuat notifikasi dan job, lalu P2 mengambil endpoint sebelum job mengirim.
  fix: Tetapkan urutan dan penguncian kepemilikan subscription dengan pengiriman. Pastikan job memverifikasi pemilik saat mengirim dan AC mencakup race tersebut.
- id: w1-F2
  severity: medium
  rule: -
  path: docs/modules/notification/README.md:BR41, AC57
  evidence: BR41 meminta penghapusan subscription pada 404/410. AC57 juga meminta penghapusan saat host resolve ke alamat privat. SOP D11 mencantumkan penghapusan pada 404/410 dan perubahan key, tetapi tidak mencantumkan penghapusan pada SSRF saat pengiriman.
  fix: Selaraskan daftar kondisi penghapusan dan kriteria uji untuk subscription yang ditolak oleh pemeriksaan SSRF.
- id: w1-F3
  severity: medium
  rule: -
  path: docs/modules/README.md:baris `me/notification`
  evidence: Baris menyebut status “implemented; Web Push planned (designed 2026-12-22)”, sementara `notification/README.md` menyatakan “Web Push (planned, Full tier)”. Ini mengaburkan apakah desain sudah selesai atau masih direncanakan.
  fix: Gunakan status yang membedakan desain selesai dari implementasi yang direncanakan.

Coverage: AGENTS.md (Backend rules, Frontend rules, Writing standard), `docs/product-context.md`, seluruh `docs/modules/notification/README.md` termasuk BR33–BR48, AC, abuse cases, SOP decisions, Clarifications, Codebase findings, dan `docs/modules/README.md`.  
Limitations: Referensi `ui.md`, `api.md`, `data.md`, `flow.md`, serta `settings/README.md` tidak diperiksa; penilaian ini terbatas pada klaim dan keputusan dalam slice.```

## Slice w2

```text
Verdict: REVISE  
Summary: [Certain] Desain menetapkan perpindahan endpoint langganan antar-account tanpa aturan verifikasi kepemilikan yang memadai. Ini membuka risiko pengambilalihan atau penghentian langganan milik account lain.

Findings:
- id: w2-F1
  severity: high
  rule: S (security; rule ID detail tidak terbaca pada cuplikan katalog)
  path: docs/modules/notification/api.md
  evidence: Bagian “Register request” menyatakan “An endpoint that another account owns moves to the caller (BR38).” Skenario: account lain mendaftarkan ulang endpoint yang sudah dimiliki korban; server memindahkan endpoint dan dapat menghentikan push korban tanpa verifikasi kepemilikan.
  fix: Tolak endpoint yang sudah dimiliki account lain, atau tentukan mekanisme verifikasi yang membuktikan pemohon menguasai subscription sebelum pemindahan.
- id: w2-F2
  severity: medium
  rule: -
  path: docs/modules/notification/ui.md
  evidence: Matriks permission menyatakan “Turn off another account's subscription | deny (404)”, tetapi UI menghapus dengan hash endpoint yang dikirim browser. API hanya menyebut hash sebagai identifier dan tidak menjelaskan autentikasi kepemilikan endpoint selain kepemilikan row. Endpoint yang sama bisa didaftarkan ulang oleh account lain menurut api.md.
  fix: Selaraskan aturan pemindahan dan penghapusan lintas account; pastikan identitas endpoint saja tidak memberi kuasa untuk mematikan subscription account lain.

Coverage: AGENTS.md (Writing standard, Backend rules, Frontend rules), product-context.md, seluruh ui.md dan api.md, serta rule catalog backend/frontend (bagian yang terbaca).  
Limitations: Tidak membaca semua berkas referensi yang diizinkan karena batas keluaran pembacaan per perintah; belum memeriksa README.md, data.md, OpenAPI, kode fitur, topbar, atau DESIGN.md. Tidak menjalankan tes atau gate.```

## Slice w3

```text
Verdict: REVISE  
Summary: [Certain] Ada temuan sedang pada keputusan rancangan: alur key rotation menghapus semua subscription lama saat pengiriman berikutnya, sehingga pergantian kunci menghentikan pengiriman ke perangkat yang belum mendaftar ulang.

Findings:
- id: w3-F1
  severity: medium
  rule: BR42
  path: docs/modules/notification/flow.md:252
  evidence: “Every old subscription fails the key check at its next send and is deleted”; pengguna baru dapat membuat subscription setelah pengguna memperbarui konfigurasi, tetapi tidak ada mekanisme migrasi atau masa transisi untuk perangkat lama. Rotasi kunci menyebabkan perangkat berhenti menerima push sampai pengguna kembali membuka aplikasi dan mengaktifkannya.
  fix: Tetapkan perilaku rotasi secara eksplisit. Pertimbangkan mendukung kunci lama selama masa transisi, atau nyatakan dan uji persyaratan bahwa pengguna harus mendaftar ulang sebelum push dapat dipulihkan.

Coverage: AGENTS.md bagian Backend rules, Frontend rules, dan Writing standard; docs/product-context.md; seluruh docs/modules/notification/data.md dan docs/modules/notification/flow.md; katalog aturan backend dan frontend; pemeriksaan alur transaksi, fan-out, batas perangkat, retry, privasi, dan SSRF berdasarkan rancangan.  
Limitations: Tidak membaca README, migrasi, atau kode referensi. Temuan dibatasi pada rancangan slice; klaim implementasi dan kesesuaian dengan kode yang ada belum diverifikasi.```

## Slice w4

```text
Verdict: REVISE  
Summary: [Certain] Kedua delta memerlukan kejelasan urutan logout dan batas klaim konfigurasi parameter. Temuan utama: logout hanya menghapus satu hash sebelum sesi berakhir, tanpa menyebut perilaku saat penghapusan gagal atau hash tidak tersedia.

Findings:
- id: w4-F1
  severity: medium
  rule: "-"
  path: docs/modules/auth/flow.md:122
  evidence: Delta menyatakan `logoutFn` menerima hash opsional dan “deletes the push subscription ... before it ends the session.” Flow notifikasi menyebut penghapusan server sebagai best effort, tetapi tidak menetapkan hasil logout ketika panggilan DELETE gagal atau hash tidak tersedia. Skenario: pengguna logout saat API tidak dapat dijangkau; desain auth tidak memastikan sesi tetap dicabut dan cookie dihapus.
  fix: Nyatakan bahwa logout selalu mencabut sesi, menghapus Redis session, dan membersihkan cookie meski DELETE subscription gagal atau hash tidak ada; definisikan penghapusan push sebagai best effort.

- id: w4-F2
  severity: low
  rule: "-"
  path: docs/modules/settings/README.md:376-385
  evidence: Parameter pertama dinyatakan memiliki nilai awal opsional yang akan dibuat catalog sync, tetapi tabel status ketiganya `planned` dan mekanisme ini masih “Open point for ARC”. Belum jelas apakah `FirstValue` menjadi keputusan desain atau pilihan yang masih tertunda; perilaku push saat belum ada versi hanya disebut fail closed di flow notifikasi.
  fix: Tandai `FirstValue` sebagai keputusan terbuka yang memblokir seed otomatis, atau tetapkan mekanisme dan sinkronkan status serta perilaku awal ketiga parameter.

Coverage: `AGENTS.md` bagian Backend rules, Frontend rules, dan Writing standard; `docs/product-context.md`; `docs/modules/settings/README.md` lines 350–385; `docs/modules/auth/flow.md` lines 100–127; `docs/modules/notification/flow.md` bagian alur Web Push dan Logout.  
Limitations: Aturan backend/frontend dan `docs/product-context.md` tidak diperiksa karena batas baca satu file per perintah dan sesi berakhir sebelum pembacaan tambahan. Implementasi API, session BFF, CSP, dan `settings/data.md` tidak diverifikasi; tidak menjalankan tes atau gate.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| w1-F1 | high | accepted | The send job must check at send time that the subscription row still belongs to the notification's recipient; a moved endpoint gets a new row id (delete + insert), so a queued job for the old row finds nothing. Add an AC for the race (P1 job queued, P2 takes the endpoint, nothing reaches P2's device for P1). Refines BR38; the rule text stays. |
| w1-F2 | medium | accepted | Add "the send-time SSRF check (BR37, AC57)" to the D11 delete list in the SOP decisions table. |
| w1-F3 | medium → low | accepted (cheap) | Use one status wording in docs/modules/README.md and the module README: "designed, planned (Full tier)". |
| w2-F1 | high | rejected | AB10 (README.md:219) records this risk as accepted: an endpoint is an unguessable capability URL that no response or log returns (README.md:239, S03/S04), and BR38 is the user-approved answer to Q5. A takeover needs the victim's endpoint, which the server never exposes. |
| w2-F2 | medium | rejected | DELETE and GET act only on the caller's own rows and answer 404 for another account's row (api.md:26-27, ui.md permission matrix). The hash gives no power over another account's row. |
| w3-F1 | medium | accepted | State the key-rotation behavior explicitly in flow.md and BR42 text where it is described (no rule change): old rows are deleted at their next send; the app re-registers with the new key at its next open when the local marker shows push was on (A10). Add an AC for the re-registration after rotation. |
| w4-F1 | medium | accepted | auth/flow.md and notification flow.md: logout always revokes the session, deletes the Redis session, and clears the cookie, also when the push DELETE fails or no hash exists; the push delete is best effort. Add an AC. |
| w4-F2 | low | accepted (cheap) | Decide A12 now (solo: the doc author holds ARC): the catalog entry gets an optional first value that the catalog sync writes once, or the parameters stay without a value and push stays off until HR sets them. State the choice and align the status and flow text. |

Candidate lessons: a cli Codex reviewer at effort medium answered BLOCKED when `cat` output of a 385-line file was cut; give long-file slices explicit `sed -n` line ranges.
