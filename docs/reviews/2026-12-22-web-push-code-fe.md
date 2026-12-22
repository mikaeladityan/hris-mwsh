# CODE review — web-push track fe

- Reviewed commit: 27264da (`feature/web-push-fe`, base b0dc136)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Round 1 slices: c1 (BLOCKED, output cut; rerun c1x), c2, c3, c4, c5 (BLOCKED, rerun c5x tests only)
- Round 1: REVISE (1 medium, rejected). Round 2 (confirmation): APPROVED

## Slice c1

```text
Verdict: BLOCKED  
Summary: [Certain] Saya belum dapat menilai slice secara lengkap. Output pembacaan terpotong, dan `auth-session.server.ts` serta tesnya belum terbaca utuh.

Findings: Tidak ada temuan yang bisa dipastikan dari keluaran yang tersedia.

Coverage: `rules.md` awal; sebagian `auth-session.server.ts`, `settle-within.ts`, dan `auth-session.push-logout.server.test.ts`.

Limitations: Pembacaan berhenti karena satu perintah gabungan melewati batas keluaran. Tidak menjalankan git atau tes.```

## Slice c1x

```text
Verdict: APPROVED

Summary: [Certain] Tidak ada temuan terbuka pada slice ini. Alur logout menghapus subscription dengan token akun sendiri, membatasi waktu tunggu, lalu tetap menjalankan logout dan pembersihan sesi.

Findings: Tidak ada.

Coverage: `auth-session.server.ts` baris 1–240, `settle-within.ts`, serta tes terpilih terkait AC60, AC61, dan AC76.

Limitations: Tes lain tidak dibaca. Tidak menjalankan git atau tes, sesuai instruksi.```

## Slice c2

```text
Verdict: REVISE  
Summary: **[Certain]** `dropPushSubscription` clears the push marker before logout succeeds. If the logout request fails, the browser subscription remains but its marker is gone. The reviewed files show no other open high or medium findings.

Findings:
- id: c2-F1
  severity: medium
  rule: -
  path: apps/web/src/features/me/notification/push-browser.ts:98
  evidence: `clearPushMarker(storage)` runs before the subscription is fetched or the logout request is made. If the logout request fails, `useActionAuth` still clears local auth state in `finally`, while the browser push subscription may remain active and the account marker is lost.
  fix: Clear the marker after a successful unsubscribe or logout. Preserve it when both operations fail so the signed-out browser can identify and remove the stale subscription.

Coverage: Reviewed the four requested source files and four requested tests.  
Limitations: Did not read the module docs, plan, security evidence, contract types, or other files. Did not run Git or tests.```

## Slice c3

```text
Verdict: APPROVED  
Summary: [Certain] Tidak ditemukan temuan terbuka berlevel medium atau high pada cakupan c3. Pemeriksaan mencakup ketiga file yang diminta, tes service worker, dan tes CSP.

Findings: Tidak ada.

Coverage: `apps/web/public/sw.js`, `apps/web/src/lib/csp.ts`, `apps/web/src/features/me/notification/push-link.ts`, serta tes yang disebutkan.

Limitations: Saya tidak membaca ulang baris tambahan dari tes service worker karena output terpotong; tidak menjalankan git atau tes, sesuai instruksi.```

## Slice c4

```text
Verdict: APPROVED

Summary: [Certain] Tidak ada temuan high atau medium yang terbuka pada slice c4. Pemeriksaan mencakup sinkronisasi push, kontrol perangkat, dan bagian perubahan push pada notification bell.

Findings:
- Tidak ada.

Coverage: `push-sync.ts`, `push-device-control.tsx`, `notification-bell.tsx` bagian push, `push-sync.test.ts`, `push-device-control.test.tsx`; act-as, marker akun, status langganan, error, dan validasi tautan navigasi.

Limitations: Hanya membaca file. Tidak menjalankan Git atau tes.```

## Slice c5

```text
Verdict: BLOCKED  
Summary: [Certain] Implementasi slice tampak mengikuti pola BFF, tipe kontrak, dan mutation TanStack Query. Namun, saya belum dapat menilai keseluruhan permintaan review: batas baca hanya mengizinkan `sed`, dan berkas tes belum diperiksa.

Findings:  
- Tidak ada temuan kode yang dapat dipastikan dari berkas yang sudah dibaca.

Coverage: [Certain] `push.functions.ts`, `push.queries.ts`, `push.service.ts`, `use.push.ts`, dan alias push di `contract-types.ts`.

Limitations: Tes `push.service.test.ts` dan `use.push.test.tsx`, serta aturan review selebihnya, belum dibaca. Karena itu saya tidak bisa memberi verdict `APPROVED` atau menyimpulkan tidak ada temuan terbuka.```

## Slice c5x

```text
Verdict: APPROVED  
Summary: [Certain] Dua berkas tes memverifikasi argumen layanan, pemetaan error, query key, perilaku `skipToken`, dan invalidasi setelah mutasi. Mock hanya mencakup lapisan bawah yang dipanggil.

Findings:  
- Tidak ada.

Coverage: Tes layanan `config`, `register`, `status`, dan `remove`; status 404/422; query factory; hook baca; registrasi dan penghapusan; invalidasi cache.

Limitations: Tinjauan dibatasi pada dua berkas tes sesuai instruksi. Tes dan Git tidak dijalankan.```

## Slice r2

```text
Verdict: APPROVED  
Summary: [Certain] Bukti yang dikutip berlaku. `runPushSync` memperlakukan marker kosong dan marker akun lain sama: keduanya memicu unsubscribe dan pembersihan marker. Tidak ada bukti baru untuk membuka kembali c2-F1.  
Findings: none  
Coverage: `push-sync.ts:55-66`; `push-browser.ts:98-125````

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence |
|---|---|---|---|
| c2-F1 | medium | rejected | `runPushSync` step 4 (`push-sync.ts:61-64`) unsubscribes and clears for an empty marker and for another account's marker alike (AC73). The logout still tries the unsubscribe and returns the hash for the BFF delete (`push-browser.ts:110-125`). Nothing reads the marker before the next sign-in. Round 2 confirmed |
