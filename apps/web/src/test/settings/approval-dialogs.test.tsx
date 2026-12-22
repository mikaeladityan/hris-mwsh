/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { errorAtom } from "@/shared/store";
import { change, changeDetail, userWith } from "./approval-fixtures";

vi.mock("@/features/settings/approval/approval.service", () => ({ list: vi.fn(), detail: vi.fn(), approve: vi.fn(), reject: vi.fn() }));

import * as approvalService from "@/features/settings/approval/approval.service";
import { ApproveDialog } from "@/features/settings/approval/components/approve-dialog";
import { RejectDialog } from "@/features/settings/approval/components/reject-dialog";
import { useApprovalDecisionSlot } from "@/features/settings/approval/use.approval";

const CHANGE = change();
const approve = () => vi.mocked(approvalService.approve);
const reject = () => vi.mocked(approvalService.reject);
const KEY = expect.stringMatching(/^[0-9a-f-]{36}$/);

/** The page that stays mounted: it holds the decision slot and both dialogs, like the decision footer does. */
function Host({ initial, onDecided }: { initial: "approve" | "reject"; onDecided: () => void }) {
    const slot = useApprovalDecisionSlot();
    const [dialog, setDialog] = useState<"approve" | "reject" | null>(initial);
    return (
        <>
            <button type="button" onClick={() => setDialog("approve")}>
                Buka Setujui
            </button>
            <button type="button" onClick={() => setDialog("reject")}>
                Buka Tolak
            </button>
            <ApproveDialog change={CHANGE} slot={slot} open={dialog === "approve"} onOpenChange={(open) => setDialog(open ? "approve" : null)} onDecided={onDecided} />
            <RejectDialog change={CHANGE} slot={slot} open={dialog === "reject"} onOpenChange={(open) => setDialog(open ? "reject" : null)} onDecided={onDecided} />
        </>
    );
}

function renderDialog(kind: "approve" | "reject" = "approve") {
    const store = createStore();
    store.set(currentUserAtom, userWith([]));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const onDecided = vi.fn();
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <Host initial={kind} onDecided={onDecided} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onDecided, invalidate };
}

// By title text: a dialog that another modal covers is hidden from the role queries but still in the document.
const approveOpen = () => screen.queryByText("Setujui perubahan?") !== null;
const rejectOpen = () => screen.queryByText("Tolak perubahan?") !== null;

beforeEach(() => {
    vi.resetAllMocks();
    approve().mockResolvedValue(changeDetail({ status: "approved" }));
    reject().mockResolvedValue(changeDetail({ status: "rejected" }));
});
afterEach(() => vi.clearAllMocks());

describe("dialog Setujui perubahan? (AC22, AC24, AC25, AB9)", () => {
    it("asks the question with the key, the start date, and the scope", () => {
        renderDialog();

        expect(screen.getByRole("dialog", { name: "Setujui perubahan?" })).toBeTruthy();
        expect(
            screen.getByText("test.rate berlaku mulai 01/03/2027 untuk Perusahaan · Perusahaan A. Masukkan password Anda untuk menyetujui."),
        ).toBeTruthy();
        expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Batal" })).toBeTruthy();
    });

    it("requires the password and sends nothing without it", async () => {
        renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Password wajib diisi")).toBeTruthy();
        expect(approve()).not.toHaveBeenCalled();
    });

    it("approves with the password and a key, omits an empty note, closes, and reports the decision", async () => {
        const { onDecided } = renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(approveOpen()).toBe(false));
        expect(approve().mock.calls).toEqual([[CHANGE.id, { password: "rahasia", idempotency_key: KEY }]]);
        expect(onDecided).toHaveBeenCalledTimes(1);
    });

    it("sends the note when the checker writes one", async () => {
        renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.change(screen.getByLabelText(/Catatan/), { target: { value: "Sudah dicek" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(approve()).toHaveBeenCalled());
        expect(approve().mock.calls[0]).toEqual([CHANGE.id, { password: "rahasia", note: "Sudah dicek", idempotency_key: KEY }]);
    });

    it("shows a wrong password at the password field and keeps the dialog open (AC22)", async () => {
        approve().mockRejectedValue(new ApiClientError(401, "Password salah", { code: "INVALID_PASSWORD" }));
        const { onDecided } = renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "salah" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Password salah. Masukkan password yang benar.")).toBeTruthy();
        expect(approveOpen()).toBe(true);
        expect(onDecided).not.toHaveBeenCalled();
        expect(screen.queryByText("Status penyimpanan belum pasti")).toBeNull();
    });

    it("sends the same payload with a new submit after a rejection (BR11)", async () => {
        approve().mockRejectedValueOnce(new ApiClientError(401, "Password salah", { code: "INVALID_PASSWORD" }));
        renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "salah" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        await screen.findByText("Password salah. Masukkan password yang benar.");
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(approve()).toHaveBeenCalledTimes(2));
        expect(approve().mock.calls[1]).toEqual(approve().mock.calls[0]);
    });

    it("shows the rate limit at the password field (AB9)", async () => {
        approve().mockRejectedValue(new ApiClientError(429, "Too many", { code: "RATE_LIMITED" }));
        renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Terlalu banyak percobaan. Coba lagi nanti.")).toBeTruthy();
        expect(approveOpen()).toBe(true);
    });

    it("shows a toast, closes the dialog, and reloads the change on a 409 (AC24, AC25)", async () => {
        approve().mockRejectedValue(new ApiClientError(409, "Sudah diputuskan", { code: "CHANGE_NOT_PENDING" }));
        const { store, invalidate } = renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(approveOpen()).toBe(false));
        expect(store.get(errorAtom).message).toBe("Perubahan ini sudah diputuskan atau kedaluwarsa.");
        expect(invalidate).toHaveBeenCalledWith({ queryKey: SETTINGS_KEYS.approval, type: "all" });
    });

    it("shows a toast and closes on a 403, as when the maker sends approve (AC21)", async () => {
        approve().mockRejectedValue(new ApiClientError(403, "Forbidden", { code: "FORBIDDEN" }));
        const { store } = renderDialog();

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(approveOpen()).toBe(false));
        expect(store.get(errorAtom).message).toBe("Anda tidak berhak memutuskan perubahan ini.");
    });
});

