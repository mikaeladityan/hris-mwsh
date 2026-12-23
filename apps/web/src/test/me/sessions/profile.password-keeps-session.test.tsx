/** @vitest-environment jsdom */
// T12 (session persistence): a password change keeps this device signed in (SP-BR10, SP-AC10 UI side). The page no longer logs out.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MeProfilePage } from "@/features/me/components";

const mocks = vi.hoisted(() => ({ logout: vi.fn(), changePassword: vi.fn() }));

vi.mock("@/features/me/use.me", () => ({
  useMe: () => ({
    isLoading: false,
    data: {
      account: { id: "a1", email: "staf@example.com", status: "ACTIVE", role: { slug: "r", name: "R" }, created_at: "2026-01-01" },
      profile: { first_name: "Pian", last_name: null, photo: null, phone: null, whatsapp: null },
    },
  }),
  useFormMe: () => ({
    updateProfile: { mutateAsync: vi.fn(), isPending: false },
    changePassword: { mutateAsync: mocks.changePassword, isPending: false },
    uploadPhoto: { mutate: vi.fn(), isPending: false },
    deletePhoto: { mutate: vi.fn(), isPending: false },
  }),
}));
vi.mock("@/features/me/use.me-username", () => ({
  useFormMeUsername: () => ({ setUsername: { mutateAsync: vi.fn(), isPending: false } }),
}));
vi.mock("@/features/auth/use.auth", () => ({ useActionAuth: () => ({ logout: { mutate: mocks.logout, isPending: false } }) }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: () => undefined }));
vi.mock("@/features/me/signature/components/signature-card", () => ({ SignatureCard: () => null }));
vi.mock("@/features/me/sessions/components/sessions-card", () => ({ SessionsCard: () => <section aria-label="sessions-card" /> }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const renderPage = () =>
  render(
    <Provider store={createStore()}>
      <MeProfilePage />
    </Provider>,
  );

describe("MeProfilePage password form", () => {
  it("does not log out after a successful change: the API answered a new session for this device", async () => {
    mocks.changePassword.mockResolvedValue(undefined);
    renderPage();
    fireEvent.change(screen.getByLabelText(/Password Lama/), { target: { value: "Default#123" } });
    fireEvent.change(screen.getByLabelText(/Password Baru/), { target: { value: "Baru#12345" } });
    fireEvent.click(screen.getByRole("button", { name: "Ganti Password" }));
    await waitFor(() => expect(mocks.changePassword).toHaveBeenCalledTimes(1));
    expect(mocks.changePassword).toHaveBeenCalledWith({ current_password: "Default#123", new_password: "Baru#12345" });
    await waitFor(() => expect((screen.getByLabelText(/Password Lama/) as HTMLInputElement).value).toBe(""));
    expect(mocks.logout).not.toHaveBeenCalled();
  });

  it("renders the card Perangkat Aktif on the page, below the two columns", () => {
    renderPage();
    expect(screen.getByLabelText("sessions-card")).toBeTruthy();
  });
});
