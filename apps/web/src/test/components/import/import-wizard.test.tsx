/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ImportWizard } from "@/components/import/import-wizard";
import type { ImportPreviewDTO, ImportRunResultDTO, ImportRunStatusDTO } from "@/lib/contract-types";

afterEach(cleanup);

const rules = { maxBytes: 5 * 1024 * 1024, maxRows: 1000, requiredHeaders: ["NAMA", "TANGGAL"] };
const messages = { REQUIRED: "Kolom wajib diisi." };

const preview = (extra: Partial<ImportPreviewDTO> = {}): ImportPreviewDTO => ({
    import_id: "11111111-1111-4111-8111-111111111111",
    total_rows: 120,
    valid_rows: 112,
    error_rows: 8,
    warning_rows: 0,
    issues: [{ row_number: 5, column: "NAMA", code: "REQUIRED", severity: "ERROR" }],
    issues_total: 8,
    headers: ["NAMA", "TANGGAL"],
    sample_rows: [
        { row_number: 2, cells: { NAMA: "Andi", TANGGAL: "2026-01-01" } },
        { row_number: 3, cells: { NAMA: "Budi", TANGGAL: "2026-01-02" } },
    ],
    expires_at: "2026-12-23T10:00:00Z",
    ...extra,
});

const result = (): ImportRunResultDTO => ({ created: 90, updated: 10, skipped: 2, failed: 0, issues: [], issues_total: 0 });

const status = (state: ImportRunStatusDTO["state"]): ImportRunStatusDTO => ({
    import_id: "11111111-1111-4111-8111-111111111111",
    state,
    progress: state === "completed" ? 100 : 40,
    total_rows: 120,
    failed_code: null,
    result: state === "completed" ? result() : null,
});

function setup(props: Partial<React.ComponentProps<typeof ImportWizard>> = {}) {
    const handlers = {
        onBack: vi.fn(),
        onFile: vi.fn(),
        onExecute: vi.fn(),
        onRestart: vi.fn(),
        onRetryStatus: vi.fn(),
    };
    const view = render(
        <ImportWizard
            title="Impor Hari Libur"
            template={{ href: "/api/files/x-import-template", filename: "templat.csv" }}
            rules={rules}
            isUploading={false}
            uploadError={null}
            preview={null}
            messages={messages}
            isExecuting={false}
            executeError={null}
            importId={null}
            status={null}
            statusError={false}
            {...handlers}
            {...props}
        />,
    );
    return { ...handlers, ...view };
}

/** The label of the step that the stepper marks as current. */
const stepperText = () => screen.getByLabelText("Langkah import").querySelector('[aria-current="step"]')?.textContent ?? "";

