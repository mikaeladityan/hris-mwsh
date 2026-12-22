/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

vi.mock("@/features/settings/master-data/master-data.service", () => ({
    listCompanies: vi.fn(), createCompany: vi.fn(), updateCompany: vi.fn(), removeCompany: vi.fn(),
    listLocations: vi.fn(), createLocation: vi.fn(), updateLocation: vi.fn(), removeLocation: vi.fn(),
    listItems: vi.fn(), createItem: vi.fn(), updateItem: vi.fn(), removeItem: vi.fn(),
}));

import * as service from "@/features/settings/master-data/master-data.service";
import { useActionMasterData, useFormMasterData, useMasterDataSlot } from "@/features/settings/master-data/use.master-data";

const ID = "11111111-1111-4111-8111-111111111111";

let store: ReturnType<typeof createStore>;
const wrapper = ({ children }: { children: ReactNode }) => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return (
        <JotaiProvider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </JotaiProvider>
    );
};

beforeEach(() => {
    store = createStore();
});
afterEach(() => vi.resetAllMocks());

describe("master data success toasts (ui.md → States)", () => {
    it("names the object on a create", async () => {
        vi.mocked(service.createCompany).mockResolvedValue({} as never);
        vi.mocked(service.createLocation).mockResolvedValue({} as never);
        vi.mocked(service.createItem).mockResolvedValue({} as never);
        const { result } = renderHook(() => useFormMasterData(useMasterDataSlot(), "panel"), { wrapper });

        await act(async () => { await result.current.submit({ op: "company-create", body: { code: "A", legal_name: "A" } }); });
        expect(store.get(notificationAtom).message).toBe("Perusahaan ditambahkan");
        await act(async () => {
            await result.current.submit({ op: "location-create", body: { company_id: ID, code: "L", name: "L", location_type_id: ID, time_zone: "Asia/Jakarta" } });
        });
        expect(store.get(notificationAtom).message).toBe("Lokasi ditambahkan");
        await act(async () => { await result.current.submit({ op: "item-create", kind: "location_type", body: { code: "T", name: "T", sort_order: 1 } }); });
        expect(store.get(notificationAtom).message).toBe("Tipe Lokasi ditambahkan");
        await act(async () => { await result.current.submit({ op: "item-create", kind: "employee_type", body: { code: "E", name: "E", sort_order: 1 } }); });
        expect(store.get(notificationAtom).message).toBe("Tipe Karyawan ditambahkan");
    });

    it("tells a save from the panel apart from a deactivate and an activate from the list", async () => {
        vi.mocked(service.updateLocation).mockResolvedValue({} as never);
        const form = renderHook(() => useFormMasterData(useMasterDataSlot(), "panel"), { wrapper });
        const action = renderHook(() => useActionMasterData(), { wrapper });

        await act(async () => { await form.result.current.submit({ op: "location-update", id: ID, body: { name: "Baru" } }); });
        expect(store.get(notificationAtom).message).toBe("Lokasi disimpan");
        await act(async () => { await action.result.current.updateLocation.mutateAsync({ id: ID, body: { active: false } }); });
        expect(store.get(notificationAtom).message).toBe("Lokasi dinonaktifkan");
        await act(async () => { await action.result.current.updateLocation.mutateAsync({ id: ID, body: { active: true } }); });
        expect(store.get(notificationAtom).message).toBe("Lokasi diaktifkan");
    });

    it("names the reference list on a save and a delete", async () => {
        vi.mocked(service.updateItem).mockResolvedValue({} as never);
        vi.mocked(service.removeItem).mockResolvedValue(undefined);
        const form = renderHook(() => useFormMasterData(useMasterDataSlot(), "panel"), { wrapper });
        const action = renderHook(() => useActionMasterData(), { wrapper });

        await act(async () => { await form.result.current.submit({ op: "item-update", kind: "employee_type", id: ID, body: { name: "Baru" } }); });
        expect(store.get(notificationAtom).message).toBe("Tipe Karyawan disimpan");
        await act(async () => { await action.result.current.removeItem.mutateAsync({ kind: "location_type", id: ID }); });
        expect(store.get(notificationAtom).message).toBe("Tipe Lokasi dihapus");
    });
});

describe("master data delete in use (AC37)", () => {
    const inUse = new ApiClientError(409, "conflict", { success: false, code: "CONFLICT", message: "conflict" });

    it("shows '<Objek> masih dipakai. Nonaktifkan saja.' on a 409 and rejects, so the dialog stays open", async () => {
        vi.mocked(service.removeLocation).mockRejectedValue(inUse);
        const { result } = renderHook(() => useActionMasterData(), { wrapper });

        await act(async () => { await expect(result.current.removeLocation.mutateAsync(ID)).rejects.toBe(inUse); });

        expect(store.get(errorAtom).message).toBe("Lokasi masih dipakai. Nonaktifkan saja.");
    });

    it("uses the same sentence for a company and a reference list item", async () => {
        vi.mocked(service.removeCompany).mockRejectedValue(inUse);
        vi.mocked(service.removeItem).mockRejectedValue(inUse);
        const { result } = renderHook(() => useActionMasterData(), { wrapper });

        await act(async () => { await result.current.removeCompany.mutateAsync(ID).catch(() => undefined); });
        expect(store.get(errorAtom).message).toBe("Perusahaan masih dipakai. Nonaktifkan saja.");
        await act(async () => { await result.current.removeItem.mutateAsync({ kind: "employee_type", id: ID }).catch(() => undefined); });
        expect(store.get(errorAtom).message).toBe("Tipe Karyawan masih dipakai. Nonaktifkan saja.");
    });

    it("keeps the server message for another status", async () => {
        vi.mocked(service.removeLocation).mockRejectedValue(new ApiClientError(403, "Anda tidak punya akses"));
        const { result } = renderHook(() => useActionMasterData(), { wrapper });

        await act(async () => { await result.current.removeLocation.mutateAsync(ID).catch(() => undefined); });

        expect(store.get(errorAtom).message).toBe("Anda tidak punya akses");
    });
});
