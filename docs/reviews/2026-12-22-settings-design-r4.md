# Review: settings — DESIGN r4

Stage: DESIGN · Reviewer: codex:gpt-6-luna medium, `cli` row (`codex exec -s read-only`, Codex 0.179.0) · Reviewed commit: ecd62cd · Delta: `git diff 1e5aa46..ecd62cd -- docs/modules` · Date: 2026-12-22

## Reviewer reply

```text
Verdict: REVISE  
Summary: The accepted r3 findings appear addressed in the reviewed delta. One new high-severity issue remains: the documented lock order still allows approval and rejection transactions to deadlock.

Findings:
- id: F1
  severity: high
  rule: D14
  path: docs/modules/settings/flow.md:57
  evidence: The text says rejection takes “no scope lock” and changes only the pending row. An approval takes the scope lock before updating that row. If rejection holds the pending row while approval holds the scope lock, each can wait for the other. The stated order therefore does not prevent deadlock.
  fix: Define a consistent lock order for rejection and approval, or make rejection’s conditional update avoid holding the pending row while waiting for any other lock.

Coverage: `docs/reviews/2026-12-22-settings-design-r3.md` 1–120; `/tmp/settings-module/review/delta-r4.diff` 1–120; `docs/modules/settings/README.md` 1–120; `docs/modules/settings/api.md` 1–120; `docs/modules/settings/flow.md` 1–100; `docs/modules/settings/ui.md` 200–260, 360–410.  
Limitations: The delta output was truncated, so I could not confirm all changed lines or read every changed file and range.```

## Dispositions

- Accepted r3 fixes: the reviewer confirms them.
- F1 rejected, text clarified. A deadlock needs a cycle. A reject takes the change row and then waits on no other lock. An approval waits on that row while it holds the scope lock; the reject commits, and the approval's conditional `UPDATE` finds 0 rows and answers 409 (BR17). `flow.md` → Lock order now states this.
- Coverage gap: the reviewer read only lines 1–120 of the 154-line delta. Round 5 covers the rest.
