# QA final review r1 — session persistence retro defects

- Reviewed commit: `a78f6ead` (QA report `docs/qa/2026-12-26-session-persistence-retro-defects.md`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: QA final review (CODE with the QA additions of `.agents/prompt-review.md` → Team mode)
- Verdict: REVISE (4 medium, 4 low)

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Seluruh 13 AC, 5 BR, dan 4 kasus penyalahgunaan memiliki baris. Namun, bukti belum mendukung seluruh klaim PASS, sehingga persetujuan pengguna belum menjadi satu-satunya syarat yang tersisa.

Findings:

- id: F1  
  severity: medium  
  rule: L379, SR-AC6  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:22  
  evidence: BB7 menyatakan PASS sambil mengakui tes hanya memeriksa hasil akhir. BB8 membuktikan rollback saat insert gagal. Keduanya tidak memeriksa klausul “No write runs after the commit” pada jalur sukses.  
  fix: Cantumkan bukti yang memeriksa klausul tersebut. Sampai tersedia, tandai BB7 FAIL dan perbarui Result sesuai aturan QA.

- id: F2  
  severity: medium  
  rule: SR-AB4, L508  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:45  
  evidence: WB9 merujuk SP-AC16 untuk hasil 429 pada reauth. Laporan `docs/qa/2026-12-23-session-persistence.md` yang disebut dalam rencana tidak ada pada `a78f6ead`. Tes 429 yang tercantum memeriksa persetujuan pengaturan.  
  fix: Cantumkan lokasi hasil tersimpan untuk SP-AC16 beserta hasil aktualnya. Tandai klausul reauth belum terbukti sampai rujukan tersedia.

- id: F3  
  severity: medium  
  rule: docs/qa/README.md → Findings and result  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:71  
  evidence: Q3 dan Q4 berstatus `accepted by the user (pending at the sign-off)`. Kedua baris menyatakan penerimaan pengguna sekaligus menyatakan keputusan masih tertunda.  
  fix: Ubah kedua status menjadi `open`. Catat `accepted by the user` hanya untuk temuan yang kemudian diterima pengguna.

- id: F4  
  severity: medium  
  rule: SR-BR1, L508  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:37  
  evidence: Untuk penulis stamp RBAC, tes dengan stamp awal NULL hanya memeriksa `IS NOT NULL`. Tes SR-AC1 menetapkan stamp awal di masa depan. Keduanya belum membuktikan batas bawah jam Postgres ketika jam menentukan hasil.  
  fix: Cantumkan bukti batas bawah jam Postgres untuk penulis RBAC. Sesuaikan hasil WB1 dan keterangan Q4 sampai klausul tersebut terbukti.

- id: F5  
  severity: low  
  rule: SR-BR4, L508  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:40  
  evidence: WB4 melewatkan rujukan untuk alasan sesi yang sudah berakhir. Tes `TestGraceRow5_AnEndedSessionAnswersItsReason` tersedia di `apps/api/internal/modules/auth/devicesession_test.go:509` dan mencakup delapan alasan.  
  fix: Tambahkan nama dan lokasi tes tersebut pada WB4.

- id: F6  
  severity: low  
  rule: SR-BR2  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:38  
  evidence: WB2 menyatakan `expires_at` sama dengan decision time. Di `apps/api/internal/modules/auth/sr_decision_test.go:187–188`, tes membandingkan expiry dengan nilai lebih awal antara decision time ditambah tujuh hari dan batas absolut sesi.  
  fix: Tuliskan rumus expiry secara terpisah dari kolom waktu yang memang sama dengan decision time.

- id: F7  
  severity: low  
  rule: -  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:57  
  evidence: Ringkasan BE r1 mencatat 16 medium. Rekaman `code-be-r1.md` memuat 24 entri `severity: medium` dalam empat bagian dan 12 item medium setelah duplikasi digabung. Ledger baris 165 mengulang angka 16.  
  fix: Cantumkan 24 temuan mentah atau 12 item unik. Sebutkan dasar hitung dan selaraskan ledger. Putusan `REVISE` sudah sesuai.

- id: F8  
  severity: low  
  rule: docs/qa/README.md → Black box testing  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:31  
  evidence: Kolom AC pada BB16 hanya berisi `SR-BR4`. Pedoman meminta setiap baris BB menyebut AC yang dibuktikan.  
  fix: Catat BB16 sebagai variasi negatif SR-AC8 dan pertahankan SR-BR4 sebagai aturan yang menjelaskan hasilnya.

Coverage: Saya memeriksa 16 baris BB, 9 baris WB, nama tes, empat temuan QA, dan ledger self-review SA, ARC, BE, serta QA. Seluruh baris pada lima tabel memiliki jumlah sel sesuai header. `Status: PASS` pada bukti keamanan dan putusan ketujuh rekaman CODE cocok dengan laporan.

Limitations: Artefak live gitignored tidak tersedia. Saya menilai BB14–BB16 dari klausul dan hasil yang tertulis. Saya tidak menjalankan tes atau mengubah berkas.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 (medium) | Accepted | fix 7: SR-AC6 asserts one `xmin` for the ended session, the activity entry, the notification, and the job; BB7 cites it |
| F2 (medium) | Accepted | WB9 cites the saved live result of SP-AC16 (429 on the reauth, `.design-board/qa/session-persistence/results.tsv`, run 2026-12-26 at `2132c3d6`) and that this branch does not change `apps/api/internal/modules/me/routes.go` |
| F3 (medium) | Accepted | Q3 and Q4 become `open`; they change only after the user's answer at the sign-off |
| F4 (medium) | Accepted | fix 7: per stamp writer, a stamp in the past gives a stored stamp between two clock reads; WB1 cites it |
| F5 (low) | Accepted | WB4 cites `TestGraceRow5_AnEndedSessionAnswersItsReason` |
| F6 (low) | Accepted | WB2 states the expiry formula apart from the times that equal the decision time |
| F7 (low) | Accepted | the code review table states 12 deduplicated medium items in be r1 (24 raw); the plan ledger gets a correction row, not an edit |
| F8 (low) | Accepted | BB16 names SR-AC8 (negative) with SR-BR4 |
