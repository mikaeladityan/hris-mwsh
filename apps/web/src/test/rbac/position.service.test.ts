import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/position/position.functions", () => ({
    positionListFn: vi.fn(),
    positionCreateFn: vi.fn(),
    positionUpdateFn: vi.fn(),
    positionSaveOrderFn: vi.fn(),
    positionRemoveFn: vi.fn(),
}));

import * as fns from "@/features/rbac/position/position.functions";
import * as positionService from "@/features/rbac/position/position.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";
const ISO = "2026-10-16T00:00:00.000Z";
const position = {
    id: A, name: "Manager", slug: "manager", rank: 1, is_cross_division: false, is_system: false,
    role_count: 2, created_at: ISO, updated_at: ISO,
};

describe("positionService", () => {
    it("list calls positionListFn with include_system and search, and parses dates", async () => {
        vi.mocked(fns.positionListFn).mockResolvedValueOnce(ok([position]));
        const items = await positionService.list({ include_system: true, search: "man" });
        expect(fns.positionListFn).toHaveBeenCalledWith({ data: { query: { include_system: true, search: "man" } } });
        expect(items[0]?.created_at).toBeInstanceOf(Date);
        expect(items[0]?.role_count).toBe(2);
    });

    it("create calls positionCreateFn with name and is_cross_division", async () => {
        vi.mocked(fns.positionCreateFn).mockResolvedValueOnce(ok(position));
        await positionService.create({ name: "Manager", is_cross_division: true });
        expect(fns.positionCreateFn).toHaveBeenCalledWith({ data: { body: { name: "Manager", is_cross_division: true } } });
    });

    it("update calls positionUpdateFn with the id and the changed fields", async () => {
        vi.mocked(fns.positionUpdateFn).mockResolvedValueOnce(ok({ ...position, is_cross_division: true }));
        await positionService.update(A, { is_cross_division: true });
        expect(fns.positionUpdateFn).toHaveBeenCalledWith({ data: { params: { id: A }, body: { is_cross_division: true } } });
    });

    it("saveOrder calls positionSaveOrderFn with the full id list", async () => {
        vi.mocked(fns.positionSaveOrderFn).mockResolvedValueOnce(ok(null));
        await positionService.saveOrder({ ids: [B, A] });
        expect(fns.positionSaveOrderFn).toHaveBeenCalledWith({ data: { body: { ids: [B, A] } } });
    });

    it("remove calls positionRemoveFn with the id", async () => {
        vi.mocked(fns.positionRemoveFn).mockResolvedValueOnce(ok({ message: "ok" }));
        await positionService.remove(A);
        expect(fns.positionRemoveFn).toHaveBeenCalledWith({ data: { params: { id: A } } });
    });

    it("keeps the 409 code of a stale order", async () => {
        vi.mocked(fns.positionSaveOrderFn).mockResolvedValueOnce(
            { ok: false, status: 409, message: "stale", body: { code: "POSITION_ORDER_STALE" } } as never,
        );
        await expect(positionService.saveOrder({ ids: [A] })).rejects.toMatchObject({
            status: 409, body: { code: "POSITION_ORDER_STALE" },
        });
    });

    it("rejects a list item without role_count with 502", async () => {
        vi.mocked(fns.positionListFn).mockResolvedValueOnce(ok([{ ...position, role_count: undefined }]));
        await expect(positionService.list()).rejects.toMatchObject({ status: 502 });
    });
});
