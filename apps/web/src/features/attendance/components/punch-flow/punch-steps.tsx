import { useEffect, useRef, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { Camera, CircleCheck, Clock, MapPin, TriangleAlert } from "lucide-react";
import { useForm } from "react-hook-form";
import { AttendancePunchNoteSchema, type AttendancePunchNoteFormValues } from "@hris/shared/attendance/note.schema";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import type { AttendanceZoneResultDTO } from "@/lib/contract-types";
import { CAMERA_TEXT, CameraError, captureFrame, closeCamera, openCamera } from "@/features/attendance/camera";
import type { PositionReading } from "@/features/attendance/geolocation";
import { accuracyVerdict, noteStepText } from "@/features/attendance/today.logic";
import { cn } from "@/lib/utils";

// The layout of a step: the content, then its actions at the bottom in reach of the thumb (DESIGN.md → Punch flow).
const STEP = "punch-step flex flex-1 flex-col gap-5";
const ACTIONS = "mt-auto flex flex-wrap gap-3";
const SECONDARY = "h-12 flex-1 rounded-md";
const PRIMARY = "h-12 flex-2 rounded-md text-base";

/** Rings around a pin. Not a map: they claim no position. They pulse only while the position loads. The size is in px: large text must not stretch them. */
function LocationRings({ active }: { active: boolean }) {
  return (
    <div aria-hidden="true" className="mx-auto grid size-[256px] place-items-center rounded-full bg-muted">
      <div className={cn("grid size-[176px] place-items-center rounded-full bg-ring/25", active && "animate-pulse motion-reduce:animate-none")}>
        <div className="grid size-[112px] place-items-center rounded-full bg-ring/40">
          <div className="grid size-[64px] place-items-center rounded-full bg-primary text-primary-foreground">
            <MapPin className="size-[32px]" />
          </div>
        </div>
      </div>
    </div>
  );
}

// ── Step 1: Lokasi ────────────────────────────────────────────────────────────
type LocationStepProps = {
  position: PositionReading | null;
  locating: boolean;
  maxAccuracyM: number | undefined;
  onRetry: () => void;
  onNext: () => void;
};

/** The limit is the Settings value that the server returns: the screen never hard-codes it (BR6, BR36). */
export function LocationStep({ position, locating, maxAccuracyM, onRetry, onNext }: LocationStepProps) {
  const verdict = position ? accuracyVerdict(position.accuracy_m, maxAccuracyM) : null;
  // The result comes in once, after a wait on this step. A step that opens on a known position shows it at once.
  const [waited, setWaited] = useState(locating);
  if (locating && !waited) setWaited(true);
  const VerdictIcon = verdict?.ok ? CircleCheck : TriangleAlert;
  return (
    <div className={STEP}>
      <LocationRings active={locating} />
      <p
        className={cn("flex items-center justify-center gap-2 text-center text-base font-semibold text-foreground", waited && !locating && "punch-result")}
        aria-live="polite"
        data-testid="location-status"
      >
        {!locating && verdict && <VerdictIcon className={cn("size-5 shrink-0", verdict.ok ? "text-success" : "text-warning")} aria-hidden="true" />}
        {locating ? "Membaca lokasi..." : (verdict?.text ?? "Lokasi belum terbaca.")}
      </p>
      <div className={ACTIONS}>
        <Button type="button" variant="outline" className={SECONDARY} onClick={onRetry} disabled={locating}>
          Coba Lagi
        </Button>
        <Button type="button" className={PRIMARY} onClick={onNext} disabled={locating || !verdict?.ok}>
          Lanjut
        </Button>
      </div>
    </div>
  );
}

// ── Step 2: Foto ──────────────────────────────────────────────────────────────
type PhotoStepProps = { photo: File | null; onCapture: (file: File | null) => void; onNext: () => void };

/** A live preview and one shutter. No file input and no gallery (BR37, AC49). The photo stays in memory. */
export function PhotoStep({ photo, onCapture, onNext }: PhotoStepProps) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);

  useEffect(() => {
    if (photo) return;
    let cancelled = false;
    setFailure(null);
    openCamera()
      .then((stream) => {
        if (cancelled) return closeCamera(stream);
        streamRef.current = stream;
        if (videoRef.current) videoRef.current.srcObject = stream;
      })
      .catch((error: unknown) => setFailure(CAMERA_TEXT[error instanceof CameraError ? error.reason : "UNAVAILABLE"]));
    return () => {
      cancelled = true;
      closeCamera(streamRef.current);
      streamRef.current = null;
    };
  }, [photo, attempt]);

  useEffect(() => {
    if (!photo) return;
    const url = URL.createObjectURL(photo);
    setPreviewUrl(url);
    return () => URL.revokeObjectURL(url);
  }, [photo]);

  // One capture at a time (FU04): the shutter is off while a capture runs, and a result that arrives after the step is left,
  // or after another capture has begun, is dropped, so a slow earlier capture never overwrites a later one.
  const capturing = useRef(false);
  const mounted = useRef(true);
  const [capturingNow, setCapturingNow] = useState(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const shoot = () => {
    if (!videoRef.current || capturing.current) return;
    capturing.current = true;
    setCapturingNow(true);
    captureFrame(videoRef.current)
      .then((file) => {
        if (mounted.current) onCapture(file);
      })
      .catch(() => {
        if (mounted.current) setFailure(CAMERA_TEXT.UNAVAILABLE);
      })
      .finally(() => {
        capturing.current = false;
        if (mounted.current) setCapturingNow(false);
      });
  };

  if (photo) {
    return (
      <div className={STEP}>
        {previewUrl && <img src={previewUrl} alt="Foto absen" className="w-full rounded-md" />}
        <div className={ACTIONS}>
          <Button type="button" variant="outline" className={SECONDARY} onClick={() => onCapture(null)}>
            Ulangi Foto
          </Button>
          <Button type="button" className={PRIMARY} onClick={onNext}>
            Lanjut
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className={STEP}>
      {failure ? (
        <Alert variant="destructive">
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      ) : (
        <video ref={videoRef} autoPlay playsInline muted aria-label="Pratinjau kamera" className="w-full rounded-md bg-muted" />
      )}
      <div className={ACTIONS}>
        {failure ? (
          <Button type="button" variant="outline" className={SECONDARY} onClick={() => setAttempt((count) => count + 1)}>
            Coba Lagi
          </Button>
        ) : (
          <Button type="button" className={PRIMARY} onClick={shoot} disabled={capturingNow}>
            <Camera className="size-5" aria-hidden="true" />
            {capturingNow ? "Mengambil..." : "Ambil Foto"}
          </Button>
        )}
      </div>
    </div>
  );
}

// ── Step 3: Konfirmasi ────────────────────────────────────────────────────────
type ConfirmStepProps = {
  position: PositionReading | null;
  maxAccuracyM: number | undefined;
  sending: boolean;
  onSend: () => void;
};

const CONFIRM_ROW = "flex min-h-14 items-center gap-3 px-4 py-3";
const CONFIRM_ICON = "size-5 shrink-0 text-primary";

export function ConfirmStep({ position, maxAccuracyM, sending, onSend }: ConfirmStepProps) {
  const verdict = position ? accuracyVerdict(position.accuracy_m, maxAccuracyM) : null;
  return (
    <div className={STEP}>
      <ul className="flex flex-col divide-y divide-border rounded-md bg-card text-sm shadow-card">
        <li className={CONFIRM_ROW}>
          <Clock className={CONFIRM_ICON} aria-hidden="true" />
          <span>Waktu absen dicatat dari jam server.</span>
        </li>
        {verdict && (
          <li className={CONFIRM_ROW}>
            <MapPin className={CONFIRM_ICON} aria-hidden="true" />
            <span>Lokasi: {verdict.text}</span>
          </li>
        )}
        <li className={CONFIRM_ROW}>
          <Camera className={CONFIRM_ICON} aria-hidden="true" />
          <span>Foto: sudah diambil</span>
        </li>
      </ul>
      <div className={ACTIONS}>
        <Button type="button" className={PRIMARY} onClick={onSend} disabled={sending}>
          {sending ? "Mengirim..." : "Kirim Absen"}
        </Button>
      </div>
    </div>
  );
}

// ── Step 4: Catatan (only after NOTE_REQUIRED) ────────────────────────────────
type NoteStepProps = {
  zone: AttendanceZoneResultDTO | undefined;
  sending: boolean;
  onSend: (note: string) => void;
  /** Kembali sits left of the primary action in one row (attendance DESIGN.md → Punch flow). */
  onBack?: () => void;
};

/** The note stays plain text: it is a textarea value and is never rendered as HTML (AC69). */
export function NoteStep({ zone, sending, onSend, onBack }: NoteStepProps) {
  const form = useForm<AttendancePunchNoteFormValues>({
    resolver: zodResolver(AttendancePunchNoteSchema),
    defaultValues: { note: "" },
  });
  return (
    <Form methods={form} noValidate onSubmit={form.handleSubmit((values) => onSend(values.note))} className={STEP}>
      <p className="text-sm text-foreground">{noteStepText(zone)}</p>
      <TextareaForm
        name="note"
        control={form.control}
        label="Catatan Absen"
        maxLength={500}
        required
        error={form.formState.errors.note}
      />
      <div className={ACTIONS}>
        {onBack && (
          <Button type="button" variant="ghost" className={SECONDARY} onClick={onBack} disabled={sending}>
            Kembali
          </Button>
        )}
        <Button type="submit" className={PRIMARY} disabled={sending}>
          {sending ? "Mengirim..." : "Kirim Absen"}
        </Button>
      </div>
    </Form>
  );
}
