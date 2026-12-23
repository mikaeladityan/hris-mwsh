# Review: employee-import-platform DESIGN r2

- Reviewed commit: `c4f2b235` (delta `95688365..c4f2b235` plus the r1 dispositions)
- Stage: DESIGN, round 2 of cap 5 (Full)
- Reviewer: AGY CLI through an Orca worker (`--agent antigravity`), model `gemini-4-neon` (requested `gemini-4-neon-high`), effort `high`
- Slices: 1 (309 lines)
- Result: APPROVED with 4 low findings. Every finding accepted; fixes in the next commit. The DESIGN review is closed.

## Reply

```text
Verdict: APPROVED
Summary: All accepted round 1 findings (slices 1 to 3) are fixed across the employee and import-platform docs, and Approach B (`csvimport.Spec.Choose`, BR69 / BR28) resolves the header-order and header-sanitizing defects cleanly. No high or medium finding is open; four low-severity precision notes remain for the plan or minor doc cleanup.

Findings:
- id: F1
  severity: low
  rule: BR28, BR69
  path: docs/modules/import-platform/README.md:109
  evidence: `apps/api/internal/platform/csvimport/read.go:85` computes `tbl.signed = signedSet(spec)` before the header loop, and `spec` is only passed to `matchHeader` at `read.go:120`. BR28 and BR69 state that a true `Choose` result replaces the spec for the header match and the rows, but AC32 (`import-platform/README.md:109`) and AC152 (`employee/README.md:792`) do not test `SignedColumns` on the chosen spec, so a naive implementation at `read.go:120` would leave `tbl.signed` bound to the initial spec (not triggered by employee import because both its specs keep `SignedColumns` empty, but a latent trap for other platform callers).
  fix: Add a `SignedColumns` case to AC32/AC152 (or the plan task for `Spec.Choose`) requiring `tbl.signed = signedSet(spec)` to be recomputed when `Choose` returns true.
- id: F2
  severity: low
  rule: -
  path: docs/modules/employee/README.md:740
  evidence: Finding 4 says `MaxColumns` and `MaxCellBytes` apply to comment rows and before the trim. In `apps/api/internal/platform/csvimport/read.go:81`, `rd.Comment = '#'` causes `encoding/csv` to skip column-0 `#` comment rows inside `rd.Read()` before lines 106 and 110 run (only leading-space or quoted `#` comment rows reach lines 106-115), and `rd.TrimLeadingSpace = true` (`read.go:83`) strips leading spaces on unquoted cells before line 110 checks `MaxCellBytes`.
  fix: Clarify finding 4 to name leading-space or quoted comment rows, and trailing or quoted whitespace before `strings.TrimSpace` (`read.go:113`).
- id: F3
  severity: low
  rule: A-ADP1
  path: docs/modules/employee/README.md:830
  evidence: `docs/modules/employee/api.md:256` and `:269` set `failed_row_number` minimum 2, while A-ADP1 (`README.md:830`) and `api.md:255` document the temporary legacy staging value `1` only for `row_number` on rows and issues; a pre-deploy staging batch that fails publish on its first data row can also answer `failed_row_number` 1 until it expires.
  fix: Include `failed_row_number` 1 in the A-ADP1 deviation note and in the `GET /api/app/employee/import/batches/{id}` row of `docs/modules/employee/api.md:256`.
- id: F4
  severity: low
  rule: -
  path: docs/modules/employee/README.md:731
  evidence: `docs/modules/employee/api.md:269` adds `openapi.yaml` `components.schemas` registrations for `EmployeeImportIssueCode` and `EmployeeImportIssueSeverity`, but the `Affected` line at `README.md:731` lists only `components/employee.yaml` and `paths/employee.yaml`.
  fix: Add `openapi.yaml` to the `packages/contract/openapi/` list in `Affected`.

Coverage: Verified all round 1 dispositions (slice 1 F1-F10, slice 2 F1-F7, slice 3 F1-F7) against the full `95688365..c4f2b235` diff across `docs/modules/employee/{README,api,data,flow,ui}.md` and `docs/modules/import-platform/{README,api,ui}.md`, and cross-checked `Spec.Choose` integration and all `read.go` citations against `apps/api/internal/platform/csvimport/read.go`.
Limitations: Did not open files other than `apps/api/internal/platform/csvimport/read.go` per the single-file review constraint, so citations to `import_parse.go`, `import_validate.go`, `import_stage.go`, `import_talenta.go`, `hrsettings.go`, `csv-upload-panel.tsx`, and `import-file-route.server.ts` were checked for consistency with round 1 dispositions rather than re-read in source.
```

## Dispositions

| Finding | Severity | Decision | Fix |
|---|---|---|---|
| F1 | low | accepted | AC32 and AC152 now require that the `SignedColumns` of the chosen spec apply to its rows. Plan T8 Verification adds that case; plan N2 names `read.go:85` and the recompute of `tbl.signed`. |
| F2 | low | accepted | Finding 4 in the employee README now says the cell size is checked after `TrimLeadingSpace` and before `strings.TrimSpace`. It names only the comment rows that start with spaces or a quote. |
| F3 | low | accepted | A-ADP1 and the `GET /api/app/employee/import/batches/{id}` row of `api.md` now include `failed_row_number` 1. |
| F4 | low | accepted | The `Affected` line now lists `openapi.yaml` (enum registration). |

## Lesson candidates

- No new lesson. The four findings are one-step precision fixes of the docs (lessons-learned → No lesson for).
