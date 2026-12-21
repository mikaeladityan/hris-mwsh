import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { Hono } from "hono";
import { encryptAccess } from "../../lib/paseto.js";
import { UnauthorizedError } from "../../lib/errors.js";
import { authenticate, parseIssuedAt } from "../../middleware/auth.js";
import { errorHandler } from "../../middleware/error.handler.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture } from "../fixtures/rbac.js";
import type { RequestUser } from "../../types/index.js";

// S2 of docs/reviews/2026-11-24-auth-credential-hardening-be-security.md: a claim that Postgres cannot read as a
// timestamp answers 401, never a 500. `V3.encrypt` always rewrites `iat` from its own clock, so a token with a bad
// `iat` cannot be minted through `encryptAccess`; the parse helper carries that evidence, and the route below proves
// the happy path stays 200.
const PREFIX = `iat${Date.now()}`;

const app = new Hono<{ Variables: { user: RequestUser } }>();
app.onError(errorHandler);
app.use(authenticate);
app.get("/me", (c) => c.json(c.get("user")));

let accountId = "";

beforeAll(async () => {
    const role = await createRoleFixture(PREFIX, "role", { permissions: [] });
    accountId = await createAccountFixture(PREFIX, "u1", role.roleId);
});

afterAll(async () => {
    await cleanupRbacFixtures(PREFIX);
});

describe("parseIssuedAt (S2)", () => {
    test("a missing iat keeps the BR4 meaning: null, so the statement reads the epoch", () => {
        expect(parseIssuedAt(undefined)).toBeNull();
    });

    test("a valid ISO time passes through as the same instant", () => {
        expect(parseIssuedAt("2026-11-24T10:00:00.000Z")).toBe("2026-11-24T10:00:00.000Z");
        expect(parseIssuedAt("2026-11-24T17:00:00+07:00")).toBe("2026-11-24T10:00:00.000Z");
    });

    test("a value that is not a timestamp is 401, never a Postgres 22007", () => {
        for (const bad of ["not-a-date", "", "2026-13-45T00:00:00Z", "1700000000"]) {
            expect(() => parseIssuedAt(bad)).toThrow(UnauthorizedError);
            expect(() => parseIssuedAt(bad)).toThrow("Invalid or expired access token");
        }
    });
});

describe("the route behind authenticate (S2)", () => {
    test("a token with the issue time this issuer writes still answers 200", async () => {
        const token = await encryptAccess({
            sub: accountId, role: "r", perms: [], is_system: false, email: `${PREFIX}-u1@test.local`,
        });

        const response = await app.request("/me", { headers: { Authorization: `Bearer ${token}` } });

        expect(response.status).toBe(200);
        expect((await response.json()).id).toBe(accountId);
    });
});
