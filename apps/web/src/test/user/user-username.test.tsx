/** @vitest-environment jsdom */
// T48: the HR username dialog of the User menu (employee/ui.md; BR58, BR59, AC130 UI).
// The real dialog and the real hook; the fake is the service call only.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({ setUsername: vi.fn() }));

vi.mock("@/features/user/user.service", () => ({ setUsername: mocks.setUsername }));

import { canSetUserUsername, UserUsernameDialog } from "@/features/user/components/dialogs/user-username-dialog";

const USER = { id: "user-1", email: "budi@example.test", username: "budisantoso" };

let store = createStore();
function renderDialog(onClose = vi.fn()) {
    store = createStore();
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <UserUsernameDialog user={USER} open onClose={onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return onClose;
}

// The dialog title also labels the dialog, so the field is picked by its tag.
const field = () => screen.getByLabelText(/Username/, { selector: "input" }) as HTMLInputElement;

beforeEach(() => {
    mocks.setUsername.mockReset();
    mocks.setUsername.mockResolvedValue({ success: true });
});
afterEach(cleanup);

describe("canSetUserUsername (AC130 UI)", () => {
    it("is offered for another account with user:update, and hidden for the own account or without the key", () => {
        expect(canSetUserUsername({ id: "user-1" }, "me", true)).toBe(true);
        expect(canSetUserUsername({ id: "me" }, "me", true)).toBe(false);
        expect(canSetUserUsername({ id: "user-1" }, "me", false)).toBe(false);
    });
});

describe("UserUsernameDialog (BR59)", () => {
    it("AC131 UI: shows the current username and the format helper", () => {
        renderDialog();
        expect(field().value).toBe("budisantoso");
        expect(screen.getByText("3 sampai 30 karakter: huruf kecil dan angka, diawali huruf.")).toBeTruthy();
    });

    it("AC130 UI: Simpan sends the id and the new username once, closes, and sets the toast", async () => {
        const onClose = renderDialog();
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.setUsername.mock.calls).toEqual([["user-1", { username: "budi01" }]]));
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(store.get(notificationAtom)?.message).toBe("Username disimpan");
    });

    it("AC130 UI: a 409 shows 'Username sudah dipakai.' on the field and keeps the dialog open", async () => {
        mocks.setUsername.mockRejectedValue(new ApiClientError(409, "Taken"));
        const onClose = renderDialog();
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Username sudah dipakai.")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("AC130 UI: a 422 shows 'Username tidak valid.' on the field", async () => {
        mocks.setUsername.mockRejectedValue(new ApiClientError(422, "Invalid"));
        renderDialog();
        fireEvent.change(field(), { target: { value: "mdl202612220001" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Username tidak valid.")).toBeTruthy();
    });

    it("a 403 shows the API message in the error channel", async () => {
        mocks.setUsername.mockRejectedValue(new ApiClientError(403, "Tidak boleh"));
        renderDialog();
        fireEvent.change(field(), { target: { value: "budi01" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(store.get(errorAtom)?.message).toBe("Tidak boleh"));
    });

    it("a format error stops in the browser and sends nothing", async () => {
        renderDialog();
        fireEvent.change(field(), { target: { value: "Budi" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Username 3 sampai 30 karakter: huruf kecil dan angka, diawali huruf.")).toBeTruthy();
        expect(mocks.setUsername).not.toHaveBeenCalled();
    });
});
