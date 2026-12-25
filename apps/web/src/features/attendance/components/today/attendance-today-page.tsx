import { useRef, useState } from "react";
import { AlertTriangle } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseAttendancePunchDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { useLastValue } from "@/hooks/use-last-value";
import type { PunchKind } from "@/features/attendance/file-upload";
import { actionBarState, earlyLeaveMinutes, messageStrip } from "@/features/attendance/today.logic";
import { useAttendanceToday } from "@/features/attendance/use.attendance";
import { useBreakSlot, usePunchSlot } from "@/features/attendance/use.attendance-commands";
import { PunchFlow } from "../punch-flow/punch-flow";
import { TodayActionBar } from "./today-action-bar";
import { TodayHeader } from "./today-header";
import { TodayTimes } from "./today-times";

type PendingEarly = { minutes: number };
/** `id` gives each run of the flow its own state: no photo, position, or challenge of an earlier run stays. */
type FlowRun = { id: number; kind: PunchKind; open: boolean };

/** The planned end of the period that the server names for the Clock Out. The client never picks a period (S10). */
function plannedEndOf(today: ResponseAttendanceTodayDTO): string | undefined {
  const named = today.next_action.occurrence_no;
  return today.periods.find((period) => period.occurrence_no === named)?.planned_end_at;
}

/**
 * The flow sheet has no trigger, so Radix cannot give the focus back (WCAG 2.4.3). The action button gets it. When that
 * button is off or gone, the page heading gets it: a heading takes the focus only with tabindex -1.
 */
function focusAfterFlow(button: HTMLElement | null) {
  if (button?.isConnected && !(button instanceof HTMLButtonElement && button.disabled)) {
    button.focus();
    return;
  }
  const heading = document.querySelector("h1");
  if (!heading) return;
  if (!heading.hasAttribute("tabindex")) heading.setAttribute("tabindex", "-1");
  heading.focus();
}

/**
 * `/me/attendance` (ui.md → Absensi): a Fiori object page in phone form. A status header, two sections, and a sticky
 * bar. The server names the button and its reason; this page shows them and opens the punch flow.
 */
export function AttendanceTodayPage() {
  usePageTitle("Absensi");
  const { data: today, isLoading, isError, refetch } = useAttendanceToday();
  const [flow, setFlow] = useState<FlowRun | null>(null);
  const [stored, setStored] = useState<ResponseAttendancePunchDTO | null>(null);
  const [early, setEarly] = useState<PendingEarly | null>(null);
  const shownEarly = useLastValue(early);
  // The attempt slots stay here, in the screen that stays mounted: a lost answer survives a close of the flow (FS12).
  const punchSlot = usePunchSlot();
  const breakSlot = useBreakSlot();
  const opener = useRef<HTMLElement | null>(null);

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

  const openFlow = (kind: PunchKind) => setFlow((last) => ({ id: (last?.id ?? 0) + 1, kind, open: true }));
  const closeFlow = () => setFlow((last) => last && { ...last, open: false });
  // The panel has left the screen: the flow unmounts, and its photo and position go with it (BR49).
  const dropFlow = () => {
    setFlow((last) => (last?.open ? last : null));
    focusAfterFlow(opener.current);
  };

  const onAction = (button: HTMLElement) => {
    opener.current = button;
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
    openFlow(bar.kind === "CLOCK_IN" ? "clock-in" : "clock-out");
  };

  const onDone = (punch: ResponseAttendancePunchDTO) => {
    setStored(punch);
    closeFlow();
  };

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
      <TodayHeader today={today} stored={stored} />
      <TodayTimes today={today} slot={breakSlot} stored={stored} />
      <TodayActionBar state={bar} onAction={onAction} />

      <ConfirmDialog
        open={early !== null}
        onOpenChange={(open) => !open && setEarly(null)}
        title="Absen Pulang lebih awal"
        description={`Kamu pulang ${shownEarly?.minutes ?? 0} menit lebih awal dari jadwal. Lanjut Absen Pulang?`}
        confirmLabel="Lanjut"
        cancelLabel="Kembali"
        onConfirm={() => openFlow("clock-out")}
      />

      {flow && (
        <PunchFlow
          key={flow.id}
          open={flow.open}
          kind={flow.kind}
          slot={punchSlot}
          maxAccuracyM={today.max_accuracy_m}
          onClose={closeFlow}
          onClosed={dropFlow}
          onDone={onDone}
        />
      )}
    </div>
  );
}
