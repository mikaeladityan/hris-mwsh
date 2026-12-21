import { describe, expect, test } from "bun:test";
import { assertSeedTarget } from "../../lib/seed-guard.js";

const URL = "postgresql://user:pw@localhost:5432/hris_test?schema=public";

describe("assertSeedTarget", () => {
    test("returns the database name when the confirmation matches", () => {
        expect(assertSeedTarget(URL, "hris_test")).toBe("hris_test");
    });

    test("refuses when no confirmation is given and names the target", () => {
        expect(() => assertSeedTarget(URL, undefined)).toThrow(/SEED_TARGET_DB=hris_test/);
        expect(() => assertSeedTarget(URL, "")).toThrow(/SEED_TARGET_DB=hris_test/);
    });

    test("refuses when the confirmation names a different database", () => {
        expect(() => assertSeedTarget(URL, "mandalika")).toThrow(/"mandalika".*"hris_test"/);
    });

    test("refuses when DATABASE_URL is missing or has no database", () => {
        expect(() => assertSeedTarget(undefined, "x")).toThrow(/DATABASE_URL/);
        expect(() => assertSeedTarget("postgresql://localhost:5432/", "x")).toThrow(/DATABASE_URL/);
    });
});
