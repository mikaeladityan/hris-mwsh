# L597 — Reviewer slices stopped BLOCKED when told to read ranges

Date: 2026-12-23 · Area: review · Source: user · Status: active
Keywords: review, slice, excerpt, inline, blocked, codex, sed, fold, parallel, range

## Symptom

Codex review prompts told the reviewer to read an excerpt file with `sed` in ranges. The reviewer stopped BLOCKED or gave a verdict on part of the excerpt.

31 of about 70 slices were BLOCKED in one round. Several APPROVED verdicts covered only lines 1-59 of 219.

## Cause

The reviewer had to run many read commands. The tool cut the output of a 150-line range. The reviewer read 60 lines and stopped, or refused because a chunk ended in the middle of a file.

A fold of the excerpt at 180 characters (`fold -w 180`) broke lines inside expressions. The reviewer then reported false findings, such as "does not compile".

## Rule

Paste each review slice of at most 400 diff lines into the prompt; never tell the reviewer to read ranges.

## Guard

The skill text of `orchestrator/references/review-loop.md` → Slicing and `.agents/prompt-review.md` rule 8 holds the method:

1. Slice of at most 400 diff lines.
2. Paste the excerpt between `BEGIN EXCERPT` and `END EXCERPT` with the exact line count.
3. Do not fold the excerpt.
4. Say that a chunk may start or end in the middle of a file on purpose.
5. Say that BLOCKED is not allowed for reading.
6. Run 8 to 10 slices in parallel. Run a BLOCKED slice again with the same inline method.

No script check yet. Related: L557, L002, L513.

## Evidence

User instruction of 2026-12-23: "ingat ingat dong kesalahan reviewer supaya optimalkan pecah pararel saja supaya tidak sampai blocked ataupun berhenti". Orchestrator evidence of the same run: the counts above. The inline method with slices of at most 400 lines gave full verdicts.
