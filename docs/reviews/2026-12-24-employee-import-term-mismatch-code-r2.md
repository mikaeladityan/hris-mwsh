# Review: employee import term mismatch — CODE round 2

- Reviewed commit: `135c9045` (delta `95ac2067..135c9045`, 3 files)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude:claude-sonnet-5-5
- Stage: CODE, delta review
- Verdict: **APPROVED** (two low findings stay open as accepted risks)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: APPROVED. F2 and F3 of round 1 are done. For F1, the shared schema test now checks both validation messages, but the name of the frontend test is still too broad. The remaining findings are low risk.

Findings, all low:

- F1: `import-term.test.ts:18`. The test name claims "no import text says Pola kerja". The list `all` covers only the issue messages, the Talenta parameter reason, and one upload error message. Fix: name the three groups in the test name and adjust the comment on line 1.
- F4: `docs/prd/README.md:76`. The sentence from "Employee import uses one term" to "form messages say Mode kerja" is over 25 words (`AGENTS.md` → Writing standard). Fix: split the step 2 example from the upload and form messages; keep the Q4 reference.

Coverage (reviewer): the three delta files: the plan mini, `docs/prd/README.md`, and `employee-import.schema.test.ts`. For F1, the name of the frontend test and the two production schema messages.

Limitations (reviewer): static review of `95ac2067..135c9045` and the check of the round 1 findings.

## Dispositions

Accepted low risks. Reason: the findings are low only, and the loop ended at the first APPROVED verdict (no open finding of a higher severity).

- F1 (test name too broad): accepted. The shared schema test covers the two validation messages, so no text goes untested. The name is the only gap.
- F4 (PRD row 76 sentence over 25 words): accepted. The row is index text. Its meaning is clear and the Q4 reference stays.
