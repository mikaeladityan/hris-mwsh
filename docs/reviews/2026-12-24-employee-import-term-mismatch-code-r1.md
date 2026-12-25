# Review: employee import term mismatch — CODE round 1

- Reviewed commit: `95ac2067` (full branch diff `6c0943cb..95ac2067`, 10 files)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude:claude-sonnet-5-5
- Stage: CODE
- Verdict: **APPROVED** (three low findings)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: APPROVED. The fix targets the root cause. The import messages now use "mode kerja", as the glossary says. The regression test compares the column label with the production messages and fails for the old text.

Findings, all low:

- F1: `import-term.test.ts:21`. The list `all` skips the two `work_arrangement` validation messages of the shared schema. If one of them says "Pola kerja" again, the test still passes. Fix: limit the test name to its coverage, and check both messages in the shared schema test (a number input and a 101-character text).
- F2: `docs/plans/2026-12-24-employee-import-term-mismatch.md:10`. Lines 10 and 19 say the shared schema is out of scope; lines 27 and 31 record the user approval. Fix: mark the first statement as history and name the two messages that entered the scope.
- F3: `docs/prd/README.md:76`. The status is `implemented`, but the text still describes the old symptom. Fix: state the current behavior and keep the Q4 reference.

Coverage (reviewer): all 10 files of the diff: two frontend production files, three test files, the shared schema, the UI doc, the plan mini, the PRD index, and the security report. References: `AGENTS.md`, the frontend rule catalog, the DS-W rules, and the glossary.

Limitations (reviewer): static review of `6c0943cb..95ac2067`. The before-and-after test evidence comes from the builder's notes.

## Dispositions

- F1: shared schema part fixed in `135c9045` (new shared schema test). The test-name part stays open; see round 2.
- F2: fixed in `135c9045`.
- F3: fixed in `135c9045`.
