# L285 — Export a DTO type with every new shared schema

Retired: wire types are generated from the OpenAPI spec, and R005 no longer exists (2026-12-21, ADR 0032).

Date: 2026-11-25 · Area: backend · Source: review · Status: retired
Keywords: R005, DTO, export, schema, shared, FieldsSchema, contract

## Symptom

The R005 check refused a shared schema that had no DTO type.

## Cause

The author exported the schema and forgot its DTO type.

## Rule

Export a DTO type with every new exported @hris/shared schema; R005 refuses a schema alone.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-endpoint/SKILL.md`.
