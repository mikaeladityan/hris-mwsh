import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Badge } from "@/components/ui/badge";
import { SortableHeader } from "@/components/ui/table/sortable";
import type { AttendanceRecordRowDTO } from "@/lib/contract-types";
import { ANOMALY_KIND_LABELS, DAILY_STATUS_LABELS } from "@/features/attendance/attendance.labels";
import { formatClock, formatDateHeading } from "@/features/attendance/today.logic";

interface Props {
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  onSort: (key: string) => void;
}

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const EMPTY = "—";

/**
 * Columns of `/attendance/records` (attendance ui.md → Riwayat Absensi): the employee number first and bold (DS-G02).
 * The rows hold no zone, so times show in WIB, the zone of the default deployment (`history.logic.ts`).
 */
export const RecordsColumns = ({ sortBy, sortOrder, onSort }: Props): ColumnDef<AttendanceRecordRowDTO>[] => {
  const sortable = (label: string, sortKey: string) => () => (
    <SortableHeader label={label} sortKey={sortKey} activeSortBy={sortBy} activeSortOrder={sortOrder} onSort={onSort} />
  );
  const minutes = (value: number) => (value > 0 ? `${value} mnt` : EMPTY);
  return [
    {
      id: "employee_number",
      meta: { label: "No. Karyawan" },
      header: sortable("No. Karyawan", "employee_number"),
      cell: ({ row }) => (
        <Link to="/attendance/records/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
          {row.original.employee_number}
        </Link>
      ),
    },
    { id: "employee_name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => <span className="text-sm">{row.original.employee_name}</span> },
    {
      id: "work_date",
      meta: { label: "Tanggal" },
      header: sortable("Tanggal", "work_date"),
      cell: ({ row }) => (
        <span className="text-sm">
          {formatDateHeading(row.original.work_date)}
          {row.original.occurrence_no > 1 && <span className="text-muted-foreground"> · P{row.original.occurrence_no}</span>}
        </span>
      ),
    },
    {
      id: "work_mode",
      meta: { label: "Mode Kerja" },
      header: () => plainHeader("Mode Kerja"),
      cell: ({ row }) => <Badge variant="outline">{row.original.work_mode}</Badge>,
    },
    { id: "location", meta: { label: "Lokasi" }, header: () => plainHeader("Lokasi"), cell: ({ row }) => <span className="text-sm">{row.original.location_name}</span> },
    {
      id: "status",
      meta: { label: "Status" },
      header: () => plainHeader("Status"),
      cell: ({ row }) => <Badge variant="secondary">{DAILY_STATUS_LABELS[row.original.daily_status]}</Badge>,
    },
    {
      id: "times",
      meta: { label: "Masuk - Pulang" },
      header: () => plainHeader("Masuk - Pulang"),
      cell: ({ row }) => (
        <span className="text-sm tabular-nums">
          {formatClock(row.original.effective_in_at, null)} - {formatClock(row.original.effective_out_at, null)}
        </span>
      ),
    },
    { id: "late", meta: { label: "Terlambat" }, header: () => plainHeader("Terlambat"), cell: ({ row }) => <span className="text-sm tabular-nums">{minutes(row.original.late_minutes)}</span> },
    {
      id: "early",
      meta: { label: "Pulang Cepat" },
      header: () => plainHeader("Pulang Cepat"),
      cell: ({ row }) => <span className="text-sm tabular-nums">{minutes(row.original.early_leave_minutes)}</span>,
    },
    { id: "break", meta: { label: "Istirahat" }, header: () => plainHeader("Istirahat"), cell: ({ row }) => <span className="text-sm tabular-nums">{minutes(row.original.break_minutes)}</span> },
    {
      id: "anomalies",
      meta: { label: "Anomali" },
      header: () => plainHeader("Anomali"),
      cell: ({ row }) =>
        row.original.anomalies.length === 0 ? (
          <span className="text-sm text-muted-foreground">{EMPTY}</span>
        ) : (
          <span className="text-sm">{row.original.anomalies.map((kind) => ANOMALY_KIND_LABELS[kind]).join(", ")}</span>
        ),
    },
  ];
};
