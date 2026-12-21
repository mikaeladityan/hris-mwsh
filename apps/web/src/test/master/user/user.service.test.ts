import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({
    apiFetch: vi.fn(),
}));

import { apiFetch } from "@/lib/api";
import * as masterUserService from "@/features/master/user/user.service";

const apiFetchMock = vi.mocked(apiFetch);

afterEach(() => apiFetchMock.mockReset());

describe("masterUserService.list", () => {
    it("GETs /master/users with the query as searchParams", async () => {
        apiFetchMock.mockResolvedValueOnce({
            items: [],
            total: 0,
            page: 1,
            take: 20,
        } as never);

        await masterUserService.list({ search: "ana", page: 1, take: 20 });

        expect(apiFetchMock).toHaveBeenCalledWith("/master/users", {
            searchParams: { search: "ana", page: 1, take: 20 },
        });
    });

    it("GETs /master/users with no params (default page)", async () => {
        apiFetchMock.mockResolvedValueOnce({
            items: [],
            total: 0,
            page: 1,
            take: 20,
        } as never);

        await masterUserService.list();

        expect(apiFetchMock).toHaveBeenCalledWith("/master/users", { searchParams: undefined });
    });
});
