// Pure helpers of the screen `/me/attendance` (attendance ui.md → Screen design decisions, Names). They only show what the
// server decided: the button, its reason, and the period come from `next_action`. The client never picks a period and
// never judges a flag (S10, BR48). Times are server instants shown in the zone of the day, never the phone clock.
import type {
  AttendanceNextActionReasonDTO,
  AttendancePeriodDTO,
  AttendancePeriodStateDTO,
  AttendanceZoneResultDTO,
  AttendanceZoneStateDTO,
  ResponseAttendancePunchDTO,
  ResponseAttendanceTodayDTO,
} from "@/lib/contract-types";

export const DEFAULT_ZONE = "Asia/Jakarta";
const MINUTE_MS = 60_000;

export const PRIVACY_NOTICE_HREF = "/me/privacy-notice";
const PRIVACY_TEXT = "Baca pemberitahuan privasi dulu";

// ── Formatting ────────────────────────────────────────────────────────────────
/** `HH:mm` of a server instant in the zone of the day. A missing instant, or one that does not parse, is a dash. */
export function formatClock(instant: string | null | undefined, timeZone: string | null | undefined): string {
  if (!instant) return "-";
  const at = new Date(instant);
  if (Number.isNaN(at.getTime())) return "-";
  return new Intl.DateTimeFormat("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone: timeZone ?? DEFAULT_ZONE,
  }).format(at);
}

const INDONESIA_ZONES: Record<string, string> = {
  "Asia/Jakarta": "WIB",
  "Asia/Pontianak": "WIB",
  "Asia/Makassar": "WITA",
  "Asia/Jayapura": "WIT",
};

/**
 * The label of a zone that the API names: WIB, WITA, or WIT for Indonesia, else an offset label of the zone itself. A missing
 * zone gets the label of the default zone of `formatClock`, so the label always matches the time next to it. It is never the
 * zone of the browser. The offset label comes from the same instant as the clock next to it, so a zone with a clock change
 * shows the label of that day. Without an instant, the label is the one of now.
 */
export function zoneLabel(timeZone: string | null | undefined, instant?: string | null): string {
  const zone = timeZone ?? DEFAULT_ZONE;
  const known = INDONESIA_ZONES[zone];
  if (known) return known;
  const at = instant ? new Date(instant) : new Date();
  const when = Number.isNaN(at.getTime()) ? new Date() : at;
  return new Intl.DateTimeFormat("en-GB", { timeZone: zone, timeZoneName: "short" }).formatToParts(when).find((part) => part.type === "timeZoneName")?.value ?? zone;
}

/** `10:12 WITA` of a server instant in the zone of the day. A missing instant is a dash with no label. */
export function formatClockWithZone(instant: string | null | undefined, timeZone: string | null | undefined): string {
  const clock = formatClock(instant, timeZone);
  return clock === "-" ? "-" : `${clock} ${zoneLabel(timeZone, instant)}`;
}

/** `Selasa 5 Jan 2027` of a work date (`YYYY-MM-DD`). The date has no zone, so the format reads it as UTC. */
export function formatDateHeading(workDate: string): string {
  return new Intl.DateTimeFormat("id-ID", {
    weekday: "long",
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  })
    .format(new Date(`${workDate}T00:00:00Z`))
    .replace(",", "");
}

// ── Periods and the status header ─────────────────────────────────────────────
const PERIOD_STATE_LABELS: Record<AttendancePeriodStateDTO, string> = {
  DONE: "Selesai",
  IN_PROGRESS: "Berjalan",
  NEXT: "Berikutnya",
  NOT_OPEN: "Belum dibuka",
  MISSING_CLOCK_OUT: "Lupa Absen Pulang",
  ABSENT: "Tidak Hadir",
};

export type PeriodLine = { label: string; times: string; state: string };

export function periodLine(period: AttendancePeriodDTO, timeZone: string | null | undefined): PeriodLine {
  return {
    label: `Periode ${period.occurrence_no}`,
    times: `${formatClock(period.planned_start_at, timeZone)} - ${formatClock(period.planned_end_at, timeZone)}`,
    state: PERIOD_STATE_LABELS[period.state],
  };
}

export type ScheduleSummary = { range: string; periods: number };

/** One period: its plan. A split day: the first start to the last end and the number of periods. `null` without a period. */
export function scheduleSummary(today: ResponseAttendanceTodayDTO, timeZone: string | null | undefined): ScheduleSummary | null {
  const first = today.periods[0];
  const last = today.periods[today.periods.length - 1];
  if (!first || !last) return null;
  return {
    range: `${formatClock(first.planned_start_at, timeZone)} - ${formatClock(last.planned_end_at, timeZone)}`,
    periods: today.periods.length,
  };
}

const ZONE_STATE_TEXT: Record<AttendanceZoneStateDTO, string> = {
  READY: "Titik absen siap",
  NOT_CONFIGURED: "Titik absen belum diatur",
  FREE: "Bebas lokasi",
  IN_ZONE: "Di dalam titik absen",
  OUT_OF_ZONE: "Di luar titik absen",
};

export type HeaderLines = { mode: string | null; place: string | null; zone: string | null; /** The zone state allows a punch here. */ zoneOk: boolean };

export function headerLines(today: ResponseAttendanceTodayDTO): HeaderLines {
  return {
    mode: today.work_mode ?? null,
    place: today.work_mode === "WFA" ? (today.wfa_area_name ?? today.location_name ?? null) : (today.location_name ?? null),
    zone: today.zone_state ? ZONE_STATE_TEXT[today.zone_state] : null,
    zoneOk: today.zone_state === "READY" || today.zone_state === "IN_ZONE",
  };
}

