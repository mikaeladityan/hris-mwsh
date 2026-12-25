/** @vitest-environment jsdom */
// T40: the employee object page `/employee/$id` (employee/ui.md; E-AC10, E-AC33, E-AC9 display, BR14). The real page,
// tabs, edit panel, and status history; fakes only for the read hooks, the service call, and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { Component, createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { actAsSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO, ResponseEmployeeStatusHistoryDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom, notificationAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    update: vi.fn(),
    refetchDetail: vi.fn(),
    refetchHistory: vi.fn(),
    loadState: vi.fn(),
    issue: vi.fn(),
    voidLink: vi.fn(),
    detail: { data: undefined as unknown, isLoading: false, isError: false, error: null as unknown },
    history: { data: undefined as unknown, isLoading: false, isError: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/employee.service", () => ({ update: mocks.update }));
vi.mock("@/features/employee/use.employee", () => ({
    useEmployeeDetail: () => ({ ...mocks.detail, refetch: mocks.refetchDetail }),
    useEmployeeStatusHistory: () => ({ ...mocks.history, refetch: mocks.refetchHistory }),
    useAccountLinkStateLoader: () => mocks.loadState,
    useActionAccountLinkIssue: () => ({ mutateAsync: mocks.issue }),
    useActionAccountLinkVoid: () => ({ mutateAsync: mocks.voidLink }),
}));

// The tab has its own tests (`test/organization/assignment.test.tsx`); here only the mount and its props count.
vi.mock("@/features/organization/components/assignment-tab", () => ({
    AssignmentTab: ({ employeeId, asOf }: { employeeId: string; asOf?: string }) =>
        createElement("div", { "data-testid": "assignment-tab" }, `${employeeId}|${asOf ?? ""}`),
}));
vi.mock("@/features/organization/components/contract-tab", () => ({
    ContractTab: ({ employeeId }: { employeeId: string }) => createElement("div", { "data-testid": "contract-tab" }, employeeId),
}));

import { EmployeeDetail } from "@/features/employee/components/employee-detail";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const EMPLOYEE = {
    id: "emp-1",
    employee_number: "MDL202612220042",
    company: { id: "co-1", name: "PT Maju" },
    status: "ACTIVE",
    full_name: "Budi Santoso",
    preferred_name: "Budi",
    birth_date: "1990-05-17",
    gender: "MALE",
    phone: "08123456789",
    personal_email: null,
    join_date: "2026-01-05",
    account: { id: "acc-1", email: "budi@example.test", status: "ACTIVE" },
    primary_assignment: null,
    created_at: "2026-01-05T01:00:00.000Z",
    updated_at: "2026-01-05T01:00:00.000Z",
} as unknown as ResponseEmployeeDTO;

const HISTORY = {
    items: [
        {
            id: "h-2",
            from_status: "ACTIVE",
            to_status: "SUSPENDED",
            reason: { id: "r-2", name: "Pelanggaran disiplin" },
            note: "Surat peringatan 2",
            actor_name: "Rina HR",
            created_at: "2026-06-01T03:00:00.000Z",
        },
        {
            id: "h-1",
            from_status: "PRE_ONBOARDING",
            to_status: "ACTIVE",
            reason: { id: "r-1", name: "Mulai bekerja" },
            note: null,
            actor_name: "Sistem",
            created_at: "2026-01-05T01:00:00.000Z",
        },
    ],
} as unknown as ResponseEmployeeStatusHistoryDTO;

class Boundary extends Component<{ children: ReactNode }, { caught: unknown }> {
    state = { caught: null as unknown };
    static getDerivedStateFromError(caught: unknown) {
        return { caught };
    }
    render() {
        return this.state.caught ? <p data-testid="caught">{JSON.stringify(this.state.caught)}</p> : this.props.children;
    }
}

let store = createStore();
function renderPage(options: { permissions?: string[]; tab?: "ringkasan" | "penempatan" | "kontrak" | "riwayat"; asOf?: string; actAs?: boolean; accountCreated?: boolean } = {}) {
    const onTabChange = vi.fn();
    store = createStore();
    // reason: the act-as session shape is not under test; only its presence counts (AA-BR10).
    if (options.actAs) store.set(actAsSessionAtom, { id: "s-1" } as never);
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions: options.permissions ?? [PERMISSIONS.employee.read, PERMISSIONS.employee.manage],
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <Boundary>
                    <EmployeeDetail id="emp-1" tab={options.tab} asOf={options.asOf} accountCreated={options.accountCreated} onTabChange={onTabChange} />
                </Boundary>
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { onTabChange };
}

beforeEach(() => {
    Object.assign(mocks.detail, { data: EMPLOYEE, isLoading: false, isError: false, error: null });
    Object.assign(mocks.history, { data: HISTORY, isLoading: false, isError: false });
    mocks.update.mockResolvedValue(EMPLOYEE);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("header and Ringkasan (E-AC1, E-AC24)", () => {
    it("shows one h1 with the number and name, the status, the company, and a back link", () => {
        renderPage();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["MDL202612220042 · Budi Santoso"]);
        // "Aktif" is also the account status in the key facts, so look inside the title row.
        expect(within(screen.getByRole("heading", { level: 1 }).parentElement!).getByText("Aktif")).toBeTruthy();
        expect(screen.getAllByText("PT Maju").length).toBeGreaterThan(0);
        expect(screen.getByRole("link", { name: /Daftar Karyawan/ }).getAttribute("href")).toBe("/employee");
    });

    it("shows the personal data and the account in Ringkasan, and a dash for a missing value", () => {
        renderPage();
        const personal = screen.getByRole("region", { name: "Data Pribadi" });
        expect(within(personal).getByText("Budi Santoso")).toBeTruthy();
        expect(within(personal).getByText("Laki-laki")).toBeTruthy();
        expect(within(personal).getByText("08123456789")).toBeTruthy();
        // r2 adds more personal fields (T46), so several missing values show a dash now.
        expect(within(personal).getAllByText("—").length).toBeGreaterThan(0);
        const account = screen.getByRole("region", { name: "Akun" });
        expect(within(account).getByText("budi@example.test")).toBeTruthy();
    });

    it("mounts the Kontrak tab for the employee of the page (T43)", () => {
        renderPage({ tab: "kontrak" });
        expect(screen.getByTestId("contract-tab").textContent).toBe("emp-1");
        expect(screen.queryByRole("region", { name: "Data Pribadi" })).toBeNull();
    });

    it("falls back to Ringkasan for a tab value that is unknown", () => {
        renderPage({ tab: "lain" as never });
        expect(screen.getByRole("region", { name: "Data Pribadi" })).toBeTruthy();
    });

    it("mounts the Penempatan tab with the as_of filter of the URL (T42)", () => {
        renderPage({ tab: "penempatan", asOf: "2026-03-01" });
        expect(screen.getByTestId("assignment-tab").textContent).toBe("emp-1|2026-03-01");
        expect(screen.queryByRole("region", { name: "Data Pribadi" })).toBeNull();
    });

    it("asks the page to switch to the Penempatan tab", () => {
        const { onTabChange } = renderPage();
        fireEvent.mouseDown(screen.getByRole("tab", { name: "Penempatan" }), { button: 0 });
        expect(onTabChange).toHaveBeenCalledWith("penempatan");
    });
});

describe("Ubah Data permission and final states (E-AC10, BR7, BR21)", () => {
    it("shows Ubah Data for an active employee and employee:manage", () => {
        renderPage();
        expect(screen.getByRole("button", { name: "Ubah Data" })).toBeTruthy();
    });

    it("hides Ubah Data without employee:manage", () => {
        renderPage({ permissions: [PERMISSIONS.employee.read] });
        expect(screen.queryByRole("button", { name: "Ubah Data" })).toBeNull();
    });

    it.each(["INACTIVE", "CANCELLED"])("hides Ubah Data for the final state %s (E-AC10)", (status) => {
        mocks.detail.data = { ...EMPLOYEE, status };
        renderPage();
        expect(screen.queryByRole("button", { name: "Ubah Data" })).toBeNull();
        expect(screen.getByRole("region", { name: "Data Pribadi" })).toBeTruthy();
    });
});

describe("edit panel (E-AC33, E-AC3)", () => {
    it("opens with the stored values and keeps Simpan disabled until a field changes", () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Ubah Data" }));
        const panel = screen.getByRole("dialog");
        expect((within(panel).getByLabelText(/Nama Lengkap/) as HTMLInputElement).value).toBe("Budi Santoso");
        expect((within(panel).getByLabelText(/Nama Panggilan/) as HTMLInputElement).value).toBe("Budi");
        expect((within(panel).getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("sends only the changed preferred name and closes the panel (E-AC33)", async () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Ubah Data" }));
        const panel = screen.getByRole("dialog");
        fireEvent.change(within(panel).getByLabelText(/Nama Panggilan/), { target: { value: "Bud" } });
        fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
        expect(mocks.update).toHaveBeenCalledWith("emp-1", { preferred_name: "Bud" });
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("shows a 422 detail on the named field and keeps the panel open", async () => {
        mocks.update.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "phone", message: "Nomor telepon tidak valid" }] }),
        );
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Ubah Data" }));
        const panel = screen.getByRole("dialog");
        fireEvent.change(within(panel).getByLabelText(/Telepon/), { target: { value: "123" } });
        fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));

        expect(await within(panel).findByText("Nomor telepon tidak valid")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("shows a 422 rule answer without details as one message and keeps the panel open (DS-M)", async () => {
        mocks.update.mockRejectedValue(new ApiClientError(422, "Karyawan sudah final", { code: "EMPLOYEE_FINAL", message: "Karyawan sudah final" }));
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Ubah Data" }));
        const panel = screen.getByRole("dialog");
        fireEvent.change(within(panel).getByLabelText(/Telepon/), { target: { value: "123" } });
        fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Karyawan sudah final"));
        // One channel: the toast. No field error and no form message in the panel.
        expect(within(panel).queryAllByRole("alert")).toHaveLength(0);
        expect(panel.querySelector('[aria-invalid="true"]')).toBeNull();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("closes without a request on Batal", () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Ubah Data" }));
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batal" }));
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(mocks.update).not.toHaveBeenCalled();
    });
});

describe("tab Riwayat Status (E-AC9 display)", () => {
    it("asks the page to switch the tab through the URL state", () => {
        const { onTabChange } = renderPage();
        // Radix tab triggers activate on mouse down.
        fireEvent.mouseDown(screen.getByRole("tab", { name: "Riwayat Status" }), { button: 0 });
        expect(onTabChange).toHaveBeenCalledWith("riwayat");
    });

    it("shows each change with the states, reason, note, actor, and a dash for no note", () => {
        renderPage({ tab: "riwayat" });
        const rows = screen.getAllByRole("row").slice(1);
        expect(rows).toHaveLength(2);
        expect(within(rows[0]!).getByText("Ditangguhkan")).toBeTruthy();
        expect(within(rows[0]!).getByText("Pelanggaran disiplin")).toBeTruthy();
        expect(within(rows[0]!).getByText("Surat peringatan 2")).toBeTruthy();
        expect(within(rows[0]!).getByText("Rina HR")).toBeTruthy();
        expect(within(rows[1]!).getByText("Sistem")).toBeTruthy();
        expect(within(rows[1]!).getByText("—")).toBeTruthy();
        expect(screen.queryByRole("region", { name: "Data Pribadi" })).toBeNull();
    });

    it("shows its own empty text", () => {
        mocks.history.data = { items: [] };
        renderPage({ tab: "riwayat" });
        expect(screen.getByText("Belum ada riwayat status.")).toBeTruthy();
    });

    it("shows the load error with Coba Lagi", () => {
        Object.assign(mocks.history, { data: undefined, isError: true });
        renderPage({ tab: "riwayat" });
        expect(screen.getByText("Gagal memuat data riwayat status. Silakan coba lagi.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.refetchHistory).toHaveBeenCalledTimes(1);
    });
});

describe("group Akun: password deadline (T30; BR37, BR39; AC76, AC77, AC79, AC80 UI)", () => {
    const withAccount = (account: Record<string, unknown>, status = "ACTIVE") => {
        mocks.detail.data = { ...EMPLOYEE, status, account: { ...(EMPLOYEE as unknown as { account: object }).account, ...account } };
    };

    it("AC77 UI: shows the due date of an ACTIVE account", () => {
        withAccount({ password_change_due_at: "2027-01-15" });
        renderPage();
        const account = screen.getByRole("region", { name: "Akun" });
        expect(within(account).getByText("Batas Ganti Kata Sandi")).toBeTruthy();
        expect(within(account).getByText(/15\/01\/2027/)).toBeTruthy();
    });

    it("AC77 UI: shows a dash when no period runs or the account is not ACTIVE", () => {
        withAccount({ password_change_due_at: null });
        renderPage();
        const dueFact = within(screen.getByRole("region", { name: "Akun" })).getByText("Batas Ganti Kata Sandi").parentElement!;
        expect(within(dueFact).getByText("—")).toBeTruthy();
        cleanup();
        withAccount({ status: "SUSPENDED", password_change_due_at: "2027-01-15" });
        renderPage();
        const suspendedFact = within(screen.getByRole("region", { name: "Akun" })).getByText("Batas Ganti Kata Sandi").parentElement!;
        expect(within(suspendedFact).getByText("—")).toBeTruthy();
    });

    it("AC79 UI: a locked account shows the warning Alert and the button Aktifkan Kembali Akun in the group Akun", () => {
        withAccount({ status: "SUSPENDED", locked_for_default_password: true });
        renderPage();
        expect(screen.getByRole("alert").textContent).toContain("Akun login dinonaktifkan karena kata sandi tidak diatur dalam batas waktu.");
        const account = screen.getByRole("region", { name: "Akun" });
        expect(within(account).getByRole("button", { name: "Aktifkan Kembali Akun" })).toBeTruthy();
    });

    it("AC80 UI: a SUSPENDED employee with a locked account shows the Alert but no button", () => {
        withAccount({ status: "SUSPENDED", locked_for_default_password: true }, "SUSPENDED");
        renderPage();
        expect(screen.getByRole("alert")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
    });

    it("shows no Alert and no button for an account that is not locked", () => {
        renderPage();
        expect(screen.queryByRole("alert")).toBeNull();
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
    });
});

describe("group Akun: account link (AA-AC28, AA-AC36, EA-AC1)", () => {
    const withAccount = (account: Record<string, unknown>, status = "ACTIVE") => {
        mocks.detail.data = { ...EMPLOYEE, status, account: { ...(EMPLOYEE as unknown as { account: object }).account, ...account } };
    };
    const MANAGE = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage];
    const accountGroup = () => screen.getByRole("region", { name: "Akun" });
    const ISSUED = { link: "https://hris.test/aktivasi#t=abc", purpose: "ACTIVATE", expires_at: "2026-12-31T03:00:00.000Z", whatsapp_number: null };

    it("AA-AC28: the state line shows the four states, and a second line for an activated account with a live reset link", () => {
        const cases: [Record<string, unknown>, string[]][] = [
            [{ activated_at: null, link_state: "NONE" }, ["Belum diaktivasi"]],
            [{ activated_at: null, link_state: "LIVE", link_expires_at: "2026-12-31T03:00:00.000Z" }, ["Tautan berlaku sampai 31 Desember 2026"]],
            [{ activated_at: null, link_state: "EXPIRED" }, ["Tautan kedaluwarsa"]],
            [{ activated_at: "2026-01-05T03:00:00.000Z", link_state: "NONE" }, ["Aktif sejak 5 Januari 2026"]],
            [
                { activated_at: "2026-01-05T03:00:00.000Z", link_state: "LIVE", link_expires_at: "2026-12-31T03:00:00.000Z" },
                ["Aktif sejak 5 Januari 2026", "Tautan berlaku sampai 31 Desember 2026"],
            ],
        ];
        for (const [account, lines] of cases) {
            withAccount(account);
            renderPage();
            const fact = within(accountGroup()).getByText("Status Akun").parentElement!;
            for (const line of lines) expect(within(fact).getByText(line)).toBeTruthy();
            cleanup();
        }
    });

    it("renames the old account status to Akses Akun in the header and in the group (DS-W07)", () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        renderPage();
        expect(screen.getAllByText("Akses Akun")).toHaveLength(2);
        expect(screen.getAllByText("Status Akun")).toHaveLength(1);
    });

    it("EA-AC1: after a create the page shows the information Alert for an unactivated account; an activated one does not", () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        renderPage({ accountCreated: true });
        expect(screen.getByText("Akun belum bisa dipakai masuk. Buat tautan aktivasi dan kirim ke karyawan.")).toBeTruthy();
        cleanup();
        withAccount({ activated_at: "2026-01-05T03:00:00.000Z", link_state: "NONE" });
        renderPage({ accountCreated: true });
        expect(screen.queryByText(/Akun belum bisa dipakai masuk/)).toBeNull();
    });

    it("EA-AC1: opening the same detail from the list shows no Alert; the state line covers the later visit", () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        renderPage();
        expect(screen.queryByText(/Akun belum bisa dipakai masuk/)).toBeNull();
        expect(within(accountGroup()).getByText("Belum diaktivasi")).toBeTruthy();
    });

    it("shows Buat Tautan for employee:manage and no Batalkan Tautan while no link is live", () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        renderPage();
        expect(within(accountGroup()).getByRole("button", { name: "Buat Tautan" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Batalkan Tautan" })).toBeNull();
    });

    it("shows Batalkan Tautan only while a link is live", () => {
        withAccount({ activated_at: null, link_state: "LIVE", link_id: "l-1", link_expires_at: "2026-12-31T03:00:00.000Z" });
        renderPage();
        expect(within(accountGroup()).getByRole("button", { name: "Batalkan Tautan" })).toBeTruthy();
    });

    it("hides both buttons without employee:manage", () => {
        withAccount({ activated_at: null, link_state: "LIVE", link_id: "l-1", link_expires_at: "2026-12-31T03:00:00.000Z" });
        renderPage({ permissions: [PERMISSIONS.employee.read] });
        expect(screen.queryByRole("button", { name: "Buat Tautan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Batalkan Tautan" })).toBeNull();
    });

    it("hides both buttons for the own employee", () => {
        withAccount({ id: "me", activated_at: null, link_state: "LIVE", link_id: "l-1", link_expires_at: "2026-12-31T03:00:00.000Z" });
        renderPage();
        expect(screen.queryByRole("button", { name: "Buat Tautan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Batalkan Tautan" })).toBeNull();
    });

    it("hides Buat Tautan for a final employee", () => {
        for (const status of ["INACTIVE", "CANCELLED"]) {
            withAccount({ activated_at: null, link_state: "NONE" }, status);
            renderPage();
            expect(screen.queryByRole("button", { name: "Buat Tautan" })).toBeNull();
            cleanup();
        }
    });

    it("hides Buat Tautan for a suspended account", () => {
        withAccount({ status: "SUSPENDED", activated_at: null, link_state: "NONE" });
        renderPage();
        expect(screen.queryByRole("button", { name: "Buat Tautan" })).toBeNull();
    });

    it("hides both buttons in an act-as session (AA-BR10)", () => {
        withAccount({ activated_at: null, link_state: "LIVE", link_id: "l-1", link_expires_at: "2026-12-31T03:00:00.000Z" });
        renderPage({ actAs: true });
        expect(screen.queryByRole("button", { name: "Buat Tautan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Batalkan Tautan" })).toBeNull();
    });

    it("AA-AC3: with no live link the click reads the state, makes the link without a replace id, and shows it once", async () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        mocks.loadState.mockResolvedValue({ link_state: "NONE", link_id: null, link_expires_at: null });
        mocks.issue.mockResolvedValue(ISSUED);
        renderPage({ permissions: MANAGE });
        fireEvent.click(within(accountGroup()).getByRole("button", { name: "Buat Tautan" }));
        const dialog = await screen.findByRole("dialog", { name: "Tautan Aktivasi" });
        expect(mocks.issue.mock.calls).toEqual([[{}]]);
        expect((within(dialog).getByLabelText("Tautan") as HTMLInputElement).value).toBe(ISSUED.link);
        expect(dialog.textContent).toContain("MDL202612220042 · Budi Santoso");
    });

    it("AA-AC36: a live link shows the confirm with its expiry, and only the confirm sends replace_link_id", async () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        mocks.loadState.mockResolvedValue({ link_state: "LIVE", link_id: "l-9", link_expires_at: "2026-12-31T03:00:00.000Z" });
        mocks.issue.mockResolvedValue(ISSUED);
        renderPage({ permissions: MANAGE });
        fireEvent.click(within(accountGroup()).getByRole("button", { name: "Buat Tautan" }));
        const confirm = await screen.findByRole("dialog", { name: "Buat tautan baru?" });
        expect(confirm.textContent).toContain("berlaku sampai 31 Desember 2026");
        expect(mocks.issue).not.toHaveBeenCalled();
        fireEvent.click(within(confirm).getByRole("button", { name: "Buat Tautan Baru" }));
        await waitFor(() => expect(mocks.issue.mock.calls).toEqual([[{ replace_link_id: "l-9" }]]));
    });

    it("AA-AC36: Batal on the confirm sends nothing", async () => {
        withAccount({ activated_at: null, link_state: "NONE" });
        mocks.loadState.mockResolvedValue({ link_state: "LIVE", link_id: "l-9", link_expires_at: "2026-12-31T03:00:00.000Z" });
        renderPage({ permissions: MANAGE });
        fireEvent.click(within(accountGroup()).getByRole("button", { name: "Buat Tautan" }));
        fireEvent.click(within(await screen.findByRole("dialog", { name: "Buat tautan baru?" })).getByRole("button", { name: "Batal" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        expect(mocks.issue).not.toHaveBeenCalled();
    });

    it("AA-AC8: Batalkan Tautan reads the state and voids the link id that the confirm showed", async () => {
        withAccount({ activated_at: null, link_state: "LIVE", link_id: "l-1", link_expires_at: "2026-12-31T03:00:00.000Z" });
        mocks.loadState.mockResolvedValue({ link_state: "LIVE", link_id: "l-2", link_expires_at: "2026-12-31T03:00:00.000Z" });
        mocks.voidLink.mockResolvedValue({ success: true });
        renderPage({ permissions: MANAGE });
        fireEvent.click(within(accountGroup()).getByRole("button", { name: "Batalkan Tautan" }));
        const confirm = await screen.findByRole("dialog", { name: "Batalkan tautan?" });
        // Opening the confirm sends nothing: only the click on the confirm voids.
        expect(mocks.voidLink).not.toHaveBeenCalled();
        fireEvent.click(within(confirm).getByRole("button", { name: "Batalkan Tautan" }));
        await waitFor(() => expect(mocks.voidLink.mock.calls).toEqual([[{ link_id: "l-2" }]]));
        expect(store.get(notificationAtom)).toMatchObject({ message: "Tautan dibatalkan" });
    });

    it("AA-AC8: when the read finds no live link the void sends nothing and the page reports the changed state", async () => {
        withAccount({ activated_at: null, link_state: "LIVE", link_id: "l-1", link_expires_at: "2026-12-31T03:00:00.000Z" });
        mocks.loadState.mockResolvedValue({ link_state: "NONE", link_id: null, link_expires_at: null });
        renderPage({ permissions: MANAGE });
        fireEvent.click(within(accountGroup()).getByRole("button", { name: "Batalkan Tautan" }));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Tautan sudah berubah. Periksa status terbaru." }));
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(mocks.voidLink).not.toHaveBeenCalled();
    });
});

describe("states (BR14)", () => {
    it("hands a 404 to the standard not-found page", () => {
        Object.assign(mocks.detail, { data: undefined, isError: true, error: new ApiClientError(404, "Karyawan tidak ditemukan", { code: "NOT_FOUND" }) });
        renderPage();
        expect(screen.getByTestId("caught").textContent).toContain("isNotFound");
    });

    it("shows a retry state for another load failure", () => {
        Object.assign(mocks.detail, { data: undefined, isError: true, error: new ApiClientError(500, "Gagal", { code: "INTERNAL_SERVER_ERROR" }) });
        renderPage();
        expect(screen.getByText("Gagal memuat data karyawan. Silakan coba lagi.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.refetchDetail).toHaveBeenCalledTimes(1);
    });
});
