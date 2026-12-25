/** @vitest-environment jsdom */
// T24 (employee, phone only): the screen `/me/attendance` and the punch flow. AC1, AC2, AC7, AC11, AC14, AC24, AC36, AC42, AC49,
// AC68, AC69, AC70, AC84.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { AttendancePeriodDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
  result: { data: undefined, isLoading: false, isError: false, refetch: vi.fn() } as Record<string, unknown>,
}));
vi.mock("@/features/attendance/use.attendance", () => ({ useAttendanceToday: () => state.result }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));
vi.mock("@/features/attendance/attendance.service", () => ({
  createChallenge: vi.fn(),
  clockIn: vi.fn(),
  clockOut: vi.fn(),
  startBreak: vi.fn(),
  endBreak: vi.fn(),
}));
vi.mock("@/features/attendance/geolocation", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/features/attendance/geolocation")>()),
  readPosition: vi.fn(),
}));
vi.mock("@/features/attendance/camera", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/features/attendance/camera")>()),
  openCamera: vi.fn(),
  closeCamera: vi.fn(),
  captureFrame: vi.fn(),
}));
vi.mock("@/features/attendance/device-id", () => ({ getDeviceId: () => "d".repeat(32) }));

import * as attendanceService from "@/features/attendance/attendance.service";
import { CameraError, captureFrame, openCamera } from "@/features/attendance/camera";
import { PositionError, readPosition } from "@/features/attendance/geolocation";
import { AttendanceTodayPage } from "@/features/attendance/components/today/attendance-today-page";

const TZ = "Asia/Jakarta";
const period = (overrides: Partial<AttendancePeriodDTO> = {}): AttendancePeriodDTO => ({
  occurrence_no: 1,
  planned_start_at: "2027-01-05T02:00:00Z", // 09:00 WIB
  planned_end_at: "2027-01-05T10:30:00Z", // 17:30 WIB
  state: "NEXT",
  break_minutes: 0,
  late_minutes: 0,
  early_leave_minutes: 0,
  ...overrides,
});
const todayOf = (overrides: Partial<ResponseAttendanceTodayDTO> = {}): ResponseAttendanceTodayDTO => ({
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
const show = (today: ResponseAttendanceTodayDTO) => {
  state.result = { data: today, isLoading: false, isError: false, refetch: vi.fn() };
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const store = createStore();
  const tree = () => (
    <Provider store={store}>
      <QueryClientProvider client={qc}>
        <AttendanceTodayPage />
      </QueryClientProvider>
    </Provider>
  );
  const view = render(tree());
  /** Shows new day data in the same mounted screen, as a refetch does. A new element forces the render. */
  const update = (next: ResponseAttendanceTodayDTO) => {
    state.result = { data: next, isLoading: false, isError: false, refetch: vi.fn() };
    view.rerender(tree());
  };
  return { ...view, update };
};

const photo = new File([new Uint8Array(10)], "selfie.jpg", { type: "image/jpeg" });
const stored = { punch_id: "p1" } as never;
let urlSpy: ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.mocked(attendanceService.createChallenge).mockResolvedValue({ challenge: "c".repeat(24), expires_at: "2027-01-05T02:02:00Z" });
  vi.mocked(readPosition).mockResolvedValue({ latitude: -6.2, longitude: 106.8, accuracy_m: 12, position_at: "2027-01-05T02:00:00.000Z" });
  vi.mocked(openCamera).mockResolvedValue({ getTracks: () => [] } as unknown as MediaStream);
  vi.mocked(captureFrame).mockResolvedValue(photo);
  urlSpy = vi.fn(() => "blob:preview");
  Object.defineProperty(URL, "createObjectURL", { configurable: true, value: urlSpy });
  Object.defineProperty(URL, "revokeObjectURL", { configurable: true, value: vi.fn() });
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.useRealTimers();
  state.result = { data: undefined, isLoading: false, isError: false, refetch: vi.fn() };
});

