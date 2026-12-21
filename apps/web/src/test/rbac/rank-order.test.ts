import { describe, expect, it } from "vitest";
import { isOrderChanged, moveRank, orderByIds, orderPayload } from "@/features/rbac/position/rank-order";

const a = { id: "a", name: "A" };
const b = { id: "b", name: "B" };
const c = { id: "c", name: "C" };

describe("rank order", () => {
    it("moves one id to the position of another without changing the input", () => {
        const ids = ["a", "b", "c"];
        expect(moveRank(ids, "c", "a")).toEqual(["c", "a", "b"]);
        expect(moveRank(ids, "a", "c")).toEqual(["b", "c", "a"]);
        expect(moveRank(ids, "a", "a")).toEqual(["a", "b", "c"]);
        expect(moveRank(ids, "x", "a")).toEqual(["a", "b", "c"]);
        expect(ids).toEqual(["a", "b", "c"]);
    });

    it("applies a draft id order, drops removed ids and appends new items", () => {
        expect(orderByIds([a, b, c], null)).toEqual([a, b, c]);
        expect(orderByIds([a, b, c], ["c", "x", "a"])).toEqual([c, a, b]);
    });

    it("detects an order change", () => {
        expect(isOrderChanged([a, b, c], [a, b, c])).toBe(false);
        expect(isOrderChanged([a, b, c], [b, a, c])).toBe(true);
        expect(isOrderChanged([a, b, c], [a, b])).toBe(true);
    });

    it("builds the PUT /rbac/positions/order payload", () => {
        expect(orderPayload([c, a, b])).toEqual({ ids: ["c", "a", "b"] });
    });
});
