/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ImportProgress } from "@/components/import/import-progress";
import type { ImportRunResultDTO, ImportRunStatusDTO } from "@/lib/contract-types";

afterEach(cleanup);

const result = (extra: Partial<ImportRunResultDTO> = {}): ImportRunResultDTO => ({
    created: 90,
    updated: 10,
    skipped: 2,
    failed: 0,
    issues: [],
    issues_total: 0,
    ...extra,
});

const status = (extra: Partial<ImportRunStatusDTO> = {}): ImportRunStatusDTO => ({
    import_id: "11111111-1111-4111-8111-111111111111",
    state: "active",
    progress: 54,
    total_rows: 100,
    failed_code: null,
    result: null,
    ...extra,
});

const base = { isError: false, onRetryStatus: () => undefined };

describe("ImportProgress: states (AC15)", () => {
    it("shows an indeterminate loader before the first status answer", () => {
        render(<ImportProgress status={null} {...base} />);
        const bar = screen.getByRole("progressbar");
        expect(bar.getAttribute("aria-valuenow")).toBeNull();
        expect(screen.getByText("Menunggu status impor…")).toBeTruthy();
    });

    it("queued: waiting text and a 0% bar", () => {
        render(<ImportProgress status={status({ state: "queued", progress: 0 })} {...base} />);
        expect(screen.getByText("Impor menunggu giliran.")).toBeTruthy();
        expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("0");
        expect(screen.getByText("0%")).toBeTruthy();
    });

    it("active: running text, percent, and the total rows", () => {
        render(<ImportProgress status={status()} {...base} />);
        expect(screen.getByText("Impor sedang berjalan.")).toBeTruthy();
        expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("54");
        expect(screen.getByText("54%")).toBeTruthy();
        expect(screen.getByText("Memproses 100 baris.")).toBeTruthy();
    });

    // s13-F1, s16-F1 (BR12, AC25): the percent counts chunks, not rows, so the screen never derives a row count from it.
    // 20 rows in groups of 10, 4, and 6: after the first group the status says 33 percent, and 33 percent of 20 is not 10.
    it.each([
        [33, 20],
        [50, 101],
    ])("active at %i percent of %i rows: no derived count of rows done", (progress, total) => {
        render(<ImportProgress status={status({ progress, total_rows: total })} {...base} />);
        expect(screen.getByText(`${progress}%`)).toBeTruthy();
        expect(screen.getByText(`Memproses ${total} baris.`)).toBeTruthy();
        expect(screen.queryByText(/Diproses/)).toBeNull();
    });

    it("puts the state text in a polite live region (AC15)", () => {
        render(<ImportProgress status={status()} {...base} />);
        const live = screen.getByText("Impor sedang berjalan.").closest("[aria-live]");
        expect(live?.getAttribute("aria-live")).toBe("polite");
    });

    it("completed: counters in a description list", () => {
        render(<ImportProgress status={status({ state: "completed", progress: 100, result: result() })} {...base} />);
        expect(screen.getByText("Impor selesai.")).toBeTruthy();
        const terms = Array.from(document.querySelectorAll("dt")).map((node) => node.textContent);
        const values = Array.from(document.querySelectorAll("dd")).map((node) => node.textContent);
        expect(terms).toEqual(["Dibuat", "Diubah", "Dilewati", "Gagal"]);
        expect(values).toEqual(["90", "10", "2", "0"]);
        expect(screen.queryByRole("progressbar")).toBeNull();
    });

    it("completed: lists the issues of the result with the messages and the module extras", () => {
        render(
            <ImportProgress
                status={status({
                    state: "completed",
                    progress: 100,
                    result: result({
                        issues: [{ row_number: 3, column: "NAMA", code: "DUPLICATE", severity: "WARNING" }],
                        issues_total: 1,
                    }),
                })}
                messages={{ DUPLICATE: "Baris ganda dilewati." }}
                renderResult={() => <p>Ekstra modul</p>}
                {...base}
            />,
        );
        expect(screen.getByText("1 masalah")).toBeTruthy();
        expect(screen.getByText("Baris ganda dilewati.")).toBeTruthy();
        expect(screen.getByText("Ekstra modul")).toBeTruthy();
    });

    it("failed with INVALID_PAYLOAD: the title, the cause text, and the note about saved rows", () => {
        render(<ImportProgress status={status({ state: "failed", failed_code: "INVALID_PAYLOAD" })} {...base} />);
        expect(screen.getByText("Impor tidak dapat diselesaikan.")).toBeTruthy();
        expect(screen.getByText("Data impor tidak valid. Unggah ulang berkas.")).toBeTruthy();
        expect(screen.getByText("Sebagian baris mungkin sudah tersimpan.")).toBeTruthy();
    });

    it.each(["INTERNAL", null, "SOMETHING_NEW"])("failed with %s: the system text", (code) => {
        render(<ImportProgress status={status({ state: "failed", failed_code: code })} {...base} />);
        expect(
            screen.getByText("Terjadi gangguan pada sistem. Coba lagi. Jika tetap gagal, hubungi administrator."),
        ).toBeTruthy();
    });

    it("status error: an alert and 'Periksa Status' that calls onRetryStatus", () => {
        const onRetryStatus = vi.fn();
        render(<ImportProgress status={status()} isError onRetryStatus={onRetryStatus} />);
        const alert = screen.getByRole("alert");
        expect(within(alert).getByText(/Status impor tidak dapat dimuat\./)).toBeTruthy();
        fireEvent.click(within(alert).getByRole("button", { name: "Periksa Status" }));
        expect(onRetryStatus).toHaveBeenCalledTimes(1);
    });

    it("status error before any answer still shows the alert", () => {
        render(<ImportProgress status={null} isError onRetryStatus={() => undefined} />);
        expect(screen.getByRole("alert")).toBeTruthy();
    });

    it("has no control of its own besides the retry button", () => {
        render(<ImportProgress status={status({ state: "completed", progress: 100, result: result() })} {...base} />);
        expect(screen.queryByRole("button")).toBeNull();
    });
});
