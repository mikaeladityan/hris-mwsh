import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/role/role.functions", () => ({
    roleListFn: vi.fn(),
    roleDetailFn: vi.fn(),
    roleCreateFn: vi.fn(),
    roleUpdatePermissionsFn: vi.fn(),
    roleRemoveFn: vi.fn(),
}));

import * as fns from "@/features/rbac/role/role.functions";
import * as roleService from "@/features/rbac/role/role.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const ROLE = "11111111-1111-4111-8111-111111111111";
const DIV = "22222222-2222-4222-8222-222222222222";
const POS = "33333333-3333-4333-8333-333333333333";
const ISO = "2026-10-16T00:00:00.000Z";
const role = {
    id: ROLE, slug: "produksi-staff", name: "Produksi · Staff",
    division: { id: DIV, name: "Produksi", slug: "produksi" },
    position: { id: POS, name: "Staff", slug: "staff", rank: 4, is_system: false, is_cross_division: false },
    permissions: ["item:fg:read"], account_count: 3, created_at: ISO, updated_at: ISO,
};

describe("roleService", () => {
    it("list calls roleListFn with every filter as the query", async () => {
        vi.mocked(fns.roleListFn).mockResolvedValueOnce(ok({ items: [role], total: 1, page: 1, take: 20, query: {} }));
        const result = await roleService.list({ division_id: DIV, position_id: POS, search: "staff", page: 1, take: 20 });
        expect(fns.roleListFn).toHaveBeenCalledWith({
            data: { query: { division_id: DIV, position_id: POS, search: "staff", page: 1, take: 20 } },
        });
        expect(result.items[0]?.permissions).toEqual(["item:fg:read"]);
    });

    it("detail calls roleDetailFn with the id and parses dates", async () => {
        vi.mocked(fns.roleDetailFn).mockResolvedValueOnce(ok(role));
        const detail = await roleService.detail(ROLE);
        expect(fns.roleDetailFn).toHaveBeenCalledWith({ data: { params: { id: ROLE } } });
        expect(detail.created_at).toBeInstanceOf(Date);
    });

    it("create calls roleCreateFn with division_id and position_id", async () => {
        vi.mocked(fns.roleCreateFn).mockResolvedValueOnce(ok(role));
        await roleService.create({ division_id: DIV, position_id: POS });
        expect(fns.roleCreateFn).toHaveBeenCalledWith({ data: { body: { division_id: DIV, position_id: POS } } });
    });

    it("updatePermissions calls roleUpdatePermissionsFn with the full key list", async () => {
        vi.mocked(fns.roleUpdatePermissionsFn).mockResolvedValueOnce(ok(role));
        await roleService.updatePermissions(ROLE, { permissions: ["item:fg:read", "item:rm:read"] });
        expect(fns.roleUpdatePermissionsFn).toHaveBeenCalledWith({
            data: { params: { id: ROLE }, body: { permissions: ["item:fg:read", "item:rm:read"] } },
        });
    });

    it("remove calls roleRemoveFn with the id", async () => {
        vi.mocked(fns.roleRemoveFn).mockResolvedValueOnce(ok({ message: "ok" }));
        await roleService.remove(ROLE);
        expect(fns.roleRemoveFn).toHaveBeenCalledWith({ data: { params: { id: ROLE } } });
    });

    it("rejects an invalid detail body with 502", async () => {
        vi.mocked(fns.roleDetailFn).mockResolvedValueOnce(ok({ id: ROLE }));
        await expect(roleService.detail(ROLE)).rejects.toMatchObject({ status: 502 });
    });

    it("throws ApiClientError with the status and body of a failed call", async () => {
        const failure = { ok: false, status: 403, message: "Permission required", body: { code: "FORBIDDEN" } } as never;
        vi.mocked(fns.roleRemoveFn).mockResolvedValueOnce(failure);
        await expect(roleService.remove(ROLE)).rejects.toMatchObject({
            name: "ApiClientError", status: 403, message: "Permission required", body: { code: "FORBIDDEN" },
        });
    });
});
