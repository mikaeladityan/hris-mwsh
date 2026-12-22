import { describe, expect, it } from "vitest";
import { boardReducer, cellKey, initialBoardState } from "@/features/schedule/roster-board.cells";
import { bulkFillPreview, cycleFillCells, isoWeekday, toBulkFillRequest, toCellValue } from "@/features/schedule/roster-fill.logic";
import type { ResponseScheduleCycleDTO } from "@/lib/contract-types";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const KEY = "44444444-4444-4444-8444-444444444444";
const CYCLE = "55555555-5555-4555-8555-555555555555";
const PERIOD = ["2027-03-08", "2027-03-09", "2027-03-10", "2027-03-11", "2027-03-12", "2027-03-13", "2027-03-14"];
const EMPLOYEES = new Map([
    [ANA, { pattern_type: "FIXED" as const }],
    [BUDI, { pattern_type: "SHIFT" as const }],
]);

describe("AC75, AC76: the bulk fill request and the preview", () => {
    const board = { period_start: "2027-03-08", location_id: LOCATION };

    it("builds the value source with the weekdays, the value, and the end of the period for Minggu ini saja", () => {
        const request = toBulkFillRequest({
            key: KEY,
            board,
            untilDate: null,
            periodEnd: "2027-03-14",
            source: { kind: "VALUE", employeeIds: [ANA], weekdays: [1, 2, 3, 4, 5], value: { kind: "MODE", mode: "WFA", areaId: "6666" } },
            dryRun: true,
        });

        expect(request).toEqual({
            idempotency_key: KEY,
            location_id: LOCATION,
            from_period_start: "2027-03-08",
            until_date: "2027-03-14",
            dry_run: true,
            employee_ids: [ANA],
            weekdays: [1, 2, 3, 4, 5],
            value: { kind: "WORK_MODE", shift_code: null, work_mode: "WFA", wfa_area_id: "6666" },
        });
        expect("cycle_id" in request).toBe(false);
    });

    it("a real request carries the version pairs of the dry run; a dry run carries none", () => {
        const pairs = [{ period_start: "2027-03-08", employee_id: ANA, version: "abc" }];
        const real = toBulkFillRequest({ key: KEY, board, untilDate: "2027-03-28", periodEnd: "2027-03-14", source: { kind: "CYCLE", cycleId: CYCLE, scopeEmployeeIds: [ANA] }, dryRun: false, scopeVersions: pairs });

        expect(real).toMatchObject({ cycle_id: CYCLE, scope_employee_ids: [ANA], until_date: "2027-03-28", scope_versions: pairs, dry_run: false });
        expect("employee_ids" in real).toBe(false);
        const dry = toBulkFillRequest({ key: KEY, board, untilDate: null, periodEnd: "2027-03-14", source: { kind: "CYCLE", cycleId: CYCLE }, dryRun: true, scopeVersions: pairs });
        expect("scope_versions" in dry).toBe(false);
    });

    it("maps every palette value to a wire value", () => {
        expect(toCellValue({ kind: "SHIFT", code: "P" })).toEqual({ kind: "SHIFT", shift_code: "P" });
        expect(toCellValue({ kind: "OFF" })).toEqual({ kind: "DAY_OFF", shift_code: null });
        expect(toCellValue({ kind: "FOLLOW" })).toEqual({ kind: "FOLLOW_PATTERN", shift_code: null });
        expect(toCellValue({ kind: "MODE", mode: "WFO", areaId: null })).toEqual({ kind: "WORK_MODE", shift_code: null, work_mode: "WFO" });
    });

    it("says what changes and what is skipped, in words, and leaves a zero out", () => {
        const text = bulkFillPreview({
            cells_to_change: 12,
            rosters_to_create: 1,
            skipped_attendance: 2,
            skipped_missing_shift: 1,
            skipped_cells: [{ period_start: "2027-03-08", employee_id: ANA, work_date: "2027-03-09", reason: "PERIOD_NOT_DRAFT" }],
        });

        expect(text).toBe("Akan diubah: 12 sel, 1 jadwal baru. Dilewati: 2 sudah ada absensi, 1 bukan Konsep, 1 shift tidak ada.");
        expect(bulkFillPreview({ cells_to_change: 0, rosters_to_create: 0, skipped_attendance: 0, skipped_missing_shift: 0, skipped_cells: [] })).toBe("Akan diubah: 0 sel, 0 jadwal baru.");
    });

    it("AC84: lists the skipped periods with their state, so the user sees why a period stays as it was", () => {
        const text = bulkFillPreview({
            cells_to_change: 20,
            rosters_to_create: 1,
            skipped_attendance: 0,
            skipped_missing_shift: 0,
            skipped_cells: [],
            skipped_periods: [
                { period_start: "2027-03-15", status: "APPROVED" },
                { period_start: "2027-03-22", status: "LOCKED", open_revision: false },
                { period_start: "2027-03-29", status: "LOCKED", open_revision: true },
            ],
        });

        expect(text).toBe("Akan diubah: 20 sel, 1 jadwal baru. Periode dilewati: 15/03/2027 (Disetujui), 22/03/2027 (Terkunci), 29/03/2027 (Terkunci, ada revisi terbuka).");
    });

    it("AC84: shows skipped cells and skipped periods together", () => {
        const text = bulkFillPreview({
            cells_to_change: 5,
            rosters_to_create: 0,
            skipped_attendance: 1,
            skipped_missing_shift: 0,
            skipped_cells: [],
            skipped_periods: [{ period_start: "2027-03-15", status: "SUBMITTED" }],
        });

        expect(text).toBe("Akan diubah: 5 sel, 0 jadwal baru. Dilewati: 1 sudah ada absensi. Periode dilewati: 15/03/2027 (Diajukan).");
    });

    it("reads the Monday-based weekday", () => {
        expect([isoWeekday("2027-03-08"), isoWeekday("2027-03-14")]).toEqual([1, 7]);
    });
});

