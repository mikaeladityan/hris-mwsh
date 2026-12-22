/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { errorAtom } from "@/shared/store";
import { userWith } from "./approval-fixtures";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    list: vi.fn(),
    detail: vi.fn(),
    listVersions: vi.fn(),
    listHistory: vi.fn(),
    impact: vi.fn(),
    createVersion: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
}));

import { CancelVersionDialog } from "@/features/settings/parameter/components/cancel-version-dialog";
import * as parameterService from "@/features/settings/parameter/parameter.service";
import { useCancelVersionSlot } from "@/features/settings/parameter/use.parameter";

const VERSION: ResponseSettingsVersionDTO = {
    id: "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f",
    parameter_key: "test.max_items",
    scope: { level: "division", id: "9d8c7b6a-5e4f-4a3b-8c2d-1e0f9a8b7c6d", name: "Keuangan", company_name: null },
    value: 8,
    effective_from: "2027-04-01",
    effective_to: null,
    status: "scheduled",
    created_by: { id: "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", name: "Maker" },
    pending_change_id: null,
    created_at: "2026-12-22T01:00:00.000Z",
    updated_at: "2026-12-22T01:00:00.000Z",
};

/** The page that stays mounted: it holds the slot and mounts the dialog like the version table does. */
function Host({ sensitive }: { sensitive: boolean }) {
    const slot = useCancelVersionSlot();
    const [open, setOpen] = useState(true);
    return (
        <>
            <button type="button" onClick={() => setOpen(true)}>
                Buka Dialog
            </button>
            {open && (
                <CancelVersionDialog paramKey="test.max_items" version={VERSION} sensitive={sensitive} open onOpenChange={setOpen} slot={slot} />
            )}
        </>
    );
}

function renderDialog(sensitive: boolean) {
    const store = createStore();
    store.set(currentUserAtom, userWith([]));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <Host sensitive={sensitive} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store };
}

const cancelVersion = () => vi.mocked(parameterService.cancelVersion);
// By title text: a dialog that another modal covers is hidden from the role queries but still in the document.
const dialog = () => screen.queryByText(/^Batalkan versi mulai/);

async function loseTheAnswer() {
    cancelVersion().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
    fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "Salah tanggal" } });
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));
    await screen.findByText("Status penyimpanan belum pasti");
}

beforeEach(() => {
    vi.resetAllMocks();
    cancelVersion().mockResolvedValue(VERSION);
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
        expect(cancelVersion()).not.toHaveBeenCalled();
    });

    it("cancels the version with the reason and an idempotency key, then closes the dialog", async () => {
        renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "Salah tanggal" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        await waitFor(() => expect(dialog()).toBeNull());
        expect(cancelVersion()).toHaveBeenCalledWith("test.max_items", VERSION.id, {
            reason: "Salah tanggal",
            idempotency_key: expect.stringMatching(/^[0-9a-f-]{36}$/),
        });
    });

    it("shows a 422 detail at the reason field and keeps the dialog open", async () => {
        cancelVersion().mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: "reason", message: "Alasan terlalu panjang" }] }),
        );
        renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        expect(await screen.findByText("Alasan terlalu panjang")).toBeTruthy();
        expect(dialog()).not.toBeNull();
        expect(screen.queryByText("Status penyimpanan belum pasti")).toBeNull();
    });

    it("shows a toast and closes the dialog on a 409 (the version changed)", async () => {
        cancelVersion().mockRejectedValue(new ApiClientError(409, "Versi sudah berubah", { code: "VERSION_NOT_SCHEDULED" }));
        const { store } = renderDialog(false);

        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));

        await waitFor(() => expect(dialog()).toBeNull());
        expect(store.get(errorAtom).message).toBe("Versi sudah berubah dan tidak bisa dibatalkan. Muat ulang halaman.");
    });
});

describe("Batalkan versi dialog while the outcome is uncertain (DS-M07, FS12)", () => {
    it("makes the form read-only and resends the same key and payload with Kirim Ulang", async () => {
        renderDialog(false);
        await loseTheAnswer();

        expect(screen.getByLabelText(/Alasan/).matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(dialog()).toBeNull());
        expect(cancelVersion()).toHaveBeenCalledTimes(2);
        expect(cancelVersion().mock.calls[1]).toEqual(cancelVersion().mock.calls[0]);
    });

    it("does not close on Escape: it asks the question and keeps the dialog", async () => {
        renderDialog(false);
        await loseTheAnswer();

        fireEvent.keyDown(screen.getByRole("dialog", { name: /Batalkan versi mulai/ }), { key: "Escape", code: "Escape" });

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(dialog()).not.toBeNull();
    });

    it("does not close on a click outside the dialog: it asks the question", async () => {
        renderDialog(false);
        await loseTheAnswer();

        fireEvent.pointerDown(document.body);
        fireEvent.click(document.body);

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(dialog()).not.toBeNull();
    });

    it("keeps the attempt after the question is confirmed and restores it when the dialog opens again", async () => {
        renderDialog(false);
        await loseTheAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
        fireEvent.click(await screen.findByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(dialog()).toBeNull());
        fireEvent.click(screen.getByRole("button", { name: "Buka Dialog" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect((screen.getByLabelText(/Alasan/) as HTMLTextAreaElement).value).toBe("Salah tanggal");
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(dialog()).toBeNull());
        expect(cancelVersion().mock.calls[1]).toEqual(cancelVersion().mock.calls[0]);
    });

    it("keeps the uncertain state when the resend is rejected with 429", async () => {
        renderDialog(false);
        await loseTheAnswer();
        cancelVersion().mockRejectedValueOnce(new ApiClientError(429, "Terlalu sering", { code: "TOO_MANY_REQUESTS" }));

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(cancelVersion()).toHaveBeenCalledTimes(2));
        expect(await screen.findByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
    });
});
