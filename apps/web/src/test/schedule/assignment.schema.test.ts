import { describe, expect, it } from "vitest";
import { QueryScheduleAssignmentSchema, toScheduleAssignmentQuery } from "@hris/shared/schedule/assignment-query.schema";

const ID = "11111111-1111-4111-8111-111111111111";

describe("QueryScheduleAssignmentSchema (FD04, AC4)", () => {
    it("reads page, take, and filters from URL strings", () => {
        const parsed = QueryScheduleAssignmentSchema.parse({ page: "2", take: "50", pattern_id: ID, target_level: "LOCATION", status: "ACTIVE", search: "toko" });
        expect(parsed).toMatchObject({ page: 2, take: 50, pattern_id: ID, target_level: "LOCATION", status: "ACTIVE", search: "toko" });
    });

    it("rejects an unknown level or status, a take above 100, and a page below 1", () => {
        expect(QueryScheduleAssignmentSchema.safeParse({ target_level: "STORE" }).success).toBe(false);
        expect(QueryScheduleAssignmentSchema.safeParse({ status: "LIVE" }).success).toBe(false);
        expect(QueryScheduleAssignmentSchema.safeParse({ take: "101" }).success).toBe(false);
        expect(QueryScheduleAssignmentSchema.safeParse({ page: "0" }).success).toBe(false);
    });

    it("rejects a pattern id that is not a UUID", () => {
        expect(QueryScheduleAssignmentSchema.safeParse({ pattern_id: "abc" }).success).toBe(false);
    });

    it("rejects a page window above 10,000 rows", () => {
        expect(QueryScheduleAssignmentSchema.safeParse({ page: "401", take: "25" }).success).toBe(false);
    });

    it("leaves the status empty by default, so the API shows live and upcoming rows", () => {
        expect(QueryScheduleAssignmentSchema.parse({}).status).toBeUndefined();
    });

    it("maps the filters to the generated query without extra keys", () => {
        expect(toScheduleAssignmentQuery({ page: 2, take: 25, status: "UPCOMING" })).toEqual({
            search: undefined,
            pattern_id: undefined,
            target_level: undefined,
            status: "UPCOMING",
            page: 2,
            take: 25,
        });
    });
});
