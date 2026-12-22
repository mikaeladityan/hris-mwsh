import { skipToken } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/activity-log/activity-log.service", () => ({
    list: vi.fn(),
}));

import * as activityLogService from "@/features/activity-log/activity-log.service";
import {
    ACTIVITY_LOG_DEFAULT_PAGE,
    ACTIVITY_LOG_DEFAULT_PARAMS,
    ACTIVITY_LOG_DEFAULT_TAKE,
    activityLogKeys,
    activityLogQueries,
} from "@/features/activity-log/activity-log.queries";

afterEach(() => vi.resetAllMocks());

describe("activityLogQueries.list", () => {
    it("keeps the list paged with the default window of 20 rows (A6: the list mode does not change)", () => {
        expect(ACTIVITY_LOG_DEFAULT_PAGE).toBe(1);
        expect(ACTIVITY_LOG_DEFAULT_TAKE).toBe(20);
        expect(ACTIVITY_LOG_DEFAULT_PARAMS).toEqual({ page: 1, take: 20 });
    });

    it("nests the list key under the feature root key", () => {
        const options = activityLogQueries.list({ page: 2, take: 20 });
        expect(options.queryKey).toEqual(["activity-log", "list", { page: 2, take: 20 }]);
        expect(options.queryKey.slice(0, 1)).toEqual([...activityLogKeys.all]);
    });

    it("splits the key per filter, so cached pages never mix", () => {
        const first = activityLogQueries.list({ page: 1, take: 20, search: "login" });
        const second = activityLogQueries.list({ page: 1, take: 20, search: "logout" });
        expect(first.queryKey).not.toEqual(second.queryKey);
    });

    it("does not override the staleTime of the global defaults", () => {
        expect(activityLogQueries.list({ page: 1, take: 20 }).staleTime).toBeUndefined();
    });

    it("AC-L14: passes company_code of each row from the service unchanged", async () => {
        const items = [
            { id: "1", activity: "CREATE", company_code: "MWS" },
            { id: "2", activity: "LOGIN", company_code: null },
        ];
        vi.mocked(activityLogService.list).mockResolvedValueOnce({ items, total: 2, page: 1, take: 20 } as never);
        const options = activityLogQueries.list({ page: 1, take: 20 });
        const queryFn = options.queryFn;
        if (typeof queryFn !== "function") throw new Error("queryFn must be a function when enabled");
        const result = await queryFn({} as never);
        expect(vi.mocked(activityLogService.list).mock.calls).toEqual([[{ page: 1, take: 20 }]]);
        expect(result.items.map((row) => row.company_code)).toEqual(["MWS", null]);
    });

    it("sends no request when the query is disabled (skipToken)", () => {
        expect(activityLogQueries.list({ page: 1, take: 20 }, false).queryFn).toBe(skipToken);
        expect(activityLogService.list).not.toHaveBeenCalled();
    });
});
