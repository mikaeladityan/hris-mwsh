/** @vitest-environment jsdom */
// T24: the two notices after a password was set with a link (auth/ui.md → `/login` notices; AA-AC5).
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const searchMock = vi.hoisted(() => ({ value: {} as { next?: string; notice?: string } }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useSearch: () => searchMock.value,
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));
vi.mock("@/features/auth/components/login-form", () => ({ LoginForm: () => <form aria-label="login-form" /> }));

import { LoginPage } from "@/features/auth/components/login-page";

afterEach(() => {
  cleanup();
  searchMock.value = {};
});

describe("link notices on the sign-in page", () => {
  it.each([
    ["link_done", "Masuk dengan nomor karyawan atau email dan kata sandi baru."],
    ["link_done_pending", "Akun Anda aktif pada tanggal masuk. Setelah itu, masuk dengan nomor karyawan atau email."],
  ])("%s shows its title and body as information", (notice, body) => {
    searchMock.value = { notice };
    render(<LoginPage />);
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toContain("Kata sandi disimpan");
    expect(alert.textContent).toContain(body);
    expect(alert.className).not.toContain("text-warning");
  });
});
