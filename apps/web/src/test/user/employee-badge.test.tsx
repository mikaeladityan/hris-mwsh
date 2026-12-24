/** @vitest-environment jsdom */
// T46: the User list row of an employee account (employee/ui.md; E-AC23, BR13). The real column renderers; a plain
// table stub, because the real DataTable virtualizes rows and jsdom cannot measure them.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { flexRender } from "@tanstack/react-table";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UserColumns } from "@/features/user/components/table/columns";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import type { PermissionKey } from "@/shared/permissions";

const ROLE = { id: "99999999-9999-4999-8999-999999999999", slug: "staff", name: "Staff Keuangan", is_system: false };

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
        ...extra,
    } as unknown as ResponseUserListItemDTO;
}

const EMPLOYEE = user("budi@example.test", { employee_id: "emp-1", employee_number: "MDL202612220042" });
const PLAIN = user("sari@example.test");
const OWNED_NULL = user("rina@example.test", { employee_id: null, employee_number: null });

const ALL: PermissionKey[] = ["user:read", "user:update", "user:delete"] as PermissionKey[];

function renderRows(rows: ResponseUserListItemDTO[], can: PermissionKey[] = ALL) {
    // A known caller that is none of the rows: the link actions need a known caller id (UA-BR5).
    const columns = UserColumns({ onAction: vi.fn(), can: (permission) => can.includes(permission), isSystem: false, currentUserId: "caller-id" });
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

afterEach(() => cleanup());

describe("badge Karyawan (E-AC23)", () => {
    it("shows the badge with the employee number for an employee account", () => {
        renderRows([EMPLOYEE]);
        const rowElement = screen.getByText("budi@example.test").closest("tr") as HTMLElement;
        expect(within(rowElement).getByText("Karyawan")).toBeTruthy();
        expect(within(rowElement).getByText("MDL202612220042")).toBeTruthy();
    });

    it("shows no badge for an account that no employee owns", () => {
        renderRows([PLAIN, OWNED_NULL]);
        expect(screen.queryByText("Karyawan")).toBeNull();
    });
});

describe("row menu of an employee account (E-AC23, BR13)", () => {
    it("hides Ganti Jabatan, Ubah Status, Suspend, and the link actions; Edit Profil stays (UA-BR3)", async () => {
        renderRows([EMPLOYEE]);
        openRowMenu("budi@example.test");
        await screen.findAllByRole("menuitem");
        const names = menuNames();
        expect(names).toContain("Edit Profil");
        expect(names).not.toContain("Reset Password");
        expect(names).not.toContain("Buat Tautan Akun");
        expect(names).not.toContain("Ganti Jabatan");
        expect(names).not.toContain("Ubah Status");
        expect(names).not.toContain("Suspend");
    });

    it("hides Aktifkan Kembali and Hapus Permanen on a suspended employee account", async () => {
        renderRows([{ ...EMPLOYEE, status: "SUSPENDED" } as ResponseUserListItemDTO]);
        openRowMenu("budi@example.test");
        // No menu item may offer a status or a delete call.
        await screen.findByRole("menu");
        expect(screen.queryByRole("menuitem", { name: "Aktifkan Kembali" })).toBeNull();
        expect(screen.queryByRole("menuitem", { name: "Hapus Permanen" })).toBeNull();
    });

    it("keeps every action on an account that no employee owns", async () => {
        renderRows([PLAIN]);
        openRowMenu("sari@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).toEqual(expect.arrayContaining(["Edit Profil", "Ganti Jabatan", "Ubah Status", "Buat Tautan Akun", "Suspend"]));
        expect(menuNames()).not.toContain("Reset Password");
    });

    it("keeps Aktifkan Kembali and Hapus Permanen on a suspended plain account", async () => {
        renderRows([{ ...PLAIN, status: "SUSPENDED" } as ResponseUserListItemDTO]);
        openRowMenu("sari@example.test");
        await screen.findAllByRole("menuitem");
        expect(menuNames()).toEqual(expect.arrayContaining(["Aktifkan Kembali", "Hapus Permanen"]));
    });
});
