import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type {
  AttendanceGeofenceExceptionRowDTO,
  AttendanceGeofenceVersionDTO,
  RequestAttendanceAbsenceDTO,
  RequestAttendanceCorrectionDTO,
  RequestAttendanceGeofenceExceptionCancelDTO,
  RequestAttendanceGeofenceExceptionCreateDTO,
  RequestAttendanceGeofenceVersionCancelDTO,
  RequestAttendanceGeofenceVersionCreateDTO,
  ResponseAttendanceBreakDTO,
  ResponseAttendancePunchDTO,
  ResponseAttendanceRecordDetailDTO,
} from "@/lib/contract-types";
import { ATTENDANCE_KEY } from "./attendance.queries";
import * as attendanceService from "./attendance.service";
import type { PunchInput, PunchKind } from "./file-upload";

// WRITE with an idempotency key (FS10, FS12): the punch, a break, a correction, an absence, a version of Titik Absen, an
// exception, and their cancels. The outcome layer holds one attempt in a slot of the component that stays mounted, adds one
// key for each attempt, and resends a lost answer with the same key and payload.
//
// Resend codes of the HR commands: none. `api.md` gives the order of the checks only for the punch. For the other commands
// no code is proven to come only after the replay check, so a rejected resend stays uncertain. Revisit at the integration
// review with the Go routes of the `be` track.
const POST_REPLAY_CODES: readonly string[] = [];

/**
 * The codes of a punch that the API raises only after the key lookup (`api.md` → The challenge flow, step 4: "key lookup,
 * privacy notice, planned work and window, accuracy, challenge, then the flags"). A resend that gets one of them proves that
 * the first send stored nothing: the key lookup found no punch, and a replay would have returned the stored one. The route
 * validator (`VALIDATION_ERROR`), the rate limit, the size check, and `IDEMPOTENCY_CONFLICT` (a release code) come before or
 * outside that proof, so they are not in the list.
 */
export const PUNCH_POST_REPLAY_CODES: readonly string[] = [
  "PRIVACY_NOT_ACKNOWLEDGED",
  "NO_PLANNED_WORK",
  "DAY_OFF",
  "OUTSIDE_EMPLOYMENT",
  "NO_GEOFENCE",
  "OUTSIDE_WINDOW",
  "LOW_ACCURACY",
  "CHALLENGE_INVALID",
  "NOTE_REQUIRED",
  "SUSPICIOUS_PUNCH",
  "ALREADY_CLOCKED_IN",
  "NOT_CLOCKED_IN",
  "RECORD_CLOSED",
];
// The API answers 409 with this code when a key meets another body (`attendance/api.md` error cases).
const RELEASE_CODES = ["IDEMPOTENCY_CONFLICT"] as const;
const DEPENDENTS = [ATTENDANCE_KEY] as const;

/** The command without its key: the outcome layer adds one `idempotency_key` for each attempt. */
export type CorrectionCommand = Omit<RequestAttendanceCorrectionDTO, "idempotency_key">;
export type AbsenceCommand = Omit<RequestAttendanceAbsenceDTO, "idempotency_key">;
export type GeofenceVersionCommand = Omit<RequestAttendanceGeofenceVersionCreateDTO, "idempotency_key">;
export type GeofenceExceptionCommand = Omit<RequestAttendanceGeofenceExceptionCreateDTO, "idempotency_key">;

type RecordTarget = { recordId: string };
type AbsenceTarget = { employeeId: string; workDate: string; occurrenceNo: number };
type LocationTarget = { locationId: string };
type ExceptionTarget = { scope: "geofence-exception" };

export type CorrectionSlot = SessionCommandSlot<CorrectionCommand, RecordTarget>;
export type AbsenceSlot = SessionCommandSlot<AbsenceCommand, AbsenceTarget>;
export type GeofenceVersionSlot = SessionCommandSlot<GeofenceVersionCommand, LocationTarget>;
export type GeofenceExceptionSlot = SessionCommandSlot<GeofenceExceptionCommand, ExceptionTarget>;

