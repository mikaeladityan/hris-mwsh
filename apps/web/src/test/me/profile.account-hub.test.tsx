// @vitest-environment jsdom
// T27, AC52 (BR28): the "Akun" page of the employee shell. "Buka Backoffice" shows only for an account with a backoffice destination.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import type { AnchorHTMLAttributes } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AccountHubPage } from "@/features/me/components/account-hub";
import type { AuthUser } from "@/features/auth/auth.schema";
import { actAsCanStartAtom, beginActAsAtom, currentUserAtom } from "@/features/auth/auth.store";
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
const me = vi.hoisted(() => ({ data: undefined as unknown }));
vi.mock("@/features/me/use.me", () => ({ useMe: () => ({ data: me.data }) }));
vi.mock("@/components/employee-shell/use-pwa-install", () => ({ usePwaInstall: () => ({ mode: "prompt", install: vi.fn(), close: vi.fn() }) }));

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

function renderHub(account: AuthUser, canStartActAs = false, isActAs = false) {
    const store = createStore();
    store.set(currentUserAtom, account);
    store.set(actAsCanStartAtom, canStartActAs);
    if (isActAs)
        store.set(beginActAsAtom, {
            user: account,
            session: { target: { id: account.id, email: "t@example.test", name: "T" }, started_at: "2026-12-23T09:00:00.000Z", expires_at: "2026-12-23T10:00:00.000Z" },
        });
    return render(
        <Provider store={store}>
            <AccountHubPage />
        </Provider>,
    );
}

beforeEach(() => {
    logout.mutate.mockReset();
    me.data = undefined;
});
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

});

describe("AC162: Akun is a menu", () => {
    it("shows the name, the position, the email, and the initials without a photo", () => {
        renderHub(user({ profile: { first_name: "Ratna", last_name: "Wulandari", photo: null }, position: { name: "Staf Gudang", slug: "staf" } }));
        expect(screen.getByRole("heading", { name: "Ratna Wulandari" })).toBeTruthy();
        expect(screen.getByText("Staf Gudang")).toBeTruthy();
        expect(screen.getByText("u1@example.com")).toBeTruthy();
        expect(screen.getByText("RW")).toBeTruthy();
    });

    it("takes the name from the profile read, so an edit shows at once", () => {
        me.data = { account: { email: "u1@example.com" }, profile: { first_name: "Ratih", last_name: null, photo: null } };
        renderHub(user());
        expect(screen.getByRole("heading", { name: "Ratih" })).toBeTruthy();
    });

    it("lists the rows of the two groups in order, and holds no form", () => {
        const { container } = renderHub(user());
        const rows = (name: string) => [...screen.getByRole("region", { name }).querySelectorAll("a, button")].map((row) => row.textContent);
        expect(rows("Data Saya")).toEqual(["Profil Saya", "Alamat", "Tanda Tangan"]);
        expect(rows("Pengaturan")).toEqual(["Ubah Password", "Perangkat Aktif", "Pemberitahuan Privasi", "Pasang Aplikasi"]);
        expect(container.querySelector("form, input")).toBeNull();
    });

    it("links to the new pages", () => {
        renderHub(user());
        expect(screen.getByRole("link", { name: "Profil Saya" }).getAttribute("href")).toBe("/me/profile");
        expect(screen.getByRole("link", { name: "Tanda Tangan" }).getAttribute("href")).toBe("/me/signature");
        expect(screen.getByRole("link", { name: "Perangkat Aktif" }).getAttribute("href")).toBe("/me/devices");
    });

    it("hides Perangkat Aktif during an act-as session: the API refuses that read", () => {
        renderHub(user(), false, true);
        expect(screen.queryByRole("link", { name: "Perangkat Aktif" })).toBeNull();
        expect(screen.getByRole("link", { name: "Ubah Password" })).toBeTruthy();
    });
});
