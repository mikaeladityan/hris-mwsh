// Indonesian labels of the attendance enums (attendance ui.md → Names, FU07). `Record<Enum, string>` makes a new contract
// value a type error here. None of these words says potongan, denda, sanksi, or pelanggaran (AC24, BR20).
import type {
  AttendanceAnomalyKindDTO,
  AttendanceCorrectionSourceDTO,
  AttendanceCorrectionTargetDTO,
  AttendanceDailyStatusDTO,
  AttendanceExceptionStatusDTO,
  AttendanceFlagDTO,
  AttendancePunchKindDTO,
  AttendanceVersionStateDTO,
  AttendanceZoneResultDTO,
} from "@/lib/contract-types";

export const ANOMALY_KIND_LABELS: Record<AttendanceAnomalyKindDTO, string> = {
  NOT_CLOCKED_IN: "Belum Absen Masuk",
  MISSING_CLOCK_OUT: "Lupa Absen Pulang",
  OPEN_PAST_END: "Belum Absen Pulang",
  LATE: "Terlambat",
  EARLY_LEAVE: "Pulang Cepat",
  OUT_OF_ZONE: "Di Luar Titik Absen",
  BREAK_OVER: "Istirahat Lebih",
  BREAK_OPEN: "Istirahat Belum Selesai",
  ABSENT: "Tidak Hadir",
  PUNCH_ON_EXCUSED_DAY: "Absen di Hari Cuti",
};

export const DAILY_STATUS_LABELS: Record<AttendanceDailyStatusDTO, string> = {
  PLANNED: "Terjadwal",
  IN_PROGRESS: "Sedang Bekerja",
  COMPLETE: "Lengkap",
  MISSING_CLOCK_OUT: "Lupa Absen Pulang",
  NOT_CLOCKED_IN: "Belum Absen",
  ABSENT: "Tidak Hadir",
  EXCUSED: "Cuti",
};

/** The flags show to HR and the Atasan only (BR40). The employee never reads these names. */
export const FLAG_LABELS: Record<AttendanceFlagDTO, string> = {
  OUT_OF_ZONE: "Di Luar Titik Absen",
  STALE_LOCATION: "Lokasi Lama",
  IMPLAUSIBLE_TRAVEL: "Perjalanan Tidak Wajar",
  DUPLICATE_PHOTO: "Foto Sama",
  NEW_DEVICE: "Perangkat Baru",
  SHARED_DEVICE: "Perangkat Bersama",
  NON_MOBILE_AGENT: "Bukan Perangkat Seluler",
};

export const WORK_MODE_LABELS = { WFO: "WFO", WFA: "WFA" } as const;

export const PUNCH_KIND_LABELS: Record<AttendancePunchKindDTO, string> = {
  CLOCK_IN: "Absen Masuk",
  CLOCK_OUT: "Absen Pulang",
  BREAK_START: "Mulai Istirahat",
  BREAK_END: "Selesai Istirahat",
};

export const ZONE_RESULT_LABELS: Record<AttendanceZoneResultDTO, string> = {
  IN_ZONE: "Di dalam titik absen",
  OUT_OF_ZONE: "Di luar titik absen",
  NOT_CHECKED: "Tidak dicek",
};

export const CORRECTION_TARGET_LABELS: Record<AttendanceCorrectionTargetDTO, string> = {
  IN: "Waktu Masuk",
  OUT: "Waktu Pulang",
  BREAK_START: "Mulai Istirahat",
  BREAK_END: "Selesai Istirahat",
  ABSENCE: "Tidak Hadir",
};

export const CORRECTION_SOURCE_LABELS: Record<AttendanceCorrectionSourceDTO, string> = {
  HR: "HR",
  REQUEST: "Pengajuan Koreksi",
};

/** The name of a correction actor that the API gives as `null`. One wording on every screen (DS-W07); never the account id or "null" (DS-W08). */
export const UNNAMED_ACTOR_LABEL = "Akun tanpa nama";

export const EXCEPTION_STATUS_LABELS: Record<AttendanceExceptionStatusDTO, string> = {
  UPCOMING: "Akan Datang",
  ACTIVE: "Aktif",
  ENDED: "Berakhir",
  CANCELLED: "Dibatalkan",
};

export const VERSION_STATE_LABELS: Record<AttendanceVersionStateDTO, string> = {
  UPCOMING: "Akan Datang",
  ACTIVE: "Aktif",
  ENDED: "Berakhir",
  CANCELLED: "Dibatalkan",
};
