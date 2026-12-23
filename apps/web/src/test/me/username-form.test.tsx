/** @vitest-environment jsdom */
// T48: the own username form of the profile page (employee/ui.md; BR58, BR59, AC129 UI, AC131 UI).
// The real form and the real hook; the fake is the service call only.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({ setUsername: vi.fn() }));

vi.mock("@/features/me/me.service", () => ({ setUsername: mocks.setUsername }));

import { UsernameForm } from "@/features/me/components/username-form";

const NOW = new Date("2026-12-23T03:00:00Z");
const FUTURE = "2027-01-15T03:00:00Z";
const PAST = "2026-12-01T03:00:00Z";

let store = createStore();
function renderForm(props: { username?: string | null; nextChangeAt?: string | null } = {}) {
    store = createStore();
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <UsernameForm {...props} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const field = () => screen.getByLabelText("Username") as HTMLInputElement;

beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(NOW);
    mocks.setUsername.mockReset();
    mocks.setUsername.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
});

describe("UsernameForm (BR58, BR59)", () => {
    it("AC131 UI: shows the current username and the format helper", () => {
        renderForm({ username: "budisantoso", nextChangeAt: null });
        expect(field().value).toBe("budisantoso");
        expect(screen.getByText("3 sampai 30 karakter: huruf kecil dan angka, diawali huruf.")).toBeTruthy();
    });

    it("AC129 UI: Ubah Username sends the new username once and sets the toast", async () => {
        renderForm({ username: "budisantoso", nextChangeAt: PAST });
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        await waitFor(() => expect(mocks.setUsername.mock.calls).toEqual([[{ username: "budi01" }]]));
        await waitFor(() => expect(store.get(notificationAtom)?.message).toBe("Username disimpan; masuk berikutnya memakai username baru"));
    });

    it("AC129 UI: while the next change date is in the future the field and the button are disabled and the helper shows the date", () => {
        renderForm({ username: "budisantoso", nextChangeAt: FUTURE });
        expect(field().disabled).toBe(true);
        expect((screen.getByRole("button", { name: "Ubah Username" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.getByText("Username dapat diubah lagi pada 15 Januari 2027.")).toBeTruthy();
        expect(mocks.setUsername).not.toHaveBeenCalled();
    });

    it("AC129 UI: a 409 too soon shows the date of next_allowed_at on the field", async () => {
        mocks.setUsername.mockRejectedValue(
            new ApiClientError(409, "Terlalu cepat", { success: false, code: "USERNAME_CHANGE_TOO_SOON", details: { next_allowed_at: FUTURE } }),
        );
        renderForm({ username: "budisantoso", nextChangeAt: null });
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        expect((await screen.findAllByText("Username dapat diubah lagi pada 15 Januari 2027.")).length).toBeGreaterThan(0);
        // The field shows the answer; the error channel stays empty (DS-M).
        expect(store.get(errorAtom)?.message).toBe("");
    });

    it("a 409 taken shows 'Username sudah dipakai.' on the field", async () => {
        mocks.setUsername.mockRejectedValue(new ApiClientError(409, "Taken", { success: false, code: "USERNAME_TAKEN" }));
        renderForm({ username: "budisantoso" });
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        expect(await screen.findByText("Username sudah dipakai.")).toBeTruthy();
    });

    it("a 422 shows 'Username tidak valid.' on the field", async () => {
        mocks.setUsername.mockRejectedValue(new ApiClientError(422, "Invalid"));
        renderForm({ username: "budisantoso" });
        fireEvent.change(field(), { target: { value: "mdl202612220001" } });
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        expect(await screen.findByText("Username tidak valid.")).toBeTruthy();
    });

    it("a format error stops in the browser and sends nothing", async () => {
        renderForm({ username: "" });
        fireEvent.change(field(), { target: { value: "1budi" } });
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        expect(await screen.findByText("Username 3 sampai 30 karakter: huruf kecil dan angka, diawali huruf.")).toBeTruthy();
        expect(mocks.setUsername).not.toHaveBeenCalled();
    });

    it("a 500 shows the message in the error channel, not on the field", async () => {
        mocks.setUsername.mockRejectedValue(new ApiClientError(500, "Terjadi kesalahan"));
        renderForm({ username: "budisantoso" });
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        await waitFor(() => expect(store.get(errorAtom)?.message).toBe("Terjadi kesalahan"));
    });
});
