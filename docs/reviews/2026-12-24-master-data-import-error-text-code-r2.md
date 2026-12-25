# Review: master data import error text — CODE round 2

- Reviewed commit: `4db16580` (delta `1341929a..4db16580`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude-sonnet-5-5 (worker)
- Stage: CODE, delta of seven files
- Verdict: **REVISE** (1 medium, 2 low)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: REVISE. F1 to F4 of round 1 are handled. One regression is open: the BFF size refusal now shows the column and cell limits that the BFF does not check.

| ID | Severity | Rule | Finding | Disposition |
|---|---|---|---|---|
| F5 | medium | DS-W03 | The BFF answers `PAYLOAD_TOO_LARGE` or `FILE_TOO_LARGE` by the byte count. The new text names 100 columns and 4,096 bytes per cell, and the test pins it. | Accepted. Fixed in `303aed88`: a 413 without a file code shows a size-only text. `IMPORT_ROW_LIMIT` and `IMPORT_FILE_TOO_LARGE` keep their texts. |
| F6 | low | – | The plan says the Indonesian BFF messages still show, but `UNSUPPORTED_FILE_TYPE` (400) and `NOT_FOUND` (404) now show the generic text. | Accepted. Fixed in `27c11865`: the plan states it, separate from the 413 handling. |
| F7 | low | – | The `Client trust` item says `toString` returns `error.message`. The helper returns `undefined` and the caller picks the generic text. | Accepted. Fixed in `27c11865`: the evidence records the helper result and the final message separately and notes the employee caller. |

Coverage (reviewer): seven files of the delta, the `test:logic` configuration, the BFF upload flow, and the message spec in `docs/modules/import-platform/ui.md`.

Limitations (reviewer): static review of `1341929a..4db16580`.

Candidate lessons: none new.
