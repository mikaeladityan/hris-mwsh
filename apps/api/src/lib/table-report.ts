import type { Context } from "hono";
import { getConnInfo } from "hono/bun";
import { REPORT_MAX_ROWS, type ReportCellDTO, type ResponseTableReportDTO } from "@hris/shared/report/report.schema";
import { BadRequestError, ConflictError } from "./errors.js";

// S22: the request timeout in `app.ts` is 60 s. Wait for a connection at most 10 s and run at most
// 45 s: 10 + 45 = 55 s, so the transaction ends before Hono answers 408 and nothing keeps running
// after the client got its answer. The 50,000 row cap and the `count()` first keep a normal run far below 45 s.
// Every table report uses these bounds (item, recipe).
export const REPORT_TX_MAX_WAIT_MS = 10_000;
export const REPORT_TX_TIMEOUT_MS = 45_000;

export const assertReportSize = (count: number): void => {
    if (!Number.isInteger(count) || count < 0 || count > REPORT_MAX_ROWS) {
        throw new BadRequestError("Data terlalu besar. Persempit filter; maksimal 50.000 baris.");
    }
};

export const assertSelectedMembership = <Id extends string | number>(
    selected: readonly Id[], found: readonly Id[],
): void => {
    const matched = new Set(found);
    if (selected.some((id) => !matched.has(id))) {
        throw new ConflictError("Pilihan data berubah. Refresh dan pilih ulang.");
    }
};

// Formula-safe cells (S18, AB2): a text cell that starts with a formula character, a full-width formula
// character, or a line break gets an apostrophe. A number is not escaped; a text with a comma, quote, or
// line break is quoted (RFC 4180).
const FORMULA_START = /^[=+\-@＝＋－＠\t\r\n]/;
export const escapeCell = (value: ReportCellDTO): string => {
    if (value === null) return "";
    if (typeof value === "boolean") return value ? "TRUE" : "FALSE";
    const text = String(value);
    const safe = typeof value === "string" && FORMULA_START.test(text) ? `'${text}` : text;
    return /[",\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
};

// The CSV of a table report: UTF-8 BOM, CRLF line ends, escaped cells (S18). The BOM is the `﻿` escape (L187).
export const serializeTableReportCsv = (report: Pick<ResponseTableReportDTO, "columns" | "rows">): Buffer => {
    const lines = [
        report.columns.map((column) => escapeCell(column.label)).join(","),
        ...report.rows.map((row) => report.columns.map((column) => escapeCell(row[column.key] ?? null)).join(",")),
    ];
    return Buffer.from(`﻿${lines.join("\r\n")}\r\n`, "utf8");
};

// S15: a report rate-limit bucket is keyed by the trusted connection address. A forwarded header can be
// spoofed, so it is never read. Without connection info (a unit test), the shared fallback bucket is used.
export const clientIpIdentity = (c: Context): string => {
    let ip = "127.0.0.1";
    try {
        const address = getConnInfo(c).remote.address;
        if (address) ip = address;
    } catch { /* No connection info: use the shared fallback bucket. */ }
    return `ip:${ip}`;
};
