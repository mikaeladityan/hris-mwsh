import { unwrapBff } from "@/lib/bff-result";
import type {
  AttendanceGeofenceExceptionRowDTO,
  AttendanceGeofenceVersionDTO,
  QueryAttendanceAnomalyListDTO,
  QueryAttendanceCorrectionReportDTO,
  QueryAttendanceEmployeeLookupDTO,
  QueryAttendanceExportDTO,
  QueryAttendanceGeofenceExceptionListDTO,
  QueryAttendanceGeofenceListDTO,
  QueryAttendanceMyHistoryDTO,
  QueryAttendanceRecordListDTO,
  RequestAttendanceAbsenceDTO,
  RequestAttendanceCorrectionDTO,
  RequestAttendanceGeofenceExceptionCancelDTO,
  RequestAttendanceGeofenceExceptionCreateDTO,
  RequestAttendanceGeofenceVersionCancelDTO,
  RequestAttendanceGeofenceVersionCreateDTO,
  ResponseAttendanceAnomalyListDTO,
  ResponseAttendanceBreakDTO,
  ResponseAttendanceChallengeDTO,
  ResponseAttendanceCorrectionReportDTO,
  ResponseAttendanceEmployeeLookupDTO,
  ResponseAttendanceEvidenceDTO,
  ResponseAttendanceGeofenceListDTO,
  ResponseAttendanceGeofenceLocationDTO,
  ResponseAttendanceGeofenceExceptionListDTO,
  ResponseAttendanceMyHistoryDTO,
  ResponseAttendancePrintDTO,
  ResponseAttendancePunchDTO,
  ResponseAttendanceRecordDetailDTO,
  ResponseAttendanceRecordListDTO,
  ResponseAttendanceTodayDTO,
} from "@/lib/contract-types";
import {
  attendanceAbsenceFn,
  attendanceAnomalyListFn,
  attendanceBreakEndFn,
  attendanceBreakStartFn,
  attendanceChallengeFn,
  attendanceCorrectFn,
  attendanceCorrectionReportFn,
  attendanceEmployeeLookupFn,
  attendanceExceptionCancelFn,
  attendanceExceptionCreateFn,
  attendanceExceptionListFn,
  attendanceExportPrintFn,
  attendanceGeofenceDetailFn,
  attendanceGeofenceListFn,
  attendanceGeofenceVersionCancelFn,
  attendanceGeofenceVersionCreateFn,
  attendanceMyEvidenceFn,
  attendanceMyHistoryFn,
  attendanceRecordDetailFn,
  attendanceRecordEvidenceFn,
  attendanceRecordListFn,
  attendanceTodayFn,
} from "./attendance.functions";
import { postPunch, type PunchInput } from "./punch-upload";

// ── Employee, own rows ────────────────────────────────────────────────────────
export const today = async (): Promise<ResponseAttendanceTodayDTO> => unwrapBff(await attendanceTodayFn({ data: {} }));

export const createChallenge = async (): Promise<ResponseAttendanceChallengeDTO> =>
  unwrapBff(await attendanceChallengeFn({ data: {} }));

/** Clock In goes through the BFF punch route, because the photo is multipart. An error is not caught: the hook decides. */
export const clockIn = (input: PunchInput): Promise<ResponseAttendancePunchDTO> => postPunch("clock-in", input);

export const clockOut = (input: PunchInput): Promise<ResponseAttendancePunchDTO> => postPunch("clock-out", input);

/** A break is a light punch (A12): the key only, and the server time is the time. */
export const startBreak = async (idempotencyKey: string): Promise<ResponseAttendanceBreakDTO> =>
  unwrapBff(await attendanceBreakStartFn({ data: { body: { idempotency_key: idempotencyKey } } }));

export const endBreak = async (idempotencyKey: string): Promise<ResponseAttendanceBreakDTO> =>
  unwrapBff(await attendanceBreakEndFn({ data: { body: { idempotency_key: idempotencyKey } } }));

export const myHistory = async (query: QueryAttendanceMyHistoryDTO = {}): Promise<ResponseAttendanceMyHistoryDTO> =>
  unwrapBff(await attendanceMyHistoryFn({ data: { query } }));

