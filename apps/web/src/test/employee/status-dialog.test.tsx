/** @vitest-environment jsdom */
// T41: the change state dialog and the Ubah Status button (employee/ui.md; E-AC7, E-AC9, E-AC27, E-AC35).
// The real dialog and object page; fakes only for the read hooks, the service call, the lookups, and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const REASON_OK = "88888888-8888-4888-8888-888888888888";
const REASON_OFF = "99999999-9999-4999-8999-999999999999";

const mocks = vi.hoisted(() => ({
    changeStatus: vi.fn(),
    detail: { data: undefined as unknown, isLoading: false, isError: false, error: null as unknown },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/employee.service", () => ({ changeStatus: mocks.changeStatus, update: vi.fn() }));
vi.mock("@/features/employee/use.employee", () => ({
    useEmployeeDetail: () => ({ ...mocks.detail, refetch: vi.fn() }),
    useEmployeeStatusHistory: () => ({ data: { items: [] }, isLoading: false, isError: false, refetch: vi.fn() }),
    // The group Akun mounts the link buttons (T26); this file does not click them.
    useAccountLinkStateLoader: () => vi.fn(),
    useActionAccountLinkIssue: () => ({ mutateAsync: vi.fn() }),
    useActionAccountLinkVoid: () => ({ mutateAsync: vi.fn() }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupReferenceItems: () => ({
        data: {
            pages: [
                {
                    items: [
                        { id: REASON_OK, name: "Pelanggaran disiplin", code: "DISC", active: true },
                        { id: REASON_OFF, name: "Alasan lama", code: "OLD", active: false },
                    ],
                },
            ],
        },
        isLoading: false,
    }),
}));

import { EmployeeDetail } from "@/features/employee/components/employee-detail";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const employee = (patch: Record<string, unknown> = {}) =>
    ({
        id: "emp-1",
        employee_number: "MDL202612220042",
        company: { id: "co-1", name: "PT Maju" },
        status: "ACTIVE",
        full_name: "Budi Santoso",
        preferred_name: null,
        birth_date: null,
        gender: null,
        phone: null,
        personal_email: null,
        join_date: "2026-01-05",
        account: { id: "acc-1", email: "budi@example.test", status: "ACTIVE" },
        primary_assignment: null,
        created_at: "2026-01-05T01:00:00.000Z",
        updated_at: "2026-01-05T01:00:00.000Z",
        ...patch,
    }) as unknown as ResponseEmployeeDTO;

const OWNER_PERMS = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage, PERMISSIONS.employee.statusChange];

let store = createStore();
function renderPage(permissions: string[] = OWNER_PERMS, accountId = "me") {
    store = createStore();
    store.set(currentUserAtom, {
        id: accountId,
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <EmployeeDetail id="emp-1" onTabChange={vi.fn()} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const openDialog = () => {
    fireEvent.click(screen.getByRole("button", { name: "Ubah Status" }));
    return screen.getByRole("dialog");
};
const optionsOf = (label: RegExp) => {
    fireEvent.click(screen.getByRole("combobox", { name: label }));
    return Array.from(document.querySelectorAll("[cmdk-item] span.font-medium")).map((node) => node.textContent);
};
const pick = (label: RegExp, option: string) => {
    fireEvent.click(screen.getByRole("combobox", { name: label }));
    fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
};

beforeEach(() => {
    Object.assign(mocks.detail, { data: employee(), isLoading: false, isError: false, error: null });
    mocks.changeStatus.mockResolvedValue(employee({ status: "SUSPENDED" }));
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("who sees Ubah Status (E-AC35, E-AC27, BR7)", () => {
    it("shows it for employee:status:change on a live employee of another account", () => {
        renderPage();
        expect(screen.getByRole("button", { name: "Ubah Status" })).toBeTruthy();
    });

    it("is a secondary (outline) button: the tab action is the one primary of the page (DS-B01)", () => {
        renderPage();
        const button = screen.getByRole("button", { name: "Ubah Status" });
        expect(button.className).toContain("bg-background");
        expect(button.className).not.toContain("bg-primary");
    });

    it("hides it for employee:manage without employee:status:change (E-AC35)", () => {
        renderPage([PERMISSIONS.employee.read, PERMISSIONS.employee.manage]);
        expect(screen.queryByRole("button", { name: "Ubah Status" })).toBeNull();
        expect(screen.getByRole("button", { name: "Ubah Data" })).toBeTruthy();
    });

    it("hides it for the own employee (E-AC27 UI side)", () => {
        renderPage(OWNER_PERMS, "acc-1");
        expect(screen.queryByRole("button", { name: "Ubah Status" })).toBeNull();
    });

    it.each(["INACTIVE", "CANCELLED"])("hides it for the final state %s", (status) => {
        mocks.detail.data = employee({ status });
        renderPage();
        expect(screen.queryByRole("button", { name: "Ubah Status" })).toBeNull();
    });
});

describe("the dialog lists only the allowed next states (E-AC7, BR5)", () => {
    it.each([
        ["ACTIVE", ["Ditangguhkan", "Offboarding"]],
        ["SUSPENDED", ["Aktif", "Offboarding"]],
        ["OFFBOARDING", ["Nonaktif"]],
        ["PRE_ONBOARDING", ["Aktif", "Dibatalkan"]],
        ["DRAFT", ["Pra-Onboarding", "Dibatalkan"]],
    ])("from %s", (status, expected) => {
        mocks.detail.data = employee({ status });
        renderPage();
        openDialog();
        expect(optionsOf(/Status Baru/)).toEqual(expected);
    });

    it("offers only active reasons", () => {
        renderPage();
        openDialog();
        expect(optionsOf(/Alasan/)).toEqual(["Pelanggaran disiplin"]);
    });
});

describe("a state change (E-AC9, BR6, BR12)", () => {
    it("needs a state and a reason before it sends", async () => {
        renderPage();
        const dialog = openDialog();
        fireEvent.click(within(dialog).getByRole("button", { name: "Ubah Status" }));
        await waitFor(() => expect(within(dialog).getAllByRole("alert").length).toBeGreaterThan(0));
        expect(mocks.changeStatus).not.toHaveBeenCalled();
    });

    it("sends the state, the reason, and the note, then closes", async () => {
        renderPage();
        const dialog = openDialog();
        pick(/Status Baru/, "Ditangguhkan");
        pick(/Alasan/, "Pelanggaran disiplin");
        fireEvent.change(within(dialog).getByLabelText(/Catatan/), { target: { value: "Surat peringatan 2" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Ubah Status" }));

        await waitFor(() => expect(mocks.changeStatus).toHaveBeenCalledTimes(1));
        expect(mocks.changeStatus).toHaveBeenCalledWith("emp-1", { to_status: "SUSPENDED", reason_id: REASON_OK, note: "Surat peringatan 2" });
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("sends a null note when the note stays empty", async () => {
        renderPage();
        const dialog = openDialog();
        pick(/Status Baru/, "Offboarding");
        pick(/Alasan/, "Pelanggaran disiplin");
        fireEvent.click(within(dialog).getByRole("button", { name: "Ubah Status" }));
        await waitFor(() => expect(mocks.changeStatus).toHaveBeenCalledWith("emp-1", { to_status: "OFFBOARDING", reason_id: REASON_OK, note: null }));
    });

    it("warns that the account is deactivated for SUSPENDED, and deleted for CANCELLED", () => {
        mocks.detail.data = employee({ status: "PRE_ONBOARDING" });
        renderPage();
        const dialog = openDialog();
        pick(/Status Baru/, "Aktif");
        expect(within(dialog).queryByText(/Akun login karyawan akan/)).toBeNull();
        pick(/Status Baru/, "Dibatalkan");
        expect(within(dialog).getByText("Akun login karyawan akan dihapus.")).toBeTruthy();
    });

    it("warns that the account is deactivated and the sessions end", () => {
        renderPage();
        const dialog = openDialog();
        pick(/Status Baru/, "Ditangguhkan");
        expect(within(dialog).getByText("Akun login karyawan akan dinonaktifkan dan sesi dicabut.")).toBeTruthy();
    });

    it("shows a 422 detail on the reason field and keeps the dialog open", async () => {
        mocks.changeStatus.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "reason_id", message: "Alasan tidak aktif" }] }),
        );
        renderPage();
        const dialog = openDialog();
        pick(/Status Baru/, "Ditangguhkan");
        pick(/Alasan/, "Pelanggaran disiplin");
        fireEvent.click(within(dialog).getByRole("button", { name: "Ubah Status" }));
        expect(await within(dialog).findByText("Alasan tidak aktif")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("shows a 422 rule answer without details (an invalid transition) as one message and keeps the dialog open (DS-M)", async () => {
        mocks.changeStatus.mockRejectedValue(new ApiClientError(422, "Perpindahan status tidak diizinkan", { code: "INVALID_TRANSITION", message: "Perpindahan status tidak diizinkan" }));
        renderPage();
        const dialog = openDialog();
        pick(/Status Baru/, "Ditangguhkan");
        pick(/Alasan/, "Pelanggaran disiplin");
        fireEvent.click(within(dialog).getByRole("button", { name: "Ubah Status" }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Perpindahan status tidak diizinkan"));
        // One channel: the toast. No field error and no form message in the dialog. The only alert left is the
        // account notice of the chosen state (a warning, not an error).
        expect(within(dialog).queryByText("Perpindahan status tidak diizinkan")).toBeNull();
        expect(within(dialog).getAllByRole("alert").map((alert) => alert.textContent)).toEqual(["Akun login karyawan akan dinonaktifkan dan sesi dicabut."]);
        expect(dialog.querySelector('[aria-invalid="true"]')).toBeNull();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("closes with Batal and sends nothing", () => {
        renderPage();
        const dialog = openDialog();
        fireEvent.click(within(dialog).getByRole("button", { name: "Batal" }));
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(mocks.changeStatus).not.toHaveBeenCalled();
    });
});
