/** @vitest-environment jsdom */
// T24: the public page /aktivasi (auth/ui.md → Public page; AA-AC5, AA-AC10, AA-AC11, AA-AC26, AA-AC31, AA-AC32).
// The real page, the real form, and the real hook. Fakes: the service call and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({ navigate: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => router.navigate,
  Link: ({ children, to, target, rel }: { children: React.ReactNode; to: string; target?: string; rel?: string }) => (
    <a href={to} target={target} rel={rel}>
      {children}
    </a>
  ),
}));
// The test reads the form values after a refusal, so it keeps the form object of the page.
const formSpy = vi.hoisted(() => ({ current: null as null | { getValues: (name: "password" | "password_confirm") => string } }));
vi.mock("react-hook-form", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-hook-form")>();
  return {
    ...actual,
    useForm: ((...args: Parameters<typeof actual.useForm>) => {
      const methods = actual.useForm(...args);
      formSpy.current = methods as unknown as typeof formSpy.current;
      return methods;
    }) as typeof actual.useForm,
  };
});
vi.mock("@/features/auth/auth.service", () => ({ redeemLink: vi.fn() }));

import { Route } from "@/app/(auth)/aktivasi";
import { ActivationPage } from "@/features/auth/components/activation-page";
import * as authService from "@/features/auth/auth.service";
import { ApiClientError } from "@/lib/api-error";
import { buildCsp } from "@/lib/csp";

