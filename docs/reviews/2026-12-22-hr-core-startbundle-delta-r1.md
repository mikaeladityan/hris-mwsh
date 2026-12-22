# DESIGN + PLAN delta review r1 — hr-core start bundle change

- Reviewed commit: 32948b5 (delta c036ea8..32948b5)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, read-only, detached checkout
- Runs: one whole-delta run cut by tool output (no finding kept); then slices a (README), b (data, flow, api), c (ui, plan)
- Round verdict: REVISE

## Slice a

```text
Verdict: REVISE  
Summary: **[Certain]** Diff memperbarui format nomor, seed wajib, dan AC overflow. Namun desain counter race-safe dan posisi lock belum dapat dinilai dari delta yang dibaca.  
Findings:
- id: sba-F1
  severity: high
  rule: D03
  path: docs/modules/employee/data.md:62
  evidence: Leftover menunjukkan parameter hanya menyimpan width; diff yang diberikan tidak menjelaskan counter per perusahaan atau upsert atomik.
  fix: Dokumentasikan counter per perusahaan, satu atomic upsert, dan posisi lock relatif terhadap urutan lock di `flow.md`.
- id: sba-F2
  severity: medium
  rule: -
  path: docs/modules/employee/README.md:143
  evidence: BR4 menyatakan perusahaan karyawan tidak pernah berubah, bertentangan dengan keputusan bahwa perpindahan perusahaan berikutnya tidak mengubah nomor yang sudah ada.
  fix: Selaraskan BR4 dengan keputusan perpindahan perusahaan atau tandai transfer sebagai non-goal tanpa mengklaim perusahaan tidak pernah berubah.
Coverage: Dibaca diff baris 1–240 dan leftover grep yang disediakan.  
Limitations: Tidak membaca sisa diff maupun file konteks checkout, termasuk api, ui, plan, pemetaan AC ke task, dan urutan lock; klaim tentang bagian itu belum diverifikasi.```

## Slice b

```text
Verdict: REVISE

Summary: **[Certain]** Delta menetapkan format nomor dan counter per perusahaan sesuai keputusan. Namun, dokumen API menyatakan overflow terjadi sebelum penyimpanan, sementara alur create menulis akun sebelum memasukkan karyawan; rollback counter saja tidak cukup untuk membuktikan bahwa transaksi dibatalkan.

Findings:
- id: sbb-F1
  severity: medium
  rule: D03
  path: docs/modules/employee/flow.md:61
  evidence: Overflow disebut melakukan rollback, tetapi alur sebelumnya sudah memanggil `accountadmin.Create`. Delta tidak menjelaskan bahwa seluruh transaksi dibatalkan.
  fix: Nyatakan overflow membatalkan seluruh transaksi create, termasuk akun, dan pastikan error dipetakan setelah rollback.

Coverage: Membaca seluruh delta; leftover grep; README dan perubahan API, data, serta flow. Format nomor memakai company code, join date, dan sequence 4 digit; lebar tetap parameter Settings. Counter upsert atomik dan posisi lock 6 dijelaskan sebagai langkah terakhir.

Limitations: File konteks lain (`data.md`, `api.md`, `ui.md`, plan) belum dibaca langsung, jadi konsistensi personal email, AC overflow, pemetaan AC ke T6/T17, dan seluruh sisa referensi lama belum terverifikasi.```

## Slice c

```text
Verdict: REVISE

Summary: [Certain] Delta menambahkan personal email, counter per perusahaan, dan AC overflow serta perubahan kode perusahaan. [Certain] Rancangan counter belum menetapkan kapan nilai berikutnya dihitung dan menyimpan `last_value`; karena itu, sifat atomik dan posisi lock terhadap urutan N2 belum dapat diverifikasi.

Findings:
- id: sbc-F1
  severity: medium
  rule: D03
  path: docs/plans/2026-12-22-hr-core.md
  evidence: T17 menyebut “one atomic upsert” dan langkah lock 6 N2, tetapi tidak menjelaskan update atomiknya atau posisi langkah 6 dalam urutan lock. Counter menyimpan `last_value`, sementara N2 hanya menyebut request, company advisory, employee row, account session, dan RBAC_GRANT. Lock order employee/flow.md juga belum disertakan dalam delta untuk memeriksa deadlock.
  fix: Dokumentasikan operasi upsert atomik yang memperoleh nomor berikutnya, posisinya dalam N2, dan pastikan urutannya cocok dengan employee/flow.md.

Coverage: Dibaca delta baris 1–240 dan leftovers yang diberikan. Diperiksa perubahan T6, T17, AC map, N1, N2, serta N5.

Limitations: Belum membaca dokumen konteks employee yang diminta. Oleh sebab itu, konsistensi personal email terhadap README BR20/data/API/UI, verifikasi overflow di `api.md`, dan seluruh sisa referensi `employee_number_seq`, `nextval`, `EMP-`, atau `prefix` belum dipastikan.```

## Dispositions (orchestrator, 2026-12-22)

| ID | Severity | Disposition | Evidence or fix |
|---|---|---|---|
| sba-F1 | high | rejected | Out of slice a. Slice b read `data.md` and `flow.md`: one atomic upsert of `employee_number_counters`, lock step 6, last and create-only (`flow.md:58`) |
| sba-F2 | medium | accepted | BR4 (`README.md:123`): the company never changes. Remove "A later company move" from the decision line (`README.md:274`); keep "a company code change does not change an existing number" (AC45). The orchestrator spec caused the wording |
| sbb-F1 | medium | rejected | The overflow check runs before `accountadmin.Create` and before every write of the create path (`flow.md:59-60`); the only earlier write is the counter upsert, which the same transaction rolls back |
| sbc-F1 | medium | accepted | Plan N2 lists five lock steps. Add step 6, the counter upsert: create only, last, after `RBAC_GRANT`, as `employee/flow.md` says |
