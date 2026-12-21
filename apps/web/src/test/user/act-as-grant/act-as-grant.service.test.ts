import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({ apiFetch: vi.fn() }));

import { apiFetch } from "@/lib/api";
import * as grantService from "@/features/user/act-as-grant/act-as-grant.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => vi.clearAllMocks());

const ACCOUNT_ID = "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11";
const DIVISION_ID = "1c1f6d6a-9d62-4d09-8f43-2a8f5f0f3d22";
const GRANT = {
    account_id: ACCOUNT_ID,
    division_ids: [DIVISION_ID],
    divisions: [{ id: DIVISION_ID, name: "Gudang" }],
    granted_by: "admin@example.test",
    created_at: "2026-11-17T09:00:00.000Z",
};

describe("act-as grant service transport", () => {
    it("uses the expected paths, methods, and bodies", async () => {
        apiFetchMock
            .mockResolvedValueOnce(GRANT)
            .mockResolvedValueOnce(GRANT)
            .mockResolvedValueOnce(undefined);

        await grantService.get(ACCOUNT_ID);
        await grantService.save(ACCOUNT_ID, { division_ids: [DIVISION_ID] });
        await grantService.revoke(ACCOUNT_ID);

        expect(apiFetchMock.mock.calls).toEqual([
            [`/users/${ACCOUNT_ID}/act-as-grant`],
            [`/users/${ACCOUNT_ID}/act-as-grant`, { method: "PUT", json: { division_ids: [DIVISION_ID] } }],
            [`/users/${ACCOUNT_ID}/act-as-grant`, { method: "DELETE" }],
        ]);
    });

    it("returns the grant date as a Date", async () => {
        apiFetchMock.mockResolvedValueOnce(GRANT);

        const result = await grantService.get(ACCOUNT_ID);

        expect(result.created_at).toEqual(new Date(GRANT.created_at));
    });
});
