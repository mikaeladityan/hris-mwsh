// @vitest-environment jsdom
// T27, AC58 (BR30): the profile pages exist twice with one component set. An account with an `employee_id` uses `/me/*` in the
// employee shell, an account without one uses `/account/*` in the backoffice layout. Each set redirects an account of the other kind.
// The redirect is UX only: every `me` endpoint scopes its rows to the token (S01).
import { isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import { Route as AccountIndex } from "@/app/(application)/account/index";
import { Route as AccountAddress } from "@/app/(application)/account/address";
import { Route as AccountChangePassword } from "@/app/(application)/account/change-password";
import { Route as MeIndex } from "@/app/(employee)/me/index";
import { Route as MeAddress } from "@/app/(employee)/me/address";
import { Route as MeChangePassword } from "@/app/(employee)/me/change-password";
import { Route as MeDevices } from "@/app/(employee)/me/devices";
import { Route as MeProfile } from "@/app/(employee)/me/profile";
import { Route as MeSignature } from "@/app/(employee)/me/signature";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";

const EMPLOYEE_ID = "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70";

const makeUser = (over: Partial<AuthUser> = {}): AuthUser => ({
    id: "u1",
    email: "u1@example.com",
    status: "ACTIVE",
    role: "staff",
    permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
    ...over,
});

type Guarded = { options: object };

/** Runs the real `beforeLoad` and returns the redirect target, or null when the route lets the account through. */
function redirectTarget(route: Guarded, user: AuthUser | null): string | null {
    const store = createStore();
    if (user) store.set(currentUserAtom, user);
    const beforeLoad = (route.options as { beforeLoad?: (args: { context: { store: typeof store } }) => unknown }).beforeLoad;
    if (!beforeLoad) return null;
    try {
        beforeLoad({ context: { store } });
        return null;
    } catch (error) {
        if (!isRedirect(error)) throw error;
        return String((error.options as { to?: string }).to);
    }
}

const PAIRS: ReadonlyArray<readonly [string, Guarded, string, Guarded]> = [
    ["/me", MeIndex, "/account", AccountIndex],
    ["/me/address", MeAddress, "/account/address", AccountAddress],
    ["/me/change-password", MeChangePassword, "/account/change-password", AccountChangePassword],
];

describe("AC58: the profile pages redirect an account of the other kind (BR30)", () => {
    it.each(PAIRS)("an account without an employee_id that opens %s goes to the matching backoffice path", (_me, meRoute, accountPath) => {
        expect(redirectTarget(meRoute, makeUser())).toBe(accountPath);
        expect(redirectTarget(meRoute, makeUser({ employee_id: null }))).toBe(accountPath);
        expect(redirectTarget(meRoute, makeUser({ employee_id: "" }))).toBe(accountPath);
    });

    it.each(PAIRS)("an account with an employee_id that opens %s stays in the employee shell", (_me, meRoute) => {
        expect(redirectTarget(meRoute, makeUser({ employee_id: EMPLOYEE_ID }))).toBeNull();
    });

    it.each(PAIRS)("an account with an employee_id that opens %s's backoffice twin goes to the shell path", (mePath, _meRoute, _accountPath, accountRoute) => {
        expect(redirectTarget(accountRoute, makeUser({ employee_id: EMPLOYEE_ID }))).toBe(mePath);
    });

    it.each(PAIRS)("an account without an employee_id stays on %s's backoffice twin", (_me, _meRoute, _accountPath, accountRoute) => {
        expect(redirectTarget(accountRoute, makeUser())).toBeNull();
    });

    it.each(PAIRS)("%s skips both redirects before /me has loaded (bootstrap race)", (_me, meRoute, _accountPath, accountRoute) => {
        expect(redirectTarget(meRoute, null)).toBeNull();
        expect(redirectTarget(accountRoute, null)).toBeNull();
    });

    it("the profile pages are authenticated-only: no permission key is asked (S01 self-service)", () => {
        // An account with no key passes the guard of its own kind, so the guard has no `requirePermission`.
        expect(redirectTarget(MeChangePassword, makeUser({ employee_id: EMPLOYEE_ID, permissions: [] }))).toBeNull();
        expect(redirectTarget(AccountChangePassword, makeUser({ permissions: [] }))).toBeNull();
    });
});

describe("AC163: the pages of Akun have no twin, so /account holds them all (BR65)", () => {
    it.each([
        ["/me/profile", MeProfile],
        ["/me/signature", MeSignature],
        ["/me/devices", MeDevices],
    ])("%s sends an account without an employee_id to /account and keeps the others", (_path, route) => {
        expect(redirectTarget(route, makeUser())).toBe("/account");
        expect(redirectTarget(route, makeUser({ employee_id: EMPLOYEE_ID }))).toBeNull();
        expect(redirectTarget(route, null)).toBeNull();
    });
});

const oldRoutes = import.meta.glob("/src/app/(application)/me/**", { query: "?raw", import: "default", eager: true });

describe("AC58: the old backoffice /me route is removed", () => {
    it("no route file is left under (application)/me", () => {
        expect(Object.keys(oldRoutes)).toEqual([]);
    });
});
