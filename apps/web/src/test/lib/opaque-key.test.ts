import { describe, expect, it } from "vitest";
import { opaqueKey } from "@/lib/opaque-key";

describe("opaqueKey", () => {
    it("gives one id to equal inputs and another id to a different input", () => {
        const a = opaqueKey("t", { name: "Budi Santoso", day: "2027-03-08" });
        expect(opaqueKey("t", { name: "Budi Santoso", day: "2027-03-08" })).toBe(a);
        expect(opaqueKey("t", { name: "Budi Santoso", day: "2027-03-09" })).not.toBe(a);
    });

    it("never carries the text of the input", () => {
        expect(opaqueKey("t", { name: "Budi Santoso" })).not.toMatch(/Budi|Santoso/);
    });

    it("never hands an old id to a new input after many inputs", () => {
        const first = opaqueKey("t", "first-input");
        const seen = new Set([first]);
        for (let i = 0; i < 600; i++) {
            const id = opaqueKey("t", `filler-${i}`);
            // No new input receives an id that an earlier input holds, `first` included (tofe-r2-r2-s14-F2).
            expect(seen.has(id)).toBe(false);
            seen.add(id);
        }
        expect(opaqueKey("t", "first-input")).not.toBe(first);
    });
});
