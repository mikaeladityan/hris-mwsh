# L029 — Run targeted API tests with the package timeout

Retired: the API tests use `go test`, not `bun test` (2026-12-21, ADR 0031).

Date: 2026-10-23 · Area: backend · Source: execution · Status: retired
Keywords: bun test, timeout, hook, remote, test database, flaky

## Symptom

A targeted `bun test` run timed out in a hook against the remote test database.

## Cause

The default `bun test` timeout was shorter than the package timeout.

## Rule

Run targeted API tests with the package timeout: `bun test --serial --timeout 60000 <files>`.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
