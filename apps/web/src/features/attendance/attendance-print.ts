// The print layout of the data pull (attendance BR29, S18, DS-P01). The columns and rows come from the API: the same as the CSV,
// with no selfie, no GPS, and no original time. The shared renderer escapes every value (FS03) and prints in grayscale.
import type { ResponseAttendancePrintDTO } from "@/lib/contract-types";
import { renderCanonicalPrintHtml, type PrintReportIdentity } from "@/lib/utils/print-report";

export function renderAttendancePrint(report: ResponseAttendancePrintDTO, preparedBy?: PrintReportIdentity): string {
  const division = report.division_name ? ` · ${report.division_name}` : "";
  return renderCanonicalPrintHtml({
    title: "Data Absensi",
    subtitle: `Periode ${report.from} sampai ${report.until}${division}`,
    columns: report.columns.map((column) => ({ key: column.key, label: column.label })),
    rows: report.rows,
    preparedBy,
  });
}
