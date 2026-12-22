/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ImportRowErrors } from "@/components/import/import-row-errors";
import type { ImportRowIssueDTO } from "@/lib/contract-types";

afterEach(cleanup);

const issues = (count: number, extra: Partial<ImportRowIssueDTO> = {}): ImportRowIssueDTO[] =>
    Array.from({ length: count }, (_, index) => ({
        row_number: index + 2,
        column: "NAMA",
        code: "REQUIRED",
        severity: "ERROR",
        ...extra,
    }));

const messages = { REQUIRED: "Kolom wajib diisi.", TOO_LONG: "Teks lebih dari {max} karakter." };

const dataRows = () => screen.getAllByRole("row").slice(1);

describe("ImportRowErrors: the table (AC16)", () => {
    it("renders nothing with 0 issues", () => {
        const { container } = render(<ImportRowErrors issues={[]} total={0} messages={messages} />);
        expect(container.firstChild).toBeNull();
    });

    it("shows the four columns with the message, the column label, and the severity", () => {
        render(
            <ImportRowErrors
                issues={[
                    { row_number: 4, column: "NAMA", code: "REQUIRED", severity: "ERROR" },
                    { row_number: 7, column: null, code: "REQUIRED", severity: "WARNING" },
                ]}
                total={2}
                messages={messages}
                columnLabels={{ NAMA: "Nama Lengkap" }}
            />,
        );
        expect(screen.getAllByRole("columnheader").map((cell) => cell.textContent)).toEqual(["Baris", "Kolom", "Pesan", "Tingkat"]);
        const [first, second] = dataRows();
        expect(within(first!).getAllByRole("cell").map((cell) => cell.textContent)).toEqual(["4", "Nama Lengkap", "Kolom wajib diisi.", "Kesalahan"]);
        expect(within(second!).getAllByRole("cell").map((cell) => cell.textContent)).toEqual(["7", "—", "Kolom wajib diisi.", "Peringatan"]);
    });

    it("falls back to the column name without a label and to the standard text without a message (DS-W09)", () => {
        render(<ImportRowErrors issues={issues(1, { code: "UNKNOWN_CODE", column: "TANGGAL" })} total={1} messages={messages} />);
        const cells = within(dataRows()[0]!).getAllByRole("cell");
        expect(cells[1]?.textContent).toBe("TANGGAL");
        expect(cells[2]?.textContent).toBe("Baris tidak valid. Perbaiki baris ini, lalu unggah ulang.");
    });
});

describe("ImportRowErrors: params (AC28)", () => {
    it("fills {max} from params", () => {
        render(<ImportRowErrors issues={issues(1, { code: "TOO_LONG", params: { max: "120" } })} total={1} messages={messages} />);
        expect(screen.getByText("Teks lebih dari 120 karakter.")).toBeTruthy();
    });

    it("shows the text as written when there are no params", () => {
        render(<ImportRowErrors issues={issues(1, { code: "TOO_LONG" })} total={1} messages={messages} />);
        expect(screen.getByText("Teks lebih dari {max} karakter.")).toBeTruthy();
    });

    it("keeps a placeholder that params does not name", () => {
        render(<ImportRowErrors issues={issues(1, { code: "TOO_LONG", params: { other: "1" } })} total={1} messages={messages} />);
        expect(screen.getByText("Teks lebih dari {max} karakter.")).toBeTruthy();
    });
});

