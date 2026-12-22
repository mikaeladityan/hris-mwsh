/** @vitest-environment jsdom */
// T37: the CSV side panel (calendar/ui.md → CSV panel; C-AC49, C-AC64). The real panel, form frame, and schema; fakes only
// for the upload hook and the router blocker.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({ upload: vi.fn(), onClose: vi.fn() }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle", proceed: undefined, reset: undefined }),
}));
vi.mock("@/features/calendar/use.calendar", () => ({
    useActionSourceCsv: () => ({ upload: { mutateAsync: mocks.upload, isPending: false } }),
}));

import { CsvPanel } from "@/features/calendar/components/csv-panel";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const CSV = "date,kind,name\n2027-01-01,NATIONAL_HOLIDAY,Tahun Baru\n";

async function pick(text: string, name = "skb.csv") {
    const input = screen.getByLabelText("Berkas CSV") as HTMLInputElement;
    fireEvent.change(input, { target: { files: [new File([text], name, { type: "text/csv" })] } });
    await screen.findByText(name);
}

const submit = () => fireEvent.click(screen.getByRole("button", { name: "Unggah" }));

beforeEach(() => {
    mocks.upload.mockReset();
    render(<CsvPanel open onClose={mocks.onClose} />);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("CsvPanel", () => {
    it("C-AC49 sends the text of the chosen file and closes after a 201", async () => {
        mocks.upload.mockResolvedValue({ run_id: "r1", status: "SUCCEEDED", rows_fetched: 1, requests_created: 2, skipped_overrides: 0, skipped_past: 0 });
        await pick(CSV);
        submit();
        await waitFor(() => expect(mocks.upload).toHaveBeenCalledTimes(1));
        expect(mocks.upload.mock.calls[0][0]).toBe(CSV);
        await waitFor(() => expect(mocks.onClose).toHaveBeenCalledTimes(1));
    });

    it("C-AC49 lists the line numbers of a 422 and stays open", async () => {
        mocks.upload.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: { errors: [{ line: 3, code: "INVALID_DATE" }, { line: 5, code: "UNKNOWN_KIND" }] } }),
        );
        await pick(CSV);
        submit();
        expect(await screen.findByText("Baris 3: INVALID_DATE")).toBeTruthy();
        expect(screen.getByText("Baris 5: UNKNOWN_KIND")).toBeTruthy();
        expect(screen.getByText("Berkas ditolak. Tidak ada data yang disimpan.")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });

    it("C-AC49 shows the message of a 422 that has no line list", async () => {
        mocks.upload.mockRejectedValue(new ApiClientError(422, "Kolom date wajib ada", { code: "VALIDATION_ERROR" }));
        await pick(CSV);
        submit();
        expect(await screen.findByText("Kolom date wajib ada")).toBeTruthy();
    });

    it("C-AC49 shows the size message for a 413 from the server", async () => {
        mocks.upload.mockRejectedValue(new ApiClientError(413, "Ukuran file terlalu besar", { code: "PAYLOAD_TOO_LARGE" }));
        await pick(CSV);
        submit();
        expect(await screen.findByText("Berkas CSV maksimal 64 KB.")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });

    it("C-AC49 shows an alert for 409 SYNC_RUNNING", async () => {
        mocks.upload.mockRejectedValue(new ApiClientError(409, "Run aktif", { code: "SYNC_RUNNING" }));
        await pick(CSV);
        submit();
        expect(await screen.findByText("Sinkronisasi sedang berjalan. Unggah lagi setelah selesai.")).toBeTruthy();
    });

    it("C-AC49 refuses a file over 64 KB in the browser, before any request", async () => {
        await pick("a".repeat(65_537), "besar.csv");
        submit();
        // The field error comes from the shared form schema (no period); the 413 message above comes from the labels.
        expect(await screen.findByText("Berkas CSV maksimal 64 KB")).toBeTruthy();
        expect(mocks.upload).not.toHaveBeenCalled();
    });

    it("C-AC49 refuses an empty file and a missing file, before any request", async () => {
        submit();
        expect(await screen.findByText("Berkas CSV kosong")).toBeTruthy();
        await pick("   ", "kosong.csv");
        submit();
        await waitFor(() => expect(screen.getByText("Berkas CSV kosong")).toBeTruthy());
        expect(mocks.upload).not.toHaveBeenCalled();
    });
});
