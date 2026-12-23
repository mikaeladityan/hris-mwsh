/** @vitest-environment jsdom */
// T27 (HR, desktop): `/attendance/records` and `/attendance/records/$id`. AC25, AC26, AC28, AC37, AC39, AC61, AC62, AC69.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { AttendanceRecordRowDTO, ResponseAttendanceRecordDetailDTO } from "@/lib/contract-types";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

const state = vi.hoisted(() => ({
  list: { data: undefined, isLoading: false, isFetching: false, isError: false, error: null, refetch: vi.fn() } as Record<string, unknown>,
  detail: { data: undefined, isLoading: false, isError: false, error: null, refetch: vi.fn() } as Record<string, unknown>,
}));

vi.mock("@/features/attendance/use.attendance", () => ({
  useAttendanceRecords: () => state.list,
  useAttendanceRecord: () => state.detail,
}));
vi.mock("@/features/attendance/use.attendance-list-state", () => ({
  useRecordsListState: () => ({
    queryParams: { month: "2027-01", page: 1, take: 25 },
    page: 1,
    take: 25,
    setPage: vi.fn(),
    setSort: vi.fn(),
  }),
}));
vi.mock("@/features/attendance/use.attendance-commands", () => ({ useCorrectionSlot: () => ({}), useAbsenceSlot: () => ({}) }));
vi.mock("@/features/attendance/components/records/records-filters", () => ({ RecordsFilters: () => <div data-testid="filters" /> }));
vi.mock("@/features/attendance/components/records/correction-panel", () => ({
  CorrectionPanel: ({ open }: { open: boolean }) => (open ? <div data-testid="correction-panel" /> : null),
}));
vi.mock("@/features/attendance/components/records/absence-dialog", () => ({
  AbsenceDialog: ({ open }: { open: boolean }) => (open ? <div data-testid="absence-dialog" /> : null),
}));
vi.mock("@/features/attendance/components/records/evidence-dialog", () => ({
  EvidenceDialog: ({ open }: { open: boolean }) => (open ? <div data-testid="evidence-dialog" /> : null),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ to, children, params: _params, search: _search, ...rest }: { to: string; children: ReactNode; params?: unknown; search?: unknown }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));

import { RecordDetail } from "@/features/attendance/components/records/record-detail";
import { FILTER_TOO_BROAD_TEXT, RecordsList } from "@/features/attendance/components/records/records-list";

const ID = "11111111-1111-4111-8111-111111111111";

const row = (overrides: Partial<AttendanceRecordRowDTO> = {}): AttendanceRecordRowDTO => ({
  id: ID,
  employee_id: "22222222-2222-4222-8222-222222222222",
  employee_number: "E-01",
  employee_name: "Budi Santoso",
  work_date: "2027-01-05",
  occurrence_no: 1,
  work_mode: "WFO",
  location_id: "33333333-3333-4333-8333-333333333333",
  location_name: "Office 1",
  daily_status: "COMPLETE",
  effective_in_at: "2027-01-05T02:12:00Z",
  effective_out_at: "2027-01-05T10:35:00Z",
  late_minutes: 12,
  early_leave_minutes: 0,
  break_minutes: 30,
  anomalies: ["LATE", "OUT_OF_ZONE"],
  ...overrides,
});

