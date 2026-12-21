# Review: skills Go alignment — DESIGN r1

Stage: DESIGN (Workflow docs, flow §2.0) · Reviewer: codex:gpt-6-luna high, read-only · Reviewed commit: 328f874 · Diff: `git diff fec10c2..328f874` without `docs/plans` · Date: 2026-12-22

## Reviewer reply

```text
Verdict: REVISE
Summary: [Certain] The golden path checks preserve the reviewed Decision 6 checks, and the amendment retains the approved decision text. The changed guidance includes a sentence longer than the repo’s 20-word instruction limit.

Findings:
- id: F1
  severity: low
  rule: Writing standard
  path: docs/architecture/0019-golden-fixtures.md:141
  evidence: “It reads the set from `testdata/golden/`; Go ignores a `testdata` folder, so the runner cannot live there.” This instruction has 21 words.
  fix: Split it into two sentences, each with one instruction and at most 20 words.

Coverage: Plan mini; full supplied diff; `scripts/check-golden-fixtures.ts`; full `scripts/__tests__/check-golden-fixtures.test.ts`; ADR 0019 lines 1–60, 61–200, and 201–400; `scripts/check-skill-descriptions.ts` lines 20–125; `limits.go` lines 50–80; `validator.go` lines 1–60.

Limitations: I did not inspect files outside the requested list. No Git commands or tests were run.```

## Dispositions

| Finding | Disposition | Evidence |
|---|---|---|
| F1 low (ADR 0019 amendment sentence of 21 words) | Accepted; fixed in f3dbdc2 | The sentence is descriptive (limit 25), but the split costs nothing: "It reads the set from `testdata/golden/`." and "Go ignores a `testdata` folder, so the runner cannot live there." No lesson: a one-step slip |