/** Opens the flow and walks Lokasi and Foto up to Konfirmasi. */
async function walkToConfirm(buttonName = "Absen Masuk") {
  fireEvent.click(screen.getByRole("button", { name: buttonName }));
  await screen.findByText(/Akurasi 12 m/);
  fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
  fireEvent.click(await screen.findByRole("button", { name: "Ambil Foto" }));
  await screen.findByAltText("Foto absen");
  fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
  await screen.findByText("Waktu absen dicatat dari jam server.");
}

describe("the status header and the sections (AC1, AC2, AC84)", () => {
  it("shows the date, the work mode, the location, the zone state, and the plan", () => {
    show(todayOf());
    expect(screen.getByText("Selasa 5 Jan 2027")).toBeTruthy();
    expect(screen.getByTestId("work-mode").textContent).toBe("WFO");
    expect(within(screen.getByTestId("work-place")).getByText("Office 1")).toBeTruthy();
    expect(screen.getByTestId("zone-state").textContent).toBe("Titik absen siap");
    expect(screen.getByTestId("schedule-summary").textContent).toBe("Jadwal 09:00 - 17:30");
  });

  it("lists every period of a split day with its state, and shows no period number picker (AC84)", () => {
    show(
      todayOf({
        periods: [
          period({ state: "DONE", effective_in_at: "2027-01-05T02:05:00Z", effective_out_at: "2027-01-05T05:00:00Z" }),
          period({ occurrence_no: 2, planned_start_at: "2027-01-05T07:00:00Z", planned_end_at: "2027-01-05T10:30:00Z", state: "NOT_OPEN" }),
        ],
        next_action: { kind: "CLOCK_IN", occurrence_no: 2, reason: "WINDOW_NOT_OPEN", opens_at: "2027-01-05T06:00:00Z" },
      }),
    );
    const lines = screen.getAllByTestId("period-line");
    expect(lines.map((line) => line.getAttribute("data-state"))).toEqual(["DONE", "NOT_OPEN"]);
    expect(within(lines[0]!).getByText("Selesai")).toBeTruthy();
    expect(within(lines[1]!).getByText("Belum dibuka")).toBeTruthy();
    expect(screen.getByTestId("schedule-summary").textContent).toBe("Jadwal 09:00 - 17:302 periode");
    expect(screen.getByTestId("action-reason").textContent).toBe("Periode 2 dibuka pukul 13:00");
    expect(screen.getByRole("button", { name: "Absen Masuk" }).hasAttribute("disabled")).toBe(true);
    expect(screen.queryByRole("combobox")).toBeNull();
  });

  it("shows the times of the record and the break total", () => {
    show(
      todayOf({
        periods: [period({ state: "IN_PROGRESS", effective_in_at: "2027-01-05T02:12:00Z", late_minutes: 12 })],
        next_action: { kind: "CLOCK_OUT", occurrence_no: 1, reason: null },
        break: { open: false, total_minutes: 30, allowance_minutes: 60, over_minutes: 0 },
      }),
    );
    expect(screen.getByTestId("time-row").textContent).toContain("Masuk09:12Pulang-");
    expect(screen.getByTestId("time-row").textContent).toContain("Terlambat 12 menit");
    expect(screen.getByTestId("break-summary").textContent).toBe("Istirahat30 menitdari 60 menit");
  });

  it("shows a skeleton while it loads and Muat Ulang when the read fails", () => {
    state.result = { data: undefined, isLoading: true, isError: false, refetch: vi.fn() };
    const first = render(<AttendanceTodayPage />);
    expect(screen.getByTestId("attendance-skeleton")).toBeTruthy();
    first.unmount();
    const refetch = vi.fn();
    state.result = { data: undefined, isLoading: false, isError: true, refetch };
    render(<AttendanceTodayPage />);
    fireEvent.click(screen.getByRole("button", { name: "Muat Ulang" }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });
});

describe("the sticky button and its reason (AC1, AC2, AC14, AC36)", () => {
  it("shows Absen Masuk as the one primary action and no reason when it is on", () => {
    show(todayOf());
    expect(screen.getByRole("button", { name: "Absen Masuk" }).hasAttribute("disabled")).toBe(false);
    expect(screen.queryByTestId("action-reason")).toBeNull();
  });

  it("turns the button off before the window opens and names the opening time (AC1)", () => {
    show(todayOf({ next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: "WINDOW_NOT_OPEN", opens_at: "2027-01-04T23:00:00Z" } }));
    expect(screen.getByRole("button", { name: "Absen Masuk" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId("action-reason").textContent).toBe("Absen masuk dibuka pukul 06:00");
  });

  it.each([
    ["DAY_OFF", "Hari ini libur. Tidak ada jadwal kerja."],
    ["NO_PLANNED_WORK", "Belum ada jadwal untuk hari ini."],
    ["NO_GEOFENCE", "Titik absen belum diatur untuk lokasi ini. Hubungi HR."],
  ] as const)("shows the reason %s under the disabled button (AC2, AC14)", (reason, text) => {
    show(todayOf({ periods: [], next_action: { kind: "CLOCK_IN", reason } }));
    expect(screen.getByRole("button", { name: "Absen Masuk" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId("action-reason").textContent).toBe(text);
  });

  it("shows the privacy banner with its link and turns the button off (AC36)", () => {
    show(todayOf({ privacy_acknowledged: false }));
    const strip = within(screen.getByTestId("message-strip"));
    expect(strip.getByText("Baca pemberitahuan privasi dulu")).toBeTruthy();
    expect(strip.getByRole("link", { name: "Buka Pemberitahuan Privasi" }).getAttribute("href")).toBe("/me/privacy-notice");
    // DESIGN.md → Touch: 44 px. The primary color fails the contrast on the warning surface (QA Q5).
    const privacyLink = strip.getByRole("link", { name: "Buka Pemberitahuan Privasi" });
    expect(privacyLink.classList.contains("min-h-11")).toBe(true);
    expect(privacyLink.classList.contains("text-warning")).toBe(true);
    expect(screen.getByRole("button", { name: "Absen Masuk" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId("action-reason").textContent).toBe("Baca pemberitahuan privasi dulu.");
  });

  it("shows one message strip at most (DS-M02)", () => {
    show(todayOf({ privacy_acknowledged: false, periods: [period({ state: "MISSING_CLOCK_OUT" })] }));
    expect(screen.getAllByTestId("message-strip")).toHaveLength(1);
  });

  it("shows no button for a complete day", () => {
    show(todayOf({ periods: [period({ state: "DONE" })], next_action: { kind: "NONE", reason: "DAY_COMPLETE" } }));
    expect(screen.queryByRole("button", { name: /Absen (Masuk|Pulang)/ })).toBeNull();
  });
});

describe("breaks (A12): the key only", () => {
  const working = () =>
    todayOf({
      periods: [period({ state: "IN_PROGRESS" })],
      next_action: { kind: "CLOCK_OUT", occurrence_no: 1, reason: null },
    });

  it("offers Mulai Istirahat at work and sends the key only", async () => {
    vi.mocked(attendanceService.startBreak).mockResolvedValue({} as never);
    show(working());
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await waitFor(() => expect(attendanceService.startBreak).toHaveBeenCalledTimes(1));
    expect(vi.mocked(attendanceService.startBreak).mock.calls[0]).toEqual([expect.stringMatching(/^[0-9a-f-]{36}$/)]);
  });

  it("offers Selesai Istirahat while a break is open", () => {
    show({ ...working(), break: { open: true, total_minutes: 0, allowance_minutes: 60, over_minutes: 0 } });
    expect(screen.getByRole("button", { name: "Selesai Istirahat" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Mulai Istirahat" })).toBeNull();
  });

  it("offers no break button before the work starts", () => {
    show(todayOf());
    expect(screen.queryByRole("button", { name: /Istirahat/ })).toBeNull();
  });

  it("a lost answer keeps the key, so the next tap is a replay and not a second break (BR4)", async () => {
    vi.mocked(attendanceService.startBreak).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({} as never);
    show(working());
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await screen.findByText("Istirahat belum terkirim. Periksa jaringan lalu coba lagi.");
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await waitFor(() => expect(attendanceService.startBreak).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.startBreak).mock.calls;
    expect(second?.[0]).toBe(first?.[0]);
  });

  it("keeps the break button for a resend when the day data turns empty while the answer is lost (FS12)", async () => {
    vi.mocked(attendanceService.startBreak).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({} as never);
    const view = show(working());
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await screen.findByText("Istirahat belum terkirim. Periksa jaringan lalu coba lagi.");
    view.update(todayOf({ periods: [], break: undefined, next_action: { kind: "NONE", reason: "DAY_COMPLETE" } }));
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await waitFor(() => expect(attendanceService.startBreak).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.startBreak).mock.calls;
    expect(second?.[0]).toBe(first?.[0]);
  });

  it("a confirmed refusal shows its message (BREAK_ALREADY_OPEN) and frees the attempt: the next tap is a new send, not a resend (FS12)", async () => {
    vi.mocked(attendanceService.startBreak).mockRejectedValue(new ApiClientError(409, "Istirahat sudah dimulai", { code: "BREAK_ALREADY_OPEN" }));
    show(working());
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await screen.findByText("Istirahat sudah dimulai");
    fireEvent.click(screen.getByRole("button", { name: "Mulai Istirahat" }));
    await waitFor(() => expect(attendanceService.startBreak).toHaveBeenCalledTimes(2));
    // Nothing was stored, so an unchanged retry may keep its key (BR11); the outcome layer decides, not the screen.
    const [first, second] = vi.mocked(attendanceService.startBreak).mock.calls;
    expect(second?.[0]).toBe(first?.[0]);
  });
});

describe("the punch flow (ui.md → Punch steps)", () => {
  it("walks Lokasi, Foto, Konfirmasi and sends a Clock In (AC1, AC49)", async () => {
    vi.mocked(attendanceService.clockIn).mockResolvedValue(stored);
    show(todayOf());
    await walkToConfirm();
    expect(screen.getByText(/Langkah 3 dari 3/)).toBeTruthy();
    // AC49: no file input and no gallery at any step.
    expect(document.querySelector("input[type=file]")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(1));
    expect(attendanceService.clockOut).not.toHaveBeenCalled();
    // The flow closes after the success.
    await waitFor(() => expect(screen.queryByText("Waktu absen dicatat dari jam server.")).toBeNull());
  });

  it("has no file input at the step Foto (AC49)", async () => {
    show(todayOf());
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText(/Akurasi 12 m/);
    fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
    await screen.findByRole("button", { name: "Ambil Foto" });
    expect(document.querySelector("input[type=file]")).toBeNull();
    expect(screen.queryByRole("button", { name: /galeri|pilih file|unggah/i })).toBeNull();
  });

  it("blocks Lanjut when the accuracy is above the limit of the server, and says so (AC7)", async () => {
    vi.mocked(readPosition).mockResolvedValue({ latitude: -6.2, longitude: 106.8, accuracy_m: 80, position_at: "2027-01-05T02:00:00.000Z" });
    show(todayOf({ max_accuracy_m: 50 }));
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText("Akurasi 80 m. Akurasi kurang baik, coba lagi");
    expect(screen.getByRole("button", { name: "Lanjut" }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
  });

  it("uses the limit that the server returns, not a number of its own (BR36)", async () => {
    vi.mocked(readPosition).mockResolvedValue({ latitude: -6.2, longitude: 106.8, accuracy_m: 80, position_at: "2027-01-05T02:00:00.000Z" });
    show(todayOf({ max_accuracy_m: 100 }));
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText("Akurasi 80 m. Akurasi baik");
    expect(screen.getByRole("button", { name: "Lanjut" }).hasAttribute("disabled")).toBe(false);
  });

  it("shows the browser text when the location is denied, with Coba Lagi", async () => {
    vi.mocked(readPosition).mockRejectedValue(new PositionError("DENIED"));
    show(todayOf());
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText("Izinkan akses lokasi di pengaturan browser.");
    expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Lanjut" }).hasAttribute("disabled")).toBe(true);
  });

  it("shows the browser text when the camera is denied, with Coba Lagi", async () => {
    vi.mocked(openCamera).mockRejectedValue(new CameraError("DENIED"));
    show(todayOf());
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText(/Akurasi 12 m/);
    fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
    await screen.findByText("Izinkan akses kamera di pengaturan browser.");
    expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
  });

  it("Ulangi Foto retakes and Kembali returns a step", async () => {
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    await screen.findByAltText("Foto absen");
    fireEvent.click(screen.getByRole("button", { name: "Ulangi Foto" }));
    await screen.findByRole("button", { name: "Ambil Foto" });
  });

  it("Batal leaves the flow and sends nothing", async () => {
    show(todayOf());
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText(/Akurasi 12 m/);
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    await waitFor(() => expect(screen.queryByText(/Langkah 1 dari 3/)).toBeNull());
    expect(attendanceService.clockIn).not.toHaveBeenCalled();
  });

  // pr129d-r1-s0-F1: the sheet has no trigger, so the page gives the focus back after the panel leaves.
  it("Escape gives the focus back to the action button that opened the flow", async () => {
    show(todayOf());
    const button = screen.getByRole("button", { name: "Absen Masuk" });
    button.focus();
    fireEvent.click(button);
    await screen.findByText(/Akurasi 12 m/);
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    await waitFor(() => expect(screen.queryByText(/Langkah 1 dari 3/)).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(button));
  });

  it("gives the focus to the page heading when the action button is off after the flow", async () => {
    const heading = document.createElement("h1");
    heading.textContent = "Absensi";
    document.body.prepend(heading);
    const view = show(todayOf());
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText(/Akurasi 12 m/);
    view.update(todayOf({ next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: "DAY_OFF" } }));
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    await waitFor(() => expect(document.activeElement).toBe(heading));
    heading.remove();
  });
});

describe("motion (schedule AC167, DESIGN.md → Motion)", () => {
  const split = (second: Partial<AttendancePeriodDTO>) =>
    todayOf({
      periods: [period({ state: "DONE", effective_in_at: "2027-01-05T02:00:00Z", effective_out_at: "2027-01-05T03:00:00Z" }), period({ occurrence_no: 2, ...second })],
      next_action: { kind: "CLOCK_IN", occurrence_no: 2, reason: null },
    });
  const freshMarks = () => [...document.querySelectorAll("[data-fresh]")].map((mark) => mark.closest("li, [data-testid=time-row]"));

  it("a page load marks no record as fresh, so nothing moves", () => {
    show(split({ effective_in_at: "2027-01-05T04:00:00Z" }));
    expect(freshMarks()).toEqual([]);
  });

  it("after a punch only the period and the time of that punch are fresh", async () => {
    vi.mocked(attendanceService.clockIn).mockImplementation(async () => {
      state.result = { ...state.result, data: split({ state: "IN_PROGRESS", effective_in_at: "2027-01-05T04:00:00Z" }) };
      return { punch_id: "p2", kind: "CLOCK_IN", occurrence_no: 2 } as never;
    });
    show(split({}));
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await waitFor(() => expect(document.querySelectorAll("[data-fresh]")).toHaveLength(2));
    expect(freshMarks()).toEqual([screen.getAllByTestId("period-line")[1], screen.getAllByTestId("time-row")[1]]);
    expect(document.querySelector("dd[data-fresh]")?.textContent).toBe("11:00");
  });

  it("the steps know their direction, and the first step has none", async () => {
    show(todayOf());
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText(/Akurasi 12 m/);
    const direction = () => screen.getByTestId("punch-steps").getAttribute("data-direction");
    expect(direction()).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
    expect(direction()).toBe("forward");
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    expect(direction()).toBe("back");
  });

  it("a closed flow keeps nothing: the next one starts at Lokasi with a new challenge and no photo", async () => {
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await new Promise((resolve) => setTimeout(resolve, 0));
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByText(/Langkah 1 dari 3/);
    await waitFor(() => expect(createChallengeCalls()).toBe(2));
    await screen.findByText(/Akurasi 12 m/);
    fireEvent.click(screen.getByRole("button", { name: "Lanjut" }));
    expect(await screen.findByRole("button", { name: "Ambil Foto" })).toBeTruthy();
  });
});

describe("the note step (AC11, AC68, AC69, AC70)", () => {
  const noteRequired = new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" });

  it("puts Kembali left of Kirim Absen in one row and Kembali returns to Konfirmasi (DESIGN.md → Punch flow)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(noteRequired);
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Tulis catatan sebelum absen dikirim.");
    const back = screen.getByRole("button", { name: "Kembali" });
    const send = screen.getByRole("button", { name: "Kirim Absen" });
    expect(back.parentElement).toBe(send.parentElement);
    expect(back.compareDocumentPosition(send) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getAllByRole("button", { name: "Kembali" })).toHaveLength(1);
    fireEvent.click(back);
    await screen.findByText("Waktu absen dicatat dari jam server.");
  });

  it("opens the fourth step after NOTE_REQUIRED, names no flag, and resends with the note (AC11, AC68)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(noteRequired).mockResolvedValueOnce(stored);
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Tulis catatan sebelum absen dikirim.");
    // AC70: the generic text names nothing, not even the zone.
    expect(screen.getByRole("dialog").textContent).not.toMatch(/titik absen|zona|zone|flag|curang|mencurigakan/i);
    fireEvent.change(screen.getByLabelText(/Catatan Absen/), { target: { value: "Macet di jalan tol" } });
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(first?.note).toBeUndefined();
    // AC68: the first send stored nothing, so the send with the note keeps the key and the challenge.
    expect(second).toMatchObject({ note: "Macet di jalan tol", idempotency_key: first?.idempotency_key, challenge: first?.challenge });
  });

  it("refuses a note shorter than 10 characters at the field and sends nothing (BR48)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(noteRequired);
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Tulis catatan sebelum absen dikirim.");
    fireEvent.change(screen.getByLabelText(/Catatan Absen/), { target: { value: "pendek" } });
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Catatan minimal 10 karakter");
    expect(attendanceService.clockIn).toHaveBeenCalledTimes(1);
  });

  it("keeps a note with markup as plain text and sends it unchanged (AC69)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(noteRequired).mockResolvedValueOnce(stored);
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Tulis catatan sebelum absen dikirim.");
    const markup = "<script>alert(1)</script> macet total";
    fireEvent.change(screen.getByLabelText(/Catatan Absen/), { target: { value: markup } });
    expect((screen.getByLabelText(/Catatan Absen/) as HTMLTextAreaElement).value).toBe(markup);
    expect(document.querySelector("script[src], body script")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(2));
    expect(vi.mocked(attendanceService.clockIn).mock.calls[1]?.[0].note).toBe(markup);
  });

  it("names the zone only when the server says OUT_OF_ZONE", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(
      new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED", details: { zone_result: "OUT_OF_ZONE" } }),
    );
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Lokasi kamu di luar titik absen. Tulis catatan sebelum absen dikirim.");
  });
});

describe("refusals and a lost answer (AC42, AC70)", () => {
  it("shows the generic refusal for a suspicious punch and names no flag (AC70)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new ApiClientError(422, "x", { code: "SUSPICIOUS_PUNCH", flag: "IMPLAUSIBLE_TRAVEL" }));
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Absen ditolak. Hubungi HR.");
    expect(document.body.textContent).not.toMatch(/IMPLAUSIBLE|TRAVEL|flag|perjalanan/i);
    expect(screen.queryByRole("button", { name: "Kirim Ulang" })).toBeNull();
  });

  it("shows the network alert with Kirim Ulang and the disabled Ajukan Koreksi, and resends (AC42)", async () => {
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: false });
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce(stored);
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Absen belum terkirim. Periksa jaringan lalu coba lagi.");
    expect(screen.getByRole("button", { name: /Ajukan Koreksi/ }).hasAttribute("disabled")).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: true });
  });

  it("asks the DS-M07 question before it closes on a lost answer, and a reopened flow shows Kirim Ulang with the same key (FS12)", async () => {
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: true });
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce(stored);
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Absen belum diketahui berhasil atau tidak.");
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    const question = await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" });
    fireEvent.click(within(question).getByRole("button", { name: "Tutup" }));
    await waitFor(() => expect(screen.queryByText(/Langkah 3 dari 3/)).toBeNull());
    // The slot belongs to the screen: the next flow opens on the lost answer, with no new location step.
    fireEvent.click(screen.getByRole("button", { name: "Absen Masuk" }));
    await screen.findByRole("button", { name: "Kirim Ulang" });
    expect(attendanceService.createChallenge).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    expect(second?.photo).toBe(first?.photo);
  });

  it("shows 'belum diketahui' for a lost answer while online (AC42)", async () => {
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: true });
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new ApiClientError(502, "Bad gateway"));
    show(todayOf());
    await walkToConfirm();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Absen" }));
    await screen.findByText("Absen belum diketahui berhasil atau tidak.");
    expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
  });
});

