# DESIGN review r3 — skills hygiene

Reviewed SHA: 4dd1a54 · Reviewer: Codex CLI 0.179.0, gpt-6-luna, effort medium, `-s read-only` · Delta: 54731a3..4dd1a54

Verdict: REVISE  
Summary: [Certain] Empat temuan ronde 2 yang tercakup dalam delta sudah diperbaiki. Temuan s2b-F2 masih terbuka: contoh `.routes.test.ts` yang disebut plan tidak ada di `apps/api/src/test`, dan contoh baru `.route.test.ts` yang diberikan juga tidak cocok dengan file route test nyata.

Findings:
- id: F1
  severity: medium
  rule: T01/T02
  path: .agents/skills/backend-module/SKILL.md:50
  evidence: Delta menyebut `src/test/me/notification/notification.routes.test.ts` sebagai contoh nyata, tetapi pencarian file di `apps/api/src/test` tidak menemukan file itu. Yang ada ialah `src/test/activity-log/route.test.ts`; nama ini tidak cocok dengan contoh `division.route.test.ts` atau klaim bahwa `.routes.test.ts` digunakan repo.
  fix: Periksa nama file test route yang benar di repo, lalu selaraskan pola dan contoh. Jangan menyebut contoh sebagai file nyata jika file tersebut tidak ada.

Coverage: Membaca seluruh delta, plan mini, disposition ronde 2, dan mencocokkan nama test route yang disebut terhadap file di `apps/api/src/test`. Temuan s1-F1, s2a-F1, s2a-F2, dan s2b-F1 telah diperbaiki; delta tidak menambah defect lain yang teridentifikasi.
Limitations: Tidak menjalankan tes atau gate, sesuai instruksi.

## Dispositions

- F1 (medium): rejected. `apps/api/src/test/me/notification/notification.routes.test.ts` exists at 4dd1a54
  (`find apps/api/src/test -name "*route*test.ts"` lists it), next to 14 `*.route.test.ts` files such as
  `apps/api/src/test/rbac/division.route.test.ts`. `backend-module/SKILL.md:50` names both real forms with real
  examples. The round-2 disposition of s2b-F2 cited a file that does not exist; the author's fix corrected it.

Result: every round-2 finding is fixed; the only round-3 finding is rejected with evidence. No high or medium
finding is open, so the loop closes (`orchestrator/references/review-loop.md` step 3).