describe("ImportRowErrors: the count line and the pager (AC30)", () => {
    it("shows 20 issues with no pager and the count line '20 masalah'", () => {
        render(<ImportRowErrors issues={issues(20)} total={20} messages={messages} />);
        expect(screen.getByText("20 masalah")).toBeTruthy();
        expect(dataRows()).toHaveLength(20);
        expect(screen.queryByRole("button", { name: "Berikutnya" })).toBeNull();
        expect(screen.queryByText(/Halaman/)).toBeNull();
    });

    it("pages 45 issues as 20, 20, and 5 with 'Halaman 1 dari 3'", () => {
        render(<ImportRowErrors issues={issues(45)} total={45} messages={messages} />);
        expect(screen.getByText("45 masalah")).toBeTruthy();
        expect(screen.getByText("Halaman 1 dari 3")).toBeTruthy();
        expect(dataRows()).toHaveLength(20);
        expect(within(dataRows()[0]!).getAllByRole("cell")[0]?.textContent).toBe("2");

        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        expect(screen.getByText("Halaman 2 dari 3")).toBeTruthy();
        expect(dataRows()).toHaveLength(20);
        expect(within(dataRows()[0]!).getAllByRole("cell")[0]?.textContent).toBe("22");

        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        expect(screen.getByText("Halaman 3 dari 3")).toBeTruthy();
        expect(dataRows()).toHaveLength(5);
    });

    it("disables Sebelumnya on the first page and Berikutnya on the last", () => {
        render(<ImportRowErrors issues={issues(45)} total={45} messages={messages} />);
        const previous = screen.getByRole("button", { name: "Sebelumnya" }) as HTMLButtonElement;
        const next = screen.getByRole("button", { name: "Berikutnya" }) as HTMLButtonElement;
        expect(previous.disabled).toBe(true);
        expect(next.disabled).toBe(false);
        fireEvent.click(next);
        fireEvent.click(next);
        expect(previous.disabled).toBe(false);
        expect(next.disabled).toBe(true);
        fireEvent.click(previous);
        expect(screen.getByText("Halaman 2 dari 3")).toBeTruthy();
    });

    it("shows 'Menampilkan 200 dari 450 masalah' and 10 pages when the API truncated the list", () => {
        render(<ImportRowErrors issues={issues(200)} total={450} messages={messages} />);
        expect(screen.getByText("Menampilkan 200 dari 450 masalah")).toBeTruthy();
        expect(screen.getByText("Halaman 1 dari 10")).toBeTruthy();
    });

    it("announces the page indicator politely", () => {
        render(<ImportRowErrors issues={issues(45)} total={45} messages={messages} />);
        expect(screen.getByText("Halaman 1 dari 3").getAttribute("aria-live")).toBe("polite");
    });

    it("goes back to page 1 when a new list of issues arrives (q0-F1)", () => {
        const { rerender } = render(<ImportRowErrors issues={issues(45)} total={45} messages={messages} />);
        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        expect(screen.getByText("Halaman 2 dari 3")).toBeTruthy();

        rerender(<ImportRowErrors issues={issues(60)} total={60} messages={messages} />);
        expect(screen.getByText("Halaman 1 dari 3")).toBeTruthy();
        expect(within(dataRows()[0]!).getAllByRole("cell")[0]?.textContent).toBe("2");
    });

    it("keeps a valid page and a working pager when the new list is shorter (q3-F1)", () => {
        const { rerender } = render(<ImportRowErrors issues={issues(45)} total={45} messages={messages} />);
        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        expect(screen.getByText("Halaman 3 dari 3")).toBeTruthy();

        rerender(<ImportRowErrors issues={issues(5)} total={5} messages={messages} />);
        expect(dataRows()).toHaveLength(5);
        expect(screen.queryByRole("button", { name: "Sebelumnya" })).toBeNull();
    });

    it("keeps the page while the same list rerenders", () => {
        const list = issues(45);
        const { rerender } = render(<ImportRowErrors issues={list} total={45} messages={messages} />);
        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        rerender(<ImportRowErrors issues={list} total={45} messages={messages} />);
        expect(screen.getByText("Halaman 2 dari 3")).toBeTruthy();
    });

    it("groups thousands in the count line", () => {
        render(<ImportRowErrors issues={issues(200)} total={1200} messages={messages} />);
        expect(screen.getByText("Menampilkan 200 dari 1.200 masalah")).toBeTruthy();
    });
});
