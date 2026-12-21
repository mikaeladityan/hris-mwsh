import { afterEach, describe, expect, spyOn, test } from "bun:test";
import { Hono } from "hono";
import { z } from "zod";
import { logger } from "../../lib/logger.js";
import { validate } from "../../lib/validator.js";
import { createRequestLogger, requestLogger } from "../../middleware/request.logger.js";

const app = new Hono();
app.use("*", requestLogger);
app.post("/refused", (c) => c.json({ status: "error" }, 422));
app.post("/too-large", (c) => c.json({ status: "error" }, 413));
app.post("/valid", validate("json", z.object({ name: z.string() })), (c) => c.json({ status: "success" }, 200));

const warn = spyOn(logger, "warn");
const http = spyOn(logger, "http");
afterEach(() => {
    warn.mockClear();
    http.mockClear();
});

const post = (path: string, body: string) => app.request(path, {
    method: "POST",
    headers: { "content-type": "application/json", "content-length": String(Buffer.byteLength(body)) },
    body,
});

const metaOf = (spy: typeof warn) => (spy.mock.calls as unknown[][])[0]?.[1] as Record<string, unknown> | undefined;

describe("requestLogger — request body (N6)", () => {
    test("logs the raw body of a small refused request", async () => {
        await post("/refused", JSON.stringify({ name: "a" }));

        expect(metaOf(warn)?.body).toEqual({ name: "a" });
    });

    test("does not read the raw body above 64 KB", async () => {
        await post("/refused", JSON.stringify({ name: "x".repeat(65 * 1024) }));

        expect(metaOf(warn)).toBeDefined();
        expect(metaOf(warn)).not.toHaveProperty("body");
    });

    test("does not read the raw body of a 413", async () => {
        await post("/too-large", JSON.stringify({ name: "a" }));

        expect(metaOf(warn)).not.toHaveProperty("body");
    });

    test("logs the validated body of an accepted request", async () => {
        await post("/valid", JSON.stringify({ name: "a", extra: 1 }));

        expect(metaOf(http)?.body).toEqual({ name: "a" });
    });
});

// The caller configures which paths never log a body. The decision is made before the route runs, so it holds for
// accepted, refused and unauthenticated requests alike; the shared logger carries no product policy.
describe("createRequestLogger — omitBody option", () => {
    const scoped = new Hono();
    scoped.use("*", createRequestLogger({ omitBody: [{ methods: ["POST", "PUT", "PATCH"], path: /^\/private\// }] }));
    scoped.use("/private/guarded/*", async (c) => c.json({ status: "error" }, 401));
    scoped.post("/private/valid", validate("json", z.object({ note: z.string() })), (c) => c.json({ status: "success" }, 200));
    scoped.put("/private/refused", (c) => c.json({ status: "error" }, 422));
    scoped.post("/public/valid", validate("json", z.object({ note: z.string() })), (c) => c.json({ status: "success" }, 200));
    scoped.get("/private/read", (c) => c.json({ status: "success" }, 200));

    const send = (method: string, path: string, body: string) => scoped.request(path, {
        method,
        headers: { "content-type": "application/json", "content-length": String(Buffer.byteLength(body)) },
        body,
    });

    test("omits the validated body of an accepted request and keeps the request metadata", async () => {
        await send("POST", "/private/valid", JSON.stringify({ note: "RAHASIA-1" }));

        expect(metaOf(http)).toMatchObject({ method: "POST", path: "/private/valid", status: 200 });
        expect(metaOf(http)).not.toHaveProperty("body");
        expect(JSON.stringify(http.mock.calls)).not.toContain("RAHASIA-1");
    });

    test("omits the small raw body of a refused request", async () => {
        await send("PUT", "/private/refused", JSON.stringify({ note: "RAHASIA-2" }));

        expect(metaOf(warn)).toMatchObject({ method: "PUT", path: "/private/refused", status: 422 });
        expect(metaOf(warn)).not.toHaveProperty("body");
        expect(JSON.stringify(warn.mock.calls)).not.toContain("RAHASIA-2");
    });

    test("omits the body of an unauthenticated request that stops before the route", async () => {
        await send("PATCH", "/private/guarded/x", JSON.stringify({ note: "RAHASIA-3" }));

        expect(metaOf(warn)).toMatchObject({ status: 401 });
        expect(metaOf(warn)).not.toHaveProperty("body");
    });

    test("keeps the default behavior for other paths and for reads", async () => {
        await send("POST", "/public/valid", JSON.stringify({ note: "visible" }));
        expect(metaOf(http)?.body).toEqual({ note: "visible" });
        http.mockClear();

        await scoped.request("/private/read");
        expect(metaOf(http)).toMatchObject({ path: "/private/read", status: 200 });
    });
});
