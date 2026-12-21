import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/master/user/user.functions", () => ({ masterUserListFn: vi.fn() }));

import * as fns from "@/features/master/user/user.functions";
import * as masterUserService from "@/features/master/user/user.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

describe("masterUserService.list", () => {
    it("calls masterUserListFn with the query", async () => {
        vi.mocked(fns.masterUserListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20 }));
        await masterUserService.list({ search: "ana", page: 1, take: 20 });
        expect(fns.masterUserListFn).toHaveBeenCalledWith({ data: { query: { search: "ana", page: 1, take: 20 } } });
    });

    it("calls masterUserListFn with no query (default page)", async () => {
        vi.mocked(fns.masterUserListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 20 }));
        await masterUserService.list();
        expect(fns.masterUserListFn).toHaveBeenCalledWith({ data: { query: undefined } });
    });
});
