# CODE review — web-push track be

- Reviewed commit: c44b4fe (`feature/web-push-be`, base b0dc136)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: b1, b4 APPROVED on the first run. b2, b3, b5, b6, b7 stopped before the reading was done (BLOCKED or REVISE without a finding); they were split into b2a, b2b, b3a, b3b, b5a, b5b, b6a, b6b, b7a, b7b, and b6b again into b6c, b6d, with pre-extracted excerpts in /tmp/web-push/ex-*.md
- Round verdict: APPROVED (no finding in any slice)

## Slice b1

```text
Verdict: APPROVED  
Summary: **[Likely]** Implementasi membatasi koneksi ke alamat publik, menolak redirect, menetapkan timeout, dan menghapus endpoint dari sebagian error jaringan. Tidak ada temuan medium atau high dari cakupan yang diperiksa.

Findings:  
- Tidak ada.

Coverage: `client.go` dan `sender.go`; nama tes di kedua berkas; badan tes client untuk pemblokiran alamat, DNS rebinding, dan redirect.

Limitations: Tes `sender_test.go` dan aturan detail lain tidak diperiksa. Tidak menjalankan Git atau tes, sesuai instruksi.```

## Slice b4

```text
Verdict: APPROVED

Summary: [Certain] Dua handler dan rute yang ditinjau konsisten dengan pola autentikasi dan kepemilikan akun sendiri. Tes yang dibaca mencakup autentikasi, penolakan act-as pada perubahan, konfigurasi fail-closed, serta alur daftar, status, dan hapus.

Findings: Tidak ada.

Coverage: `handler_push.go`, `routes.go`, nama tes, dan empat badan tes pertama.

Limitations: Saya tidak menjalankan Git atau tes. Sesuai batas tinjauan, saya membaca maksimal enam badan tes.```

## Slice b2a

```text
Verdict: APPROVED  
Summary: [Certain] `payload.go` meets the reviewed privacy, versioning, and size behavior. The tests cover generic-mode privacy, full-mode content, and payload size with valid UTF-8.  
Findings:  
Coverage: `apps/api/internal/platform/push/payload.go`; `apps/api/internal/platform/push/payload_test.go`  
Limitations: Read-only review of this slice. No Git commands or tests run.```

## Slice b2b

```text
Verdict: APPROVED  
Summary: [Certain] Tidak ada temuan terbuka pada irisan `push.go` dan `insertRows`. Kode mengikat baris notifikasi dan job ke transaksi pemanggil, serta membatasi ID per job fan-out.

Findings:

Coverage: `push.go`, `notify.go` bagian `insertRows`, `push_test.go`, dan `fanout_chunk_test.go`.

Limitations: [Certain] Tidak membaca aturan lengkap `backend-dev-flow/references/rules.md` atau dokumen BR/AC yang disebutkan. Review dibatasi pada file yang diminta. Tidak menjalankan git atau tes.```

## Slice b3a

```text
Verdict: APPROVED

Summary: **[Certain]** `push.go` enforces own-account scope for status and delete, validates subscription keys and endpoint shape, and serializes the per-account device-cap check with an advisory lock. I found no open high or medium issue in this slice.

Findings: none.

Coverage: `apps/api/internal/modules/me/push.go` lines 1–169; reviewed against notification BR36–BR39, BR42, BR45, BR48, data.md, and backend rule catalog.

Limitations: Tests were outside this slice. I did not inspect other files or verify runtime behavior.```

## Slice b3b

```text
Verdict: APPROVED

Summary: [Certain] Tes yang ditentukan mencakup validasi AC56, pemindahan endpoint AC58, batas perangkat dan konkurensi AC59, penghapusan milik sendiri AC68, serta cascade akun AC72. Query yang diperiksa memakai pemeriksaan kepemilikan dan penguncian transaksi yang sesuai.

Findings: Tidak ada.

Coverage: `queries.sql` baris 213–277; tes AC56, AC58, AC59, AC68, dan AC72 di `push_test.go`.

Limitations: [Certain] Review dibatasi pada excerpt dan rentang sumber yang dirujuk untuk irisan b3b. Tidak menjalankan Git atau tes, sesuai instruksi.```

## Slice b5a

