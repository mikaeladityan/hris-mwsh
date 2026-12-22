# L592 — Plan the Redis test slot capacity

Date: 2026-12-23 · Area: backend · Source: execution · Status: active
Keywords: redis, dbtest, slot, test-package, capacity, parallel

## Symptom

Backend test packages failed to start because `dbtest` had no free Redis slot. The slots ran out at 14 test packages.

## Cause

Each test package takes one Redis slot, and the number of slots is fixed. The plans added test packages and did not count the free slots.

## Rule

Count the free Redis test slots before you add a test package; dbtest slots ran out at 14.

## Guard

none yet. Follow-up: a capacity line in `backend-testing`, or a `dbtest` check that fails early with a clear message.

## Evidence

User relay of 2026-12-23, "Process lessons". Related: L105 (slot assignment) and L031 (parallel runs).
