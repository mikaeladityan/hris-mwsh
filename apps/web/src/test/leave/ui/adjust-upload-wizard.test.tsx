/** @vitest-environment jsdom */
// AC20 to AC23, AC27, BR16, BR17: the upload wizard `/cuti/penyesuaian/unggah` (leave ui.md → Upload wizard). Three steps:
// Pilih Berkas (file and the one reason), Tinjau (counts and row issues), Ringkasan (read-only summary and the execute).
// The real wizard, stepper, and issue table; fakes only for the two hooks, the router navigation, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { LeaveAdjustmentImportPreviewDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    preview: { mutateAsync: vi.fn(), reset: vi.fn(), isPending: false },
    execute: { mutateAsync: vi.fn(), reset: vi.fn(), isPending: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/use.leave", () => ({
    useFormLeaveAdjustmentPreview: () => mocks.preview,
    useActionLeaveImportExecute: () => mocks.execute,
}));

import { AdjustUploadWizard } from "@/features/leave/components/adjust-upload-wizard";

const IMPORT_ID = "22222222-2222-4222-8222-222222222222";
const REASON = "Saldo awal tahun 2027";

const previewOf = (over: Partial<LeaveAdjustmentImportPreviewDTO> = {}): LeaveAdjustmentImportPreviewDTO => ({
    import_id: IMPORT_ID,
    total_rows: 3,
    valid_rows: 2,
    error_rows: 1,
    warning_rows: 0,
    // The contract code of an unknown employee number is `EMPLOYEE_NOT_FOUND` (`LeaveAdjustmentIssueCode`).
    issues: [{ row_number: 3, column: "NOMOR", code: "EMPLOYEE_NOT_FOUND", severity: "ERROR" }],
    issues_total: 1,
    headers: ["NOMOR", "HARI"],
    sample_rows: [{ row_number: 1, cells: { NOMOR: "EMP-01", HARI: "1" } }],
    expires_at: "2027-01-01T00:00:00Z",
    reason: REASON,
    ...over,
});

const csv = (name = "penyesuaian.csv") => new File(["NOMOR,HARI\r\nEMP-01,1\r\n"], name, { type: "text/csv" });
const chooseFile = (file: File) => fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [file] } });
const typeReason = (value: string) => fireEvent.change(screen.getByLabelText(/^Alasan untuk semua baris/), { target: { value } });
const next = () => fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));

async function toReview(preview = previewOf()) {
    mocks.preview.mutateAsync.mockResolvedValue(preview);
    const view = render(<AdjustUploadWizard />);
    chooseFile(csv());
    // The reason has spaces at both ends: the wizard sends it trimmed (BR16, tofe-r1-s37-F3).
    typeReason(`  ${REASON}  `);
    next();
    await screen.findByText("Tinjau Pratinjau");
    return view;
}

