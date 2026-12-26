# Design review r1 — plan mini ledger last

- Reviewed commit: `c32a2e26` (branch `docs/plan-mini-ledger-last`, base `staging` `b0ffd2fa`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 1
- Fix: the commit that adds this file

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Urutan baru memenuhi flow §7 dan tetap kompatibel dengan pembaca yang diperiksa. Plan mini masih memerlukan bukti verifikasi di `## Record` sebelum persetujuan DESIGN.

Findings:

- id: F1  
  severity: medium  
  rule: Flow §2.1, Manual merge rule item 3  
  path: docs/plans/2026-12-26-plan-mini-ledger-last.md:47  
  evidence: `## Record` hanya memuat `QA report:` dan `Lessons:`. Flow §2.1 mewajibkan hasil verifikasi Fast di bagian itu dan di PR. Penulis sudah memberikan hasil tiga pemeriksaan. Jika hasil baru ditambahkan ke `## Record` setelah persetujuan, pemeriksaan `sed` pada `POLICY.md:86` akan mendeteksi perubahan.  
  fix: Catat hasil T1 di `## Record`, termasuk pemeriksaan urutan heading. Ajukan commit tersebut untuk review, lalu cantumkan hasilnya di PR.

- id: F2  
  severity: low  
  rule: Flow §2, tabel Tier  
  path: docs/plans/2026-12-26-plan-mini-ledger-last.md:13  
  evidence: `docs/ai-development-flow.md:187` mensyaratkan baris `Coverage:` dalam `## Design` untuk tier Fast. Bagian tersebut menyebut pembaca template, tetapi tidak memuat baris itu.  
  fix: Ringkas pemeriksaan urutan heading dan kompatibilitas pembaca dalam satu baris `Coverage:`.

- id: F3  
  severity: low  
  rule: L493  
  path: docs/plans/2026-12-26-plan-mini-ledger-last.md:19  
  evidence: Referensi `plan-mini.md:42-60` melewati akhir file. Template berakhir pada baris 56 di `b0ffd2fa` dan `c32a2e26`.  
  fix: Gunakan rentang `42-56` atau rujuk kedua bagian melalui nama heading.

- id: F4  
  severity: low  
  rule: Manual merge rule item 3  
  path: docs/plans/2026-12-26-plan-mini-ledger-last.md:17  
  evidence: Frasa “a Record edit” terlalu luas. Pada urutan lama, penambahan baris `|...` dapat lolos. Penggantian baris menghasilkan baris diff `-|...`, yang terdeteksi oleh filter kedua.  
  fix: Gunakan kalimat yang tepat untuk kasus tersebut. `With the old order, both checks can pass when someone appends a table row under Record.`

- id: F5  
  severity: low  
  rule: -  
  path: docs/plans/2026-12-26-plan-mini-ledger-last.md:30  
  evidence: Kriteria T1 hanya meminta `Ledger` tercetak terakhir. Kriteria itu juga terpenuhi jika `## Record` terhapus atau heading terakhir berbunyi `## Ledger notes`. Pembaca `lastHandOff` memerlukan heading persis `## Ledger`.  
  fix: Bandingkan dua heading terakhir secara utuh dengan `## Record` lalu `## Ledger`.

Coverage: Saya memeriksa seluruh diff 96 baris `b0ffd2fa..c32a2e26`, template, plan mini, aturan merge, standar penulisan, dan sumber temuan F3 sebelumnya. `lastHandOff` menerima kedua urutan. `qaReportOf`, parser tabel tugas, `feature-execute`, dan `branch-finish` dapat membaca data yang diperlukan setelah perubahan. Keputusan mempertahankan 42 plan historis sesuai lingkup. Konflik Bug layak ditangani terpisah karena penulisan `Review:` dan `Lessons:` setelah persetujuan sudah memicu pemeriksaan pada urutan lama.

Limitations: Sesuai permintaan, saya tidak menjalankan tes atau gate. Hasil pemeriksaan berasal dari penulis. Jumlah 42 plan berasal dari lingkup yang diberikan.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | `## Record` holds the T1 verify output; the PR repeats it |
| F2 | Accepted | `## Design` ends with a `Coverage:` line. Observation: the plan mini template has no `Coverage:` placeholder although flow §2 asks for it; out of scope here |
| F3 | Accepted | The Design names the sections by heading, not by a line range |
| F4 | Accepted | "both checks pass when someone appends a table row under `## Record`" |
| F5 | Accepted | T1 Verification: `grep -e '^## '` on the template; the last two lines are `## Record`, then `## Ledger` (no pipe in a table cell, L159) |

Candidate lessons: none new.
