/** @vitest-environment jsdom */
// T30 (HR, desktop): `/attendance/export` and `/attendance/reports/corrections`. AC40 (range at the field), AC57 (report columns), AC74 (print).
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useFormContext } from "react-hook-form";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  action: { pending: null as "csv" | "print" | null, downloadCsv: vi.fn(), printPdf: vi.fn() },
  report: { data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() } as Record<string, unknown>,
}));

vi.mock("@/features/attendance/use.attendance-export", () => ({ useActionAttendanceExport: () => mocks.action }));
vi.mock("@/features/attendance/use.attendance", () => ({ useAttendanceCorrectionReport: () => mocks.report }));
vi.mock("@/features/attendance/use.attendance-list-state", () => ({
  useCorrectionsReportListState: () => ({
    queryParams: { month: "2027-01", page: 1, take: 25 },
    page: 1,
    take: 25,
    setPage: vi.fn(),
    setMonth: vi.fn(),
  }),
}));
vi.mock("@/features/organization/use.organization", () => ({
  useDivisionLookup: () => ({ data: { items: [{ id: "44444444-4444-4444-8444-444444444444", name: "Operasional" }] }, isLoading: false }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouter: () => ({ invalidate: vi.fn() }),
  Link: ({ to, children, ...rest }: { to: string; children: React.ReactNode }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring and show the field error.
vi.mock("@/components/ui/form/select", () => ({
  SelectForm: ({ name, label, options = [], error }: { name: string; label: string; options?: { value: string; label: string }[]; error?: { message?: string } }) => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <select aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value || undefined, { shouldDirty: true })}>
          <option value="" />
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        {error?.message && <p>{error.message}</p>}
      </div>
    );
  },
}));
vi.mock("@/components/ui/form/date-picker", () => ({
  DatePickerForm: ({ name, label, error }: { name: string; label: string; error?: { message?: string } }) => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <input aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />
        {error?.message && <p>{error.message}</p>}
      </div>
    );
  },
}));
vi.mock("@/components/ui/form/month-picker", () => ({ MonthPicker: () => <div data-testid="month-picker" /> }));

import { CorrectionsReport } from "@/features/attendance/components/corrections-report/corrections-report";
import { ExportPage } from "@/features/attendance/components/export/export-page";

const type = (label: string, value: string) => fireEvent.change(screen.getByLabelText((content) => content.startsWith(label)), { target: { value } });

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.action.pending = null;
  mocks.report = { data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() };
});

