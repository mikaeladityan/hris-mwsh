import { describe, expect, test } from "bun:test";
import { Hono } from "hono";
import { env } from "../../config/env.js";
import { redisClient } from "../../config/redis.js";
import { BadRequestError, ConflictError } from "../../lib/errors.js";
import { encryptAccess } from "../../lib/paseto.js";
import { assertReportSize, assertSelectedMembership, escapeCell, serializeTableReportCsv } from "../../lib/table-report.js";
import { errorHandler } from "../../middleware/error.handler.js";
import { rateLimitRequestKey } from "../../middleware/rate.limit.js";
import { limitTableReports } from "../../middleware/report-rate-limit.js";

// S15: a report takes 30 requests a minute per account and per client address. The two budgets are tested apart:
// each test exceeds one budget only, so removing either limiter fails a test.
describe("limitTableReports: one shared factory for the report budget (S15)", () => {
    const ADDRESS_A = "10.20.0.1";
    const ADDRESS_B = "10.20.0.2";
    const ADDRESS_C = "10.20.0.3";
    const ACCOUNT_A = "table-report-account-a";
    const ACCOUNT_B = "table-report-account-b";
    const ACCOUNT_C = "table-report-account-c";

    const probeFor = (namespace: string): Hono => {
        const probe = new Hono();
        probe.onError(errorHandler);
        probe.post("/", limitTableReports(namespace), (c) => c.text("ok"));
        return probe;
    };

    const tokenOf = (sub: string): Promise<string> => encryptAccess({
        sub, role: "staff", email: `${sub}@test.local`, perms: [], is_system: false,
    });

    // hono/bun reads the client address from the Bun server object passed as the environment (c.env.server).
    const send = (probe: Hono, address: string, token?: string): Promise<Response> => Promise.resolve(probe.request("/", {
        method: "POST",
        headers: token ? { Authorization: `Bearer ${token}` } : {},
    }, { server: { requestIP: () => ({ address, family: "IPv4", port: 1 }) } }));

    // The Redis keys of one test: the account bucket of the namespace and the address bucket of `<namespace>-ip`.
    const keysOf = (namespace: string, accounts: string[], addresses: string[]): string[] => [
        ...accounts.map((sub) => rateLimitRequestKey(namespace, `account:${sub}`)),
        ...addresses.map((address) => rateLimitRequestKey(`${namespace}-ip`, `ip:${address}`)),
    ];

    test("the per-IP bucket keeps the namespace `<namespace>-ip` of each report", async () => {
        const previous = env.NODE_ENV;
        const namespace = `table-report-factory-${Date.now()}`;
        const keys = [
            rateLimitRequestKey(`${namespace}-ip`, "ip:127.0.0.1"),
            rateLimitRequestKey(namespace, "ip:127.0.0.1"),
        ];
        env.NODE_ENV = "production";
        try {
            const probe = probeFor(namespace);

            expect((await probe.request("/", { method: "POST" })).status).toBe(200);
            expect(await redisClient.exists(keys[0]!)).toBe(1);
        } finally {
            env.NODE_ENV = previous;
            await redisClient.del(...keys);
        }
    });

    test("the IP budget holds one address to 30 reports a minute, across two accounts", async () => {
        const previous = env.NODE_ENV;
        const namespace = `table-report-ip-${Date.now()}`;
        const keys = keysOf(namespace, [ACCOUNT_A, ACCOUNT_B, ACCOUNT_C], [ADDRESS_A]);
        const [tokenA, tokenB, tokenC] = await Promise.all([ACCOUNT_A, ACCOUNT_B, ACCOUNT_C].map(tokenOf));
        env.NODE_ENV = "production";
        try {
            const probe = probeFor(namespace);
            for (let index = 0; index < 30; index++) {
                expect((await send(probe, ADDRESS_A, index % 2 === 0 ? tokenA : tokenB)).status).toBe(200);
            }
            expect(await redisClient.zcard(rateLimitRequestKey(`${namespace}-ip`, `ip:${ADDRESS_A}`))).toBe(30);
            // Account C has no request yet, so only the IP budget can refuse it.
            expect((await send(probe, ADDRESS_A, tokenC)).status).toBe(429);
        } finally {
            env.NODE_ENV = previous;
            await redisClient.del(...keys);
        }
    });

    test("the account budget holds one account to 30 reports a minute, across two addresses", async () => {
        const previous = env.NODE_ENV;
        const namespace = `table-report-account-${Date.now()}`;
        const keys = keysOf(namespace, [ACCOUNT_A], [ADDRESS_A, ADDRESS_B, ADDRESS_C]);
        const tokenA = await tokenOf(ACCOUNT_A);
        env.NODE_ENV = "production";
        try {
            const probe = probeFor(namespace);
            for (let index = 0; index < 30; index++) {
                expect((await send(probe, index % 2 === 0 ? ADDRESS_A : ADDRESS_B, tokenA)).status).toBe(200);
            }
            expect(await redisClient.zcard(rateLimitRequestKey(namespace, `account:${ACCOUNT_A}`))).toBe(30);
            // Address C has no request yet, so only the account budget can refuse account A.
            expect((await send(probe, ADDRESS_C, tokenA)).status).toBe(429);
        } finally {
            env.NODE_ENV = previous;
            await redisClient.del(...keys);
        }
    });
});

