import { useState } from "react";
import { useSetAtom } from "jotai";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { QueryAttendanceExportDTO } from "@/lib/contract-types";
import { printFailureMessage, printHtmlInHost } from "@/lib/utils/print-host";
import { errorAtom, notificationAtom } from "@/shared/store";
import { downloadAttendanceCsv } from "./attendance-export";
import { renderAttendancePrint } from "./attendance-print";
import * as attendanceService from "./attendance.service";

type Pending = "csv" | "print" | null;

/** What the page does with a failure: a range problem belongs to the field `until` (AC40); any other text shows as a toast. */
export type ExportFailure = { field: "until"; message: string } | { field: null; message: string };

function toFailure(error: unknown, fallback: string): ExportFailure {
  if (error instanceof ApiClientError && error.status === 422 && apiErrorCode(error) === "RANGE_TOO_LONG") {
    return { field: "until", message: "Rentang tanggal maksimal 366 hari" };
  }
  return { field: null, message: error instanceof Error && error.message ? error.message : fallback };
}

/**
 * The two actions of `/attendance/export` (BR29, S18): `Unduh CSV` and `Cetak PDF`. A failure comes back as a value, so the
 * page can show a range problem at its field. The print runs the host flow: it opens its tab in the click task, so the caller
 * must call `printPdf` before any await (L057).
 */
export function useActionAttendanceExport() {
  const setNotif = useSetAtom(notificationAtom);
  const setErr = useSetAtom(errorAtom);
  const [pending, setPending] = useState<Pending>(null);

  const show = (failure: ExportFailure): ExportFailure => {
    if (failure.field === null) setErr({ message: failure.message });
    return failure;
  };

  const downloadCsv = async (query: QueryAttendanceExportDTO): Promise<ExportFailure | null> => {
    setPending("csv");
    try {
      await downloadAttendanceCsv(query);
      setNotif({ title: "Tarik Data", message: "CSV berhasil diunduh" });
      return null;
    } catch (error) {
      return show(toFailure(error, "CSV gagal diunduh"));
    } finally {
      setPending(null);
    }
  };

  const printPdf = async (query: QueryAttendanceExportDTO): Promise<ExportFailure | null> => {
    setPending("print");
    try {
      await printHtmlInHost(async () => renderAttendancePrint(await attendanceService.exportPrint(query)));
      return null;
    } catch (error) {
      const failure = toFailure(error, printFailureMessage(error));
      return show(failure.field === null ? { field: null, message: printFailureMessage(error) } : failure);
    } finally {
      setPending(null);
    }
  };

  return { pending, downloadCsv, printPdf };
}
