import { describe, expect, test } from "vitest";
import { getPinOffsets, isPinPreference, normalizePinning } from "@/components/ui/table/column-pinning";

describe("column pinning state", () => {
    test.each([null, [], { left: "code", right: [] }, { left: [1], right: [] }, { left: [] }])("rejects malformed preferences %j", (value) => {
        expect(isPinPreference(value)).toBe(false);
    });
    test("accepts only string lists on both sides", () => {
        expect(isPinPreference({ left: ["code"], right: ["actions"] })).toBe(true);
    });
    test("normalizes duplicate, conflicting and removed pins in current order with selection first", () => {
        expect(normalizePinning({ left: ["name", "code", "code", "deleted"], right: ["name", "actions", "select"] }, ["code", "name", "actions"], true))
            .toEqual({ left: ["select", "code", "name"], right: ["actions"] });
    });
    test("keeps data pins but removes selection when multiselect is disabled", () => {
        expect(normalizePinning({ left: ["select", "code"] }, ["code"], false)).toEqual({ left: ["code"], right: [] });
    });
});

describe("measured pin offsets", () => {
    const pins = { left: ["select", "code", "name"], right: ["status", "actions"] };
    const widths = new Map([["select", 40], ["code", 90], ["name", 240], ["status", 100], ["actions", 80]]);
    test("sums actual widths from both edges", () => {
        const offsets = getPinOffsets(pins, [...widths.keys()], widths);
        expect(offsets.get("code")).toEqual({ side: "left", offset: 40 });
        expect(offsets.get("name")).toEqual({ side: "left", offset: 130 });
        expect(offsets.get("actions")).toEqual({ side: "right", offset: 0 });
        expect(offsets.get("status")).toEqual({ side: "right", offset: 80 });
    });
    test("hidden pins contribute no width and visible width changes are reflected", () => {
        expect(getPinOffsets(pins, ["select", "name", "status"], widths).get("name")?.offset).toBe(40);
        const resized = new Map(widths).set("code", 150);
        expect(getPinOffsets(pins, [...widths.keys()], resized).get("name")?.offset).toBe(190);
    });
    test("reordered pins recalculate offsets", () => {
        const reordered = normalizePinning(pins, ["name", "code", "actions", "status"], true);
        const offsets = getPinOffsets(reordered, [...widths.keys()], widths);
        expect(offsets.get("code")?.offset).toBe(280);
        expect(offsets.get("actions")?.offset).toBe(100);
    });
});
