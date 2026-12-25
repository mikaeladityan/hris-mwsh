import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/settings/parameter/parameter.functions", () => ({
    parameterListFn: vi.fn(),
    parameterDetailFn: vi.fn(),
    parameterVersionListFn: vi.fn(),
    parameterVersionCreateFn: vi.fn(),
    parameterVersionUpdateFn: vi.fn(),
    parameterVersionCancelFn: vi.fn(),
    parameterImpactFn: vi.fn(),
    parameterHistoryListFn: vi.fn(),
}));

import * as fns from "@/features/settings/parameter/parameter.functions";
import * as parameterService from "@/features/settings/parameter/parameter.service";
import {
    formatQuietHoursSummary,
    parseQuietHoursValue,
    splitQuietHoursIssues,
    toQuietHoursBody,
} from "@/features/settings/quiet-hours/quiet-hours.labels";
import * as quietHoursService from "@/features/settings/quiet-hours/quiet-hours.service";

const KEY = "notification.quiet_hours";
const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.resetAllMocks());

const value = (over: Partial<{ enabled: boolean; start: string; end: string; time_zone: string }> = {}) => ({
    enabled: true,
    start: "22:00",
    end: "06:00",
    time_zone: "Asia/Jakarta",
    ...over,
});
const version = (id: string, effective_from: string, valueOf = value()) => ({
    id,
    parameter_key: KEY,
    scope: { level: "global", id: null, name: null },
    value: valueOf,
    effective_from,
    effective_to: null,
    status: "scheduled",
});
const page = (items: unknown[], pageNo: number, take: number, total: number) => ({ items, total, page: pageNo, take, query: {} });

describe("quietHoursService.loadSummary", () => {
    it("reads the effective version of the global scope and every page of the scheduled versions", async () => {
        vi.mocked(fns.parameterVersionListFn)
            .mockResolvedValueOnce(ok(page([version("v-now", "2026-12-01")], 1, 1, 1)))
            .mockResolvedValueOnce(ok(page([version("v-30", "2026-12-30")], 1, 1, 2)))
            .mockResolvedValueOnce(ok(page([version("v-28", "2026-12-28", value({ enabled: false }))], 2, 1, 2)));

        const summary = await quietHoursService.loadSummary(1);

        // AC94: the date 2026-12-28 comes from page 2, not from page 1.
        expect(vi.mocked(fns.parameterVersionListFn).mock.calls).toEqual([
            [{ data: { params: { key: KEY }, query: { scope_level: "global", status: "effective", page: 1, take: 1 } } }],
            [{ data: { params: { key: KEY }, query: { scope_level: "global", status: "scheduled", page: 1, take: 1 } } }],
            [{ data: { params: { key: KEY }, query: { scope_level: "global", status: "scheduled", page: 2, take: 1 } } }],
        ]);
        expect(summary.current).toEqual(value());
        expect(summary.next).toEqual({ effective_from: "2026-12-28", value: value({ enabled: false }) });
    });

    it("uses take 100 by default and stops after one page when the total fits", async () => {
        vi.mocked(fns.parameterVersionListFn)
            .mockResolvedValueOnce(ok(page([], 1, 1, 0)))
            .mockResolvedValueOnce(ok(page([version("v-1", "2027-01-05")], 1, 100, 1)));

        const summary = await quietHoursService.loadSummary();

        expect(vi.mocked(fns.parameterVersionListFn).mock.calls[1]).toEqual([
            { data: { params: { key: KEY }, query: { scope_level: "global", status: "scheduled", page: 1, take: 100 } } },
        ]);
        expect(vi.mocked(fns.parameterVersionListFn).mock.calls).toHaveLength(2);
        expect(summary.current).toBeNull();
        expect(summary.next?.effective_from).toBe("2027-01-05");
    });

    it("answers no current value and no next version when none exists", async () => {
        vi.mocked(fns.parameterVersionListFn).mockResolvedValue(ok(page([], 1, 100, 0)));

        expect(await quietHoursService.loadSummary()).toEqual({ current: null, currentInvalid: false, next: null });
    });

    it("treats a stored value that breaks the rules as not applied and flags it", async () => {
        vi.mocked(fns.parameterVersionListFn)
            .mockResolvedValueOnce(ok(page([version("v-now", "2026-12-01", { enabled: "yes" } as never)], 1, 1, 1)))
            .mockResolvedValueOnce(ok(page([], 1, 100, 0)));

        const summary = await quietHoursService.loadSummary();

        expect(summary.current).toBeNull();
        expect(summary.currentInvalid).toBe(true);
    });

    // AC84: the worker sends at once for a value with an extra property, so the summary must not say "Aktif".
    it("flags a stored value with an extra property", async () => {
        vi.mocked(fns.parameterVersionListFn)
            .mockResolvedValueOnce(ok(page([version("v-now", "2026-12-01", { ...value(), extra: 1 } as never)], 1, 1, 1)))
            .mockResolvedValueOnce(ok(page([], 1, 100, 0)));

        const summary = await quietHoursService.loadSummary();

        expect(summary.current).toBeNull();
        expect(summary.currentInvalid).toBe(true);
    });

    it("flags a zone that no host loads, for the effective and the scheduled version", async () => {
        const mars = value({ time_zone: "Mars/Base" });
        vi.mocked(fns.parameterVersionListFn)
            .mockResolvedValueOnce(ok(page([version("v-now", "2026-12-01", mars)], 1, 1, 1)))
            .mockResolvedValueOnce(ok(page([version("v-next", "2026-12-30", mars)], 1, 100, 1)));

        const summary = await quietHoursService.loadSummary();

        expect(summary.current).toBeNull();
        expect(summary.currentInvalid).toBe(true);
        expect(summary.next).toEqual({ effective_from: "2026-12-30", value: null });
    });

    it("throws the ApiClientError of a failed read", async () => {
        vi.mocked(fns.parameterVersionListFn).mockResolvedValueOnce({ ok: false, status: 403, message: "no" } as never);

        await expect(quietHoursService.loadSummary()).rejects.toBeInstanceOf(ApiClientError);
    });
});

