/** @vitest-environment jsdom */
// T27: wizard step 2 Periksa (employee/ui.md → Import wizard step 2; AC54, AC55, AC64, AC92, AC96, AC97, AC102 UI).
// The real step, counts, row table, and new-position section; fakes only for the data hooks and the router link.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseEmployeeImportBatchDTO, ResponseEmployeeImportRowDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    rows: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    useImportRows: vi.fn(),
    cancel: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/features/employee/import/use.import", () => ({
    EMPLOYEE_IMPORT_TAKE: 25,
    useImportRows: (id: string, params: unknown, publishing: boolean) => {
        mocks.useImportRows(id, params, publishing);
        return mocks.rows;
    },
}));
vi.mock("@/features/employee/import/use.import-form", () => ({
    useActionImportBatch: () => ({ cancel: { mutate: mocks.cancel, isPending: false } }),
}));

import { ImportStepReview } from "@/features/employee/import/components/import-step-review";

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
        status: "STAGED",
        source_format: "TALENTA",
        content_hash: "hash-1",
        total_rows: 120,
        ready_rows: 110,
        duplicate_rows: 6,
        warning_rows: 3,
        error_rows: 0,
        resign_count: 4,
        new_position_count: 0,
        new_jabatan_count: 0,
        new_objects: [],
        ...overrides,
    }) as ResponseEmployeeImportBatchDTO;

const row = (overrides: Partial<ResponseEmployeeImportRowDTO> = {}): ResponseEmployeeImportRowDTO =>
    ({
        row_number: 7,
        state: "READY",
        has_warning: false,
        issues: [],
        values: { full_name: "Sari Dewi", employee_number: "MDL0007", nik_masked: "************0001", company_code: "MJ" },
        ...overrides,
    }) as ResponseEmployeeImportRowDTO;

const setRows = (items: ResponseEmployeeImportRowDTO[]) => {
    mocks.rows.data = { items, total: items.length, page: 1, take: 25 };
};

const renderStep = (b = batch()) => {
    const onNext = vi.fn();
    const onRestart = vi.fn();
    render(<ImportStepReview batch={b} onNext={onNext} onRestart={onRestart} />);
    return { onNext, onRestart };
};

beforeEach(() => {
    Object.assign(mocks.rows, { isLoading: false, isError: false });
    setRows([row()]);
    mocks.cancel.mockImplementation((_vars, options) => options?.onSuccess?.());
    vi.clearAllMocks();
});
afterEach(cleanup);

