/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const hooks = vi.hoisted(() => ({
    items: [] as Array<{ id: string; name: string; slug: string; parent_id: string | null; created_at: Date; updated_at: Date; deleted_at: Date | null }>,
    canManageCalls: [] as boolean[],
    show: vi.fn(async (_id: string) => ({ message: "ok" })),
}));
vi.mock("@/features/rbac/division/use.division", () => ({
    useHiddenDivisions: (canManage: boolean) => {
        hooks.canManageCalls.push(canManage);
        return { items: canManage ? hooks.items : [], isLoading: false, isError: false, refetch: vi.fn() };
    },
    useActionDivision: () => ({ show: { mutateAsync: hooks.show, isPending: false } }),
}));

import { HiddenDivisionList } from "@/features/rbac/division/components/hidden-division-list";

const D = new Date("2026-10-20T03:00:00.000Z");
const hidden = { id: "11111111-1111-4111-8111-111111111111", name: "Keuangan Lama", slug: "keuangan-lama", parent_id: null, created_at: D, updated_at: D, deleted_at: D };

afterEach(() => {
    cleanup();
    hooks.items = [];
    hooks.canManageCalls = [];
    hooks.show.mockClear();
});

describe("HiddenDivisionList (#114)", () => {
    it("renders nothing and never requests hidden Divisions without the manage permission", () => {
        hooks.items = [hidden];
        const view = render(<HiddenDivisionList canManage={false} />);
        expect(view.container.textContent).toBe("");
        expect(hooks.canManageCalls.every((value) => value === false)).toBe(true);
    });

    it("shows an empty state when no Division is hidden", () => {
        render(<HiddenDivisionList canManage />);
        expect(screen.getByText("Tidak ada Divisi tersembunyi")).toBeTruthy();
    });

    it("lists a hidden Division and shows it again after the confirm", async () => {
        hooks.items = [hidden];
        render(<HiddenDivisionList canManage />);
        const row = screen.getByText("Keuangan Lama").closest("li");
        expect(row).toBeTruthy();
        fireEvent.click(within(row as HTMLElement).getByRole("button", { name: "Tampilkan Keuangan Lama" }));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Tampilkan" }));
        await waitFor(() => expect(hooks.show.mock.calls).toEqual([[hidden.id]]));
    });
});
