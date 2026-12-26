# Design review r2 — branch auto-delete note

- Reviewed commit: `2730bd33` (delta `14ab787a..2730bd33`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 2
- Fix commits: `ede9e9fc`, `d249750c`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Pada jalur `off`, perintah hapus masih dapat menghapus commit baru setelah pengguna memberi persetujuan. Alur itu juga menawarkan penghapusan `staging` setelah PR rilis.

Findings:

- id: F1
  severity: medium
  rule: F1 putaran 1
  path: .agents/skills/branch-finish/SKILL.md:254
  evidence: Pola `git ls-remote` juga dapat cocok pada akhiran nama ref. Pola `refs/heads/topic` juga cocok dengan `refs/heads/archive/refs/heads/topic`. Exit 0 belum membuktikan ref yang diminta ada.
  fix: Bandingkan kolom nama ref dengan `refs/heads/<branch>` secara utuh. Gunakan hanya SHA dari baris yang cocok persis.

- id: F3
  severity: high
  rule: F3 putaran 1
  path: .agents/skills/branch-finish/SKILL.md:266
  evidence: Pemeriksaan SHA terjadi sebelum pertanyaan `hapus branch?`. Jika kontributor mendorong commit selama pengguna menjawab, `git push origin --delete <branch>` dapat menghapus head baru.
  fix: Ikat penghapusan ke SHA yang disetujui dengan `git push --force-with-lease=refs/heads/<branch>:<head-sha> origin :refs/heads/<branch>`. Laporkan penolakan jika head berubah.

- id: F5
  severity: medium
  rule: F5 putaran 1
  path: POLICY.md:49
  evidence: Kutipan GitHub menyatakan aturan perlindungan *dapat* mencegah penghapusan. Kata `only` menyiratkan daftar lengkap. Kutipan itu tidak menetapkan perilaku untuk branch default.
  fix: Hapus `only`. Nyatakan perlindungan `staging` sebagai tindakan pencegahan sebelum PR rilis.

- id: F9
  severity: low
  rule: Writing standard
  path: .agents/skills/branch-finish/SKILL.md:268
  evidence: Satu kalimat memerintahkan dua tindakan, yaitu memindahkan setiap worktree dan menjalankan `git branch -d`. Baris 264 juga menggabungkan `report` dan `keep`.
  fix: Tulis setiap tindakan dalam kalimat tersendiri. Pertahankan syarat `ya` untuk kedua langkah lokal.

- id: F11
  severity: high
  rule: Workflow §2.0.1
  path: .agents/skills/branch-finish/SKILL.md:265
  evidence: `POLICY.md` mengizinkan pengaturan `off` sebelum PR rilis. Setelah rilis, `staging` yang masih menunjuk ke SHA head memenuhi syarat pertanyaan hapus. Langkah lokal juga mencakup `staging`.
  fix: Kecualikan `main` dan `staging` dari penghapusan remote dan lokal sebelum mengajukan pertanyaan apa pun.

- id: F12
  severity: medium
  rule: -
  path: .agents/skills/branch-finish/SKILL.md:251
  evidence: Instruksi berlaku untuk setiap PR, tetapi pencarian selalu memakai `origin`. Untuk PR dari fork, nama branch dan SHA dapat sama pada dua repositori.
  fix: Periksa identitas repositori head PR sebelum mengakses ref. Lewati pembersihan pada `origin` jika head berasal dari fork.

- id: F13
  severity: low
  rule: -
  path: POLICY.md:42
  evidence: Frasa `Branch protection and rulesets: none` mencakup seluruh repositori. Bukti hanya mencakup status perlindungan `main` dan `staging`, serta jumlah ruleset repositori.
  fix: Sebutkan kedua branch yang diperiksa. Catat jumlah ruleset secara terpisah.

- id: F14
  severity: low
  rule: F3 putaran 1
  path: .agents/skills/github-tracking/SKILL.md:102
  evidence: Frasa `asks ... after each merge` bertentangan dengan §6. Saat pengaturan `off`, §6 meminta persetujuan hanya jika ref masih ada pada SHA head PR.
  fix: Rujuk langsung ke syarat penghapusan dalam `branch-finish` §6. Selaraskan juga kalimat `When it is off` pada bagian yang sama.

Coverage: Saya mencocokkan F1–F10 dengan delta `14ab787a..2730bd33`. Perbaikan F2, F4, F6, F7, F8, dan F10 sesuai dengan disposisi. Saya juga memeriksa perubahan kebijakan, kedua skill, L616, indeks pelajaran, dan rencana.

Limitations: Penilaian memakai cuplikan dan fakta API yang diberikan. Saya tidak mengulang pemeriksaan API, menjalankan perintah Git, tes, atau gate.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | Step 2 reads only the line whose ref column is exactly `refs/heads/<branch>`; no such line counts as gone. Probe in a scratch repo: after the delete of `topic`, `git ls-remote --exit-code --heads <remote> refs/heads/topic` still exited 0 because `refs/heads/archive/refs/heads/topic` matched |
| F3 | Accepted, changed | The suggested `git push --force-with-lease=...` is denied by `.claude/settings.json:71` (`Bash(git push * --force*)`). Instead, step 2 runs again after the `ya`, and `git push origin --delete <branch>` runs only when the branch is still at the head SHA. A push in the seconds between the check and the delete stays possible; the setting is on today, so this path is a fallback |
| F5 | Accepted | `POLICY.md` drops "only", says the docs are silent on the default branch, and names the protection of `staging` as a precaution |
| F9 | Accepted | One action per sentence in the local-branch step and the other-SHA case |
| F11 | Accepted | §6 opens with "Never delete `main` or `staging`: skip the branch steps below for them" |
| F12 | Rejected | `branch-finish` §5 opens every PR from a branch of `origin` (`git push -u origin <branch>`, then `pr create --head <branch>`). The head of a PR this skill handles is never a fork |
| F13 | Accepted | `POLICY.md` splits "Branch protection" (`main`, `staging`) and "Rulesets" (0) |
| F14 | Accepted | `github-tracking` points to `branch-finish` §6 → Setting off instead of "asks after each merge" |

Candidate lessons: the reviewer proposed a command that the agent permissions deny. No new lesson: `.agents/prompt-review.md` already lists "commands the agent permissions would block" as a check; the author caught it before the commit.