```text
Verdict: APPROVED  
Summary: [Certain] `jobs.go` enforces bounded fan-out, subscription ownership checks, expiry-aware retries, and endpoint-safe logging. I found no open high or medium findings in this slice.

Findings: None.

Coverage: `apps/api/internal/modules/me/jobs.go`, lines 1–274; fan-out bounds and insertion, send ownership check, TTL and content mode, VAPID key handling, push result mapping, cancellation logging, and worker registration.

Limitations: Tests were not in scope for this slice.```

## Slice b5b

```text
Verdict: APPROVED  
Summary: **[Certain]** Các tes AC46, AC49, AC62–AC65 và AC74 khớp với hành vi trong worker. Không thấy lỗi mức cao hoặc trung bình trong phạm vi đã yêu cầu.

Findings:  
- Tidak ada.

Coverage: AC46 retry dan deadline; AC49 fan-out idempoten; AC62 404/410; AC63 429 dan batas deadline; AC64 4xx serta log tanpa endpoint; AC65 VAPID key usang; AC74 subscription berpindah pemilik.

Limitations: Review hanya mencakup `apps/api/internal/modules/me/jobs_test.go` terhadap `jobs.go` untuk AC yang disebut. Tidak menjalankan git atau tes.```

## Slice b6a

```text
Verdict: APPROVED  
Summary: [Certain] FirstValue is accepted only for non-sensitive parameters and must parse as JSON and satisfy its declared schema. The focused tests cover valid, absent, sensitive, malformed, and schema-mismatched values.

Findings: None.

Coverage: `catalog.go` FirstValue validation and `catalog_test.go` FirstValue tests.

Limitations: Reviewed only the requested slice. No git commands or tests were run.```

## Slice b6c

```text
Verdict: APPROVED  
Summary: [Likely] Tidak ditemukan masalah tingkat tinggi atau menengah pada perubahan katalog parameter yang tercakup excerpt. Seed berjalan dalam transaksi sinkronisasi dan dilewati saat versi atau perubahan sudah memegang kunci.

Findings:  
- Tidak ada.

Coverage: [Certain] Membaca seluruh excerpt b6c dan sumber yang dirujuk, `apps/api/internal/app/catalog.go` baris 1–120. Menilai transaksi seed, pemeriksaan versi yang sudah ada, serta pelaporan hasil sinkronisasi.

Limitations: [Certain] Excerpt tidak memuat tes; tidak diperiksa. Tidak menjalankan Git atau tes, sesuai instruksi.```

## Slice b6d

```text
Verdict: APPROVED  
Summary: [Certain] Katalog menetapkan tiga parameter Web Push dengan cakupan global, nilai awal, dan batas TTL yang sesuai excerpt.  
Findings:  
- Tidak ada.

Coverage: `RegisterCatalog`; pengujian katalog dalam excerpt, termasuk jumlah kunci, cakupan, nilai awal, sensitivitas, dan schema.  
Limitations: Hanya meninjau isi excerpt yang diberikan.```

## Slice b7a

```text
Verdict: **APPROVED**

Summary: [Certain] Bagian konfigurasi VAPID dan registrasi worker yang ditinjau konsisten dengan perilaku push yang dinonaktifkan saat pengaturan VAPID kosong. Saya tidak menemukan temuan high atau medium pada rentang yang diperiksa.

Findings:
- Tidak ada.

Coverage: `config.go` validasi dan aktivasi VAPID; `cmd/worker/main.go` pembuatan sender dan startup; `cmd/worker/jobs.go` registrasi worker; `config_test.go` dan `jobs_test.go` yang dibaca.

Limitations: Review dibatasi pada slice dan berkas yang diminta. Tidak menjalankan git atau tes. Teks tes VAPID lainnya di `config_test.go` belum dibaca.```

## Slice b7b

```text
Verdict: APPROVED  
Summary: [Certain] Tinjauan slice b7b tidak menemukan masalah tingkat tinggi atau sedang pada wiring pusher maupun dua tes perubahan settings.  
Findings:  
- Tidak ada.

Coverage: [Certain] Ekstrak b7b dibaca lengkap; ditinjau wiring aplikasi, integrasi settings, dan tes push pada `change_test.go`.  
Limitations: [Certain] Tidak menjalankan git atau tes, sesuai instruksi.```

## Runs without a verdict (kept for the record)

- b2: Verdict: BLOCKED  
- b3: Verdict: BLOCKED  
- b5: Verdict: BLOCKED  
- b6: Verdict: BLOCKED  
- b7: Verdict: BLOCKED  
- b6b: Verdict: BLOCKED  
