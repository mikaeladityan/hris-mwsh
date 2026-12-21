import { describe, expect, it } from "vitest";
import { buildActivityLogQueryParams } from "@/features/activity-log/components";

describe("buildActivityLogQueryParams", () => {
    it("returns no query when the date range is inverted", () => {
        expect(
            buildActivityLogQueryParams({ date_from: "2026-02-01", date_to: "2026-01-01" }, 1, 20),
        ).toBeNull();
    });
});
