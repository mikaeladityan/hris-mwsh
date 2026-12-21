import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/address/address.functions", () => ({
    addressListFn: vi.fn(),
    addressCreateFn: vi.fn(),
    addressUpdateFn: vi.fn(),
    addressRemoveFn: vi.fn(),
    addressSetDefaultFn: vi.fn(),
}));

import * as fns from "@/features/me/address/address.functions";
import * as addressService from "@/features/me/address/address.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";

describe("addressService", () => {
    it("calls each server function with the exact arguments", async () => {
        vi.mocked(fns.addressListFn).mockResolvedValueOnce(ok([]));
        vi.mocked(fns.addressCreateFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.addressUpdateFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.addressRemoveFn).mockResolvedValueOnce(ok(null));
        vi.mocked(fns.addressSetDefaultFn).mockResolvedValueOnce(ok({ id: ID }));
        const body: Parameters<typeof addressService.create>[0] = { label: "Rumah", street: "Jl. A", city: "Bandung", province: "Jawa Barat" };

        await addressService.list();
        await addressService.create(body);
        const patch: Parameters<typeof addressService.update>[1] = { label: "Kantor" };
        await addressService.update(ID, patch);
        await addressService.remove(ID);
        await addressService.setDefault(ID);

        expect(vi.mocked(fns.addressListFn).mock.calls).toEqual([[{ data: {} }]]);
        // The contract requires `is_default`; the service fills the schema default (false) when the form leaves it out.
        expect(vi.mocked(fns.addressCreateFn).mock.calls).toEqual([[{ data: { body: { ...body, is_default: false } } }]]);
        expect(vi.mocked(fns.addressUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { label: "Kantor" } } }]]);
        expect(vi.mocked(fns.addressRemoveFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.addressSetDefaultFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });
});
