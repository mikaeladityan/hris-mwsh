import { describe, expect, test } from "vitest";
import { QueryActivityLogSchema } from "@hris/shared/activity-log/activity-log.schema";
import { QueryUserSchema } from "@hris/shared/user/user.schema";
import { parseListSearch } from "@/lib/list-search";

// AC47: a list route URL with a bad value and an unknown key renders with the defaults. It never throws (BR33).
describe("list route search (AC47)", () => {
    const bad = { page: "abc", foo: "1" };

    test.each([
        ["activity log", QueryActivityLogSchema],
        ["user", QueryUserSchema],
    ])("%s: a bad page gives page 1 and the unknown key is dropped", (_name, schema) => {
        const result = parseListSearch(schema, bad);

        expect(result).toMatchObject({ page: 1 });
        expect(result).not.toHaveProperty("foo");
    });

    test("keeps the valid keys next to a bad page", () => {
        expect(parseListSearch(QueryActivityLogSchema, { ...bad, take: "50" })).toMatchObject({ page: 1, take: 50 });
    });
});