describe("the data pull (BR29, AC40, AC74)", () => {
  it("makes Unduh CSV the primary action and Cetak PDF the secondary one", () => {
    render(<ExportPage />);
    expect(screen.getByRole("button", { name: "Unduh CSV" }).className).toContain("bg-primary");
    expect(screen.getByRole("button", { name: "Cetak PDF" }).className).not.toContain("bg-primary");
    expect(screen.getByText(/maksimal 366 hari/)).toBeTruthy();
  });

  it("refuses a range of 367 days at the field Sampai and sends nothing (AC40)", async () => {
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2028-01-03"); // 2027-01-01 to 2028-01-03 is 368 days
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    await screen.findByText("Rentang tanggal maksimal 366 hari");
    expect(mocks.action.downloadCsv).not.toHaveBeenCalled();
  });

  it("accepts exactly 366 days, both ends counted, and downloads the CSV with the three keys (AC40)", async () => {
    mocks.action.downloadCsv.mockResolvedValue(null);
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2028-01-01"); // 366 days
    fireEvent.change(screen.getByLabelText("Divisi"), { target: { value: "44444444-4444-4444-8444-444444444444" } });
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    await waitFor(() => expect(mocks.action.downloadCsv).toHaveBeenCalledTimes(1));
    expect(mocks.action.downloadCsv.mock.calls[0]?.[0]).toEqual({ from: "2027-01-01", until: "2028-01-01", division_id: "44444444-4444-4444-8444-444444444444" });
  });

  it("refuses an end date before the start date at the field Sampai", async () => {
    render(<ExportPage />);
    type("Dari", "2027-02-01");
    type("Sampai", "2027-01-01");
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    await screen.findByText("Tanggal akhir tidak boleh sebelum tanggal mulai");
    expect(mocks.action.downloadCsv).not.toHaveBeenCalled();
  });

  it("shows a RANGE_TOO_LONG answer of the API at the field Sampai", async () => {
    mocks.action.downloadCsv.mockResolvedValue({ field: "until", message: "Rentang tanggal maksimal 366 hari" });
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2027-01-31");
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    await screen.findByText("Rentang tanggal maksimal 366 hari");
  });

  it("starts the print in the click, with no await before it, so the host tab is not blocked (L057)", () => {
    mocks.action.printPdf.mockResolvedValue(null);
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2027-01-31");
    fireEvent.click(screen.getByRole("button", { name: "Cetak PDF" }));
    // `fireEvent.click` returns before any microtask runs: the call must already be there.
    expect(mocks.action.printPdf).toHaveBeenCalledTimes(1);
    expect(mocks.action.printPdf.mock.calls[0]?.[0]).toEqual({ from: "2027-01-01", until: "2027-01-31" });
  });

  it("prints with every supported filter: the range and the division, exactly as the CSV pull sends them (s22-F1)", async () => {
    mocks.action.printPdf.mockResolvedValue(null);
    mocks.action.downloadCsv.mockResolvedValue(null);
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2028-01-01");
    fireEvent.change(screen.getByLabelText("Divisi"), { target: { value: "44444444-4444-4444-8444-444444444444" } });
    fireEvent.click(screen.getByRole("button", { name: "Cetak PDF" }));
    expect(mocks.action.printPdf).toHaveBeenCalledTimes(1);
    const printed = mocks.action.printPdf.mock.calls[0]?.[0];
    expect(printed).toEqual({ from: "2027-01-01", until: "2028-01-01", division_id: "44444444-4444-4444-8444-444444444444" });
    fireEvent.click(screen.getByRole("button", { name: "Unduh CSV" }));
    await waitFor(() => expect(mocks.action.downloadCsv).toHaveBeenCalledTimes(1));
    expect(mocks.action.downloadCsv.mock.calls[0]?.[0]).toEqual(printed);
  });

  it("prints a pull without a division with no division_id key, and sends no key that the screen does not have", () => {
    mocks.action.printPdf.mockResolvedValue(null);
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2027-01-31");
    fireEvent.click(screen.getByRole("button", { name: "Cetak PDF" }));
    const printed = mocks.action.printPdf.mock.calls[0]?.[0];
    expect(printed).toEqual({ from: "2027-01-01", until: "2027-01-31" });
    expect(Object.keys(printed).sort()).toEqual(["from", "until"]);
  });

  it("refuses to print a range above 366 days at the field, like the CSV (AC40, AC74)", async () => {
    render(<ExportPage />);
    type("Dari", "2027-01-01");
    type("Sampai", "2028-01-03");
    fireEvent.click(screen.getByRole("button", { name: "Cetak PDF" }));
    await screen.findByText("Rentang tanggal maksimal 366 hari");
    expect(mocks.action.printPdf).not.toHaveBeenCalled();
  });

  it("does not print an invalid range and shows the field errors", async () => {
    render(<ExportPage />);
    fireEvent.click(screen.getByRole("button", { name: "Cetak PDF" }));
    await screen.findAllByText("Tanggal tidak valid");
    expect(mocks.action.printPdf).not.toHaveBeenCalled();
  });

  it("turns both buttons off while a pull runs", () => {
    mocks.action.pending = "csv";
    render(<ExportPage />);
    expect(screen.getByRole("button", { name: "Mengunduh..." }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByRole("button", { name: "Cetak PDF" }).hasAttribute("disabled")).toBe(true);
  });
});

describe("the correction report (BR44, AC57, AC24)", () => {
  it("shows the actor, the month, the count, and the kinds of each row", () => {
    mocks.report = {
      ...mocks.report,
      data: {
        items: [
          {
            actor_account_id: "a1",
            actor_name: "Sari HR",
            month: "2027-01",
            count: 5,
            kinds: [
              { target: "IN", count: 3 },
              { target: "ABSENCE", count: 2 },
            ],
          },
        ],
        total: 1,
        page: 1,
        take: 25,
        query: {},
      },
    };
    render(<CorrectionsReport />);
    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual(["Pelaku", "Bulan", "Jumlah", "Jenis"]);
    const row = screen.getAllByRole("row")[1]?.textContent ?? "";
    expect(row).toContain("Sari HR");
    expect(row).toContain("Januari 2027");
    expect(row).toContain("5");
    expect(row).toContain("Waktu Masuk (3), Tidak Hadir (2)");
    expect(document.body.textContent).not.toMatch(/potongan|denda|sanksi/i);
  });

  it("QA: an actor without a name shows the standard fallback wording, never null, an empty cell, or the account id (DS-W08)", () => {
    mocks.report = {
      ...mocks.report,
      data: {
        items: [{ actor_account_id: "9f1c2d3e-0000-4000-8000-00000000abcd", actor_name: null, month: "2027-01", count: 1, kinds: [{ target: "IN", count: 1 }] }],
        total: 1,
        page: 1,
        take: 25,
        query: {},
      },
    };
    render(<CorrectionsReport />);
    const row = screen.getAllByRole("row")[1]?.textContent ?? "";
    expect(row).toContain("Akun tanpa nama");
    expect(row).not.toContain("9f1c2d3e");
    expect(row).not.toMatch(/null|undefined/);
  });

  it("says so for an empty month and shows a retry for a failed read", () => {
    mocks.report = { ...mocks.report, data: { items: [], total: 0, page: 1, take: 25, query: {} } };
    render(<CorrectionsReport />);
    expect(screen.getByText("Tidak ada koreksi pada bulan ini.")).toBeTruthy();
    cleanup();
    const refetch = vi.fn();
    mocks.report = { ...mocks.report, data: undefined, isError: true, refetch };
    render(<CorrectionsReport />);
    fireEvent.click(screen.getByRole("button", { name: /coba lagi/i }));
    expect(refetch).toHaveBeenCalled();
  });
});
