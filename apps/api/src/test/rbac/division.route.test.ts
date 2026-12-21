import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { normalizeSlug } from "../../lib/utils/normalize-slug.js";
import { ResponseDivisionSchema, ResponseDivisionTreeNodeSchema } from "../../modules/application/rbac/division/division.schema.js";
import { cleanupRbacFixtures } from "../fixtures/rbac.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

const BASE = "/api/app/rbac/divisions";
const PREFIX = `drt-${Date.now()}`;
const ID = "11111111-1111-4111-8111-111111111111";
const json = { "Content-Type": "application/json" };
const auth = (token: string) => ({ Authorization: `Bearer ${token}` });
const staffToken = (perms: string[]) =>
    encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms, is_system: false, email: "staff@test.local" });

let superToken: string;
let noPermToken: string;
let divisionToken: string;
let assignOnlyToken: string;

beforeAll(async () => {
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: [], is_system: true, email: "superadmin@test.local" });
    noPermToken = await staffToken([]);
    divisionToken = await staffToken(["system:division:manage"]);
    assignOnlyToken = await staffToken(["system:account:assign"]);
});

afterAll(() => cleanupRbacFixtures(PREFIX));

const send = (method: string, path: string, token?: string, body?: object) =>
    app.request(`${BASE}${path}`, {
        method,
        headers: { ...(token ? auth(token) : {}), ...(body ? json : {}) },
        ...(body ? { body: JSON.stringify(body) } : {}),
    });

const createDiv = async (label: string, parentId: string | null = null) =>
    prisma.division.create({ data: { name: `${PREFIX} ${label}`, slug: normalizeSlug(`${PREFIX} ${label}`), parent_id: parentId } });

const ENDPOINTS: Array<[string, string, object?]> = [
    ["GET", ""],
    ["GET", "/tree"],
    ["GET", `/${ID}`],
    ["POST", "", { name: "x" }],
    ["PATCH", `/${ID}`, { name: "x" }],
    ["PATCH", `/${ID}/visibility?action=hide`],
    ["DELETE", `/${ID}/hard`],
];

describe("Division routes — auth", () => {
    test("401 without a token and 403 for a token without any RBAC key", async () => {
        for (const [method, path, body] of ENDPOINTS) {
            expect((await send(method, path, undefined, body)).status).toBe(401);
            expect((await send(method, path, noPermToken, body)).status).toBe(403);
        }
    });

    test("account:assign alone reads (200) but cannot mutate (403)", async () => {
        expect((await send("GET", "/tree", assignOnlyToken)).status).toBe(200);
        expect((await send("GET", "", assignOnlyToken)).status).toBe(200);
        for (const [method, path, body] of ENDPOINTS.filter(([m]) => m !== "GET")) {
            expect((await send(method, path, assignOnlyToken, body)).status).toBe(403);
        }
    });
});

describe("Division routes — behaviour", () => {
    test("GET /tree returns a contract-valid forest", async () => {
        const res = await send("GET", "/tree", superToken);
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponseDivisionTreeNodeSchema.array().safeParse(body.data).success).toBe(true);
    });

    test("POST creates a sub-division (201) and validates parent_id (422, 404)", async () => {
        const parent = await createDiv("Route Parent");
        const res = await send("POST", "", divisionToken, { name: `${PREFIX} Route Child`, parent_id: parent.id });
        expect(res.status).toBe(201);
        const body = (await res.json()) as { data: unknown };
        expect(ResponseDivisionSchema.parse(body.data).parent_id).toBe(parent.id);
        expect((await send("POST", "", divisionToken, { name: `${PREFIX} Bad`, parent_id: "x" })).status).toBe(422);
        expect((await send("POST", "", divisionToken, { name: `${PREFIX} Missing`, parent_id: ID })).status).toBe(404);
    });

    test("PATCH into a descendant returns 409 with code DIVISION_CYCLE", async () => {
        const a = await createDiv("Route Cyc A");
        const b = await createDiv("Route Cyc B", a.id);
        const res = await send("PATCH", `/${a.id}`, divisionToken, { parent_id: b.id });
        expect(res.status).toBe(409);
        expect(((await res.json()) as { code: string }).code).toBe("DIVISION_CYCLE");
    });

    test("two parallel moves that would form a cycle: one 200, one 409, no cycle in the DB", async () => {
        const a = await createDiv("Par A");
        const b = await createDiv("Par B", a.id);
        const c = await createDiv("Par C");
        const d = await createDiv("Par D", c.id);

        const [first, second] = await Promise.all([
            send("PATCH", `/${a.id}`, divisionToken, { parent_id: d.id }),
            send("PATCH", `/${c.id}`, divisionToken, { parent_id: b.id }),
        ]);
        expect([first.status, second.status].sort()).toEqual([200, 409]);
        const loser = first.status === 409 ? first : second;
        expect(((await loser.json()) as { code: string }).code).toBe("DIVISION_CYCLE");

        const rows = await prisma.division.findMany({ where: { id: { in: [a.id, b.id, c.id, d.id] } }, select: { id: true, parent_id: true } });
        const parentOf = new Map(rows.map((row) => [row.id, row.parent_id]));
        for (const start of parentOf.keys()) {
            let current: string | null = start;
            let steps = 0;
            while (current !== null) {
                current = parentOf.get(current) ?? null;
                steps += 1;
                expect(steps).toBeLessThan(10);
            }
        }
    });

    test("visibility and hard delete follow the service rules", async () => {
        const div = await createDiv("Route Vis");
        expect((await send("PATCH", `/${div.id}/visibility?action=hide`, divisionToken)).status).toBe(200);
        expect((await send("GET", `/${div.id}`, superToken)).status).toBe(404);
        expect((await send("PATCH", `/${div.id}/visibility?action=show`, divisionToken)).status).toBe(200);
        expect((await send("PATCH", `/${div.id}/visibility?action=nope`, divisionToken)).status).toBe(422);
        expect((await send("DELETE", `/${div.id}/hard`, divisionToken)).status).toBe(200);
    });

    test("GET ?visibility=hidden|all needs system:division:manage (#114)", async () => {
        const div = await createDiv("Route Hidden List");
        await send("PATCH", `/${div.id}/visibility?action=hide`, divisionToken);
        for (const visibility of ["hidden", "all"]) {
            expect((await send("GET", `?visibility=${visibility}`, assignOnlyToken)).status).toBe(403);
            const res = await send("GET", `?visibility=${visibility}&search=${encodeURIComponent(`${PREFIX} Route Hidden`)}`, divisionToken);
            expect(res.status).toBe(200);
            const body = (await res.json()) as { data: { items: Array<{ id: string; deleted_at: string | null }> } };
            expect(body.data.items.map((item) => item.id)).toContain(div.id);
        }
        expect((await send("GET", "?visibility=active", assignOnlyToken)).status).toBe(200);
        expect((await send("GET", "?visibility=deleted", divisionToken)).status).toBe(422);
    });

    test("the System Division cannot be hidden", async () => {
        const system = await prisma.division.findUniqueOrThrow({ where: { slug: "system" } });
        const res = await send("PATCH", `/${system.id}/visibility?action=hide`, superToken);
        expect(res.status).toBe(409);
        expect((await prisma.division.findUniqueOrThrow({ where: { id: system.id } })).deleted_at).toBeNull();
    });
});
