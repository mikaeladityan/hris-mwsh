# Template 06 — Tests

Two files per feature, in `apps/api/src/test/<feature>/` (outside the module):
- `<feature>.service.test.ts` — business rules against the real test Postgres (T01, T04).
- `<feature>.route.test.ts` — the HTTP flow through `app.request()`: middleware, validation,
  permission, controller, service, envelope (T02).

Both run under `bun test` with `src/test/preload.ts` (reset database and Redis before and after
the run). Import from `bun:test`. Run one file with
`cd apps/api && NODE_ENV=test bun test --serial src/test/rbac/division.service.test.ts`.
The real neighbor tests are `src/test/rbac/division.service.test.ts` and `src/test/rbac/division.route.test.ts`.

## `src/test/<feature>/<feature>.service.test.ts`

```ts
// src/test/employee/employee.service.test.ts
import { afterEach, beforeEach, describe, expect, it } from "bun:test";
import prisma from "../../config/prisma.js";
import * as EmployeeService from "../../modules/application/employee/employee.service.js";
import { BadRequestError, NotFoundError } from "../../lib/errors.js";
import { ResponseEmployeeSchema } from "../../modules/application/employee/employee.schema.js";

const PREFIX = "SVC-TEST";                          // unique fixture prefix (T06)
const actor = "test-actor@hris.test";

async function cleanup() {
    await prisma.employee.deleteMany({ where: { name: { startsWith: PREFIX } } });
}
beforeEach(cleanup);
afterEach(cleanup);

describe("EmployeeService.create", () => {
    it("creates an employee with a generated code and the actor as updated_by", async () => {
        const res = await EmployeeService.create({ name: `${PREFIX} Budi`, employment_type: "PERMANENT" }, actor);

        expect(res.updated_by).toBe(actor);
        expect(res.code).toMatch(/^EMP-[A-Z0-9]{5}-\d{4}$/);
        expect(ResponseEmployeeSchema.safeParse(res).success).toBe(true);   // contract check (H04)
    });

    it("rejects a duplicate name with BadRequestError", async () => {
        await EmployeeService.create({ name: `${PREFIX} Budi`, employment_type: "PERMANENT" }, actor);

        await expect(EmployeeService.create({ name: `${PREFIX} Budi`, employment_type: "PERMANENT" }, actor))
            .rejects.toThrow(BadRequestError);
    });
});

describe("EmployeeService.softDelete", () => {
    it("moves the employee to the trash and hides it from detail", async () => {
        const created = await EmployeeService.create({ name: `${PREFIX} Trash`, employment_type: "PERMANENT" }, actor);

        await EmployeeService.softDelete(created.slug, actor);

        await expect(EmployeeService.detail(created.slug)).rejects.toThrow(NotFoundError);
    });

    it("rejects a second delete of the same employee", async () => {
        const created = await EmployeeService.create({ name: `${PREFIX} Twice`, employment_type: "PERMANENT" }, actor);
        await EmployeeService.softDelete(created.slug, actor);

        await expect(EmployeeService.softDelete(created.slug, actor)).rejects.toMatchObject({ statusCode: 400 });
    });

    it("parallel deletes trash the employee once", async () => {               // T07
        const created = await EmployeeService.create({ name: `${PREFIX} Race`, employment_type: "PERMANENT" }, actor);

        const results = await Promise.allSettled(Array.from({ length: 10 }, () => EmployeeService.softDelete(created.slug, actor)));

        expect(results.filter((r) => r.status === "fulfilled")).toHaveLength(1);
        expect(results.filter((r) => r.status === "rejected")).toHaveLength(9);
    });
});
```

Per service function: success + every error it throws (T01). For a document service, add the
T07 race (Pattern B with a held row lock when order matters), the T08 idempotency tests, and one
test per abuse-case row (T11) — `backend-testing` → `references/integrity.md`.

## `src/test/<feature>/<feature>.route.test.ts`

```ts
// src/test/employee/employee.route.test.ts
import { beforeAll, beforeEach, describe, expect, it } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { getAllPermissions } from "../../lib/permissions.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

const ALL_PERMS = getAllPermissions().map((p) => p.key);
let superToken: string;
let noPermToken: string;
let readerToken: string;

const auth = (t: string) => ({ Authorization: `Bearer ${t}` });
const json = (t: string) => ({ ...auth(t), "content-type": "application/json" });

beforeAll(async () => {
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ALL_PERMS, is_system: true, email: "superadmin@test.local" });
    noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });
    readerToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["employee:read"], is_system: false, email: "reader@test.local" });
});

beforeEach(async () => {
    await prisma.employee.deleteMany({ where: { name: { startsWith: "ROUTE-TEST" } } });
});

describe("/api/app/employee", () => {
    it("returns 401 without a token", async () => {
        const res = await app.request("/api/app/employee");
        expect(res.status).toBe(401);
    });

    it("returns 403 without the permission", async () => {
        const res = await app.request("/api/app/employee", { headers: auth(noPermToken) });
        expect(res.status).toBe(403);
    });

    it("returns 403 when a reader creates", async () => {                     // read key ≠ write key
        const res = await app.request("/api/app/employee", {
            method: "POST", headers: json(readerToken), body: JSON.stringify({ name: "ROUTE-TEST A" }),
        });
        expect(res.status).toBe(403);
    });

    it("creates an employee and writes the activity log", async () => {
        const res = await app.request("/api/app/employee", {
            method: "POST", headers: json(superToken),
            body: JSON.stringify({ name: "ROUTE-TEST Create", employment_type: "PERMANENT" }),
        });

        expect(res.status).toBe(201);
        const body = (await res.json()) as { data: { slug: string } };
        expect(body.data.slug).toBe("route-test-create");
        const logs = await prisma.loggingActivity.count({ where: { email: "superadmin@test.local", activity: "CREATE" } });
        expect(logs).toBeGreaterThan(0);
    });

    it("returns 422 for an invalid body", async () => {
        const res = await app.request("/api/app/employee", {
            method: "POST", headers: json(superToken), body: JSON.stringify({ name: "" }),
        });
        expect(res.status).toBe(422);
    });
});
```

- Tokens come from `encryptAccess` with the seeded accounts `TEST_SUPERADMIN_ID` and
  `TEST_STAFF_ID` (`src/test/setup.ts`). An arbitrary `sub` fails `requireActive` with 401.
- A 403 test uses `is_system: false`; a system token bypasses `requirePerm` (T02).
- An S01 exception route: tests per `../../backend-dev-flow/references/rules/testing.md` → T02.
- Assert `res.status` explicitly. Parse the body with the shared schema when the shape matters.
- Rate limiting is off under `NODE_ENV=test`; do not test it through the global limiter.

## List sort keys

Add one route or service test per sort key of the Query schema (`sortBy=name`,
`sortBy=nationality`, both directions) and the trash filter. The raw SQL report order has its own
switch; test each branch.

## Modules that move money or balances, or change a status

Add, at the service level:
- T07 — 10 parallel calls (or a held-lock deterministic race) with the invariant asserted from the database;
- T08 — replay, other payload → 409 `IDEMPOTENCY_CONFLICT`, parallel identical → one effect, key per actor;
- T11 — one test per abuse-case row of `docs/modules/<module>/README.md`.