/** Call these in the component that stays mounted while the panel or the page shows (FS12). */
export const useCorrectionSlot = (): CorrectionSlot => useCommandAttemptSlot<CorrectionCommand, SessionCommandIdentity, RecordTarget>();
export const useAbsenceSlot = (): AbsenceSlot => useCommandAttemptSlot<AbsenceCommand, SessionCommandIdentity, AbsenceTarget>();
export const useGeofenceVersionSlot = (): GeofenceVersionSlot =>
  useCommandAttemptSlot<GeofenceVersionCommand, SessionCommandIdentity, LocationTarget>();
export const useGeofenceExceptionSlot = (): GeofenceExceptionSlot =>
  useCommandAttemptSlot<GeofenceExceptionCommand, SessionCommandIdentity, ExceptionTarget>();

// ── Employee, own rows: the punch and the breaks ──────────────────────────────
/** The punch without its key. It holds the photo, so the slot keeps it in memory only (BR49). */
export type PunchCommand = Omit<PunchInput, "idempotency_key">;
export type BreakCommand = { kind: "start" | "end" };
type PunchTarget = { kind: PunchKind };
type BreakTarget = { scope: "break" };

export type PunchSlot = SessionCommandSlot<PunchCommand, PunchTarget>;
export type BreakSlot = SessionCommandSlot<BreakCommand, BreakTarget>;
export const usePunchSlot = (): PunchSlot => useCommandAttemptSlot<PunchCommand, SessionCommandIdentity, PunchTarget>();
export const useBreakSlot = (): BreakSlot => useCommandAttemptSlot<BreakCommand, SessionCommandIdentity, BreakTarget>();

/**
 * The key identity of a punch (AC68): everything of the command except the `note`. `NOTE_REQUIRED` proves that nothing was
 * stored (api.md step 6: it stores no punch and keeps the challenge unused), so the send with the note is the same punch and
 * keeps the key and the challenge. A File serializes as `{}`, so the photo goes in by its name, size, and time. A retaken photo,
 * a new reading, or a new challenge is another command and takes a new key.
 */
export function punchKeyIdentity(command: PunchCommand): unknown {
  const { note: _note, photo, ...rest } = command;
  return { ...rest, photo: [photo.name, photo.size, photo.lastModified] };
}

const PUNCH_TOASTS: Record<PunchKind, string> = { "clock-in": "Absen masuk tercatat", "clock-out": "Absen pulang tercatat" };

export function useFormAttendancePunch(slot: PunchSlot, kind: PunchKind) {
  return useSessionCommand<PunchCommand, ResponseAttendancePunchDTO, PunchTarget>({
    slot,
    target: { kind },
    ownsAttempt: (attempt) => attempt.target.kind === kind,
    execute: (command, idempotency_key) =>
      kind === "clock-in" ? attendanceService.clockIn({ ...command, idempotency_key }) : attendanceService.clockOut({ ...command, idempotency_key }),
    postReplayCodes: PUNCH_POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    keyIdentity: punchKeyIdentity,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Absensi", message: PUNCH_TOASTS[kind] }),
  });
}

export function useFormAttendanceBreak(slot: BreakSlot) {
  return useSessionCommand<BreakCommand, ResponseAttendanceBreakDTO, BreakTarget>({
    slot,
    target: { scope: "break" },
    execute: (command, idempotency_key) =>
      command.kind === "start" ? attendanceService.startBreak(idempotency_key) : attendanceService.endBreak(idempotency_key),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: (_response, command) => ({ title: "Absensi", message: command.kind === "start" ? "Istirahat dimulai" : "Istirahat selesai" }),
  });
}

// ── HR cancels ────────────────────────────────────────────────────────────────
export type VersionCancelCommand = Omit<RequestAttendanceGeofenceVersionCancelDTO, "idempotency_key">;
export type ExceptionCancelCommand = Omit<RequestAttendanceGeofenceExceptionCancelDTO, "idempotency_key">;
type VersionCancelTarget = { locationId: string; versionId: string };
type ExceptionCancelTarget = { exceptionId: string };

