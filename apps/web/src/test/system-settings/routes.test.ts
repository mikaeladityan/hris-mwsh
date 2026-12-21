// @vitest-environment jsdom
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import { Route as SystemSettingsRoute } from "@/app/(application)/system-settings";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMISSIONS } from "@/shared/permissions";
import { isRedirect } from "@tanstack/react-router";

const user = (permissions: string[], extra: Partial<AuthUser> = {}): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null }, ...extra,
});
const context = (account: AuthUser) => {
    const store = createStore();
    store.set(currentUserAtom, account);
    return { context: { store } } as never;
};

describe("Pengaturan System route guard (BR16, S05)", () => {
    it("lets the settings manager in", () => {
        expect(() => SystemSettingsRoute.options.beforeLoad?.(context(user([PERMISSIONS.system.settingsManage])))).not.toThrow();
    });

    it.each([
        ["a user reader", [PERMISSIONS.user.read]],
        ["a role manager", [PERMISSIONS.system.roleManage]],
        ["a user without keys", []],
    ])("redirects %s away", (_, permissions) => {
        try {
            SystemSettingsRoute.options.beforeLoad?.(context(user(permissions)));
            expect.fail("Expected a redirect");
        } catch (error) {
            expect(isRedirect(error)).toBe(true);
        }
    });

    it("does not redirect before the user is loaded (session bootstrap, FQ04)", () => {
        const store = createStore();
        expect(() => SystemSettingsRoute.options.beforeLoad?.({ context: { store } } as never)).not.toThrow();
    });

    it("keeps the super admin bypass", () => {
        expect(() => SystemSettingsRoute.options.beforeLoad?.(context(user([], { is_system: true })))).not.toThrow();
    });
});
