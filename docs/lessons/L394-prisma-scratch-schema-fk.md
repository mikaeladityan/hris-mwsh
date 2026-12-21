# L394 — Validate a hand-written FK in a scratch Prisma schema

Retired: Prisma is gone; every foreign key is goose SQL checked by the migration run (2026-12-21, ADR 0031).

Date: 2026-12-01 · Area: database · Source: review · Status: retired
Keywords: composite, foreign-key, prisma, validate, hand-written, drift, design

## Symptom

A design planned a composite foreign key that Prisma could not express.

## Cause

Nobody checked the relation in a Prisma schema before the design.

## Rule

Before a design plans a hand-written FK, validate the relation in a scratch Prisma schema first.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/feature-design/SKILL.md`.
