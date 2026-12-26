# Design review r3 — branch auto-delete note

- Reviewed commit: `70a6d1ea` (delta `2730bd33..70a6d1ea`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 3 (review cap 3 reached; one scope-limited round on the fix diff follows, review-loop step 7)
- Fix commit: `0aa1c0ad`

## Reviewer reply (verbatim)

Verdict: REVISE
Summary: [Certain] F3 masih terbuka. Pemeriksaan SHA kedua memperpendek jeda, tetapi `git push origin --delete <branch>` tetap dapat menghapus commit yang masuk setelah pemeriksaan.

Findings:
- id: F3
  severity: high
  rule: -
  path: .agents/skills/branch-finish/SKILL.md:269
  evidence: Aturan Claude mendukung alasan penulis menghindari `--force-with-lease`. Namun, jika kontributor melakukan push setelah langkah 2, perintah hapus dapat menghapus cabang pada SHA baru.
  fix: Hapus cabang hanya jika operasi penghapusan memeriksa SHA yang disetujui secara atomik. Jika izin agen menghalanginya, pertahankan cabang dan beri tahu pengguna.

- id: F15
  severity: medium
  rule: -
  path: .agents/skills/branch-finish/SKILL.md:269
  evidence: Setelah jawaban `ya`, pemeriksaan kedua dapat menemukan cabang sudah hilang. Instruksi `Otherwise, report the new SHA` meminta SHA yang tidak tersedia.
  fix: Jika cabang sudah hilang, laporkan hasil itu dan akhiri langkah penghapusan. Laporkan SHA baru hanya jika cabang masih ada.

- id: F9
  severity: low
  rule: Writing standard
  path: .agents/skills/branch-finish/SKILL.md:269
  evidence: Penulis sudah memisahkan tindakan untuk cabang lokal. Namun, `report the new SHA and keep the branch` kembali menggabungkan dua tindakan untuk SHA yang berbeda.
  fix: Gunakan dua kalimat. `Report the new SHA. Keep the branch.`

- id: F16
  severity: low
  rule: Writing standard
  path: POLICY.md:44
  evidence: Kalimat yang dimulai dengan `Effect of the two lines above` berisi 31 kata. Batas kalimat deskriptif adalah 25 kata.
  fix: Hapus frasa `Effect of the two lines above:`. Kalimat yang dimulai dengan `GitHub` berisi 24 kata.

Coverage: F1, F5, F11, F13, dan F14 sudah diperbaiki. F9 masih menyisakan satu instruksi majemuk. Penolakan F12 didukung oleh §5, yang mengirim cabang ke `origin` lalu memakai cabang itu sebagai head PR.

Limitations: Pemeriksaan mencakup delta `2730bd33..70a6d1ea` dan bukti yang diberikan. Sesuai permintaan, saya tidak menjalankan tes atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F3 | Accepted | Setting off: the agent does not delete the remote branch. It tells the user the branch name and SHA; the user deletes it on GitHub. No delete command remains in §6 |
| F15 | Accepted | Resolved by F3: no second check and no "report the new SHA" instruction remain |
| F9 | Accepted | Resolved by F3: the compound instruction is gone |
| F16 | Accepted | `POLICY.md` drops "Effect of the two lines above:" |

Twin files: `github-tracking` lines 53 and 92 no longer say "ask `hapus branch?`"; both point to `branch-finish` §6 → Setting off.

Candidate lessons: none new.
