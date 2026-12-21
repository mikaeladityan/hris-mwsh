# 0007 Act-as session token

Status: Accepted (2026-11-17, branch `feature/act-as`; built per plan `docs/plans/2026-11-17-act-as.md`). Module docs: `docs/modules/act-as/`.

## Context

A granted account must work as a lower-ranked account with the permissions of that account
(`docs/modules/act-as/README.md`, BR6). The ERP access token is PASETO v3.local and carries
`sub`, `role`, `perms`, `is_system`, `email`, and `fid` (`apps/api/src/lib/paseto.ts:5-15`).
`authenticate` trusts these claims with no database read (`apps/api/src/middleware/auth.ts:19-26`).
Every service, the activity log, and `requirePerm` read `c.get("user")`.

The act-as session must end on the next request after a revoke (BR10), end after 60 minutes
(BR9), and keep the real actor for the activity log (BR12). RFC 8693 names the current actor of
a token in an `act` claim and keeps `sub` as the subject
(<https://datatracker.ietf.org/doc/rfc8693/>).

## Decision

1. An act-as session uses its own access token. `sub`, `email`, and `role` name the target.
   `is_system` is `false`. A claim `act` holds the actor's account id, the actor's email, and the
   session id `sid`. The token expires at the session `expires_at` (at most 60 minutes) and is
   never refreshed.
2. `authenticate` resolves a token with `act` on every request: the Redis key
   `act-as:session:<actor id>` must exist with the same `sid`, and the eligibility (BR4 or BR5)
   must still hold in Postgres. The permission keys come from the target's Role in Postgres, not
   from the token. A failure gives 401 `ACT_AS_ENDED`.
3. `c.get("user")` keeps its shape for the target and adds an optional `act` field. Code that
   must know the real actor (activity log, `forbidActAs`) reads `act`; other code sees the target.
4. The session state lives in Redis, one key per actor. The session is valid until its
   `expires_at`; the key TTL only cleans up. Every end path deletes the key with an atomic
   compare-and-delete on `sid`. No Postgres table holds sessions.

## Alternatives

| Option | Why not |
|---|---|
| Put the target's `perms` in the token and trust them, as the normal token does | A revoke or a Role change would wait up to 60 minutes (BR10, user decision Q12) |
| Keep the actor in `sub` and the target in a header | Every service would need to choose the identity; the Kubernetes impersonation header shows how the audit then loses one side |
| A Postgres session table | Needs retention and cleanup work; a Redis TTL removes old keys without a job |

## Consequences

- One Redis read and a few Postgres reads per act-as request. Normal requests do not change.
- A Redis outage ends every act-as session (fail closed). Normal sessions do not use Redis here.
- Business records written during act-as carry the target's identity. Only the activity log
  names the actor (accepted risk R1 in the module README).
- A new route that decides an approval or fills a print signature slot must add `forbidActAs`
  (BR7). A test lists the guarded routes.
