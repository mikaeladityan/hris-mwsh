import { describe, expect, it } from "vitest";
import { ACCOUNT_CREATED_STATE, isAccountCreatedState } from "@/features/employee/employee.nav-state";

describe("employee nav state (EA-AC1)", () => {
    it("reads true only from the state that a successful create sets", () => {
        expect(isAccountCreatedState(ACCOUNT_CREATED_STATE)).toBe(true);
        expect(isAccountCreatedState({ accountCreated: true, key: "abc", __TSR_index: 3 })).toBe(true);
    });

    it("reads false for a navigation from the list, an empty state, or another value", () => {
        for (const state of [undefined, null, {}, { key: "abc", __TSR_index: 1 }, { accountCreated: false }, { accountCreated: "true" }, "x"]) {
            expect(isAccountCreatedState(state)).toBe(false);
        }
    });
});
