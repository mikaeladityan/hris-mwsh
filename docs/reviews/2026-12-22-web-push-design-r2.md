# DESIGN review r2 — web-push (notification)

- Reviewed commit: 6ab87c2 (delta bda8b42..6ab87c2, review record excluded)
- Reviewer: Codex CLI 0.179.0, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Previous round: docs/reviews/2026-12-22-web-push-design-r1.md
- Round verdict: REVISE (2 medium)

```text
Verdict: REVISE  
Summary: [Certain] Lima temuan yang diterima sudah ditangani. Masih ada dua temuan sedang: teks logout mengklaim API yang tidak terjangkau tetap dicakup oleh `try`, tetapi tidak menetapkan timeout; dan keputusan A12 melewati approval sensitif tanpa bukti otorisasi untuk pengecualian tersebut.

Fixed check:
- w1-F1: fixed — AC74 menguji P1 queued lalu P2 mengambil endpoint; `GetPushSendRow` membatasi hasil ke pemilik notifikasi dan job dibatalkan bila tidak ada row.
- w1-F2: fixed — D11 di README menambahkan pemeriksaan SSRF saat pengiriman; `data.md` juga mencantumkan penghapusan akibat pemeriksaan tersebut.
- w1-F3: fixed — kedua status menyebut Web Push “designed, planned” dan tier Full.
- w3-F1: fixed — flow menjelaskan penghapusan row lama saat pengiriman berikutnya, pendaftaran ulang pada pembukaan app, dan celah sampai pengguna membuka app; AC75 mencakup rotasi.
- w4-F1: not fixed — AC76 dan auth/flow menyatakan logout tetap selesai saat API tidak dapat dijangkau. Flow notifikasi menyebut “short timeout”, tetapi tidak menetapkan batasnya atau memastikan timeout mencakup operasi push `DELETE`.
- w4-F2: fixed — A12 diputuskan, parameter tetap `planned` sampai perubahan Settings dibangun, dan perilaku fail-closed dijelaskan.

Findings:
- id: r2-F1
  severity: medium
  rule: -
  path: docs/modules/notification/flow.md:185
  evidence: Logout menjalankan push `DELETE` “first, with a short timeout” di dalam `try`. Tanpa batas waktu yang terukur dan diterapkan pada panggilan, API yang macet dapat menahan BFF sebelum sesi dicabut; AC76 hanya menguji panggilan gagal atau hash tidak ada.
  fix: Tetapkan batas waktu konkret untuk push `DELETE`, jelaskan bahwa batas waktu membatalkan panggilan sebelum sesi dicabut, dan tambahkan kasus timeout pada AC76.

- id: r2-F2
  severity: medium
  rule: -
  path: docs/modules/settings/README.md:371
  evidence: Keputusan menyatakan versi pertama untuk key sensitif “skips the approval” tanpa menyebut siapa yang boleh menyediakannya atau bagaimana seed dipercaya. Ini melewati BR14, yang tabelnya menyatakan `notification.push_content_mode` memerlukan approval.
  fix: Tetapkan kontrol otorisasi dan audit untuk seed awal key sensitif, atau pertahankan approval BR14 untuk penulisan awal; selaraskan aturan dengan BR14.

Findings tambahan tidak ditemukan pada delta.

Coverage: Catatan disposisi r1; seluruh tiga berkas delta yang diberikan, termasuk perubahan README notification/modules, data/flow, serta auth/flow, notification/ui, dan settings README.

Limitations: Tidak membaca konteks modul penuh atau berkas lain; pemeriksaan dibatasi pada delta dan catatan ronde pertama. Tidak menjalankan tes atau gate.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| w4-F1 (r1, not fixed) / r2-F1 | medium | accepted | Name a concrete bound for the push DELETE inside logoutFn (for example 2 seconds, through an AbortSignal on the BFF call), state that the timeout aborts the call before the session is revoked, and add a timeout case to AC76. |
| r2-F2 | medium | accepted, with a different fix | Keep Settings BR14 unchanged (no approval bypass). The first value written by the catalog sync applies only to non-sensitive keys (`notification.push_types`, `notification.push_ttl_seconds`). The sensitive key `notification.push_content_mode` gets no first value; while it has no version, the sender uses `generic`, the privacy-safe mode. This fallback is a security invariant in code, not a business value. Align settings/README.md (A12 decision), notification flow.md, and the README Clarifications. |
