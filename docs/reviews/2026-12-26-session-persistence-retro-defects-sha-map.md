# SHA map — history rewrite of bugfix/session-persistence-retro-defects

- Date: 2026-12-26
- Reason: `scripts/check-commit-msg.ts` rejects the scope `(me,settings)`; the regex allows no comma (L621).
- Change: `git filter-branch --msg-filter` replaced `test(me,settings):` with `test(me/settings):` in 2 subjects. No other message or file changed.
- Proof: each new commit has the same tree as its old commit (checked for all 55 pairs). An approval on an old SHA holds for its new SHA (`POLICY.md` → Manual merge rule, item 3: same content).
- The docs on this branch now cite the new SHAs. This table maps them back.

| Old | New | Subject |
|---|---|---|
| `93c11429` | `08e08c41` | test(me/settings): CODE r2 I assert the 500 message on all three answers |
| `5192f568` | `c57f63e4` | test(migrations): CODE r2 K keep a NULL-stamp target account in the rollback SQL test |
| `eb962989` | `d78f5a6a` | test(auth): CODE r2 E, F, L match the account lock key, drop prodRead, fix the AC5 comment |
| `4e08a809` | `0df90559` | docs(review): CODE r2 Q reword the rollback sentence |
| `5aead7bb` | `260a9f8b` | test(me): CODE r2 H assert the seeded row of famA stays live and its session stays open |
| `0a964647` | `c24db094` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `eabb140d` | `b3e291f2` | docs(plan): be track merged |
| `f3d1cfa9` | `5c82588a` | docs(auth): records of the session persistence retro defects; L618, L619, L620 |
| `a2eddf8f` | `9cbf5ab9` | docs(auth): records of the session persistence retro defects; L618, L619, L620 |
| `b367d02e` | `f367c5ef` | docs(plan): hand-off T15 |
| `2eb36d80` | `d087827b` | docs(plan): O7 baseline green |
| `9536d4bb` | `b36d5a92` | docs(reviews): session persistence retro defects CODE branch r1 and dispositions |
| `4d67a565` | `36ecfb58` | docs(plan): launch CODE branch r1 fix 4 |
| `dbc5f014` | `884feac2` | docs(contract): CODE branch r1 refresh 401 text for an active account |
| `8364ba8c` | `6b58dd62` | test(auth): CODE branch r1 SR-AC4 host clock at the retry, lock test cleanup, rollback precision, lows |
| `154e8006` | `969a4174` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `84d5518f` | `52ac7362` | docs(plan): ledger fix 4, merged |
| `c647d3bc` | `ef949dc2` | docs(reviews): session persistence retro defects CODE branch r2 and dispositions |
| `64c32fe6` | `fd2441b6` | docs(plan): launch CODE branch r2 fix 5 |
| `7cb79aba` | `41282c47` | fix(auth): CODE branch r2 inactive account with a gone session has no session code |
| `91fcf2f5` | `e70fb629` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `3fc6ce9e` | `5ba3c700` | docs(plan): ledger fix 5, merged |
| `fc21b475` | `ec5936c4` | docs(reviews): session persistence retro defects CODE branch r3 approved |
| `0f654392` | `5974f1b1` | docs(plan): launch the QA final review agents |
| `35f92faa` | `97894d32` | docs(plan): launch QA fix 6 |
| `8fb0c0ca` | `e84ec79c` | test(me/settings): assert the wrong-password message (SR-AB4) |
| `c4b1b038` | `79f4b822` | docs(review): security re-review of the post-T12 commits |
| `4c519345` | `d9695781` | docs(review): record the re-review scan result |
| `7914422f` | `7505c1d2` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `ecc58ee8` | `8a57feb6` | docs(plan): ledger QA fix 6, merged |
| `3b941e34` | `c3c4445f` | docs(reviews): session persistence retro defects CODE branch r4 approved |
| `8a3d5958` | `ce0d6601` | docs(qa): QA report of the session persistence retro defects |
| `a78f6ead` | `3ceb8255` | docs(plan): QA rows T16-T18 |
| `ea72af33` | `9d0dc9b3` | docs(reviews): session persistence retro defects QA final r1 and dispositions |
| `8d3d9ecb` | `e02b928d` | docs(plan): launch QA fix 7 |
| `51b8f6f2` | `8d418038` | docs(qa): QA review r1 F2, F3, F5-F8 |
| `449d722e` | `c535fe9d` | test(auth): SR-AC6 one commit for the end and its follow-ups (QA F1) |
| `290aeba3` | `7b2647ea` | test(rbac): SR-BR1 stamp follows the clock from a stamp in the past (QA F4) |
| `34397786` | `cc68382f` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `0466ff74` | `08d469a1` | docs(plan): ledger QA fix 7, merged |
| `4818051b` | `89860e15` | docs(reviews): session persistence retro defects CODE branch r5 and disposition |
| `56a6a0b6` | `2c6bfdbe` | docs(plan): launch fix 8 |
| `13b37409` | `6c385b3f` | test(auth): SR-AC6 count every LOGOUT entry of the account (CODE branch r5) |
| `9701e12c` | `2f435818` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `9591be4b` | `507f60a6` | docs(plan): ledger fix 8, merged |
| `3227aea9` | `40110430` | docs(reviews): session persistence retro defects CODE branch r6 approved |
| `ac3e268f` | `74de9b30` | docs(qa): cite the QA fix 7 and fix 8 tests; code review r5 and r6 |
| `d3826d03` | `ad41fa68` | docs(qa): QA final review r2 approved; wording fixes |
| `a6ff401e` | `7c9fabac` | docs(qa): user black box sign-off; Q3 and Q4 go to QA fix 9 |
| `4b52b942` | `68edd0f3` | docs(plan): launch QA fix 9 |
| `5bbc8e23` | `2b306e8e` | fix(auth): a refresh end with a gone account rolls back (QA Q3) |
| `64c81fd0` | `bb536191` | test(auth): skewed host clock on the 401 side of the idle end (QA Q4) |
| `005571f9` | `b27ea5a5` | Merge branch 'bugfix/session-persistence-retro-defects-be' into bugfix/session-persistence-retro-defects |
| `fe268223` | `12b96b36` | docs(plan): ledger QA fix 9, merged |
| `f28bd0ed` | `c3970909` | docs(qa): Result PASS after QA fix 9; CODE review r7 |
