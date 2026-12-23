# L609 — A worker screenshot was a copy of another state

Date: 2026-12-24 · Area: process · Source: browser · Status: active
Keywords: screenshot, worker, browser, evidence, duplicate, md5, qa

## Symptom

A browser QA worker stopped at its usage limit and left two screenshots. The file `03-talenta-fields-missing.png`
had the same MD5 as `01-idle.png`. It showed the idle page, not the Talenta fields.

## Cause

The worker copied the temporary file of an earlier `orca screenshot` call instead of the file of its latest call.
The file name named the wanted state, so the name alone looked like evidence.

## Rule

Open or hash each worker screenshot before you cite it; a copied file can repeat another state.

## Guard

None yet. Follow-up: add the rule to the evidence rules of `docs/qa/README.md` on a docs branch. This branch
was past its CODE approval, so it adds only records.

## Evidence

Ledger row `browser | T21 | claude:claude-haiku-5-5 (orca ctx_fb0702934115)` in
`docs/plans/2026-12-24-employee-import-platform.md`. The rerun in this session replaced the file (BB30 of
`docs/qa/2026-12-24-employee-import-platform.md`).
