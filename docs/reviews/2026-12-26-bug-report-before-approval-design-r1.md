# Design review r1 — bug report before approval

- Reviewed commit: `99970271` (branch `docs/bug-report-before-approval`, base `staging` `c8ee9327`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 1
- Fix commits: `57080aeb` (skill) and the commit that adds this file (plan)

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Rujukan `Review:` ke `review-CODE` menyelesaikan masalah urutan pada putaran pertama. Putaran perbaikan masih meminta bukti yang belum tersedia, dan jalur `hotfix` serta reviewer `none` belum membedakan penutupan review dari izin merge.

Findings:

- id: F1  
  severity: medium  
  rule: POLICY.md item 3, L158  
  path: .agents/skills/bug-fix/SKILL.md:190  
  evidence: §8 meminta pembaruan laporan dalam commit perbaikan. Jika putaran berikutnya mengubah perbaikan, `Fix: ... (<commit>)` memerlukan SHA commit tersebut. Pemindaian §7 terhadap `HEAD` juga baru menghasilkan bukti setelah commit.  
  fix: Commit perbaikan dahulu. Jalankan pemeriksaan §7 yang terdampak. Commit laporan dengan SHA dan hasil aktual, lalu kirim HEAD tersebut ke reviewer.

- id: F2  
  severity: medium  
  rule: lessons-learned §Close-out once per job, L032  
  path: .agents/skills/bug-fix/SKILL.md:196  
  evidence: §8 memerintahkan close-out sebelum **setiap** commit laporan pada langkah 1 atau 2. Satu `REVISE` yang mengubah laporan sudah menghasilkan dua close-out. `lessons-learned` mewajibkan satu close-out per pekerjaan.  
  fix: Jalankan close-out sekali sebelum laporan pertama. Pada putaran berikutnya, catat lesson baru bersama perbaikannya dan perbarui `Lessons:` sebelum review delta.

- id: F3  
  severity: medium  
  rule: POLICY.md items 3–4, prompt-review aturan 5  
  path: .agents/skills/bug-fix/SKILL.md:176  
  evidence: Setelah putaran kedua `REVISE`, §7 menawarkan “ship” atau melanjutkan sampai lima putaran. Pilihan pertama hanya mencapai `Ready for PR`. Pilihan kedua bertentangan dengan batas total dua putaran pada `prompt-review`. Keputusan pengguna juga mengubah laporan setelah SHA terakhir diperiksa.  
  fix: Sebutkan bahwa pilihan pertama hanya mengizinkan pembukaan PR. Untuk kelanjutan, selaraskan pengecualian batas putaran dan sertakan keputusan pengguna dalam commit sebelum review delta.

- id: F4  
  severity: medium  
  rule: POLICY.md items 3–4, branch-finish §3  
  path: .agents/skills/bug-fix/SKILL.md:193  
  evidence: “No approval applies” terlalu luas. Item 3 tetap meminta alasan di PR dan persetujuan pengguna atas PR. Item 4 menyebut berkas review Bug, padahal jalur `none` tidak menghasilkan berkas itu. Langkah 4 juga tidak tercantum sebagai pemicu close-out pada baris 196.  
  fix: Arahkan jalur `none` melalui security dan close-out yang sama. Gunakan laporan sebagai bukti pengecualian. Cantumkan keputusan di PR dan minta persetujuan pengguna sebelum merge.

- id: F5  
  severity: medium  
  rule: prompt-review §Prompt, bug-fix §2–§4  
  path: .agents/skills/bug-fix/SKILL.md:204  
  evidence: Input `Bug report` pada `prompt-review` meminta cara reproduksi. Format §8 hanya meminta gejala dan nama tes. Untuk bug visual, §3 bahkan mengizinkan langkah reproduksi dan tangkapan layar sebagai pengganti tes. Informasi pemicu sudah tersedia di `## Design`.  
  fix: Tambahkan `Repro:` yang menunjuk langkah di `## Design`. Izinkan `Test:` menunjuk bukti reproduksi visual jika §3 memilih jalur tersebut.

- id: F6  
  severity: low  
  rule: POLICY.md item 3, review-loop langkah 3  
  path: docs/plans/2026-12-26-bug-report-before-approval.md:32  
  evidence: T2 meminta `APPROVED` pada “final commit”, tetapi berkas hasil T2 dan baris ledger baru tersedia setelah reviewer menjawab. Jika “final commit” berarti HEAD setelah pencatatan, syarat itu berulang tanpa akhir.  
  fix: Nyatakan kriteria T2 sebagai approval atas SHA perubahan terakhir yang tetap berlaku untuk HEAD menurut item 3.

- id: F7  
  severity: low  
  rule: bug-fix §7–§8  
  path: docs/plans/2026-12-26-bug-report-before-approval.md:31  
  evidence: Kedua pemeriksaan `rg` tetap lulus jika instruksi commit sebelum review dihapus. Keduanya hanya memeriksa keberadaan istilah, sedangkan tujuan T1 bergantung pada urutan commit.  
  fix: Tambahkan verifikasi urutan untuk putaran pertama dan satu `REVISE`. Periksa bahwa reviewer menerima SHA yang sudah memuat laporan terbaru.

- id: F8  
  severity: low  
  rule: Writing standard aturan 6, 8, 11  
  path: .agents/skills/bug-fix/SKILL.md:166  
  evidence: Kalimat “Send the diff … as `Bug report`” melampaui batas 20 kata untuk instruksi. Baris 170 menggabungkan dua tindakan berurutan dalam “Write and commit”. Baris 190 menaruh syarat perubahan laporan setelah instruksi.  
  fix: Pisahkan penyiapan input, commit laporan, dan peluncuran reviewer. Letakkan kondisi pembaruan laporan di awal instruksi.

Coverage: [Certain] Saya memeriksa seluruh 129 baris diff `c8ee9327..99970271`, termasuk plan mini dan `bug-fix` §7–§8. Saya mencocokkannya dengan `branch-finish` §1 dan §3, POLICY items 3–4, flow §7, `review-loop`, `prompt-review`, dan standar penulisan. Baris `review-CODE` menyediakan verdict, SHA, jumlah temuan terbuka, dan rujukan berkas. Konflik Fast finish layak menjadi tindak lanjut terpisah karena flow §2.1 mengatur tier Fast.

Limitations: Review ini menilai instruksi tertulis. Sesuai permintaan, saya tidak menjalankan tes atau gate. Hasil T1 berasal dari catatan pembuat.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | §8 step 2: commit the fix first, run the affected §7 checks, then commit the updated report with the new SHA and output, then send that HEAD |
| F2 | Accepted | The close-out runs once, before the first report (step 1). A later round records its lesson in its fix commit (L032) and updates `Lessons:` |
| F3 | Accepted, narrowed | Ship: the readiness stays at "Ready for PR"; `POLICY.md` decides the merge; the decision is a ledger row. Continue: named as a user exception to `prompt-review.md` rule 5; the decision goes into the report and is committed before the next round. The gap that `POLICY.md` item 3 lists no "hotfix ship" option existed before this change; out of scope |
| F4 | Accepted | Reviewer `none`: the same security gate and close-out; the PR body says so and the user approves the PR (`POLICY.md` item 3); the report is the evidence |
| F5 | Accepted | Template gets `Repro:`; `Test:` allows the §3 rendering-only evidence (steps and screenshots) |
| F6 | Accepted | T2 Verification: APPROVED on the last commit that changes a reviewed file; later commits add only review files and ledger rows |
| F7 | Accepted | T1 Verification adds a grep for the three order steps |
| F8 | Accepted | §7 item 2 split into short sentences, one action each; the condition of step 2 comes first |

Candidate lessons: none new.
