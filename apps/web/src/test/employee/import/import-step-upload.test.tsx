/** @vitest-environment jsdom */
// Import wizard step 1 Unggah (employee/ui.md → Import wizard, platform adoption; AC46, AC51, AC52, AC93, AC94, AC109 UI,
// and for the adoption AC141, AC142, AC146 UI). The real step, the real `CsvUploadPanel`, and the real value table;
// fakes only for the hooks of the data layer and the lookups. A changed test names its row in its title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { IMPORT_FILE_ERROR_MESSAGES } from "@/components/import/import-error-messages";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";

const TALENTA_HEADERS = ["Employee ID", "Full Name", "Organization", "Job Position", "Join Date"];

const mocks = vi.hoisted(() => ({
    perms: [] as string[],
    config: undefined as unknown,
    configLoading: false,
    configError: false,
    upload: vi.fn(),
    /** The error that the hook holds at the first render (a failure that an earlier upload left). */
    uploadError: null as unknown,
    uploadPending: false,
    uploadReset: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({
        has: (key: string) => mocks.perms.includes(key),
        hasAny: (keys: readonly string[]) => keys.some((key) => mocks.perms.includes(key)),
    }),
}));
// The real component renders a router Link; the text and the retry are what this screen owns.
vi.mock("@/components/table-load-error", () => ({
    TableLoadError: ({ object, onRetry }: { object: string; onRetry: () => void }) => (
        <div>
            <p>Gagal Memuat Data</p>
            <p>{object}</p>
            <button type="button" onClick={onRetry}>
                Coba Lagi
            </button>
        </div>
    ),
}));
vi.mock("@/features/employee/import/use.import", () => ({
    useImportConfig: () => ({ data: mocks.config, isLoading: mocks.configLoading, isError: mocks.configError, refetch: mocks.refetch }),
}));
// The real `importErrorMessage` runs, so the screen text comes from the shared map (AC141). The service is never called.
vi.mock("@/features/employee/import/import.service", () => ({ upload: vi.fn() }));
// The fake hook keeps the error in state like the real mutation: `mutate` runs `mocks.upload`, which may call `onError` or
// `onSuccess`, and `reset` clears the error. A new file choice therefore clears an old error, as in production.
vi.mock("@/features/employee/import/use.import-form", async (importOriginal) => {
    const { useState } = await import("react");
    return {
        ...(await importOriginal<typeof import("@/features/employee/import/use.import-form")>()),
        useFormImportUpload: () => {
            const [error, setError] = useState<unknown>(mocks.uploadError);
            return {
                upload: {
                    mutate: (vars: unknown, options?: { onSuccess?: (batch: unknown) => void; onError?: (error: unknown) => void }) =>
                        mocks.upload(vars, {
                            onSuccess: (batch: unknown) => {
                                setError(null);
                                options?.onSuccess?.(batch);
                            },
                            onError: (failure: unknown) => {
                                setError(failure);
                                options?.onError?.(failure);
                            },
                        }),
                    error,
                    isPending: mocks.uploadPending,
                    reset: () => {
                        mocks.uploadReset();
                        setError(null);
                    },
                },
            };
        },
    };
});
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

function choose(file: File) {
    const input = screen.getByLabelText("Pilih berkas CSV") as HTMLInputElement;
    fireEvent.change(input, { target: { files: [file] } });
}

const uploadButton = () => screen.getByRole("button", { name: "Unggah Berkas" }) as HTMLButtonElement;

/** Opens the select of a Talenta field and picks an option. A select stays disabled while its lookup loads. */
async function pickTalenta(label: RegExp, option: string) {
    const trigger = screen.getByRole("combobox", { name: label }) as HTMLButtonElement;
    await waitFor(() => expect(trigger.disabled).toBe(false));
    fireEvent.click(trigger);
    fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
}

beforeEach(() => {
    mocks.perms = [PERMISSIONS.employee.import];
    mocks.config = baseConfig;
    mocks.configLoading = false;
    mocks.configError = false;
    mocks.uploadError = null;
    mocks.uploadPending = false;
    vi.clearAllMocks();
    // `clearAllMocks` keeps an implementation from an earlier test.
    mocks.upload.mockReset();
});
afterEach(cleanup);

