# L536 — Compare a value before toMatchObject with an asymmetric matcher

Retired: the API tests use Go `testing`; there is no `toMatchObject` (2026-12-21, ADR 0031).

Date: 2026-12-09 · Area: backend · Source: execution · Status: retired
Keywords: toMatchObject, stringMatching, asymmetric matcher, bun test, plan_key, not.toBe, mutation

## Symptom

A test compared a value after `toMatchObject` and saw the matcher instead of the value.

## Cause

Bun replaced the received property with the asymmetric matcher.

## Rule

Compare a value before toMatchObject with an asymmetric matcher; Bun replaces the received property with the matcher.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
