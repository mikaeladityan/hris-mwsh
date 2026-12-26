# Design review r1 — plan mini Coverage line

- Reviewed commit: `fa84d1b4` (branch `docs/plan-mini-coverage`, base `staging` `d303e65f`)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 1
- Fix commits: `31a45785` (template, lesson) and the commit that adds this file (plan)

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] Template meminta satu putaran pertanyaan per kategori `Missing`, dan aturan L617 mencakup plan mini Bug. Template dan plan yang ditinjau sama-sama memenuhi batas 10 baris.

Findings:

- id: F1  
  severity: medium  
  rule: `feature-discovery` → Fast  
  path: `.agents/skills/feature-plan/templates/plan-mini.md:20`  
  evidence: Frasa `for each Missing category` meminta dua putaran jika dua kategori berstatus `Missing`. `feature-discovery` membatasi Fast pada satu putaran. Plan baris 18 mengulang aturan per kategori.  
  fix: Gunakan `If any categories are Missing, ask about them in one round.` pada template dan plan.

- id: F2  
  severity: medium  
  rule: Flow §2 → Fast, Bug  
  path: `docs/lessons/L617-plan-mini-coverage-categories.md:16`  
  evidence: Perintah `Write the plan mini Coverage line` berlaku untuk semua plan mini. Indeks L617 mengulangnya. Flow §2, template, dan `feature-plan` membatasi kewajiban tersebut pada Fast.  
  fix: Tambahkan `Fast` sebelum `plan mini` pada aturan L617 dan entri indeksnya.

- id: F3  
  severity: medium  
  rule: `feature-plan` → Plan mini step 2  
  path: `docs/plans/2026-12-26-plan-mini-coverage.md:21`  
  evidence: Plan mencantumkan semua 13 kategori tepat sekali. Namun, template menyediakan `Partial — <ids or none>` dan `Missing — <ids or none>`. Plan menghilangkan kedua kelompok tersebut.  
  fix: Tambahkan `Partial — none` dan `Missing — none` pada baris yang sama.

- id: F4  
  severity: medium  
  rule: `coverage.md` §1 → C12  
  path: `docs/plans/2026-12-26-plan-mini-coverage.md:21`  
  evidence: `C12 (coverage.md §1)` merujuk pada definisi kriteria. Status `Clear` memerlukan bukti bahwa istilah tercantum dalam `docs/product-context.md` atau telah disetujui pengguna.  
  fix: Cantumkan sumber yang memenuhi C12. Jika perubahan hanya memakai istilah alur kerja, pindahkan C12 ke `N/A` dengan alasan tersebut.

- id: F5  
  severity: low  
  rule: `feature-plan` → Task rules → Files  
  path: `docs/plans/2026-12-26-plan-mini-coverage.md:27`  
  evidence: Kolom `Files` T1 hanya menyebut template dan `SKILL.md`. Diff juga menambahkan L617 dan mengubah indeks pelajaran. Ledger baris 62 mengaitkan L617 dengan T1.  
  fix: Cantumkan berkas L617 dan indeksnya pada T1 agar daftar berkas sesuai dengan ledger.

- id: F6  
  severity: low  
  rule: Writing standard §6  
  path: `.agents/skills/feature-plan/templates/plan-mini.md:18`  
  evidence: Kalimat perintah `Group the categories … by status` menyertakan seluruh contoh empat kelompok sebelum titik pada baris 20. Kalimat tersebut melampaui 20 kata.  
  fix: Akhiri perintah setelah `by status`. Tampilkan contoh sebagai baris format tersendiri dalam batas 10 baris.

Coverage: Saya memeriksa flow §2, kedua skill, `coverage.md` §1, template, plan, L617, indeks, dan keberadaan enam plan rujukan. Bagian `## Design` menempati baris 12–21 pada template dan 13–22 pada plan, termasuk judul dan baris kosong.

Limitations: Tinjauan bersifat statis pada `fa84d1b4`. Hasil tes dan gate dalam ledger tidak diverifikasi ulang, sesuai instruksi.

## Dispositions

| ID | Decision | Fix |
|---|---|---|
| F1 | Accepted | Template and plan: "If any category is Missing, ask about all of them in one round" |
| F2 | Accepted | L617 rule and its index row say "Fast plan mini" |
| F3 | Accepted | The plan's `Coverage:` line lists `Partial — none` and `Missing — none` |
| F4 | Accepted | C12 moves to `N/A`: workflow text only, no product term |
| F5 | Accepted | T1 `Files` lists L617 and the lessons index |
| F6 | Accepted | The template instruction ends after "by status"; the format is its own sentence |

Candidate lessons: none new.
