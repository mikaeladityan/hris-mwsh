import { useRef, useState } from "react";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { AttendanceZoneResultDTO, ResponseAttendancePunchDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { getDeviceId } from "./device-id";
import { POSITION_TEXT, PositionError, readPosition, type PositionReading } from "./geolocation";
import type { PunchInput, PunchKind } from "./punch-upload";
import { punchRefusalText } from "./today.logic";
import { useActionAttendanceChallenge, useActionAttendancePunch } from "./use.attendance-actions";

// The state of the punch wizard (ui.md → Punch steps, D7). A step is a state, not a route: a reload starts again, and a
// challenge is never reused. The photo, the position, and the note live in memory only (BR49, AC73).
export type PunchStep = "location" | "photo" | "confirm" | "note";

export type PunchNotice = { tone: "error" | "warning"; text: string; canResend: boolean };

export const START_FAILED_TEXT = "Absen belum bisa dimulai. Coba lagi sebentar lagi.";
export const UNKNOWN_OUTCOME_TEXT = "Absen belum diketahui berhasil atau tidak.";
export const OFFLINE_TEXT = "Absen belum terkirim. Periksa jaringan lalu coba lagi.";
const CHALLENGE_RENEWED_TEXT = "Sesi absen berakhir. Lokasi dibaca ulang.";

type UsePunchFlowOptions = { kind: PunchKind; onDone: (punch: ResponseAttendancePunchDTO) => void };

/** `zone_result` of an error body, kept only for OUT_OF_ZONE: the note step names no other case (BR48, AC70). */
function outOfZone(error: ApiClientError): AttendanceZoneResultDTO | undefined {
  const body = error.body;
  const zone = typeof body === "object" && body !== null && "zone_result" in body ? body.zone_result : undefined;
  return zone === "OUT_OF_ZONE" ? "OUT_OF_ZONE" : undefined;
}

export function usePunchFlow({ kind, onDone }: UsePunchFlowOptions) {
  const challengeAction = useActionAttendanceChallenge();
  const punchAction = useActionAttendancePunch();

  const [step, setStep] = useState<PunchStep>("location");
  const [challenge, setChallenge] = useState<string | null>(null);
  const [position, setPosition] = useState<PositionReading | null>(null);
  const [photo, setPhotoState] = useState<File | null>(null);
  const [notice, setNotice] = useState<PunchNotice | null>(null);
  const [noteZone, setNoteZone] = useState<AttendanceZoneResultDTO | undefined>(undefined);
  const [locating, setLocating] = useState(false);
  const [sending, setSending] = useState(false);

  // One key for the whole open flow: a NOTE_REQUIRED resend, a renewed challenge, and Kirim Ulang all reuse it (BR4, S11).
  const keyRef = useRef<string | null>(null);
  const noteRef = useRef<string | undefined>(undefined);
  const noteRequiredRef = useRef(false);
  const lastInputRef = useRef<PunchInput | null>(null);

  /** The challenge first, then the position (api.md → The challenge flow). Returns whether both are ready. */
  const begin = async (): Promise<boolean> => {
    setNotice(null);
    setLocating(true);
    setChallenge(null);
    setPosition(null);
    try {
      const issued = await challengeAction.mutateAsync();
      setChallenge(issued.challenge);
      setPosition(await readPosition());
      return true;
    } catch (error) {
      const text = error instanceof PositionError ? POSITION_TEXT[error.reason] : START_FAILED_TEXT;
      setNotice({ tone: "error", text, canResend: false });
      return false;
    } finally {
      setLocating(false);
    }
  };

  const goToPhoto = () => setStep("photo");
  const goToConfirm = () => setStep("confirm");
  const setPhoto = (file: File | null) => setPhotoState(file);
  const goBack = () => setStep((current) => (current === "confirm" ? "photo" : current === "note" ? "confirm" : "location"));

  const handleFailure = async (error: unknown): Promise<void> => {
    const code = apiErrorCode(error);
    if (error instanceof ApiClientError && classifyMutationOutcome(error) === "failure") {
      if (code === "NOTE_REQUIRED") {
        noteRequiredRef.current = true;
        setNoteZone(outOfZone(error));
        setStep("note");
        return;
      }
      if (code === "CHALLENGE_INVALID" && lastInputRef.current !== null && photo !== null) {
        // The 120 seconds passed while the person typed: a new challenge and a new reading, then the same key (api.md step 6).
        if (await begin()) {
          setStep(noteRequiredRef.current ? "note" : "confirm");
          setNotice({ tone: "warning", text: CHALLENGE_RENEWED_TEXT, canResend: false });
        } else {
          setStep("location");
        }
        return;
      }
      // A confirmed refusal stored nothing, so the next try takes a new key.
      keyRef.current = null;
      lastInputRef.current = null;
      setNotice({ tone: "error", text: punchRefusalText(code), canResend: false });
      if (code === "LOW_ACCURACY" || code === "CHALLENGE_INVALID") setStep("location");
      return;
    }
    // A lost answer is not a failure: the punch may be stored. Kirim Ulang sends the same key and the same photo (AC4, AC42).
    const offline = typeof navigator !== "undefined" && navigator.onLine === false;
    setNotice({ tone: "warning", text: offline ? OFFLINE_TEXT : UNKNOWN_OUTCOME_TEXT, canResend: true });
  };

  const submit = async (input: PunchInput): Promise<void> => {
    setNotice(null);
    setSending(true);
    try {
      const punch = await punchAction.mutateAsync({ kind, input });
      keyRef.current = null;
      lastInputRef.current = null;
      onDone(punch);
    } catch (error) {
      await handleFailure(error);
    } finally {
      setSending(false);
    }
  };

  /** Sends the punch. `note` comes from the step Catatan. The client sends no time, zone result, employee, or period. */
  const send = async (note?: string): Promise<void> => {
    if (challenge === null || position === null || photo === null) return;
    keyRef.current ??= crypto.randomUUID();
    if (note !== undefined) noteRef.current = note;
    const input: PunchInput = {
      photo,
      challenge,
      ...position,
      device_id: getDeviceId(),
      idempotency_key: keyRef.current,
      ...(noteRef.current !== undefined ? { note: noteRef.current } : {}),
    };
    lastInputRef.current = input;
    await submit(input);
  };

  /** Kirim Ulang: the same payload with the same key, so a stored punch comes back as a replay. */
  const resend = async (): Promise<void> => {
    if (lastInputRef.current === null) return;
    await submit(lastInputRef.current);
  };

  return {
    step,
    challenge,
    position,
    photo,
    notice,
    noteZone,
    locating,
    sending,
    begin,
    goToPhoto,
    goToConfirm,
    goBack,
    setPhoto,
    send,
    resend,
  };
}
