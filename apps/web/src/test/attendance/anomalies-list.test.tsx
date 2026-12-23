/** @vitest-environment jsdom */
// T28 (HR, desktop): `/attendance/anomalies`. AC23, AC24 (no penalty word), AC52 (the count of refused attempts).
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AttendanceAnomalyRowDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
  list: { data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() } as Record<string, unknown>,
  table: {
    queryParams: { from: "2027-01-04", until: "2027-01-10", page: 1, take: 25 } as Record<string, unknown>,
    page: 1,
    take: 25,
    setPage: vi.fn(),
    setKind: vi.fn(),
    setDivision: vi.fn(),
    setRange: vi.fn(),
    reset: vi.fn(),
  },
}));

vi.mock("@/features/attendance/use.attendance", () => ({ useAttendanceAnomalies: () => state.list }));
vi.mock("@/features/attendance/use.attendance-list-state", () => ({ useAnomaliesListState: () => state.table }));
vi.mock("@/features/organization/use.organization", () => ({
  useDivisionLookup: () => ({ data: { items: [{ id: "44444444-4444-4444-8444-444444444444", name: "Operasional" }] }, isLoading: false }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ to, children, params: _params, ...rest }: { to: string; children: ReactNode; params?: unknown }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));

import { AnomaliesList } from "@/features/attendance/components/anomalies/anomalies-list";

const row = (overrides: Partial<AttendanceAnomalyRowDTO> = {}): AttendanceAnomalyRowDTO => ({
  id: "11111111-1111-4111-8111-111111111111",
  record_id: "22222222-2222-4222-8222-222222222222",
  employee_id: "33333333-3333-4333-8333-333333333333",
  employee_number: "E-01",
  employee_name: "Budi Santoso",
  work_date: "2027-01-05",
  kind: "LATE",
  minutes: 12,
  refused_attempts: 3,
  since: "2027-01-05T02:12:00Z",
  ...overrides,
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  state.list = { data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() };
});

describe("the worklist (AC23, AC52)", () => {
  it("shows the employee number first and bold as a link to the record, the kind by name, minutes, refused attempts, and since", () => {
    state.list = { ...state.list, data: { items: [row(), row({ id: "55555555-5555-4555-8555-555555555555", kind: "OUT_OF_ZONE", minutes: null, refused_attempts: 0 })], total: 2, page: 1, take: 25, query: {} } };
    render(<AnomaliesList />);
    expect(screen.getAllByRole("columnheader")[0]?.textContent).toContain("No. Karyawan");
    expect(screen.getAllByRole("link", { name: "E-01" })[0]?.getAttribute("href")).toBe("/attendance/records/$id");
    const first = screen.getAllByRole("row")[1]?.textContent ?? "";
    expect(first).toContain("Budi Santoso");
    expect(first).toContain("Terlambat");
    expect(first).toContain("12");
    expect(first).toContain("3");
    expect(first).toContain("09:12");
    expect(screen.getAllByRole("row")[2]?.textContent).toContain("Di Luar Titik Absen");
  });

  it("shows since in the time_zone of the row with its label, and the date of that zone, never the browser zone", () => {
    state.list = {
      ...state.list,
      data: {
        items: [
          row({ time_zone: "Asia/Makassar" }),
          // 20:30 UTC on Jan 5 is 04:30 WITA on Jan 6: the date must follow the zone.
          row({ id: "55555555-5555-4555-8555-555555555555", since: "2027-01-05T20:30:00Z", time_zone: "Asia/Makassar" }),
          row({ id: "66666666-6666-4666-8666-666666666666", time_zone: "Asia/Jayapura" }),
          row({ id: "77777777-7777-4777-8777-777777777777" }),
        ],
        total: 4,
        page: 1,
        take: 25,
        query: {},
      },
    };
    render(<AnomaliesList />);
    const rows = screen.getAllByRole("row").map((r) => r.textContent ?? "");
    expect(rows[1]).toContain("10:12 WITA");
    expect(rows[2]).toContain("04:30 WITA");
    expect(rows[2]).toContain("6 Jan 2027");
    expect(rows[3]).toContain("11:12 WIT");
    expect(rows[4]).toContain("09:12 WIB");
  });

  it("r3: a since that does not parse renders the work date and a dash, with no throw", () => {
    state.list = { ...state.list, data: { items: [row({ since: "garbage", time_zone: "Asia/Makassar" })], total: 1, page: 1, take: 25, query: {} } };
    render(<AnomaliesList />);
    const text = screen.getAllByRole("row")[1]?.textContent ?? "";
    expect(text).toContain("Selasa 5 Jan 2027");
    expect(text).not.toContain("WITA");
    expect(text.endsWith("-")).toBe(true);
  });

  it("says so when the queue is empty (ui.md → States)", () => {
    state.list = { ...state.list, data: { items: [], total: 0, page: 1, take: 25, query: {} } };
    render(<AnomaliesList />);
    expect(screen.getByText("Tidak ada anomali.")).toBeTruthy();
  });

  it("shows the load error with a retry", () => {
    const refetch = vi.fn();
    state.list = { ...state.list, isError: true, refetch };
    render(<AnomaliesList />);
    fireEvent.click(screen.getByRole("button", { name: /coba lagi/i }));
    expect(refetch).toHaveBeenCalled();
  });

  it("filters by the kind, with the names of the glossary, and resets", () => {
    state.list = { ...state.list, data: { items: [row()], total: 1, page: 1, take: 25, query: {} } };
    render(<AnomaliesList />);
    expect(screen.getByRole("combobox", { name: "Jenis" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Reset/ }));
    expect(state.table.reset).toHaveBeenCalledTimes(1);
  });

  it("holds no penalty word on the screen (AC24)", () => {
    state.list = { ...state.list, data: { items: [row({ kind: "EARLY_LEAVE" }), row({ id: "66666666-6666-4666-8666-666666666666", kind: "ABSENT" })], total: 2, page: 1, take: 25, query: {} } };
    render(<AnomaliesList />);
    expect(document.body.textContent).not.toMatch(/potongan|denda|sanksi|pelanggaran/i);
  });
});
