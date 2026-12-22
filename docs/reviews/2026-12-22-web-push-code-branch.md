# CODE review — web-push whole branch

- Reviewed commit: b05fe28 (`feature/web-push`, base 2d47231)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet); orchestrator records by claude:opus
- Scope: integration across the be and fe tracks and the records. Each track passed its own CODE review (`2026-12-22-web-push-code-be.md`, `2026-12-22-web-push-code-fe.md`).
- Slices: w1 contract vs backend vs BFF; w2 logout and push delete order; w3 records (data.md queries, BR status, PRD row); w4 device cap 3 and the topbar test fix.
- w2 and w3 stopped on the first run before the reading was done. They ran again with corrected excerpt paths and gave a verdict.
- Round verdict: APPROVED (no finding in any slice)

## Slice w1

```text
Verdict: APPROVED  
Summary: [Certain] Tidak ada ketidaksesuaian yang ditemukan antara operasi BFF, metode HTTP API, dan field kontrak yang terlihat pada cakupan ini. Handler memakai tipe kontrak untuk request dan response; tidak ada wire type lokal yang dideklarasikan.

Findings:
- Tidak ada.

Coverage: `GET /push/config`, `PUT /push/subscriptions`, `GET /push/subscriptions/{endpoint_hash}`, `DELETE /push/subscriptions/{endpoint_hash}`; status dan error pada cuplikan kontrak dibandingkan dengan handler yang disediakan; pemanggilan BFF dan alias tipe.```

## Slice w2

```text
Verdict: APPROVED  
Summary: [Certain] Jalur BFF memakai token milik sendiri untuk menghapus subscription sebelum revoke. Kegagalan penghapusan push tidak menghalangi revoke, penghapusan sesi Redis, atau pembersihan cookie.  
Findings:  
- Tidak ada.  
Coverage: BFF DELETE path dan token; urutan logout terhadap `flow.md` serta AC60, AC61, AC76; route `DELETE /api/app/me/push/subscriptions/{endpoint_hash}` dengan `ForbidActAs`.```

## Slice w3

```text
Verdict: APPROVED

Summary: **[Certain]** Catatan w3 cocok dengan query SQL push yang terdaftar. Semua BR33–BR48 berstatus `implemented`, dan baris Web Push di PRD berstatus `implemented` dengan `Next -`.

Findings:
- None.

Coverage: `docs/modules/notification/data.md` query table dibandingkan dengan nama query di `me/queries.sql` dan `platform/db/queries.sql`; status BR33–BR48 di `docs/modules/notification/README.md`; path API di `api.md`; status dan `Next` Web Push di `docs/prd/README.md`.```

## Slice w4

```text
Verdict: APPROVED  
Summary: [Certain] Diff w4 mein tidak menunjukkan temuan integrasi. Teks batas perangkat konsisten berubah menjadi 3; mock topbar mengisolasi komponen push pada tes navigasi, sementara tes khusus push tetap mencakup perilakunya.

Findings: None.

Coverage: `/tmp/web-push/ex-w4.diff` lengkap; `push-device-control.tsx`; `topbar.test.tsx`; bagian terkait `push-device-control.test.tsx`.```
