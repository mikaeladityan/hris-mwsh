import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type {
  AttendanceGeofenceExceptionRowDTO,
  AttendanceGeofenceVersionDTO,
  RequestAttendanceAbsenceDTO,
  RequestAttendanceCorrectionDTO,
  RequestAttendanceGeofenceExceptionCreateDTO,
  RequestAttendanceGeofenceVersionCreateDTO,
  ResponseAttendanceRecordDetailDTO,
} from "@/lib/contract-types";
import { ATTENDANCE_KEY } from "./attendance.queries";
import * as attendanceService from "./attendance.service";

// WRITE with an idempotency key (FS10, FS12): correction, absence, a version of Titik Absen, and an exception. The outcome
// layer holds one attempt in a slot of the component that stays mounted, adds one key for each attempt, and resends a lost
// answer with the same key and payload. Every write here is a manager action: it is never a punch.
//
// Resend codes: none. The Go routes of the `be` track are not merged into this branch, so no code is proven to come only
// after the replay check. A rejected resend stays uncertain. Revisit at the integration review.
const POST_REPLAY_CODES: readonly string[] = [];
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