// ── The sticky action bar ─────────────────────────────────────────────────────
export type ActionBarState = {
  kind: "CLOCK_IN" | "CLOCK_OUT" | "NONE";
  /** `null` when the day shows no button. */
  label: string | null;
  disabled: boolean;
  /** One reason line under a disabled button (DS-B, ui.md → Button off states). */
  reason: string | null;
};

const REASON_TEXT: Record<Exclude<AttendanceNextActionReasonDTO, "WINDOW_NOT_OPEN">, string> = {
  NO_PLANNED_WORK: "Belum ada jadwal untuk hari ini.",
  DAY_OFF: "Hari ini libur. Tidak ada jadwal kerja.",
  OUTSIDE_EMPLOYMENT: "Kamu belum atau tidak lagi aktif bekerja pada tanggal ini.",
  NO_GEOFENCE: "Titik absen belum diatur untuk lokasi ini. Hubungi HR.",
  PRIVACY_NOT_ACKNOWLEDGED: `${PRIVACY_TEXT}.`,
  DAY_COMPLETE: "Absensi hari ini sudah lengkap.",
  RECORD_CLOSED: "Absensi hari ini sudah ditutup. Hubungi HR.",
};

function windowText(today: ResponseAttendanceTodayDTO, timeZone: string | null | undefined): string {
  const { opens_at: opensAt, occurrence_no: occurrenceNo } = today.next_action;
  const time = formatClock(opensAt, timeZone);
  const numbered = (occurrenceNo ?? 1) > 1 || today.periods.length > 1;
  return numbered ? `Periode ${occurrenceNo ?? 1} dibuka pukul ${time}` : `Absen masuk dibuka pukul ${time}`;
}

const BUTTON_LABELS = { CLOCK_IN: "Absen Masuk", CLOCK_OUT: "Absen Pulang" } as const;

/** The state of the one primary button. The server names the action and the reason (S10, AC84). */
export function actionBarState(today: ResponseAttendanceTodayDTO, timeZone: string | null | undefined): ActionBarState {
  const { kind, reason } = today.next_action;
  const label = kind === "NONE" ? null : BUTTON_LABELS[kind];
  if (today.privacy_acknowledged === false) {
    return { kind, label, disabled: true, reason: REASON_TEXT.PRIVACY_NOT_ACKNOWLEDGED };
  }
  if (reason === "WINDOW_NOT_OPEN") return { kind, label, disabled: true, reason: windowText(today, timeZone) };
  if (reason) return { kind, label, disabled: true, reason: REASON_TEXT[reason] };
  return { kind, label, disabled: kind === "NONE", reason: null };
}

// ── The message strip ─────────────────────────────────────────────────────────
export type MessageStrip = { tone: "warning"; text: string; link?: { label: string; href: string } };

/** At most one strip (DS-M02): the privacy notice first, then a Clock Out that was forgotten. */
export function messageStrip(today: ResponseAttendanceTodayDTO): MessageStrip | null {
  if (today.privacy_acknowledged === false) {
    return { tone: "warning", text: PRIVACY_TEXT, link: { label: "Buka Pemberitahuan Privasi", href: PRIVACY_NOTICE_HREF } };
  }
  const missing = today.periods.find((period) => period.state === "MISSING_CLOCK_OUT");
  if (missing) {
    return {
      tone: "warning",
      text: `Kamu belum Absen Pulang pada periode ${missing.occurrence_no}. Hubungi HR atau ajukan koreksi.`,
    };
  }
  return null;
}

// ── The punch flow ────────────────────────────────────────────────────────────
/** Whole minutes between `now` and the planned end; zero at or after the end (BR13). A notice only, never a deduction. */
export function earlyLeaveMinutes(plannedEndAt: string, nowMs: number): number {
  return Math.max(0, Math.floor((Date.parse(plannedEndAt) - nowMs) / MINUTE_MS));
}

export function accuracyVerdict(accuracyM: number, maxAccuracyM: number | undefined): { ok: boolean; text: string } {
  const measured = `Akurasi ${Math.round(accuracyM)} m`;
  if (maxAccuracyM === undefined) return { ok: true, text: measured };
  return accuracyM <= maxAccuracyM
    ? { ok: true, text: `${measured}. Akurasi baik` }
    : { ok: false, text: `${measured}. Akurasi kurang baik, coba lagi` };
}

const NOTE_TEXT = "Tulis catatan sebelum absen dikirim.";

/** The note step names the zone for OUT_OF_ZONE only. Every other case names nothing (BR48, AC70). */
export function noteStepText(zoneResult: AttendanceZoneResultDTO | undefined): string {
  return zoneResult === "OUT_OF_ZONE" ? `Lokasi kamu di luar titik absen. ${NOTE_TEXT}` : NOTE_TEXT;
}

/** The cause that the employee may know: accuracy and the challenge. Any other refusal gets one generic text (AC71). */
export function punchRefusalText(code: string | undefined): string {
  if (code === "LOW_ACCURACY") return "Akurasi lokasi kurang baik. Coba lagi di tempat terbuka.";
  if (code === "CHALLENGE_INVALID") return "Sesi absen berakhir. Ulangi dari langkah lokasi.";
  return "Absen ditolak. Hubungi HR.";
}

/** The period shows the time of the punch just stored. The answer of a punch comes before the new read of today. */
export function showsStoredPunch(period: AttendancePeriodDTO, stored: ResponseAttendancePunchDTO | null): boolean {
  if (stored?.occurrence_no !== period.occurrence_no) return false;
  return (stored.kind === "CLOCK_IN" ? period.effective_in_at : period.effective_out_at) != null;
}
