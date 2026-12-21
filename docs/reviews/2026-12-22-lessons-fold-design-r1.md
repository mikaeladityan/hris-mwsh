# Review: lessons fold 2026-12-22 — DESIGN r1

Stage: DESIGN (Workflow docs, flow §2.0) · Reviewer: codex:gpt-6-luna high, read-only · Reviewed commit: d93fb94 · Diff: `git diff 62207b2..d93fb94` · Date: 2026-12-22

## Reviewer reply

```text
Verdict: REVISE  
Summary: L579’s new owner line exceeds the 20-word limit. The other checked fold lines preserve their lesson conditions, and the three retirement entries retain their files and retired status.

Findings:
- id: F1
  severity: medium
  rule: Fold step 4
  path: .agents/skills/backend-verify/SKILL.md:40
  evidence: “A test of env defaults clears every variable that has a default; the CI job of `.github/workflows/sop-gate.yml` sets several of them” has 21 words.
  fix: Shorten the instruction to at most 20 words while retaining both conditions.

Coverage: Read the plan mini, diff, removed list, folded lesson rules, and Fold/Retire sections of the skill. Checked all new or changed owner lines, the first 10 lines of L529, L571, and L573, and the L424–L580 index rows. Checked the PO path and searched for retired Bun, S3Client, and serial-harness references.

Limitations: The broad repository search output was truncated; retirement checks used targeted evidence and available search results. No files were changed and no Git commands were run.```

## Dispositions

| Finding | Disposition | Evidence |
|---|---|---|
| F1 medium (L579 line has 21 words) | Accepted; fixed in 37f905f | The line is now two sentences: "A test of env defaults clears every variable with a default." (10 words) and "The CI job of `.github/workflows/sop-gate.yml` sets several (L579)". No lesson: a one-step slip; Fold step 4 already says to count the words of each new line |
