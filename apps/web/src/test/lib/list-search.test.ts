import { describe, expect, test } from "vitest";
import { z } from "zod";
import { STATUS } from "@hris/shared/enums";
import { withListWindow, zListTake, zQueryNumber } from "@hris/shared/lib/boundary";
import { parseListSearch, readPageSearch, readPeriodSearch } from "@/lib/list-search";

describe("readPeriodSearch", () => {
    test("keeps a real period and one real end", () => {
        expect(readPeriodSearch({ from: "2027-01-01", to: "2027-01-31" })).toStrictEqual({ from: "2027-01-01", to: "2027-01-31" });
        expect(readPeriodSearch({ to: "2027-03-01" })).toStrictEqual({ to: "2027-03-01" });
    });

    test("drops an end that is not a real date, a reversed period, and a period above 366 days", () => {
        expect(readPeriodSearch({ from: "2027-02-30" })).toStrictEqual({});
        expect(readPeriodSearch({ from: "2027-02-01", to: "2027-01-01" })).toStrictEqual({});
        expect(readPeriodSearch({ from: "2027-01-01", to: "2028-06-01" })).toStrictEqual({});
        expect(readPeriodSearch({ from: 5, to: ["2027-01-01"] })).toStrictEqual({});
    });
});

describe("readPageSearch", () => {
    test("reads page and take, and drops a take equal to the default", () => {
        expect(readPageSearch({})).toStrictEqual({ page: 1 });
        expect(readPageSearch({ page: "3", take: "10" })).toStrictEqual({ page: 3, take: 10 });
        expect(readPageSearch({ page: 2, take: 25 })).toStrictEqual({ page: 2 });
    });

    test("never throws and falls back to page 1 for an array, an object, zero, or text", () => {
        expect(readPageSearch({ page: [2] })).toStrictEqual({ page: 1 });
        expect(readPageSearch({ page: { toString: 0 } })).toStrictEqual({ page: 1 });
        expect(readPageSearch({ page: "0" })).toStrictEqual({ page: 1 });
        expect(readPageSearch({ page: "x", take: "x" })).toStrictEqual({ page: 1 });
        expect(readPageSearch({ take: 501 })).toStrictEqual({ page: 1 });
    });
});

/** A paged list query in the project shape: search, status, page, and take inside the list window. */
const QueryListSchema = withListWindow(z.object({
    search: z.string().optional(),
    status: z.enum(STATUS).optional(),
    page: zQueryNumber.pipe(z.number().int().min(1)).default(1),
    take: zListTake,
}));

describe("parseListSearch", () => {
    test("keeps valid keys", () => {
        expect(parseListSearch(QueryListSchema, { take: "500", search: "name" })).toMatchObject({ take: 500, search: "name" });
    });

    test("defaults a bad key and keeps valid keys", () => {
        expect(parseListSearch(QueryListSchema, { take: "900", search: "name" })).toMatchObject({ take: 25, search: "name" });
    });

    test("drops page when the list window is exceeded", () => {
        expect(parseListSearch(QueryListSchema, { page: "21", take: "500" })).toMatchObject({ page: 1, take: 500 });
    });

    test("keeps the status when take is invalid", () => {
        expect(parseListSearch(QueryListSchema, { status: "ACTIVE", take: "900" })).toMatchObject({ status: "ACTIVE", take: 25 });
    });

    test("keeps search after successive invalid take and page", () => {
        expect(parseListSearch(QueryListSchema, { take: "900", page: "500", search: "name" })).toMatchObject({ take: 25, page: 1, search: "name" });
    });

    test("retries when a later parse reveals another invalid key", () => {
        const schema = z.object({ take: z.number().default(25), page: z.number().default(1), sortBy: z.string().default("date") })
            .refine((value) => value.page < 100, { path: ["page"] });
        expect(parseListSearch(schema, { take: "bad", page: 500, sortBy: "name" })).toEqual({ take: 25, page: 1, sortBy: "name" });
    });

    test("falls back to empty input when an issue has no path", () => {
        const schema = z.object({ value: z.string().default("default") }).refine((value) => value.value !== "invalid");
        expect(parseListSearch(schema, { value: "invalid" })).toEqual({ value: "default" });
    });
});

