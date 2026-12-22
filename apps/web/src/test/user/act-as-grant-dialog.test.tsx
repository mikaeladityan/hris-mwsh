/** @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";

const hooks = vi.hoisted(() => ({
    grant: { data: undefined as unknown, isLoading: false, error: null as unknown },
    save: { mutateAsync: vi.fn(), isPending: false },
    revoke: { mutateAsync: vi.fn(), isPending: false },
}));

vi.mock("@/features/user/act-as-grant/use.act-as-grant", () => ({
    useActAsGrant: () => hooks.grant,
    useFormActAsGrant: () => ({ save: hooks.save }),
    useActionActAsGrant: () => ({ revoke: hooks.revoke }),
}));
vi.mock("@/features/rbac/division/use.division", () => ({
    useDivisionTree: () => ({
        tree: [
            {
                id: DIVISION_KEUANGAN,
                name: "Keuangan",
                slug: "keuangan",
                parent_id: null,
                children: [{ id: DIVISION_HR, name: "HR", slug: "hr", parent_id: DIVISION_KEUANGAN, children: [], roles: [] }],
                roles: [],
            },
        ],
        isLoading: false,
    }),
}));

import { ActAsGrantDialog } from "@/features/user/act-as-grant/components/act-as-grant-dialog";

const DIVISION_KEUANGAN = "1c1f6d6a-9d62-4d09-8f43-2a8f5f0f3d22";
const DIVISION_HR = "2d2f7e7b-8e73-4e1a-9a54-3b9f6a1a4e33";
const USER = { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "budi@example.test", profile: { first_name: "Budi", last_name: "Santoso" } };
const GRANT = {
    account_id: USER.id,
    division_ids: [DIVISION_KEUANGAN],
    divisions: [{ id: DIVISION_KEUANGAN, name: "Keuangan" }],
    granted_by: "admin@example.test",
    created_at: new Date("2026-11-17T09:00:00.000Z"),
};

function renderDialog(onClose = vi.fn()) {
    const store = createStore();
    render(
        <JotaiProvider store={store}>
            <ActAsGrantDialog user={USER} open onClose={onClose} />
        </JotaiProvider>,
    );
    return { store, onClose };
}

beforeEach(() => {
    hooks.grant = { data: undefined, isLoading: false, error: new ApiClientError(404, "Not found") };
    hooks.save.mutateAsync.mockResolvedValue(GRANT);
    hooks.revoke.mutateAsync.mockResolvedValue(undefined);
});

afterEach(() => vi.clearAllMocks());

describe("Atur act-as dialog", () => {
    it("shows the account name in the title and an empty selection for a 404 grant (AC28)", () => {
        renderDialog();

        expect(screen.getByRole("dialog", { name: /Atur act-as/ })).toBeTruthy();
        expect(screen.getByText(/Budi Santoso/)).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Cabut hak" })).toBeNull();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
    });

    it("shows an error state and disables Simpan and Cabut hak when the grant fails to load (not 404)", () => {
        hooks.grant = { data: undefined, isLoading: false, error: new ApiClientError(500, "Request gagal (500)") };

        renderDialog();

        expect(screen.getByRole("alert").textContent).toContain("Hak act-as tidak dapat dimuat");
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.queryByText("Divisi")).toBeNull();
    });

    it("keeps Cabut hak disabled on a load error even when stale data exists", () => {
        hooks.grant = { data: GRANT, isLoading: false, error: new ApiClientError(500, "Request gagal (500)") };

        renderDialog();

        expect((screen.getByRole("button", { name: "Cabut hak" }) as HTMLButtonElement).disabled).toBe(true);
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("treats a 404 as no grant even when the cache still holds an older grant", () => {
        hooks.grant = { data: GRANT, isLoading: false, error: new ApiClientError(404, "Not found") };

        renderDialog();

        expect(screen.queryByText("Keuangan")).toBeNull();
        expect(screen.queryByRole("button", { name: "Cabut hak" })).toBeNull();
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(false);
    });

    it("shows a skeleton and no form field while the grant loads", () => {
        hooks.grant = { data: undefined, isLoading: true, error: null };

        renderDialog();

        expect(screen.getByTestId("act-as-grant-skeleton")).toBeTruthy();
        expect(screen.queryByText("Divisi")).toBeNull();
    });

    it("shows the granted Divisions and the Cabut hak action when a grant exists", () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };

        renderDialog();

        expect(screen.getByText("Keuangan")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Cabut hak" })).toBeTruthy();
    });

    it("rejects an empty selection at the field and sends nothing (AC3)", async () => {
        renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Pilih minimal satu divisi")).toBeTruthy();
        expect(hooks.save.mutateAsync).not.toHaveBeenCalled();
    });

    it("saves the selected Divisions and closes (AC1)", async () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(hooks.save.mutateAsync).toHaveBeenCalledWith({ division_ids: [DIVISION_KEUANGAN] });
    });

    it("maps a 409 DIVISION_HIDDEN to the Divisi field and stays open (AC3, ASSUMPTION A4)", async () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };
        hooks.save.mutateAsync.mockRejectedValueOnce(
            new ApiClientError(409, "Division is hidden", { success: false, code: "DIVISION_HIDDEN", message: "Division is hidden" }),
        );
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Divisi yang dipilih tidak tersedia. Pilih divisi lain.")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("maps a 422 detail to the Divisi field", async () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };
        hooks.save.mutateAsync.mockRejectedValueOnce(
            new ApiClientError(422, "Validation error", {
                success: false,
                code: "VALIDATION_ERROR",
                message: "Validation error",
                details: [{ path: ["division_ids"], message: "Divisi tidak ditemukan" }],
            }),
        );

        renderDialog();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Divisi tidak ditemukan")).toBeTruthy();
    });

    it("shows a 403 as a toast and stays open", async () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };
        hooks.save.mutateAsync.mockRejectedValueOnce(new ApiClientError(403, "Permission required: user:update"));
        const { store, onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Permission required: user:update"));
        expect(onClose).not.toHaveBeenCalled();
    });

    it("revokes only after the confirmation (AC21)", async () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Cabut hak" }));
        expect(hooks.revoke.mutateAsync).not.toHaveBeenCalled();
        expect(await screen.findByText(/Cabut hak act-as Budi Santoso\?/)).toBeTruthy();

        const confirm = screen.getAllByRole("button", { name: "Cabut hak" }).at(-1);
        fireEvent.click(confirm as HTMLElement);

        await waitFor(() => expect(hooks.revoke.mutateAsync).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });

    it("keeps the dialog open and shows a toast when the revoke fails", async () => {
        hooks.grant = { data: GRANT, isLoading: false, error: null };
        hooks.revoke.mutateAsync.mockRejectedValueOnce(new ApiClientError(404, "Grant not found"));
        const { store, onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Cabut hak" }));
        fireEvent.click((await screen.findAllByRole("button", { name: "Cabut hak" })).at(-1) as HTMLElement);

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Grant not found"));
        expect(onClose).not.toHaveBeenCalled();
    });
});
