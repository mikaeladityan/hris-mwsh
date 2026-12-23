import { describe, expect, it } from "vitest";
import { QuerySchedulePatternSchema, toSchedulePatternQuery } from "@hris/shared/schedule/pattern-query.schema";

const ID = "11111111-1111-4111-8111-111111111111";

describe("QuerySchedulePatternSchema (FD04, AC1)", () => {
    it("reads page, take, and filters from URL strings", () => {
        const parsed = QuerySchedulePatternSchema.parse({ page: "3", take: "50", pattern_type: "SHIFT", company_id: ID, active: "true", search: "toko" });
        expect(parsed).toMatchObject({ page: 3, take: 50, pattern_type: "SHIFT", company_id: ID, active: true, search: "toko" });
    });

    it("rejects an unknown pattern type, a take above 100, and a page below 1", () => {
        expect(QuerySchedulePatternSchema.safeParse({ pattern_type: "NIGHT" }).success).toBe(false);
        expect(QuerySchedulePatternSchema.safeParse({ take: "101" }).success).toBe(false);
        expect(QuerySchedulePatternSchema.safeParse({ page: "0" }).success).toBe(false);
    });

    it("rejects a page window above 10,000 rows", () => {
        expect(QuerySchedulePatternSchema.safeParse({ page: "401", take: "25" }).success).toBe(false);
    });

    it("maps the filters to the generated query without extra keys", () => {
        expect(toSchedulePatternQuery({ page: 2, take: 25, sortBy: "name", sortOrder: "asc" })).toEqual({
            search: undefined,
            pattern_type: undefined,
            company_id: undefined,
            active: undefined,
            page: 2,
            take: 25,
            sortBy: "name",
            sortOrder: "asc",
        });
    });
});
