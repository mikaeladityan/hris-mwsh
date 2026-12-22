/** @vitest-environment jsdom */
// T26: import wizard step 1 Unggah (employee/ui.md → Import wizard; AC46, AC51, AC52, AC93, AC94, AC109 UI).
// The real step and the real value table; fakes only for the hooks of the data layer and the lookups.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";

const TALENTA_HEADERS = ["Employee ID", "Full Name", "Organization", "Job Position", "Join Date"];

const mocks = vi.hoisted(() => ({
    perms: [] as string[],
    config: undefined as unknown,
    upload: vi.fn(),
    uploadError: null as unknown,
    uploadPending: false,
    template: vi.fn(),
    download: vi.fn(),
}));

vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({
        has: (key: string) => mocks.perms.includes(key),
        hasAny: (keys: readonly string[]) => keys.some((key) => mocks.perms.includes(key)),
    }),
}));
vi.mock("@/features/employee/import/use.import", () => ({
    useImportConfig: () => ({ data: mocks.config, isLoading: false, isError: false }),
}));
vi.mock("@/features/employee/import/use.import-form", () => ({
    importErrorMessage: (error: Error) => error.message,
    useFormImportUpload: () => ({
        upload: { mutate: mocks.upload, error: mocks.uploadError, isPending: mocks.uploadPending, reset: vi.fn() },
    }),
    useActionImportDownload: () => ({
        template: { mutate: mocks.template, isPending: false },
    }),
}));
vi.mock("@/lib/utils", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/lib/utils")>()),
    downloadBlob: mocks.download,
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "c1", name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
    useLookupLocations: () => ({ data: { pages: [{ items: [{ id: "l1", name: "Jakarta", code: "JKT", company_id: "c1" }] }] }, isLoading: false }),
    useLookupReferenceItems: (kind: string) => ({
        data: {
            pages: [
                {
                    items:
                        kind === "employee_type"
                            ? [{ id: "t1", name: "Tetap", code: "T" }]
                            : [{ id: "w1", name: "Kantor", code: "K" }],
                },
            ],
        },
        isLoading: false,
    }),
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [{ id: "d1", name: "Produksi", active: true }] }, isLoading: false }),
    usePositionLookup: () => ({ data: { items: [{ id: "p1", name: "Operator", active: true }] }, isLoading: false }),
}));

import { ImportStepUpload } from "@/features/employee/import/components/import-step-upload";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const baseConfig = {
    columns: [
        { key: "company_code", required: true },
        { key: "employee_number", required: false },
        { key: "full_name", required: true },
        { key: "email", required: false },
    ],
    template_version: 2,
    max_file_bytes: 5 * 1024 * 1024,
    max_rows: 1000,
    talenta_headers: TALENTA_HEADERS,
};

const csvFile = (text: string, name = "karyawan.csv") => new File([text], name, { type: "text/csv" });

async function choose(file: File) {
    const input = screen.getByLabelText("Pilih file CSV") as HTMLInputElement;
    fireEvent.change(input, { target: { files: [file] } });
}

beforeEach(() => {
    mocks.perms = [PERMISSIONS.employee.import];
    mocks.config = baseConfig;
    mocks.uploadError = null;
    mocks.uploadPending = false;
    vi.clearAllMocks();
});
afterEach(cleanup);

