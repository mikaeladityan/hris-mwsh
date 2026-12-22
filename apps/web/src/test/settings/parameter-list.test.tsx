/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseSettingsParameterDTO } from "@/lib/contract-types";

const hooks = vi.hoisted(() => ({
    list: {
        data: undefined as unknown,
        isLoading: false,
        isError: false,
        isFetching: false,
        hasNextPage: false,
        isFetchingNextPage: false,
        fetchNextPage: vi.fn(),
        refetch: vi.fn(),
    },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to, params }: { children: React.ReactNode; to: string; params?: { key: string } }) => (
        <a href={params ? to.replace("$key", params.key) : to}>{children}</a>
    ),
}));
vi.mock("@/features/settings/parameter/use.parameter", () => ({
    useParameterList: () => hooks.list,
}));

import { ParameterList } from "@/features/settings/parameter/components/parameter-list";

const ENTRY: ResponseSettingsParameterDTO = {
    key: "test.max_items",
    name: "Maksimum item",
    description: null,
    owner_module: "test",
    value_type: "integer",
    unit: "buah",
    limits: { minimum: 1, maximum: 10 },
    sensitive: false,
    scope_levels: ["global", "division"],
};

const page = (items: ResponseSettingsParameterDTO[]) => ({ pages: [{ items, page: 1, take: 50, total: items.length }] });

function renderList(search = {}, onSearchChange = vi.fn()) {
    render(
        <JotaiProvider store={createStore()}>
            <ParameterList search={search} onSearchChange={onSearchChange} />
        </JotaiProvider>,
    );
    return { onSearchChange };
}

beforeEach(() => {
    hooks.list = { ...hooks.list, data: page([ENTRY]), isLoading: false, isError: false, hasNextPage: false };
});
afterEach(() => vi.clearAllMocks());

describe("Parameter list (AC1)", () => {
    it("shows the catalog columns", () => {
        renderList();

        for (const header of ["Kunci", "Nama", "Modul", "Tipe", "Satuan", "Batas", "Level Cakupan", "Sensitif"]) {
            expect(screen.getByRole("columnheader", { name: header })).toBeTruthy();
        }
    });

    it("shows the type, the limits, the levels, and the sensitive flag of an entry", () => {
        renderList();

        expect(screen.getByRole("link", { name: "test.max_items" }).getAttribute("href")).toBe("/system-settings/parameters/test.max_items");
        expect(screen.getByText("Maksimum item")).toBeTruthy();
        expect(screen.getByText("Bilangan bulat")).toBeTruthy();
        expect(screen.getByText("buah")).toBeTruthy();
        expect(screen.getByText("1–10")).toBeTruthy();
        expect(screen.getByText("Global, Divisi")).toBeTruthy();
        expect(screen.getByText("Tidak")).toBeTruthy();
    });

    it("has no primary action: the catalog is read only (BR2)", () => {
        renderList();

        expect(screen.queryByRole("button", { name: /Tambah/ })).toBeNull();
    });

    it("shows the empty state without an action", () => {
        hooks.list = { ...hooks.list, data: page([]) };
        renderList();

        expect(screen.getByText("Belum ada parameter")).toBeTruthy();
        expect(screen.getByText("Parameter ditambahkan oleh modul fitur.")).toBeTruthy();
    });

    it("shows no action button in the empty state (ui.md States)", () => {
        hooks.list = { ...hooks.list, data: page([]) };
        renderList();

        expect(screen.getByText("Belum ada parameter")).toBeTruthy();
        expect(screen.queryByRole("button")).toBeNull();
        expect(screen.queryByRole("link")).toBeNull();
    });

    it("shows the table skeleton while the list loads (ui.md States)", () => {
        hooks.list = { ...hooks.list, data: undefined, isLoading: true };
        renderList();

        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Belum ada parameter")).toBeNull();
    });

    it("shows the empty state of a filter with a reset", () => {
        hooks.list = { ...hooks.list, data: page([]) };
        const { onSearchChange } = renderList({ search: "zzz" });

        expect(screen.getByText("Parameter tidak ditemukan")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearchChange).toHaveBeenCalledWith({ search: undefined, owner_module: undefined, sensitive: undefined });
    });

    it("shows the error state with Coba Lagi", () => {
        hooks.list = { ...hooks.list, data: undefined, isError: true };
        renderList();

        expect(screen.getByText("Parameter gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.list.refetch).toHaveBeenCalled();
    });
});
