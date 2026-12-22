# DESIGN review r2 — hr-core (employee, organization)

- Reviewed commit: be64a0c (delta f68bdaa..be64a0c, review records excluded)
- Reviewer: Codex CLI 0.179.0, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout
- Author: Claude Code (claude:sonnet)
- Slices: emp, org, x (ADR 0037 and settings delta)
- Round verdict: REVISE (1 medium; org and x APPROVED)

## Slice emp

```text
Verdict: REVISE  
Summary: **[Certain]** Empat temuan r1 yang ditugaskan sudah diperbaiki pada delta. Satu masalah medium masih terbuka: aturan lock order menetapkan langkah 4 untuk penguncian account session, tetapi langkah itu tidak tercantum dalam urutan create yang menjalankan `accountadmin.Create`.

Fixed check:
- e1-F1: fixed — BR11 memakai fungsi kebijakan yang sama dengan endpoint ganti password; AC18 mencakup aturan selain panjang.
- e1-F2: fixed — BR23 merinci allowlist; AC41 menguji rute mutasi lain dan AC42 menguji seluruh allowlist.
- e2-F2: fixed — `api.md` menetapkan replay dengan status 201 dan body yang sama; `flow.md` serta `ui.md` menyelaraskan perilakunya.
- e3-F1: fixed — reservasi key dan seluruh create kini satu transaksi; lock request menserialisasi retry, dan rollback menghapus seluruh perubahan.
- o3-F1: fixed — `organization/flow.md` merujuk satu urutan D14 yang tertulis di `employee/flow.md`.

Findings:
- id: emp-F1
  severity: medium
  rule: D14
  path: docs/modules/employee/flow.md:61
  evidence: Urutan D14 menyebut account session lock sebagai langkah 4 sebelum `RBAC_GRANT` langkah 5. Tabel langkah menyebut create mengambil langkah 5, tetapi create sequence menjalankan `accountadmin.Create` sebelum langkah 5 dan tidak menunjukkan langkah 4. Aturan “every transaction” tidak menjelaskan pengecualian untuk create; ini membuat implementer tidak tahu apakah create perlu mengambil lock langkah 4 atau create memang dikecualikan.
  fix: Nyatakan bahwa create dikecualikan dari langkah 4 karena account masih baru dan tidak memiliki sesi yang dapat dikontestasikan, atau tambahkan langkah 4 ke sequence bila memang diperlukan.

Coverage: Membaca seluruh delta yang diberikan; memeriksa konteks employee README, API, data, flow, UI, dan organization flow; memverifikasi temuan e1-F1, e1-F2, e2-F2, e3-F1, dan o3-F1 terhadap disposisi r1.

Limitations: Tidak membaca implementasi atau menjalankan tes dan gate sesuai batasan review.```

## Slice org

```text
Verdict: APPROVED
Summary: [Certain] Keempat temuan ronde pertama yang diminta sudah diperbaiki. Saya tidak menemukan cacat baru dalam delta ronde ini.

Fixed check:
- o1-F1: fixed — BR13, AC41–AC42, dan alur job menetapkan pemeriksaan ulang Jabatan, hasil gagal, log, notifikasi, dan uji penerapan ulang.
- o2-F1: fixed — BR23–BR24, `api.md`, dan matriks izin `ui.md` menyelaraskan lookup jenis kontrak tanpa permission key.
- o2-F2: fixed — `api.md` dan `ui.md` menetapkan hasil tanpa `as_of` dan dengan `as_of`; AC44 menguji perilakunya.
- o3-F1: fixed — `organization/flow.md` merujuk satu urutan lock di `employee/flow.md`, dan diagram penempatan mengikuti nomor urut itu.

Findings:
- Tidak ada.

Coverage: Membaca delta `/tmp/hr-core/delta-d2-org.diff`, tabel disposisi ronde pertama, serta konteks `employee/flow.md` dan `organization/flow.md`. Memeriksa BR13, BR23–BR24, AC41–AC44, API, data, alur, dan UI yang berubah.

Limitations: Tidak memeriksa implementasi, menjalankan tes, atau gate; cakupan review dibatasi pada delta desain sesuai instruksi.```

## Slice x

```text
Verdict: APPROVED  
Summary: [Certain] Delta memperbaiki kedua temuan x1 sesuai disposisinya. Hunk Settings mendefinisikan `Subject` melalui tipe yang sudah ada dan tidak mengubah BR atau AC.

Fixed check:
- x1-F1: fixed — ADR 0037 menyatakan aturan pemilihan shell tetap terbuka sampai desain employee shell menetapkan permission keys dan hasil untuk akun dengan akses ke neither atau both; desain itu wajib menambahkan BR dan AC.
- x1-F2: fixed — Settings mendefinisikan reader subject sebagai target scope yang diteruskan pemanggil, serta menunjuk tipe `Subject` di kode reader.

Findings:
- none

Coverage: Membaca seluruh delta, tabel disposisi r1, seluruh ADR 0037, bagian employee-scope Settings README, dan definisi `Subject` serta komentar terkait di reader.
Limitations: Tidak menilai implementasi atau menjalankan tes maupun gate.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| emp-F1 | medium | accepted | In employee/flow.md, state that the create transaction skips lock step 4 (account session lock) because the account row is new in the same transaction and has no session, then takes step 5 (RBAC_GRANT). Keep the order for every other transaction. |
