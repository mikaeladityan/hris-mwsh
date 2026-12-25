/** @vitest-environment jsdom */
// T25 (employee, phone only): `/me/attendance/history`. AC17, AC22, AC38, AC84, AC69.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { AttendanceMyHistoryPeriodDTO, ResponseAttendanceMyHistoryDTO } from "@/lib/contract-types";

const evidence = vi.hoisted(() => ({
  calls: [] as Array<string | undefined>,
  result: { data: undefined, isLoading: false, isError: false, error: null } as Record<string, unknown>,
}));
vi.mock("@/features/attendance/use.attendance", () => ({
  useMyPunchEvidence: (punchId: string | undefined) => {
    evidence.calls.push(punchId);
    return punchId ? evidence.result : { data: undefined, isLoading: false, isError: false, error: null };
  },
}));

import { HistoryView } from "@/features/attendance/components/history/history-view";

const IN_ID = "22222222-2222-4222-8222-222222222222";
const OUT_ID = "33333333-3333-4333-8333-333333333333";

const period = (overrides: Partial<AttendanceMyHistoryPeriodDTO> = {}): AttendanceMyHistoryPeriodDTO => ({
  record_id: "11111111-1111-4111-8111-111111111111",
  occurrence_no: 1,
  planned_start_at: "2027-01-05T01:00:00Z",
  planned_end_at: "2027-01-05T10:30:00Z",
  daily_status: "COMPLETE",
  original_in_at: "2027-01-05T02:40:00Z",
  original_out_at: "2027-01-05T10:35:00Z",
  effective_in_at: "2027-01-05T02:12:00Z",
  effective_out_at: "2027-01-05T10:35:00Z",
  late_minutes: 0,
  early_leave_minutes: 0,
  break_minutes: 0,
  anomalies: [],
  clock_in_punch_id: IN_ID,
  clock_out_punch_id: OUT_ID,
  ...overrides,
});

const history = (days: ResponseAttendanceMyHistoryDTO["days"]): ResponseAttendanceMyHistoryDTO => ({ month: "2027-01", days });

const show = (overrides: Partial<React.ComponentProps<typeof HistoryView>> = {}) => {
  const onMonthChange = vi.fn();
  const onRetry = vi.fn();
  render(
    <HistoryView
      month="2027-01"
      maxMonth="2027-02"
      data={history([{ work_date: "2027-01-05", periods: [period()] }])}
      isLoading={false}
      isError={false}
      onRetry={onRetry}
      onMonthChange={onMonthChange}
      {...overrides}
    />,
  );
  return { onMonthChange, onRetry };
};

afterEach(() => {
  cleanup();
  evidence.calls = [];
  evidence.result = { data: undefined, isLoading: false, isError: false, error: null };
});

