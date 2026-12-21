# Template 06 — Tests

Two files per feature, in `apps/api/src/test/<feature>/` (outside the module):
- `<feature>.service.test.ts` — business rules against the real test Postgres (T01, T04).
- `<feature>.routes.test.ts` — the HTTP flow through `app.request()`: middleware, validation,
  permission, controller, service, envelope (T02).

Both run under `bun test` with `src/test/preload.ts` (reset database and Redis before and after
the run). Import from `bun:test`. Run one file with
`cd apps/api && NODE_ENV=test bun test --serial src/test/suppliers/supplier.service.test.ts`.

## `src/test/suppliers/supplier.service.test.ts`

```ts
import { afterEach, beforeEach, describe, expect, it } from "bun:test";
import prisma from "../../config/prisma.js";
import * as SupplierService from "../../modules/application/suppliers/supplier.service.js";
import { BadRequestError, NotFoundError } from "../../lib/errors.js";
import { ResponseSupplierSchema } from "../../modules/application/suppliers/supplier.schema.js";

const PREFIX = "PT SVC-TEST";                       // unique fixture prefix (T06)
const actor = "test-actor@flamboyan.com";

async function cleanup() {
    await prisma.supplier.deleteMany({ where: { name: { startsWith: PREFIX } } });
}
beforeEach(cleanup);
afterEach(cleanup);

describe("SupplierService.create", () => {
    it("creates a supplier with a generated code and the actor as updated_by", async () => {
        const res = await SupplierService.create({ name: `${PREFIX} Mitra`, source: "LOCAL", currency: "IDR" }, actor);

        expect(res.updated_by).toBe(actor);
        expect(res.code).toMatch(/^SUP-[A-Z0-9]{5}-\d{4}$/);
        expect(ResponseSupplierSchema.safeParse(res).success).toBe(true);   // contract check (H04)
    });

    it("rejects a duplicate name with BadRequestError", async () => {
        await SupplierService.create({ name: `${PREFIX} Mitra`, source: "LOCAL", currency: "IDR" }, actor);

        await expect(SupplierService.create({ name: `${PREFIX} Mitra`, source: "LOCAL", currency: "IDR" }, actor))
            .rejects.toThrow(BadRequestError);
    });
});

describe("SupplierService.softDelete", () => {
    it("moves the supplier to the trash and hides it from detail", async () => {
        const created = await SupplierService.create({ name: `${PREFIX} Trash`, source: "LOCAL", currency: "IDR" }, actor);

        await SupplierService.softDelete(created.slug, actor);

        await expect(SupplierService.detail(created.slug)).rejects.toThrow(NotFoundError);
    });

    it("rejects a second delete of the same supplier", async () => {
        const created = await SupplierService.create({ name: `${PREFIX} Twice`, source: "LOCAL", currency: "IDR" }, actor);
        await SupplierService.softDelete(created.slug, actor);

        await expect(SupplierService.softDelete(created.slug, actor)).rejects.toMatchObject({ statusCode: 400 });
    });

    it("parallel deletes trash the supplier once", async () => {               // T07
        const created = await SupplierService.create({ name: `${PREFIX} Race`, source: "LOCAL", currency: "IDR" }, actor);

        const results = await Promise.allSettled(Array.from({ length: 10 }, () => SupplierService.softDelete(created.slug, actor)));

        expect(results.filter((r) => r.status === "fulfilled")).toHaveLength(1);
        expect(results.filter((r) => r.status === "rejected")).toHaveLength(9);
    });
});
```

Per service function: success + every error it throws (T01). For a document service, add the
T07 race (Pattern B with a held row lock when order matters), the T08 idempotency tests, and one
test per abuse-case row (T11) — `backend-testing` → `references/integrity.md`.

## `src/test/suppliers/supplier.routes.test.ts`

```ts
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
    readerToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["supplier:read"], is_system: false, email: "reader@test.local" });
});

beforeEach(async () => {
    await prisma.supplier.deleteMany({ where: { name: { startsWith: "PT ROUTE-TEST" } } });
});

describe("/api/app/suppliers", () => {
    it("returns 401 without a token", async () => {
        const res = await app.request("/api/app/suppliers");
        expect(res.status).toBe(401);
    });

    it("returns 403 without the permission", async () => {
        const res = await app.request("/api/app/suppliers", { headers: auth(noPermToken) });
        expect(res.status).toBe(403);
    });

    it("returns 403 when a reader creates", async () => {                     // read key ≠ write key
        const res = await app.request("/api/app/suppliers", {
            method: "POST", headers: json(readerToken), body: JSON.stringify({ name: "PT ROUTE-TEST A" }),
        });
        expect(res.status).toBe(403);
    });

    it("creates a supplier and writes the activity log", async () => {
        const res = await app.request("/api/app/suppliers", {
            method: "POST", headers: json(superToken),
            body: JSON.stringify({ name: "PT ROUTE-TEST Create", source: "LOCAL", currency: "IDR" }),
        });

        expect(res.status).toBe(201);
        const body = (await res.json()) as { data: { slug: string } };
        expect(body.data.slug).toBe("pt-route-test-create");
        const logs = await prisma.loggingActivity.count({ where: { email: "superadmin@test.local", activity: "CREATE" } });
        expect(logs).toBeGreaterThan(0);
    });

    it("returns 422 for an invalid body", async () => {
        const res = await app.request("/api/app/suppliers", {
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

Add one route or service test per sort key of the Query schema (`sortBy=name`, `sortBy=country`,
both directions) and the trash filter. The raw SQL report order has its own switch; test each
branch.

## Modules that move stock or money, or change a status

Add, at the service level:
- T07 — 10 parallel calls (or a held-lock deterministic race) with the invariant asserted from the database;
- T08 — replay, other payload → 409 `IDEMPOTENCY_CONFLICT`, parallel identical → one effect, key per actor;
- T11 — one test per abuse-case row of `docs/modules/<module>/README.md`.