const detailOf = (overrides: Partial<ResponseAttendanceRecordDetailDTO> = {}): ResponseAttendanceRecordDetailDTO => ({
  id: ID,
  employee_id: "22222222-2222-4222-8222-222222222222",
  employee_number: "E-01",
  employee_name: "Budi Santoso",
  work_date: "2027-01-05",
  occurrence_no: 1,
  work_mode: "WFO",
  location_id: "33333333-3333-4333-8333-333333333333",
  location_name: "Office 1",
  time_zone: "Asia/Jakarta",
  planned_start_at: "2027-01-05T02:00:00Z",
  planned_end_at: "2027-01-05T10:30:00Z",
  daily_status: "COMPLETE",
  effective_in_at: "2027-01-05T02:12:00Z",
  effective_out_at: "2027-01-05T10:35:00Z",
  late_minutes: 12,
  early_leave_minutes: 0,
  break_minutes: 30,
  row_version: 3,
  own_record: false,
  refused_attempts: 2,
  punches: [
    {
      id: "55555555-5555-4555-8555-555555555555",
      kind: "CLOCK_IN",
      original_at: "2027-01-05T02:40:00Z",
      effective_at: "2027-01-05T02:12:00Z",
      zone_result: "OUT_OF_ZONE",
      flags: ["OUT_OF_ZONE", "NEW_DEVICE"],
      note: "<script>alert(1)</script> macet",
      evidence_available: true,
    },
  ],
  breaks: [],
  corrections: [
    {
      id: "66666666-6666-4666-8666-666666666666",
      target: "IN",
      value_before: "2027-01-05T02:40:00Z",
      value_after: "2027-01-05T02:12:00Z",
      reason: "Lupa absen masuk",
      actor_account_id: "a1",
      actor_name: "Sari HR",
      source: "HR",
      created_at: "2027-01-05T09:00:00Z",
    },
  ],
  anomalies: [{ id: "77777777-7777-4777-8777-777777777777", kind: "LATE", since: "2027-01-05T02:12:00Z" }],
  ...overrides,
});

function show(ui: ReactNode, permissions: string[] = []) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    is_system: false,
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
  });
  return render(<JotaiProvider store={store}>{ui}</JotaiProvider>);
}

afterEach(() => {
  cleanup();
  state.list = { data: undefined, isLoading: false, isFetching: false, isError: false, error: null, refetch: vi.fn() };
  state.detail = { data: undefined, isLoading: false, isError: false, error: null, refetch: vi.fn() };
});

describe("the list (AC22, AC23, AC39)", () => {
  it("shows the employee number first and bold as a link to the record, with status, minutes, and anomaly names", () => {
    state.list = { ...state.list, data: { items: [row()], total: 1, page: 1, take: 25, query: {} } };
    show(<RecordsList />);
    const first = screen.getAllByRole("columnheader")[0];
    expect(first?.textContent).toContain("No. Karyawan");
    const link = screen.getByRole("link", { name: "E-01" });
    expect(link.getAttribute("href")).toBe("/attendance/records/$id");
    const body = screen.getAllByRole("row")[1]?.textContent ?? "";
    expect(body).toContain("Budi Santoso");
    expect(body).toContain("Lengkap");
    expect(body).toContain("12 mnt");
    expect(body).toContain("Terlambat, Di Luar Titik Absen");
    expect(body).toContain("09:12 - 17:35 WIB");
  });

  it("shows the times of a row in the zone that the API names for it, with its label (WITA, WIT), never the browser zone", () => {
    state.list = {
      ...state.list,
      data: {
        items: [
          row({ id: "a", employee_number: "E-02", time_zone: "Asia/Makassar" }),
          row({ id: "b", employee_number: "E-03", time_zone: "Asia/Jayapura" }),
        ],
        total: 2,
        page: 1,
        take: 25,
        query: {},
      },
    };
    show(<RecordsList />);
    const rows = screen.getAllByRole("row").map((element) => element.textContent ?? "");
    expect(rows[1]).toContain("10:12 - 18:35 WITA");
    expect(rows[2]).toContain("11:12 - 19:35 WIT");
  });

  it("shows an Alert and no table above 2,000 matches (AC39)", () => {
    state.list = { ...state.list, isError: true, error: new ApiClientError(422, "x", { code: "FILTER_TOO_BROAD" }) };
    show(<RecordsList />);
    expect(screen.getByTestId("too-broad").textContent).toContain(FILTER_TOO_BROAD_TEXT);
    expect(document.querySelector("table")).toBeNull();
    expect(FILTER_TOO_BROAD_TEXT).toContain("2.000");
  });

  it("shows the plain load error with a retry for any other failure", () => {
    const refetch = vi.fn();
    state.list = { ...state.list, isError: true, error: new ApiClientError(500, "x", { code: "INTERNAL_SERVER_ERROR" }), refetch };
    show(<RecordsList />);
    expect(screen.queryByTestId("too-broad")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /coba lagi/i }));
    expect(refetch).toHaveBeenCalled();
  });

  it("says so when the filter has no rows", () => {
    state.list = { ...state.list, data: { items: [], total: 0, page: 1, take: 25, query: {} } };
    show(<RecordsList />);
    expect(screen.getByText("Tidak ada absensi untuk filter ini.")).toBeTruthy();
  });
});