describe("the month list (AC22, AC84)", () => {
  it("shows the month, the summary, and one row per date with status and times (AC22)", () => {
    show({
      data: history([
        { work_date: "2027-01-05", time_zone: "Asia/Jakarta", periods: [period({ late_minutes: 12, break_minutes: 30 })] },
        { work_date: "2027-01-04", time_zone: "Asia/Makassar", periods: [period()] },
      ]),
    });
    expect(screen.getByTestId("month-label").textContent).toBe("Januari 2027");
    expect(screen.getByTestId("month-summary").textContent).toBe("2 hari tercatat | Terlambat 12 menit | Istirahat 30 menit");
    expect(screen.getByTestId("month-counts").textContent).toBe("Lengkap2Terlambat1Lupa Pulang0");
    const rows = screen.getAllByTestId("history-row");
    expect(rows).toHaveLength(2);
    expect(rows[0]?.textContent).toContain("Selasa 5 Jan");
    // Each day shows its times in the zone that the API names for it, with the label of that zone (never the browser zone).
    expect(rows[0]?.textContent).toContain("09:12 - 17:35 WIB Terlambat 12 menit");
    expect(rows[1]?.textContent).toContain("10:12 - 18:35 WITA Lengkap");
  });

  it("shows one row for a split date with one line for each period (AC84)", () => {
    show({
      data: history([
        {
          work_date: "2027-01-05",
          periods: [
            period({ effective_in_at: "2027-01-05T01:00:00Z", effective_out_at: "2027-01-05T03:00:00Z" }),
            period({ occurrence_no: 2, effective_in_at: "2027-01-05T07:00:00Z", effective_out_at: null, daily_status: "IN_PROGRESS" }),
          ],
        },
      ]),
    });
    expect(screen.getAllByTestId("history-row")).toHaveLength(1);
    const lines = screen.getAllByTestId("history-line").map((line) => line.textContent);
    expect(lines).toEqual(["P1 08:00 - 10:00 WIB Lengkap", "P2 Masuk 14:00 WIB Sedang Bekerja"]);
  });

  it("shows the break and missing Clock Out names, and hides a flag-like kind (AC17, AC22)", () => {
    show({
      data: history([{ work_date: "2027-01-05", periods: [period({ anomalies: ["BREAK_OVER", "MISSING_CLOCK_OUT", "OUT_OF_ZONE", "LATE"] })] }]),
    });
    const row = screen.getByTestId("history-row").textContent ?? "";
    expect(row).toContain("Istirahat Lebih, Lupa Absen Pulang");
    expect(row).not.toMatch(/titik absen|OUT_OF_ZONE|zona/i);
  });

  it("says Lupa Absen Pulang once when the status line already says it", () => {
    show({
      data: history([
        { work_date: "2027-01-05", periods: [period({ daily_status: "MISSING_CLOCK_OUT", effective_out_at: null, anomalies: ["MISSING_CLOCK_OUT"] })] },
      ]),
    });
    expect(screen.getByTestId("history-row").textContent?.match(/Lupa Absen Pulang/g)).toHaveLength(1);
  });

  it("says so when the month is empty, with no table", () => {
    show({ data: history([]) });
    expect(screen.getByText("Belum ada absensi bulan ini.")).toBeTruthy();
    expect(document.querySelector("table")).toBeNull();
  });

  it("shows a skeleton while it loads and Muat Ulang when the read fails", () => {
    show({ data: undefined, isLoading: true });
    expect(screen.getByTestId("history-skeleton")).toBeTruthy();
    cleanup();
    const { onRetry } = show({ data: undefined, isError: true });
    fireEvent.click(screen.getByRole("button", { name: "Muat Ulang" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});

describe("the month select (ui.md → Month history)", () => {
  it("moves one month back and forward", () => {
    const { onMonthChange } = show();
    fireEvent.click(screen.getByRole("button", { name: "Bulan sebelumnya" }));
    fireEvent.click(screen.getByRole("button", { name: "Bulan berikutnya" }));
    expect(onMonthChange.mock.calls).toEqual([["2026-12"], ["2027-02"]]);
  });

  it("turns the forward arrow off at the current month", () => {
    show({ month: "2027-02", maxMonth: "2027-02" });
    expect(screen.getByRole("button", { name: "Bulan berikutnya" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByRole("button", { name: "Bulan sebelumnya" }).hasAttribute("disabled")).toBe(false);
  });
});

describe("the day detail (BR27, AC38)", () => {
  const open = () => fireEvent.click(screen.getByTestId("history-row"));

  it("opens a Sheet with the original and effective times, the break total, and the own note as plain text (AC69)", () => {
    const markup = "<script>alert(1)</script> macet";
    show({ data: history([{ work_date: "2027-01-05", periods: [period({ break_minutes: 45, note: markup })] }]) });
    open();
    const sheet = within(screen.getByRole("dialog"));
    expect(sheet.getByText("Rincian Hari")).toBeTruthy();
    const block = sheet.getByTestId("day-period").textContent ?? "";
    expect(block).toContain("Masuk asli09:40 WIB");
    expect(block).toContain("Masuk efektif09:12 WIB");
    expect(block).toContain("Istirahat45 menit");
    expect(sheet.getByTestId("day-note").textContent).toBe(`Catatan: ${markup}`);
    expect(document.querySelector("script")).toBeNull();
  });

  it("shows the original and effective times of the day in the zone of the day, each with its label", () => {
    show({ data: history([{ work_date: "2027-01-05", time_zone: "Asia/Makassar", periods: [period()] }]) });
    open();
    const block = within(screen.getByRole("dialog")).getByTestId("day-period").textContent ?? "";
    expect(block).toContain("Masuk asli10:40 WITA");
    expect(block).toContain("Masuk efektif10:12 WITA");
    expect(block).toContain("Pulang efektif18:35 WITA");
  });

  it("keeps Ajukan Koreksi off with 'Segera hadir' until Permohonan ships (N9)", () => {
    show();
    open();
    const button = screen.getByRole("button", { name: "Ajukan Koreksi (Segera hadir)" });
    expect(button.hasAttribute("disabled")).toBe(true);
  });

  it("loads no evidence until the employee taps a photo button (BR47)", () => {
    show();
    open();
    expect(evidence.calls.filter((id) => id !== undefined)).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: "Lihat Foto Masuk" }));
    expect(evidence.calls).toContain(IN_ID);
    expect(evidence.calls).not.toContain(OUT_ID);
  });

  it("shows the own selfie and the point with a map link while they exist (AC38)", () => {
    evidence.result = {
      data: {
        removed: false,
        items: [
          {
            punch_id: IN_ID,
            kind: "CLOCK_IN",
            selfie_url: "https://s3.example.test/selfie.jpg?sig=1",
            selfie_url_expires_at: "2027-01-05T02:13:00Z",
            latitude: -6.2,
            longitude: 106.8,
            position_at: "2027-01-05T02:12:00Z",
          },
        ],
      },
      isLoading: false,
      isError: false,
      error: null,
    };
    show();
    open();
    fireEvent.click(screen.getByRole("button", { name: "Lihat Foto Masuk" }));
    expect(screen.getByAltText("Lihat Foto Masuk").getAttribute("src")).toBe("https://s3.example.test/selfie.jpg?sig=1");
    const link = screen.getByRole("link", { name: "Buka di Peta" });
    expect(link.getAttribute("href")).toBe("https://www.openstreetmap.org/?mlat=-6.2&mlon=106.8#map=18/-6.2/106.8");
    expect(link.getAttribute("rel")).toContain("noopener");
  });

  it("never puts a javascript: URL into an img", () => {
    evidence.result = {
      data: {
        removed: false,
        items: [{ punch_id: IN_ID, kind: "CLOCK_IN", selfie_url: "javascript:alert(1)", selfie_url_expires_at: "x", latitude: 1, longitude: 2, position_at: "x" }],
      },
      isLoading: false,
      isError: false,
      error: null,
    };
    show();
    open();
    fireEvent.click(screen.getByRole("button", { name: "Lihat Foto Masuk" }));
    expect(document.querySelector("img")).toBeNull();
    expect(screen.getByText("Foto tidak dapat ditampilkan.")).toBeTruthy();
  });

  it("says the evidence is removed after the retention period (BR25)", () => {
    evidence.result = { data: { items: [], removed: true }, isLoading: false, isError: false, error: null };
    show();
    open();
    fireEvent.click(screen.getByRole("button", { name: "Lihat Foto Masuk" }));
    expect(screen.getByText("Bukti sudah dihapus sesuai masa simpan.")).toBeTruthy();
  });

  it("shows 'Bukti tidak tersedia.' for a 404 of the API", () => {
    evidence.result = { data: undefined, isLoading: false, isError: true, error: new ApiClientError(404, "Not found", { code: "NOT_FOUND" }) };
    show();
    open();
    fireEvent.click(screen.getByRole("button", { name: "Lihat Foto Masuk" }));
    expect(screen.getByRole("alert").textContent).toBe("Bukti tidak tersedia.");
  });
});

describe("the words of the screen (AC24)", () => {
  it("holds no forbidden word", () => {
    show({ data: history([{ work_date: "2027-01-05", periods: [period({ late_minutes: 12, anomalies: ["BREAK_OVER"] })] }]) });
    fireEvent.click(screen.getByTestId("history-row"));
    expect(document.body.textContent).not.toMatch(/potongan|denda|sanksi|clock in|clock out/i);
  });
});
