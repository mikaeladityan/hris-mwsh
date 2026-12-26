# L619 — Codex declined auth CODE review slices worded as security control evaluation

Date: 2026-12-26 · Area: review · Source: review · Status: active
Keywords: codex, BLOCKED, refusal, security, auth, review, prompt, wording

## Symptom

In CODE review r2 of the be track, four of five codex slices answered BLOCKED. The fifth judged only part of its items. The reviewer declined to evaluate whether the tests detect weaknesses of the authentication controls.

## Cause

The prompt asked the reviewer to judge security controls and test strength against attacks. The author rephrased it as ordinary review against the documented expected behavior, with a table of status codes per item. Then every slice gave a full verdict.

## Rule

Word an auth CODE review as checks against documented expected behavior, not as security control evaluation.

## Guard

none yet. Follow-up: a line in `.agents/prompt-review.md` → Prompt for auth and session code. That agent-doc change needs a reviewer of another family.

## Evidence

`docs/reviews/2026-12-26-session-persistence-retro-defects-code-be-r2.md` (first run noted at the top).
