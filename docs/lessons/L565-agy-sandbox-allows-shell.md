# L565 — AGY --sandbox did not block a shell command

Date: 2026-12-16 · Area: review · Source: execution · Status: active
Keywords: agy, sandbox, reviewer, probe, shell, command, gemini-settings

## Symptom

An AGY 1.5.28 reviewer probe with `--mode plan --sandbox` auto-denied `write_file`. The runtime did not refuse the shell command `git log -1 --output=.pipeline-probe`. The model itself declined, and quoted `.gemini/settings.json` with `"command(*)"` in `permissions.allow`.

## Cause

The repo `.gemini/settings.json` allows every command. In AGY 1.5.28 that project allow rule applies under `--sandbox`. So the L070 assumption "plan mode plus sandbox denies commands" fails.

## Rule

Probe AGY shell refusal too: a repo allow rule command(*) defeats --sandbox.

## Guard

`.agents/skills/orchestrator/references/transports.md` §2, the AGY reviewer row (shell probe, no-shell spec, `git status` check; S9a T23); run rows in `docs/testing/agent-transport-probes.md`.

## Evidence

Probe outputs `/tmp/item-s9-prodev/probe-out.txt`, `probe-out2.txt` (2026-12-16); `docs/reviews/2026-12-16-item-s9-design-r1.md` header.
