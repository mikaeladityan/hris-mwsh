# QA final review r2 — session persistence retro defects

- Reviewed commit: `74de9b30` (delta of the QA report since `3ceb8255`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: QA final review, round 2
- Result: APPROVED on `74de9b30` (four low wording findings, fixed in the report afterwards; POLICY.md item 3 exempts QA report edits)

## Reviewer reply (verbatim)

Verdict: APPROVED  
Summary: [Certain] Bukti pada `74de9b30` mendukung penutupan seluruh temuan medium putaran pertama. Hasil QA `PENDING` sesuai aturan mode solo. Q3 dan Q4 tetap `open` sampai pengguna memberi keputusan.

Findings:

- id: F1  
  severity: low  
  rule: L379, SR-AC6  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:22  
  evidence: BB7 masih menyatakan SR-AC6 tidak memeriksa penulisan setelah commit. Kalimat berikutnya menjelaskan pemeriksaan `xmin` yang membuktikan keempat baris ditulis dalam transaksi yang sama.  
  fix: Hapus kalimat lama yang berakhir dengan “BB8 proves the atomicity”. Pertahankan hasil pemeriksaan `xmin` dan jumlah entri `LOGOUT`.

- id: F2  
  severity: low  
  rule: SR-BR4  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:40  
  evidence: WB4 mencantumkan `TestGraceRow5_AnEndedSessionAnswersItsReason`, tetapi catatannya masih menyatakan kasus tersebut “is not re-cited here”. Tes mencakup delapan alasan.  
  fix: Hapus kalimat “The stored-reason case is unchanged code and is not re-cited here.”

- id: F3  
  severity: low  
  rule: SR-BR2  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:38  
  evidence: WB2 mencantumkan `created_at` dua kali. Tes memeriksa tiga waktu yang sama dengan waktu keputusan, yaitu `T1.revoked_at`, `last_seen_at`, dan `T2.created_at`.  
  fix: Cantumkan ketiga waktu tersebut masing-masing sekali. Pertahankan rumus `expires_at` dan `iat`.

- id: F4  
  severity: low  
  rule: L384  
  path: docs/qa/2026-12-26-session-persistence-retro-defects.md:6  
  evidence: Ringkasan memasukkan fix 5 sebagai kemungkinan perubahan setelah pemetaan di `ec5936c4`. Fix 5 (`41282c47`) sudah masuk sebelum pemetaan tersebut.  
  fix: Hapus frasa “or the reviewed fix 5”. Setelah pemetaan, hanya QA fix 6, 7, dan 8 yang mengubah kode tes.

Coverage: [Certain] F1 putaran pertama terverifikasi di BB7 melalui kesamaan empat `xmin` dan tepat satu `LOGOUT` untuk akun. F2 terverifikasi di WB9 melalui dua baris PASS SP-AC16 dan diff kosong untuk `me/routes.go`. F3 terverifikasi pada status Q3 dan Q4. F4 terverifikasi di WB1 melalui tes kedua penulis stamp, masing-masing dengan batas waktu sebelum dan sesudah penulisan. F5 terverifikasi di WB4 melalui tes delapan alasan. F6 terverifikasi di WB2 melalui rumus kedaluwarsa. F7 terverifikasi pada tabel CODE dan baris koreksi 197 di ledger, dengan 24 temuan medium mentah dan 12 setelah deduplikasi. F8 terverifikasi di BB16 melalui `SR-AC8 (negative), SR-BR4`. Seluruh baris sesuai dengan header masing-masing. BB memiliki 7 sel, WB 6, bukti keamanan 3, tabel CODE 4, dan tabel temuan 4.

Limitations: Pemeriksaan menggunakan asersi tes dan hasil tersimpan. Sesuai permintaan, saya tidak menjalankan ulang tes atau skenario browser. Sign-off black box pengguna masih tertunda.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 (low) | Accepted | BB7: the old sentence that ended with "BB8 proves the atomicity" removed |
| F2 (low) | Accepted | WB4: "The stored-reason case is unchanged code and is not re-cited here." removed |
| F3 (low) | Accepted | WB2: T1 `revoked_at`, `last_seen_at`, and T2 `created_at` equal the decision time |
| F4 (low) | Accepted | the tested-commit line no longer names fix 5 as a later change |
