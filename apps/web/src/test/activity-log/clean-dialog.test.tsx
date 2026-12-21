/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider as JotaiProvider } from "jotai";
import { CleanActivityLogDialog } from "@/features/activity-log/components/clean-dialog";

const { mutateMock, resetJobMock } = vi.hoisted(() => ({
    mutateMock: vi.fn(),
    resetJobMock: vi.fn(),
}));

vi.mock("@/features/activity-log/use.activity-log", () => ({
    useActionCleanActivityLogs: () => ({
        mutate: mutateMock,
        isPending: false,
        jobId: null,
        resetJob: resetJobMock,
    }),
    useCleanStatus: () => ({ data: undefined }),
}));

function Wrapper({ children }: { children: ReactNode }) {
    // One fresh client and store per rendered test, kept across re-renders.
    const [qc] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } }));
    const [store] = useState(() => createStore());
    return createElement(
        QueryClientProvider,
        { client: qc },
        createElement(JotaiProvider, { store }, children),
    );
}

function renderDialog() {
    return render(
        createElement(CleanActivityLogDialog, { open: true, onClose: () => {} }),
        { wrapper: Wrapper },
    );
}

describe("CleanActivityLogDialog", () => {
    afterEach(() => vi.clearAllMocks());

    it("offers the presets 365, 730 and 1095 hari and no Semua log option", () => {
        renderDialog();

        expect(screen.getByRole("button", { name: "365 hari" })).toBeDefined();
        expect(screen.getByRole("button", { name: "730 hari" })).toBeDefined();
        expect(screen.getByRole("button", { name: "1095 hari" })).toBeDefined();
        expect(screen.queryByText("Semua log")).toBeNull();
    });

    it("shows Minimal 365 hari and does not clean when the custom value is 364", async () => {
        renderDialog();

        fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "364" } });
        fireEvent.click(screen.getByRole("button", { name: "Bersihkan" }));

        expect(await screen.findByText("Minimal 365 hari")).toBeDefined();
        expect(mutateMock).not.toHaveBeenCalled();
    });

    it("shows Maksimal 36500 hari and does not clean when the custom value is 36501", async () => {
        renderDialog();

        fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "36501" } });
        fireEvent.click(screen.getByRole("button", { name: "Bersihkan" }));

        expect(await screen.findByText("Maksimal 36500 hari")).toBeDefined();
        expect(screen.queryByText(/Hapus log lebih lama dari 36501 hari/)).toBeNull();
        expect(mutateMock).not.toHaveBeenCalled();
        expect(screen.getByRole("spinbutton").getAttribute("max")).toBe("36500");
    });

    it("asks for confirmation first, then sends exactly { mode: olderThan, days: 730 }", async () => {
        renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "730 hari" }));
        fireEvent.click(screen.getByRole("button", { name: "Bersihkan" }));

        const confirm = await screen.findByRole("dialog", {
            name: "Hapus log lebih lama dari 730 hari?",
        });
        expect(mutateMock).not.toHaveBeenCalled();

        fireEvent.click(within(confirm).getByRole("button", { name: "Bersihkan" }));

        await waitFor(() => {
            expect(mutateMock).toHaveBeenCalledWith(
                { mode: "olderThan", days: 730 },
                expect.any(Object),
            );
        });
        expect(mutateMock).toHaveBeenCalledTimes(1);
    });

    it("sends one clean when the confirm is clicked twice in a row", async () => {
        renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "730 hari" }));
        fireEvent.click(screen.getByRole("button", { name: "Bersihkan" }));

        const confirm = await screen.findByRole("dialog", {
            name: "Hapus log lebih lama dari 730 hari?",
        });
        const confirmButton = within(confirm).getByRole("button", { name: "Bersihkan" });

        fireEvent.click(confirmButton);
        fireEvent.click(confirmButton);

        await waitFor(() => {
            expect(mutateMock).toHaveBeenCalledTimes(1);
        });
        await new Promise((resolve) => setTimeout(resolve, 0));
        expect(mutateMock).toHaveBeenCalledTimes(1);
        expect(mutateMock).toHaveBeenCalledWith(
            { mode: "olderThan", days: 730 },
            expect.any(Object),
        );
    });

    it("sends nothing when the confirmation is cancelled with Batal", async () => {
        renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "365 hari" }));
        fireEvent.click(screen.getByRole("button", { name: "Bersihkan" }));

        const confirm = await screen.findByRole("dialog", {
            name: "Hapus log lebih lama dari 365 hari?",
        });
        fireEvent.click(within(confirm).getByRole("button", { name: "Batal" }));

        await waitFor(() => {
            expect(screen.queryByText("Hapus log lebih lama dari 365 hari?")).toBeNull();
        });
        expect(mutateMock).not.toHaveBeenCalled();
    });
});
