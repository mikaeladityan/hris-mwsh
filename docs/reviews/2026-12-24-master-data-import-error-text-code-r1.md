# Review: master data import error text — CODE round 1

- Reviewed commit: `1341929a` (full diff `6c0943cb..1341929a`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude-sonnet-5-5 (worker)
- Stage: CODE, full branch diff
- Verdict: **REVISE** (2 medium, 2 low)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: REVISE. `importUploadErrorMessage` now handles the four file codes for the three pages and keeps the 429 priority. The tests miss the real 413 answers and require an English message for an unknown code.

| ID | Severity | Rule | Finding | Disposition |
|---|---|---|---|---|
| F1 | medium | FQ01 | Every case uses status 400, but the API answers 413 for `IMPORT_FILE_TOO_LARGE` and `IMPORT_ROW_LIMIT`. A `.tsx` file is not picked by `test:logic`. | Accepted. Fixed in `44913333`: tests moved to `import-error-messages.test.ts` with the real status pairs. |
| F2 | medium | DS-W09 | The test pins the English server text `bad` for an unknown code, and the screens show it. | Accepted. Fixed in `44913333`: other answers show a generic Indonesian text. Evidence (`file:line` per English answer) is in the plan mini. |
| F3 | low | AGENTS.md §Coding guidelines 3 | The `Object.hasOwn` lookup duplicates `use.import-form.ts:36`. | Accepted. Fixed in `44913333`: shared helper `importFileErrorText`. |
| F4 | low | – | PRD row 74 and the plan Goal still state the old symptom as current. | Accepted. Fixed in `4db16580`. |

Coverage (reviewer): five files in the diff, the three Data Master callers, the employee import mapping, `api-error.ts`, the CSV reader, the Vitest configuration, the frontend rule catalog, and the DS-W rules.

Limitations (reviewer): static review of `6c0943cb..1341929a`. The RED and GREEN evidence comes from the author ledger.

Candidate lessons: none new.
