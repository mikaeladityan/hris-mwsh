/** @vitest-environment jsdom */
// Proves the confirmOpen guard of CleanActivityLogDialog (QA WB7). The real ConfirmDialog disables its button
// while the first confirm runs, so it hides the guard. This stub keeps the confirm button mounted and enabled
// after the dialog closes, as during the Radix close animation. The modal clean dialog hides it from the
// accessibility tree, so the queries pass `hidden: true`.
import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { createElement, useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider as JotaiProvider } from "jotai";
import { CleanActivityLogDialog } from "@/features/activity-log/components/clean-dialog";

const { mutateMock } = vi.hoisted(() => ({ mutateMock: vi.fn() }));

vi.mock("@/features/activity-log/use.activity-log", () => ({
    useActionCleanActivityLogs: () => ({
        mutate: mutateMock,
        isPending: false,
        jobId: null,
        resetJob: vi.fn(),
    }),
    useCleanStatus: () => ({ data: undefined }),
}));

vi.mock("@/components/ui/dialog/dialog.confirm", () => ({
    ConfirmDialog: ({
        open,
        onOpenChange,
        onConfirm,
    }: {
        open?: boolean;
        onOpenChange?: (open: boolean) => void;
        onConfirm: () => void;
    }) =>
        createElement(
            "div",
            { "data-open": String(open) },
            createElement(
                "span",
                {
                    role: "button",
                    tabIndex: 0,
                    onClick: () => {
                        onConfirm();
                        onOpenChange?.(false);
                    },
                },
                "Konfirmasi stub",
            ),
        ),
}));

function Wrapper({ children }: { children: ReactNode }) {
    // One fresh client and store per rendered test, kept across re-renders.
    const [qc] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } }));
    const [store] = useState(() => createStore());
    return createElement(QueryClientProvider, { client: qc }, createElement(JotaiProvider, { store }, children));
}

describe("CleanActivityLogDialog confirm guard", () => {
    afterEach(() => vi.clearAllMocks());

    it("sends nothing when the confirm fires before the confirmation was opened", () => {
        render(createElement(CleanActivityLogDialog, { open: true, onClose: () => {} }), { wrapper: Wrapper });

        fireEvent.click(screen.getByRole("button", { name: "Konfirmasi stub", hidden: true }));

        expect(mutateMock).not.toHaveBeenCalled();
    });

    it("sends one clean when the confirm fires again after the confirmation closed", async () => {
        render(createElement(CleanActivityLogDialog, { open: true, onClose: () => {} }), { wrapper: Wrapper });

        fireEvent.click(screen.getByRole("button", { name: "730 hari" }));
        fireEvent.click(screen.getByRole("button", { name: "Bersihkan" }));
        await vi.waitFor(() => {
            expect(document.querySelector('[data-open="true"]')).not.toBeNull();
        });
        const confirm = screen.getByRole("button", { name: "Konfirmasi stub", hidden: true });

        fireEvent.click(confirm);
        fireEvent.click(confirm);

        expect(document.querySelector('[data-open="false"]')).not.toBeNull();
        expect(mutateMock).toHaveBeenCalledTimes(1);
        expect(mutateMock).toHaveBeenCalledWith({ mode: "olderThan", days: 730 }, expect.any(Object));
    });
});
