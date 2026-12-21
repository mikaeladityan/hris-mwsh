# DESIGN review r1 — skills hygiene

Reviewed SHA: 8edea9e · Reviewer: Codex CLI 0.179.0, gpt-6-luna, effort medium, `-s read-only` · Author: Claude Code (opus worker) · Diff: e166720..8edea9e

Verdict: REVISE  
Summary: **[Certain]** Checker dan test telah dibaca lengkap, tetapi cakupan diff 142 file terpotong saat dibaca. Ada false pass yang dapat membuat CI melewatkan path rusak di skill.

Findings:
- id: F1
  severity: medium
  rule: -
  path: scripts/check-skill-descriptions.ts:39
  evidence: `PLACEHOLDER` mengabaikan seluruh path yang mengandung `<`, `>`, `{`, `}`, `*`, `?`, `|`, atau `\`. Akibatnya, kutipan seperti `` `docs/missing?.md` `` lolos tanpa pemeriksaan meski dapat merujuk ke file yang memang hilang; beberapa karakter tersebut juga sah dalam nama path.
  fix: Batasi pengecualian pada pola placeholder yang didukung, lalu periksa path literal yang tersisa.

Coverage: Membaca AGENTS.md, CLAUDE.md, ai-development-flow.md, writing-standard.md, plan mini, dan seluruh checker beserta test. Membaca diff, tetapi keluaran terpotong sebelum semua hunks dapat diperiksa.
Limitations: Tidak memeriksa semua perubahan file dalam diff karena batas keluaran. Tidak menjalankan git, tes, atau gate sesuai instruksi.

## Dispositions

- F1 (medium): accepted. A path with a placeholder or glob character must still have its literal prefix checked: the directory before the first placeholder character must exist. Fix dispatched to the worker.
- Coverage limitation: the reviewer read a truncated diff. Round 2 runs four slices (tooling and agent docs, backend skills, frontend skills, other skills) so each slice reads its whole diff.
