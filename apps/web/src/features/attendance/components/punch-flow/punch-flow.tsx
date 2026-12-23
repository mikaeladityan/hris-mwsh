import { useEffect, useRef, useState } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { ResponseAttendancePunchDTO } from "@/lib/contract-types";
import { CloseUncertainDialog } from "@/features/settings/components/uncertain-outcome";
import type { PunchKind } from "@/features/attendance/file-upload";
import type { PunchSlot } from "@/features/attendance/use.attendance-commands";
import { usePunchFlow, type PunchStep } from "@/features/attendance/use.attendance-punch-flow";
import { ConfirmStep, LocationStep, NoteStep, PhotoStep } from "./punch-steps";

type PunchFlowProps = {
  kind: PunchKind;
  /** The attempt slot of the screen that stays mounted: a lost answer survives a close of the flow (FS12). */
  slot: PunchSlot;
  /** The accuracy limit that the server returns in `GET /me/today`. */
  maxAccuracyM: number | undefined;
  onClose: () => void;
  onDone: (punch: ResponseAttendancePunchDTO) => void;
};

const TITLES: Record<PunchKind, string> = { "clock-in": "Absen Masuk", "clock-out": "Absen Pulang" };
const STEP_NUMBER: Record<Exclude<PunchStep, "note">, number> = { location: 1, photo: 2, confirm: 3 };
const STEP_NAMES: Record<PunchStep, string> = { location: "Lokasi", photo: "Foto", confirm: "Konfirmasi", note: "Catatan Absen" };

/**
 * The punch wizard in one full-screen sheet (ui.md → Punch steps): Lokasi, Foto, Konfirmasi, and Catatan only when the
 * server answers NOTE_REQUIRED. A step is a state, not a route: a reload starts again, and a challenge is never reused.
 * While the answer of a send is lost, a close asks the DS-M07 question and never drops the attempt silently.
 */
export function PunchFlow({ kind, slot, maxAccuracyM, onClose, onDone }: PunchFlowProps) {
  const flow = usePunchFlow({ kind, slot, onDone });
  const { begin, uncertain } = flow;
  const started = useRef(false);
  const [askClose, setAskClose] = useState(false);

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

  const progress = flow.step === "note" ? "Langkah tambahan" : `Langkah ${STEP_NUMBER[flow.step]} dari 3`;

  return (
    <Sheet open onOpenChange={(open) => !open && requestClose()}>
      <SheetContent side="bottom" className="mx-auto h-dvh max-w-md gap-0 overflow-auto" aria-describedby={undefined}>
        <SheetHeader>
          <SheetTitle>{TITLES[kind]}</SheetTitle>
          <SheetDescription>
            {progress} · {STEP_NAMES[flow.step]}
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-col gap-4 p-4">
          {flow.notice && (
            <Alert variant={flow.notice.tone === "error" ? "destructive" : "warning"}>
              <AlertDescription className="flex flex-col items-start gap-2">
                <span>{flow.notice.text}</span>
                {flow.notice.canResend && (
                  <div className="flex flex-wrap items-center gap-2">
                    <Button type="button" variant="outline" size="sm" disabled={flow.sending} onClick={() => void flow.resend()}>
                      Kirim Ulang
                    </Button>
                    <Button type="button" variant="ghost" size="sm" disabled aria-disabled="true">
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
          {flow.step === "note" && <NoteStep zone={flow.noteZone} sending={flow.sending} onSend={(note) => void flow.send(note)} />}

          <div className="flex gap-2">
            {flow.step !== "location" && !uncertain && (
              <Button type="button" variant="ghost" onClick={flow.goBack} disabled={flow.sending}>
                Kembali
              </Button>
            )}
            <Button type="button" variant="ghost" onClick={requestClose} disabled={flow.sending}>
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
