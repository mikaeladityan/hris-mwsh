import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/activity-log/activity-log.functions", () => ({
    activityLogListFn: vi.fn(),
    activityLogCleanFn: vi.fn(),
    activityLogCleanStatusFn: vi.fn(),
}));

import * as fns from "@/features/activity-log/activity-log.functions";
import * as activityLogService from "@/features/activity-log/activity-log.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

describe("activityLogService.list", () => {
    it("calls activityLogListFn with an empty query when no filter is set", async () => {
        vi.mocked(fns.activityLogListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20 }));
        await activityLogService.list();
        expect(fns.activityLogListFn).toHaveBeenCalledWith({ data: { query: {} } });
    });

    it("sends filters, with dates as ISO strings", async () => {
        vi.mocked(fns.activityLogListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20 }));
        await activityLogService.list({
            search: "login",
            email: "a@b.com",
            activity: "LOGIN",
            date_from: new Date("2026-01-01T00:00:00.000Z"),
            date_to: new Date("2026-02-01T00:00:00.000Z"),
            page: 2,
            take: 50,
        });
        expect(fns.activityLogListFn).toHaveBeenCalledWith({
            data: {
                query: {
                    search: "login",
                    email: "a@b.com",
                    activity: "LOGIN",
                    date_from: "2026-01-01T00:00:00.000Z",
                    date_to: "2026-02-01T00:00:00.000Z",
                    page: 2,
                    take: 50,
                },
            },
        });
    });
});

describe("activityLogService.clean", () => {
    it("calls activityLogCleanFn with the olderThan body", async () => {
        vi.mocked(fns.activityLogCleanFn).mockResolvedValueOnce(ok({ jobId: "job-1" }));
        await activityLogService.clean({ mode: "olderThan", days: 365 });
        expect(vi.mocked(fns.activityLogCleanFn).mock.calls).toEqual([[{ data: { body: { mode: "olderThan", days: 365 } } }]]);
    });

    it("keeps the 409 of a clean that is already running", async () => {
        vi.mocked(fns.activityLogCleanFn).mockResolvedValueOnce({ ok: false, status: 409, message: "running" } as never);
        await expect(activityLogService.clean({ mode: "olderThan", days: 365 })).rejects.toMatchObject({ status: 409 });
    });
});

describe("activityLogService.getCleanStatus", () => {
    it("calls activityLogCleanStatusFn with the job id", async () => {
        vi.mocked(fns.activityLogCleanStatusFn).mockResolvedValueOnce(ok({ jobId: "job-1", status: "active" }));
        await activityLogService.getCleanStatus("job-1");
        expect(fns.activityLogCleanStatusFn).toHaveBeenCalledWith({ data: { params: { jobId: "job-1" } } });
    });
});
