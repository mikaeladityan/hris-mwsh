import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
  AttendanceGeofenceExceptionRowDTO,
  AttendanceGeofenceVersionDTO,
  RequestAttendanceGeofenceExceptionCancelDTO,
  RequestAttendanceGeofenceVersionCancelDTO,
  ResponseAttendanceBreakDTO,
  ResponseAttendanceChallengeDTO,
  ResponseAttendancePunchDTO,
} from "@/lib/contract-types";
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

// ── ACTION — cancel (HR) ──────────────────────────────────────────────────────
// The create forms use the outcome layer (`use.attendance-commands.ts`). A cancel is one confirm: the dialog makes one
// idempotency key for each open and the API answers 409 for a repeat that it cannot replay.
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
