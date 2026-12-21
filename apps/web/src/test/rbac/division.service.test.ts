import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/division/division.functions", () => ({
    divisionListFn: vi.fn(),
    divisionTreeFn: vi.fn(),
    divisionCreateFn: vi.fn(),
    divisionUpdateFn: vi.fn(),
    divisionChangeVisibilityFn: vi.fn(),
    divisionHardDeleteFn: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import * as fns from "@/features/rbac/division/division.functions";
import * as divisionService from "@/features/rbac/division/division.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const PARENT = "22222222-2222-4222-8222-222222222222";
const ISO = "2026-10-16T00:00:00.000Z";
const division = { id: ID, name: "Mixing", slug: "mixing", parent_id: PARENT, created_at: ISO, updated_at: ISO, deleted_at: null };

describe("divisionService", () => {
    it("list calls divisionListFn with page, take, search and parent_id", async () => {
        vi.mocked(fns.divisionListFn).mockResolvedValueOnce(ok({ items: [division], total: 1, page: 1, take: 20, query: {} }));
        const result = await divisionService.list({ page: 1, take: 20, search: "mix", parent_id: PARENT });
        expect(fns.divisionListFn).toHaveBeenCalledWith({
            data: { query: { page: 1, take: 20, search: "mix", parent_id: PARENT, visibility: undefined } },
        });
        expect(result.items[0]?.created_at).toBe(ISO);
    });

    it("list sends visibility for the hidden Divisions view (#114)", async () => {
        vi.mocked(fns.divisionListFn).mockResolvedValueOnce(
            ok({ items: [{ ...division, deleted_at: ISO }], total: 1, page: 1, take: 100, query: {} }),
        );
        const result = await divisionService.list({ visibility: "hidden", take: 100 });
        expect(vi.mocked(fns.divisionListFn).mock.calls).toEqual([[{
            data: { query: { page: undefined, take: 100, search: undefined, parent_id: undefined, visibility: "hidden" } },
        }]]);
        expect(result.items[0]?.deleted_at).toBe(ISO);
    });

    it("tree calls divisionTreeFn and returns the nested nodes", async () => {
        vi.mocked(fns.divisionTreeFn).mockResolvedValueOnce(ok([
            {
                id: PARENT, name: "Produksi", slug: "produksi", parent_id: null, roles: [],
                children: [{ id: ID, name: "Mixing", slug: "mixing", parent_id: PARENT, roles: [], children: [] }],
            },
        ]));
        const tree = await divisionService.tree();
        expect(fns.divisionTreeFn).toHaveBeenCalledWith({ data: {} });
        expect(tree[0]?.children[0]?.name).toBe("Mixing");
    });

    it("create calls divisionCreateFn with name and parent_id", async () => {
        vi.mocked(fns.divisionCreateFn).mockResolvedValueOnce(ok(division));
        await divisionService.create({ name: "Mixing", parent_id: PARENT });
        expect(fns.divisionCreateFn).toHaveBeenCalledWith({ data: { body: { name: "Mixing", parent_id: PARENT } } });
    });

    it("update sends only the changed fields, including a null parent", async () => {
        vi.mocked(fns.divisionUpdateFn).mockResolvedValueOnce(ok({ ...division, parent_id: null }));
        const updated = await divisionService.update(ID, { parent_id: null });
        expect(fns.divisionUpdateFn).toHaveBeenCalledWith({ data: { params: { id: ID }, body: { parent_id: null } } });
        expect(updated.parent_id).toBeNull();
    });

    it("changeVisibility and hardDelete call their functions with the id", async () => {
        vi.mocked(fns.divisionChangeVisibilityFn).mockResolvedValue(ok({ message: "ok" }));
        vi.mocked(fns.divisionHardDeleteFn).mockResolvedValue(ok({ message: "ok" }));
        await divisionService.changeVisibility(ID, "hide");
        expect(fns.divisionChangeVisibilityFn).toHaveBeenCalledWith({ data: { params: { id: ID }, query: { action: "hide" } } });
        await divisionService.hardDelete(ID);
        expect(fns.divisionHardDeleteFn).toHaveBeenCalledWith({ data: { params: { id: ID } } });
    });

    it("throws ApiClientError with the status of a failed tree call", async () => {
        vi.mocked(fns.divisionTreeFn).mockResolvedValueOnce({ ok: false, status: 403, message: "Permission required" } as never);
        const error = await divisionService.tree().catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 403 });
    });
});
