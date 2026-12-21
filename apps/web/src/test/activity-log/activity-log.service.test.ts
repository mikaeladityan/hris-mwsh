import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({
    apiFetch: vi.fn(),
}));

import { apiFetch } from "@/lib/api";
import * as activityLogService from "@/features/activity-log/activity-log.service";
import type { Mock } from "vitest";

const apiFetchMock = apiFetch as unknown as Mock;

afterEach(() => apiFetchMock.mockReset());

describe("activityLogService.list", () => {
    it("GETs /activity-logs with no query string when empty", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [], total: 0, page: 1, take: 20 } as never);
        await activityLogService.list();
        expect(apiFetchMock).toHaveBeenCalledWith("/activity-logs");
    });

    it("serialises filters incl. ISO dates into the query string", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [], total: 0, page: 1, take: 20 } as never);
        await activityLogService.list({
            search: "login",
            email: "a@b.com",
            activity: "LOGIN",
            date_from: new Date("2026-01-01T00:00:00.000Z"),
            date_to: new Date("2026-02-01T00:00:00.000Z"),
            page: 2,
            take: 50,
        });
        const [path] = apiFetchMock.mock.calls[0];
        expect(path).toContain("/activity-logs?");
        expect(path).toContain("search=login");
        expect(path).toContain("email=a%40b.com");
        expect(path).toContain("activity=LOGIN");
        expect(path).toContain("date_from=2026-01-01T00%3A00%3A00.000Z");
        expect(path).toContain("date_to=2026-02-01T00%3A00%3A00.000Z");
        expect(path).toContain("page=2");
        expect(path).toContain("take=50");
    });
});

describe("activityLogService.clean", () => {
    it("POSTs /activity-logs/clean with the olderThan body", async () => {
        apiFetchMock.mockResolvedValueOnce({ jobId: "job-1" } as never);
        await activityLogService.clean({ mode: "olderThan", days: 365 });
        expect(apiFetchMock.mock.calls).toEqual([
            ["/activity-logs/clean", { method: "POST", json: { mode: "olderThan", days: 365 } }],
        ]);
    });
});

describe("activityLogService.getCleanStatus", () => {
    it("GETs /activity-logs/clean/:jobId", async () => {
        apiFetchMock.mockResolvedValueOnce({ jobId: "job-1", status: "active" } as never);
        await activityLogService.getCleanStatus("job-1");
        expect(apiFetchMock).toHaveBeenCalledWith("/activity-logs/clean/job-1");
    });
});