describe("ImportStepUpload: the column list and the notes", () => {
    it("AC46 UI: the rules of the panel take the file and row limits and the required columns from the config", () => {
        mocks.config = { ...baseConfig, max_file_bytes: 2 * 1024 * 1024, max_rows: 500 };
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("Maksimal 2 MB dan 500 baris.")).toBeTruthy();
        expect(screen.getByText("Kolom wajib: company_code, full_name")).toBeTruthy();
        expect(screen.queryByText(/5 MB/)).toBeNull();
    });

    it("AC46 UI: with the default config the panel names 5 MB and 1.000 baris", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("Maksimal 5 MB dan 1.000 baris.")).toBeTruthy();
    });

    it("AC46 UI: the column alert holds the Talenta note and no longer holds the limit line (it moved into the panel)", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const rules = screen.getByTestId("import-rules");
        expect(rules.textContent).toContain("ekspor Talenta");
        expect(rules.textContent).toContain("35 kolom");
        // BR67: the comment-row hint of the old "Aturan file" alert stays.
        expect(rules.textContent).toContain("Baris yang diawali tanda # diabaikan.");
        expect(rules.textContent).not.toContain("Maksimal");
    });

    it("AC109 UI: required columns carry a mark and optional columns do not", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const required = screen.getByTestId("import-column-full_name");
        const optional = screen.getByTestId("import-column-email");
        expect(required.textContent).toContain("wajib");
        expect(optional.textContent).not.toContain("wajib");
        expect(screen.getByTestId("import-column-company_code").textContent).toContain("wajib");
    });

    it("AC92 UI: the sensitive-column warning is an info alert with no stored day count", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByTestId("import-sensitive-note").textContent).toContain("File memuat NIK dan alamat.");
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
});

describe("ImportStepUpload: states and permission", () => {
    it("shows a busy block while the config loads and no panel", () => {
        mocks.config = undefined;
        mocks.configLoading = true;
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByTestId("import-upload-loading")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Unggah Berkas" })).toBeNull();
    });

    it("shows the load error with a retry when the config cannot load, and no panel", () => {
        mocks.config = undefined;
        mocks.configError = true;
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("Gagal Memuat Data")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Unggah Berkas" })).toBeNull();
        expect(mocks.refetch).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.refetch).toHaveBeenCalledTimes(1);
    });

    it("AC52 UI: the template link and the upload zone are hidden without employee:import", () => {
        mocks.perms = [];
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.queryByRole("link", { name: "Unduh Templat CSV" })).toBeNull();
        expect(screen.queryByLabelText("Pilih berkas CSV")).toBeNull();
    });
});

describe("ImportStepUpload: the template link (AC51, AC142)", () => {
    it("AC142 UI: Unduh Templat CSV is a link to the BFF template route with the template file name", () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const link = screen.getByRole("link", { name: "Unduh Templat CSV" });
        expect(link.getAttribute("href")).toBe("/api/files/employee-import-template");
        expect(link.getAttribute("download")).toBe("template-impor-karyawan.csv");
    });
});

