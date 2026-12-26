# Design review r4 — branch auto-delete note

- Reviewed commit: `222bfa3e` (delta `70a6d1ea..222bfa3e`, scope-limited to the round 3 fix diff)
- Reviewer: Codex CLI (`codex exec -s read-only`, `CODEX_HOME=~/.codex`), model `gpt-6.2-astra`, effort `high`
- Stage: DESIGN (workflow docs), round 4
- Fix commit: `68e3bd00`

## Reviewer reply (verbatim)

Verdict: REVISE  
Summary: [Certain] F3, F15, F9, dan F16 sudah diperbaiki. Namun, instruksi baru mengarahkan pengguna menghapus branch meskipun SHA remote berbeda dari SHA head PR.

Findings:
- id: F17
  severity: medium
  rule: "-"
  path: .agents/skills/branch-finish/SKILL.md:269
  evidence: Sebelumnya, instruksi penghapusan mensyaratkan SHA yang sama. Kini “The user deletes it on GitHub” juga berlaku ketika langkah 2 menemukan commit baru.
  fix: Jika SHA berbeda, laporkan nama branch dan kedua SHA. Pertahankan branch. Jika SHA sama, serahkan keputusan penghapusan kepada pengguna. Selaraskan baris *Branch cleanup* di `github-tracking`.

Coverage: Saya memeriksa keempat temuan, kedua rujukan `github-tracking`, dan batas panjang kalimat pada seluruh teks tambahan. Kalimat pengganti di `POLICY.md` berisi 24 kata.  
Limitations: Penilaian terbatas pada cuplikan delta `70a6d1ea..222bfa3e`. Sesuai permintaan, saya tidak menjalankan tes atau gate.

## Dispositions

| ID | Decision | Fix in `68e3bd00` |
|---|---|---|
| F17 | Accepted | Setting off: at the head SHA, the agent reports name and SHA and the user decides; at another SHA, the agent reports the name and both SHAs and keeps the branch. `github-tracking` line 53 says the agent keeps the remote branch and the user decides |

Candidate lessons: none new.
