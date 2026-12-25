// @vitest-environment jsdom
import { isRedirect } from "@tanstack/react-router";
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Route as AppRoute } from "@/app/(application)/route";
import { Route as NameTidyRoute } from "@/app/(application)/system-settings/name-tidy/index";
import { ApiClientError } from "@/lib/api-error";
import * as authService from "@/features/auth/auth.service";
import { currentUserAtom } from "@/features/auth/auth.store";

// AC169, BB28 (ntqa-r1-s0-F4): a visitor with no session never reaches the page. The shell guard of `/(application)`
// sends the visitor to the login page with the page path as `next`. The page guard itself stays silent with no user,
// so the shell guard above it decides (FQ04). The `settings:read` cases are in name-tidy-page.test.tsx.

type BeforeLoad = (args: never) => unknown;
const beforeLoad = (route: { options: { beforeLoad?: unknown } }) => route.options.beforeLoad as BeforeLoad;

afterEach(() => vi.restoreAllMocks());

describe("/system-settings/name-tidy without a session (AC169)", () => {
    const HREF = "/system-settings/name-tidy";

    it("redirects to login with the page path as next", async () => {
        vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized"));
        const store = createStore();
        const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });

        const thrown = await Promise.resolve(
            beforeLoad(AppRoute)({ context: { store, queryClient }, location: { href: HREF, pathname: HREF } } as never),
        ).then(
            () => undefined,
            (error: unknown) => error,
        );

        expect(isRedirect(thrown)).toBe(true);
        expect((thrown as { options: { to: string } }).options.to).toBe("/login");
        expect((thrown as { options: { search: unknown } }).options.search).toEqual({ next: HREF });
        expect(store.get(currentUserAtom)).toBeNull();
    });

    it("leaves the page guard silent with no user, so the shell guard decides", () => {
        const store = createStore();

        expect(() => beforeLoad(NameTidyRoute)({ context: { store }, params: {} } as never)).not.toThrow();
    });
});
