/** @vitest-environment jsdom */
// T27: the /user row actions "Buat Tautan Akun" and "Batalkan Tautan", their flows, the state line, and the create panel
// help text (user/ui.md → UA Elements and UA Permission matrix; UA-AC1, UA-AC2, UA-AC5, UA-AC6, UA-AC8, AA-AC36).
// The real column renderers and flows; fakes only for the feature hooks. A plain table stub renders the rows, because
// the real DataTable virtualizes rows and jsdom cannot measure them.
import { flexRender } from "@tanstack/react-table";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { UserColumns } from "@/features/user/components/table/columns";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import type { PermissionKey } from "@/shared/permissions";
import { errorAtom, notificationAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    loadState: vi.fn(),
    issue: vi.fn(),
    voidLink: vi.fn(),
    detail: { data: undefined as unknown, isError: false },
}));

vi.mock("@/features/user/use.user", () => ({
    useAccountLinkStateLoader: () => mocks.loadState,
    useActionAccountLinkIssue: () => ({ mutateAsync: mocks.issue }),
    useActionAccountLinkVoid: () => ({ mutateAsync: mocks.voidLink }),
    useUserDetail: () => mocks.detail,
}));

import { UserAccessLinkIssue, UserAccessLinkVoid } from "@/features/user/components/dialogs/access-link";
import { UserAccountState } from "@/features/user/components/dialogs/user-account-state";

const ROLE = { id: "99999999-9999-4999-8999-999999999999", slug: "staff", name: "Staff Keuangan", is_system: false };
const SOON = "2026-12-31T03:00:00.000Z";

function user(email: string, extra: Record<string, unknown> = {}): ResponseUserListItemDTO {
    return {
        id: email,
        email,
        status: "ACTIVE",
        is_restricted: false,
        role: ROLE,
        profile: { first_name: email.split("@")[0], last_name: null, photo: null, phone: null, whatsapp: null },
        created_at: "2026-11-17T09:00:00.000Z",
        updated_at: "2026-11-17T09:00:00.000Z",
        can_act_as: false,
        has_act_as_grant: null,
        link_state: "NONE",
        ...extra,
    } as unknown as ResponseUserListItemDTO;
}

const PLAIN = user("sari@example.test");
const LIVE = user("dewi@example.test", { link_state: "LIVE", link_id: "l-1", link_expires_at: SOON });

function renderRows(rows: ResponseUserListItemDTO[], can: PermissionKey[], extra: { currentUserId?: string; isActAs?: boolean } = {}) {
    const columns = UserColumns({ onAction: vi.fn(), can: (permission) => can.includes(permission), isSystem: false, ...extra });
    return render(
        <table>
            <tbody>
                {rows.map((row) => (
                    <tr key={row.id}>
                        {columns.map((column) => (
                            <td key={column.id}>
                                {/* reason: the stub passes only what the column cells read (`row.original`). */}
                                {flexRender(column.cell, { row: { original: row } } as never)}
                            </td>
                        ))}
                    </tr>
                ))}
            </tbody>
        </table>,
    );
}

function openRowMenu(email: string) {
    const rowElement = screen.getByText(email).closest("tr") as HTMLElement;
    fireEvent.pointerDown(within(rowElement).getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false, pointerType: "mouse" });
}
const menuNames = () => screen.getAllByRole("menuitem").map((item) => item.textContent?.trim());

const UPDATE = ["user:read", "user:update"] as PermissionKey[];

beforeEach(() => {
    mocks.detail.data = undefined;
    mocks.detail.isError = false;
});
afterEach(() => {
    cleanup();
    vi.resetAllMocks();
});

