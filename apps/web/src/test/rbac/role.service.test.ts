import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@/lib/api")>();
    return { ...actual, apiFetch: vi.fn() };
});

import { apiFetch } from "@/lib/api";
import * as roleService from "@/features/rbac/role/role.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => apiFetchMock.mockReset());

const BASE = "/rbac/roles";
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
    it("list GETs /rbac/roles with every filter", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [role], total: 1, page: 1, take: 20, query: {} } as never);
        const result = await roleService.list({ division_id: DIV, position_id: POS, search: "staff", page: 1, take: 20 });
        expect(apiFetchMock).toHaveBeenCalledWith(BASE, {
            searchParams: { division_id: DIV, position_id: POS, search: "staff", page: 1, take: 20 },
        });
        expect(result.items[0]?.permissions).toEqual(["item:fg:read"]);
    });

    it("detail GETs /rbac/roles/:id and parses dates", async () => {
        apiFetchMock.mockResolvedValueOnce(role as never);
        const detail = await roleService.detail(ROLE);
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${ROLE}`);
        expect(detail.created_at).toBeInstanceOf(Date);
    });

    it("create POSTs division_id and position_id", async () => {
        apiFetchMock.mockResolvedValueOnce(role as never);
        await roleService.create({ division_id: DIV, position_id: POS });
        expect(apiFetchMock).toHaveBeenCalledWith(BASE, { method: "POST", json: { division_id: DIV, position_id: POS } });
    });

    it("updatePermissions PUTs /:id/permissions with the full key list", async () => {
        apiFetchMock.mockResolvedValueOnce(role as never);
        await roleService.updatePermissions(ROLE, { permissions: ["item:fg:read", "item:rm:read"] });
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${ROLE}/permissions`, {
            method: "PUT",
            json: { permissions: ["item:fg:read", "item:rm:read"] },
        });
    });

    it("remove DELETEs /:id", async () => {
        apiFetchMock.mockResolvedValueOnce({ message: "ok" } as never);
        await roleService.remove(ROLE);
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${ROLE}`, { method: "DELETE" });
    });

    it("rejects an invalid detail body with 502", async () => {
        apiFetchMock.mockResolvedValueOnce({ id: ROLE } as never);
        await expect(roleService.detail(ROLE)).rejects.toMatchObject({ status: 502 });
    });
});
