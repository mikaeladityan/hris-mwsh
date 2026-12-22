/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const hooks = vi.hoisted(() => ({
    targets: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@/features/settings/scope-target/use.scope-target", () => ({ useScopeTargets: () => hooks.targets }));

import { ScopeTargetFilter } from "@/features/settings/parameter/components/scope-target-filter";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

function openFilter() {
    render(<ScopeTargetFilter level="division" value={undefined} onChange={vi.fn()} />);
    fireEvent.click(screen.getByRole("combobox", { name: "Target" }));
}

beforeEach(() => {
    hooks.targets = { data: { pages: [] }, isLoading: false, isError: false, refetch: vi.fn() };
});

describe("Filter Target of the version table (AC32, FU04)", () => {
    it("says Target tidak ditemukan when the search has no result", () => {
        openFilter();

        expect(screen.getByText("Target tidak ditemukan.")).toBeTruthy();
    });

    it("shows an error state with Coba Lagi when the request fails, not the empty text", () => {
        hooks.targets = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        openFilter();

        expect(screen.getByText("Target gagal dimuat.")).toBeTruthy();
        expect(screen.queryByText("Target tidak ditemukan.")).toBeNull();
    });

    it("loads the targets again on Coba Lagi", () => {
        hooks.targets = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        openFilter();

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));

        expect(hooks.targets.refetch).toHaveBeenCalledTimes(1);
    });
});