describe("ImportStepReview (T27)", () => {
    it("shows the detected format and the counts, with Karyawan nonaktif from resign_count", () => {
        renderStep();
        const counts = screen.getByTestId("import-counts");
        expect(within(counts).getByText("Ekspor Talenta")).toBeTruthy();
        for (const [label, value] of [
            ["Total", "120"],
            ["Siap", "110"],
            ["Duplikat", "6"],
            ["Peringatan", "3"],
            ["Error", "0"],
            ["Karyawan nonaktif", "4"],
        ]) {
            expect(within(counts).getByText(label).parentElement?.textContent).toContain(value);
        }
    });

    it("AC145 UI: the first column shows the source line as Baris N from row_number (BR68)", () => {
        setRows([row({ row_number: 4 }), row({ row_number: 12, values: { ...row().values, full_name: "Budi" } })]);
        renderStep();
        const first = screen.getByRole("row", { name: /Sari Dewi/ });
        expect(within(first).getByText("Baris 4")).toBeTruthy();
        expect(within(screen.getByRole("row", { name: /Budi/ })).getByText("Baris 12")).toBeTruthy();
    });

    it("AC54 UI: a row issue shows the column and the fixed message, never the cell value or the code", () => {
        setRows([
            row({
                state: "ERROR",
                issues: [
                    { row_number: 7, severity: "ERROR", column: "email", code: "INVALID_EMAIL" },
                    { row_number: 7, severity: "ERROR", column: "join_date", code: "INVALID_DATE" },
                ],
            }),
        ]);
        renderStep(batch({ error_rows: 1 }));
        const tableRow = screen.getByRole("row", { name: /Sari Dewi/ });
        expect(within(tableRow).getByText("Email: Format email tidak valid")).toBeTruthy();
        expect(within(tableRow).getByText("Tanggal Masuk: Tanggal harus berformat TTTT-BB-HH")).toBeTruthy();
        expect(tableRow.textContent).not.toContain("INVALID_EMAIL");
    });

    it("AC55 UI: a formula-character error shows its fixed message and holds no cell value", () => {
        setRows([
            row({
                state: "ERROR",
                values: { ...row().values, full_name: null },
                issues: [{ row_number: 7, severity: "ERROR", column: "full_name", code: "FORMULA_CHARACTER" }],
            }),
        ]);
        renderStep(batch({ error_rows: 1 }));
        expect(screen.getByText("Nama Lengkap: Tidak boleh diawali karakter rumus (=, +, -, @)")).toBeTruthy();
        expect(document.body.textContent).not.toContain("HYPERLINK");
    });

    it("AC64 UI: with an error row the Alert shows, Lanjut is hidden, and Unggah Ulang stays", () => {
        renderStep(batch({ error_rows: 2 }));
        expect(screen.getByRole("alert").textContent).toContain("Ada 2 baris error. Perbaiki file lalu unggah ulang.");
        expect(screen.queryByRole("button", { name: "Lanjut" })).toBeNull();
        expect(screen.getByRole("button", { name: "Unggah Ulang" })).toBeTruthy();
    });

    it("Lanjut shows with no error row and goes to step 3", () => {
        const { onNext } = renderStep();
        fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
        expect(onNext).toHaveBeenCalledTimes(1);
    });

    it("AC58 UI: Unggah Ulang cancels the batch, then returns to step 1", () => {
        mocks.cancel.mockImplementation((_vars, options) => options?.onSuccess?.());
        const { onRestart } = renderStep();
        fireEvent.click(screen.getByRole("button", { name: "Unggah Ulang" }));
        expect(mocks.cancel).toHaveBeenCalledTimes(1);
        expect(onRestart).toHaveBeenCalledTimes(1);
    });

    it("AC92 UI: the row table shows the NIK masked, the number, the company, and no address", () => {
        renderStep();
        const tableRow = screen.getByRole("row", { name: /Sari Dewi/ });
        expect(within(tableRow).getByText("************0001")).toBeTruthy();
        expect(within(tableRow).getByText("MDL0007")).toBeTruthy();
        expect(within(tableRow).getByText("MJ")).toBeTruthy();
        expect(screen.queryByText(/Alamat/)).toBeNull();
    });

    it("shows Otomatis for a row with no file number", () => {
        setRows([row({ values: { ...row().values, employee_number: null } })]);
        renderStep();
        expect(within(screen.getByRole("row", { name: /Sari Dewi/ })).getByText("Otomatis")).toBeTruthy();
    });

    it("AC96 UI: lists the new position and the new Jabatan with their division and row count", () => {
        renderStep(
            batch({
                new_position_count: 1,
                new_jabatan_count: 1,
                new_objects: [
                    { kind: "POSITION", name: "Admin Gudang", division_name: "Gudang", row_count: 3 },
                    { kind: "JABATAN", name: "Admin Gudang", division_name: "Gudang", row_count: 3 },
                ],
            }),
        );
        const section = screen.getByTestId("import-new-objects");
        expect(within(section).getByText("Posisi dan jabatan baru")).toBeTruthy();
        expect(within(section).getByText("Posisi")).toBeTruthy();
        expect(within(section).getByText("Jabatan")).toBeTruthy();
        expect(within(section).getAllByText("Admin Gudang")).toHaveLength(2);
        expect(within(section).getAllByText("3 baris")).toHaveLength(2);
    });

    it("hides the new-position section when both counts are 0", () => {
        renderStep();
        expect(screen.queryByTestId("import-new-objects")).toBeNull();
    });

    it("AC97 UI: the missing-key error shows its fixed message", () => {
        setRows([
            row({ state: "ERROR", issues: [{ row_number: 7, severity: "ERROR", column: "position", code: "JABATAN_CREATE_FORBIDDEN" }] }),
        ]);
        renderStep(batch({ error_rows: 1 }));
        expect(screen.getByText("Posisi: Anda tidak berhak membuat posisi atau jabatan baru")).toBeTruthy();
    });

    it("AC145 UI (BR64): an unknown code shows the fallback text and never the code", () => {
        setRows([row({ state: "ERROR", issues: [{ row_number: 7, severity: "ERROR", column: "email", code: "NEW_UNKNOWN_CODE" }] })]);
        renderStep(batch({ error_rows: 1 }));
        const tableRow = screen.getByRole("row", { name: /Sari Dewi/ });
        expect(within(tableRow).getByText("Email: Ada masalah pada kolom ini")).toBeTruthy();
        expect(tableRow.textContent).not.toContain("NEW_UNKNOWN_CODE");
    });

    it("AC145 UI (BR64): a null or unknown column shows the message alone", () => {
        setRows([
            row({
                state: "ERROR",
                issues: [
                    { row_number: 7, severity: "ERROR", column: null, code: "REQUIRED" },
                    { row_number: 7, severity: "ERROR", column: "not_a_column", code: "TOO_LONG" },
                ],
            }),
        ]);
        renderStep(batch({ error_rows: 1 }));
        const tableRow = screen.getByRole("row", { name: /Sari Dewi/ });
        expect(within(tableRow).getByText("Wajib diisi")).toBeTruthy();
        expect(within(tableRow).getByText("Terlalu panjang")).toBeTruthy();
        expect(tableRow.textContent).not.toContain("undefined");
        expect(tableRow.textContent).not.toContain("not_a_column");
    });

    it("AC102 UI: an unknown manager is a warning with its fixed message and a Peringatan badge", () => {
        setRows([row({ has_warning: true, issues: [{ row_number: 7, severity: "WARNING", column: "manager_number", code: "MANAGER_NOT_FOUND" }] })]);
        renderStep();
        const tableRow = screen.getByRole("row", { name: /Sari Dewi/ });
        expect(within(tableRow).getByText("Nomor Atasan: Atasan tidak ditemukan; dikosongkan")).toBeTruthy();
        expect(within(tableRow).getByText("Peringatan")).toBeTruthy();
    });

    it("the status tabs ask the rows hook with the chosen state and go back to page 1", () => {
        renderStep();
        expect(mocks.useImportRows).toHaveBeenLastCalledWith("b-1", expect.objectContaining({ state: "all", page: 1 }), false);
        // Radix Tabs activate on mouse down.
        fireEvent.mouseDown(screen.getByRole("tab", { name: /Error/ }), { button: 0 });
        expect(mocks.useImportRows).toHaveBeenLastCalledWith("b-1", expect.objectContaining({ state: "error", page: 1 }), false);
    });

    it("an empty tab shows the fixed text", () => {
        setRows([]);
        renderStep();
        expect(screen.getByText("Tidak ada baris di tab ini.")).toBeTruthy();
    });

    it("a load error of the rows shows the retry control", () => {
        mocks.rows.isError = true;
        renderStep();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.rows.refetch).toHaveBeenCalledTimes(1);
    });
});