describe("the early Clock Out notice (BR13, AC24)", () => {
  const atWork = () =>
    todayOf({ periods: [period({ state: "IN_PROGRESS" })], next_action: { kind: "CLOCK_OUT", occurrence_no: 1, reason: null } });

  it("asks before the camera with the shortfall and never says denda, potongan, or sanksi (AC24)", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2027-01-05T10:00:00Z")); // 30 minutes before 17:30 WIB
    show(atWork());
    fireEvent.click(screen.getByRole("button", { name: "Absen Pulang" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Kamu pulang 30 menit lebih awal dari jadwal. Lanjut Absen Pulang?")).toBeTruthy();
    expect(document.body.textContent).not.toMatch(/denda|potongan|sanksi/i);
    expect(readPosition).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByRole("button", { name: "Lanjut" }));
    await screen.findByText(/Langkah 1 dari 3/);
  });

  it("Kembali closes the notice and opens no flow", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2027-01-05T10:00:00Z"));
    show(atWork());
    fireEvent.click(screen.getByRole("button", { name: "Absen Pulang" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Kembali" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(createChallengeCalls()).toBe(0);
  });

  it("opens the flow directly at or after the planned end", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2027-01-05T10:31:00Z"));
    show(atWork());
    fireEvent.click(screen.getByRole("button", { name: "Absen Pulang" }));
    await screen.findByText(/Langkah 1 dari 3/);
    expect(screen.queryByText(/lebih awal/)).toBeNull();
  });
});

const createChallengeCalls = () => vi.mocked(attendanceService.createChallenge).mock.calls.length;

describe("the words of the screen (AC24, DS-W)", () => {
  it("holds no forbidden word and no English action label", () => {
    show(todayOf({ periods: [period({ state: "MISSING_CLOCK_OUT" })] }));
    expect(document.body.textContent).not.toMatch(/potongan|denda|sanksi|clock in|clock out|check-in|geofence/i);
  });
});
