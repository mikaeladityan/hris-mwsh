import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/settings/parameter/parameter.functions", () => ({
    parameterListFn: vi.fn(),
    parameterDetailFn: vi.fn(),
    parameterVersionListFn: vi.fn(),
    parameterVersionCreateFn: vi.fn(),
    parameterVersionUpdateFn: vi.fn(),
    parameterVersionCancelFn: vi.fn(),
    parameterImpactFn: vi.fn(),
    parameterHistoryListFn: vi.fn(),
}));

import * as fns from "@/features/settings/parameter/parameter.functions";
import * as parameterService from "@/features/settings/parameter/parameter.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string) => ({ ok: false, status, message }) as never;
afterEach(() => vi.resetAllMocks());

const KEY = "test.max_items";
const VERSION_ID = "11111111-1111-4111-8111-111111111111";
const REQUEST_KEY = "22222222-2222-4222-8222-222222222222";
const versionBody = {
    scope_level: "global" as const,
    scope_id: null,
    value: 5,
    effective_from: "2027-01-01",
    reason: "Annual review",
    idempotency_key: REQUEST_KEY,
};

describe("parameterService", () => {
    it("list sends the filters, page and take", async () => {
        vi.mocked(fns.parameterListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 50, query: {} }));
        await parameterService.list({ search: "max", owner_module: "test", sensitive: true, page: 1, take: 50 });
        expect(vi.mocked(fns.parameterListFn).mock.calls).toEqual([
            [{ data: { query: { search: "max", owner_module: "test", sensitive: true, page: 1, take: 50 } } }],
        ]);
    });

    it("detail sends the key as a path param", async () => {
        vi.mocked(fns.parameterDetailFn).mockResolvedValueOnce(ok({ key: KEY }));
        await parameterService.detail(KEY);
        expect(vi.mocked(fns.parameterDetailFn).mock.calls).toEqual([[{ data: { params: { key: KEY } } }]]);
    });

    it("listVersions sends the key and the scope filters", async () => {
        vi.mocked(fns.parameterVersionListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 50, query: {} }));
        await parameterService.listVersions(KEY, { scope_level: "company", scope_id: VERSION_ID, status: "scheduled", page: 2, take: 50 });
        expect(vi.mocked(fns.parameterVersionListFn).mock.calls).toEqual([
            [{ data: { params: { key: KEY }, query: { scope_level: "company", scope_id: VERSION_ID, status: "scheduled", page: 2, take: 50 } } }],
        ]);
    });

    it("createVersion sends the body with its idempotency_key and returns a version for 201", async () => {
        vi.mocked(fns.parameterVersionCreateFn).mockResolvedValueOnce(ok({ id: VERSION_ID, parameter_key: KEY }));
        const result = await parameterService.createVersion(KEY, versionBody);
        expect(vi.mocked(fns.parameterVersionCreateFn).mock.calls).toEqual([
            [{ data: { params: { key: KEY }, body: versionBody } }],
        ]);
        expect(result).toEqual({ id: VERSION_ID, parameter_key: KEY });
    });

    it("updateVersion sends the key, the version id and the body", async () => {
        vi.mocked(fns.parameterVersionUpdateFn).mockResolvedValueOnce(ok({ id: VERSION_ID }));
        await parameterService.updateVersion(KEY, VERSION_ID, versionBody);
        expect(vi.mocked(fns.parameterVersionUpdateFn).mock.calls).toEqual([
            [{ data: { params: { key: KEY, versionId: VERSION_ID }, body: versionBody } }],
        ]);
    });

    it("cancelVersion sends the reason and the idempotency_key", async () => {
        vi.mocked(fns.parameterVersionCancelFn).mockResolvedValueOnce(ok({ id: VERSION_ID }));
        await parameterService.cancelVersion(KEY, VERSION_ID, { reason: "Wrong date", idempotency_key: REQUEST_KEY });
        expect(vi.mocked(fns.parameterVersionCancelFn).mock.calls).toEqual([
            [{ data: { params: { key: KEY, versionId: VERSION_ID }, body: { reason: "Wrong date", idempotency_key: REQUEST_KEY } } }],
        ]);
    });

    it("impact sends the scope query", async () => {
        vi.mocked(fns.parameterImpactFn).mockResolvedValueOnce(ok({ account_count: 3, affected_versions: [] }));
        const query = { scope_level: "division" as const, scope_id: VERSION_ID, effective_from: "2027-01-01" };
        await parameterService.impact(KEY, query);
        expect(vi.mocked(fns.parameterImpactFn).mock.calls).toEqual([[{ data: { params: { key: KEY }, query } }]]);
    });

    it("listHistory sends the target filters", async () => {
        vi.mocked(fns.parameterHistoryListFn).mockResolvedValueOnce(ok({ items: [], total: 0, page: 1, take: 50, query: {} }));
        await parameterService.listHistory({ target_type: "parameter", target_key: KEY, page: 1, take: 50 });
        expect(vi.mocked(fns.parameterHistoryListFn).mock.calls).toEqual([
            [{ data: { query: { target_type: "parameter", target_key: KEY, page: 1, take: 50 } } }],
        ]);
    });

    it("throws ApiClientError with the status for a failure result", async () => {
        vi.mocked(fns.parameterVersionCreateFn).mockResolvedValueOnce(fail(422, "Nilai tidak valid"));
        await expect(parameterService.createVersion(KEY, versionBody)).rejects.toMatchObject({
            status: 422,
            message: "Nilai tidak valid",
        });
        vi.mocked(fns.parameterDetailFn).mockResolvedValueOnce(fail(404, "Tidak ditemukan"));
        await expect(parameterService.detail(KEY)).rejects.toBeInstanceOf(ApiClientError);
    });
});
