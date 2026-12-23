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

  it("clamps a future month of the URL to the current month: no read and no view of a month that has not begun", () => {
    state.search = { month: "2099-12" };
    render(<AttendanceHistoryPage />);
    expect(state.read).not.toHaveBeenCalledWith({ month: "2099-12" });
    expect(state.read).toHaveBeenCalledWith({ month: "2027-02" });
    expect(screen.getByTestId("month-label").textContent).toBe("Februari 2027");
    expect(screen.getByRole("button", { name: "Bulan berikutnya" }).hasAttribute("disabled")).toBe(true);
  });
});
