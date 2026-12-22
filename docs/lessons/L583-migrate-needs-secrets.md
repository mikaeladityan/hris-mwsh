# L583 — Worker migrate commands fail without the config secrets

Date: 2026-12-22 · Area: tooling · Source: execution · Status: active
Keywords: migrate, env, paseto, bff_secret, worker, worktree

## Symptom

`bun run --cwd apps/api test:setup` and `env DATABASE_URL=<url> bun run --cwd apps/api migrate` failed with `PASETO_LOCAL_KEY should not be empty` in a new track worktree.

## Cause

`cmd/migrate` calls `config.Load`, which needs `PASETO_LOCAL_KEY` and `BFF_SECRET`. The worktree recipe (`orchestrator/references/worktree-env.md`) puts only `DATABASE_URL` and `REDIS_DB` in `.env.test`, and the worker rule passes only `DATABASE_URL`.

## Rule

Source the worktree env file before migrate; an env DATABASE_URL prefix alone fails config.Load.

## Guard

The same failure came back in a phase B migrate of the legacy-gap pipeline (user relay 2026-12-23). The fix is `set -a; . apps/api/.env; set +a` before `migrate`, not only `DATABASE_URL`. No new lesson: this one holds the rule.

Still none yet. Fold into `worktree-env.md` steps 4 and 5 (secrets in `.env.test`; source `.env` before `migrate`) in a later fold.

## Evidence

`docs/plans/2026-12-22-settings.md` → Execution Context → Environment per track (note on `migrate`).
