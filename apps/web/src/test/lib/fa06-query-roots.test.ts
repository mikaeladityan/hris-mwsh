import { describe, expect, it } from "vitest";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { AUTH_ME_KEY, authQueries } from "@/features/auth/auth.queries";
import { ME_KEY, meQueries } from "@/features/me/me.queries";
import { ME_ADDRESS_KEY, meAddressQueries } from "@/features/me/address/address.queries";
import { USER_DETAIL_KEY, userQueries } from "@/features/user/user.queries";

// FA06 (AC42, AC43): a cache call addresses the root constant of a factory. The constant keeps the value that
// the hooks and the cache helpers used as a literal, so a refresh reaches the same cache entries as before.
describe("FA06 root constants keep their wire values", () => {
    it.each([
        [AUTH_ME_KEY, "auth.me"],
        [ME_KEY, "me"],
        [ME_ADDRESS_KEY, "me.address"],
        [USER_DETAIL_KEY, "user.detail"],
    ])("%s", (constant, value) => {
        expect(constant).toBe(value);
    });

    it("keeps the array roots", () => {
        expect(USER_LIST_KEY).toEqual(["user.list"]);
    });
});

describe("FA06 factories build their keys from the root constant", () => {
    it.each([
        ["auth me", authQueries.me("token-1234567890abcd").queryKey, AUTH_ME_KEY],
        ["me profile", meQueries.profile().queryKey, ME_KEY],
        ["me address", meAddressQueries.list().queryKey, ME_ADDRESS_KEY],
        ["user detail", userQueries.detail("u-1").queryKey, USER_DETAIL_KEY],
    ])("%s", (_name, queryKey, root) => {
        expect(queryKey[0]).toBe(root);
    });
});
