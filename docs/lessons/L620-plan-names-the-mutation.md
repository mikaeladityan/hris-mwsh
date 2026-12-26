# L620 — Planned RED tests passed with the defect in place

Date: 2026-12-26 · Area: process · Source: review · Status: active
Keywords: plan, verification, RED, mutation, weak

## Symptom

CODE review r1 of the be track found tests that pass with the defect in place: SR-AC11 tokens expired before the stamp check, a rounding test that accepts truncation, a clock-read count that was never counted, a password test without a family.

## Cause

The plan Verification named the test and its AC, not the production change that must make it fail, so the worker had no target for a RED check.

## Rule

In each test-first task Verification, name the production mutation that the RED test must catch.

## Guard

none yet. Follow-up: a `feature-plan` Task rules line, an agent-doc change with a reviewer of another family. This run's fix specs already asked for mutation evidence per item.

## Evidence

`docs/reviews/2026-12-26-session-persistence-retro-defects-code-be-r1.md` → items D, E, H, R.
