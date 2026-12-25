/** @vitest-environment jsdom */
// T25: the result page of a bulk run (AA-AC20, AA-AC22). It shows live links once, then clears them.
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, StrictMode, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { accountLinkRunAtom } from "@/features/employee/account-link-run";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AccountLinkBulkResult } from "@/lib/account-link";

const mocks = vi.hoisted(() => ({ downloadCsv: vi.fn() }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/lib/csv-file", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/lib/csv-file")>()),
    downloadCsv: mocks.downloadCsv,
}));

import { AccountLinkResult } from "@/features/employee/components/account-link-result";

const RESULT: AccountLinkBulkResult = {
    counts: { selected: 4, created: 1, skipped: 2, failed: 1 },
    items: [
        {
            employee_id: "e1",
            employee_number: "MDL1",
            full_name: "Budi Santoso",
            division_name: "Produksi",
            phone: "0812",
            result: "CREATED",
            skip_reason: null,
            purpose: "ACTIVATE",
            expires_at: "2026-12-31T03:00:00Z",
            whatsapp_number: "628123456",
            link: "https://hris.example/aktivasi#t=abc",
        },
        {
            employee_id: "e2",
            employee_number: "MDL2",
            full_name: "Siti Aminah",
            division_name: null,
            phone: null,
            result: "SKIPPED",
            skip_reason: "OWN_ACCOUNT",
            whatsapp_number: null,
        },
        {
            employee_id: "e3",
            employee_number: "MDL3",
            full_name: "Dewi Lestari",
            division_name: null,
            phone: null,
            result: "SKIPPED",
            skip_reason: "RESIGN_DATE_SET",
            whatsapp_number: null,
        },
        {
            employee_id: "e4",
            employee_number: "MDL4",
            full_name: "Agus Salim",
            division_name: null,
            phone: null,
            result: "FAILED",
            skip_reason: null,
            whatsapp_number: null,
        },
    ],
};

function setup(accountId = "me", withResult = true, strict = false) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions: [],
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    if (withResult) store.set(accountLinkRunAtom, { accountId, result: RESULT });
    const tree = (
        <JotaiProvider store={store}>
            <AccountLinkResult />
        </JotaiProvider>
    );
    const view = render(strict ? <StrictMode>{tree}</StrictMode> : tree);
    return { store, ...view };
}

beforeEach(() => vi.setSystemTime(new Date("2026-12-24T03:05:00Z")));
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    vi.useRealTimers();
});

describe("result page", () => {
    it("shows the summary, each outcome with its reason, and a WhatsApp button for created links only", () => {
        setup();
        expect(screen.getByRole("heading", { level: 1, name: "Hasil Pembuatan Tautan" })).toBeTruthy();
        expect(screen.getByText(/4 karyawan dipilih\. 1 tautan dibuat, 2 dilewati, 1 gagal\./)).toBeTruthy();
        expect(screen.getByText("Tautan dibuat")).toBeTruthy();
        expect(screen.getByText("Dilewati: Akun Anda sendiri")).toBeTruthy();
        expect(screen.getByText("Dilewati: Tanggal keluar terisi")).toBeTruthy();
        expect(screen.getByText("Gagal: coba buat lagi")).toBeTruthy();
        expect(screen.getAllByRole("link", { name: "Kirim lewat WhatsApp" }).length).toBe(1);
        const created = screen.getByRole("row", { name: /MDL1/ });
        expect(within(created).getByRole("link", { name: "Kirim lewat WhatsApp" })).toBeTruthy();
    });

    it("downloads the CSV once, then disables the button but keeps WhatsApp", () => {
        setup();
        fireEvent.click(screen.getByRole("button", { name: "Unduh Daftar Tautan (CSV)" }));
        expect(mocks.downloadCsv).toHaveBeenCalledTimes(1);
        expect(mocks.downloadCsv.mock.calls[0]![0]).toBe("daftar-tautan-20261224-1005.csv");
        const button = screen.getByRole("button", { name: "Daftar sudah diunduh" }) as HTMLButtonElement;
        expect(button.disabled).toBe(true);
        fireEvent.click(button);
        expect(mocks.downloadCsv).toHaveBeenCalledTimes(1);
        expect(screen.getByRole("link", { name: "Kirim lewat WhatsApp" })).toBeTruthy();
    });

    it("clears the result from the atom when the page unmounts", () => {
        const { store, unmount } = setup();
        expect(store.get(accountLinkRunAtom)).not.toBeNull();
        unmount();
        expect(store.get(accountLinkRunAtom)).toBeNull();
    });

    it("still shows the result under StrictMode", () => {
        setup("me", true, true);
        expect(screen.getByText("Tautan dibuat")).toBeTruthy();
    });

    it("shows the empty state with no result (a back-button return)", () => {
        setup("me", false);
        expect(screen.getByText("Hasil tidak tersedia")).toBeTruthy();
        expect(screen.getByText("Daftar tautan tidak dapat dibuka lagi. Buat tautan baru dari Daftar Karyawan.")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Ke Daftar Karyawan" })).toBeTruthy();
    });

    it("ignores a result that another account made", () => {
        setup("someone-else");
        expect(screen.getByText("Hasil tidak tersedia")).toBeTruthy();
        expect(screen.queryByText("Tautan dibuat")).toBeNull();
    });

    // AA-AC22: the identity of the session changes while the page stays mounted (sign-out and sign-in in another tab,
    // an expired session that refreshes as another account, act-as).
    const OTHER = {
        id: "other",
        email: "other@example.test",
        status: "ACTIVE" as const,
        role: "hr",
        permissions: [],
        profile: { first_name: "Other", last_name: null, photo: null },
    };

    it("drops the links when the session identity changes without an unmount", () => {
        const { store } = setup();
        expect(screen.getByRole("link", { name: "Kirim lewat WhatsApp" })).toBeTruthy();
        act(() => store.set(currentUserAtom, OTHER));
        expect(screen.queryByRole("link", { name: "Kirim lewat WhatsApp" })).toBeNull();
        expect(screen.queryByText("Tautan dibuat")).toBeNull();
        expect(screen.getByText("Hasil tidak tersedia")).toBeTruthy();
        expect(store.get(accountLinkRunAtom)).toBeNull();
        // The CSV button is gone with the links.
        expect(screen.queryByRole("button", { name: "Unduh Daftar Tautan (CSV)" })).toBeNull();
    });

    it("drops the links at sign-out", () => {
        const { store } = setup();
        act(() => store.set(currentUserAtom, null));
        expect(screen.queryByRole("link", { name: "Kirim lewat WhatsApp" })).toBeNull();
        expect(store.get(accountLinkRunAtom)).toBeNull();
    });

    it("does not bring the links back when the first account signs in again", () => {
        const { store } = setup();
        act(() => store.set(currentUserAtom, OTHER));
        act(() => store.set(currentUserAtom, { ...OTHER, id: "me" }));
        expect(screen.queryByRole("link", { name: "Kirim lewat WhatsApp" })).toBeNull();
        expect(screen.getByText("Hasil tidak tersedia")).toBeTruthy();
    });
});
