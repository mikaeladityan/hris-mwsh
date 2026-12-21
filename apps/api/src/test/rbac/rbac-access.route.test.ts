import { beforeAll, expect, test } from "bun:test";
import app from "../../app.js";
import { encryptAccess } from "../../lib/paseto.js";
import { TEST_STAFF_ID } from "../setup.js";

// Spec §10 / Review Focus 4: a holder of system:account:assign only opens the
// org chart read-only and may assign, but no structure mutation passes.
const BASE = "/api/app/rbac";
const ID = "11111111-1111-4111-8111-111111111111";
let token: string;

beforeAll(async () => {
    token = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["system:account:assign"], is_system: false, email: "staff@test.local" });
});

const send = (method: string, path: string, body?: object) =>
    app.request(`${BASE}${path}`, {
        method,
        headers: { Authorization: `Bearer ${token}`, ...(body ? { "Content-Type": "application/json" } : {}) },
        ...(body ? { body: JSON.stringify(body) } : {}),
    });

test("reads return 200", async () => {
    for (const path of ["/divisions/tree", "/divisions", "/positions", "/roles", "/permissions", "/accounts"]) {
        expect({ path, status: (await send("GET", path)).status }).toEqual({ path, status: 200 });
    }
});

test("every Division, Position and Role mutation returns 403", async () => {
    const mutations: Array<[string, string, object?]> = [
        ["POST", "/divisions", { name: "x" }],
        ["PATCH", `/divisions/${ID}`, { name: "x" }],
        ["PATCH", `/divisions/${ID}/visibility?action=hide`],
        ["DELETE", `/divisions/${ID}/hard`],
        ["POST", "/positions", { name: "x" }],
        ["PATCH", `/positions/${ID}`, { name: "x" }],
        ["PUT", "/positions/order", { ids: [ID] }],
        ["DELETE", `/positions/${ID}`],
        ["POST", "/roles", { division_id: ID, position_id: ID }],
        ["PUT", `/roles/${ID}/permissions`, { permissions: [] }],
        ["DELETE", `/roles/${ID}`],
    ];
    for (const [method, path, body] of mutations) {
        expect({ method, path, status: (await send(method, path, body)).status }).toEqual({ method, path, status: 403 });
    }
});