describe("escapeCell: formula-safe CSV cells (S18, AB2)", () => {
    test("writes null as an empty cell and booleans as TRUE or FALSE", () => {
        expect(escapeCell(null)).toBe("");
        expect(escapeCell(true)).toBe("TRUE");
        expect(escapeCell(false)).toBe("FALSE");
    });
    test("writes a number as text and never escapes it, even a negative one", () => {
        expect(escapeCell(0.9)).toBe("0.9");
        expect(escapeCell(-1)).toBe("-1");
    });
    test("gives the apostrophe prefix to text that starts with a formula character", () => {
        for (const lead of ["=", "+", "-", "@", "\t", "\r", "\n", "＝", "＋", "－", "＠"]) {
            expect(escapeCell(`${lead}SUM(A1)`)).toContain(`'${lead}`);
        }
        expect(escapeCell("=SUM(A1)")).toBe("'=SUM(A1)");
    });
    test("keeps plain text as it is", () => {
        expect(escapeCell("PRD-FO-AAA uji")).toBe("PRD-FO-AAA uji");
    });
    test("quotes a text with a comma and doubles its quotes", () => {
        expect(escapeCell('say "hi", now')).toBe('"say ""hi"", now"');
    });
    test("quotes a text with a line break, so the CRLF stays inside one cell", () => {
        expect(escapeCell("a\r\nb")).toBe('"a\r\nb"');
    });
    test("protects a text that starts with a line feed, inside quotes", () => {
        expect(escapeCell("\nBotol kaca")).toBe(`"'\nBotol kaca"`);
    });
});

describe("serializeTableReportCsv: UTF-8 BOM, CRLF, escaped cells (S18)", () => {
    test("writes the BOM, the header, one line per row, and CRLF line ends", () => {
        const bytes = serializeTableReportCsv({
            columns: [{ key: "a", label: "FG SKU" }, { key: "b", label: "QUANTITY" }],
            rows: [{ a: "=X", b: 0.9 }, { a: "PRD-1", b: null }],
        });
        const text = bytes.toString("utf8");

        expect(bytes.subarray(0, 3).equals(Buffer.from([0xef, 0xbb, 0xbf]))).toBe(true);
        expect(text.slice(1)).toBe("FG SKU,QUANTITY\r\n'=X,0.9\r\nPRD-1,\r\n");
    });
});

describe("table report guards", () => {
    test("accepts integer counts through the cap", () => {
        for (const count of [0, 1, 50_000]) expect(() => assertReportSize(count)).not.toThrow();
    });
    test("rejects invalid counts before materialization", () => {
        for (const count of [-1, 0.5, 50_001, NaN, Infinity]) {
            let loaded = false;
            expect(() => { assertReportSize(count); loaded = true; }).toThrow(BadRequestError);
            expect(loaded).toBe(false);
        }
        try { assertReportSize(50_001); } catch (error) {
            expect(error).toBeInstanceOf(BadRequestError);
            if (error instanceof BadRequestError) {
                expect(error.statusCode).toBe(400);
                expect(error.message).toContain("Persempit filter");
            }
        }
    });
    test("matches string and numeric IDs without coercion or click order", () => {
        expect(() => assertSelectedMembership([2, 1], [1, 2])).not.toThrow();
        expect(() => assertSelectedMembership(["b", "a"], ["a", "b"])).not.toThrow();
        expect(() => assertSelectedMembership<string | number>([1], ["1"])).toThrow(ConflictError);
    });
    test("uses a generic conflict without exposing missing identifiers", () => {
        try { assertSelectedMembership(["private-record"], []); } catch (error) {
            expect(error).toBeInstanceOf(ConflictError);
            if (error instanceof ConflictError) {
                expect(error.statusCode).toBe(409);
                expect(error.message).toBe("Pilihan data berubah. Refresh dan pilih ulang.");
                expect(error.message).not.toContain("private-record");
            }
        }
    });
});
