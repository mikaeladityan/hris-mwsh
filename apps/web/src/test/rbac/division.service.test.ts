import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@/lib/api")>();
    return { ...actual, apiFetch: vi.fn() };
});

import { apiFetch, ApiClientError } from "@/lib/api";
import * as divisionService from "@/features/rbac/division/division.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => apiFetchMock.mockReset());

const BASE = "/rbac/divisions";
const ID = "11111111-1111-4111-8111-111111111111";
const PARENT = "22222222-2222-4222-8222-222222222222";
const ISO = "2026-10-16T00:00:00.000Z";
const division = { id: ID, name: "Mixing", slug: "mixing", parent_id: PARENT, created_at: ISO, updated_at: ISO, deleted_at: null };

describe("divisionService", () => {
    it("list GETs /rbac/divisions with page, take, search and parent_id", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [division], total: 1, page: 1, take: 20, query: {} } as never);
        const result = await divisionService.list({ page: 1, take: 20, search: "mix", parent_id: PARENT });
        expect(apiFetchMock).toHaveBeenCalledWith(BASE, {
            searchParams: { page: 1, take: 20, search: "mix", parent_id: PARENT, visibility: undefined },
        });
        expect(result.items[0]?.created_at).toBeInstanceOf(Date);
    });

    it("list sends visibility for the hidden Divisions view (#114)", async () => {
        apiFetchMock.mockResolvedValueOnce({ items: [{ ...division, deleted_at: ISO }], total: 1, page: 1, take: 100, query: {} } as never);
        const result = await divisionService.list({ visibility: "hidden", take: 100 });
        expect(apiFetchMock.mock.calls).toEqual([[BASE, {
            searchParams: { page: undefined, take: 100, search: undefined, parent_id: undefined, visibility: "hidden" },
        }]]);
        expect(result.items[0]?.deleted_at).toBeInstanceOf(Date);
    });

    it("tree GETs /rbac/divisions/tree and parses nested nodes", async () => {
        apiFetchMock.mockResolvedValueOnce([
            {
                id: PARENT, name: "Produksi", slug: "produksi", parent_id: null, roles: [],
                children: [{ id: ID, name: "Mixing", slug: "mixing", parent_id: PARENT, roles: [], children: [] }],
            },
        ] as never);
        const tree = await divisionService.tree();
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/tree`);
        expect(tree[0]?.children[0]?.name).toBe("Mixing");
    });

    it("create POSTs name and parent_id", async () => {
        apiFetchMock.mockResolvedValueOnce(division as never);
        await divisionService.create({ name: "Mixing", parent_id: PARENT });
        expect(apiFetchMock).toHaveBeenCalledWith(BASE, { method: "POST", json: { name: "Mixing", parent_id: PARENT } });
    });

    it("update PATCHes only the changed fields, including a null parent", async () => {
        apiFetchMock.mockResolvedValueOnce({ ...division, parent_id: null } as never);
        const updated = await divisionService.update(ID, { parent_id: null });
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${ID}`, { method: "PATCH", json: { parent_id: null } });
        expect(updated.parent_id).toBeNull();
    });

    it("changeVisibility PATCHes /:id/visibility and hardDelete DELETEs /:id/hard", async () => {
        apiFetchMock.mockResolvedValue({ message: "ok" } as never);
        await divisionService.changeVisibility(ID, "hide");
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${ID}/visibility`, { method: "PATCH", searchParams: { action: "hide" } });
        await divisionService.hardDelete(ID);
        expect(apiFetchMock).toHaveBeenCalledWith(`${BASE}/${ID}/hard`, { method: "DELETE" });
    });

    it("rejects an invalid tree body with ApiClientError 502", async () => {
        apiFetchMock.mockResolvedValueOnce([{ id: 1 }] as never);
        const error = await divisionService.tree().catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 502 });
    });
});
