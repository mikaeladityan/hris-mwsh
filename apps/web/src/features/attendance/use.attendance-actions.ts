import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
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
  ResponseAttendanceChallengeDTO,
  ResponseAttendancePunchDTO,
  ResponseAttendanceRecordDetailDTO,
} from "@/lib/contract-types";
import { hasFieldIssues } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { ATTENDANCE_KEY } from "./attendance.queries";
import * as attendanceService from "./attendance.service";
import type { PunchInput, PunchKind } from "./punch-upload";

// ── ACTION — employee, own rows ───────────────────────────────────────────────
// The punch screen owns its errors: NOTE_REQUIRED opens the step Catatan, a lost answer shows Kirim Ulang, and a refusal
// shows an Alert with a cause that the employee may know (ui.md → Messages). So these hooks never toast an error and
// refresh nothing on one.

export function useActionAttendanceChallenge() {
  return useMutation<ResponseAttendanceChallengeDTO, ApiClientError, void>({
    mutationFn: () => attendanceService.createChallenge(),
  });
}

export function useActionAttendancePunch() {
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<ResponseAttendancePunchDTO, ApiClientError, { kind: PunchKind; input: PunchInput }>({
    mutationFn: ({ kind, input }) => (kind === "clock-in" ? attendanceService.clockIn(input) : attendanceService.clockOut(input)),
    onSuccess: (_data, { kind }) => {
      setNotif({ title: "Absensi", message: kind === "clock-in" ? "Absen masuk tercatat" : "Absen pulang tercatat" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
  });
}

export function useActionAttendanceBreak() {
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<ResponseAttendanceBreakDTO, ApiClientError, { kind: "start" | "end"; idempotencyKey: string }>({
    mutationFn: ({ kind, idempotencyKey }) =>
      kind === "start" ? attendanceService.startBreak(idempotencyKey) : attendanceService.endBreak(idempotencyKey),
    onSuccess: (_data, { kind }) => {
      setNotif({ title: "Absensi", message: kind === "start" ? "Istirahat dimulai" : "Istirahat selesai" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
  });
}

// ── WRITE — HR forms ──────────────────────────────────────────────────────────
// An answer with validation issues shows on the fields of the form. A 409 (`STALE_VERSION`, `VERSION_IN_USE`, an overlap)
// shows as an Alert of the form. Any other answer has no field, so the hook toasts it (one channel, DS-M).
const shownOnForm = (err: ApiClientError): boolean => err.status === 409 || hasFieldIssues(err);

export function useFormAttendanceCorrection() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<ResponseAttendanceRecordDetailDTO, ApiClientError, { id: string; body: RequestAttendanceCorrectionDTO }>({
    mutationFn: ({ id, body }) => attendanceService.correct(id, body),
    onSuccess: () => {
      setNotif({ title: "Koreksi Absensi", message: "Waktu diubah" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
    onError: (err) => {
      if (!shownOnForm(err)) setErr({ message: err.message });
    },
  });
}

export function useFormAttendanceAbsence() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<ResponseAttendanceRecordDetailDTO, ApiClientError, RequestAttendanceAbsenceDTO>({
    mutationFn: (body) => attendanceService.setAbsence(body),
    onSuccess: () => {
      setNotif({ title: "Tidak Hadir", message: "Tidak hadir ditetapkan" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
    onError: (err) => {
      if (!shownOnForm(err)) setErr({ message: err.message });
    },
  });
}

export function useFormGeofenceVersion() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<AttendanceGeofenceVersionDTO, ApiClientError, { locationId: string; body: RequestAttendanceGeofenceVersionCreateDTO }>({
    mutationFn: ({ locationId, body }) => attendanceService.createGeofenceVersion(locationId, body),
    onSuccess: () => {
      setNotif({ title: "Titik Absen", message: "Versi Titik Absen disimpan" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
    onError: (err) => {
      if (!shownOnForm(err)) setErr({ message: err.message });
    },
  });
}

export function useFormGeofenceException() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<AttendanceGeofenceExceptionRowDTO, ApiClientError, RequestAttendanceGeofenceExceptionCreateDTO>({
    mutationFn: (body) => attendanceService.createGeofenceException(body),
    onSuccess: () => {
      setNotif({ title: "Pengecualian Titik Absen", message: "Pengecualian disimpan" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
    onError: (err) => {
      if (!shownOnForm(err)) setErr({ message: err.message });
    },
  });
}

// ── ACTION — cancel ───────────────────────────────────────────────────────────
export function useActionGeofenceVersionCancel() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<
    AttendanceGeofenceVersionDTO,
    ApiClientError,
    { locationId: string; versionId: string; body: RequestAttendanceGeofenceVersionCancelDTO }
  >({
    mutationFn: ({ locationId, versionId, body }) => attendanceService.cancelGeofenceVersion(locationId, versionId, body),
    onSuccess: () => {
      setNotif({ title: "Titik Absen", message: "Versi Titik Absen dibatalkan" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
    onError: (err) => setErr({ message: err.message }),
  });
}

export function useActionGeofenceExceptionCancel() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<
    AttendanceGeofenceExceptionRowDTO,
    ApiClientError,
    { id: string; body: RequestAttendanceGeofenceExceptionCancelDTO }
  >({
    mutationFn: ({ id, body }) => attendanceService.cancelGeofenceException(id, body),
    onSuccess: () => {
      setNotif({ title: "Pengecualian Titik Absen", message: "Pengecualian dibatalkan" });
      qc.invalidateQueries({ queryKey: ATTENDANCE_KEY, type: "all" });
    },
    onError: (err) => setErr({ message: err.message }),
  });
}