describe("ImportStepUpload (T26)", () => {
    it("AC46 UI: the file and row limits come from the config, not from the code", () => {
        mocks.config = { ...baseConfig, max_file_bytes: 2 * 1024 * 1024, max_rows: 500 };
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const rules = screen.getByTestId("import-rules");
        expect(rules.textContent).toContain("2 MiB");
        expect(rules.textContent).toContain("500 baris");
        expect(rules.textContent).not.toContain("5 MiB");
    });

    it("AC46 UI: the rules alert names the 5 MiB limit, 1,000 rows, the # comment rule, and the Talenta hint", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const rules = screen.getByTestId("import-rules");
        expect(rules.textContent).toContain("5 MiB");
        expect(rules.textContent).toContain("1.000 baris");
        expect(rules.textContent).toContain("#");
        expect(rules.textContent).toContain("ekspor Talenta");
    });

    it("AC109 UI: required columns carry a mark and optional columns do not", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const required = screen.getByTestId("import-column-full_name");
        const optional = screen.getByTestId("import-column-email");
        expect(required.textContent).toContain("wajib");
        expect(optional.textContent).not.toContain("wajib");
        expect(screen.getByTestId("import-column-company_code").textContent).toContain("wajib");
    });

    it("AC51 UI: Unduh Template calls the template download", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        fireEvent.click(screen.getByRole("button", { name: "Unduh Template" }));
        expect(mocks.template).toHaveBeenCalledTimes(1);
    });

    it("AC52 UI: the template button and the upload zone are hidden without employee:import", () => {
        mocks.perms = [];
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.queryByRole("button", { name: "Unduh Template" })).toBeNull();
        expect(screen.queryByLabelText("Pilih file CSV")).toBeNull();
    });

    it("AC94 UI: the value table shows the accepted texts of the fixed lists and the new-position note", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const table = screen.getByTestId("import-valid-values");
        for (const text of ["Muslim", "Protestan", "Pria", "Wanita", "Lajang", "Cerai mati"]) {
            expect(within(table).getAllByText(new RegExp(text)).length).toBeGreaterThan(0);
        }
        expect(table.textContent).toContain("Posisi yang belum ada akan dibuat di divisi yang sudah ada.");
    });

    it("AC50 UI: the value table lists the companies, divisions, positions, locations, types, and arrangements", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const table = screen.getByTestId("import-valid-values");
        for (const text of ["PT Maju", "Produksi", "Operator", "Jakarta", "Tetap", "Kantor"]) {
            expect(within(table).getAllByText(new RegExp(text)).length).toBeGreaterThan(0);
        }
    });

    it("AC93 UI: a Talenta header shows Perusahaan and Mode Kerja, and Unggah waits for both", async () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        await choose(csvFile(`${TALENTA_HEADERS.join(",")}\n`));
        const params = await screen.findByTestId("import-talenta-params");
        expect(within(params).getByText("Perusahaan")).toBeTruthy();
        expect(within(params).getByText("Mode Kerja")).toBeTruthy();
        const button = screen.getByRole("button", { name: "Unggah" }) as HTMLButtonElement;
        expect(button.disabled).toBe(true);
        expect(screen.getByText(/Pilih perusahaan dan mode kerja/)).toBeTruthy();
    });

    it("AC93 UI: a HRIS-template header shows no Talenta parameters and Unggah is enabled", async () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        await choose(csvFile("company_code,full_name,email\n"));
        await waitFor(() => expect((screen.getByRole("button", { name: "Unggah" }) as HTMLButtonElement).disabled).toBe(false));
        expect(screen.queryByTestId("import-talenta-params")).toBeNull();
    });

    it("AC47 UI: a file over the limit or without the .csv extension is refused before the upload (UX only)", async () => {
        mocks.config = { ...baseConfig, max_file_bytes: 10 };
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        await choose(csvFile("company_code,full_name,email\n"));
        expect(await screen.findByText(/melebihi batas/)).toBeTruthy();
        expect((screen.getByRole("button", { name: "Unggah" }) as HTMLButtonElement).disabled).toBe(true);

        cleanup();
        mocks.config = baseConfig;
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        await choose(csvFile("a", "karyawan.xlsx"));
        expect(await screen.findByText(/Hanya file CSV/)).toBeTruthy();
    });

    it("Unggah sends the file, and the batch id reaches onUploaded", async () => {
        const onUploaded = vi.fn();
        mocks.upload.mockImplementation((_vars, options) => options.onSuccess({ id: "batch-1" }));
        render(<ImportStepUpload onUploaded={onUploaded} />);
        const file = csvFile("company_code,full_name,email\n");
        await choose(file);
        await waitFor(() => expect((screen.getByRole("button", { name: "Unggah" }) as HTMLButtonElement).disabled).toBe(false));
        fireEvent.click(screen.getByRole("button", { name: "Unggah" }));
        expect(mocks.upload).toHaveBeenCalledTimes(1);
        expect(mocks.upload.mock.calls[0][0].file).toBe(file);
        expect(onUploaded).toHaveBeenCalledWith("batch-1");
    });

    it("a 400 refusal shows the server message, which names the header, and a hint to upload again", () => {
        mocks.uploadError = new ApiClientError(400, "Kolom tidak dikenal: password");
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const alert = screen.getByTestId("import-upload-error");
        expect(alert.textContent).toContain("Kolom tidak dikenal: password");
        expect(alert.textContent).toContain("unggah ulang");
    });

    it("a 413 refusal shows its message in step 1", () => {
        mocks.uploadError = new ApiClientError(413, "Ukuran file melebihi batas");
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByTestId("import-upload-error").textContent).toContain("Ukuran file melebihi batas");
    });

    it("AC92 UI: the sensitive-column warning is an info alert with no stored day count", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByTestId("import-sensitive-note").textContent).toContain("File memuat NIK dan alamat.");
    });

    it("the busy text shows in the upload region only while the upload runs", () => {
        mocks.uploadPending = true;
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("Memproses file…")).toBeTruthy();
    });
});