const fieldSchema = z.object({
    search: z.string().optional(),
    code: z.string().optional(),
    page: z.number().int().min(1).default(1),
    mode: z.enum(["IN", "OUT"]).default("IN"),
    take: z.number().max(100).optional(),
});

describe("parseListSearch field by field", () => {
    test("keeps every valid key", () => {
        expect(parseListSearch(fieldSchema, { search: "GOR", code: "A1", page: 2, mode: "OUT", take: 50 })).toStrictEqual({
            search: "GOR",
            code: "A1",
            page: 2,
            mode: "OUT",
            take: 50,
        });
    });

    test("reads a number in a listed text key as text", () => {
        expect(parseListSearch(fieldSchema, { search: 30, code: 123 }, { textKeys: ["search", "code"] })).toMatchObject({
            search: "30",
            code: "123",
        });
    });

    test("keeps a number in a key that is not listed as text", () => {
        expect(parseListSearch(fieldSchema, { page: 7 }, { textKeys: ["search"] })).toMatchObject({ page: 7 });
    });

    test("drops a number in a key that is not listed as text, because the schema refuses it", () => {
        expect(parseListSearch(fieldSchema, { search: 30 }).search).toBeUndefined();
    });

    test("falls back to the default of an invalid field and keeps its valid siblings", () => {
        expect(parseListSearch(fieldSchema, { search: "GOR", page: "abc", mode: "BAD", take: 500 })).toStrictEqual({
            search: "GOR",
            page: 1,
            mode: "IN",
        });
    });

    test("drops a key the schema does not know", () => {
        expect(parseListSearch(fieldSchema, { foo: "bar", search: "GOR" })).toStrictEqual({ search: "GOR", page: 1, mode: "IN" });
    });

    test("does not let an undefined value overwrite a default", () => {
        const optionalMode = z.object({ mode: z.enum(["IN", "OUT"]).optional() });

        expect(parseListSearch(optionalMode, { mode: undefined }, { defaults: { mode: "IN" } })).toStrictEqual({ mode: "IN" });
    });

    test("uses the schema defaults when every field is invalid", () => {
        expect(parseListSearch(fieldSchema, { page: "x", mode: "BAD" })).toStrictEqual({ page: 1, mode: "IN" });
    });

    test("applies the defaults option to a missing or an invalid field", () => {
        const period = z.object({ year: z.number().int(), month: z.number().int().min(1).max(12) });
        const defaults = { year: 2026, month: 10 };

        expect(parseListSearch(period, { year: "x" }, { defaults })).toStrictEqual({ year: 2026, month: 10 });
        expect(parseListSearch(period, { month: 3 }, { defaults })).toStrictEqual({ year: 2026, month: 3 });
    });

    test("never throws when the defaults do not parse: it returns the default keys and undefined for the rest", () => {
        const required = z.object({ code: z.string(), page: z.number().int().default(1) });

        expect(parseListSearch(required, {})).toStrictEqual({ code: undefined, page: undefined });
        expect(parseListSearch(required, { page: "x" })).toStrictEqual({ code: undefined, page: undefined });
        expect(parseListSearch(required, { code: 5 }, { defaults: { page: 2 } })).toStrictEqual({ code: undefined, page: 2 });
    });

    test("keeps a valid key when a schema requires another key that the URL lacks", () => {
        const required = z.object({ issue: z.string(), page: z.number().int().default(1) });

        expect(parseListSearch(required, { page: 3, issue: "KEY" })).toStrictEqual({ issue: "KEY", page: 3 });
        expect(() => parseListSearch(required, { page: 3 })).not.toThrow();
    });
});
