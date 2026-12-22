/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CsvUploadPanel } from "@/components/import/csv-upload-panel";

afterEach(cleanup);

const rules = { maxBytes: 5 * 1024 * 1024, maxRows: 1000, requiredHeaders: ["NAMA", "TANGGAL", "JENIS"] };

function setup(props: Partial<React.ComponentProps<typeof CsvUploadPanel>> = {}) {
    const onFile = vi.fn();
    const utils = render(
        <CsvUploadPanel
            rules={rules}
            templateHref="/api/files/x-import-template"
            templateFilename="templat-x.csv"
            onFile={onFile}
            pending={false}
            error={null}
            {...props}
        />,
    );
    const input = utils.container.querySelector('input[type="file"]') as HTMLInputElement;
    return { onFile, input, ...utils };
}

const csv = (name = "data.csv", content = "A\r\n1\r\n") => new File([content], name, { type: "text/csv" });
const choose = (input: HTMLInputElement, file: File) => fireEvent.change(input, { target: { files: [file] } });

describe("CsvUploadPanel (AC17)", () => {
    it("keeps the native file input hidden and opens it with a button (DS-N03)", () => {
        const { input } = setup();
        expect(input.className).toContain("hidden");
        expect(input.getAttribute("accept")).toBe(".csv,text/csv");
        const click = vi.spyOn(input, "click");
        fireEvent.click(screen.getByRole("button", { name: "Pilih Berkas" }));
        expect(click).toHaveBeenCalledTimes(1);
    });

    it("shows the rules, the required columns, the limits, and the template link", () => {
        setup();
        expect(screen.getByText("Aturan berkas CSV")).toBeTruthy();
        expect(screen.getByText("Kolom wajib: NAMA, TANGGAL, JENIS")).toBeTruthy();
        expect(screen.getByText("Maksimal 5 MB dan 1.000 baris.")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Unduh Templat CSV" }).getAttribute("href")).toBe("/api/files/x-import-template");
    });

    it("disables the upload button until a file is chosen, then calls onFile with it", () => {
        const { input, onFile } = setup();
        const upload = screen.getByRole("button", { name: "Unggah Berkas" }) as HTMLButtonElement;
        expect(upload.disabled).toBe(true);
        const file = csv();
        choose(input, file);
        expect(screen.getByText("data.csv")).toBeTruthy();
        expect(upload.disabled).toBe(false);
        fireEvent.click(upload);
        expect(onFile).toHaveBeenCalledWith(file);
    });

    it.each([
        ["a name that is not .csv", new File(["x"], "data.xlsx"), "Berkas harus berformat CSV."],
        ["an empty file", new File([], "data.csv"), "Berkas kosong. Pilih berkas yang berisi data."],
        ["a file over the limit", new File(["xx"], "data.csv"), "Berkas melebihi batas 1 B."],
    ])("refuses %s on the client and calls nothing", (_label, file, message) => {
        const { input, onFile } = setup({ rules: { ...rules, maxBytes: _label === "a file over the limit" ? 1 : rules.maxBytes } });
        choose(input, file);
        expect(screen.getByText(message)).toBeTruthy();
        expect((screen.getByRole("button", { name: "Unggah Berkas" }) as HTMLButtonElement).disabled).toBe(true);
        expect(onFile).not.toHaveBeenCalled();
    });

    it("takes a dropped file", () => {
        const { onFile } = setup();
        const file = csv("drop.csv");
        fireEvent.drop(screen.getByTestId("csv-drop-zone"), { dataTransfer: { files: [file] } });
        fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
        expect(onFile).toHaveBeenCalledWith(file);
    });

    it("refuses more than one dropped file", () => {
        const { onFile } = setup();
        fireEvent.drop(screen.getByTestId("csv-drop-zone"), { dataTransfer: { files: [csv("a.csv"), csv("b.csv")] } });
        expect(screen.getByText("Pilih satu berkas CSV saja.")).toBeTruthy();
        expect(onFile).not.toHaveBeenCalled();
    });

    it("shows Memproses… and blocks both buttons while pending", () => {
        const { input } = setup({ pending: true });
        choose(input, csv());
        const upload = screen.getByRole("button", { name: "Memproses…" }) as HTMLButtonElement;
        expect(upload.disabled).toBe(true);
        expect((screen.getByRole("button", { name: "Pilih Berkas" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("shows the error of the module in an alert and keeps the chosen file", () => {
        const { input, rerender } = setup();
        choose(input, csv());
        rerender(
            <CsvUploadPanel
                rules={rules}
                templateHref="/h"
                templateFilename="f.csv"
                onFile={vi.fn()}
                pending={false}
                error="Berkas melebihi batas 5 MB."
            />,
        );
        expect(screen.getByText("Berkas melebihi batas 5 MB.")).toBeTruthy();
        expect(screen.getByText("data.csv")).toBeTruthy();
    });

    it("renders the slot above the file chooser", () => {
        setup({ uploadExtra: <div>Pilih Perusahaan</div> });
        const extra = screen.getByText("Pilih Perusahaan");
        const zone = screen.getByTestId("csv-drop-zone");
        expect(extra.compareDocumentPosition(zone) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });
});
