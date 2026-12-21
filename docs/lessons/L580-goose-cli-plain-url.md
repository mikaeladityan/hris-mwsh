# L580 — Plain URL for the goose CLI

Date: 2026-12-21 · Area: database · Source: execution · Status: active
Keywords: goose, DATABASE_URL, schema, up-to, pgx, probe

## Symptom

Probe P1 of `docs/plans/2026-12-21-division-name-unique.md` ran `go tool goose -dir migrations postgres "<url>" up-to 1`
with the `DATABASE_URL` of `apps/api/.env`. The CLI failed: `FATAL: unrecognized configuration parameter "schema" (SQLSTATE 42704)`.

## Cause

The local `DATABASE_URL` values keep the Prisma-style `?schema=public` query. The API removes it in
`db.NormalizeURL` (`apps/api/internal/platform/db/db.go:17`). The goose CLI passes the URL to pgx unchanged, and
Postgres rejects `schema` as a run-time parameter.

## Rule

Strip the query string from DATABASE_URL before you pass it to the goose CLI.

## Guard

None yet. Follow-up for the next fold: add the line to `.agents/skills/backend-database/SKILL.md` where it names
the goose commands.

## Evidence

Ledger row `probe P1` of `docs/plans/2026-12-21-division-name-unique.md`; the retry with `${DATABASE_URL%%\?*}` passed.
