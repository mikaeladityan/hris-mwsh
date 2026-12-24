# Security review: session persistence review fixes (fe)

Branch: `bugfix/session-persistence-review-fixes`. Plan: `docs/plans/2026-12-24-session-persistence-review-fixes.md` (T4, T5, T6, T7). Reviewed range: `edba91a0..HEAD` for `apps/web/src` (commits `c1fd0031` T4, `3976fe8e` T5, `307b7da7` and `3b4b9080` T6, `71850d76` T7).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web
Skill: frontend-security-review
Findings: 1 should-fix found and fixed during the review (F1); no open finding; 2 observations (O1, O2)
Remediation: F1 fixed in commit `3b4b9080`.
Re-review (CODE review round 2, 2026-12-24): the refresh write-back and the `attemptId` write are one compare-and-set script, so a refresh that outlived its lock cannot turn a rotated pointer back into a session or write tokens for an ID that a logout or rotation took (plan D-R4). `destroy` and `replace` change nothing on a chain over the walk limit. No new route, secret, or input. Lua text is still tested through the JS mirror (F8).
Re-review (CODE review round 1, 2026-12-24): the security surface changed. Rotation, password-change replace, and logout are now three Redis scripts. Rotation aborts when a key of its chain is gone or changed, so a logout is final and the old ID never comes back. A password change deletes every key on the chain, and a thief with an old cookie gets no session. A 401 for a gone, replaced, or password-changed ID keeps the cookie (plan D-R1): the stale cookie is harmless because no server session stands behind it. The scripts name keys outside KEYS (single Redis node, ADR 0033). No new secret, route, or input. The Lua text is tested only through a JS mirror (plan F8). Earlier: F1 was a regression of the first T6 commit `307b7da7`; the second commit removes it and its tests prove the fix. `bun run check:security` is not run in this launch (verification is CI only, user decision 2026-12-23, temporary deviation). CI runs it on the pushed branch.
Status: PASS

## What changed

- Refresh lock: unique owner value, TTL above two attempts, compare-and-delete in one Redis call, deadline before the lock try.
- Session store: `rotateSession` reads the stored session under the lock and keeps one token owner. The old key of a rotation holds a pointer for 15 s. A refresh answer never recreates a destroyed key. The cookie `Max-Age` of a rotation counts to the absolute end.
- Password change: the old key is deleted at once and keeps only the reason `SESSION_REPLACED` for 15 s. The guard does not clear the cookie for that reason.
- `openActAs` refreshes once on a 401. `signIn` checks Redis before the API call. A stale `/me` 401 returns `ready`. `needsStepUp` is false at the exact end of the window.
- No new server function, no new route, no new permission key, no new dependency, no `VITE_*` value.

## Checklist result

1. Session cookie and tokens (FS02): no token reaches the browser. The pointer value holds the hash of the new ID, never the ID, so a Redis dump gives no cookie (ADR 0033 §3).
2. Credential change (SP-BR10): F1. The first T6 commit turned the old key of a password change into a 15 s pointer to the new session. A thief that holds the old cookie could then reach the new session for 15 s. That is the case a password change must end. The second commit deletes the old key at once; the old ID has a reason entry only. Test: `the old ID answers 401 SESSION_REPLACED ...` and `expect(await store.read(sessionId)).toBeNull()`.
3. Act-as and rotation pointers: the pointer of `rotateSession` leads to the session of the same browser and keeps the act-as state of the old ID apart from the new ID. The old cookie already held the same tokens, so the pointer gives no new access (O1).
4. Fail closed (SP-BR23): `signIn` makes no API call when Redis does not answer. The reason read of a missing session joins the error conversion, so a Redis error answers 503 and keeps the cookie.
5. Lock: only the owner releases it. A lock that expired is never deleted by a late owner. The script is a constant and takes no user input.
6. Rendering and env: no new rendering of user data, no `dangerouslySetInnerHTML`, no `import.meta.env` or `process.env` in client code.

## Observations

- O1: during 15 s after an act-as start or end, a request that carries the old cookie reaches the new tokens with the act-as state of the old ID. It cannot see the act-as token of the new ID.
- O2: `SESSION_REPLACED` and `SESSION_ENDED` are new `code` values in a 401 body. `SESSION_ENDED` maps to the `expired` notice. `SESSION_REPLACED` has no notice, on purpose.