describe("quietHoursService.impact", () => {
    it("asks the impact of the global scope for the start date (AC96)", async () => {
        vi.mocked(fns.parameterImpactFn).mockResolvedValueOnce(ok({ affected_versions: [] }));

        await quietHoursService.impact("2026-12-28");

        expect(vi.mocked(fns.parameterImpactFn).mock.calls).toEqual([
            [{ data: { params: { key: KEY }, query: { scope_level: "global", effective_from: "2026-12-28" } } }],
        ]);
    });
});

describe("toQuietHoursBody", () => {
    it("builds the global version body without the idempotency key", () => {
        expect(
            toQuietHoursBody({ enabled: true, start: "22:00", end: "06:00", time_zone: "GMT", effective_from: "2026-12-30", reason: "Malam hari" }),
        ).toEqual({
            scope_level: "global",
            scope_id: null,
            value: { enabled: true, start: "22:00", end: "06:00", time_zone: "GMT" },
            effective_from: "2026-12-30",
            reason: "Malam hari",
        });
    });
});

describe("saving the quiet hours version (T13, AC87)", () => {
    // The page saves through `parameterService.createVersion`. A resend calls it again with the stored key.
    it("sends the same idempotency_key on both calls of a resend, for the global scope of the quiet hours key", async () => {
        vi.mocked(fns.parameterVersionCreateFn).mockResolvedValue(ok({ id: "v1", status: "scheduled" }));
        const body = {
            ...toQuietHoursBody({ enabled: true, start: "22:00", end: "06:00", time_zone: "GMT", effective_from: "2026-12-30", reason: "Malam hari" }),
            idempotency_key: "5c1d0a4e-6b6a-4f0e-9a39-0d0b5b0f2a11",
        };

        await parameterService.createVersion(KEY, body);
        await parameterService.createVersion(KEY, body);

        const calls = vi.mocked(fns.parameterVersionCreateFn).mock.calls;
        expect(calls).toHaveLength(2);
        for (const [call] of calls) {
            expect(call.data.params).toEqual({ key: KEY });
            expect(call.data.body).toMatchObject({ scope_level: "global", idempotency_key: "5c1d0a4e-6b6a-4f0e-9a39-0d0b5b0f2a11" });
        }
        expect(calls[1]).toEqual(calls[0]);
    });
});

describe("parseQuietHoursValue (BR54, AC84)", () => {
    it("accepts a value with exactly the four properties", () => {
        expect(parseQuietHoursValue(value())).toEqual(value());
    });

    it.each([
        ["an extra property", { ...value(), extra: 1 }],
        ["a property name in another case", { ENABLED: true, start: "22:00", end: "06:00", time_zone: "Asia/Jakarta" }],
        ["a missing property", { enabled: true, start: "22:00", end: "06:00" }],
        ["a time that is not HH:MM", value({ start: "6:5" })],
        ["equal start and end", value({ end: "22:00" })],
        ["the zone Local", value({ time_zone: "Local" })],
        ["a zone name over 64 characters", value({ time_zone: "A".repeat(65) })],
        ["an array", [value()]],
        // The pattern accepts the name, but no host loads it: the worker sends at once (BR50, AC84).
        ["a zone that no host loads", value({ time_zone: "Mars/Base" })],
    ])("refuses %s", (_, stored) => {
        expect(parseQuietHoursValue(stored)).toBeNull();
    });
});

describe("formatQuietHoursSummary", () => {
    it("names the window, the off state, and the missing value", () => {
        expect(formatQuietHoursSummary(value())).toBe("Aktif, 22.00 sampai 06.00 (Asia/Jakarta)");
        expect(formatQuietHoursSummary(value({ enabled: false }))).toBe("Tidak aktif");
        expect(formatQuietHoursSummary(null)).toBe("Belum diatur");
    });
});

describe("server 422 mapping (BR60)", () => {
    const issueBody = (path: string, message = "Nilai tidak sesuai dengan aturan parameter ini") => ({
        code: "VALIDATION_ERROR",
        message: "Validasi gagal",
        details: [{ code: "invalid_value", path: [path], message }],
    });
    const run = (body: unknown) => splitQuietHoursIssues(new ApiClientError(422, "Validasi gagal", body));

    it("shows a 422 on `value` at form level and under no field", () => {
        expect(run(issueBody("value"))).toEqual({
            fields: [],
            form: ["Nilai tidak sesuai dengan aturan parameter ini"],
        });
    });

    it("maps a 422 on effective_from or reason to that field", () => {
        expect(run(issueBody("effective_from", "Tanggal tidak valid"))).toEqual({
            fields: [{ name: "effective_from", message: "Tanggal tidak valid" }],
            form: [],
        });
        expect(run(issueBody("reason", "Alasan wajib diisi"))).toEqual({
            fields: [{ name: "reason", message: "Alasan wajib diisi" }],
            form: [],
        });
    });

    it("sends a location that names no form field to the form level", () => {
        expect(run(issueBody("scope_level", "Level tidak valid"))?.form).toEqual(["Level tidak valid"]);
    });

    it("returns null for an error that holds no issue", () => {
        expect(splitQuietHoursIssues(new ApiClientError(500, "boom", {}))).toBeNull();
        expect(splitQuietHoursIssues(new Error("x"))).toBeNull();
    });
});