// Static checks of AA-BR9. An external target is `http(s)://` or protocol-relative `//`, in an @import (string or url()),
// a url(), or a src or href attribute. A package import such as `@import "tailwindcss"` is local.
const EXTERNAL = /^\s*(?:https?:)?\/\//i;
function thirdPartyRefs(source: string): string[] {
  const targets: string[] = [];
  for (const match of source.matchAll(/@import\s+(?:url\(\s*)?["']?([^"')\s;]+)/gi)) targets.push(match[1] ?? "");
  for (const match of source.matchAll(/url\(\s*["']?([^"')\s]+)/gi)) targets.push(match[1] ?? "");
  for (const match of source.matchAll(/\b(?:src|href)\s*=\s*["']([^"']+)["']/gi)) targets.push(match[1] ?? "");
  for (const match of source.matchAll(/https?:\/\/[^\s"')]+/gi)) targets.push(match[0]);
  return targets.filter((target) => EXTERNAL.test(target));
}

const LOADING_DIRECTIVES = new Set(["default-src", "script-src", "script-src-elem", "script-src-attr", "style-src", "style-src-elem", "style-src-attr", "font-src", "connect-src", "worker-src", "frame-src", "child-src", "manifest-src", "media-src"]);
const LOCAL_SOURCE = /^(?:'self'|'none'|'unsafe-inline'|'nonce-[^']+'|data:|blob:)$/;
/** The directives that load something and allow a source beyond the own origin. `img-src` is out: the profile photo host is a deploy setting. */
function looseCspDirectives(csp: string): string[] {
  return csp
    .split(";")
    .map((part) => part.trim().split(/\s+/))
    .filter(([name, ...sources]) => name && LOADING_DIRECTIVES.has(name) && sources.some((source) => !LOCAL_SOURCE.test(source)))
    .map(([name]) => name as string);
}

const TOKEN = "Zy9_-".repeat(8) + "abc";
const PASSWORD = "Abcdef1!";
const redeem = vi.mocked(authService.redeemLink);

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ActivationPage />
    </QueryClientProvider>,
  );
}

const fillAndSubmit = async (password = PASSWORD, confirm = password) => {
  fireEvent.change(await screen.findByLabelText("Kata sandi baru"), { target: { value: password } });
  fireEvent.change(screen.getByLabelText("Ulangi kata sandi baru"), { target: { value: confirm } });
  fireEvent.click(screen.getByRole("button", { name: "Simpan Kata Sandi" }));
};

beforeEach(() => {
  window.history.replaceState(null, "", `/aktivasi#t=${TOKEN}`);
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

describe("token handling (AA-AC26)", () => {
  it("copies the fragment to memory and removes it before any request", async () => {
    renderPage();
    await screen.findByLabelText("Kata sandi baru");
    expect(window.location.hash).toBe("");
    expect(window.location.pathname).toBe("/aktivasi");
    expect(redeem).not.toHaveBeenCalled();
  });

  it("sends the token from memory in the request body once the form is submitted", async () => {
    redeem.mockResolvedValue({ purpose: "ACTIVATE", account_active: true });
    renderPage();
    await fillAndSubmit();
    await waitFor(() => expect(redeem).toHaveBeenCalledTimes(1));
    expect(redeem.mock.calls[0]?.[0]).toEqual({ token: TOKEN, password: PASSWORD });
  });

  it("refuses a confirm field that differs, and sends nothing", async () => {
    renderPage();
    await fillAndSubmit(PASSWORD, "Abcdef1?");
    expect(await screen.findByText("Kata sandi tidak sama")).toBeTruthy();
    expect(redeem).not.toHaveBeenCalled();
  });

  it("loads nothing in the route, and sets no route header that the middleware would replace", () => {
    expect(Route.options.loader).toBeUndefined();
    expect(Route.options.beforeLoad).toBeUndefined();
    expect(Route.options.headers).toBeUndefined();
  });

  it("sets the document referrer policy by meta tag as a second layer (AA-BR9)", () => {
    const head = (Route.options.head as () => { meta: { name: string; content: string }[] })();
    expect(head.meta).toContainEqual({ name: "referrer", content: "no-referrer" });
  });

  it("holds no third-party origin in the page, the root route, the app stylesheet, or the CSP (AA-BR9)", () => {
    // The browser request recording is a browser check and needs a user yes: this static check covers the sources.
    const files = [
      "src/features/auth/components/activation-page.tsx",
      "src/app/(auth)/aktivasi.tsx",
      "src/app/__root.tsx",
      "src/styles.css",
    ];
    for (const file of files) {
      const source = readFileSync(file, "utf8");
      expect(thirdPartyRefs(source), file).toEqual([]);
      expect(source, file).not.toMatch(/<script|<img|<iframe/);
    }
    // The CSP is the other way to load one: no directive that loads code, style, fonts, or connections names an origin.
    const csp = buildCsp({ nonce: "N", production: true, pathname: "/aktivasi" });
    expect(looseCspDirectives(csp)).toEqual([]);
  });

  it("the static check itself catches an external @import, a protocol-relative url, and a loose CSP directive", () => {
    expect(thirdPartyRefs('@import "//cdn.example/theme.css";')).not.toEqual([]);
    expect(thirdPartyRefs("@import url(//cdn.example/theme.css);")).not.toEqual([]);
    expect(thirdPartyRefs('@import url("https://fonts.example/css");')).not.toEqual([]);
    expect(thirdPartyRefs("@import 'http://cdn.example/a.css';")).not.toEqual([]);
    expect(thirdPartyRefs("a { background: url(//cdn.example/a.png) }")).not.toEqual([]);
    expect(thirdPartyRefs('<link href="//cdn.example/a.css" />')).not.toEqual([]);
    expect(thirdPartyRefs('@import "tailwindcss";')).toEqual([]);
    expect(looseCspDirectives("default-src 'self'; style-src 'self' https:")).toEqual(["style-src"]);
    expect(looseCspDirectives("default-src 'self'; font-src https://fonts.gstatic.com")).toEqual(["font-src"]);
    expect(looseCspDirectives("default-src *")).toEqual(["default-src"]);
    // The `-elem` directives win over `style-src` and `script-src` for a stylesheet and a script element.
    expect(looseCspDirectives("default-src 'self'; style-src-elem https:")).toEqual(["style-src-elem"]);
    expect(looseCspDirectives("default-src 'self'; script-src-elem https://cdn.example")).toEqual(["script-src-elem"]);
    expect(looseCspDirectives("default-src 'self'; style-src-attr *; script-src-attr *")).toEqual(["style-src-attr", "script-src-attr"]);
    expect(looseCspDirectives("default-src 'self'; script-src 'self' 'nonce-abc'; img-src 'self' https:")).toEqual([]);
  });
});

describe("missing fragment (AA-AC10)", () => {
  it("shows the Alert and no form, and sends no request", async () => {
    window.history.replaceState(null, "", "/aktivasi");
    renderPage();
    expect(await screen.findByText("Tautan tidak berlaku. Minta HR membuat tautan baru.")).toBeTruthy();
    expect(screen.queryByLabelText("Kata sandi baru")).toBeNull();
    expect(screen.getByRole("link", { name: "Ke Halaman Masuk" })).toBeTruthy();
    expect(redeem).not.toHaveBeenCalled();
  });

  it("treats a malformed token like a missing one", async () => {
    window.history.replaceState(null, "", "/aktivasi#t=short");
    renderPage();
    expect(await screen.findByText("Tautan tidak berlaku. Minta HR membuat tautan baru.")).toBeTruthy();
  });
});

describe("answers of the API", () => {
  it("422 shows the policy message on the field and keeps the form (AA-AC12)", async () => {
    redeem.mockRejectedValue(new ApiClientError(422, "Validation", { details: [{ path: "password", message: "Kata sandi terlalu umum" }] }));
    renderPage();
    await fillAndSubmit();
    const message = await screen.findByText("Kata sandi terlalu umum");
    const field = screen.getByLabelText("Kata sandi baru");
    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(field.getAttribute("aria-describedby")).toBe(message.id);
    expect(message.id).not.toBe("");
  });

  it("429 shows the warning and keeps the form (AA-AC11)", async () => {
    redeem.mockRejectedValue(new ApiClientError(429, "Too many", { code: "RATE_LIMITED" }));
    renderPage();
    await fillAndSubmit();
    expect(await screen.findByText("Terlalu banyak percobaan. Coba lagi beberapa menit lagi.")).toBeTruthy();
    expect(screen.getByLabelText("Kata sandi baru")).toBeTruthy();
  });

  it("503 shows the warning, keeps the form, and a second send uses the same token (AA-AC31)", async () => {
    redeem
      .mockRejectedValueOnce(new ApiClientError(503, "Down", { code: "SERVICE_UNAVAILABLE" }))
      .mockResolvedValueOnce({ purpose: "RESET", account_active: true });
    renderPage();
    await fillAndSubmit();
    expect(await screen.findByText("Layanan sedang terganggu. Coba lagi sebentar lagi.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Simpan Kata Sandi" }));
    await waitFor(() => expect(redeem).toHaveBeenCalledTimes(2));
    expect(redeem.mock.calls[1]?.[0]).toEqual({ token: TOKEN, password: PASSWORD });
  });

  it("a confirmed 404 hides the form and offers 'Ke Halaman Masuk' (AA-AC10)", async () => {
    redeem.mockRejectedValue(new ApiClientError(404, "Not found", { code: "LINK_INVALID" }));
    renderPage();
    await fillAndSubmit();
    expect(await screen.findByText("Tautan tidak berlaku. Minta HR membuat tautan baru.")).toBeTruthy();
    expect(screen.queryByLabelText("Kata sandi baru")).toBeNull();
    expect(screen.getByRole("link", { name: "Ke Halaman Masuk" })).toBeTruthy();
  });

  it("a confirmed 404 clears both password values from the form state", async () => {
    redeem.mockRejectedValue(new ApiClientError(404, "Not found", { code: "LINK_INVALID" }));
    renderPage();
    await fillAndSubmit();
    await screen.findByText("Tautan tidak berlaku. Minta HR membuat tautan baru.");
    expect(formSpy.current?.getValues("password")).toBe("");
    expect(formSpy.current?.getValues("password_confirm")).toBe("");
  });
});

describe("success (AA-AC5)", () => {
  it("goes to /login?notice=link_done", async () => {
    redeem.mockResolvedValue({ purpose: "ACTIVATE", account_active: true });
    renderPage();
    await fillAndSubmit();
    await waitFor(() => expect(router.navigate).toHaveBeenCalledWith({ to: "/login", search: { notice: "link_done" } }));
  });

  it("goes to /login?notice=link_done_pending when the account is not active yet", async () => {
    redeem.mockResolvedValue({ purpose: "ACTIVATE", account_active: false });
    renderPage();
    await fillAndSubmit();
    await waitFor(() => expect(router.navigate).toHaveBeenCalledWith({ to: "/login", search: { notice: "link_done_pending" } }));
  });
});

describe("unknown outcome after a lost send (AA-AC32)", () => {
  const UNKNOWN = "Kami belum bisa memastikan kata sandi Anda tersimpan.";

  it("shows 'belum dapat dipastikan' with 'Coba Masuk' and 'Kirim Ulang', and hides the form", async () => {
    redeem.mockRejectedValue(new TypeError("Failed to fetch"));
    renderPage();
    await fillAndSubmit();
    expect(await screen.findByText("Penyimpanan belum dapat dipastikan")).toBeTruthy();
    expect(screen.getByText(new RegExp(UNKNOWN))).toBeTruthy();
    expect(screen.getByRole("link", { name: "Coba Masuk" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    expect(screen.queryByLabelText("Kata sandi baru")).toBeNull();
  });

  it("a later 404 shows the same text, not 'Tautan tidak berlaku'", async () => {
    redeem.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockRejectedValueOnce(new ApiClientError(404, "Not found", { code: "LINK_INVALID" }));
    renderPage();
    await fillAndSubmit();
    fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(redeem).toHaveBeenCalledTimes(2));
    expect(redeem.mock.calls[1]?.[0]).toEqual({ token: TOKEN, password: PASSWORD });
    expect(await screen.findByText("Penyimpanan belum dapat dipastikan")).toBeTruthy();
    expect(screen.queryByText(/Tautan tidak berlaku/)).toBeNull();
    expect(screen.getByRole("link", { name: "Coba Masuk" })).toBeTruthy();
  });

  it("'Coba Masuk' opens the sign-in page in a new tab, so this page and 'Kirim Ulang' stay (AA-AC32)", async () => {
    redeem.mockRejectedValue(new TypeError("Failed to fetch"));
    renderPage();
    await fillAndSubmit();
    const link = (await screen.findByRole("link", { name: "Coba Masuk" })) as HTMLAnchorElement;
    expect(link.target).toBe("_blank");
    expect(link.rel).toBe("noopener noreferrer");
    expect(screen.getByText(/kembali ke tab ini dan pilih Kirim Ulang/)).toBeTruthy();
  });

  it("a resend that gets 422 shows the form again with the message on the password field", async () => {
    redeem
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockRejectedValueOnce(new ApiClientError(422, "Validation", { details: [{ path: "password", message: "Kata sandi terlalu umum" }] }));
    renderPage();
    await fillAndSubmit();
    fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
    const message = await screen.findByText("Kata sandi terlalu umum");
    expect(screen.getByLabelText("Kata sandi baru").getAttribute("aria-describedby")).toBe(message.id);
    // The first send may have won: a later 404 still reads as unknown.
    redeem.mockRejectedValueOnce(new ApiClientError(404, "Not found", { code: "LINK_INVALID" }));
    fireEvent.change(screen.getByLabelText("Kata sandi baru"), { target: { value: "Abcdef2!" } });
    fireEvent.change(screen.getByLabelText("Ulangi kata sandi baru"), { target: { value: "Abcdef2!" } });
    fireEvent.click(screen.getByRole("button", { name: "Simpan Kata Sandi" }));
    expect(await screen.findByText("Penyimpanan belum dapat dipastikan")).toBeTruthy();
    expect(screen.queryByText(/Tautan tidak berlaku/)).toBeNull();
  });

  it.each([
    [429, "RATE_LIMITED", "Terlalu banyak percobaan. Coba lagi beberapa menit lagi."],
    [503, "SERVICE_UNAVAILABLE", "Layanan sedang terganggu. Coba lagi sebentar lagi."],
  ])("a resend that gets %i shows the warning on the unknown screen, and 'Kirim Ulang' stays", async (status, code, sentence) => {
    redeem.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockRejectedValueOnce(new ApiClientError(status, "x", { code }));
    renderPage();
    await fillAndSubmit();
    fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
    expect(await screen.findByText(sentence)).toBeTruthy();
    expect(screen.getByText("Penyimpanan belum dapat dipastikan")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    // The same body goes again.
    redeem.mockResolvedValueOnce({ purpose: "ACTIVATE", account_active: true });
    fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(redeem).toHaveBeenCalledTimes(3));
    expect(redeem.mock.calls[2]?.[0]).toEqual({ token: TOKEN, password: PASSWORD });
  });

  it("a resend that succeeds goes to the sign-in page", async () => {
    redeem.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({ purpose: "ACTIVATE", account_active: true });
    renderPage();
    await fillAndSubmit();
    fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(router.navigate).toHaveBeenCalledWith({ to: "/login", search: { notice: "link_done" } }));
  });
});