describe("AC115, AC116: Isi dari Siklus for this week (local)", () => {
    // The Siklus starts on 2027-03-01 and lasts 2 weeks: the board week 2027-03-08 is its week 2 (day numbers 8 to 14).
    const cycle = (): Pick<ResponseScheduleCycleDTO, "anchor_date" | "weeks" | "members" | "cells"> => ({
        anchor_date: "2027-03-01",
        weeks: 2,
        members: [
            { id: ANA, employee_number: "E1", name: "Ana" },
            { id: BUDI, employee_number: "E2", name: "Budi" },
        ],
        cells: [
            { employee_id: ANA, day_no: 8, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: null, wfa_area_name: null },
            { employee_id: ANA, day_no: 9, shift_code: null, is_day_off: false, work_mode: "WFA", wfa_area_id: null, wfa_area_name: null },
            { employee_id: ANA, day_no: 1, shift_code: null, is_day_off: true, work_mode: null, wfa_area_id: null, wfa_area_name: null },
            { employee_id: BUDI, day_no: 8, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: null, wfa_area_name: null },
        ],
    });

    it("fills the week from the matching week of the Siklus and clears a day with no Siklus cell", () => {
        const { cells } = cycleFillCells(cycle(), PERIOD, EMPLOYEES, new Set());

        expect(cells.get(cellKey(ANA, "2027-03-08"))).toEqual([{ kind: "MODE", mode: "WFO", areaId: null }]);
        expect(cells.get(cellKey(ANA, "2027-03-09"))).toEqual([{ kind: "MODE", mode: "WFA", areaId: null }]);
        expect(cells.get(cellKey(ANA, "2027-03-10"))).toEqual([]);
    });

    it("the rotation repeats: week 3 of the calendar uses week 1 of the Siklus", () => {
        const { cells } = cycleFillCells(cycle(), ["2027-03-15"], EMPLOYEES, new Set());

        expect(cells.get(cellKey(ANA, "2027-03-15"))).toEqual([{ kind: "OFF" }]);
    });

    it("skips a calendar OFF date and a mode on a SHIFT row, and counts both", () => {
        const result = cycleFillCells(cycle(), PERIOD, EMPLOYEES, new Set(["2027-03-12"]));

        expect(result.cells.has(cellKey(ANA, "2027-03-12"))).toBe(false);
        expect(result.skippedHoliday).toBe(2);
        expect(result.cells.get(cellKey(BUDI, "2027-03-08"))).toEqual([]);
        expect(result.skippedRows).toBe(1);
    });

    it("the reducer applies the fill as one edit that Urungkan reverts", () => {
        const { cells } = cycleFillCells(cycle(), PERIOD, EMPLOYEES, new Set());
        const filled = boardReducer(initialBoardState(new Map()), { type: "fill", cells });

        expect(filled.cells.get(cellKey(ANA, "2027-03-08"))).toEqual([{ kind: "MODE", mode: "WFO", areaId: null }]);
        expect(filled.history).toHaveLength(1);
        expect(boardReducer(filled, { type: "undo" }).cells.size).toBe(0);
    });
});
