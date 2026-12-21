import { describe, expect, it } from "vitest";
import { formatActAsTime } from "@/features/me/act-as/act-as-format";

describe("formatActAsTime", () => {
    it("shows the hour and the minute in WIB", () => {
        expect(formatActAsTime(new Date("2026-11-17T10:00:00.000Z"))).toBe("17.00 WIB");
        expect(formatActAsTime(new Date("2026-11-17T16:05:00.000Z"))).toBe("23.05 WIB");
    });

    it("keeps a two-digit hour at midnight", () => {
        expect(formatActAsTime(new Date("2026-11-17T17:00:00.000Z"))).toBe("00.00 WIB");
    });
});
