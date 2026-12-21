import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/account/account.functions", () => ({
    accountListFn: vi.fn(),
    accountAssignRoleFn: vi.fn(),
}));

import * as fns from "@/features/rbac/account/account.functions";
import * as accountService from "@/features/rbac/account/account.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const ACCOUNT = "11111111-1111-4111-8111-111111111111";
const ROLE = "22222222-2222-4222-8222-222222222222";
const account = {
    id: ACCOUNT, email: "budi@example.test", first_name: "Budi", last_name: null,
    role: { id: ROLE, slug: "produksi-staff", name: "Produksi · Staff", is_system: false },
};

describe("accountService", () => {
    it("list calls accountListFn with search, role_id, page and take", async () => {
        vi.mocked(fns.accountListFn).mockResolvedValueOnce(ok({ items: [account], total: 1, page: 1, take: 20, query: { role_id: ROLE } }));
        const result = await accountService.list({ role_id: ROLE, page: 1, take: 20 });
        expect(fns.accountListFn).toHaveBeenCalledWith({
            data: { query: { search: undefined, role_id: ROLE, page: 1, take: 20 } },
        });
        expect(result.items[0]?.email).toBe("budi@example.test");
    });

    it("drops fields outside the contract", async () => {
        vi.mocked(fns.accountListFn).mockResolvedValueOnce(ok({
            items: [{ ...account, password: "secret", refresh_token: "token", status: "ACTIVE" }],
            total: 1, page: 1, take: 20, query: {},
        }));
        const result = await accountService.list({ page: 1, take: 20 });
        expect(result.items[0]).not.toHaveProperty("password");
        expect(result.items[0]).not.toHaveProperty("refresh_token");
        expect(result.items[0]).not.toHaveProperty("status");
    });

    it("assignRole calls accountAssignRoleFn with the id and role_id", async () => {
        vi.mocked(fns.accountAssignRoleFn).mockResolvedValueOnce(ok(null));
        await accountService.assignRole(ACCOUNT, { role_id: ROLE });
        expect(fns.accountAssignRoleFn).toHaveBeenCalledWith({ data: { params: { id: ACCOUNT }, body: { role_id: ROLE } } });
    });
});
