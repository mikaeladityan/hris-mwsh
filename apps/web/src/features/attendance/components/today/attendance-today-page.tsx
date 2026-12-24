import { useState } from "react";
import { AlertTriangle } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseAttendancePunchDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import type { PunchKind } from "@/features/attendance/file-upload";
import { actionBarState, earlyLeaveMinutes, messageStrip } from "@/features/attendance/today.logic";
import { useAttendanceToday } from "@/features/attendance/use.attendance";
import { useBreakSlot, usePunchSlot } from "@/features/attendance/use.attendance-commands";
import { PunchFlow } from "../punch-flow/punch-flow";
import { TodayActionBar } from "./today-action-bar";
import { TodayHeader } from "./today-header";
import { TodayTimes } from "./today-times";

type PendingEarly = { minutes: number };

/** The planned end of the period that the server names for the Clock Out. The client never picks a period (S10). */
function plannedEndOf(today: ResponseAttendanceTodayDTO): string | undefined {
  const named = today.next_action.occurrence_no;
  return today.periods.find((period) => period.occurrence_no === named)?.planned_end_at;
}

/**
 * `/me/attendance` (ui.md → Absensi): a Fiori object page in phone form. A status header, two sections, and a sticky
 * bar. The server names the button and its reason; this page shows them and opens the punch flow.
 */
export function AttendanceTodayPage() {
  usePageTitle("Absensi");
  const { data: today, isLoading, isError, refetch } = useAttendanceToday();
  const [flowKind, setFlowKind] = useState<PunchKind | null>(null);
  const [early, setEarly] = useState<PendingEarly | null>(null);
  // The attempt slots stay here, in the screen that stays mounted: a lost answer survives a close of the flow (FS12).
  const punchSlot = usePunchSlot();
  const breakSlot = useBreakSlot();

  if (isLoading) {
    return (
      <div data-testid="attendance-skeleton" className="attendance-surface flex flex-col gap-5">
        <Skeleton className="h-40 w-full rounded-md" />
        <Skeleton className="h-28 w-full rounded-md" />
        <Skeleton className="h-28 w-full rounded-md" />
      </div>
    );
  }

  if (isError || !today) {
    return (
      <div className="flex flex-col items-center gap-3 py-10 text-center">
        <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
        <p className="text-sm font-semibold">Absensi gagal dimuat.</p>
        <Button variant="outline" size="sm" onClick={() => void refetch()}>
          Muat Ulang
        </Button>
      </div>
    );
  }

  const bar = actionBarState(today, today.time_zone);
  const strip = messageStrip(today);

  const onAction = () => {
    if (bar.kind === "NONE") return;
    if (bar.kind === "CLOCK_OUT") {
      // A notice with the shortfall, never a deduction (BR13, AC24). The server still decides what the punch means.
      const end = plannedEndOf(today);
      const minutes = end ? earlyLeaveMinutes(end, Date.now()) : 0;
      if (minutes > 0) {
        setEarly({ minutes });
        return;
      }
    }
    setFlowKind(bar.kind === "CLOCK_IN" ? "clock-in" : "clock-out");
  };

  const onDone = (_punch: ResponseAttendancePunchDTO) => setFlowKind(null);

  return (
    <div className="attendance-surface flex min-h-full flex-col gap-5">
      {strip && (
        <Alert variant={strip.tone} data-testid="message-strip">
          <AlertDescription className="flex flex-col items-start">
            <span>{strip.text}</span>
            {strip.link && (
              <Button asChild variant="link" size="sm" className="h-auto min-h-11 p-0 text-warning underline">
                <a href={strip.link.href}>{strip.link.label}</a>
              </Button>
            )}
          </AlertDescription>
        </Alert>
      )}
      <TodayHeader today={today} />
      <TodayTimes today={today} slot={breakSlot} />
      <TodayActionBar state={bar} onAction={onAction} />

      <ConfirmDialog
        open={early !== null}
        onOpenChange={(open) => !open && setEarly(null)}
        title="Absen Pulang lebih awal"
        description={`Kamu pulang ${early?.minutes ?? 0} menit lebih awal dari jadwal. Lanjut Absen Pulang?`}
        confirmLabel="Lanjut"
        cancelLabel="Kembali"
        onConfirm={() => setFlowKind("clock-out")}
      />

      {flowKind && (
        <PunchFlow kind={flowKind} slot={punchSlot} maxAccuracyM={today.max_accuracy_m} onClose={() => setFlowKind(null)} onDone={onDone} />
      )}
    </div>
  );
}
