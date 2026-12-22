/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { errorAtom } from "@/shared/store";

const hooks = vi.hoisted(() => ({
    cancel: { mutateAsync: vi.fn(), isPending: false },
}));

vi.mock("@/features/settings/parameter/use.parameter", () => ({
    useActionParameterVersion: () => ({ cancel: hooks.cancel, resetKey: vi.fn() }),
}));

import { CancelVersionDialog } from "@/features/settings/parameter/components/cancel-version-dialog";

const VERSION: ResponseSettingsVersionDTO = {
    id: "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f",
    parameter_key: "test.max_items",
    scope: { level: "division", id: "9d8c7b6a-5e4f-4a3b-8c2d-1e0f9a8b7c6d", name: "Gudang", company_name: null },
    value: 8,
    effective_from: "2027-04-01",
    effective_to: null,
    status: "scheduled",
    created_by: { id: "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", name: "Maker" },
    pending_change_id: null,
    created_at: "2026-12-22T01:00:00.000Z",
    updated_at: "2026-12-22T01:00:00.000Z",
};

function renderDialog(sensitive: boolean, onOpenChange = vi.fn()) {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <CancelVersionDialog paramKey="test.max_items" version={VERSION} sensitive={sensitive} open onOpenChange={onOpenChange} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onOpenChange };
}

beforeEach(() => {
    hooks.cancel.mutateAsync.mockReset();
    hooks.cancel.mutateAsync.mockResolvedValue(VERSION);
});
afterEach(() => vi.clearAllMocks());

describe("Batalkan versi dialog (AC18)", () => {
    it("asks the question with the start date and says that the earlier version applies again", () => {
        renderDialog(false);

        expect(screen.getByRole("dialog", { name: "Batalkan versi mulai 01/04/2027?" })).toBeTruthy();
        expect(screen.getByText("Versi sebelumnya berlaku lagi tanpa batas akhir.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Batalkan Versi" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Kembali" })).toBeTruthy();
    });

    it("says that a sensitive entry waits for approval and uses the label Ajukan Pembatalan", () => {
        renderDialog(true);

        expect(screen.getByText("Pembatalan menunggu persetujuan.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Ajukan Pembatalan" })).toBeTruthy();
    });

    it("requires a reason and sends nothing without it (AC26)", async () => {
        renderDialog(false);

        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(hooks.cancel.mutateAsync).not.toHaveBeenCalled();
    });

    it("cancels the version with the reason and closes the dialog", async () => {
        const { onOpenChange } = renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "Salah tanggal" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(hooks.cancel.mutateAsync.mock.calls).toEqual([
            [{ key: "test.max_items", versionId: VERSION.id, body: { reason: "Salah tanggal" } }],
        ]);
    });

    it("shows a 422 detail at the reason field and keeps the dialog open", async () => {
        hooks.cancel.mutateAsync.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: "reason", message: "Alasan terlalu panjang" }] }),
        );
        const { onOpenChange } = renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        expect(await screen.findByText("Alasan terlalu panjang")).toBeTruthy();
        expect(onOpenChange).not.toHaveBeenCalledWith(false);
    });

    it("shows a toast and closes the dialog on a 409 (the version changed)", async () => {
        hooks.cancel.mutateAsync.mockRejectedValue(new ApiClientError(409, "Versi sudah berubah", { code: "VERSION_NOT_SCHEDULED" }));
        const { store, onOpenChange } = renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(store.get(errorAtom).message).toBe("Versi sudah berubah dan tidak bisa dibatalkan. Muat ulang halaman.");
    });

    it("shows the uncertain outcome and Kirim Ulang when the answer is lost (DS-M07)", async () => {
        hooks.cancel.mutateAsync.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        const { onOpenChange } = renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(onOpenChange).not.toHaveBeenCalledWith(false);

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(hooks.cancel.mutateAsync).toHaveBeenCalledTimes(2);
        expect(hooks.cancel.mutateAsync.mock.calls[1]).toEqual(hooks.cancel.mutateAsync.mock.calls[0]);
    });
});
