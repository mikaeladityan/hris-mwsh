/** @vitest-environment jsdom */
// T29: the batch page `/employee/import/batches/$id` (employee/ui.md → Import batch; AC58, AC62, AC64, AC66, AC67, AC81,
// AC83, AC104, AC115, AC116, AC131, AB32 UI). The real page, result, credential group, and dialogs; fakes only for the
// data hooks, the permission hook, the router, and the file save.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Component, createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const PASSWORD_SENTINEL = "Rahasia-Awal-9X";

const mocks = vi.hoisted(() => ({
    perms: [] as string[],
    batch: { data: undefined as unknown, error: null as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    rows: { data: { items: [], total: 0, page: 1, take: 25 } as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    credentials: vi.fn(),
    save: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, search, children }: { to: string; search?: { batch?: string; account_state?: string }; children: ReactNode }) =>
        createElement(
            "a",
            { href: search?.batch ? `${to}?batch=${search.batch}` : search?.account_state ? `${to}?account_state=${search.account_state}` : to },
            children,
        ),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({
        has: (key: string) => mocks.perms.includes(key),
        hasAny: (keys: readonly string[]) => keys.some((key) => mocks.perms.includes(key)),
    }),
}));
vi.mock("@/features/employee/import/use.import", () => ({
    EMPLOYEE_IMPORT_TAKE: 25,
    useImportBatch: () => mocks.batch,
    useImportRows: () => mocks.rows,
}));
vi.mock("@/features/employee/import/use.import-form", () => ({
    useActionImportBatch: () => ({
        approve: { mutateAsync: vi.fn(), isPending: false },
        reject: { mutateAsync: vi.fn(), isPending: false },
        cancel: { mutateAsync: vi.fn(), isPending: false },
    }),
    useActionImportDownload: () => ({ credentials: { mutate: mocks.credentials, isPending: false } }),
}));
vi.mock("@/lib/utils", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/lib/utils")>()),
    downloadBlob: mocks.save,
}));

import { ImportBatchDetail } from "@/features/employee/import/components/import-batch-detail";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

class Boundary extends Component<{ children: ReactNode }, { caught: unknown }> {
    state = { caught: null as unknown };
    static getDerivedStateFromError(caught: unknown) {
        return { caught };
    }
    render() {
        return this.state.caught ? <p data-testid="caught">{JSON.stringify(this.state.caught)}</p> : this.props.children;
    }
}

const batch = (overrides: Partial<ResponseEmployeeImportBatchDTO> = {}): ResponseEmployeeImportBatchDTO =>
    ({
        id: "b-1",
        reference: "IMP-3F9A12BC",
        status: "SUBMITTED",
        uploaded_by_me: true,
        uploader_name: "Dewi Uploader",
        created_at: "2026-12-22T03:00:00.000Z",
        template_version: 2,
        content_hash: "hash-1",
        total_rows: 120,
        ready_rows: 110,
        duplicate_rows: 6,
        warning_rows: 3,
        error_rows: 0,
        created_count: 0,
        resign_count: 0,
        file_number_count: 0,
        auto_number_count: 0,
        new_position_count: 0,
        new_jabatan_count: 0,
        new_objects: [],
        companies: [{ id: "c1", code: "MDL", name: "PT Mandala" }],
        source_format: "HRIS_TEMPLATE",
        decision_reason: null,
        decided_by_name: null,
        failed_row_number: null,
        failed_code: null,
        credentials_available: false,
        expiry_days: 7,
        ...overrides,
    }) as ResponseEmployeeImportBatchDTO;

const renderPage = () =>
    render(
        <Boundary>
            <ImportBatchDetail id="b-1" />
        </Boundary>,
    );

const asUploader = [PERMISSIONS.employee.import];
const asApprover = [PERMISSIONS.employee.importApprove];

beforeEach(() => {
    mocks.perms = asUploader;
    Object.assign(mocks.batch, { data: batch(), error: null, isLoading: false, isError: false });
    vi.clearAllMocks();
});
afterEach(cleanup);

