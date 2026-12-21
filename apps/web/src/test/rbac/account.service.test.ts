import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@/lib/api")>();
    return { ...actual, apiFetch: vi.fn() };
});

import { apiFetch } from "@/lib/api";
import * as accountService from "@/features/rbac/account/account.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => apiFetchMock.mockReset());

const ACCOUNT = "11111111-1111-4111-8111-111111111111";
const ROLE = "22222222-2222-4222-8222-222222222222";
const account = {
    id: ACCOUNT, email: "budi@example.test", first_name: "Budi", last_name: null,
    role: { id: ROLE, slug: "produksi-staff", name: "Produksi · Staff", is_system: false },
};

describe("accountService", () => {
    it("list GETs /rbac/accounts with search, role_id, page and take", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [account], total: 1, page: 1, take: 20, query: { role_id: ROLE } } as never);
        const result = await accountService.list({ role_id: ROLE, page: 1, take: 20 });
        expect(apiFetchMock).toHaveBeenCalledWith("/rbac/accounts", {
            searchParams: { search: undefined, role_id: ROLE, page: 1, take: 20 },
        });
        expect(result.items[0]?.email).toBe("budi@example.test");
    });

    it("drops fields outside the contract", async () => {
        apiFetchMock.mockResolvedValueOnce({
            items: [{ ...account, password: "secret", refresh_token: "token", status: "ACTIVE" }],
            total: 1, page: 1, take: 20, query: {},
        } as never);
        const result = await accountService.list({ page: 1, take: 20 });
        expect(result.items[0]).not.toHaveProperty("password");
        expect(result.items[0]).not.toHaveProperty("refresh_token");
        expect(result.items[0]).not.toHaveProperty("status");
    });

    it("assignRole PATCHes /rbac/accounts/:id/role with role_id", async () => {
        apiFetchMock.mockResolvedValueOnce(null as never);
        await accountService.assignRole(ACCOUNT, { role_id: ROLE });
        expect(apiFetchMock).toHaveBeenCalledWith(`/rbac/accounts/${ACCOUNT}/role`, { method: "PATCH", json: { role_id: ROLE } });
    });
});
