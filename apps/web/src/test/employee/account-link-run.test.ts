import { describe, expect, it } from "vitest";
import {
  ACCOUNT_LINK_RUN_LIMIT,
  buildLinkListCsv,
  linkListFilename,
  isBulkRefused,
  runSummary,
  selectionFingerprint,
} from "@/features/employee/account-link-run";
import { ACCOUNT_LINK_SKIP_REASON_LABELS } from "@/features/employee/employee.labels";
import { ApiClientError } from "@/lib/api-error";
import type { AccountLinkBulkItem } from "@/lib/account-link";

const item = (over: Partial<AccountLinkBulkItem>): AccountLinkBulkItem => ({
  employee_id: "e1",
  employee_number: "MDL1",
  full_name: "Budi Santoso",
  division_name: "Produksi",
  phone: "0812-3456",
  result: "CREATED",
  skip_reason: null,
  link: "https://hris.example/aktivasi#t=abc",
  purpose: "ACTIVATE",
  expires_at: "2026-12-31T03:00:00Z",
  whatsapp_number: "628123456",
  ...over,
});

describe("skip reason texts (AA-AC20)", () => {
  it("has the Indonesian text of ui.md for every reason", () => {
    expect(ACCOUNT_LINK_SKIP_REASON_LABELS).toEqual({
      ALREADY_ACTIVE: "Akun sudah aktif",
      ACCOUNT_SUSPENDED: "Akun ditangguhkan",
      EMPLOYEE_INACTIVE: "Karyawan nonaktif",
      RESIGN_DATE_SET: "Tanggal keluar terisi",
      OWN_ACCOUNT: "Akun Anda sendiri",
      LINK_LIVE: "Tautan masih berlaku",
      OUT_OF_SCOPE: "Karyawan tidak ditemukan",
      NO_ACCOUNT: "Karyawan belum punya akun",
    });
  });
});

describe("runSummary (AA-AC20)", () => {
  it("writes the counts and omits a zero failed count", () => {
    expect(runSummary({ selected: 5, created: 2, skipped: 3, failed: 0 })).toBe(
      "5 karyawan dipilih. 2 tautan dibuat, 3 dilewati. Daftar tautan hanya tersedia di halaman ini.",
    );
  });

  it("adds the failed count when it is above zero", () => {
    expect(runSummary({ selected: 5, created: 2, skipped: 1, failed: 2 })).toBe(
      "5 karyawan dipilih. 2 tautan dibuat, 1 dilewati, 2 gagal. Daftar tautan hanya tersedia di halaman ini.",
    );
  });
});

describe("isBulkRefused (ui.md → AA States, bulk)", () => {
  it("is true for an answer of the API that came before any link: 422, 403, 429, 503", () => {
    for (const status of [403, 422, 429, 503]) expect(isBulkRefused(new ApiClientError(status, "x", { code: "C" }))).toBe(true);
  });

  it("is false for a network error, a timeout, and a 5xx other than 503 (links may exist)", () => {
    expect(isBulkRefused(new TypeError("Failed to fetch"))).toBe(false);
    expect(isBulkRefused(new ApiClientError(500, "x", { code: "INTERNAL_SERVER_ERROR" }))).toBe(false);
    expect(isBulkRefused(new ApiClientError(504, "x"))).toBe(false);
  });
});

describe("selectionFingerprint (AA-AC38)", () => {
  it("ignores the page and the page size", () => {
    expect(selectionFingerprint({ page: 1, take: 25, status: "ACTIVE" })).toBe(selectionFingerprint({ page: 2, take: 25, status: "ACTIVE" }));
    // The same page and filters with another page size give the same key.
    expect(selectionFingerprint({ page: 1, take: 25, status: "ACTIVE" })).toBe(selectionFingerprint({ page: 1, take: 50, status: "ACTIVE" }));
  });

  it("changes with a filter, a search text, or the sort", () => {
    const base = selectionFingerprint({ status: "ACTIVE" });
    expect(selectionFingerprint({ status: "SUSPENDED" })).not.toBe(base);
    expect(selectionFingerprint({ status: "ACTIVE", search: "budi" })).not.toBe(base);
    expect(selectionFingerprint({ status: "ACTIVE", account_state: "LINK_LIVE" })).not.toBe(base);
    expect(selectionFingerprint({ status: "ACTIVE", sortBy: "full_name", sortOrder: "asc" })).not.toBe(base);
  });

  it("has a limit of 200 ids per run", () => {
    expect(ACCOUNT_LINK_RUN_LIMIT).toBe(200);
  });
});

describe("buildLinkListCsv (AA-AC22)", () => {
  it("has the header and one row per created link, and none for a skipped or failed item", () => {
    const text = buildLinkListCsv([
      item({}),
      item({ employee_id: "e2", result: "SKIPPED", skip_reason: "LINK_LIVE", link: undefined }),
      item({ employee_id: "e3", result: "FAILED", link: undefined }),
    ]);
    const lines = text.replace("\uFEFF", "").split("\r\n");
    expect(lines[0]).toBe("Nomor,Nama,Divisi,Nomor HP,Tautan,Berlaku Sampai");
    expect(lines).toHaveLength(3); // header, one row, the empty tail after the last CRLF
    expect(lines[1]).toBe("MDL1,Budi Santoso,Produksi,0812-3456,https://hris.example/aktivasi#t=abc,\"31 Desember 2026, 10.00\"");
  });

  it("starts a name that begins with = with a quote, so no spreadsheet reads a formula", () => {
    const text = buildLinkListCsv([item({ full_name: '=HYPERLINK("x")' })]);
    expect(text).toContain(`"'=HYPERLINK(""x"")"`);
  });
});

describe("linkListFilename", () => {
  it("is daftar-tautan-<YYYYMMDD-HHmm>.csv in WIB", () => {
    expect(linkListFilename(new Date("2026-12-24T03:05:00Z"))).toBe("daftar-tautan-20261224-1005.csv");
  });
});
