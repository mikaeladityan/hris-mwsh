# Route Test Helpers — Tokens, `app.request`, Fixtures

HRIS has no shared HTTP test helper module. Each route test file builds its tokens and header
helpers at the top, from the pieces below. Do not invent a `signTestToken` helper; use
`encryptAccess`.

## Building blocks

| Piece | Source | Use |
|---|---|---|
| `app` | `src/app.ts` (default export) | `await app.request(path, init)` runs the full middleware chain in process |
| `encryptAccess(claims)` | `src/lib/paseto.ts` | Mints a real PASETO access token |
| `TEST_SUPERADMIN_ID`, `TEST_STAFF_ID`, `TEST_DIVISION_SLUG` | `src/test/setup.ts` | Accounts that `resetDatabase()` seeds; `requireActive` finds them |
| `getAllPermissions()` | `src/lib/permissions.ts` | All keys, for a broad system token |
| `createRoleFixture(prefix, key, options)` | `src/test/fixtures/rbac.ts` | A Division + Position + Role with chosen keys and `is_system`, for RBAC and assignment tests |
| `prisma` | `src/config/prisma.ts` | Arrange data and assert persisted state |

## Tokens

```ts
import { beforeAll } from "bun:test";
import { encryptAccess } from "../../lib/paseto.js";
import { getAllPermissions } from "../../lib/permissions.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

const ALL_PERMS = getAllPermissions().map((p) => p.key);
let superToken: string;      // broad setup and happy paths
let noPermToken: string;     // 403 tests: is_system false, no keys
let readerToken: string;     // exact-key tests

beforeAll(async () => {
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ALL_PERMS, is_system: true, email: "superadmin@test.local" });
    noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });
    readerToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["system:division:manage"], is_system: false, email: "reader@test.local" });
});
```

- `sub` must be a seeded account id. An arbitrary string fails `requireActive` with 401.
- `perms` and `is_system` in the token decide `requirePerm`; the database role does not (until the
  next login). Security code that re-reads access from the database (role assignment) needs a real
  role on the account: use `createRoleFixture` and update the account's role.
- A 403 test always uses `is_system: false` (T02).
- The `email` claim becomes `actorEmail` and the activity-log `email`; give each token a distinct
  email when the test asserts who acted.

## Requests

```ts
const auth = (t: string) => ({ Authorization: `Bearer ${t}` });
const json = (t: string) => ({ ...auth(t), "content-type": "application/json" });

const res = await app.request("/api/app/rbac/divisions?search=Finance", { headers: auth(readerToken) });
const created = await app.request("/api/app/rbac/divisions", { method: "POST", headers: json(superToken), body: JSON.stringify(payload) });
```

Multipart upload:

```ts
const form = new FormData();
form.append("file", new File([pngBytes], "signature.png", { type: "image/png" }));
const res = await app.request("/api/app/me/signature", { method: "POST", headers: auth(noPermToken), body: form });   // self-service: no key needed
```

## Envelopes

```ts
// success: { status: "success", data }
const body = (await res.json()) as { data: { slug: string } };
expect(res.status).toBe(201);
expect(ResponseDivisionSchema.safeParse(body.data).success).toBe(true);

// error: { success: false, error, message, code, details?, requestId }
const err = (await res.json()) as { code: string; details?: unknown };
expect(res.status).toBe(409);
expect(err.code).toBe("STALE_VERSION");
```

Always assert `res.status` explicitly, not only the body.

## Pattern for one endpoint

| Case | Assertion |
|---|---|
| Happy path | Status, envelope, DTO `safeParse`, persisted state, activity-log row for a mutation |
| Missing or invalid input | 422 with `details`, or 400 for a module rule; no side effect |
| No token | 401, no side effect |
| Token without the key | 403, no data in the body |
| Missing resource | 404 |
| State or version conflict | 409 with the module's code; the row unchanged |
| Race or unique constraint | Two parallel requests: one success, one expected error |
| Idempotency | Exact retry → no second effect; another payload with the same key → 409 |

Source: `docs/testing/api-integration.md`. Global rate limiting is off in tests; do not assert 429
through the global limiter.

## Spying inside a route test

A route test may `spyOn` a service function to force an error path the data cannot reach
or to observe the call (`spyOn(divisionService, "<function>")`). Restore it in `afterEach` (`mockRestore()`). Never `mock.module` on a
module that other test files import.
