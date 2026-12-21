# L417 — Spawn every env.ts child test with --no-env-file

Retired: the Go config reads the process environment and loads no `.env` file (2026-12-21, ADR 0031).

Date: 2026-12-02 · Area: backend · Source: execution · Status: retired
Keywords: env, no-env-file, Bun.spawn, child, env.test, default, envalid

## Symptom

An env test saw a variable that the test had deleted.

## Cause

Bun loaded the deleted variable back from `.env` in the child process.

## Rule

Spawn every env.ts child test with --no-env-file; give it safe values for unrelated required variables.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
