import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/user/act-as-grant/act-as-grant.functions", () => ({
    actAsGrantGetFn: vi.fn(),
    actAsGrantSaveFn: vi.fn(),
    actAsGrantRevokeFn: vi.fn(),
}));

import * as fns from "@/features/user/act-as-grant/act-as-grant.functions";
import * as grantService from "@/features/user/act-as-grant/act-as-grant.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const ACCOUNT_ID = "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11";
const DIVISION_ID = "1c1f6d6a-9d62-4d09-8f43-2a8f5f0f3d22";
const GRANT = {
    account_id: ACCOUNT_ID,
    division_ids: [DIVISION_ID],
    divisions: [{ id: DIVISION_ID, name: "Keuangan" }],
    granted_by: "admin@example.test",
    created_at: "2026-11-17T09:00:00.000Z",
};

describe("act-as grant service transport", () => {
    it("calls each server function with the exact arguments", async () => {
        vi.mocked(fns.actAsGrantGetFn).mockResolvedValueOnce(ok(GRANT));
        vi.mocked(fns.actAsGrantSaveFn).mockResolvedValueOnce(ok(GRANT));
        vi.mocked(fns.actAsGrantRevokeFn).mockResolvedValueOnce(ok(undefined));

        await grantService.get(ACCOUNT_ID);
        await grantService.save(ACCOUNT_ID, { division_ids: [DIVISION_ID] });
        await grantService.revoke(ACCOUNT_ID);

        expect(vi.mocked(fns.actAsGrantGetFn).mock.calls).toEqual([[{ data: { params: { id: ACCOUNT_ID } } }]]);
        expect(vi.mocked(fns.actAsGrantSaveFn).mock.calls).toEqual([
            [{ data: { params: { id: ACCOUNT_ID }, body: { division_ids: [DIVISION_ID] } } }],
        ]);
        expect(vi.mocked(fns.actAsGrantRevokeFn).mock.calls).toEqual([[{ data: { params: { id: ACCOUNT_ID } } }]]);
    });

    it("returns the grant as the API sent it, with the date as an ISO string", async () => {
        vi.mocked(fns.actAsGrantGetFn).mockResolvedValueOnce(ok(GRANT));
        const result = await grantService.get(ACCOUNT_ID);
        expect(result.created_at).toBe(GRANT.created_at);
    });
});