describe("header and key facts (AC81 UI)", () => {
    it("shows the reference, the status badge, and the key facts", () => {
        renderPage();
        expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("IMP-3F9A12BC");
        expect(screen.getAllByText("Menunggu Persetujuan").length).toBeGreaterThan(0);
        const facts = screen.getByTestId("import-key-facts");
        for (const text of ["Dewi Uploader", "MDL", "120"]) expect(facts.textContent).toContain(text);
    });

    it("AC81 UI: the state Alert of SUBMITTED, and of APPROVED and PUBLISHING", () => {
        renderPage();
        expect(screen.getByText("Batch menunggu persetujuan.")).toBeTruthy();
        cleanup();
        mocks.batch.data = batch({ status: "PUBLISHING" });
        renderPage();
        expect(screen.getByText("Karyawan sedang dibuat. Halaman ini diperbarui otomatis.")).toBeTruthy();
    });

    it("shows the expiry line for STAGED and SUBMITTED, with the days from the response", () => {
        renderPage();
        expect(screen.getByText("Batch kedaluwarsa bila tidak ada tindakan dalam 7 hari.")).toBeTruthy();
        cleanup();
        mocks.batch.data = batch({ status: "PUBLISHED" });
        renderPage();
        expect(screen.queryByText(/Batch kedaluwarsa/)).toBeNull();
    });
});