beforeEach(() => {
    Object.assign(mocks.preview, { isPending: false });
    Object.assign(mocks.execute, { isPending: false });
    mocks.execute.mutateAsync.mockReset();
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AdjustUploadWizard: step 1, Pilih Berkas", () => {
    it("shows the three steps, the template link, and the reason field", () => {
        render(<AdjustUploadWizard />);
        const steps = screen.getByRole("list", { name: /Langkah/ });
        expect(within(steps).getByText("Pilih Berkas")).toBeTruthy();
        expect(within(steps).getByText("Tinjau")).toBeTruthy();
        expect(within(steps).getByText("Ringkasan")).toBeTruthy();
        expect(screen.getByRole("link", { name: /Unduh Templat/ }).getAttribute("href")).toBe("/api/files/leave-adjustment-import-template");
        expect(screen.getByLabelText(/^Alasan untuk semua baris/)).toBeTruthy();
    });

    it("keeps `Lanjut` disabled until a CSV file is chosen", () => {
        render(<AdjustUploadWizard />);
        expect((screen.getByRole("button", { name: "Lanjut" }) as HTMLButtonElement).disabled).toBe(true);
        chooseFile(csv("penyesuaian.xlsx"));
        expect(screen.getByText("Berkas harus berformat CSV.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Lanjut" }) as HTMLButtonElement).disabled).toBe(true);
        chooseFile(csv());
        expect((screen.getByRole("button", { name: "Lanjut" }) as HTMLButtonElement).disabled).toBe(false);
    });

    it("refuses a reason under 10 characters at the field and sends nothing (BR16)", async () => {
        render(<AdjustUploadWizard />);
        chooseFile(csv());
        typeReason("pendek");
        next();
        expect(await screen.findByText("Alasan minimal 10 karakter")).toBeTruthy();
        expect(mocks.preview.mutateAsync).not.toHaveBeenCalled();
    });

    it("sends the file and the trimmed reason, then shows the review step", async () => {
        await toReview();
        const [call] = mocks.preview.mutateAsync.mock.calls;
        expect(call?.[0].reason).toBe(REASON);
        expect(call?.[0].file.name).toBe("penyesuaian.csv");
    });

    it("shows the file errors at the file field: unreadable and over 5 MiB", async () => {
        mocks.preview.mutateAsync.mockRejectedValueOnce(new ApiClientError(400, "x", { code: "IMPORT_FILE_INVALID" }));
        render(<AdjustUploadWizard />);
        chooseFile(csv());
        typeReason(REASON);
        next();
        expect(await screen.findByText("Berkas tidak dapat dibaca")).toBeTruthy();
        mocks.preview.mutateAsync.mockRejectedValueOnce(new ApiClientError(413, "x", { code: "IMPORT_FILE_TOO_LARGE" }));
        next();
        expect(await screen.findByText("Berkas melebihi 5 MiB")).toBeTruthy();
    });

    it("maps the details of a 422 to the reason field and the file field (tofe-r1-s3-F3)", async () => {
        mocks.preview.mutateAsync.mockRejectedValueOnce(
            new ApiClientError(422, "Validasi gagal", {
                details: [
                    { path: "reason", message: "Alasan memuat karakter terlarang" },
                    { path: "file", message: "Berkas kosong" },
                ],
            }),
        );
        render(<AdjustUploadWizard />);
        chooseFile(csv());
        typeReason(REASON);
        next();
        // Each message sits at its own field: the reason message is the description of the reason field, the file message is the
        // alert of the file field. A swap would fail both checks (tofe-r2-r2-s12-F2).
        expect(await screen.findByText("Alasan memuat karakter terlarang")).toBeTruthy();
        const reason = screen.getByLabelText(/^Alasan untuk semua baris/);
        const describedBy = (reason.getAttribute("aria-describedby") ?? "").split(" ");
        expect(describedBy.map((id) => document.getElementById(id)?.textContent)).toContain("Alasan memuat karakter terlarang");
        expect(describedBy.map((id) => document.getElementById(id)?.textContent)).not.toContain("Berkas kosong");
        const fileAlert = screen.getByRole("alert");
        expect(fileAlert.id).toBe("leave-file-error");
        expect(fileAlert.textContent).toBe("Berkas kosong");
        expect(screen.queryByText("Validasi gagal")).toBeNull();
    });

    it("shows a 422 reason error at the reason field", async () => {
        mocks.preview.mutateAsync.mockRejectedValueOnce(new ApiClientError(422, "Alasan minimal 10 karakter dari server"));
        render(<AdjustUploadWizard />);
        chooseFile(csv());
        typeReason(REASON);
        next();
        expect(await screen.findByText("Alasan minimal 10 karakter dari server")).toBeTruthy();
    });
});

