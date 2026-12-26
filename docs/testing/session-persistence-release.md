# Session persistence: release checklist, Redis durability, rollback

Status: implemented (PR #104). Records: 2026-12-24.
Owner module docs: [`docs/modules/auth/`](../modules/auth/README.md) (SP-BR18, SP-BR23, SP-AC21). Decision: [ADR 0040](../architecture/0040-device-sessions.md).
Schema and the rollback rules: [`data.md`](../modules/auth/data.md) → Migration and Rollback. Sources of truth for the SQL are the migration `apps/api/migrations/00034_auth_sessions.sql` and its test `apps/api/migrations/auth_sessions_test.go`.

## Redis durability requirement (SP-BR18)

The Redis that holds the BFF session runs with these values:

| Setting | Value | Reason |
|---|---|---|
| `appendonly` | `yes` | A restart keeps the sessions. |
| `appendfsync` | `everysec` | The worst loss is the last second of writes. The grace rule of SP-BR6 absorbs a lost refresh write. |
| `maxmemory-policy` | `noeviction` | An eviction deletes a live session key and signs the person out. |

A production Redis that does not match blocks the release. It does not block the build.

Check, from a host that reaches the production Redis:

1. Run `redis-cli -h <host> -p <port> -a <password> CONFIG GET appendonly`. Expect `yes`.
2. Run `redis-cli -h <host> -p <port> -a <password> CONFIG GET appendfsync`. Expect `everysec`.
3. Run `redis-cli -h <host> -p <port> -a <password> CONFIG GET maxmemory-policy`. Expect `noeviction`.
4. Record the three answers in the QA report (`docs/qa/2026-12-23-session-persistence.md`, SP-AC21).

A managed Redis that forbids `CONFIG` needs the same three values read from the provider console. Record a screenshot reference instead of the command output.

Development and test Redis need no change. The test Redis keeps its own `--databases 64` setup ([`ci.md`](ci.md)).

The web server writes one warning log line at startup when `maxmemory-policy` is an evicting policy. This is a warning. It does not stop the server.

## Release checklist (rollout order, plan N1)

Warning: do these steps in this order. A mixed window of old and new API instances on `/api/auth/refresh` loses the grace for a lost refresh answer.

1. Check the Redis requirement above. Stop the release if a value differs.
2. Run `bun run --cwd apps/api migrate` (`migrate deploy` in production). The migration is additive: one table, one nullable column, a backfill. The running old API keeps working.
3. Stop **every** old API instance and start the new build. Do not mix old and new instances.
4. Check the new API: one `POST /api/auth/login` returns `sessionExpiresIn`. One `POST /api/auth/refresh` writes `rotation_attempt_hash` on the new refresh row.
5. Only then deploy the BFF (`apps/web`). The BFF falls back to `refreshTokenExpiresIn` when `sessionExpiresIn` is absent. It sends `attemptId` only after step 4.
6. Step 3 and step 5 run back to back. The password route answer changed, so BE and FE ship in one release.
7. Run the OpenAPI check from the repository root: `bun run --cwd packages/contract gate`. Run `bun scripts/check-parity.ts --strict`. Both must pass on the release commit.
8. Check the Postgres clock source (change 2026-12-26, `docs/modules/auth/README.md` → ASSUMPTION A3): the database host keeps time with NTP slewing, never a backward step, and no restore of a VM snapshot to an earlier time. A backward step lets a token outlive a revocation (SR-BR1).
9. Announce the first sign-in: each person whose session is older than 90 days, or who was idle for 7 days, signs in once (plan N2 and N6).

## Rollback (data.md → Rollback)

Rule: the schema stays. A rollback never drops `auth_sessions` or `rotation_attempt_hash` while sessions exist.

Warning: roll back the **BFF first**. A new BFF on an old API may get 422 for `attemptId` on every refresh. That signs everyone out.

1. **R1.** Deploy the old BFF.
2. **R2.** Within minutes, deploy the old API. Or take both down together and bring both back.
3. **R3.** Check one login and one refresh on the old build.
4. **R4 (only for a security bug in the new build; the user decides).** Do the drain and the SQL below between R1 and R2.
5. **R5 (30 or more days later, on the old build).** A **new** migration drops the column and the table. Never drop them inside a rollback.

Sessions that survive the soft rollback: every live family whose refresh answer was not lost in the window. Ended sessions stay ended. The list, the step-up, and the 7-day idle limit are not enforced while rolled back (the old 30-day refresh applies).
Roll-forward after a rollback is safe: the migration is re-runnable and a reconcile statement follows the backfill.

### R4 security rollback

Warning: no API instance, new or old, may serve traffic while the SQL runs. Without the drain, the step gives no guarantee.

1. Roll back the BFF (R1).
2. Stop every new API instance. Confirm each host answers "down" on the process list and the health check. Wait for in-flight refreshes to end.
3. Write `<release time>` as a UTC value. Use `'2026-12-23 08:00:00'` for `refresh_tokens.created_at`. Use `'2026-12-23 08:00:00+00'` for `accounts.sessions_revoked_at` (a `timestamptz`; a literal with no offset reads in the session time zone). Replace the date with the real release time.
4. Run, in one transaction:

```sql
UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC')
WHERE revoked_at IS NULL AND created_at >= '<release time>';

UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp())
WHERE id IN (SELECT DISTINCT account_id FROM refresh_tokens WHERE created_at >= '<release time>');
```

5. In the same session, run both zero-count checks. Each must return **0**:

```sql
SELECT count(*) FROM refresh_tokens
WHERE revoked_at IS NULL AND created_at >= '<release time>';

SELECT count(*) FROM accounts a
WHERE EXISTS (SELECT 1 FROM refresh_tokens r WHERE r.account_id = a.id AND r.created_at >= '<release time>')
  AND (a.sessions_revoked_at IS NULL OR a.sessions_revoked_at < '<release time>');
```

6. A non-zero count means an instance still ran. Stop it, run the SQL again (it is idempotent), and check again.
7. Only then start the old API (R2).

The access tokens of the new build die with the stamp (ADR 0010). The step signs out every family that the new build created or rotated since the release. That is all active users in practice.

## Evidence

Record in the QA report: the three `CONFIG GET` answers, the login and refresh check of step 4, and the output of both gates of step 7.