async function loseApproveAnswer() {
    approve().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
    fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
    fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
    await screen.findByText("Status penyimpanan belum pasti");
}

describe("dialog Setujui perubahan? while the outcome is uncertain (DS-M07, FS12)", () => {
    it("makes the form read-only and resends the same key and payload with Kirim Ulang", async () => {
        const { onDecided } = renderDialog();
        await loseApproveAnswer();

        expect(screen.getByLabelText(/Password/).matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(approveOpen()).toBe(false));
        expect(approve()).toHaveBeenCalledTimes(2);
        expect(approve().mock.calls[1]).toEqual(approve().mock.calls[0]);
        expect(onDecided).toHaveBeenCalledTimes(1);
    });

    it("does not close on Escape: it asks the question and keeps the dialog", async () => {
        renderDialog();
        await loseApproveAnswer();

        fireEvent.keyDown(screen.getByRole("dialog", { name: "Setujui perubahan?" }), { key: "Escape", code: "Escape" });

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(approveOpen()).toBe(true);
    });

    it("does not close on a click outside the dialog: it asks the question", async () => {
        renderDialog();
        await loseApproveAnswer();

        fireEvent.pointerDown(document.body);
        fireEvent.click(document.body);

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(approveOpen()).toBe(true);
    });

    it("keeps the attempt after the question is confirmed, restores it, and blocks the reject dialog", async () => {
        renderDialog();
        await loseApproveAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        fireEvent.click(await screen.findByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(approveOpen()).toBe(false));

        fireEvent.click(screen.getByRole("button", { name: "Buka Tolak" }));
        expect(await screen.findByText("Perubahan lain belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        await waitFor(() => expect(rejectOpen()).toBe(false));

        fireEvent.click(screen.getByRole("button", { name: "Buka Setujui" }));
        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(approveOpen()).toBe(false));
        expect(approve().mock.calls[1]).toEqual(approve().mock.calls[0]);
        expect(reject()).not.toHaveBeenCalled();
    });

    it("keeps the uncertain state when the resend is rejected with 429", async () => {
        renderDialog();
        await loseApproveAnswer();
        approve().mockRejectedValueOnce(new ApiClientError(429, "Terlalu sering", { code: "TOO_MANY_REQUESTS" }));

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(approve()).toHaveBeenCalledTimes(2));
        expect(await screen.findByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
    });

    it("ends the attempt when the resend is rejected with CHANGE_EXPIRED", async () => {
        const { store } = renderDialog();
        await loseApproveAnswer();
        approve().mockRejectedValueOnce(new ApiClientError(409, "Kedaluwarsa", { code: "CHANGE_EXPIRED" }));

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(approveOpen()).toBe(false));
        expect(store.get(errorAtom).message).toBe("Perubahan ini sudah diputuskan atau kedaluwarsa.");
    });
});

describe("dialog Tolak perubahan? (D9)", () => {
    it("asks the question and offers Tolak and Batal", () => {
        renderDialog("reject");

        expect(screen.getByRole("dialog", { name: "Tolak perubahan?" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Batal" })).toBeTruthy();
    });

    it("rejects without a note: the note is optional", async () => {
        const { onDecided } = renderDialog("reject");

        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));

        await waitFor(() => expect(rejectOpen()).toBe(false));
        expect(reject().mock.calls).toEqual([[CHANGE.id, { idempotency_key: KEY }]]);
        expect(onDecided).toHaveBeenCalledTimes(1);
    });

    it("sends the note when the checker writes one", async () => {
        renderDialog("reject");

        fireEvent.change(screen.getByLabelText(/Catatan/), { target: { value: "Tidak sesuai" } });
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));

        await waitFor(() => expect(reject()).toHaveBeenCalled());
        expect(reject().mock.calls[0]).toEqual([CHANGE.id, { note: "Tidak sesuai", idempotency_key: KEY }]);
    });

    it("shows a toast, closes the dialog, and reloads the change on a 409 (AC24)", async () => {
        reject().mockRejectedValue(new ApiClientError(409, "Sudah diputuskan", { code: "CHANGE_NOT_PENDING" }));
        const { store, invalidate } = renderDialog("reject");

        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));

        await waitFor(() => expect(rejectOpen()).toBe(false));
        expect(store.get(errorAtom).message).toBe("Perubahan ini sudah diputuskan atau kedaluwarsa.");
        expect(invalidate).toHaveBeenCalledWith({ queryKey: SETTINGS_KEYS.approval, type: "all" });
    });

    it("does not close on Escape or a click outside while the outcome is uncertain", async () => {
        renderDialog("reject");
        reject().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        fireEvent.change(screen.getByLabelText(/Catatan/), { target: { value: "Tidak sesuai" } });
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        await screen.findByText("Status penyimpanan belum pasti");

        fireEvent.keyDown(screen.getByRole("dialog", { name: "Tolak perubahan?" }), { key: "Escape", code: "Escape" });
        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(rejectOpen()).toBe(true);

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeNull());
        fireEvent.pointerDown(document.body);
        fireEvent.click(document.body);
        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(rejectOpen()).toBe(true);

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(rejectOpen()).toBe(false));
        expect(reject().mock.calls[1]).toEqual(reject().mock.calls[0]);
    });
});
