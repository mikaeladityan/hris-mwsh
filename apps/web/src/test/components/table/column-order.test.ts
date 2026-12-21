import { describe, expect, test } from "vitest";
import { reorderByHeaderRow, type HeaderRowItem } from "@/components/ui/table/column-order";

const rowItem = (value: string, leafIds: string[], parentId?: string): HeaderRowItem => ({ value, leafIds, parentId });

describe("reorderByHeaderRow", () => {
    test("a single header row swaps two leaves like the full column order", () => {
        const items = [rowItem("a", ["a"]), rowItem("b", ["b"]), rowItem("c", ["c"])];
        expect(reorderByHeaderRow(["select", "a", "b", "c"], items, ["a", "c", "b"])).toEqual(["select", "a", "c", "b"]);
    });

    test("moving a group header moves all of its leaves together", () => {
        const items = [rowItem("a", ["a"]), rowItem("b", ["b"]), rowItem("wo", ["qty", "fix", "state"])];
        expect(reorderByHeaderRow(["a", "b", "qty", "fix", "state"], items, ["a", "wo", "b"])).toEqual(["a", "qty", "fix", "state", "b"]);
    });

    test("a leaf row reorders only inside its group; other columns keep their slots", () => {
        const items = [rowItem("qty", ["qty"], "wo"), rowItem("fix", ["fix"], "wo"), rowItem("state", ["state"], "wo")];
        expect(reorderByHeaderRow(["a", "qty", "fix", "state", "b"], items, ["qty", "state", "fix"])).toEqual(["a", "qty", "state", "fix", "b"]);
    });

    test("a swap across two groups in a leaf row is ignored", () => {
        const items = [rowItem("x1", ["x1"], "x"), rowItem("x2", ["x2"], "x"), rowItem("y1", ["y1"], "y")];
        const order = ["x1", "x2", "y1"];
        expect(reorderByHeaderRow(order, items, ["x1", "y1", "x2"])).toBe(order);
    });

    test("two segments of one split group are separate items", () => {
        // Saved order [qty, code, fix, state] splits group "wo" into two header segments.
        const items = [rowItem("seg-1", ["qty"]), rowItem("code", ["code"]), rowItem("seg-2", ["fix", "state"])];
        expect(reorderByHeaderRow(["qty", "code", "fix", "state"], items, ["code", "seg-1", "seg-2"])).toEqual(["code", "qty", "fix", "state"]);
    });

    test("hidden and pinned leaves outside the row keep their positions", () => {
        // "hidden" is not visible and "pin" is pinned, so neither is a row item.
        const items = [rowItem("a", ["a"]), rowItem("b", ["b"])];
        expect(reorderByHeaderRow(["pin", "a", "hidden", "b"], items, ["b", "a"])).toEqual(["pin", "b", "hidden", "a"]);
    });
});
