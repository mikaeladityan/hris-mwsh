# L171 — Spawn the env validation child with cwd apps/api

Retired: the Go config reads the process environment and loads no `.env` file (2026-12-21, ADR 0031).

Date: 2026-11-16 · Area: tooling · Source: execution · Status: retired
Keywords: env.test, Bun.spawn, cwd, child, envalid, env.ts, positiveInt

## Symptom

An env validation test passed or failed by the working directory of its child process.

## Cause

The child `bun` loaded `.env.test` from its own working directory.

## Rule

In an env validation test, spawn the child bun with cwd apps/api so Bun loads apps/api/.env.test.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