describe("ImportStepUpload: the Talenta hint and the upload (AC93, AC146)", () => {
    it("AC146 UI: while the first line is read, the button is disabled with the reading reason", async () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile(`${TALENTA_HEADERS.join(",")}\n`));
        expect(uploadButton().disabled).toBe(true);
        expect(screen.getByText("Membaca baris judul berkas…")).toBeTruthy();
        await screen.findByTestId("import-talenta-params");
        expect(screen.queryByText("Membaca baris judul berkas…")).toBeNull();
    });

    it("AC146 UI: a Talenta file with semicolons and another case shows Perusahaan and Mode Kerja in the panel, above the file chooser", async () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile(`\uFEFF${TALENTA_HEADERS.map((header) => header.toUpperCase()).join(";")}\n`));
        const params = await screen.findByTestId("import-talenta-params");
        expect(within(params).getByText("Perusahaan")).toBeTruthy();
        expect(within(params).getByText("Mode Kerja")).toBeTruthy();
        const zone = screen.getByTestId("csv-drop-zone");
        expect(params.compareDocumentPosition(zone) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    it("AC146 AC93 UI: the button stays disabled with the Talenta reason until both fields are set, then the upload sends both values", async () => {
        const reason = "Pilih perusahaan dan mode kerja untuk file Talenta sebelum mengunggah.";
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const file = csvFile(`${TALENTA_HEADERS.join(",")}\n`);
        choose(file);
        await screen.findByTestId("import-talenta-params");
        expect(uploadButton().disabled).toBe(true);
        expect(screen.getByText(reason)).toBeTruthy();

        await pickTalenta(/Perusahaan/, "MJ - PT Maju");
        expect(uploadButton().disabled).toBe(true);
        expect(screen.getByText(reason)).toBeTruthy();

        await pickTalenta(/Mode Kerja/, "Kantor");
        expect(uploadButton().disabled).toBe(false);
        expect(screen.queryByText(reason)).toBeNull();

        fireEvent.click(uploadButton());
        expect(mocks.upload).toHaveBeenCalledTimes(1);
        expect(mocks.upload.mock.calls[0][0]).toEqual({ file, params: { company_code: "MJ", work_arrangement: "K" } });
    });

    it("AC93 UI: a HRIS-template header shows no Talenta fields and the button is enabled after the reading", async () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile("company_code,full_name,email\n"));
        await waitFor(() => expect(uploadButton().disabled).toBe(false));
        expect(screen.queryByTestId("import-talenta-params")).toBeNull();
        expect(screen.queryByText("Membaca baris judul berkas…")).toBeNull();
    });

    it("AC146 UI: onSelect(null) after a refused file clears the Talenta hint", async () => {
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile(`${TALENTA_HEADERS.join(",")}\n`));
        await screen.findByTestId("import-talenta-params");
        choose(csvFile("x", "karyawan.xlsx"));
        expect(screen.queryByTestId("import-talenta-params")).toBeNull();
        expect(screen.getByText("Berkas harus berformat CSV.")).toBeTruthy();
        expect(uploadButton().disabled).toBe(true);
    });

    it("AC47 UI: a file over the limit is refused before the upload by the panel (UX only)", () => {
        mocks.config = { ...baseConfig, max_file_bytes: 10 };
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile("company_code,full_name,email\n"));
        expect(screen.getByText(/Berkas melebihi batas/)).toBeTruthy();
        expect(uploadButton().disabled).toBe(true);
    });

    it("Unggah Berkas sends the file with no Talenta fields for a HRIS file, and the batch id reaches onUploaded", async () => {
        const onUploaded = vi.fn();
        mocks.upload.mockImplementation((_vars, options) => options.onSuccess({ id: "batch-1" }));
        render(<ImportStepUpload onUploaded={onUploaded} />);
        const file = csvFile("company_code,full_name,email\n");
        choose(file);
        await waitFor(() => expect(uploadButton().disabled).toBe(false));
        fireEvent.click(uploadButton());
        expect(mocks.upload).toHaveBeenCalledTimes(1);
        expect(mocks.upload.mock.calls[0][0]).toEqual({ file, params: undefined });
        expect(onUploaded).toHaveBeenCalledWith("batch-1");
    });

    it("the busy text shows on the button while the upload runs", async () => {
        mocks.uploadPending = true;
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile("company_code,full_name,email\n"));
        const busy = screen.getByRole("button", { name: "Memproses…" }) as HTMLButtonElement;
        expect(busy.disabled).toBe(true);
    });
});

