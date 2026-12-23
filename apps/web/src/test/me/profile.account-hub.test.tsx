// @vitest-environment jsdom
// T27, AC52 (BR28): the "Akun" page of the employee shell. "Buka Backoffice" shows only for an account with a backoffice destination.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import type { AnchorHTMLAttributes } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AccountHubPage } from "@/features/me/components/account-hub";
import type { AuthUser } from "@/features/auth/auth.schema";
import { actAsCanStartAtom, currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

const logout = vi.hoisted(() => ({ mutate: vi.fn(), isPending: false }));

vi.mock("@tanstack/react-router", async importOriginal => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) => (
        <a href={to} {...props}>
            {children}
        </a>
    ),
}));
vi.mock("@/features/auth/use.auth", () => ({ useActionAuth: () => ({ logout }) }));
// The profile components have their own tests; the hub test is about the account links.
vi.mock("@/features/me/components", () => ({ MeProfilePage: () => <div>Profil</div> }));

const user = (over: Partial<AuthUser> = {}): AuthUser => ({
    id: "u1",
    email: "u1@example.com",
    status: "ACTIVE",
    role: "staff",
    permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
    employee_id: "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70",
    ...over,
});

function renderHub(account: AuthUser, canStartActAs = false) {
    const store = createStore();
    store.set(currentUserAtom, account);
    store.set(actAsCanStartAtom, canStartActAs);
    render(
        <Provider store={store}>
            <AccountHubPage />
        </Provider>,
    );
}

beforeEach(() => logout.mutate.mockReset());
afterEach(cleanup);

describe("AC52: Akun page of the employee shell", () => {
    it("shows Buka Backoffice for an account with a backoffice destination", () => {
        renderHub(user({ permissions: [PERMISSIONS.employee.read] }));
        expect(screen.getByRole("link", { name: "Buka Backoffice" }).getAttribute("href")).toBe("/");
    });

    it("shows Buka Backoffice for an account that can start act-as", () => {
        renderHub(user(), true);
        expect(screen.getByRole("link", { name: "Buka Backoffice" })).toBeTruthy();
    });

    it("an employee-only account sees no Buka Backoffice", () => {
        renderHub(user());
        expect(screen.queryByRole("link", { name: "Buka Backoffice" })).toBeNull();
    });

    it("links to Alamat and Ubah Password in the employee shell", () => {
        renderHub(user());
        expect(screen.getByRole("link", { name: "Alamat" }).getAttribute("href")).toBe("/me/address");
        expect(screen.getByRole("link", { name: "Ubah Password" }).getAttribute("href")).toBe("/me/change-password");
    });

    // The privacy notice is an item under Akun (ADR 0039 §9); `privacy-notice` T40 added the row with its own route.
    it("has the Pemberitahuan Privasi row with its own route", () => {
        renderHub(user());
        expect(screen.getByRole("link", { name: "Pemberitahuan Privasi" }).getAttribute("href")).toBe("/me/privacy-notice");
    });

    it("Keluar signs the account out", () => {
        renderHub(user());
        fireEvent.click(screen.getByRole("button", { name: "Keluar" }));
        expect(logout.mutate).toHaveBeenCalledOnce();
    });

    it("renders the profile components on the same page (one component set, BR30)", () => {
        renderHub(user());
        expect(screen.getByText("Profil")).toBeTruthy();
    });
});
