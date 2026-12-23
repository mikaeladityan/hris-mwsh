import { useEffect, useRef, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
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
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-foreground" aria-live="polite" data-testid="location-status">
        {locating ? "Membaca lokasi..." : (verdict?.text ?? "Lokasi belum terbaca.")}
      </p>
      <div className="flex gap-2">
        <Button type="button" variant="outline" onClick={onRetry} disabled={locating}>
          Coba Lagi
        </Button>
        <Button type="button" onClick={onNext} disabled={locating || !verdict?.ok}>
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
      <div className="flex flex-col gap-3">
        {previewUrl && <img src={previewUrl} alt="Foto absen" className="w-full rounded-md border border-border" />}
        <div className="flex gap-2">
          <Button type="button" variant="outline" onClick={() => onCapture(null)}>
            Ulangi Foto
          </Button>
          <Button type="button" onClick={onNext}>
            Lanjut
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      {failure ? (
        <Alert variant="destructive">
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      ) : (
        <video ref={videoRef} autoPlay playsInline muted aria-label="Pratinjau kamera" className="w-full rounded-md border border-border bg-muted" />
      )}
      <div className="flex gap-2">
        {failure ? (
          <Button type="button" variant="outline" onClick={() => setAttempt((count) => count + 1)}>
            Coba Lagi
          </Button>
        ) : (
          <Button type="button" onClick={shoot} disabled={capturingNow}>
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

export function ConfirmStep({ position, maxAccuracyM, sending, onSend }: ConfirmStepProps) {
  const verdict = position ? accuracyVerdict(position.accuracy_m, maxAccuracyM) : null;
  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-col gap-1.5 text-sm text-foreground">
        <li>Waktu absen dicatat dari jam server.</li>
        {verdict && <li>Lokasi: {verdict.text}</li>}
        <li>Foto: sudah diambil</li>
      </ul>
      <Button type="button" onClick={onSend} disabled={sending}>
        {sending ? "Mengirim..." : "Kirim Absen"}
      </Button>
    </div>
  );
}

// ── Step 4: Catatan (only after NOTE_REQUIRED) ────────────────────────────────
type NoteStepProps = { zone: AttendanceZoneResultDTO | undefined; sending: boolean; onSend: (note: string) => void };

/** The note stays plain text: it is a textarea value and is never rendered as HTML (AC69). */
export function NoteStep({ zone, sending, onSend }: NoteStepProps) {
  const form = useForm<AttendancePunchNoteFormValues>({
    resolver: zodResolver(AttendancePunchNoteSchema),
    defaultValues: { note: "" },
  });
  return (
    <Form methods={form} noValidate onSubmit={form.handleSubmit((values) => onSend(values.note))} className="flex flex-col gap-3">
      <p className="text-sm text-foreground">{noteStepText(zone)}</p>
      <TextareaForm
        name="note"
        control={form.control}
        label="Catatan Absen"
        maxLength={500}
        required
        error={form.formState.errors.note}
      />
      <Button type="submit" disabled={sending}>
        {sending ? "Mengirim..." : "Kirim Absen"}
      </Button>
    </Form>
  );
}
