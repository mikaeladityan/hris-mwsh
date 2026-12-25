import { useRef, useState } from "react";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { AttendanceZoneResultDTO, ResponseAttendancePunchDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { getDeviceId } from "./device-id";
import type { PunchKind } from "./file-upload";
import { POSITION_TEXT, PositionError, readPosition, type PositionReading } from "./geolocation";
import { punchRefusalText } from "./today.logic";
import { useActionAttendanceChallenge } from "./use.attendance-actions";
import { PUNCH_POST_REPLAY_CODES, useFormAttendancePunch, type PunchCommand, type PunchSlot } from "./use.attendance-commands";

// The state of the punch wizard (ui.md → Punch steps, D7). A step is a state, not a route: a reload starts again, and a
// challenge is never reused. The photo, the position, and the note live in memory only (BR49, AC73). The send is a command
// on the shared outcome layer (FS10, FS12): the attempt slot belongs to the screen that stays mounted, one key goes with each
// attempt, a lost answer keeps the key and the payload, and only a proven refusal releases the attempt.
export type PunchStep = "location" | "photo" | "confirm" | "note";

export type PunchNotice = { tone: "error" | "warning"; text: string; canResend: boolean };

export const START_FAILED_TEXT = "Absen belum bisa dimulai. Coba lagi sebentar lagi.";
export const UNKNOWN_OUTCOME_TEXT = "Absen belum diketahui berhasil atau tidak.";
export const OFFLINE_TEXT = "Absen belum terkirim. Periksa jaringan lalu coba lagi.";
const CHALLENGE_RENEWED_TEXT = "Sesi absen berakhir. Lokasi dibaca ulang.";

type UsePunchFlowOptions = {
  kind: PunchKind;
  /** The slot of the screen that stays mounted while the flow closes. */
  slot: PunchSlot;
  onDone: (punch: ResponseAttendancePunchDTO) => void;
};

/** `details.zone_result` of an error body, kept only for OUT_OF_ZONE: the note step names no other case (BR48, AC70). */
function outOfZone(error: ApiClientError): AttendanceZoneResultDTO | undefined {
  const body = error.body;
  const details = typeof body === "object" && body !== null && "details" in body ? body.details : undefined;
  const zone = typeof details === "object" && details !== null && "zone_result" in details ? details.zone_result : undefined;
  return zone === "OUT_OF_ZONE" ? "OUT_OF_ZONE" : undefined;
}

export function usePunchFlow({ kind, slot, onDone }: UsePunchFlowOptions) {
  const challengeAction = useActionAttendanceChallenge();
  const write = useFormAttendancePunch(slot, kind);

  // A lost answer survives a close (the slot is the screen's): a flow that opens on it shows Kirim Ulang, not a new location step.
  const [step, setStep] = useState<PunchStep>(() => (write.uncertain ? "confirm" : "location"));
  const [challenge, setChallenge] = useState<string | null>(null);
  const [position, setPosition] = useState<PositionReading | null>(null);
  const [photo, setPhotoState] = useState<File | null>(null);
  const [refusal, setRefusal] = useState<PunchNotice | null>(null);
  const [offline, setOffline] = useState(false);
  const [noteZone, setNoteZone] = useState<AttendanceZoneResultDTO | undefined>(undefined);
  const [locating, setLocating] = useState(false);
  const noteRef = useRef<string | undefined>(undefined);
  const noteRequiredRef = useRef(false);

  /** The challenge first, then the position (api.md). Returns whether both are ready. */
  const begin = async (): Promise<boolean> => {
    setRefusal(null);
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
      setRefusal({ tone: "error", text, canResend: false });
      return false;
    } finally {
      setLocating(false);
    }
  };

  const goToPhoto = () => setStep("photo");
  const goToConfirm = () => setStep("confirm");
  const setPhoto = (file: File | null) => setPhotoState(file);
  const goBack = () => setStep((current) => (current === "confirm" ? "photo" : current === "note" ? "confirm" : "location"));

  /**
   * A proven refusal stored nothing: the attempt is released, and the screen moves on. A first send is proven by any
   * confirmed answer; a resend only by a code of the checks after the replay check (`PUNCH_POST_REPLAY_CODES`). Everything
   * else leaves the attempt uncertain, and the layer keeps the key and the payload for Kirim Ulang.
   */
  const handleFailure = async (error: unknown, resend: boolean): Promise<void> => {
    const code = apiErrorCode(error);
    const proven =
      error instanceof ApiClientError &&
      (resend ? PUNCH_POST_REPLAY_CODES.includes(code ?? "") : classifyMutationOutcome(error) === "failure");
    if (!proven) {
      setOffline(typeof navigator !== "undefined" && navigator.onLine === false);
      return;
    }
    write.settle();
    if (code === "NOTE_REQUIRED") {
      noteRequiredRef.current = true;
      setNoteZone(outOfZone(error));
      setStep("note");
      return;
    }
    if (code === "CHALLENGE_INVALID" && photo !== null) {
      // The 120 seconds passed while the person typed: a new challenge and a new reading, then a new send (api.md step 6).
      if (await begin()) {
        setStep(noteRequiredRef.current ? "note" : "confirm");
        setRefusal({ tone: "warning", text: CHALLENGE_RENEWED_TEXT, canResend: false });
      } else {
        setStep("location");
      }
      return;
    }
    setRefusal({ tone: "error", text: punchRefusalText(code), canResend: false });
    if (code === "LOW_ACCURACY" || code === "CHALLENGE_INVALID") setStep("location");
  };

  /** Sends the punch. `note` comes from the step Catatan. The client sends no time, zone result, employee, or period. */
  const send = async (note?: string): Promise<void> => {
    if (challenge === null || position === null || photo === null) return;
    if (note !== undefined) noteRef.current = note;
    const command: PunchCommand = {
      photo,
      challenge,
      ...position,
      device_id: getDeviceId(),
      ...(noteRef.current !== undefined ? { note: noteRef.current } : {}),
    };
    setRefusal(null);
    setOffline(false);
    try {
      const result = await write.submit(command);
      if (result.sent) onDone(result.response);
    } catch (error) {
      await handleFailure(error, false);
    }
  };

  /** Kirim Ulang: the same payload with the same key, so a stored punch comes back as a replay. */
  const resend = async (): Promise<void> => {
    setRefusal(null);
    try {
      const result = await write.resend();
      if (result.sent) onDone(result.response);
    } catch (error) {
      await handleFailure(error, true);
    }
  };

  // A lost answer shows until a resend settles it; it is derived from the layer, so it survives a close of the flow.
  const uncertainNotice: PunchNotice | null = write.uncertain
    ? { tone: "warning", text: offline ? OFFLINE_TEXT : UNKNOWN_OUTCOME_TEXT, canResend: true }
    : null;

  return {
    step,
    challenge,
    position,
    photo,
    notice: refusal ?? uncertainNotice,
    noteZone,
    locating,
    sending: write.isSaving,
    /** True while the answer of a send is lost: a close asks the DS-M07 question (never a silent drop). */
    uncertain: write.uncertain,
    begin,
    goToPhoto,
    goToConfirm,
    goBack,
    setPhoto,
    send,
    resend,
  };
}
