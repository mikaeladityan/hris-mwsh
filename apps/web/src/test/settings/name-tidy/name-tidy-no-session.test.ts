// @vitest-environment jsdom
import { createMemoryHistory, createRouter, isRedirect } from "@tanstack/react-router";
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Route as AppRoute } from "@/app/(application)/route";
import { Route as NameTidyRoute } from "@/app/(application)/system-settings/name-tidy/index";
import { routeTree } from "@/routeTree.gen";
import { ApiClientError } from "@/lib/api-error";
import * as authService from "@/features/auth/auth.service";
import { currentUserAtom } from "@/features/auth/auth.store";

// AC169, BB28 (ntqa-r1-s0-F4, ntqg-r1-r1-s0-F2): a visitor with no session never reaches the page. Three checks hold
// the chain: the page route is a descendant of the guarded shell route `/(application)`; the real router, started on
// the page URL with `me` answering 401, ends on the login page with the page path as `next`; and the page guard stays
// silent with no user, so the shell guard decides (FQ04). The `settings:read` cases are in name-tidy-page.test.tsx.

type BeforeLoad = (args: never) => unknown;
const beforeLoad = (route: { options: { beforeLoad?: unknown } }) => route.options.beforeLoad as BeforeLoad;

type RouteNode = { id: string; options: { getParentRoute?: () => RouteNode } };

afterEach(() => vi.restoreAllMocks());

describe("/system-settings/name-tidy without a session (AC169)", () => {
    const HREF = "/system-settings/name-tidy";

    it("is a descendant of the guarded shell route", () => {
        // TanStack fills `route.id` in the router init, so the router is built first (ntqg-r2-s0-F1).
        createRouter({
            routeTree,
            history: createMemoryHistory({ initialEntries: [HREF] }),
            context: { store: createStore(), queryClient: new QueryClient() } as never,
        });
        const shell = AppRoute as unknown as RouteNode;
        expect(typeof shell.id).toBe("string");
        expect(shell.id.length).toBeGreaterThan(0);
        const chain: RouteNode[] = [];
        let node: RouteNode | undefined = NameTidyRoute as unknown as RouteNode;
        while (node) {
            expect(typeof node.id).toBe("string");
            chain.push(node);
            node = node.options.getParentRoute?.();
        }

        // Compare by object identity: the parent chain of the page route must pass through the shell route object.
        expect(chain.some((route) => route === shell)).toBe(true);
    });

    it("sends a visitor who opens the page URL to login with the page path as next", async () => {
        vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Unauthorized"));
        const store = createStore();
        const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
        const router = createRouter({
            routeTree,
            history: createMemoryHistory({ initialEntries: [HREF] }),
            context: { store, queryClient } as never,
        });

        await router.load();

        expect(router.state.location.pathname).toBe("/login");
        expect(router.state.location.search).toEqual({ next: HREF });
        expect(store.get(currentUserAtom)).toBeNull();
    });

    it("redirects the shell guard to login with the page path as next", async () => {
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
    });

    it("leaves the page guard silent with no user, so the shell guard decides", () => {
        const store = createStore();

        expect(() => beforeLoad(NameTidyRoute)({ context: { store }, params: {} } as never)).not.toThrow();
    });
});
