/** @vitest-environment jsdom */
// s7-F1: the month of the URL is clamped to the current month before the read and before the view.
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({
  search: { month: undefined as string | undefined },
  navigate: vi.fn(),
  read: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useSearch: () => state.search,
  useNavigate: () => state.navigate,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/attendance/use.attendance", () => ({
  useMyAttendanceHistory: (query: { month: string }) => {
    state.read(query);
    return { data: { month: query.month, days: [] }, isLoading: false, isError: false, refetch: vi.fn() };
  },
  useMyPunchEvidence: () => ({ data: undefined, isLoading: false, isError: false, error: null }),
}));

import { AttendanceHistoryPage } from "@/features/attendance/components/history/attendance-history-page";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2027-02-10T03:00:00Z"));
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
  state.search = { month: undefined };
});

describe("AttendanceHistoryPage", () => {
  it("reads the current month when the URL has none", () => {
    render(<AttendanceHistoryPage />);
    expect(state.read).toHaveBeenCalledWith({ month: "2027-02" });
    expect(screen.getByTestId("month-label").textContent).toBe("Februari 2027");
  });

  it("keeps a past month of the URL", () => {
    state.search = { month: "2026-11" };
    render(<AttendanceHistoryPage />);
    expect(state.read).toHaveBeenCalledWith({ month: "2026-11" });
    expect(screen.getByTestId("month-label").textContent).toBe("November 2026");
  });

  it("s7-F1: clamps a month of a later year, and keeps the month before the year boundary, in the read and in the view (r2-07-F1)", () => {
    // The clock is 2027-02-10. A URL month of the next year clamps to 2027-02; December of the last year stays.
    for (const [url, shown, label] of [
      ["2028-01", "2027-02", "Februari 2027"],
      ["2027-12", "2027-02", "Februari 2027"],
      ["2027-03", "2027-02", "Februari 2027"],
      ["2026-12", "2026-12", "Desember 2026"],
      ["2027-01", "2027-01", "Januari 2027"],
    ] as const) {
      state.read.mockClear();
      state.search = { month: url };
      render(<AttendanceHistoryPage />);
      expect(state.read).toHaveBeenCalledWith({ month: shown });
      expect(state.read).not.toHaveBeenCalledWith({ month: url === shown ? "never" : url });
      expect(screen.getByTestId("month-label").textContent).toBe(label);
      cleanup();
    }
  });

  it("s7-F1 (r3): across a year end, the month after the current one clamps back: current 2026-12 and URL 2027-01 read and show 2026-12", () => {
    vi.setSystemTime(new Date("2026-12-15T03:00:00Z"));
    state.search = { month: "2027-01" };
    render(<AttendanceHistoryPage />);
    expect(state.read).toHaveBeenCalledWith({ month: "2026-12" });
    expect(state.read).not.toHaveBeenCalledWith({ month: "2027-01" });
    expect(screen.getByTestId("month-label").textContent).toBe("Desember 2026");
    expect(screen.getByRole("button", { name: "Bulan berikutnya" }).hasAttribute("disabled")).toBe(true);
    cleanup();
    // The current month itself and the month before it stay as they are.
    for (const [url, label] of [["2026-12", "Desember 2026"], ["2026-11", "November 2026"]] as const) {
      state.read.mockClear();
      state.search = { month: url };
      render(<AttendanceHistoryPage />);
      expect(state.read).toHaveBeenCalledWith({ month: url });
      expect(screen.getByTestId("month-label").textContent).toBe(label);
      cleanup();
    }
  });

  it("clamps a future month of the URL to the current month: no read and no view of a month that has not begun", () => {
    state.search = { month: "2099-12" };
    render(<AttendanceHistoryPage />);
    expect(state.read).not.toHaveBeenCalledWith({ month: "2099-12" });
    expect(state.read).toHaveBeenCalledWith({ month: "2027-02" });
    expect(screen.getByTestId("month-label").textContent).toBe("Februari 2027");
    expect(screen.getByRole("button", { name: "Bulan berikutnya" }).hasAttribute("disabled")).toBe(true);
  });
});
