# L124 — git apply -R is blocked for workers

Retired: 2026-11-12. A probe with Claude 2.1.311 and `CLAUDE_WORKER_TOOLS` ran `git apply -R` with exit 0 and reverted the patch; `worker-spec.md` keeps "Use `git apply -R`".

Date: 2026-11-11 · Area: tooling · Source: execution · Status: retired
Keywords: git

## Symptom

Two workers reported "`git apply -R` needs approval" during a break check and used Edit instead.

## Cause

`worker-spec.md` tells workers "Use `git apply -R`, not `git checkout`", but `CLAUDE_WORKER_TOOLS` in `transports.md` has no `git apply` rule, so a headless worker cannot run it.

## Rule

In a worker spec, name Edit for a revert; git apply -R is not on CLAUDE_WORKER_TOOLS.

## Guard

none yet. Follow-up: align `worker-spec.md` and `CLAUDE_WORKER_TOOLS` in the next lessons fold (L110 owner). Kept at the 2026-11-12 fold: the evidence conflicts. Probe `git apply -R` with `CLAUDE_WORKER_TOOLS` first, then fold or retire.

## Evidence

`/tmp/supplier-material-currency/be.out` section 6 and `/tmp/supplier-material-currency/fe.out` section 2 (worker reports, 2026-11-11).

Conflicting evidence, 2026-11-12: the rm-paired-fg-stock be worker ran `git apply -R` and `git apply` with exit 0 under the same tool list (`/tmp/rm-paired-fg-stock/be.out`, section 2).

Retirement probe, 2026-11-12: throwaway worktree `probe/git-apply-2026-11-12`; Edit `AGENTS.md`, `git diff --output`, `git apply -R` (exit 0), `git status --short` clean (`/tmp/lessons-fold/probe2.out`).
