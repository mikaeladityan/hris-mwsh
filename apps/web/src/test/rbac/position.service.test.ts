import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@/lib/api")>();
    return { ...actual, apiFetch: vi.fn() };
});

import { apiFetch } from "@/lib/api";
import * as positionService from "@/features/rbac/position/position.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => apiFetchMock.mockReset());

const BASE = "/rbac/positions";
const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";
const ISO = "2026-10-16T00:00:00.000Z";
const position = {
    id: A, name: "Manager", slug: "manager", rank: 1, is_cross_division: false, is_system: false,
    role_count: 2, created_at: ISO, updated_at: ISO,
};

describe("positionService", () => {
    it("list GETs /rbac/positions with include_system and search, and parses dates", async () => {
        apiFetchMock.mockResolvedValueOnce([position] as never);
        const items = await positionService.list({ include_system: true, search: "man" });
        expect(apiFetchMock).toHaveBeenCalledWith(BASE, { searchParams: { include_system: true, search: "man" } });
        expect(items[0]?.created_at).toBeInstanceOf(Date);
        expect(items[0]?.role_count).toBe(2);
    });

    it("create POSTs name and is_cross_division", async () => {
        apiFetchMock.mockResolvedValueOnce(position as never);
        await positionService.create({ name: "Manager", is_cross_division: true });
        expect(apiFetchMock).toHaveBeenCalledWith(BASE, { method: "POST", json: { name: "Manager", is_cross_division: true } });
    });

    it("update PATCHes /:id with the changed fields", async () => {
        apiFetchMock.mockResolvedValueOnce({ ...position, is_cross_division: true } as never);
        await positionService.update(A, { is_cross_division: true });
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${A}`, { method: "PATCH", json: { is_cross_division: true } });
    });

    it("saveOrder PUTs /order with the full id list", async () => {
        apiFetchMock.mockResolvedValueOnce(null as never);
        await positionService.saveOrder({ ids: [B, A] });
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/order`, { method: "PUT", json: { ids: [B, A] } });
    });

    it("remove DELETEs /:id", async () => {
        apiFetchMock.mockResolvedValueOnce({ message: "ok" } as never);
        await positionService.remove(A);
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${A}`, { method: "DELETE" });
    });

    it("rejects a list item without role_count with 502", async () => {
        apiFetchMock.mockResolvedValueOnce([{ ...position, role_count: undefined }] as never);
        await expect(positionService.list()).rejects.toMatchObject({ status: 502 });
    });
});
