import { describe, expect, it } from "vitest";
import {
    QueryActivityLogSchema,
    RequestActivityLogSchema,
    LOG_ACTIVITIES,
} from "@/features/activity-log/activity-log.schema";

describe("QueryActivityLogSchema", () => {
    it("parses numeric strings and converts dates", () => {
        const parsed = QueryActivityLogSchema.parse({
            page: "3",
            take: "10",
            date_from: "2026-01-01",
        });
        expect(parsed.page).toBe(3);
        expect(parsed.take).toBe(10);
        expect(parsed.date_from).toBeInstanceOf(Date);
    });

    it("rejects take above 500", () => {
        expect(QueryActivityLogSchema.safeParse({ take: 501 }).success).toBe(false);
    });

    it("rejects an unknown activity", () => {
        expect(QueryActivityLogSchema.safeParse({ activity: "PRINT" }).success).toBe(false);
    });

    it("accepts every known activity", () => {
        for (const a of LOG_ACTIVITIES) {
            expect(QueryActivityLogSchema.safeParse({ activity: a }).success).toBe(true);
        }
    });
});

describe("RequestActivityLogSchema", () => {
    it("accepts olderThan with 365 days", () => {
        expect(RequestActivityLogSchema.safeParse({ mode: "olderThan", days: 365 }).success).toBe(true);
    });

    it("rejects olderThan with 364 days", () => {
        expect(RequestActivityLogSchema.safeParse({ mode: "olderThan", days: 364 }).success).toBe(false);
    });

    it("rejects olderThan with days < 1", () => {
        expect(RequestActivityLogSchema.safeParse({ mode: "olderThan", days: 0 }).success).toBe(false);
    });

    it("rejects the removed all purge", () => {
        expect(RequestActivityLogSchema.safeParse({ mode: "all" }).success).toBe(false);
    });

    it("rejects an unknown mode", () => {
        expect(RequestActivityLogSchema.safeParse({ mode: "everything" }).success).toBe(false);
    });
});
