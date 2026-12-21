# L024 — Build the API before the web typecheck in a new worktree

Retired: the Go API has no `dist` output, and the web types come from `@hris/contract` (2026-12-21, ADR 0031/0032).

Date: 2026-10-22 · Area: tooling · Source: execution · Status: retired
Keywords: typecheck, worktree, dist, rpc, baseline

## Symptom

The web typecheck reported false errors in a new worktree.

## Cause

The TypeScript API build output was missing, so the web typecheck could not find the RPC types.

## Rule

Run the API build in a new worktree before the web typecheck; missing dist gives false errors.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/orchestrator/references/worktree-env.md`.
