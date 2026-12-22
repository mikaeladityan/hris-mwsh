// @vitest-environment jsdom
import { isRedirect } from "@tanstack/react-router";
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Route as AppRoute } from "@/app/(application)/route";
import { Route as ShellRoute } from "@/app/(application)/system-settings/route";
import { ApiClientError } from "@/lib/api-error";
import * as authService from "@/features/auth/auth.service";
import { currentUserAtom } from "@/features/auth/auth.store";

type BeforeLoad = (args: never) => unknown;
const beforeLoad = (route: { options: { beforeLoad?: unknown } }) => route.options.beforeLoad as BeforeLoad;

afterEach(() => vi.restoreAllMocks());

describe("/system-settings without a session (BR16, AC18)", () => {
    const HREF = "/system-settings/parameters?section=history";

    it("redirects to login with the path as next, before the settings shell runs", async () => {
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
        expect((thrown as { options: { to: string; search: unknown } }).options.to).toBe("/login");
        expect((thrown as { options: { search: unknown } }).options.search).toEqual({ next: HREF });
        expect(store.get(currentUserAtom)).toBeNull();
    });

    it("leaves the settings guard silent with no user, so the shell guard above decides (FQ04)", () => {
        const store = createStore();

        expect(() => beforeLoad(ShellRoute)({ context: { store }, params: {} } as never)).not.toThrow();
    });
});
