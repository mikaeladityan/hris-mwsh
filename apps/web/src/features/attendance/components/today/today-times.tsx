import { useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { formatClock } from "@/features/attendance/today.logic";
import { useActionAttendanceBreak } from "@/features/attendance/use.attendance-actions";

type TodayTimesProps = { today: ResponseAttendanceTodayDTO };

const BREAK_UNKNOWN_TEXT = "Istirahat belum terkirim. Periksa jaringan lalu coba lagi.";

/** The section "Waktu Hari Ini": times of each period, the break total, and the two break buttons (A12, BR14). */
export function TodayTimes({ today }: TodayTimesProps) {
  const zone = today.time_zone;
  const breakAction = useActionAttendanceBreak();
  // One key per attempt: a retry after a lost answer reuses it, so a stored break is a replay, not a second break (BR4).
  const keyRef = useRef<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const atWork = today.periods.some((period) => period.state === "IN_PROGRESS");
  const breakOpen = today.break?.open === true;

  const onBreak = async (kind: "start" | "end") => {
    setMessage(null);
    keyRef.current ??= crypto.randomUUID();
    try {
      await breakAction.mutateAsync({ kind, idempotencyKey: keyRef.current });
      keyRef.current = null;
    } catch (error) {
      if (error instanceof ApiClientError && classifyMutationOutcome(error) === "failure") {
        keyRef.current = null;
        setMessage(error.message);
      } else {
        setMessage(BREAK_UNKNOWN_TEXT);
      }
    }
  };

  const split = today.periods.length > 1;
  return (
    <section aria-label="Waktu hari ini" className="flex flex-col gap-2">
      <h3 className="text-xs font-semibold uppercase text-muted-foreground">Waktu Hari Ini</h3>
      <ul className="flex flex-col gap-1.5">
        {today.periods.map((period) => (
          <li key={period.occurrence_no} data-testid="time-row" className="rounded-md border border-border px-3 py-2 text-sm tabular-nums">
            {split && <span className="mr-2 text-muted-foreground">P{period.occurrence_no}</span>}
            Masuk {formatClock(period.effective_in_at, zone)} | Pulang {formatClock(period.effective_out_at, zone)}
            {period.late_minutes > 0 && <span className="block text-muted-foreground">Terlambat {period.late_minutes} menit</span>}
            {period.early_leave_minutes > 0 && <span className="block text-muted-foreground">Pulang cepat {period.early_leave_minutes} menit</span>}
          </li>
        ))}
      </ul>
      {today.break && (
        <p className="text-sm text-foreground" data-testid="break-summary">
          Istirahat {today.break.total_minutes} menit
          {today.break.allowance_minutes != null && (
            <span className="text-muted-foreground"> dari {today.break.allowance_minutes} menit</span>
          )}
          {today.break.over_minutes != null && today.break.over_minutes > 0 && (
            <span className="block text-muted-foreground">Lebih {today.break.over_minutes} menit</span>
          )}
        </p>
      )}
      {message && (
        <Alert variant="warning">
          <AlertDescription>{message}</AlertDescription>
        </Alert>
      )}
      <div className="flex items-center gap-2">
        {atWork && (
          <Button type="button" variant="outline" size="sm" disabled={breakAction.isPending} onClick={() => void onBreak(breakOpen ? "end" : "start")}>
            {breakOpen ? "Selesai Istirahat" : "Mulai Istirahat"}
          </Button>
        )}
        <Button asChild variant="ghost" size="sm">
          <Link to="/me/attendance/history" search={{ month: undefined }}>
            Riwayat
          </Link>
        </Button>
      </div>
    </section>
  );
}
