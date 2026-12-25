/** @vitest-environment jsdom */
// T29: the decision dialogs of the batch page (employee/ui.md → Decision dialogs; AC58, AC62, AC64, AC65, AC74 UI).
// The real dialogs and the real reject form; fakes only for the action hook.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    approve: vi.fn(),
    reject: vi.fn(),
    cancel: vi.fn(),
}));

vi.mock("@/features/employee/import/use.import-form", () => ({
    useActionImportBatch: () => ({
        approve: { mutateAsync: mocks.approve, isPending: false },
        reject: { mutateAsync: mocks.reject, isPending: false },
        cancel: { mutateAsync: mocks.cancel, isPending: false },
    }),
}));

import { ImportDecisionDialogs, type ImportDecision } from "@/features/employee/import/components/import-decision-dialogs";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const batch = (overrides: Partial<ResponseEmployeeImportBatchDTO> = {}): ResponseEmployeeImportBatchDTO =>
    ({
        id: "b-1",
        reference: "IMP-3F9A12BC",
        status: "SUBMITTED",
        content_hash: "hash-1",
        ready_rows: 110,
        resign_count: 0,
        new_position_count: 0,
        new_jabatan_count: 0,
        ...overrides,
    }) as ResponseEmployeeImportBatchDTO;

const renderDialog = (decision: ImportDecision, b = batch()) => {
    const onClose = vi.fn();
    render(<ImportDecisionDialogs batch={b} decision={decision} onClose={onClose} />);
    return onClose;
};

beforeEach(() => {
    mocks.approve.mockResolvedValue({});
    mocks.reject.mockResolvedValue({});
    mocks.cancel.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("approve dialog (AC62, AC65, AC74 UI)", () => {
    it("names the batch, says what is created, and sends the content hash the screen showed", async () => {
        const onClose = renderDialog("approve");
        const dialog = screen.getByRole("dialog", { name: "Setujui impor IMP-3F9A12BC?" });
        expect(dialog.textContent).toContain("110 karyawan dan akun login akan dibuat.");
        expect(dialog.textContent).toContain("Proses ini tidak dapat dibatalkan.");
        expect(dialog.textContent).toContain("Akun dibuat tanpa kata sandi. Setelah batch selesai, buat tautan aktivasi dari Daftar Karyawan dan kirim ke tiap karyawan.");
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(mocks.approve).toHaveBeenCalledWith({ content_hash: "hash-1" });
    });

    it("adds the new position and Jabatan line and the resign line only when the counts are above 0", () => {
        renderDialog("approve", batch({ new_position_count: 2, new_jabatan_count: 1, resign_count: 4 }));
        const dialog = screen.getByRole("dialog");
        expect(dialog.textContent).toContain("2 posisi dan 1 jabatan baru akan dibuat tanpa hak akses.");
        expect(dialog.textContent).toContain("4 karyawan nonaktif akan dibuat.");
        cleanup();
        renderDialog("approve");
        expect(screen.getByRole("dialog").textContent).not.toContain("tanpa hak akses");
        expect(screen.getByRole("dialog").textContent).not.toContain("karyawan nonaktif");
    });

    it("AC74 UI: a 409 closes the dialog, because the page reloads the real state", async () => {
        mocks.approve.mockRejectedValue(new ApiClientError(409, "Batch berubah", { code: "IMPORT_CONTENT_CHANGED" }));
        const onClose = renderDialog("approve");
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    it("another failure keeps the dialog open for a retry", async () => {
        mocks.approve.mockRejectedValue(new ApiClientError(500, "Gagal"));
        const onClose = renderDialog("approve");
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(mocks.approve).toHaveBeenCalled());
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("Batal closes without a call", () => {
        const onClose = renderDialog("approve");
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(onClose).toHaveBeenCalled();
        expect(mocks.approve).not.toHaveBeenCalled();
    });
});

describe("reject dialog (AC64 UI)", () => {
    it("needs a reason: an empty field shows the error and sends nothing", async () => {
        renderDialog("reject");
        const dialog = screen.getByRole("dialog", { name: "Tolak impor IMP-3F9A12BC?" });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        expect(await within(dialog).findByText("Alasan wajib diisi")).toBeTruthy();
        expect(mocks.reject).not.toHaveBeenCalled();
    });

    it("sends the reason and closes", async () => {
        const onClose = renderDialog("reject");
        const dialog = screen.getByRole("dialog");
        fireEvent.change(within(dialog).getByLabelText(/Alasan/), { target: { value: "Data belum lengkap" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        await waitFor(() => expect(mocks.reject).toHaveBeenCalledWith({ reason: "Data belum lengkap" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    it("limits the reason to 500 characters", () => {
        renderDialog("reject");
        expect((screen.getByLabelText(/Alasan/) as HTMLTextAreaElement).maxLength).toBe(500);
    });
});

describe("cancel dialog (AC58 UI)", () => {
    it("is a business cancellation with the buttons Batalkan Batch and Kembali", async () => {
        const onClose = renderDialog("cancel");
        const dialog = screen.getByRole("dialog", { name: "Batalkan impor IMP-3F9A12BC?" });
        expect(dialog.textContent).toContain("Batch dihentikan dan tidak dapat dilanjutkan.");
        expect(within(dialog).getByRole("button", { name: "Kembali" })).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Batch" }));
        await waitFor(() => expect(mocks.cancel).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });
});

describe("no decision", () => {
    it("renders no dialog", () => {
        renderDialog(null);
        expect(screen.queryByRole("dialog")).toBeNull();
    });
});
