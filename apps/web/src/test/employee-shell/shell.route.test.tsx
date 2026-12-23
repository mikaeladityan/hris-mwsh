// @vitest-environment jsdom
import { QueryClient } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Route } from "@/app/(employee)/route";
import { userDataHeaders } from "@/features/auth/auth.cache";
import { jotaiStore } from "@/lib/store";

const resolveShell = vi.hoisted(() => vi.fn());

vi.mock("@/features/auth/auth.shell", async importOriginal => ({
    ...(await importOriginal<typeof import("@/features/auth/auth.shell")>()),
    resolveShell,
}));

type BeforeLoad = NonNullable<typeof Route.options.beforeLoad>;
type BeforeLoadArgs = Parameters<BeforeLoad>[0];

// reason: a guard test passes only the fields that the guard reads; the router builds the full argument at run time.
const run = (pathname: string, href = pathname) =>
    (Route.options.beforeLoad as (args: unknown) => Promise<unknown>)({
        context: { store: jotaiStore, queryClient: new QueryClient() },
        location: { pathname, href },
    } as unknown as BeforeLoadArgs);

describe("employee shell guard (ADR 0039 §3)", () => {
    beforeEach(() => resolveShell.mockReset());

    it("lets a ready session through", async () => {
        resolveShell.mockResolvedValue("ready");
        await expect(run("/me")).resolves.toBeUndefined();
    });

    it("redirects a session without a login to /login with a relative next", async () => {
        resolveShell.mockResolvedValue("login");
        await expect(run("/me", "/me?tab=1")).rejects.toMatchObject({
            options: { to: "/login", search: { next: "/me?tab=1" } },
        });
    });

    it("redirects an inactive account to /login with the inactive notice", async () => {
        resolveShell.mockResolvedValue("inactive");
        await expect(run("/me")).rejects.toMatchObject({
            options: { to: "/login", search: { notice: "inactive" } },
        });
    });

    it("sends a forced password change to the fixed change-password path", async () => {
        resolveShell.mockResolvedValue("change-password");
        await expect(run("/me")).rejects.toMatchObject({ options: { to: "/me/change-password" } });
    });

    it("sends the no-store headers of the backoffice shell", () => {
        expect(Route.options.headers).toBe(userDataHeaders);
    });
});