describe("AdjustUploadWizard: step 2, Tinjau", () => {
    it("shows the counts and the issue text in Indonesian, never as a toast (AC21)", async () => {
        await toReview();
        const counts = screen.getByRole("group", { name: "Ringkasan pratinjau" });
        expect(within(counts).getByText("3")).toBeTruthy();
        expect(within(counts).getByText("2")).toBeTruthy();
        expect(within(counts).getByText("1")).toBeTruthy();
        // The text is in the row of line 3 of the issue table, so a toast alone does not pass (tofe-r1-s37-F1).
        const message = screen.getAllByText("Nomor karyawan tidak ditemukan");
        expect(message).toHaveLength(1);
        const row = message[0]!.closest("tr");
        expect(row).not.toBeNull();
        expect(within(row as HTMLElement).getByText("3")).toBeTruthy();
        expect(within(row as HTMLElement).getByText("NOMOR")).toBeTruthy();
        expect(screen.getByText("EMP-01")).toBeTruthy();
    });

    it("shows the alert and disables `Lanjut` when no row is valid", async () => {
        await toReview(previewOf({ valid_rows: 0, error_rows: 3, sample_rows: [] }));
        expect(screen.getByText("Tidak ada baris yang valid")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Lanjut" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("goes back to step 1 with `Kembali`", async () => {
        await toReview();
        fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
        expect(screen.getByLabelText("Pilih berkas CSV")).toBeTruthy();
    });
});

describe("AdjustUploadWizard: step 3, Ringkasan", () => {
    async function toSummary(preview = previewOf()) {
        const view = await toReview(preview);
        next();
        await screen.findByText("Ringkasan Penyesuaian");
        return view;
    }

    it("shows the counts and the reason as read-only text, with `Jalankan Penyesuaian` as the primary action", async () => {
        await toSummary();
        expect(screen.getByText(REASON)).toBeTruthy();
        expect(screen.queryByLabelText(/^Alasan untuk semua baris/)).toBeNull();
        expect(screen.getByText("2 baris akan disesuaikan.")).toBeTruthy();
        expect(screen.getByText("1 baris dilewati.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Jalankan Penyesuaian" })).toBeTruthy();
    });

    it("executes with the import id only and opens the status page (AC23)", async () => {
        mocks.execute.mutateAsync.mockResolvedValue({ import_id: IMPORT_ID, state: "queued" });
        await toSummary();
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Penyesuaian" }));
        await waitFor(() => expect(mocks.execute.mutateAsync).toHaveBeenCalledWith(IMPORT_ID));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/cuti/penyesuaian/$importId", params: { importId: IMPORT_ID } }));
    });

    it("keeps the run result when the move to the status page fails and offers `Buka Status` (tofe-r1-s3-F1)", async () => {
        mocks.execute.mutateAsync.mockResolvedValue({ import_id: IMPORT_ID, state: "queued" });
        mocks.navigate.mockRejectedValueOnce(new Error("navigation failed"));
        await toSummary();
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Penyesuaian" }));
        fireEvent.click(await screen.findByRole("button", { name: "Buka Status" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledTimes(2));
        expect(screen.queryByText("Penyesuaian belum berjalan. Coba lagi")).toBeNull();
        expect(mocks.execute.mutateAsync).toHaveBeenCalledTimes(1);
    });

    it("clears the execute error when a new preview replaces the summary (tofe-r1-s3-F2)", async () => {
        mocks.execute.mutateAsync.mockRejectedValue(new ApiClientError(500, "boom"));
        await toSummary();
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Penyesuaian" }));
        expect(await screen.findByText("boom")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
        fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
        chooseFile(csv("lain.csv"));
        next();
        await screen.findByText("Tinjau Pratinjau");
        next();
        await screen.findByText("Ringkasan Penyesuaian");
        expect(screen.queryByText("boom")).toBeNull();
    });

    it("a click starts one run; while it is pending the same wizard sends nothing on a second click (AC27, tofe-r1-s37-F2)", async () => {
        // The run stays pending. The hook flips `isPending` and the screen renders again, as the real mutation does.
        mocks.execute.mutateAsync.mockImplementation(() => {
            mocks.execute.isPending = true;
            return new Promise(() => undefined);
        });
        const view = await toSummary();
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Penyesuaian" }));
        view.rerender(<AdjustUploadWizard />);

        const button = screen.getByRole("button", { name: /Memproses/ }) as HTMLButtonElement;
        expect(button.disabled).toBe(true);
        fireEvent.click(button);

        expect(mocks.execute.mutateAsync).toHaveBeenCalledTimes(1);
        expect(mocks.execute.mutateAsync).toHaveBeenCalledWith(IMPORT_ID);
    });

    it("shows a 409 as an alert and keeps the summary", async () => {
        mocks.execute.mutateAsync.mockRejectedValue(new ApiClientError(409, "x", { code: "NOT_PREVIEWED" }));
        await toSummary();
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Penyesuaian" }));
        expect(await screen.findByText("Penyesuaian ini sudah dijalankan atau pratinjaunya belum dibuat. Periksa riwayat unggahan")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("returns to step 1 with a notice when the preview expired", async () => {
        mocks.execute.mutateAsync.mockRejectedValue(new ApiClientError(400, "x", { code: "IMPORT_PREVIEW_EXPIRED" }));
        await toSummary();
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Penyesuaian" }));
        expect(await screen.findByText("Pratinjau kedaluwarsa. Unggah berkas lagi")).toBeTruthy();
        expect(screen.getByLabelText("Pilih berkas CSV")).toBeTruthy();
    });
});
