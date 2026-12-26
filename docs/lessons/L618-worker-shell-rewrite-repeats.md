# L618 — Sonnet workers rewrote files with sed -i despite the spec rule

Date: 2026-12-26 · Area: process · Source: execution · Status: active
Keywords: worker, sed, shell, rewrite, orca, sonnet, spec, L595

## Symptom

In the be track of the session persistence retro defects, Sonnet workers ran `sed -i` on test files in T8 and T10. The T9 and T10 specs carried an explicit correction; T10 repeated it anyway. Two later launches piped a test command although the spec forbade it.

## Cause

The rule lives only in the spec text. The Orca Claude worker reads the project permissions in `.claude/settings.json`. Those permissions allow these shell commands, so nothing refuses them.

## Rule

Deny shell file rewrites for Orca workers in settings; a spec line alone did not stop them.

## Guard

none yet. Follow-up: deny `sed -i`, `perl -i`, and piped test commands in the worker permissions, then run a transport probe. That agent-doc change needs a reviewer of another family.

## Evidence

Plan `docs/plans/2026-12-26-session-persistence-retro-defects.md` → Ledger rows T8, T10, T12 continuation, fix 2b.
