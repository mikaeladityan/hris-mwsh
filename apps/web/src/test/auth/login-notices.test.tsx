/** @vitest-environment jsdom */
// T12 (session persistence): the session-ended notices on /login (ui.md → Session-ended notice; SP-BR17, SP-AC19; FS04).
import { QueryClient } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";

const searchMock = vi.hoisted(() => ({ value: {} as { next?: string; notice?: string } }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useSearch: () => searchMock.value,
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));
vi.mock("@/features/auth/components/login-form", () => ({ LoginForm: () => <form aria-label="login-form" /> }));

import { Route as LoginRoute } from "@/app/(auth)/login";
import { LoginPage } from "@/features/auth/components/login-page";
import * as authService from "@/features/auth/auth.service";

const NOTICES = [
  { notice: "idle", title: "Sesi berakhir", body: "Sesi Anda berakhir karena lama tidak dipakai. Masuk lagi untuk melanjutkan.", warning: false },
  { notice: "expired", title: "Sesi berakhir", body: "Sesi Anda sudah mencapai batas waktu. Masuk lagi untuk melanjutkan.", warning: false },
  { notice: "ended", title: "Sesi diakhiri", body: "Sesi ini diakhiri dari perangkat lain. Masuk lagi untuk melanjutkan.", warning: false },
  { notice: "password_changed", title: "Kata sandi diubah", body: "Kata sandi Anda diubah. Masuk lagi dengan kata sandi baru.", warning: false },
  {
    notice: "security",
    title: "Sesi dihentikan demi keamanan",
    body: "Sesi Anda dihentikan demi keamanan. Masuk lagi. Jika bukan Anda yang memakai perangkat ini, ganti kata sandi Anda.",
    warning: true,
  },
] as const;

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  searchMock.value = {};
});

describe("notice on the sign-in page", () => {
  it.each(NOTICES)("$notice shows the title and the body of ui.md", ({ notice, title, body }) => {
    searchMock.value = { notice };
    render(<LoginPage />);
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toContain(title);
    expect(alert.textContent).toContain(body);
  });

  it.each(NOTICES)("$notice has the severity of ui.md (warning only for security)", ({ notice, warning }) => {
    searchMock.value = { notice };
    render(<LoginPage />);
    expect(screen.getByRole("alert").className.includes("border-warning")).toBe(warning);
  });

  it.each(NOTICES)("$notice shows no number of days, no email, and no IP (the page is public)", ({ notice }) => {
    searchMock.value = { notice };
    render(<LoginPage />);
    const text = screen.getByRole("alert").textContent ?? "";
    expect(text).not.toMatch(/\d/);
    expect(text).not.toMatch(/@|hari/i);
  });

  it("shows one notice per page load and no close button (DS-M01)", () => {
    searchMock.value = { notice: "idle" };
    render(<LoginPage />);
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    expect(screen.queryByRole("button", { name: /tutup|close/i })).toBeNull();
  });

  it("shows no notice without the search value", () => {
    render(<LoginPage />);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the notices that exist (inactive, rate_limited, account_changed)", () => {
    searchMock.value = { notice: "inactive" };
    render(<LoginPage />);
    expect(screen.getByText(/Akun Anda belum aktif atau telah dinonaktifkan/)).toBeTruthy();
  });
});

describe("login route (FS04)", () => {
  const validate = () => LoginRoute.options.validateSearch as unknown as { parse: (value: unknown) => unknown };

  it.each(["inactive", "rate_limited", "account_changed", "idle", "expired", "ended", "password_changed", "security"])("accepts the enum value %s", (notice) => {
    expect(validate().parse({ notice })).toEqual({ notice });
  });

  it("rejects free text and a URL as a notice", () => {
    expect(() => validate().parse({ notice: "https://evil.example" })).toThrow();
    expect(() => validate().parse({ notice: "Sesi Anda berakhir" })).toThrow();
  });

  it.each(["idle", "expired", "ended", "password_changed", "security"])("does not read /me or redirect for notice=%s", async (notice) => {
    const me = vi.spyOn(authService, "me");
    const beforeLoad = LoginRoute.options.beforeLoad as unknown as (args: {
      context: { store: unknown; queryClient: QueryClient };
      search: { notice?: string };
    }) => Promise<void>;
    await expect(beforeLoad({ context: { store: createStore(), queryClient: new QueryClient() }, search: { notice } })).resolves.toBeUndefined();
    expect(me).not.toHaveBeenCalled();
  });
});
