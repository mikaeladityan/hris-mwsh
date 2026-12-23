/** @vitest-environment jsdom */
// Step-up before act-as start (design Q4, SP-BR13, api.md → Step-up on other routes; SP-AB9).
// The API answers 403 REAUTH_REQUIRED with no side effect when the 5-minute window is closed. The start dialog then asks for the password,
// calls `POST /me/reauth`, and repeats the start once. The field is the one of the sessions dialogs (`useStepUp`).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";

const state = vi.hoisted(() => ({ start: vi.fn() }));

vi.mock("@/features/me/act-as/use.act-as-session", () => ({
    useActAsSession: () => ({ start: state.start }),
}));
vi.mock("@/features/me/sessions/sessions.service", () => ({
    list: vi.fn(),
    end: vi.fn(),
    endOthers: vi.fn(),
    reauth: vi.fn(),
}));

import { ActAsStartConfirm } from "@/features/me/act-as/components/act-as-start-confirm";
import * as sessionsService from "@/features/me/sessions/sessions.service";

const TARGET = { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari Dewi" };
const reauthRequired = () => new ApiClientError(403, "Recent authentication required", { code: "REAUTH_REQUIRED" });

function renderConfirm() {
    const store = createStore();
    const onClose = vi.fn();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <ActAsStartConfirm target={TARGET} onClose={onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onClose };
}

const typePassword = (value: string) => fireEvent.change(screen.getByLabelText(/Kata Sandi/), { target: { value } });
const clickStart = () => fireEvent.click(screen.getByRole("button", { name: "Mulai" }));

beforeEach(() => {
    // Reset drops unused once-values of an earlier test (clearAllMocks keeps them).
    state.start.mockReset();
    vi.mocked(sessionsService.reauth).mockReset();
    state.start.mockResolvedValue(undefined);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("act-as start with a step-up", () => {
    it("shows no password field first, and starts at once when the API accepts (the window is open)", async () => {
        const { onClose } = renderConfirm();
        expect(screen.queryByLabelText(/Kata Sandi/)).toBeNull();
        clickStart();
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(state.start).toHaveBeenCalledWith(TARGET.id);
        expect(sessionsService.reauth).not.toHaveBeenCalled();
    });

    it("403 REAUTH_REQUIRED shows the Kata Sandi field, with no error text and no toast, and the dialog stays open", async () => {
        state.start.mockRejectedValueOnce(reauthRequired());
        const { store, onClose } = renderConfirm();
        clickStart();
        expect(await screen.findByLabelText(/Kata Sandi/)).toBeTruthy();
        expect(store.get(errorAtom).message).toBe("");
        expect(screen.queryByText("Recent authentication required")).toBeNull();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("enters the password (reauth), then repeats the start once and closes", async () => {
        const order: string[] = [];
        state.start.mockImplementationOnce(async () => {
            order.push("start-1");
            throw reauthRequired();
        });
        state.start.mockImplementationOnce(async () => {
            order.push("start-2");
        });
        vi.mocked(sessionsService.reauth).mockImplementation(async () => {
            order.push("reauth");
            return { valid_until: "2026-12-23T12:05:00.000Z" };
        });
        const { onClose } = renderConfirm();
        clickStart();
        await screen.findByLabelText(/Kata Sandi/);
        typePassword("Rahasia#1");
        clickStart();
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(order).toEqual(["start-1", "reauth", "start-2"]);
        expect(sessionsService.reauth).toHaveBeenCalledWith({ password: "Rahasia#1" });
        expect(state.start).toHaveBeenNthCalledWith(2, TARGET.id);
    });

    it("a wrong password shows the field error, starts nothing again, and keeps the dialog open", async () => {
        state.start.mockRejectedValueOnce(reauthRequired());
        vi.mocked(sessionsService.reauth).mockRejectedValue(new ApiClientError(401, "Invalid credentials", { code: "UNAUTHORIZED" }));
        const { onClose } = renderConfirm();
        clickStart();
        await screen.findByLabelText(/Kata Sandi/);
        typePassword("salah");
        clickStart();
        expect(await screen.findByText("Kata sandi salah.")).toBeTruthy();
        expect(state.start).toHaveBeenCalledTimes(1);
        expect(onClose).not.toHaveBeenCalled();
    });

    it("429 shows an alert in the dialog and starts nothing again", async () => {
        state.start.mockRejectedValueOnce(reauthRequired());
        vi.mocked(sessionsService.reauth).mockRejectedValue(new ApiClientError(429, "Too many requests", { code: "TOO_MANY_REQUESTS" }));
        renderConfirm();
        clickStart();
        await screen.findByLabelText(/Kata Sandi/);
        typePassword("x");
        clickStart();
        const dialog = await screen.findByRole("dialog");
        const alert = await within(dialog).findByRole("alert");
        expect(alert.textContent).toContain("Terlalu banyak percobaan. Coba lagi beberapa menit lagi.");
        expect(state.start).toHaveBeenCalledTimes(1);
    });

    it("does not send an empty password", async () => {
        state.start.mockRejectedValueOnce(reauthRequired());
        renderConfirm();
        clickStart();
        await screen.findByLabelText(/Kata Sandi/);
        clickStart();
        await waitFor(() => expect(screen.getByText(/tidak boleh kosong|wajib diisi/i)).toBeTruthy());
        expect(sessionsService.reauth).not.toHaveBeenCalled();
        expect(state.start).toHaveBeenCalledTimes(1);
    });

    it("another start failure still shows the error toast and no password field", async () => {
        state.start.mockRejectedValueOnce(new ApiClientError(403, "Target is not eligible", { code: "ACT_AS_NOT_ELIGIBLE" }));
        const { store } = renderConfirm();
        clickStart();
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Target is not eligible"));
        expect(screen.queryByLabelText(/Kata Sandi/)).toBeNull();
    });
});