describe("ImportWizard: each step renders from deriveImportStep (AC22)", () => {
    it("Unggah: the upload panel with the template link, no review and no progress", () => {
        setup();
        expect(screen.getByText("Unggah berkas CSV")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Unduh Templat CSV" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Jalankan Impor" })).toBeNull();
        expect(screen.queryByRole("progressbar")).toBeNull();
        expect(screen.getByRole("heading", { name: "Impor Hari Libur" })).toBeTruthy();
        expect(stepperText()).toContain("1. Unggah");
    });

    it("Unggah: the upload error and the busy state reach the panel", () => {
        setup({ isUploading: true, uploadError: "Berkas melebihi batas 5 MB." });
        expect(screen.getByText("Berkas melebihi batas 5 MB.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Pilih Berkas" }).hasAttribute("disabled")).toBe(true);
    });

    it("Pratinjau: the counts card, the sample table, the paged issues, and the two buttons", () => {
        setup({ preview: preview() });
        const counts = screen.getByRole("group", { name: "Ringkasan pratinjau" });
        expect(within(counts).getByText("Baris").nextSibling?.textContent).toBe("120");
        expect(within(counts).getByText("Valid").nextSibling?.textContent).toBe("112");
        expect(within(counts).getByText("Tidak valid").nextSibling?.textContent).toBe("8");
        expect(screen.getByText("8 baris punya masalah dan tidak akan diimpor.")).toBeTruthy();
        expect(screen.getByText("Sampel baris valid (2)")).toBeTruthy();
        expect(screen.getByText("Andi")).toBeTruthy();
        expect(screen.getByText("Kolom wajib diisi.")).toBeTruthy();
        expect(screen.getByText("Menampilkan 1 dari 8 masalah")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Unggah Ulang" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Jalankan Impor" })).toBeTruthy();
        expect(screen.queryByText("Unggah berkas CSV")).toBeNull();
        expect(stepperText()).toContain("2. Pratinjau");
    });

    it("Pratinjau: sampleColumnLabels names the sample columns", () => {
        setup({ preview: preview(), sampleColumnLabels: { NAMA: "Nama Karyawan" } });
        expect(screen.getByRole("columnheader", { name: "Nama Karyawan" })).toBeTruthy();
        expect(screen.getByRole("columnheader", { name: "TANGGAL" })).toBeTruthy();
    });

    it("Pratinjau: no warning and no issue table for a clean file", () => {
        setup({ preview: preview({ valid_rows: 120, error_rows: 0, issues: [], issues_total: 0 }) });
        expect(screen.queryByText(/tidak akan diimpor\.$/)).toBeNull();
        expect(screen.queryByText(/masalah$/)).toBeNull();
    });

    it("Pratinjau: 'Unggah Ulang' calls onRestart", () => {
        const { onRestart } = setup({ preview: preview() });
        fireEvent.click(screen.getByRole("button", { name: "Unggah Ulang" }));
        expect(onRestart).toHaveBeenCalledTimes(1);
    });

    it("Pratinjau: shows the execute error in an alert", () => {
        setup({ preview: preview(), executeError: "Impor sudah berjalan." });
        expect(screen.getByText("Impor sudah berjalan.")).toBeTruthy();
    });

    it("Jalankan: the loader and no controls of the review", () => {
        setup({ preview: preview(), importId: preview().import_id, status: status("active") });
        expect(screen.getByText("Impor sedang berjalan.")).toBeTruthy();
        expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("40");
        expect(screen.queryByRole("button", { name: "Jalankan Impor" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Unggah Ulang" })).toBeNull();
        expect(stepperText()).toContain("3. Jalankan");
    });

    it("Jalankan: an indeterminate loader after execute answered and before the first status", () => {
        setup({ preview: preview(), importId: preview().import_id });
        expect(screen.getByText("Menunggu status impor…")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Jalankan Impor" })).toBeNull();
    });

    it("Jalankan: the status retry reaches onRetryStatus", () => {
        const { onRetryStatus } = setup({ preview: preview(), importId: "x", status: status("active"), statusError: true });
        fireEvent.click(screen.getByRole("button", { name: "Periksa Status" }));
        expect(onRetryStatus).toHaveBeenCalledTimes(1);
    });

    it("Hasil: the counters, the module extras, 'Impor Berkas Baru' and one 'Kembali'", () => {
        const { onRestart, onBack } = setup({
            preview: preview(),
            importId: "x",
            status: status("completed"),
            renderResult: () => <p>Ekstra modul</p>,
        });
        expect(screen.getByText("Impor selesai.")).toBeTruthy();
        expect(screen.getByText("Ekstra modul")).toBeTruthy();
        expect(stepperText()).toContain("4. Hasil");
        fireEvent.click(screen.getByRole("button", { name: "Impor Berkas Baru" }));
        expect(onRestart).toHaveBeenCalledTimes(1);
        const back = screen.getAllByRole("button", { name: "Kembali" });
        expect(back).toHaveLength(1);
        fireEvent.click(back[0]!);
        expect(onBack).toHaveBeenCalledTimes(1);
    });

    it("Hasil: a failed run shows the same actions", () => {
        setup({ preview: preview(), importId: "x", status: status("failed") });
        expect(screen.getByText("Impor tidak dapat diselesaikan.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Impor Berkas Baru" })).toBeTruthy();
    });

    it("shows 'Kembali' in the header of the other steps", () => {
        const { onBack } = setup();
        fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
        expect(onBack).toHaveBeenCalledTimes(1);
    });
});

describe("ImportWizard: the review cannot be skipped (AC23)", () => {
    it("(a) the slots show in their own step only", () => {
        const slots = {
            uploadExtra: <p>SLOT-UNGGAH</p>,
            previewSummary: () => <p>SLOT-PRATINJAU</p>,
            renderResult: () => <p>SLOT-HASIL</p>,
        };
        const { rerender, ...rest } = setup(slots);
        expect(screen.getByText("SLOT-UNGGAH")).toBeTruthy();
        expect(screen.queryByText("SLOT-PRATINJAU")).toBeNull();
        expect(screen.queryByText("SLOT-HASIL")).toBeNull();

        const props = (extra: Partial<React.ComponentProps<typeof ImportWizard>>) => (
            <ImportWizard
                title="Impor Hari Libur"
                template={{ href: "/h", filename: "t.csv" }}
                rules={rules}
                isUploading={false}
                uploadError={null}
                preview={null}
                messages={messages}
                isExecuting={false}
                executeError={null}
                importId={null}
                status={null}
                statusError={false}
                {...rest}
                {...slots}
                {...extra}
            />
        );
        rerender(props({ preview: preview() }));
        expect(screen.queryByText("SLOT-UNGGAH")).toBeNull();
        expect(screen.getByText("SLOT-PRATINJAU")).toBeTruthy();
        expect(screen.queryByText("SLOT-HASIL")).toBeNull();

        rerender(props({ preview: preview(), importId: "x", status: status("active") }));
        expect(screen.queryByText("SLOT-PRATINJAU")).toBeNull();
        expect(screen.queryByText("SLOT-HASIL")).toBeNull();

        rerender(props({ preview: preview(), importId: "x", status: status("completed") }));
        expect(screen.getByText("SLOT-HASIL")).toBeTruthy();
        expect(screen.queryByText("SLOT-UNGGAH")).toBeNull();
    });

    it("(a) previewSummary receives the preview", () => {
        const previewSummary = vi.fn(() => <p>RINGKASAN</p>);
        setup({ preview: preview(), previewSummary });
        expect(previewSummary).toHaveBeenCalledWith(expect.objectContaining({ valid_rows: 112 }));
    });

    it("(b) the wizard has no step prop: a stray step prop changes nothing", () => {
        // reason: the test proves that an extra prop of an untyped caller is ignored.
        const extra = { step: "executing" } as Record<string, unknown>;
        setup({ ...extra });
        expect(screen.getByText("Unggah berkas CSV")).toBeTruthy();
        expect(screen.queryByText("Impor sedang berjalan.")).toBeNull();
    });

    it("(c) onExecute is called only by the confirm button of the dialog", async () => {
        const { onExecute } = setup({ preview: preview() });
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
        expect(onExecute).not.toHaveBeenCalled();
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor.")).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Batal" }));
        expect(onExecute).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
        const again = await screen.findByRole("dialog");
        fireEvent.click(within(again).getByRole("button", { name: "Impor" }));
        await waitFor(() => expect(onExecute).toHaveBeenCalledTimes(1));
    });

    it("(c) the confirm text has no second clause without invalid rows", async () => {
        setup({ preview: preview({ valid_rows: 120, error_rows: 0, issues: [], issues_total: 0 }) });
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("Impor 120 baris valid?")).toBeTruthy();
    });

    it("(c) a module confirmText replaces the default text and gets both counts", async () => {
        const confirmText = vi.fn((valid: number, invalid: number) => `${valid} valid, ${invalid} galat.`);
        setup({ preview: preview({ valid_rows: 120, error_rows: 0, issues: [], issues_total: 0 }), confirmText });
        fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("120 valid, 0 galat.")).toBeTruthy();
        expect(confirmText).toHaveBeenCalledWith(120, 0);
    });

    it("(d) a module can block the execute while invalid rows exist (executeBlocked)", () => {
        const { onExecute } = setup({ preview: preview(), executeBlocked: true });
        expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(true);
        expect(onExecute).not.toHaveBeenCalled();
    });

    it("(d) 0 valid rows disable 'Jalankan Impor' (AC19)", () => {
        const { onExecute } = setup({ preview: preview({ valid_rows: 0, error_rows: 120 }) });
        const button = screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement;
        expect(button.disabled).toBe(true);
        fireEvent.click(button);
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(onExecute).not.toHaveBeenCalled();
    });

    it("(d) the action stays disabled while execute is pending", () => {
        setup({ preview: preview(), isExecuting: true });
        expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("(e) a status removes the review controls", () => {
        setup({ preview: preview(), status: status("queued") });
        expect(screen.queryByRole("button", { name: "Jalankan Impor" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Unggah Ulang" })).toBeNull();
        expect(screen.queryByRole("group", { name: "Ringkasan pratinjau" })).toBeNull();
    });
});
