# L364 — Free a Redis SET NX marker by compare-and-delete

Retired: a unique River job replaces the Redis `SET NX` marker (2026-12-21, ADR 0034).

Date: 2026-11-30 · Area: backend · Source: execution · Status: retired
Keywords: SET NX, marker, enqueue, compare-and-delete, import, J03, retry, BullMQ

## Symptom

An import request stayed blocked after the enqueue step failed.

## Cause

The `SET NX` marker stayed set because nothing freed it.

## Rule

Free a Redis SET NX request marker by compare-and-delete when the step after it fails.

## Guard

none. BullMQ and the marker no longer exist.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-jobs/SKILL.md`.