describe("ImportStepUpload: the error alert (AC141)", () => {
    it.each(Object.entries(IMPORT_FILE_ERROR_MESSAGES))("AC141 UI: %s shows the fixed Indonesian text, not the English API message", (code, text) => {
        mocks.uploadError = new ApiClientError(code === "IMPORT_FILE_TOO_LARGE" || code === "IMPORT_ROW_LIMIT" ? 413 : 400, "English API message", { code });
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText(text)).toBeTruthy();
        expect(screen.queryByText("English API message")).toBeNull();
    });

    it("AC141 UI: after the user chose and uploaded a file, a 400 IMPORT_HEADER_INVALID shows the fixed text and the file stays chosen", async () => {
        mocks.upload.mockImplementation((_vars, options) => options.onError(new ApiClientError(400, "invalid header", { code: "IMPORT_HEADER_INVALID" })));
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile("company_code,full_name,email\n", "salah.csv"));
        await waitFor(() => expect(uploadButton().disabled).toBe(false));
        fireEvent.click(uploadButton());
        expect(screen.getByText(IMPORT_FILE_ERROR_MESSAGES.IMPORT_HEADER_INVALID)).toBeTruthy();
        expect(screen.getByText("salah.csv")).toBeTruthy();
        expect(uploadButton().disabled).toBe(false);
    });

    it("AC141 AC146 UI: after an upload of a file that the hint missed, a 400 IMPORT_PARAMETERS_REQUIRED shows the Talenta fields and keeps the file", async () => {
        mocks.upload.mockImplementation((_vars, options) => options.onError(new ApiClientError(400, "Parameter wajib", { code: "IMPORT_PARAMETERS_REQUIRED" })));
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        choose(csvFile("company_code,full_name,email\n", "talenta.csv"));
        await waitFor(() => expect(uploadButton().disabled).toBe(false));
        expect(screen.queryByTestId("import-talenta-params")).toBeNull();
        fireEvent.click(uploadButton());
        expect(screen.getByTestId("import-talenta-params")).toBeTruthy();
        expect(screen.getByText("talenta.csv")).toBeTruthy();
        expect(uploadButton().disabled).toBe(true);
        expect(screen.getByText("Pilih perusahaan dan mode kerja untuk file Talenta sebelum mengunggah.")).toBeTruthy();
    });

    it("BR45 BR65 UI: the Talenta fields learned from the API stay after a later 429, the next upload sends the params, and a new file clears them", async () => {
        const failures = [
            new ApiClientError(400, "Parameter wajib", { code: "IMPORT_PARAMETERS_REQUIRED" }),
            new ApiClientError(429, "Too many requests"),
            new ApiClientError(429, "Too many requests"),
        ];
        mocks.upload.mockImplementation((_vars, options) => options.onError(failures.shift()));
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        const file = csvFile("company_code,full_name,email\n", "talenta.csv");
        choose(file);
        await waitFor(() => expect(uploadButton().disabled).toBe(false));
        fireEvent.click(uploadButton());
        await pickTalenta(/Perusahaan/, "MJ - PT Maju");
        await pickTalenta(/Mode Kerja/, "Kantor");
        fireEvent.click(uploadButton());
        // The 429 replaced the error that asked for the fields. The fields and the chosen values stay.
        expect(screen.getByText("Terlalu banyak permintaan impor. Tunggu sebentar, lalu coba lagi.")).toBeTruthy();
        expect(screen.getByTestId("import-talenta-params")).toBeTruthy();
        expect(uploadButton().disabled).toBe(false);
        fireEvent.click(uploadButton());
        expect(mocks.upload).toHaveBeenCalledTimes(3);
        expect(mocks.upload.mock.calls[1][0]).toEqual({ file, params: { company_code: "MJ", work_arrangement: "K" } });
        expect(mocks.upload.mock.calls[2][0]).toEqual({ file, params: { company_code: "MJ", work_arrangement: "K" } });

        choose(csvFile("company_code,full_name,email\n", "hris.csv"));
        await waitFor(() => expect(uploadButton().disabled).toBe(false));
        expect(screen.queryByTestId("import-talenta-params")).toBeNull();
    });

    it("AC93 UI: a 400 IMPORT_PARAMETERS_REQUIRED shows the employee text and the two Talenta fields", () => {
        mocks.uploadError = new ApiClientError(400, "Parameter wajib", { code: "IMPORT_PARAMETERS_REQUIRED" });
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("File ini berformat Talenta. Pilih perusahaan dan mode kerja, lalu unggah lagi.")).toBeTruthy();
        expect(screen.getByTestId("import-talenta-params")).toBeTruthy();
    });

    it("a 429 shows the import rate limit text", () => {
        mocks.uploadError = new ApiClientError(429, "Too many requests");
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("Terlalu banyak permintaan impor. Tunggu sebentar, lalu coba lagi.")).toBeTruthy();
    });

    it("another error keeps the message of the answer", () => {
        mocks.uploadError = new ApiClientError(500, "Server rusak");
        render(<ImportStepUpload onUploaded={vi.fn()} />);
        expect(screen.getByText("Server rusak")).toBeTruthy();
    });
});
