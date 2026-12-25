import { describe, expect, it } from "vitest";
import type { AttendancePeriodDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import {
  accuracyVerdict,
  actionBarState,
  earlyLeaveMinutes,
  formatClock,
  formatDateHeading,
  headerLines,
  messageStrip,
  noteStepText,
  periodLine,
  punchRefusalText,
  scheduleSummary,
  showsStoredPunch,
} from "@/features/attendance/today.logic";

const TZ = "Asia/Jakarta";

const period = (overrides: Partial<AttendancePeriodDTO> = {}): AttendancePeriodDTO => ({
  occurrence_no: 1,
  planned_start_at: "2027-01-05T01:00:00Z", // 08:00 WIB
  planned_end_at: "2027-01-05T03:00:00Z", // 10:00 WIB
  state: "NEXT",
  break_minutes: 0,
  late_minutes: 0,
  early_leave_minutes: 0,
  ...overrides,
});

const today = (overrides: Partial<ResponseAttendanceTodayDTO> = {}): ResponseAttendanceTodayDTO => ({
  work_date: "2027-01-05",
  time_zone: TZ,
  work_mode: "WFO",
  location_name: "Office 1",
  zone_state: "READY",
  periods: [period()],
  next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: null },
  break: { open: false, total_minutes: 0, allowance_minutes: 60, over_minutes: 0 },
  max_accuracy_m: 50,
  privacy_acknowledged: true,
  ...overrides,
});

describe("formatting (server time in the zone of the location, never the phone clock)", () => {
  it("formats an instant as HH:mm in the zone of the day", () => {
    expect(formatClock("2027-01-05T02:12:00Z", TZ)).toBe("09:12");
    expect(formatClock("2027-01-05T02:12:00Z", "Asia/Makassar")).toBe("10:12");
    expect(formatClock(null, TZ)).toBe("-");
  });

  it("falls back to WIB for a missing zone", () => {
    expect(formatClock("2027-01-05T02:12:00Z", null)).toBe("09:12");
  });

  it("formats the date heading without a comma", () => {
    expect(formatDateHeading("2027-01-05")).toBe("Selasa 5 Jan 2027");
  });
});

describe("periods of the day (AC84, A11)", () => {
  it("writes one line per period with its number, its times, and its state", () => {
    expect(periodLine(period(), TZ)).toEqual({ label: "Periode 1", times: "08:00 - 10:00", state: "Berikutnya" });
    expect(periodLine(period({ occurrence_no: 2, state: "DONE" }), TZ).state).toBe("Selesai");
    expect(periodLine(period({ state: "IN_PROGRESS" }), TZ).state).toBe("Berjalan");
    expect(periodLine(period({ state: "NOT_OPEN" }), TZ).state).toBe("Belum dibuka");
    expect(periodLine(period({ state: "MISSING_CLOCK_OUT" }), TZ).state).toBe("Lupa Absen Pulang");
    expect(periodLine(period({ state: "ABSENT" }), TZ).state).toBe("Tidak Hadir");
  });

  it("summarizes one period as the plan and a split day as the first start to the last end with the count", () => {
    expect(scheduleSummary(today(), TZ)).toEqual({ range: "08:00 - 10:00", periods: 1 });
    const split = today({
      periods: [period(), period({ occurrence_no: 2, planned_start_at: "2027-01-05T07:00:00Z", planned_end_at: "2027-01-05T10:00:00Z" })],
    });
    expect(scheduleSummary(split, TZ)).toEqual({ range: "08:00 - 17:00", periods: 2 });
    expect(scheduleSummary(today({ periods: [] }), TZ)).toBeNull();
  });
});

describe("the status header (ui.md → Status header)", () => {
  it("shows the mode, the location, and the zone state of a WFO day", () => {
    expect(headerLines(today())).toMatchObject({ mode: "WFO", place: "Office 1", zone: "Titik absen siap" });
    expect(headerLines(today({ zone_state: "NOT_CONFIGURED" })).zone).toBe("Titik absen belum diatur");
    expect(headerLines(today({ zone_state: "IN_ZONE" })).zone).toBe("Di dalam titik absen");
    expect(headerLines(today({ zone_state: "OUT_OF_ZONE" })).zone).toBe("Di luar titik absen");
  });

  it("shows the Area WFA name and 'Bebas lokasi' for a WFA day", () => {
    const wfa = headerLines(today({ work_mode: "WFA", wfa_area_name: "Area Bandung", zone_state: "FREE" }));
    expect(wfa).toMatchObject({ mode: "WFA", place: "Area Bandung", zone: "Bebas lokasi" });
  });

  it("marks only a ready or matched titik absen as positive", () => {
    const positive = (zone_state: ResponseAttendanceTodayDTO["zone_state"]) => headerLines(today({ zone_state })).zoneOk;
    expect([positive("READY"), positive("IN_ZONE")]).toEqual([true, true]);
    expect([positive("NOT_CONFIGURED"), positive("OUT_OF_ZONE"), positive("FREE"), positive(null)]).toEqual([false, false, false, false]);
  });

  it("has no zone line without a zone state", () => {
    expect(headerLines(today({ zone_state: null })).zone).toBeNull();
  });
});

