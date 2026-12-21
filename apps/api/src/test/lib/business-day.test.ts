import { describe, expect, test } from "bun:test";
import { jakartaDay, overdueDaysOf } from "../../lib/business-day.js";

describe("jakartaDay", () => {
    test("gives the Asia/Jakarta calendar day as a UTC midnight date", () => {
        expect(jakartaDay(new Date("2026-12-10T18:30:00.000Z")).toISOString()).toBe("2026-12-11T00:00:00.000Z");
        expect(jakartaDay(new Date("2026-12-10T16:59:59.000Z")).toISOString()).toBe("2026-12-10T00:00:00.000Z");
    });
});

describe("overdueDaysOf", () => {
    const today = new Date("2026-12-11T00:00:00.000Z");

    test("counts whole days after the ETA", () => {
        expect(overdueDaysOf(new Date("2026-12-08T00:00:00.000Z"), today)).toBe(3);
    });

    test("gives null on the ETA day, before it, and without an ETA", () => {
        expect(overdueDaysOf(today, today)).toBeNull();
        expect(overdueDaysOf(new Date("2026-12-12T00:00:00.000Z"), today)).toBeNull();
        expect(overdueDaysOf(null, today)).toBeNull();
    });
});
