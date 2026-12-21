import { ApiClientError } from "@/lib/api-error";
import { renderCanonicalPrintHtml, type PrintReportIdentity } from "./print-report";

/**
 * The table the print and CSV helpers render. The locked contract has no report operation, so this is a client view
 * model, not a wire shape: a module that adds a report endpoint types its answer from `@hris/contract` and passes it here.
 */
export type TableReportCell = string | number | boolean | null;
export type ResponseTableReportDTO = {
    title: string;
    columns: { key: string; label: string }[];
    rows: Record<string, TableReportCell>[];
    total: number;
};

export function renderTableReport(report: ResponseTableReportDTO, preparedBy?: PrintReportIdentity): string {
    return renderCanonicalPrintHtml({ title: report.title, columns: report.columns, rows: report.rows, preparedBy });
}

export function downloadTableReportCsv(blob: Blob, filename: string): void {
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    try {
        anchor.href = url;
        anchor.download = filename;
        document.body.appendChild(anchor);
        anchor.click();
    } finally {
        anchor.remove();
        URL.revokeObjectURL(url);
    }
}

export async function printTableReport(load: () => Promise<ResponseTableReportDTO>, preparedBy?: PrintReportIdentity, render: (report: ResponseTableReportDTO, preparedBy?: PrintReportIdentity) => string = renderTableReport): Promise<void> {
    const popup = window.open("", "_blank");
    if (!popup) throw new ApiClientError(0, "Izinkan pop-up untuk mencetak laporan");
    try {
        popup.opener = null;
        const report = await load();
        if (report.total === 0) throw new ApiClientError(0, "Tidak ada data untuk dicetak");
        if (popup.closed) return;
        popup.document.write(render(report, preparedBy));
        popup.document.close();
        popup.focus();
    } catch (error) {
        popup.close();
        throw error;
    }
}