describe("row menu (UA-AC5, UA-AC2, UA matrix)", () => {
    it("UA-AC5: user:update shows Buat Tautan Akun and no Reset Password; no Batalkan Tautan without a live link", async () => {
        renderRows([PLAIN], UPDATE);
        openRowMenu("sari@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).toContain("Buat Tautan Akun");
        expect(menuNames()).not.toContain("Reset Password");
        expect(menuNames()).not.toContain("Batalkan Tautan");
    });

    it("UA-AC8: Batalkan Tautan shows only while the row has a live link", async () => {
        renderRows([LIVE], UPDATE);
        openRowMenu("dewi@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).toEqual(expect.arrayContaining(["Buat Tautan Akun", "Batalkan Tautan"]));
    });

    it("hides both actions for the own account", async () => {
        renderRows([PLAIN], UPDATE, { currentUserId: "sari@example.test" });
        openRowMenu("sari@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).not.toContain("Buat Tautan Akun");
        expect(menuNames()).not.toContain("Batalkan Tautan");
    });

    it("hides both actions for an account that an employee owns", async () => {
        renderRows([user("budi@example.test", { employee_id: "emp-1", link_state: "LIVE", link_id: "l-2" })], UPDATE);
        openRowMenu("budi@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).not.toContain("Buat Tautan Akun");
        expect(menuNames()).not.toContain("Batalkan Tautan");
    });

    it("offers no menu at all for a protected target", () => {
        renderRows([user("root@example.test", { is_restricted: true })], UPDATE);
        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });

    it("hides both actions in an act-as session (AA-BR10)", async () => {
        renderRows([LIVE], UPDATE, { isActAs: true });
        openRowMenu("dewi@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).not.toContain("Buat Tautan Akun");
        expect(menuNames()).not.toContain("Batalkan Tautan");
    });

    it("matrix: user:create only and user:read only get no row menu and no link action", () => {
        for (const keys of [["user:read", "user:create"], ["user:read"]] as PermissionKey[][]) {
            renderRows([LIVE], keys);
            expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
            expect(screen.queryByText("Buat Tautan Akun")).toBeNull();
            cleanup();
        }
    });

    it("hides the link actions on a suspended account (the API answers 409)", async () => {
        renderRows([{ ...PLAIN, status: "SUSPENDED" } as ResponseUserListItemDTO], UPDATE);
        openRowMenu("sari@example.test");
        await screen.findByRole("menu");
        expect(screen.queryByRole("menuitem", { name: "Buat Tautan Akun" })).toBeNull();
    });
});

describe("row action flows (UA-AC8, AA-AC36)", () => {
    const ISSUED = { link: "https://hris.test/aktivasi#t=abc", purpose: "RESET", expires_at: SOON, whatsapp_number: null };
    const renderFlow = (node: React.ReactNode) => {
        const store = createStore();
        render(<JotaiProvider store={store}>{node}</JotaiProvider>);
        return store;
    };

    it("loads the detail first, then shows the confirm with link_expires_at when a link is live; only the confirm sends replace_link_id", async () => {
        mocks.loadState.mockResolvedValue({ link_state: "LIVE", link_id: "l-7", link_expires_at: SOON });
        mocks.issue.mockResolvedValue(ISSUED);
        renderFlow(<UserAccessLinkIssue user={PLAIN} onClose={vi.fn()} />);
        const confirm = await screen.findByRole("dialog", { name: "Buat tautan baru?" });
        expect(confirm.textContent).toContain("berlaku sampai 31 Desember 2026");
        expect(mocks.issue).not.toHaveBeenCalled();
        fireEvent.click(within(confirm).getByRole("button", { name: "Buat Tautan Baru" }));
        await waitFor(() => expect(mocks.issue.mock.calls).toEqual([[{ replace_link_id: "l-7" }]]));
        expect(await screen.findByRole("dialog", { name: "Tautan Reset Kata Sandi" })).toBeTruthy();
    });

    it("sends no replace id when no link is live and names the account email in the dialog", async () => {
        mocks.loadState.mockResolvedValue({ link_state: "NONE", link_id: null, link_expires_at: null });
        mocks.issue.mockResolvedValue({ ...ISSUED, purpose: "ACTIVATE" });
        renderFlow(<UserAccessLinkIssue user={PLAIN} onClose={vi.fn()} />);
        const dialog = await screen.findByRole("dialog", { name: "Tautan Aktivasi" });
        expect(mocks.issue.mock.calls).toEqual([[{}]]);
        expect(dialog.textContent).toContain("Akun: sari@example.test");
    });

    it("Batal on the confirm sends nothing and closes", async () => {
        mocks.loadState.mockResolvedValue({ link_state: "LIVE", link_id: "l-7", link_expires_at: SOON });
        const onClose = vi.fn();
        renderFlow(<UserAccessLinkIssue user={PLAIN} onClose={onClose} />);
        fireEvent.click(within(await screen.findByRole("dialog", { name: "Buat tautan baru?" })).getByRole("button", { name: "Batal" }));
        expect(onClose).toHaveBeenCalledTimes(1);
        expect(mocks.issue).not.toHaveBeenCalled();
    });

    it("a failed state read shows a toast message and closes without a request", async () => {
        mocks.loadState.mockRejectedValue(new Error("down"));
        const onClose = vi.fn();
        const store = renderFlow(<UserAccessLinkIssue user={PLAIN} onClose={onClose} />);
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(store.get(errorAtom)).toMatchObject({ message: "Status tautan tidak dapat dimuat. Coba lagi." });
        expect(mocks.issue).not.toHaveBeenCalled();
    });

    it("Batalkan Tautan loads the detail, shows the confirm, and voids the link id that it read", async () => {
        mocks.loadState.mockResolvedValue({ link_state: "LIVE", link_id: "l-8", link_expires_at: SOON });
        mocks.voidLink.mockResolvedValue({ success: true });
        const onClose = vi.fn();
        const store = renderFlow(<UserAccessLinkVoid user={LIVE} onClose={onClose} />);
        const confirm = await screen.findByRole("dialog", { name: "Batalkan tautan?" });
        fireEvent.click(within(confirm).getByRole("button", { name: "Batalkan Tautan" }));
        await waitFor(() => expect(mocks.voidLink.mock.calls).toEqual([[{ link_id: "l-8" }]]));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(store.get(notificationAtom)).toMatchObject({ message: "Tautan dibatalkan" });
    });
});

describe("state line on the user (UA-AC6)", () => {
    const withDetail = (data: Record<string, unknown>) => {
        mocks.detail.data = data;
    };
    const lineOf = () => screen.getByText("Status Akun").parentElement!;

    it("shows the four states for an account with no employee", () => {
        const cases: [Record<string, unknown>, string[]][] = [
            [{ activated_at: null, link_state: "NONE" }, ["Belum diaktivasi"]],
            [{ activated_at: null, link_state: "LIVE", link_expires_at: SOON }, ["Tautan berlaku sampai 31 Desember 2026"]],
            [{ activated_at: null, link_state: "EXPIRED" }, ["Tautan kedaluwarsa"]],
            [{ activated_at: "2026-01-05T03:00:00.000Z", link_state: "NONE" }, ["Aktif sejak 5 Januari 2026"]],
        ];
        for (const [data, lines] of cases) {
            withDetail(data);
            render(<UserAccountState user={{ id: "u-1", employee_id: null }} />);
            for (const line of lines) expect(within(lineOf()).getByText(line)).toBeTruthy();
            cleanup();
        }
    });

    it("shows the date of a link on a later visit, from the detail read and not from the click", () => {
        withDetail({ activated_at: null, link_state: "LIVE", link_expires_at: SOON });
        render(<UserAccountState user={{ id: "u-1", employee_id: null }} />);
        expect(screen.getByText("Tautan berlaku sampai 31 Desember 2026")).toBeTruthy();
    });

    it("shows nothing for an account that an employee owns (UA-BR3)", () => {
        withDetail({ activated_at: null, link_state: "NONE" });
        const { container } = render(<UserAccountState user={{ id: "u-1", employee_id: "emp-1" }} />);
        expect(container.textContent).toBe("");
    });

    it("shows nothing when the detail read fails", () => {
        mocks.detail.isError = true;
        const { container } = render(<UserAccountState user={{ id: "u-1", employee_id: null }} />);
        expect(container.textContent).toBe("");
    });
});
