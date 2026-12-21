import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/notification/notification.functions", () => ({
    notificationListFn: vi.fn(),
    notificationUnreadCountFn: vi.fn(),
    notificationMarkReadFn: vi.fn(),
}));

import * as fns from "@/features/me/notification/notification.functions";
import * as notificationService from "@/features/me/notification/notification.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

describe("notification service transport", () => {
    it("calls each server function with the exact arguments", async () => {
        vi.mocked(fns.notificationListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 2, take: 50 }));
        vi.mocked(fns.notificationUnreadCountFn).mockResolvedValueOnce(ok({ unread_count: 3 }));
        vi.mocked(fns.notificationMarkReadFn).mockResolvedValueOnce(ok({ slug: "n-1" }));

        await notificationService.list({ page: 2, take: 50 });
        await notificationService.unreadCount();
        await notificationService.markRead("n-1");

        expect(vi.mocked(fns.notificationListFn).mock.calls).toEqual([[{ data: { query: { page: 2, take: 50 } } }]]);
        expect(vi.mocked(fns.notificationUnreadCountFn).mock.calls).toEqual([[{ data: {} }]]);
        expect(vi.mocked(fns.notificationMarkReadFn).mock.calls).toEqual([[{ data: { params: { slug: "n-1" } } }]]);
    });

    it("passes the slug as one path param; the API wrapper encodes it", async () => {
        vi.mocked(fns.notificationMarkReadFn).mockResolvedValueOnce(ok({ slug: "a/b" }));
        await notificationService.markRead("a/b");
        expect(vi.mocked(fns.notificationMarkReadFn).mock.calls[0]?.[0]).toEqual({ data: { params: { slug: "a/b" } } });
    });
});
