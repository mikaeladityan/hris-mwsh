import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePermissions } from "@/features/auth/use.permissions";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { RouteError } from "@/components/route-error";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseAttendanceRecordDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import {
  ANOMALY_KIND_LABELS,
  CORRECTION_SOURCE_LABELS,
  CORRECTION_TARGET_LABELS,
  FLAG_LABELS,
  PUNCH_KIND_LABELS,
  UNNAMED_ACTOR_LABEL,
  ZONE_RESULT_LABELS,
} from "@/features/attendance/attendance.labels";
import { DailyStatusChip } from "@/features/attendance/components/daily-status-chip";
import { formatClockWithZone, formatDateHeading } from "@/features/attendance/today.logic";
import { useAttendanceRecord } from "@/features/attendance/use.attendance";
import { canChangeRecord } from "@/features/attendance/record-access";
import { useAbsenceSlot, useCorrectionSlot } from "@/features/attendance/use.attendance-commands";
import { AbsenceDialog } from "./absence-dialog";
import { CorrectionPanel } from "./correction-panel";
import { EvidenceDialog } from "./evidence-dialog";

const EMPTY = "—";

function formatDateTime(instant: string | null | undefined, zone: string): string {
  if (!instant) return EMPTY;
  const date = new Intl.DateTimeFormat("en-CA", { timeZone: zone }).format(new Date(instant));
  return `${date} ${formatClockWithZone(instant, zone)}`;
}

const head = (label: string) => <TableHead className="text-[9px] font-black uppercase">{label}</TableHead>;

// Table cells of the detail (QA, 1440 px): the base cell never wraps, so a row of long times, flags, and a note was wider than
// the card and the last column was cut at its edge. Times and flags wrap at a space. A long text (note, reason) keeps a minimum
// width and wraps inside the table; a fixed maximum width on a cell of a full-width table does not hold, so there is none.
const WRAP_CELL = "whitespace-normal";
const TEXT_CELL = "min-w-48 whitespace-pre-wrap break-words";

