# L373 — Compare a Decimal with the safe-integer bound before toNumber

Retired: the Go API has no `Prisma.Decimal` and no `toNumber` (2026-12-21, ADR 0031).

Date: 2026-12-01 · Area: backend · Source: review · Status: retired
Keywords: Decimal, toNumber, MAX_SAFE_INTEGER, precision, clone, overflow, 2^53, Prisma.Decimal

## Symptom

A large `Decimal` lost precision after `toNumber`.

## Cause

The code converted the value without a check against `MAX_SAFE_INTEGER`.

## Rule

Compare a Decimal with the safe-integer bound before you call toNumber.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-dev-flow/references/rules.md`.
