import { useEffect, useRef, useState } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { ResponseAttendancePunchDTO } from "@/lib/contract-types";
import { CloseUncertainDialog } from "@/features/settings/components/uncertain-outcome";
import { cn } from "@/lib/utils";
import type { PunchKind } from "@/features/attendance/file-upload";
import type { PunchSlot } from "@/features/attendance/use.attendance-commands";
import { usePunchFlow, type PunchStep } from "@/features/attendance/use.attendance-punch-flow";
import { ConfirmStep, LocationStep, NoteStep, PhotoStep } from "./punch-steps";

type PunchFlowProps = {
  open: boolean;
  kind: PunchKind;
  /** The attempt slot of the screen that stays mounted: a lost answer survives a close of the flow (FS12). */
  slot: PunchSlot;
  /** The accuracy limit that the server returns in `GET /me/today`. */
  maxAccuracyM: number | undefined;
  onClose: () => void;
  /** The panel has left the screen. The parent unmounts the flow here and returns the focus (the sheet has no trigger). */
  onClosed: () => void;
  onDone: (punch: ResponseAttendancePunchDTO) => void;
};

const TITLES: Record<PunchKind, string> = { "clock-in": "Absen Masuk", "clock-out": "Absen Pulang" };
const STEP_NUMBER: Record<Exclude<PunchStep, "note">, number> = { location: 1, photo: 2, confirm: 3 };
const STEP_ORDER: Record<PunchStep, number> = { ...STEP_NUMBER, note: 4 };
const STEP_NAMES: Record<PunchStep, string> = { location: "Lokasi", photo: "Foto", confirm: "Konfirmasi", note: "Catatan Absen" };

/**
 * The punch wizard in one full-screen sheet (ui.md → Punch steps): Lokasi, Foto, Konfirmasi, and Catatan only when the
 * server answers NOTE_REQUIRED. A step is a state, not a route: a reload starts again, and a challenge is never reused.
 * While the answer of a send is lost, a close asks the DS-M07 question and never drops the attempt silently.
 */
export function PunchFlow({ open, kind, slot, maxAccuracyM, onClose, onClosed, onDone }: PunchFlowProps) {
  const flow = usePunchFlow({ kind, slot, onDone });
  const { begin, uncertain } = flow;
  const started = useRef(false);
  const [askClose, setAskClose] = useState(false);

  // The side that a new step comes from. The first step has none: it arrives with the panel.
  const [shown, setShown] = useState<{ step: PunchStep; direction?: "forward" | "back" }>({ step: flow.step });
  if (shown.step !== flow.step) {
    setShown({ step: flow.step, direction: STEP_ORDER[flow.step] > STEP_ORDER[shown.step] ? "forward" : "back" });
  }

  // The challenge comes first, then the position (api.md). The flow asks once when it opens, unless it opens on a lost answer.
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    if (!uncertain) void begin();
  }, [begin, uncertain]);

  const requestClose = () => {
    if (flow.sending) return;
    if (uncertain) setAskClose(true);
    else onClose();
  };

  // The step Catatan comes after the three steps, so every segment is full.
  const reached = flow.step === "note" ? 3 : STEP_NUMBER[flow.step];
  const progress = flow.step === "note" ? "Langkah tambahan" : `Langkah ${STEP_NUMBER[flow.step]} dari 3`;

  return (
    <Sheet open={open} onOpenChange={(next) => !next && requestClose()}>
      <SheetContent
        side="bottom"
        className="attendance-surface mx-auto h-dvh max-w-md gap-0 overflow-x-hidden overflow-y-auto pb-[env(safe-area-inset-bottom)]"
        aria-describedby={undefined}
        // A leaving panel takes no tap and no key: the punch is sent once.
        inert={!open}
        // The sheet has no trigger, so Radix has no element to give the focus back to. The parent returns it (onClosed).
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onClosed();
        }}
      >
        <SheetHeader>
          <SheetTitle className="text-xl">{TITLES[kind]}</SheetTitle>
          <SheetDescription>
            {progress} · {STEP_NAMES[flow.step]}
          </SheetDescription>
          <div aria-hidden="true" className="mt-1 flex gap-1.5">
            {[1, 2, 3].map((segment) => (
              <span key={segment} className="h-1 flex-1 overflow-hidden rounded-full bg-border">
                <span className={cn("punch-progress block h-full origin-left bg-primary", segment > reached && "scale-x-0")} />
              </span>
            ))}
          </div>
        </SheetHeader>
        <div data-testid="punch-steps" data-direction={shown.direction} className="flex flex-1 flex-col gap-3 p-4">
          {flow.notice && (
            <Alert variant={flow.notice.tone === "error" ? "destructive" : "warning"}>
              <AlertDescription className="flex flex-col items-start gap-2">
                <span>{flow.notice.text}</span>
                {flow.notice.canResend && (
                  <div className="flex flex-wrap items-center gap-2">
                    <Button type="button" variant="outline" className="h-11 rounded-md" disabled={flow.sending} onClick={() => void flow.resend()}>
                      Kirim Ulang
                    </Button>
                    <Button type="button" variant="ghost" className="h-11 rounded-md" disabled aria-disabled="true">
                      Ajukan Koreksi (Segera hadir)
                    </Button>
                  </div>
                )}
              </AlertDescription>
            </Alert>
          )}

          {flow.step === "location" && (
            <LocationStep
              position={flow.position}
              locating={flow.locating}
              maxAccuracyM={maxAccuracyM}
              onRetry={() => void flow.begin()}
              onNext={flow.goToPhoto}
            />
          )}
          {flow.step === "photo" && <PhotoStep photo={flow.photo} onCapture={flow.setPhoto} onNext={flow.goToConfirm} />}
          {flow.step === "confirm" && !uncertain && (
            <ConfirmStep position={flow.position} maxAccuracyM={maxAccuracyM} sending={flow.sending} onSend={() => void flow.send()} />
          )}
          {flow.step === "note" && (
            <NoteStep
              zone={flow.noteZone}
              sending={flow.sending}
              onSend={(note) => void flow.send(note)}
              onBack={uncertain ? undefined : flow.goBack}
            />
          )}

          <div className={cn("flex justify-start gap-2", uncertain && "mt-auto")}>
            {flow.step !== "location" && flow.step !== "note" && !uncertain && (
              <Button type="button" variant="ghost" className="h-11 rounded-md" onClick={flow.goBack} disabled={flow.sending}>
                Kembali
              </Button>
            )}
            <Button type="button" variant="ghost" className="h-11 rounded-md" onClick={requestClose} disabled={flow.sending}>
              Batal
            </Button>
          </div>
        </div>
        <CloseUncertainDialog
          open={askClose}
          onOpenChange={setAskClose}
          onClose={() => {
            setAskClose(false);
            onClose();
          }}
        />
      </SheetContent>
    </Sheet>
  );
}