/** The own selfie and point. Another owner gives 404; the call writes no activity line (AC38). */
export const myPunchEvidence = async (punchId: string): Promise<ResponseAttendanceEvidenceDTO> =>
  unwrapBff(await attendanceMyEvidenceFn({ data: { params: { id: punchId } } }));

// ── HR and managers: reads ────────────────────────────────────────────────────
export const listRecords = async (query: QueryAttendanceRecordListDTO = {}): Promise<ResponseAttendanceRecordListDTO> =>
  unwrapBff(await attendanceRecordListFn({ data: { query } }));

export const recordDetail = async (id: string): Promise<ResponseAttendanceRecordDetailDTO> =>
  unwrapBff(await attendanceRecordDetailFn({ data: { params: { id } } }));

/** Opens the evidence of a record. The API writes the activity line (BR27, BR34). */
export const recordEvidence = async (id: string): Promise<ResponseAttendanceEvidenceDTO> =>
  unwrapBff(await attendanceRecordEvidenceFn({ data: { params: { id } } }));

export const listAnomalies = async (query: QueryAttendanceAnomalyListDTO = {}): Promise<ResponseAttendanceAnomalyListDTO> =>
  unwrapBff(await attendanceAnomalyListFn({ data: { query } }));

export const lookupEmployees = async (query: QueryAttendanceEmployeeLookupDTO = {}): Promise<ResponseAttendanceEmployeeLookupDTO> =>
  unwrapBff(await attendanceEmployeeLookupFn({ data: { query } }));

export const listGeofences = async (query: QueryAttendanceGeofenceListDTO = {}): Promise<ResponseAttendanceGeofenceListDTO> =>
  unwrapBff(await attendanceGeofenceListFn({ data: { query } }));

export const geofenceLocation = async (locationId: string): Promise<ResponseAttendanceGeofenceLocationDTO> =>
  unwrapBff(await attendanceGeofenceDetailFn({ data: { params: { locationId } } }));

export const listGeofenceExceptions = async (
  query: QueryAttendanceGeofenceExceptionListDTO = {},
): Promise<ResponseAttendanceGeofenceExceptionListDTO> => unwrapBff(await attendanceExceptionListFn({ data: { query } }));

/** The same rows as the CSV, as print data for the print host (`print-report`). */
export const exportPrint = async (query: QueryAttendanceExportDTO): Promise<ResponseAttendancePrintDTO> =>
  unwrapBff(await attendanceExportPrintFn({ data: { query } }));

export const correctionReport = async (
  query: QueryAttendanceCorrectionReportDTO = {},
): Promise<ResponseAttendanceCorrectionReportDTO> => unwrapBff(await attendanceCorrectionReportFn({ data: { query } }));

// ── HR and managers: writes ───────────────────────────────────────────────────
export const correct = async (id: string, body: RequestAttendanceCorrectionDTO): Promise<ResponseAttendanceRecordDetailDTO> =>
  unwrapBff(await attendanceCorrectFn({ data: { params: { id }, body } }));

export const setAbsence = async (body: RequestAttendanceAbsenceDTO): Promise<ResponseAttendanceRecordDetailDTO> =>
  unwrapBff(await attendanceAbsenceFn({ data: { body } }));

export const createGeofenceVersion = async (
  locationId: string,
  body: RequestAttendanceGeofenceVersionCreateDTO,
): Promise<AttendanceGeofenceVersionDTO> => unwrapBff(await attendanceGeofenceVersionCreateFn({ data: { params: { locationId }, body } }));

export const cancelGeofenceVersion = async (
  locationId: string,
  versionId: string,
  body: RequestAttendanceGeofenceVersionCancelDTO,
): Promise<AttendanceGeofenceVersionDTO> =>
  unwrapBff(await attendanceGeofenceVersionCancelFn({ data: { params: { locationId, versionId }, body } }));

export const createGeofenceException = async (
  body: RequestAttendanceGeofenceExceptionCreateDTO,
): Promise<AttendanceGeofenceExceptionRowDTO> => unwrapBff(await attendanceExceptionCreateFn({ data: { body } }));

export const cancelGeofenceException = async (
  id: string,
  body: RequestAttendanceGeofenceExceptionCancelDTO,
): Promise<AttendanceGeofenceExceptionRowDTO> => unwrapBff(await attendanceExceptionCancelFn({ data: { params: { id }, body } }));