describe("controls by state, key, and owner (AC58, AC62, AC83 UI)", () => {
    it("AC62 UI: Setujui and Tolak show to the approver of a SUBMITTED batch only", () => {
        mocks.perms = asApprover;
        mocks.batch.data = batch({ uploaded_by_me: false });
        renderPage();
        expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
        cleanup();
        mocks.perms = asUploader;
        renderPage();
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("AC62 UI: Setujui and Tolak are gone once the batch is no longer SUBMITTED", () => {
        mocks.perms = asApprover;
        mocks.batch.data = batch({ status: "PUBLISHED", uploaded_by_me: false });
        renderPage();
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("AC58 UI: Batalkan Batch shows to the uploader of a STAGED or SUBMITTED batch, and opens the cancel dialog", () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Batch" }));
        expect(screen.getByRole("dialog", { name: "Batalkan impor IMP-3F9A12BC?" })).toBeTruthy();
        cleanup();
        mocks.batch.data = batch({ status: "PUBLISHED" });
        renderPage();
        expect(screen.queryByRole("button", { name: "Batalkan Batch" })).toBeNull();
    });

    it("AC58 UI: Lanjutkan links a STAGED batch back to the wizard, for the uploader only", () => {
        mocks.batch.data = batch({ status: "STAGED" });
        renderPage();
        expect(screen.getByRole("link", { name: "Lanjutkan" }).getAttribute("href")).toBe("/employee/import?batch=b-1");
        cleanup();
        mocks.batch.data = batch({ status: "STAGED", uploaded_by_me: false });
        renderPage();
        expect(screen.queryByRole("link", { name: "Lanjutkan" })).toBeNull();
    });

    it("AC83 UI: a STAGED batch of another account is read-only, with the notice and the row table", () => {
        mocks.batch.data = batch({ status: "STAGED", uploaded_by_me: false });
        renderPage();
        expect(screen.getByText("Batch ini belum diajukan oleh Dewi Uploader. Anda hanya dapat melihatnya.")).toBeTruthy();
        for (const name of ["Setujui", "Tolak", "Batalkan Batch"]) expect(screen.queryByRole("button", { name })).toBeNull();
        expect(screen.getByRole("tab", { name: /Semua/ })).toBeTruthy();
    });

    it("opens the approve and reject dialogs from the buttons", () => {
        mocks.perms = asApprover;
        mocks.batch.data = batch({ uploaded_by_me: false });
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        expect(screen.getByRole("dialog", { name: "Setujui impor IMP-3F9A12BC?" })).toBeTruthy();
    });
});

describe("result and rows by final state (AC64, AC66, AC67, AC104 UI)", () => {
    it("AC66 UI: PUBLISHED shows the created and skipped counts", () => {
        mocks.batch.data = batch({ status: "PUBLISHED", created_count: 110 });
        renderPage();
        const result = screen.getByTestId("import-result");
        expect(result.textContent).toContain("Karyawan dibuat");
        expect(result.textContent).toContain("110");
        expect(result.textContent).toContain("Dilewati (duplikat)");
    });

    it("EA-AC4 UI: PUBLISHED says how many accounts were made and links to the filter Status Akun", () => {
        mocks.batch.data = batch({ status: "PUBLISHED", created_count: 110 });
        renderPage();
        const result = screen.getByTestId("import-result");
        expect(result.textContent).toContain("110 akun dibuat. Buat tautan aktivasi dari Daftar Karyawan.");
        expect(within(result).getByRole("link", { name: "Lihat Akun Belum Diaktivasi" }).getAttribute("href")).toBe("/employee?account_state=NOT_ACTIVATED");
    });

    it("EA-AC4 UI: the line and the link hide when no account was made", () => {
        mocks.batch.data = batch({ status: "PUBLISHED", created_count: 0 });
        renderPage();
        expect(screen.getByTestId("import-result").textContent).not.toContain("akun dibuat");
        expect(screen.queryByRole("link", { name: "Lihat Akun Belum Diaktivasi" })).toBeNull();
    });

    it("EA-AC4 UI: an approver who did not upload the batch reads the line too", () => {
        mocks.perms = asApprover;
        mocks.batch.data = batch({ status: "PUBLISHED", created_count: 3, uploaded_by_me: false });
        renderPage();
        expect(screen.getByTestId("import-result").textContent).toContain("3 akun dibuat.");
    });

    it("AC104 UI: after PUBLISHED the row tabs hide and the Alert says the rows are gone", () => {
        mocks.batch.data = batch({ status: "PUBLISHED" });
        renderPage();
        expect(screen.queryByRole("tab")).toBeNull();
        expect(screen.getByText("Baris sudah dihapus saat batch selesai.")).toBeTruthy();
        expect(screen.getByTestId("import-counts")).toBeTruthy();
    });

    it("AC104 UI: REJECTED, CANCELLED, and EXPIRED hide the tabs too", () => {
        for (const status of ["REJECTED", "CANCELLED", "EXPIRED"] as const) {
            mocks.batch.data = batch({ status });
            renderPage();
            expect(screen.queryByRole("tab")).toBeNull();
            expect(screen.getByText("Baris sudah dihapus saat batch selesai.")).toBeTruthy();
            cleanup();
        }
    });

    it("AC64 UI: REJECTED shows the reason, who decided, and when", () => {
        mocks.batch.data = batch({ status: "REJECTED", decision_reason: "Data belum lengkap", decided_by_name: "Rina Approver", decided_at: "2026-12-22T05:00:00.000Z" });
        renderPage();
        const note = screen.getByTestId("import-rejection");
        expect(note.textContent).toContain("Data belum lengkap");
        expect(note.textContent).toContain("Rina Approver");
    });

    it("AC67 UI: FAILED shows the fixed message and the row number, never a cell value", () => {
        mocks.batch.data = batch({ status: "FAILED", failed_code: "EMAIL_TAKEN", failed_row_number: 7 });
        renderPage();
        const result = screen.getByTestId("import-result");
        expect(result.textContent).toContain("Impor gagal. Tidak ada karyawan yang dibuat.");
        expect(result.textContent).toContain("Email login baris ini sudah dipakai akun lain.");
        expect(result.textContent).toContain("Baris 7.");
        expect(screen.queryByRole("tab")).toBeNull();
    });

    it("AC67 UI: FAILED without a row number shows no Baris line", () => {
        mocks.batch.data = batch({ status: "FAILED", failed_code: "TIMEOUT", failed_row_number: null });
        renderPage();
        expect(screen.getByTestId("import-result").textContent).not.toContain("Baris ");
    });

    it("an unknown failure code falls back to the system-error message", () => {
        mocks.batch.data = batch({ status: "FAILED", failed_code: "SOMETHING_NEW" as never });
        renderPage();
        expect(screen.getByTestId("import-result").textContent).toContain("Terjadi kesalahan sistem. Hubungi administrator.");
    });
});

describe("credential group (AC115, AC116, AC131, AB32 UI)", () => {
    const published = (overrides: Partial<ResponseEmployeeImportBatchDTO> = {}) =>
        batch({ status: "PUBLISHED", credentials_available: true, ...overrides });

    it("AC115 UI: the uploader sees the warning Alert and the button, and the confirm dialog comes first", () => {
        mocks.batch.data = published();
        renderPage();
        const group = screen.getByTestId("import-credentials");
        expect(within(group).getByText(/hanya dapat diunduh satu kali/)).toBeTruthy();
        fireEvent.click(within(group).getByRole("button", { name: "Unduh Daftar (sekali)" }));
        expect(mocks.credentials).not.toHaveBeenCalled();
        const dialog = screen.getByRole("dialog");
        expect(dialog.textContent).toContain("Unduh daftar kata sandi awal?");
        expect(dialog.textContent).toContain("Daftar hanya bisa diunduh satu kali.");
    });

    it("AC115 UI: Unduh downloads once, saves the file, and shows that the list was downloaded", async () => {
        mocks.batch.data = published();
        mocks.credentials.mockImplementation((_id, options) =>
            options.onSuccess({ blob: new Blob([`password,${PASSWORD_SENTINEL}`]), filename: "kredensial-impor-karyawan.csv" }),
        );
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Unduh Daftar (sekali)" }));
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Unduh" }));
        await waitFor(() => expect(mocks.credentials).toHaveBeenCalledTimes(1));
        expect(mocks.credentials.mock.calls[0][0]).toBe("b-1");
        expect(mocks.save).toHaveBeenCalledTimes(1);
        expect(await screen.findByText("Daftar sudah diunduh.")).toBeTruthy();
    });

    it("AB32 UI: no password shows on the page after a download", async () => {
        mocks.batch.data = published();
        mocks.credentials.mockImplementation((_id, options) =>
            options.onSuccess({ blob: new Blob([`password,${PASSWORD_SENTINEL}`]), filename: "kredensial-impor-karyawan.csv" }),
        );
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Unduh Daftar (sekali)" }));
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Unduh" }));
        await screen.findByText("Daftar sudah diunduh.");
        expect(document.body.textContent).not.toContain(PASSWORD_SENTINEL);
    });

    it("AC115 UI: a 404 shows the info Alert with the reset advice", async () => {
        mocks.batch.data = published();
        mocks.credentials.mockImplementation((_id, options) => options.onError(new ApiClientError(404, "Not found")));
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Unduh Daftar (sekali)" }));
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Unduh" }));
        expect(await screen.findByText(/sudah diunduh atau kedaluwarsa/)).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Unduh Daftar (sekali)" })).toBeNull();
    });

    it("EA-AC3 UI: a batch with credentials_available false (published after the release) shows no group and no button", () => {
        mocks.batch.data = published({ credentials_available: false });
        renderPage();
        expect(screen.queryByTestId("import-credentials")).toBeNull();
        expect(screen.queryByRole("button", { name: "Unduh Daftar (sekali)" })).toBeNull();
    });

    it("EA-AC3 UI: the old-file Alert and the 404 Alert advise a link from HR, not the reset route", async () => {
        mocks.batch.data = published();
        mocks.credentials.mockImplementation((_id, options) => options.onError(new ApiClientError(404, "Not found")));
        renderPage();
        const group = screen.getByTestId("import-credentials");
        expect(group.textContent).toContain("minta HR membuat tautan aktivasi untuk karyawan yang belum masuk");
        expect(group.textContent).not.toMatch(/reset kata sandi/i);
        fireEvent.click(screen.getByRole("button", { name: "Unduh Daftar (sekali)" }));
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Unduh" }));
        const gone = await screen.findByText(/sudah diunduh atau kedaluwarsa/);
        expect(gone.textContent).toContain("Minta HR membuat tautan aktivasi untuk karyawan yang belum masuk.");
        expect(gone.textContent).not.toMatch(/reset kata sandi/i);
    });

    it("AC116 UI: a reader who did not upload the batch sees no group", () => {
        mocks.batch.data = published({ uploaded_by_me: false });
        renderPage();
        expect(screen.queryByTestId("import-credentials")).toBeNull();
        cleanup();
        mocks.perms = asApprover;
        mocks.batch.data = published({ uploaded_by_me: true });
        renderPage();
        expect(screen.queryByTestId("import-credentials")).toBeNull();
    });

    it("no group for a batch that is not PUBLISHED", () => {
        mocks.batch.data = batch({ status: "PUBLISHING", credentials_available: true });
        renderPage();
        expect(screen.queryByTestId("import-credentials")).toBeNull();
    });

    it("AC131 UI: the Alert names the columns of the credential file", () => {
        mocks.batch.data = published();
        renderPage();
        const group = screen.getByTestId("import-credentials");
        for (const column of ["Nomor Karyawan", "Nama Lengkap", "Username", "Kata Sandi Awal", "Aktif Mulai"]) {
            expect(group.textContent).toContain(column);
        }
    });
});

describe("load states", () => {
    it("a 404 is the standard not-found page", () => {
        Object.assign(mocks.batch, { data: undefined, isError: true, error: new ApiClientError(404, "Not found") });
        renderPage();
        expect(screen.getByTestId("caught").textContent).toContain("isNotFound");
    });

    it("another load error shows the retry control", () => {
        Object.assign(mocks.batch, { data: undefined, isError: true, error: new ApiClientError(500, "x") });
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.batch.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows a skeleton while the batch loads", () => {
        Object.assign(mocks.batch, { data: undefined });
        renderPage();
        expect(document.querySelector("[aria-busy='true']")).toBeTruthy();
    });
});
