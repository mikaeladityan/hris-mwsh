# CODE review round 1: employee home page Beranda

- Reviewer: agy:gemini-4-neon-high, new session for each slice, read-only (`agy --mode plan --sandbox`)
- Builder: claude:opus-5.6
- Reviewed commit: `454b85de`. Diff: `1df123be..454b85de` for `apps/web` and `scripts/parity`
- Slices: S1 page (403 lines), S2 shell and landing (316), S3 page tests (307), S4 other tests (261)
- Verdict: S1 REVISE, S2 REVISE, S3 REVISE, S4 APPROVED

## Findings and disposition

| ID | Severity | Finding | Disposition |
|---|---|---|---|
| S1-F1, S2-F1 | high (S1), medium (S2) | `install-card.tsx`: "Pasang Aplikasi" is a second primary button beside the punch link (DS-B01) | Accepted. The button is `outline`. New test |
| S1-F2 | medium | Three components have inline prop types (FT06) | Accepted. Named interfaces |
| S1-F3 | low | The two times under the shift bar can leave the card on a short plan or at large text | Accepted. The row has a minimum width and moves to the left |
| S1-F4 | low | The install card can show before the notice read ends, and then give way to the banner | Accepted. The card waits for the read. New test |
| S2-F2 | low | The announcement count has no `tabular-nums` | Accepted |
| S2-F3 | low | `hover:text-primary` on the announcement row has no effect | Accepted. Removed |
| S2-F4 | low | The security record names a wrong API path, and its scope misses three files | Accepted. Corrected |
| S2-F5 | low | No test proves the anchor `tanda-tangan` | Accepted. New test |
| S3-F1 | medium | Two branches of `homePeriod` can break with no red test | Accepted. Two cases that only the right branch passes |
| S3-F2 | medium | The AC158 tests use one action kind, search only for a link, and miss the reason text of a day off | Accepted. Each reason runs with three kinds; the search covers any element |
| S3-F3 | low | Two test stubs have no contract type | Accepted. Typed fixtures |

RED for S1-F1 and S1-F4 was seen before the fix. The other changed tests passed at once, because the code was right.
The logic suite of the whole branch found one more old test of the menu order (`me/announcement/navigation.test.ts`). It is fixed in the same commit.