describe("the sticky action bar (BR1, BR3, BR12, BR26, AC14, AC84)", () => {
  it("offers Absen Masuk when the server names CLOCK_IN", () => {
    expect(actionBarState(today(), TZ)).toEqual({ kind: "CLOCK_IN", label: "Absen Masuk", disabled: false, reason: null });
  });

  it("offers Absen Pulang when the server names CLOCK_OUT", () => {
    const state = actionBarState(today({ next_action: { kind: "CLOCK_OUT", occurrence_no: 1, reason: null } }), TZ);
    expect(state).toEqual({ kind: "CLOCK_OUT", label: "Absen Pulang", disabled: false, reason: null });
  });

  it("shows no button for a complete day", () => {
    const state = actionBarState(today({ next_action: { kind: "NONE", reason: "DAY_COMPLETE" } }), TZ);
    expect(state.kind).toBe("NONE");
    expect(state.label).toBeNull();
  });

  it.each([
    ["NO_PLANNED_WORK", "Belum ada jadwal untuk hari ini."],
    ["DAY_OFF", "Hari ini libur. Tidak ada jadwal kerja."],
    ["OUTSIDE_EMPLOYMENT", "Kamu belum atau tidak lagi aktif bekerja pada tanggal ini."],
    ["NO_GEOFENCE", "Titik absen belum diatur untuk lokasi ini. Hubungi HR."],
    ["PRIVACY_NOT_ACKNOWLEDGED", "Baca pemberitahuan privasi dulu."],
    ["RECORD_CLOSED", "Absensi hari ini sudah ditutup. Hubungi HR."],
  ] as const)("a disabled button shows one reason line for %s", (reason, text) => {
    const state = actionBarState(today({ next_action: { kind: "NONE", reason } }), TZ);
    expect(state).toMatchObject({ disabled: true, reason: text });
  });

  it("names the opening time of the window with the period number (AC84)", () => {
    const state = actionBarState(
      today({
        next_action: { kind: "CLOCK_IN", occurrence_no: 3, reason: "WINDOW_NOT_OPEN", opens_at: "2027-01-05T07:00:00Z" },
      }),
      TZ,
    );
    expect(state).toMatchObject({ kind: "CLOCK_IN", label: "Absen Masuk", disabled: true, reason: "Periode 3 dibuka pukul 14:00" });
  });

  it("names the opening time without a period number when the day has one period (AC1)", () => {
    const state = actionBarState(
      today({ periods: [period()], next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: "WINDOW_NOT_OPEN", opens_at: "2027-01-04T23:00:00Z" } }),
      TZ,
    );
    expect(state.reason).toBe("Absen masuk dibuka pukul 06:00");
  });

  it("shows the privacy block even when the server also names a window reason", () => {
    const state = actionBarState(today({ privacy_acknowledged: false, next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: null } }), TZ);
    expect(state).toMatchObject({ disabled: true, reason: "Baca pemberitahuan privasi dulu." });
  });
});

describe("the message strip (one at a time, DS-M02)", () => {
  it("is empty for a normal day", () => {
    expect(messageStrip(today())).toBeNull();
  });

  it("asks to read the privacy notice, with a link (AC36)", () => {
    expect(messageStrip(today({ privacy_acknowledged: false }))).toEqual({
      tone: "warning",
      text: "Baca pemberitahuan privasi dulu",
      link: { label: "Buka Pemberitahuan Privasi", href: "/me/privacy-notice" },
    });
  });

  it("warns about a missing Clock Out (AC81 follow-up)", () => {
    const strip = messageStrip(today({ periods: [period({ state: "MISSING_CLOCK_OUT" })] }));
    expect(strip?.text).toBe("Kamu belum Absen Pulang pada periode 1. Hubungi HR atau ajukan koreksi.");
  });

  it("puts the privacy notice before the missing Clock Out", () => {
    const strip = messageStrip(today({ privacy_acknowledged: false, periods: [period({ state: "MISSING_CLOCK_OUT" })] }));
    expect(strip?.text).toBe("Baca pemberitahuan privasi dulu");
  });
});

