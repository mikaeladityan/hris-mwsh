import { describe, expect, it } from "vitest";
import { ACT_AS_KEY, actAsQueries } from "@/features/me/act-as/act-as.queries";

describe("act-as query factory", () => {
    it("nests every key under the feature root", () => {
        expect(actAsQueries.status().queryKey).toEqual([ACT_AS_KEY, "status"]);
        expect(actAsQueries.targets({ page: 1, take: 20 }).queryKey).toEqual([ACT_AS_KEY, "targets", { page: 1, take: 20 }]);
    });

    it("splits the target keys by params", () => {
        expect(actAsQueries.targets({ page: 1, take: 20 }).queryKey).not.toEqual(
            actAsQueries.targets({ page: 2, take: 20 }).queryKey,
        );
        expect(actAsQueries.targets({ search: "a", page: 1, take: 20 }).queryKey).not.toEqual(
            actAsQueries.targets({ search: "b", page: 1, take: 20 }).queryKey,
        );
    });
});
