# Design review r1 — branch auto-delete note

- Reviewed commit: `14ab787a` (branch `docs/branch-auto-delete-note`, base `staging` `d5f6f6d9`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs). Prompt: inline excerpts (plan mini, diff, branch-finish §6, github-tracking, POLICY.md)
- Fix commit: `d82c0f60`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] `POLICY.md` mencatat nilai yang diverifikasi penulis. Namun, `branch-finish` masih dapat menghapus branch yang sudah hilang atau memulihkan branch yang masih ada.

Findings:

- id: F1  
  severity: medium  
  rule: -  
  path: .agents/skills/branch-finish/SKILL.md:252  
  evidence: “No output means GitHub deleted the branch.” Kegagalan jaringan juga dapat menghasilkan stdout kosong. Selain itu, pola `<branch>` dapat mencocokkan akhiran nama branch lain.  
  fix: Gunakan `git ls-remote --exit-code --refs origin "refs/heads/<branch>"`. Status 0 memberikan SHA, sedangkan status 2 berarti ref tidak ditemukan. Hentikan tindakan pada status lain.

- id: F2  
  severity: medium  
  rule: -  
  path: .agents/skills/branch-finish/SKILL.md:253  
  evidence: “A result that does not match `POLICY.md` means the record is stale.” Keberadaan satu ref tidak membuktikan nilai pengaturan repositori. Pengguna juga dapat menghapus atau memulihkan branch. L616:16 mensyaratkan pemeriksaan sebelum tindakan, tetapi §6 memakai pengaturan untuk menentukan pertanyaan sebelum push.  
  fix: Verifikasi `delete_branch_on_merge` sebelum menentukan pertanyaan. Setelah merge, gunakan hasil pemeriksaan ref untuk memilih tindakan. Nyatakan catatan usang hanya jika nilai pengaturan berbeda.

- id: F3  
  severity: medium  
  rule: -  
  path: .agents/skills/branch-finish/SKILL.md:253  
  evidence: “On `2`, restore the branch” tetap berlaku ketika ref masih ada. `gh.ts:386–390` membuat ref melalui `POST`. Sebaliknya, jalur `off` masih meminta penghapusan ketika ref sudah hilang. Jawaban `ya` mengulangi kegagalan PR #146.  
  fix: Untuk `2`, pulihkan ref yang hilang memakai `head` dari `pr view`. Jika SHA sudah sama, selesai. Jika berbeda, laporkan dan pertahankan ref. Pada jalur `off`, tanyakan penghapusan hanya jika ref masih menunjuk ke head PR.

- id: F4  
  severity: medium  
  rule: -  
  path: POLICY.md:45  
  evidence: “A user who wants to keep a branch says so before the merge” menjanjikan pemulihan tanpa syarat tracking. `github-tracking` melewati semua langkah pada `no` atau `tidak`. Di `branch-finish:251–256`, pembacaan ref dan instruksi cleanup juga tidak memiliki batas tracking yang jelas. Plan:12 mengecualikan alur cleanup baru untuk pekerjaan tanpa tracking.  
  fix: Batasi janji pemulihan pada pekerjaan dengan tracking. Di §6, nyatakan langkah mana yang berlaku untuk semua PR dan mana yang memerlukan tracking.

- id: F5  
  severity: high  
  rule: flow §2.0.1  
  path: POLICY.md:44  
  evidence: “GitHub deletes the head branch of a PR when the PR merges” juga mencakup PR rilis dari `staging` ke `main`. Flow §2.0.1 menetapkan `staging` sebagai branch permanen. `POLICY.md:38` menyatakan bahwa perlindungan server belum diperiksa.  
  fix: Batasi petunjuk cleanup pada branch pekerjaan. Untuk PR rilis, pastikan aturan server mempertahankan `staging` sebelum merge.

- id: F6  
  severity: medium  
  rule: -  
  path: .agents/skills/github-tracking/SKILL.md:84  
  evidence: Kedua skill menyalin nilai `on`, tetapi instruksi perubahan hanya menyebut `POLICY.md`. Setelah beralih ke `off`, `branch-finish:240` dan `github-tracking:84` masih menyatakan “Today it is on”.  
  fix: Simpan nilai dan tanggal pemeriksaan hanya di `POLICY.md`. Tulis kedua jalur secara kondisional dalam skill.

- id: F7  
  severity: low  
  rule: -  
  path: .agents/skills/branch-finish/SKILL.md:256  
  evidence: `git branch -d` memerlukan nama branch. Perintah juga gagal ketika branch pekerjaan masih aktif di worktree. §6 tidak memberi langkah untuk kondisi itu.  
  fix: Setelah persetujuan pengguna, pastikan branch tidak aktif di worktree mana pun. Gunakan `git branch -d <branch>`.

