import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/utils/table-report", () => ({ downloadTableReportCsv: vi.fn() }));

import { ApiClientError } from "@/lib/api-error";
import type { ResponseAttendancePrintDTO } from "@/lib/contract-types";
import { downloadTableReportCsv } from "@/lib/utils/table-report";
import { downloadAttendanceCsv, exportCsvUrl } from "@/features/attendance/attendance-export";
import { renderAttendancePrint } from "@/features/attendance/attendance-print";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

const DIVISION = "11111111-1111-4111-8111-111111111111";

describe("exportCsvUrl", () => {
  it("builds the route with the three declared keys and nothing else (S18)", () => {
    expect(exportCsvUrl({ from: "2027-01-01", until: "2027-01-31" })).toBe("/api/attendance/export?from=2027-01-01&until=2027-01-31");
    expect(exportCsvUrl({ from: "2027-01-01", until: "2027-01-31", division_id: DIVISION })).toBe(
      `/api/attendance/export?from=2027-01-01&until=2027-01-31&division_id=${DIVISION}`,
    );
  });
});

describe("downloadAttendanceCsv", () => {
  const query = { from: "2027-01-01", until: "2027-01-31" };

  it("reads the file as a blob and hands it to the download helper with a named file", async () => {
    const fetchMock = vi.fn(async () => new Response("a,b\r\n", { status: 200, headers: { "Content-Type": "text/csv" } }));
    vi.stubGlobal("fetch", fetchMock);
    await downloadAttendanceCsv(query);
    expect(fetchMock.mock.calls[0]).toEqual(["/api/attendance/export?from=2027-01-01&until=2027-01-31", { credentials: "same-origin" }]);
    const [blob, filename] = vi.mocked(downloadTableReportCsv).mock.calls[0] ?? [];
    expect(blob).toBeInstanceOf(Blob);
    expect(filename).toBe("absensi-2027-01-01-2027-01-31.csv");
  });

  it("throws ApiClientError with the status and the body of a BFF refusal (RANGE_TOO_LONG at the field)", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ ok: false, status: 422, message: "Rentang terlalu panjang", body: { code: "RANGE_TOO_LONG" } }), { status: 422 })),
    );
    const error = await downloadAttendanceCsv(query).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(422);
    expect((error as ApiClientError).body).toMatchObject({ code: "RANGE_TOO_LONG" });
    expect(downloadTableReportCsv).not.toHaveBeenCalled();
  });

  it("throws ApiClientError for a non-JSON failure and downloads nothing", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("<html>bad gateway</html>", { status: 502 })));
    const error = await downloadAttendanceCsv(query).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(502);
    expect(downloadTableReportCsv).not.toHaveBeenCalled();
  });
});

const report = (overrides: Partial<ResponseAttendancePrintDTO> = {}): ResponseAttendancePrintDTO => ({
  from: "2027-01-01",
  until: "2027-01-31",
  generated_at: "2027-02-01T00:00:00Z",
  columns: [
    { key: "employee_number", label: "No. Karyawan" },
    { key: "work_date", label: "Tanggal" },
    { key: "status", label: "Status" },
  ],
  rows: [{ employee_number: "E-01", work_date: "2027-01-05", status: "Lengkap" }],
  total: 1,
  ...overrides,
});

describe("renderAttendancePrint (AC74, DS-P01)", () => {
  it("prints the columns and rows that the API sends, with the range in the subtitle", () => {
    const html = renderAttendancePrint(report());
    for (const label of ["No. Karyawan", "Tanggal", "Status"]) expect(html).toContain(`<th>${label}</th>`);
    expect(html).toContain("E-01");
    expect(html).toContain("Lengkap");
    expect(html).toContain("2027-01-01");
    expect(html).toContain("2027-01-31");
  });

  it("names the division when the pull has one", () => {
    expect(renderAttendancePrint(report({ division_name: "Operasional" }))).toContain("Operasional");
  });

  it("escapes a value with markup (FS03)", () => {
    const html = renderAttendancePrint(report({ rows: [{ employee_number: "<script>alert(1)</script>", work_date: "x", status: "y" }] }));
    expect(html).not.toContain("<script>alert(1)</script>");
    expect(html).toContain("&lt;script&gt;");
  });

  it("holds no hue, because print stays neutral gray: black, white, and slate only (DS-P01)", () => {
    const html = renderAttendancePrint(report());
    const colors = [...html.matchAll(/#([0-9a-f]{3}|[0-9a-f]{6})\b/gi)].map((match) => match[1] ?? "");
    expect(colors.length).toBeGreaterThan(0);
    for (const color of colors) {
      const full = color.length === 3 ? color.split("").map((c) => c + c).join("") : color;
      const channels = [0, 2, 4].map((start) => parseInt(full.slice(start, start + 2), 16));
      // Slate has a small spread between its channels; a red, green, or blue has a large one.
      expect(Math.max(...channels) - Math.min(...channels)).toBeLessThanOrEqual(40);
    }
    expect(html).not.toMatch(/\b(red|green|blue|orange|yellow|purple)\b/i);
  });
});
