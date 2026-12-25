# Review: master data import review fixes — CODE round 1

- Reviewed commit: `6fdd7a5b` (base `origin/staging` `6c0943cb`)
- Reviewer: Codex CLI, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude-sonnet-5-5 (worker)
- Stage: CODE, five slices
- Verdict: **REVISE** (1 high, 5 medium, 5 low findings; every finding accepted and fixed in `a12a2cf6`)

The reviewer replied in Indonesian. The replies are summarized in English.

## Reply (summary)

Verdict: REVISE in four slices, APPROVED in one (slice 3, with a doc finding only).

| ID | Severity | Rule | Finding | Disposition | Fix commit |
|---|---|---|---|---|---|
| mdi-r1-r1-s0-F1 | medium | BR9, BR10, BR12 | `A,B` / `B,B > A` / `B,` is a valid chain, but `lookup` tries the deepest `B` first and marks a false cycle. | Fixed: match by full parent path first; the name walk is the fallback. Regression test in four row orders. | `25abf535` |
| mdi-r1-r1-s1-F1 | medium | BR50, BR56 | `Staf,=1` has a formula in the flag cell, so `Staf` never enters `seen`, and `staf,ya` passes with no `DUPLICATE_KEY`. | Fixed: only a formula in the name cell blocks the first occurrence. | `329f0c6a` |
| mdi-r1-r1-s1-F2 | medium | D09 | The 122-row test also passes with 122 INSERTs. | Fixed: one chunk of 500 rows and a statement trigger that counts INSERTs on `positions` (exactly 1). | `015995e4` |
| mdi-r1-r1-s2-F1 | high | S05 | An inactive or missing account gets an empty scope with no error, so `location-types` is still written. | Fixed: `actorCompanyScope` returns `active`; an inactive account fails every row with `NOT_PERMITTED` before the writer. Two tests. | `27ac8e59` |
| mdi-r1-r1-s2-F2 | low | J03 | The tag reflection test passes when `ByArgs` is off. | Fixed: integration test with the insert-only client, two emails, one live job. | `1dd745d6` |
| mdi-r1-r1-s3-F1 | low | BR51 | `flow.md` still says `ON CONFLICT … DO UPDATE` for mode `update`. | Fixed: text follows decision Q1 (new at preview means insert only; a conflict counts as `skipped`). | `e54fce44` |
| mdi-r1-r1-s4-F1 | medium | BR52 | T2 ledger row omits the two-jobs integration test. | Fixed in the plan. | `a12a2cf6` |
| mdi-r1-r1-s4-F2 | medium | D09 | T5 ledger row omits the INSERT count test. | Fixed in the plan. | `a12a2cf6` |
| mdi-r1-r1-s4-F3 | medium | AC84 | T7 does not state the run that is expired and has 0 valid rows. | Fixed: T7 names that run and `IMPORT_PREVIEW_EXPIRED`. | `a12a2cf6` |
| mdi-r1-r1-s4-F4 | low | – | The coordination note asks for the three callbacks to change in the same merge; the user decision keeps `Finish`. | Fixed: note and disposition M6 follow the user decision. | `a12a2cf6` |
| mdi-r1-r1-s4-F5 | low | – | The Record says 133 findings; Design says 143. | Fixed: Record says 143. | `a12a2cf6` |

Coverage (reviewer): `import_job` unique tag, execute and scope reads, division resolver, duplicate detection, slug index, route tests for 401 and expiry, flow docs, plan mini T1 to T8.

Limitations (reviewer): static review in five slices on `6fdd7a5b`; SQL of chunk writes and the lock code were outside some excerpts.

Candidate lessons: none new.
