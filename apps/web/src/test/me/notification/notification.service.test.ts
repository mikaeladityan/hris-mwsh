import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({ apiFetch: vi.fn() }));

import { apiFetch } from "@/lib/api";
import * as notificationService from "@/features/me/notification/notification.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => vi.clearAllMocks());

describe("notification service transport", () => {
    it("uses the expected paths, methods, and params", async () => {
        apiFetchMock
            .mockResolvedValueOnce({ items: [], total: 0, page: 2, take: 50 })
            .mockResolvedValueOnce({ unread_count: 3 })
            .mockResolvedValueOnce({ slug: "n-1" });

        await notificationService.list({ page: 2, take: 50 });
        await notificationService.unreadCount();
        await notificationService.markRead("n-1");

        expect(apiFetchMock.mock.calls).toEqual([
            ["/me/notifications", { searchParams: { page: 2, take: 50 } }],
            ["/me/notifications/unread-count"],
            ["/me/notifications/n-1/read", { method: "POST" }],
        ]);
    });

    it("encodes the slug in the mark read path", async () => {
        apiFetchMock.mockResolvedValueOnce({ slug: "a/b" });
        await notificationService.markRead("a/b");
        expect(apiFetchMock.mock.calls[0]?.[0]).toBe("/me/notifications/a%2Fb/read");
    });
});
