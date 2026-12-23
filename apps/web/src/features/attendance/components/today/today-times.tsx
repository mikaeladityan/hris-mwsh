import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { formatClock } from "@/features/attendance/today.logic";
import { useFormAttendanceBreak, type BreakSlot } from "@/features/attendance/use.attendance-commands";

type TodayTimesProps = { today: ResponseAttendanceTodayDTO; slot: BreakSlot };

const BREAK_UNKNOWN_TEXT = "Istirahat belum terkirim. Periksa jaringan lalu coba lagi.";

/** The section "Waktu Hari Ini": times of each period, the break total, and the two break buttons (A12, BR14). */
export function TodayTimes({ today, slot }: TodayTimesProps) {
  const zone = today.time_zone;
  // A break is a command on the shared outcome layer: one key for each attempt, kept while the answer is lost (BR4, FS12).
  const write = useFormAttendanceBreak(slot);
  const [message, setMessage] = useState<string | null>(null);

  const atWork = today.periods.some((period) => period.state === "IN_PROGRESS");
  const breakOpen = today.break?.open === true;

  const onBreak = async (kind: "start" | "end") => {
    setMessage(null);
    try {
      // While the answer is lost, the same tap sends the same command again (Kirim Ulang).
      if (write.uncertain) await write.resend();
      else await write.submit({ kind });
    } catch (error) {
      if (error instanceof ApiClientError && classifyMutationOutcome(error) === "failure") {
        write.settle();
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
        {(atWork || write.uncertain) && (
          <Button type="button" variant="outline" size="sm" disabled={write.isSaving} onClick={() => void onBreak(breakOpen ? "end" : "start")}>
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