describe("the early Clock Out notice (BR13, AC24)", () => {
  it("counts the whole minutes before the planned end", () => {
    const end = "2027-01-05T10:00:00Z";
    expect(earlyLeaveMinutes(end, Date.parse("2027-01-05T09:30:00Z"))).toBe(30);
    expect(earlyLeaveMinutes(end, Date.parse("2027-01-05T09:30:30Z"))).toBe(29);
  });

  it("is zero at or after the planned end", () => {
    const end = "2027-01-05T10:00:00Z";
    expect(earlyLeaveMinutes(end, Date.parse(end))).toBe(0);
    expect(earlyLeaveMinutes(end, Date.parse("2027-01-05T10:05:00Z"))).toBe(0);
  });
});

describe("accuracy (BR6, BR36: the limit is the one the server returns)", () => {
  it("says good at or below the limit and not good above it", () => {
    expect(accuracyVerdict(12.4, 50)).toEqual({ ok: true, text: "Akurasi 12 m. Akurasi baik" });
    expect(accuracyVerdict(50, 50).ok).toBe(true);
    expect(accuracyVerdict(51, 50)).toEqual({ ok: false, text: "Akurasi 51 m. Akurasi kurang baik, coba lagi" });
  });

  it("never judges without a limit from the server", () => {
    expect(accuracyVerdict(500, undefined)).toEqual({ ok: true, text: "Akurasi 500 m" });
  });
});

describe("the note step and the refusals never name a flag (BR48, AC70, AC71)", () => {
  it("names the zone for OUT_OF_ZONE only", () => {
    expect(noteStepText("OUT_OF_ZONE")).toBe("Lokasi kamu di luar titik absen. Tulis catatan sebelum absen dikirim.");
    expect(noteStepText(undefined)).toBe("Tulis catatan sebelum absen dikirim.");
    expect(noteStepText("IN_ZONE")).toBe("Tulis catatan sebelum absen dikirim.");
  });

  it("shows the cause of a refusal that the employee may know and a generic text for the rest", () => {
    expect(punchRefusalText("LOW_ACCURACY")).toBe("Akurasi lokasi kurang baik. Coba lagi di tempat terbuka.");
    expect(punchRefusalText("CHALLENGE_INVALID")).toBe("Sesi absen berakhir. Ulangi dari langkah lokasi.");
    for (const code of ["SUSPICIOUS_PUNCH", "IMPLAUSIBLE_TRAVEL", "DUPLICATE_PHOTO", "NEW_DEVICE", undefined, "SOMETHING_ELSE"]) {
      expect(punchRefusalText(code)).toBe("Absen ditolak. Hubungi HR.");
    }
  });

  it("no text of the module holds a forbidden word (AC24)", () => {
    const texts = [
      noteStepText("OUT_OF_ZONE"),
      punchRefusalText("SUSPICIOUS_PUNCH"),
      ...(["MISSING_CLOCK_OUT"] as const).map(() => messageStrip(today({ periods: [period({ state: "MISSING_CLOCK_OUT" })] }))?.text ?? ""),
    ];
    for (const text of texts) expect(text).not.toMatch(/potongan|denda|sanksi|fraud|curang|palsu/i);
  });
});

describe("showsStoredPunch (schedule AC167): the punch just stored marks its own period and time only", () => {
  const stored = (kind: "CLOCK_IN" | "CLOCK_OUT", occurrence_no: 1 | 2 = 1) => ({ kind, occurrence_no }) as Parameters<typeof showsStoredPunch>[1];
  const working = period({ effective_in_at: "2027-01-05T01:00:00Z" });

  it("is off without a punch and for another period", () => {
    expect(showsStoredPunch(working, null)).toBe(false);
    expect(showsStoredPunch(working, stored("CLOCK_IN", 2))).toBe(false);
  });

  it("waits for the new time: a Clock Out does not mark the Clock In that is already there", () => {
    expect(showsStoredPunch(working, stored("CLOCK_IN"))).toBe(true);
    expect(showsStoredPunch(working, stored("CLOCK_OUT"))).toBe(false);
    expect(showsStoredPunch({ ...working, effective_out_at: "2027-01-05T03:00:00Z" }, stored("CLOCK_OUT"))).toBe(true);
  });
});
