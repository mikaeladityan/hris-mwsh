# L284 — Send a void call only to a callee that catches its own errors

Retired: Go has no floating promise; rule G06 and `errcheck` cover errors and goroutines (2026-12-21, ADR 0031).

Date: 2026-11-25 · Area: backend · Source: review · Status: retired
Keywords: void, enqueue, unhandledRejection, G06, R012, best-effort, catch, floating promise

## Symptom

A `void` call of a best-effort enqueue raised an unhandled rejection.

## Cause

The callee did not catch its own errors.

## Rule

Send a `void` call only to a callee that catches its own errors; R012 checks it.

## Guard

none. The ts-morph R012 rule no longer applies to the Go API.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-dev-flow/references/rules.md`.
