/** @vitest-environment jsdom */
// LF-BR2 (issue #133): before the page script runs, the sign-in form must not send its fields in the URL.
// `renderToString` runs no effect, so its output equals the server HTML that the browser shows before hydration.
import { cleanup, render, screen } from "@testing-library/react";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/auth/use.auth", () => ({
  useFormAuth: () => ({ login: { mutateAsync: vi.fn(), error: null, isPending: false } }),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
  useRouter: () => ({ invalidate: vi.fn() }),
}));

import { LoginForm } from "@/features/auth/components/login-form";

afterEach(cleanup);

function serverHtml(): Document {
  return new DOMParser().parseFromString(renderToString(<LoginForm />), "text/html");
}

describe("LoginForm before hydration (issue #133)", () => {
  it("LF-AC3: the server HTML form posts, so a native submit never puts a value in the URL", () => {
    const form = serverHtml().querySelector("form");
    expect(form).not.toBeNull();
    expect(form?.getAttribute("method")).toBe("post");
  });

  it("LF-AC3: the server HTML submit button is disabled, so a click or the Enter key submits nothing", () => {
    const submit = serverHtml().querySelector('button[type="submit"]');
    expect(submit).not.toBeNull();
    expect(submit?.hasAttribute("disabled")).toBe(true);
  });

  it("LF-AC4: after the page script runs, the submit button is enabled", async () => {
    render(<LoginForm />);
    const button = (await screen.findByRole("button", { name: /Masuk ke Sistem/ })) as HTMLButtonElement;
    expect(button.disabled).toBe(false);
  });
});