export type VersionCancelSlot = SessionCommandSlot<VersionCancelCommand, VersionCancelTarget>;
export type ExceptionCancelSlot = SessionCommandSlot<ExceptionCancelCommand, ExceptionCancelTarget>;
export const useVersionCancelSlot = (): VersionCancelSlot =>
  useCommandAttemptSlot<VersionCancelCommand, SessionCommandIdentity, VersionCancelTarget>();
export const useExceptionCancelSlot = (): ExceptionCancelSlot =>
  useCommandAttemptSlot<ExceptionCancelCommand, SessionCommandIdentity, ExceptionCancelTarget>();

export function useFormGeofenceVersionCancel(slot: VersionCancelSlot, target: VersionCancelTarget) {
  return useSessionCommand<VersionCancelCommand, AttendanceGeofenceVersionDTO, VersionCancelTarget>({
    slot,
    target,
    ownsAttempt: (attempt) => attempt.target.locationId === target.locationId && attempt.target.versionId === target.versionId,
    execute: (command, idempotency_key) => attendanceService.cancelGeofenceVersion(target.locationId, target.versionId, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Titik Absen", message: "Versi Titik Absen dibatalkan" }),
  });
}

export function useFormGeofenceExceptionCancel(slot: ExceptionCancelSlot, exceptionId: string) {
  return useSessionCommand<ExceptionCancelCommand, AttendanceGeofenceExceptionRowDTO, ExceptionCancelTarget>({
    slot,
    target: { exceptionId },
    ownsAttempt: (attempt) => attempt.target.exceptionId === exceptionId,
    execute: (command, idempotency_key) => attendanceService.cancelGeofenceException(exceptionId, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Pengecualian Titik Absen", message: "Pengecualian dibatalkan" }),
  });
}

export function useFormAttendanceCorrection(slot: CorrectionSlot, recordId: string) {
  return useSessionCommand<CorrectionCommand, ResponseAttendanceRecordDetailDTO, RecordTarget>({
    slot,
    target: { recordId },
    ownsAttempt: (attempt) => attempt.target.recordId === recordId,
    execute: (command, idempotency_key) => attendanceService.correct(recordId, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Koreksi Absensi", message: "Waktu diubah" }),
  });
}

export function useFormAttendanceAbsence(slot: AbsenceSlot, target: AbsenceTarget) {
  return useSessionCommand<AbsenceCommand, ResponseAttendanceRecordDetailDTO, AbsenceTarget>({
    slot,
    target,
    ownsAttempt: (attempt) =>
      attempt.target.employeeId === target.employeeId &&
      attempt.target.workDate === target.workDate &&
      attempt.target.occurrenceNo === target.occurrenceNo,
    execute: (command, idempotency_key) => attendanceService.setAbsence({ ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Tidak Hadir", message: "Tidak hadir ditetapkan" }),
  });
}

export function useFormGeofenceVersion(slot: GeofenceVersionSlot, locationId: string) {
  return useSessionCommand<GeofenceVersionCommand, AttendanceGeofenceVersionDTO, LocationTarget>({
    slot,
    target: { locationId },
    ownsAttempt: (attempt) => attempt.target.locationId === locationId,
    execute: (command, idempotency_key) => attendanceService.createGeofenceVersion(locationId, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Titik Absen", message: "Versi Titik Absen disimpan" }),
  });
}

export function useFormGeofenceException(slot: GeofenceExceptionSlot) {
  return useSessionCommand<GeofenceExceptionCommand, AttendanceGeofenceExceptionRowDTO, ExceptionTarget>({
    slot,
    target: { scope: "geofence-exception" },
    execute: (command, idempotency_key) => attendanceService.createGeofenceException({ ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Pengecualian Titik Absen", message: "Pengecualian disimpan" }),
  });
}
