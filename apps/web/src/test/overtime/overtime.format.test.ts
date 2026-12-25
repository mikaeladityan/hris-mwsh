import { describe, expect, it } from "vitest";
import { canRespondToOrder, formatClockRangeInZone, formatDuration, formatWindowInZone, orderConflictMessage, previewLine } from "@/features/overtime/overtime.format";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOvertimePreviewDTO } from "@/lib/contract-types";

const preview = (patch: Partial<ResponseOvertimePreviewDTO> = {}): ResponseOvertimePreviewDTO => ({
    work_date: "2027-03-08",
    day_type: "WORKDAY",
    window_minutes: 120,
    time_zone: "Asia/Jakarta",
    day_minutes_used: 60,
    day_minutes_max: 240,
    week_minutes_used: 600,
    week_minutes_max: 1080,
    ...patch,
});

describe("formatDuration", () => {
    it("writes hours and minutes", () => {
        expect(formatDuration(120)).toBe("2 jam");
        expect(formatDuration(90)).toBe("1 jam 30 menit");
        expect(formatDuration(45)).toBe("45 menit");
        expect(formatDuration(0)).toBe("0 menit");
    });
});

describe("formatWindowInZone", () => {
    it("shows both ends in the zone with its label, on one line when the date is the same", () => {
        expect(formatWindowInZone("2027-03-08T11:00:00.000Z", "2027-03-08T13:00:00.000Z", "Asia/Jakarta")).toBe("8 Mar 2027, 18.00 sampai 20.00 WIB");
        expect(formatWindowInZone("2027-03-08T10:00:00.000Z", "2027-03-08T12:00:00.000Z", "Asia/Makassar")).toBe("8 Mar 2027, 18.00 sampai 20.00 WITA");
    });

    it("names both dates when the window crosses midnight", () => {
        expect(formatWindowInZone("2027-03-08T15:00:00.000Z", "2027-03-08T19:00:00.000Z", "Asia/Jakarta")).toBe(
            "8 Mar 2027, 22.00 sampai 9 Mar 2027, 02.00 WIB",
        );
    });
});

describe("formatClockRangeInZone", () => {
    it("shows the clock times in the zone, with a day mark when the window ends on the next date", () => {
        expect(formatClockRangeInZone("2027-03-08T11:00:00.000Z", "2027-03-08T13:00:00.000Z", "Asia/Jakarta")).toBe("18.00-20.00 WIB");
        expect(formatClockRangeInZone("2027-03-08T15:00:00.000Z", "2027-03-08T19:00:00.000Z", "Asia/Jakarta")).toBe("22.00-02.00 (+1) WIB");
        expect(formatClockRangeInZone("bad", "2027-03-08T19:00:00.000Z", "Asia/Jakarta")).toBe("-");
    });
});

describe("canRespondToOrder", () => {
    const order = { status: "APPROVED" as const, window_start: "2027-03-08T11:00:00.000Z" };
    it("is true only for an APPROVED order before its window starts", () => {
        expect(canRespondToOrder(order, new Date("2027-03-08T10:59:00.000Z"))).toBe(true);
        expect(canRespondToOrder(order, new Date("2027-03-08T11:00:00.000Z"))).toBe(false);
        expect(canRespondToOrder({ ...order, status: "ACTIVE" }, new Date("2027-03-08T10:00:00.000Z"))).toBe(false);
        expect(canRespondToOrder({ ...order, status: "PENDING" }, new Date("2027-03-08T10:00:00.000Z"))).toBe(false);
    });
});

describe("orderConflictMessage", () => {
    const conflict = (code: string) => new ApiClientError(409, "x", { code });
    it("names a started order, and a changed order, and leaves any other error alone", () => {
        expect(orderConflictMessage(conflict("ORDER_STARTED"))).toBe("Perintah sudah dimulai. Terima atau tolak tidak lagi tersedia.");
        expect(orderConflictMessage(conflict("ORDER_NOT_APPROVED"))).toBe("Perintah sudah berubah. Data dimuat ulang.");
        expect(orderConflictMessage(conflict("STALE_VERSION"))).toBe("Perintah sudah berubah. Data dimuat ulang.");
        expect(orderConflictMessage(conflict("IDEMPOTENCY_CONFLICT"))).toBeNull();
        expect(orderConflictMessage(new ApiClientError(500, "x", { code: "ORDER_STARTED" }))).toBeNull();
        expect(orderConflictMessage(new Error("x"))).toBeNull();
    });
});

describe("previewLine", () => {
    it("shows the day type, the duration, and the day and week caps with this window counted", () => {
        expect(previewLine(preview())).toBe("Hari Kerja. Durasi 2 jam. Hari ini 3 jam dari 4 jam. Minggu ini 12 jam dari 18 jam.");
    });

    it("names the start and the end date of the form between the day type and the duration (tofe-r1-s46-F2)", () => {
        expect(previewLine(preview(), { start_date: "2027-03-08", end_date: "2027-03-09" })).toBe(
            "Hari Kerja. 8 Mar 2027 sampai 9 Mar 2027. Durasi 2 jam. Hari ini 3 jam dari 4 jam. Minggu ini 12 jam dari 18 jam.",
        );
        expect(previewLine(preview(), { start_date: "2027-03-08", end_date: "" })).toBe(previewLine(preview()));
    });

    it("keeps minute precision, so 239 of 240 minutes never reads as full (tofe-r1-s19-F1)", () => {
        const line = previewLine(preview({ day_minutes_used: 119, window_minutes: 120 }));
        expect(line).toContain("Hari ini 3 jam 59 menit dari 4 jam.");
    });

    it("leaves the caps out for a rest day or a holiday (BR5, BR6)", () => {
        const rest = preview({ day_type: "WEEKLY_REST", day_minutes_used: null, day_minutes_max: null, week_minutes_used: null, week_minutes_max: null });
        expect(previewLine(rest)).toBe("Hari Istirahat Mingguan. Durasi 2 jam.");
    });
});