function Facts({ detail }: { detail: ResponseAttendanceRecordDetailDTO }) {
  const facts: Array<[string, string]> = [
    ["Tanggal", formatDateHeading(detail.work_date)],
    ["Periode", String(detail.occurrence_no)],
    ["Mode Kerja", detail.work_mode],
    ["Area WFA", detail.wfa_area_name ?? EMPTY],
    ["Lokasi", detail.location_name],
    ["Terlambat", `${detail.late_minutes} menit`],
    ["Pulang Cepat", `${detail.early_leave_minutes} menit`],
    ["Istirahat", `${detail.break_minutes} menit`],
    ["Percobaan Ditolak", String(detail.refused_attempts)],
  ];
  return (
    <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm md:grid-cols-3">
      {facts.map(([label, value]) => (
        <div key={label}>
          <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
          <dd className="tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

function PunchesTable({ detail }: { detail: ResponseAttendanceRecordDetailDTO }) {
  const zone = detail.time_zone;
  return (
    <Table>
      <TableHeader>
        <TableRow>
          {head("Jenis")}
          {head("Waktu Asli")}
          {head("Waktu Efektif")}
          {head("Titik Absen")}
          {head("Penanda")}
          {head("Catatan")}
        </TableRow>
      </TableHeader>
      <TableBody>
        {detail.punches.map((punch) => (
          <TableRow key={punch.id}>
            <TableCell>{PUNCH_KIND_LABELS[punch.kind]}</TableCell>
            <TableCell className={`tabular-nums ${WRAP_CELL}`}>{formatDateTime(punch.original_at, zone)}</TableCell>
            <TableCell className={`tabular-nums ${WRAP_CELL}`}>{formatDateTime(punch.effective_at, zone)}</TableCell>
            <TableCell className={WRAP_CELL}>{ZONE_RESULT_LABELS[punch.zone_result]}</TableCell>
            <TableCell className={WRAP_CELL}>{punch.flags.length === 0 ? EMPTY : punch.flags.map((flag) => FLAG_LABELS[flag]).join(", ")}</TableCell>
            {/* The note is plain text: React escapes it (AC69). */}
            <TableCell className={TEXT_CELL}>{punch.note ?? EMPTY}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function CorrectionsTable({ detail }: { detail: ResponseAttendanceRecordDetailDTO }) {
  const zone = detail.time_zone;
  if (detail.corrections.length === 0) return <p className="text-sm text-muted-foreground">Belum ada koreksi.</p>;
  return (
    <Table>
      <TableHeader>
        <TableRow>
          {head("Jenis")}
          {head("Sebelum")}
          {head("Sesudah")}
          {head("Alasan")}
          {head("Pelaku")}
          {head("Waktu")}
          {head("Sumber")}
        </TableRow>
      </TableHeader>
      <TableBody>
        {detail.corrections.map((correction) => (
          <TableRow key={correction.id}>
            <TableCell>{CORRECTION_TARGET_LABELS[correction.target]}</TableCell>
            <TableCell className={`tabular-nums ${WRAP_CELL}`}>{formatDateTime(correction.value_before, zone)}</TableCell>
            <TableCell className={`tabular-nums ${WRAP_CELL}`}>{formatDateTime(correction.value_after, zone)}</TableCell>
            <TableCell className={TEXT_CELL}>{correction.reason}</TableCell>
            <TableCell className={WRAP_CELL}>{correction.actor_name?.trim() || UNNAMED_ACTOR_LABEL}</TableCell>
            <TableCell className={`tabular-nums ${WRAP_CELL}`}>{formatDateTime(correction.created_at, zone)}</TableCell>
            <TableCell>{CORRECTION_SOURCE_LABELS[correction.source]}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

/**
 * `/attendance/records/$id`: object page (attendance ui.md → Rincian Absensi). Key facts, a punches table, the corrections,
 * and three actions. The evidence opens only after `Lihat Bukti` (BR27). A record out of scope and a missing record look the
 * same: one 404 text (AC62). HR cannot change the own record (BR22).
 */
export function RecordDetail({ id }: { id: string }) {
  usePageTitle("Rincian Absensi");
  const { data: detail, isLoading, isError, error, refetch } = useAttendanceRecord(id);
  const correctionSlot = useCorrectionSlot();
  const absenceSlot = useAbsenceSlot();
  const [panel, setPanel] = useState<"correct" | "absence" | "evidence" | null>(null);
  const { has } = usePermissions();

  if (isLoading) return <Skeleton data-testid="record-skeleton" className="h-64 w-full" />;
  if (isError || !detail) {
    if (error instanceof ApiClientError && error.status === 404) {
      return <p className="py-20 text-center text-sm text-muted-foreground">Absensi tidak ditemukan.</p>;
    }
    return <RouteError error={error} reset={() => void refetch()} title="Gagal Memuat Data" />;
  }

  // BR22: attendance:correct is always needed; HR cannot change the own record, and Admin can (the API decides again).
  const canChange = canChangeRecord(detail.own_record, has);
  return (
    <div className="flex w-full flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-col gap-1">
          <Button asChild variant="ghost" size="sm" className="w-fit px-0">
            <Link to="/attendance/records" search={{ month: undefined, employee_id: undefined, division_id: undefined, work_mode: undefined, location_id: undefined, page: undefined, sortBy: undefined, sortOrder: undefined }}>
              <ArrowLeft aria-hidden className="mr-1 size-4" /> Riwayat Absensi
            </Link>
          </Button>
          <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">
            {detail.employee_number} · {detail.employee_name}
          </h1>
          <div className="flex flex-wrap items-center gap-2">
            <DailyStatusChip status={detail.daily_status} />
            {detail.anomalies.map((anomaly) => (
              <Badge key={anomaly.id} variant="outline">
                {ANOMALY_KIND_LABELS[anomaly.kind]}
              </Badge>
            ))}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {canChange && (
            <Button type="button" onClick={() => setPanel("correct")}>
              Ubah Waktu
            </Button>
          )}
          <Can perm={PERMISSIONS.attendance.evidenceRead}>
            <Button type="button" variant="outline" onClick={() => setPanel("evidence")}>
              Lihat Bukti
            </Button>
          </Can>
          {canChange && (
            <Button type="button" variant="outline" onClick={() => setPanel("absence")}>
              Tetapkan Tidak Hadir
            </Button>
          )}
        </div>
      </div>

      {detail.own_record && has(PERMISSIONS.attendance.correct) && !canChange && (
        <Alert>
          <AlertDescription>Kamu tidak dapat mengubah absensi sendiri.</AlertDescription>
        </Alert>
      )}

      <Card className="rounded-md border-border shadow-none">
        <CardContent className="p-4 md:p-6">
          <Facts detail={detail} />
        </CardContent>
      </Card>

      <Card className="rounded-md border-border shadow-none">
        <CardHeader>
          <CardTitle className="text-sm">Absen</CardTitle>
        </CardHeader>
        <CardContent className="overflow-auto">
          <p className="mb-2 text-xs tabular-nums text-muted-foreground">
            Jadwal {formatClockWithZone(detail.planned_start_at, detail.time_zone)} - {formatClockWithZone(detail.planned_end_at, detail.time_zone)} ·
            Efektif {formatClockWithZone(detail.effective_in_at, detail.time_zone)} - {formatClockWithZone(detail.effective_out_at, detail.time_zone)}
          </p>
          <PunchesTable detail={detail} />
        </CardContent>
      </Card>

      <Card className="rounded-md border-border shadow-none">
        <CardHeader>
          <CardTitle className="text-sm">Riwayat Koreksi</CardTitle>
        </CardHeader>
        <CardContent className="overflow-auto">
          <CorrectionsTable detail={detail} />
        </CardContent>
      </Card>

      {canChange && (
        <CorrectionPanel
          detail={detail}
          slot={correctionSlot}
          open={panel === "correct"}
          onClose={() => setPanel(null)}
          onReload={() => void refetch()}
        />
      )}
      {canChange && <AbsenceDialog detail={detail} slot={absenceSlot} open={panel === "absence"} onClose={() => setPanel(null)} />}
      <EvidenceDialog recordId={detail.id} timeZone={detail.time_zone} open={panel === "evidence"} onClose={() => setPanel(null)} />
    </div>
  );
}
