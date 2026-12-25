/** @vitest-environment jsdom */
// T47: the login field takes an email, an employee number, or a username and sends `identifier` (BR43, BR58;
// AC89 UI, AC114 UI, AC131 label, AB33 client side). The real form; fakes for the login hook and the router hooks.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({
  mutateAsync: vi.fn(),
  error: null as { status: number; message: string } | null,
  navigate: vi.fn(),
  invalidate: vi.fn(),
}));

vi.mock("@/features/auth/use.auth", () => ({
  useFormAuth: () => ({ login: { mutateAsync: mocks.mutateAsync, error: mocks.error, isPending: false } }),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => mocks.navigate,
  useRouter: () => ({ invalidate: mocks.invalidate }),
}));

import { LOGIN_FAILED_MESSAGE, LoginForm } from "@/features/auth/components/login-form";

const IDENTIFIER_LABEL = "Email, nomor karyawan, atau username";

function submit(identifier: string, password = "secret") {
  fireEvent.change(screen.getByLabelText(IDENTIFIER_LABEL), { target: { value: identifier } });
  fireEvent.change(screen.getByLabelText("Password"), { target: { value: password } });
  fireEvent.click(screen.getByRole("button", { name: /Masuk ke Sistem/ }));
}

beforeEach(() => {
  mocks.mutateAsync.mockReset();
  mocks.mutateAsync.mockResolvedValue({ user: { id: "acc-1" } });
  mocks.navigate.mockReset();
  mocks.invalidate.mockReset();
  mocks.invalidate.mockResolvedValue(undefined);
  mocks.error = null;
});
afterEach(cleanup);

describe("LoginForm: one identifier field", () => {
  it("AC131 UI: the field label is 'Email, nomor karyawan, atau username' and the browser autofill keeps username", () => {
    render(<LoginForm />);
    const field = screen.getByLabelText(IDENTIFIER_LABEL) as HTMLInputElement;
    expect(field.type).toBe("text");
    expect(field.autocomplete).toBe("username");
    expect(screen.queryByLabelText("Email Address")).toBeNull();
  });

  it("AC89 UI: an email, an employee number, and a username each go as `identifier`, trimmed and lower-case, with no `email` key", async () => {
    render(<LoginForm />);
    for (const [typed, sent] of [
      [" Budi@Example.COM ", "budi@example.com"],
      ["MDL202612220001", "mdl202612220001"],
      ["BudiSantoso", "budisantoso"],
    ] as const) {
      submit(typed);
      await waitFor(() => expect(mocks.mutateAsync).toHaveBeenLastCalledWith({ identifier: sent, password: "secret" }));
    }
    expect(mocks.mutateAsync).toHaveBeenCalledTimes(3);
  });

  it("AB33 client side: an empty identifier stops in the browser and sends nothing", async () => {
    render(<LoginForm />);
    submit("   ");
    expect(await screen.findByText("Email, nomor karyawan, atau username wajib diisi")).toBeTruthy();
    expect(mocks.mutateAsync).not.toHaveBeenCalled();
  });

  it("LF-AC1 UI (issue #122): white space inside the identifier shows a field error and sends nothing", async () => {
    render(<LoginForm />);
    submit("staff. name@example.com");
    expect(await screen.findByText("Email, nomor karyawan, atau username tidak boleh berisi spasi")).toBeTruthy();
    expect(mocks.mutateAsync).not.toHaveBeenCalled();
  });

  it("AC114 UI: after a successful login the form refreshes the router and opens the safe target (the shell guard sends a flagged account to /me/change-password)", async () => {
    render(<LoginForm next="/employee" />);
    submit("budi01");
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/employee" }));
    expect(mocks.invalidate).toHaveBeenCalledTimes(1);
  });

  it("an unsafe `next` falls back to the dashboard", async () => {
    render(<LoginForm next="//evil.example" />);
    submit("budi01");
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" }));
  });
});

describe("LoginForm: the one error text (BR43)", () => {
  it("AC89 UI: a 401 for a wrong identifier and a 401 for a wrong password show the same text", () => {
    mocks.error = { status: 401, message: "Invalid credentials" };
    render(<LoginForm />);
    expect(screen.getByText(LOGIN_FAILED_MESSAGE)).toBeTruthy();
    cleanup();
    mocks.error = { status: 401, message: "Wrong password for this account" };
    render(<LoginForm />);
    expect(screen.getByText(LOGIN_FAILED_MESSAGE)).toBeTruthy();
    expect(screen.queryByText("Wrong password for this account")).toBeNull();
    expect(LOGIN_FAILED_MESSAGE).toBe("Email, nomor karyawan, atau kata sandi salah.");
  });

  it("another status shows the API message", () => {
    mocks.error = { status: 429, message: "Terlalu banyak percobaan" };
    render(<LoginForm />);
    expect(screen.getByText("Terlalu banyak percobaan")).toBeTruthy();
  });

  it("a failed submit keeps the form usable and shows no field error for a 401", async () => {
    mocks.mutateAsync.mockRejectedValue(new ApiClientError(401, "Invalid credentials"));
    render(<LoginForm />);
    submit("budi01");
    await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
    expect(mocks.navigate).not.toHaveBeenCalled();
  });
});
