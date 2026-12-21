import { useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import type { ResponseTableReportDTO } from "@hris/shared/report/report.schema";
import type { PrintReportIdentity } from "@/lib/utils/print-report";
import { downloadTableReportCsv, printTableReport } from "@/lib/utils/table-report";

export function useActionTableReport<Request, Response extends ResponseTableReportDTO>({ csv, report, filename, render, print = printTableReport }: {
    csv: (body: Request) => Promise<Blob>;
    report: (body: Request) => Promise<Response>;
    filename: string;
    render?: (report: ResponseTableReportDTO, preparedBy?: PrintReportIdentity) => string;
    /** Popup printer with the printTableReport contract; the default keeps the about:blank popup. */
    print?: typeof printTableReport;
}) {
    const setError = useSetAtom(errorAtom);
    const setNotification = useSetAtom(notificationAtom);
    const busy = useRef(false);
    const [isPending, setPending] = useState(false);
    const csvMutation = useMutation<Blob, ApiClientError, Request>({ mutationFn: csv });
    const printMutation = useMutation<Response, ApiClientError, Request>({ mutationFn: report });
    const run = async (action: () => Promise<void>): Promise<void> => {
        if (busy.current) return;
        busy.current = true;
        setPending(true);
        try {
            await action();
        } catch (error) {
            setError({ message: error instanceof Error ? error.message : "Gagal membuat laporan" });
        } finally {
            busy.current = false;
            setPending(false);
        }
    };
    const exportCsvSnapshot = (snapshot: () => Request): Promise<void> => run(async () => {
        const body = snapshot();
        downloadTableReportCsv(await csvMutation.mutateAsync(body), filename);
        setNotification({ title: "Laporan", message: "CSV berhasil diunduh" });
    });
    const printPdfSnapshot = (snapshot: () => Request, preparedBy?: PrintReportIdentity): Promise<void> => run(() => {
        const body = snapshot();
        return print(() => printMutation.mutateAsync(body), preparedBy, render);
    });
    const exportCsv = (body: Request): Promise<void> => exportCsvSnapshot(() => body);
    const printPdf = (body: Request, preparedBy?: PrintReportIdentity): Promise<void> => printPdfSnapshot(() => body, preparedBy);
    return { exportCsv, printPdf, exportCsvSnapshot, printPdfSnapshot, isPending };
}
