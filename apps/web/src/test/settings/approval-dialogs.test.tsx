/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { errorAtom } from "@/shared/store";
import { change, changeDetail } from "./approval-fixtures";

const hooks = vi.hoisted(() => ({
    approve: { mutateAsync: vi.fn(), isPending: false },
    reject: { mutateAsync: vi.fn(), isPending: false },
}));

vi.mock("@/features/settings/approval/use.approval", () => ({
    useActionApproval: () => ({ approve: hooks.approve, reject: hooks.reject, resetKey: vi.fn() }),
}));

import { ApproveDialog } from "@/features/settings/approval/components/approve-dialog";
import { RejectDialog } from "@/features/settings/approval/components/reject-dialog";

const CHANGE = change();

function renderDialog(kind: "approve" | "reject") {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const onOpenChange = vi.fn();
    const onDecided = vi.fn();
    const Dialog = kind === "approve" ? ApproveDialog : RejectDialog;
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <Dialog change={CHANGE} open onOpenChange={onOpenChange} onDecided={onDecided} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onOpenChange, onDecided, invalidate };
}

beforeEach(() => {
    hooks.approve.mutateAsync.mockReset();
    hooks.approve.mutateAsync.mockResolvedValue(changeDetail({ status: "approved" }));
    hooks.reject.mutateAsync.mockReset();
    hooks.reject.mutateAsync.mockResolvedValue(changeDetail({ status: "rejected" }));
});
afterEach(() => vi.clearAllMocks());

describe("dialog Setujui perubahan? (AC22, AC24, AC25, AB9)", () => {
    it("asks the question with the key, the start date, and the scope", () => {
        renderDialog("approve");

        expect(screen.getByRole("dialog", { name: "Setujui perubahan?" })).toBeTruthy();
        expect(
            screen.getByText("test.rate berlaku mulai 01/03/2027 untuk Perusahaan · Perusahaan A. Masukkan password Anda untuk menyetujui."),
        ).toBeTruthy();
        expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Batal" })).toBeTruthy();
    });

    it("requires the password and sends nothing without it", async () => {
        renderDialog("approve");

        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Password wajib diisi")).toBeTruthy();
        expect(hooks.approve.mutateAsync).not.toHaveBeenCalled();
    });

    it("approves with the password, omits an empty note, closes, and reports the decision", async () => {
        const { onOpenChange, onDecided } = renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(hooks.approve.mutateAsync.mock.calls).toEqual([[{ changeId: CHANGE.id, body: { password: "rahasia" } }]]);
        expect(onDecided).toHaveBeenCalledTimes(1);
    });

    it("sends the note when the checker writes one", async () => {
        renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.change(screen.getByLabelText(/Catatan/), { target: { value: "Sudah dicek" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(hooks.approve.mutateAsync).toHaveBeenCalled());
        expect(hooks.approve.mutateAsync.mock.calls[0]?.[0]).toEqual({
            changeId: CHANGE.id,
            body: { password: "rahasia", note: "Sudah dicek" },
        });
    });

    it("shows a wrong password at the password field and keeps the dialog open (AC22)", async () => {
        hooks.approve.mutateAsync.mockRejectedValue(new ApiClientError(401, "Password salah", { code: "INVALID_PASSWORD" }));
        const { onOpenChange, onDecided } = renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "salah" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Password salah. Masukkan password yang benar.")).toBeTruthy();
        expect(onOpenChange).not.toHaveBeenCalledWith(false);
        expect(onDecided).not.toHaveBeenCalled();
    });

    it("shows the rate limit at the password field (AB9)", async () => {
        hooks.approve.mutateAsync.mockRejectedValue(new ApiClientError(429, "Too many", { code: "RATE_LIMITED" }));
        const { onOpenChange } = renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "x" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Terlalu banyak percobaan. Coba lagi nanti.")).toBeTruthy();
        expect(onOpenChange).not.toHaveBeenCalledWith(false);
    });

    it("shows a toast, closes the dialog, and reloads the change on a 409 (AC24, AC25)", async () => {
        hooks.approve.mutateAsync.mockRejectedValue(new ApiClientError(409, "Sudah diputuskan", { code: "CHANGE_NOT_PENDING" }));
        const { store, onOpenChange, invalidate } = renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(store.get(errorAtom).message).toBe("Perubahan ini sudah diputuskan atau kedaluwarsa.");
        expect(invalidate).toHaveBeenCalledWith({ queryKey: SETTINGS_KEYS.approval, type: "all" });
    });

    it("shows a toast and closes on a 403, as when the maker sends approve (AC21)", async () => {
        hooks.approve.mutateAsync.mockRejectedValue(new ApiClientError(403, "Forbidden", { code: "FORBIDDEN" }));
        const { store, onOpenChange } = renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(store.get(errorAtom).message).toBe("Anda tidak berhak memutuskan perubahan ini.");
    });

    it("shows the uncertain outcome and Kirim Ulang when the answer is lost (DS-M07)", async () => {
        hooks.approve.mutateAsync.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        const { onOpenChange } = renderDialog("approve");

        fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "rahasia" } });
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(onOpenChange).not.toHaveBeenCalledWith(false);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(hooks.approve.mutateAsync.mock.calls[1]).toEqual(hooks.approve.mutateAsync.mock.calls[0]);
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
        const { onOpenChange, onDecided } = renderDialog("reject");

        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(hooks.reject.mutateAsync.mock.calls).toEqual([[{ changeId: CHANGE.id, body: {} }]]);
        expect(onDecided).toHaveBeenCalledTimes(1);
    });

    it("sends the note when the checker writes one", async () => {
        renderDialog("reject");

        fireEvent.change(screen.getByLabelText(/Catatan/), { target: { value: "Tidak sesuai" } });
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));

        await waitFor(() => expect(hooks.reject.mutateAsync).toHaveBeenCalled());
        expect(hooks.reject.mutateAsync.mock.calls[0]?.[0]).toEqual({ changeId: CHANGE.id, body: { note: "Tidak sesuai" } });
    });

    it("shows a toast, closes the dialog, and reloads the change on a 409 (AC24)", async () => {
        hooks.reject.mutateAsync.mockRejectedValue(new ApiClientError(409, "Sudah diputuskan", { code: "CHANGE_NOT_PENDING" }));
        const { store, onOpenChange, invalidate } = renderDialog("reject");

        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));

        await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
        expect(store.get(errorAtom).message).toBe("Perubahan ini sudah diputuskan atau kedaluwarsa.");
        expect(invalidate).toHaveBeenCalledWith({ queryKey: SETTINGS_KEYS.approval, type: "all" });
    });
});
