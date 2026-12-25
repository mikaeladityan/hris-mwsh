import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Coffee } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ApiClientError } from "@/lib/api-error";
import type { AttendancePeriodDTO, ResponseAttendancePunchDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { formatClock, showsStoredPunch } from "@/features/attendance/today.logic";
import { useFormAttendanceBreak, type BreakSlot } from "@/features/attendance/use.attendance-commands";

type TodayTimesProps = {
  today: ResponseAttendanceTodayDTO;
  slot: BreakSlot;
  /** The punch that the server has just stored. */
  stored: ResponseAttendancePunchDTO | null;
};

/** One label with its value, as a column of the card. */
function TimeCell({ label, value, fresh = false }: { label: string; value: string; fresh?: boolean }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd data-fresh={fresh || undefined} className="text-xl font-semibold tabular-nums">
        {value}
      </dd>
    </div>
  );
}

/** The break total of the day, the allowance, and the minutes over it (BR14). */
function BreakCell({ rest }: { rest: NonNullable<ResponseAttendanceTodayDTO["break"]> }) {
  return (
    <div className="min-w-0" data-testid="break-summary">
      <dt className="text-xs text-muted-foreground">Istirahat</dt>
      <dd className="text-xl font-semibold tabular-nums">
        {rest.total_minutes}
        <span className="text-xs font-medium"> menit</span>
      </dd>
      {rest.allowance_minutes != null && <dd className="text-xs text-muted-foreground">dari {rest.allowance_minutes} menit</dd>}
      {rest.over_minutes != null && rest.over_minutes > 0 && (
        <dd className="text-xs font-medium text-warning">Lebih {rest.over_minutes} menit</dd>
      )}
    </div>
  );
}

const BREAK_UNKNOWN_TEXT = "Istirahat belum terkirim. Periksa jaringan lalu coba lagi.";

/** The section "Waktu Hari Ini": times of each period, the break total, and the two break buttons (A12, BR14). */
export function TodayTimes({ today, slot, stored }: TodayTimesProps) {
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

  const freshKind = (period: AttendancePeriodDTO) => (showsStoredPunch(period, stored) ? stored?.kind : undefined);

  const split = today.periods.length > 1;
  const canBreak = atWork || write.uncertain;
  const rest = today.break;
  return (
    <section aria-label="Waktu hari ini" className="flex flex-col gap-2.5">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-base font-semibold">Waktu Hari Ini</h3>
        <Button asChild variant="link" className="-my-2.5 h-11 px-0">
          <Link to="/me/attendance/history" search={{ month: undefined }}>
            Riwayat
          </Link>
        </Button>
      </div>
      {/* A lost break answer keeps the card, so Kirim Ulang stays reachable when the day data is empty (FS12). */}
      {(today.periods.length > 0 || rest || canBreak) && (
        <div className="flex flex-col divide-y divide-border rounded-md bg-card shadow-card">
          {today.periods.map((period) => (
            <div key={period.occurrence_no} data-testid="time-row" className="flex flex-col gap-1 p-4">
              {split && <span className="text-sm font-semibold">Periode {period.occurrence_no}</span>}
              <dl className="grid grid-cols-[repeat(auto-fit,minmax(4.5rem,1fr))] gap-4">
                <TimeCell label="Masuk" value={formatClock(period.effective_in_at, zone)} fresh={freshKind(period) === "CLOCK_IN"} />
                <TimeCell label="Pulang" value={formatClock(period.effective_out_at, zone)} fresh={freshKind(period) === "CLOCK_OUT"} />
                {!split && rest && <BreakCell rest={rest} />}
              </dl>
              {period.late_minutes > 0 && <span className="text-sm font-medium text-warning">Terlambat {period.late_minutes} menit</span>}
              {period.early_leave_minutes > 0 && (
                <span className="text-sm font-medium text-warning">Pulang cepat {period.early_leave_minutes} menit</span>
              )}
            </div>
          ))}
          {/* The break total belongs to the day, so a split day (or a day without a period) shows it in its own row. */}
          {rest && today.periods.length !== 1 && (
            <dl className="p-4">
              <BreakCell rest={rest} />
            </dl>
          )}
          {canBreak && (
            <div className="p-4">
              <Button
                type="button"
                variant="secondary"
                className="h-11 w-full rounded-md"
                disabled={write.isSaving}
                onClick={() => void onBreak(breakOpen ? "end" : "start")}
              >
                <Coffee aria-hidden="true" />
                {breakOpen ? "Selesai Istirahat" : "Mulai Istirahat"}
              </Button>
            </div>
          )}
        </div>
      )}
      {message && (
        <Alert variant="warning">
          <AlertDescription>{message}</AlertDescription>
        </Alert>
      )}
    </section>
  );
}
