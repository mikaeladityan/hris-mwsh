import { describe, expect, it } from "vitest";
import { ACT_AS_GRANT_KEY, actAsGrantQueries } from "@/features/user/act-as-grant/act-as-grant.queries";

describe("act-as grant query factory", () => {
    it("nests the detail key under the feature root and splits it by account", () => {
        expect(actAsGrantQueries.detail("a").queryKey).toEqual([ACT_AS_GRANT_KEY, "a"]);
        expect(actAsGrantQueries.detail("a").queryKey).not.toEqual(actAsGrantQueries.detail("b").queryKey);
    });
});
