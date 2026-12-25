// @vitest-environment jsdom
import { QueryClient } from "@tanstack/react-query";
import { isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Route as AppRoute } from "@/app/(application)/route";
import { Route as QuietHoursRoute } from "@/app/(application)/system-settings/quiet-hours/index";
import * as authService from "@/features/auth/auth.service";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";

type BeforeLoad = (args: never) => unknown;
const beforeLoad = (route: { options: { beforeLoad?: unknown } }) => route.options.beforeLoad as BeforeLoad;

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const redirectOf = (permissions: string[]): string | undefined => {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    try {
        beforeLoad(QuietHoursRoute)({ context: { store }, params: {} } as never);
    } catch (error) {
        if (isRedirect(error)) return error.options.to as string;
        throw error;
    }
    return undefined;
};

afterEach(() => vi.restoreAllMocks());

describe("/system-settings/quiet-hours guard (AC101)", () => {
    const HREF = "/system-settings/quiet-hours";

    it("sends a direct visit with no session to the login page with the path as next", async () => {
        vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized"));
        const store = createStore();
        const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });

        const thrown = await Promise.resolve(
            beforeLoad(AppRoute)({ context: { store, queryClient }, location: { href: HREF } } as never),
        ).then(
            () => undefined,
            (error: unknown) => error,
        );

        expect(isRedirect(thrown)).toBe(true);
        expect((thrown as { options: { to: string } }).options.to).toBe("/login");
        expect((thrown as { options: { search: unknown } }).options.search).toEqual({ next: HREF });
    });

    it("lets a session with settings:read in", () => {
        expect(redirectOf([PERMISSIONS.settings.read])).toBeUndefined();
    });

    it.each([
        ["a session without settings:read", [PERMISSIONS.user.read]],
        ["settings:manage without settings:read", [PERMISSIONS.settings.manage]],
        ["a session without keys", []],
    ])("refuses %s", (_, permissions) => {
        expect(redirectOf(permissions)).toBe("/");
    });

    it("stays silent before the user is loaded, so the shell guard decides (FQ04)", () => {
        expect(() => beforeLoad(QuietHoursRoute)({ context: { store: createStore() }, params: {} } as never)).not.toThrow();
    });
});
