/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";

const state = vi.hoisted(() => ({ start: vi.fn() }));

vi.mock("@/features/me/act-as/use.act-as-session", () => ({
    useActAsSession: () => ({ start: state.start }),
}));

import { ActAsStartConfirm } from "@/features/me/act-as/components/act-as-start-confirm";

const TARGET = { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari Dewi" };
const NOW = new Date("2026-11-17T09:00:00.000Z");

function renderConfirm(onClose = vi.fn()) {
    const store = createStore();
    // The step-up hook of the dialog uses a mutation, so a query client is needed (`act-as-start-step-up.test.tsx` covers the step-up).
    const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <ActAsStartConfirm target={TARGET} onClose={onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onClose };
}

beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
    state.start.mockResolvedValue(undefined);
});

afterEach(() => {
    vi.useRealTimers();
    vi.clearAllMocks();
});

describe("ActAsStartConfirm (AC5, AC11)", () => {
    it("names the target, the latest end time, and what stays blocked", () => {
        renderConfirm();

        expect(screen.getByText("Mulai act-as sebagai Sari Dewi?")).toBeTruthy();
        expect(
            screen.getByText(
                "Anda akan bekerja sebagai Sari Dewi sampai paling lambat 17.00 WIB. Approval, tanda tangan, dan perubahan profil Sari Dewi tidak dapat dilakukan.",
            ),
        ).toBeTruthy();
    });

    it("starts on the target and closes", async () => {
        const { onClose } = renderConfirm();

        fireEvent.click(screen.getByRole("button", { name: "Mulai" }));

        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(state.start).toHaveBeenCalledWith(TARGET.id);
    });

    it("closes without a start on Batal", () => {
        const { onClose } = renderConfirm();

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));

        expect(onClose).toHaveBeenCalledTimes(1);
        expect(state.start).not.toHaveBeenCalled();
    });

    it("shows the error as a toast and stays open when the start fails", async () => {
        state.start.mockRejectedValueOnce(new ApiClientError(403, "Target is not eligible", { code: "ACT_AS_NOT_ELIGIBLE" }));
        const { store, onClose } = renderConfirm();

        fireEvent.click(screen.getByRole("button", { name: "Mulai" }));

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Target is not eligible"));
        expect(onClose).not.toHaveBeenCalled();
    });
});