describe("the detail: permission matrix of the actions (AC28, AC37, AC61)", () => {
  const open = (permissions: string[], overrides: Partial<ResponseAttendanceRecordDetailDTO> = {}) => {
    state.detail = { ...state.detail, data: detailOf(overrides) };
    show(<RecordDetail id={ID} />, permissions);
  };

  it("shows no action to a reader with attendance:read only (AC37)", () => {
    open([PERMISSIONS.attendance.read]);
    expect(screen.queryByRole("button", { name: "Lihat Bukti" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Ubah Waktu" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Tetapkan Tidak Hadir" })).toBeNull();
  });

  it("shows Lihat Bukti with attendance:evidence:read and opens the dialog only after the click (BR27)", () => {
    open([PERMISSIONS.attendance.read, PERMISSIONS.attendance.evidenceRead]);
    expect(screen.queryByTestId("evidence-dialog")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Lihat Bukti" }));
    expect(screen.getByTestId("evidence-dialog")).toBeTruthy();
  });

  it("shows Ubah Waktu and Tetapkan Tidak Hadir with attendance:correct (AC25, AC28)", () => {
    open([PERMISSIONS.attendance.read, PERMISSIONS.attendance.correct]);
    fireEvent.click(screen.getByRole("button", { name: "Ubah Waktu" }));
    expect(screen.getByTestId("correction-panel")).toBeTruthy();
    cleanup();
    open([PERMISSIONS.attendance.read, PERMISSIONS.attendance.correct]);
    fireEvent.click(screen.getByRole("button", { name: "Tetapkan Tidak Hadir" }));
    expect(screen.getByTestId("absence-dialog")).toBeTruthy();
  });

  it("shows both write actions on the own record of an Admin: attendance:correct plus attendance:audit:read (BR22, A14)", () => {
    open([PERMISSIONS.attendance.read, PERMISSIONS.attendance.correct, PERMISSIONS.attendance.auditRead], { own_record: true });
    expect(screen.getByRole("button", { name: "Ubah Waktu" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Tetapkan Tidak Hadir" })).toBeTruthy();
    expect(screen.queryByText("Kamu tidak dapat mengubah absensi sendiri.")).toBeNull();
  });

  it("shows no write action to a reader without attendance:correct, own record or not", () => {
    open([PERMISSIONS.attendance.read, PERMISSIONS.attendance.auditRead], { own_record: true });
    expect(screen.queryByRole("button", { name: "Ubah Waktu" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Tetapkan Tidak Hadir" })).toBeNull();
  });

  it("hides both write actions on the own record of the reader (BR22)", () => {
    open([PERMISSIONS.attendance.read, PERMISSIONS.attendance.correct], { own_record: true });
    expect(screen.queryByRole("button", { name: "Ubah Waktu" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Tetapkan Tidak Hadir" })).toBeNull();
    expect(screen.getByText("Kamu tidak dapat mengubah absensi sendiri.")).toBeTruthy();
  });
});

describe("the detail: what it shows", () => {
  it("shows the punches with original and effective times, zone result, flag names for HR, and the note as plain text (AC25, AC69)", () => {
    state.detail = { ...state.detail, data: detailOf() };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    const punches = screen.getAllByRole("table")[0]!;
    const cells = within(punches).getAllByRole("cell").map((cell) => cell.textContent);
    expect(cells).toContain("Absen Masuk");
    expect(cells).toContain("2027-01-05 09:40 WIB");
    expect(cells).toContain("2027-01-05 09:12 WIB");
    expect(cells).toContain("Di luar titik absen");
    expect(cells).toContain("Di Luar Titik Absen, Perangkat Baru");
    expect(cells).toContain("<script>alert(1)</script> macet");
    expect(document.querySelector("script")).toBeNull();
  });

  it("shows the corrections with value before and after, the reason, the actor, and the source (AC29)", () => {
    state.detail = { ...state.detail, data: detailOf() };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    const corrections = screen.getAllByRole("table")[1]!;
    const text = corrections.textContent ?? "";
    for (const part of ["Waktu Masuk", "2027-01-05 09:40 WIB", "2027-01-05 09:12 WIB", "2027-01-05 16:00 WIB", "Lupa absen masuk", "Sari HR", "HR"]) {
      expect(text).toContain(part);
    }
  });

  it("QA: a correction actor without a name shows the standard fallback wording, the same as the correction report", () => {
    const base = detailOf();
    state.detail = { ...state.detail, data: detailOf({ corrections: [{ ...base.corrections[0]!, actor_name: null }] }) };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    const text = screen.getAllByRole("table")[1]?.textContent ?? "";
    expect(text).toContain("Akun tanpa nama");
    expect(text).not.toMatch(/null|undefined/);
  });

  it("QA: the long text cells (Catatan, Alasan) wrap inside the card and keep a readable minimum, so no column is cut at the card edge (1440 px)", () => {
    state.detail = { ...state.detail, data: detailOf() };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    const note = screen.getByText("<script>alert(1)</script> macet");
    const reason = screen.getByText("Lupa absen masuk");
    for (const cell of [note, reason]) {
      expect(cell.className).toContain("whitespace-pre-wrap");
      expect(cell.className).toContain("break-words");
      expect(cell.className).toContain("min-w-");
      // A fixed maximum width on a cell of a full-width table is what cut the column off.
      expect(cell.className).not.toContain("max-w-");
    }
    // Times and flags may wrap at a space, so a wide label never forces the table past the card.
    expect(screen.getAllByRole("cell").find((cell) => cell.textContent === "2027-01-05 09:40 WIB")?.className).toContain("whitespace-normal");
  });

  it("shows every time of the detail in the time_zone of the record with its label, never the zone of the browser (WITA)", () => {
    state.detail = { ...state.detail, data: detailOf({ time_zone: "Asia/Makassar" }) };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    const punches = within(screen.getAllByRole("table")[0]!).getAllByRole("cell").map((cell) => cell.textContent);
    expect(punches).toContain("2027-01-05 10:40 WITA");
    expect(punches).toContain("2027-01-05 10:12 WITA");
    const corrections = screen.getAllByRole("table")[1]?.textContent ?? "";
    expect(corrections).toContain("2027-01-05 17:00 WITA");
    expect(document.body.textContent).toContain("Jadwal 10:00 WITA - 18:30 WITA");
    expect(document.body.textContent).toContain("Efektif 10:12 WITA - 18:35 WITA");
  });

  it("shows the refused attempts of the day (AC52) and no deduction word (AC24)", () => {
    state.detail = { ...state.detail, data: detailOf() };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    expect(screen.getByText("Percobaan Ditolak").nextElementSibling?.textContent).toBe("2");
    expect(document.body.textContent).not.toMatch(/potongan|denda|sanksi|fraud|curang/i);
  });

  it("shows the same text for a missing and an out-of-scope record (AC62)", () => {
    state.detail = { ...state.detail, isError: true, error: new ApiClientError(404, "Not found", { code: "NOT_FOUND" }) };
    show(<RecordDetail id={ID} />, [PERMISSIONS.attendance.read]);
    expect(screen.getByText("Absensi tidak ditemukan.")).toBeTruthy();
  });
});