- id: F8  
  severity: medium  
  rule: POLICY.md → Manual merge rule, item 3  
  path: docs/plans/2026-12-26-branch-auto-delete-note.md:62  
  evidence: `Lessons: PENDING` masih tercatat meski L616 sudah tersedia. Mengisi kolom ini setelah persetujuan mengubah `## Record`. Pengecualian untuk perubahan plan hanya mencakup penambahan baris ledger.  
  fix: Isi `Lessons: L616` beserta pelajaran lain yang berlaku sebelum mengajukan commit untuk persetujuan akhir.

- id: F9  
  severity: low  
  rule: Writing standard 1, 6, 8, 13  
  path: docs/plans/2026-12-26-branch-auto-delete-note.md:20  
  evidence: Instruksi “replace … with the setting … and what it does” melebihi 20 kata. L616:16 menggabungkan “check” dan “report” sebagai dua tindakan berurutan. `branch-finish:251` tidak memberi kata kerja pada langkah `pr view`. Untuk jawaban penghapusan yang sama, `github-tracking:101` memakai `yes`, sedangkan `branch-finish:255` memakai `ya`.  
  fix: Pendekkan instruksi plan. Pisahkan pemeriksaan dan pelaporan. Gunakan “Run `pr view --number <n>`” dan seragamkan jawaban menjadi `ya`.

- id: F10  
  severity: low  
  rule: -  
  path: docs/plans/2026-12-26-branch-auto-delete-note.md:33  
  evidence: Backtick literal dalam pola `'on_merge` as off'` menutup rentang kode Markdown sebelum perintah `rg` selesai. Pemeriksaan positif juga hanya menghitung nama pengaturan. Nilai `off` yang keliru tetap lolos.  
  fix: Gunakan pembatas dua backtick untuk perintah tersebut. Sesuaikan pemeriksaan positif agar memverifikasi nilai yang tercatat pada tanggal pemeriksaan.

Coverage: Plan mini, diff `d5f6f6d9..14ab787a`, `POLICY.md`, `branch-finish` §6 dan Never, `github-tracking` Gate, Moments dan Branch cleanup, serta L616. Pemeriksaan mencakup keluaran `pr view`, implementasi `branch restore`, izin agen, aturan branch permanen, validitas persetujuan, dan standar penulisan.

Limitations: Nilai pengaturan GitHub dan hasil PR #146 berasal dari bukti penulis. Perlindungan server belum terverifikasi. Sesuai permintaan, saya tidak menjalankan tes, gate, atau tindakan cleanup.

## Dispositions

| ID | Decision | Fix in `d82c0f60` |
|---|---|---|
| F1 | Accepted | Step 2 runs `git ls-remote --exit-code --heads origin "refs/heads/<branch>"`: exit 0 = exists, exit 2 = gone, any other exit = stop |
| F2 | Accepted | Step 3 says a result that does not fit "may be stale", and asks the user to check the setting before an edit of `POLICY.md` |
| F3 | Accepted | Restore only on exit 2; on exit 0 with the head SHA do nothing; another SHA is reported. The off path asks `hapus branch?` only on exit 0 with the head SHA |
| F4 | Accepted | `POLICY.md` limits the keep question to jobs with GitHub tracking. §6 names the steps for every PR and the steps that need tracking |
| F5 | Accepted, changed | Checked 2026-12-26: `staging` and `main` are not protected, 0 rulesets, default branch `staging`. GitHub docs name only branch protection rules and repository rules as a stop for the automatic deletion; the default branch is not named. `POLICY.md` now says: protect `staging` or turn the setting off before the first release PR merges. The GitHub setting change itself is a user decision (out of scope) |
| F6 | Accepted | The value and the check date live only in `POLICY.md` → Repository settings. Both skills point there and keep both paths |
| F7 | Accepted | The local branch: ask; on `ya`, switch every worktree away, then `git branch -d <branch>` |
| F8 | Accepted | Plan `## Record` → `Lessons: L616` before the final round |
| F9 | Accepted | Plan Design lines shortened; L616 rule is one action; step 1 starts with "Run"; `github-tracking` uses `ya` |
| F10 | Accepted | Plan Verification uses double-backtick spans; the positive control checks the value `` `delete_branch_on_merge`: on `` |

Extra fix found while checking F5: `POLICY.md` said the GitHub default branch is `main`. The API says `staging`. Fixed in the same commit.

Candidate lessons: none new. F1–F3 and F6 are the cause L616 already records (a recorded setting used without a live check).
