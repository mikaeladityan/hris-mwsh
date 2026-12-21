import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import { encryptAccess } from "../../lib/paseto.js";
import { ResponsePositionSchema } from "../../modules/application/rbac/position/position.schema.js";
import { cleanupRbacFixtures } from "../fixtures/rbac.js";
import { TEST_STAFF_ID } from "../setup.js";

const BASE = "/api/app/rbac/positions";
const PREFIX = `prt-${Date.now()}`;
const ID = "11111111-1111-4111-8111-111111111111";
const json = { "Content-Type": "application/json" };
const staffToken = (perms: string[]) =>
    encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms, is_system: false, email: "staff@test.local" });

let noPermToken: string;
let positionToken: string;
let roleToken: string;
let assignOnlyToken: string;

beforeAll(async () => {
    noPermToken = await staffToken([]);
    positionToken = await staffToken(["system:position:manage"]);
    roleToken = await staffToken(["system:role:manage"]);
    assignOnlyToken = await staffToken(["system:account:assign"]);
});

afterAll(() => cleanupRbacFixtures(PREFIX));

const send = (method: string, path: string, token?: string, body?: object) =>
    app.request(`${BASE}${path}`, {
        method,
        headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}), ...(body ? json : {}) },
        ...(body ? { body: JSON.stringify(body) } : {}),
    });

const MUTATIONS: Array<[string, string, object?]> = [
    ["POST", "", { name: "x" }],
    ["PATCH", `/${ID}`, { name: "x" }],
    ["PUT", "/order", { ids: [ID] }],
    ["DELETE", `/${ID}`],
];

describe("Position routes — auth", () => {
    test("401 without a token and 403 without an RBAC key", async () => {
        for (const [method, path, body] of [["GET", ""] as [string, string], ...MUTATIONS]) {
            expect((await send(method, path, undefined, body)).status).toBe(401);
            expect((await send(method, path, noPermToken, body)).status).toBe(403);
        }
    });

    test("PUT order: 413 for a body over 64 KiB", async () => {
        expect((await send("PUT", "/order", positionToken, { ids: Array(3_000).fill(ID) })).status).toBe(413);
    });

    test("account:assign reads only; role:manage may create but not edit, order or delete", async () => {
        expect((await send("GET", "", assignOnlyToken)).status).toBe(200);
        for (const [method, path, body] of MUTATIONS) {
            expect((await send(method, path, assignOnlyToken, body)).status).toBe(403);
        }
        expect((await send("POST", "", roleToken, { name: `${PREFIX} By Role` })).status).toBe(201);
        for (const [method, path, body] of MUTATIONS.slice(1)) {
            expect((await send(method, path, roleToken, body)).status).toBe(403);
        }
    });
});

describe("Position routes — behaviour", () => {
    test("GET returns contract-valid rows; include_system is a strict boolean", async () => {
        const res = await send("GET", "?include_system=true", positionToken);
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponsePositionSchema.array().safeParse(body.data).success).toBe(true);
        expect((await send("GET", "?include_system=yes", positionToken)).status).toBe(422);
    });

    test("PUT /order: 422 for duplicate ids, 409 POSITION_ORDER_STALE for a stale set, 200 for the full set", async () => {
        expect((await send("PUT", "/order", positionToken, { ids: [ID, ID] })).status).toBe(422);
        const stale = await send("PUT", "/order", positionToken, { ids: [ID] });
        expect(stale.status).toBe(409);
        expect(((await stale.json()) as { code: string }).code).toBe("POSITION_ORDER_STALE");

        const list = (await (await send("GET", "", positionToken)).json()) as { data: Array<{ id: string }> };
        const ok = await send("PUT", "/order", positionToken, { ids: list.data.map((p) => p.id) });
        expect(ok.status).toBe(200);
    });

    test("PATCH and DELETE of a system Position return 403", async () => {
        const all = (await (await send("GET", "?include_system=true", positionToken)).json()) as {
            data: Array<{ id: string; is_system: boolean }>;
        };
        const system = all.data.find((p) => p.is_system);
        if (!system) throw new Error("seeded system Position missing");
        expect((await send("PATCH", `/${system.id}`, positionToken, { name: `${PREFIX} X` })).status).toBe(403);
        expect((await send("DELETE", `/${system.id}`, positionToken)).status).toBe(403);
    });

    test("POST 409 for a duplicate name; DELETE 200 for an unused Position", async () => {
        const created = await send("POST", "", positionToken, { name: `${PREFIX} Temp` });
        expect(created.status).toBe(201);
        const { data } = (await created.json()) as { data: { id: string } };
        expect((await send("POST", "", positionToken, { name: `${PREFIX} temp` })).status).toBe(409);
        expect((await send("DELETE", `/${data.id}`, positionToken)).status).toBe(200);
    });
});
