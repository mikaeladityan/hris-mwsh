// T26: the shell rule (BR26, ADR 0039 §4, §5). `employee_id` and the backoffice destinations pick the landing. The rule is UX
// only: the API `RequirePerm` stays the authority (FS01).
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ACCOUNT_CHANGE_PASSWORD_PATH,
  CHANGE_PASSWORD_PATH,
  EMPLOYEE_LANDING_PATH,
  changePasswordPathFor,
  hasBackofficeDestination,
  landingPathFor,
} from "@/features/auth/auth.landing";
import type { AuthUser, ResponseAuthMeDTO } from "@/features/auth/auth.schema";
import * as authService from "@/features/auth/auth.service";
import { resolveShell, shellRedirect } from "@/features/auth/auth.shell";
import { PERMISSIONS } from "@/shared/permissions";

const EMPLOYEE_ID = "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70";

const user = (over: Partial<AuthUser> = {}): AuthUser => ({
  id: "acc-1",
  email: "acc-1@example.com",
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: "Mika", last_name: null, photo: null },
  ...over,
});

describe("hasBackofficeDestination: a sidebar destination that a key opens (BR26)", () => {
  it("is false for an account with no key: the Dashboard item has no gate and does not count", () => {
    expect(hasBackofficeDestination(user())).toBe(false);
  });

  it("is true when one key opens one sidebar item", () => {
    expect(hasBackofficeDestination(user({ permissions: [PERMISSIONS.employee.read] }))).toBe(true);
  });

  it("is true for a system position, which bypasses every key", () => {
    expect(hasBackofficeDestination(user({ is_system: true }))).toBe(true);
  });

  it("is true when the account can start act-as, which opens Manajemen User without a key", () => {
    expect(hasBackofficeDestination(user(), { canStartActAs: true })).toBe(true);
  });

  it("is false for a key that opens no sidebar item", () => {
    expect(hasBackofficeDestination(user({ permissions: ["unknown:key"] }))).toBe(false);
  });
});

describe("landingPathFor (BR26)", () => {
  it("AC49: an account with employee:read and an employee_id lands on /", () => {
    expect(landingPathFor(user({ permissions: [PERMISSIONS.employee.read], employee_id: EMPLOYEE_ID }))).toBe("/");
  });

  it("AC50: an account with no backoffice destination and an employee_id lands on /me/schedule", () => {
    expect(landingPathFor(user({ employee_id: EMPLOYEE_ID }))).toBe(EMPLOYEE_LANDING_PATH);
    expect(EMPLOYEE_LANDING_PATH).toBe("/me/schedule");
  });

  it("AC51: an account with neither lands on / as today, for null and a missing field", () => {
    expect(landingPathFor(user({ employee_id: null }))).toBe("/");
    expect(landingPathFor(user())).toBe("/");
  });

  it("defensive: the client treats an empty employee_id like none (the API never sends it)", () => {
    expect(landingPathFor(user({ employee_id: "" }))).toBe("/");
  });

  it("a backoffice account without an employee_id lands on /", () => {
    expect(landingPathFor(user({ permissions: [PERMISSIONS.employee.read] }))).toBe("/");
  });

  it("no permission key selects the employee shell: only employee_id and the destinations decide", () => {
    expect(landingPathFor(user({ permissions: ["unknown:key"], employee_id: EMPLOYEE_ID }))).toBe("/me/schedule");
  });
});

describe("changePasswordPathFor (AC59, ADR 0039 §5)", () => {
  it("an account with an employee_id changes the password in the employee shell", () => {
    expect(changePasswordPathFor(user({ employee_id: EMPLOYEE_ID }))).toBe(CHANGE_PASSWORD_PATH);
    expect(CHANGE_PASSWORD_PATH).toBe("/me/change-password");
  });

  it("an account without one changes it in the backoffice layout", () => {
    expect(changePasswordPathFor(user())).toBe(ACCOUNT_CHANGE_PASSWORD_PATH);
    expect(changePasswordPathFor(user({ employee_id: null }))).toBe("/account/change-password");
  });

  it("an unknown account (no /me answer yet) keeps the employee shell path", () => {
    expect(changePasswordPathFor(null)).toBe(CHANGE_PASSWORD_PATH);
  });
});

const account = (over: Partial<ResponseAuthMeDTO["account"]> = {}): ResponseAuthMeDTO["account"] => ({
  id: "acc-1",
  email: "acc-1@example.com",
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: "Mika", last_name: null, photo: null },
  created_at: "2026-01-01T00:00:00.000Z",
  ...over,
});

describe("resolveShell applies the shell rule", () => {
  let store: ReturnType<typeof createStore>;
  let queryClient: QueryClient;

  beforeEach(() => {
    store = createStore();
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  });
  afterEach(() => vi.restoreAllMocks());

  const answers = (over: Partial<ResponseAuthMeDTO["account"]>) =>
    vi.spyOn(authService, "me").mockResolvedValue({ account: account(over) });

  it("AC50: an employee-only account on / gets the employee landing outcome", async () => {
    answers({ employee_id: EMPLOYEE_ID });
    expect(await resolveShell(store, queryClient, "/")).toBe("employee-landing");
  });

  it("AC49: a backoffice account with an employee_id stays on /", async () => {
    answers({ employee_id: EMPLOYEE_ID, permissions: [PERMISSIONS.employee.read] });
    expect(await resolveShell(store, queryClient, "/")).toBe("ready");
  });

  it("AC51: an account with neither stays on /", async () => {
    answers({ employee_id: null });
    expect(await resolveShell(store, queryClient, "/")).toBe("ready");
  });

  it("the landing applies to / only: another path of an employee-only account is not redirected", async () => {
    answers({ employee_id: EMPLOYEE_ID });
    expect(await resolveShell(store, queryClient, "/employee")).toBe("ready");
    expect(await resolveShell(store, queryClient, "/me")).toBe("ready");
  });

  it("the landing needs a path: the sign-in route (no path) never redirects", async () => {
    answers({ employee_id: EMPLOYEE_ID });
    expect(await resolveShell(store, queryClient)).toBe("ready");
  });

  it("AC59: a flagged account with an employee_id goes to /me/change-password from any page, also from /", async () => {
    answers({ employee_id: EMPLOYEE_ID, must_change_password: true });
    expect(await resolveShell(store, queryClient, "/")).toBe("change-password");
    expect(await resolveShell(store, queryClient, "/employee")).toBe("change-password");
  });

  it("AC59: a flagged account without an employee_id goes to /account/change-password", async () => {
    answers({ must_change_password: true });
    expect(await resolveShell(store, queryClient, "/")).toBe("account-change-password");
    expect(await resolveShell(store, queryClient, "/me/change-password")).toBe("account-change-password");
  });

  it("AC59: each kind of account stays on its own change-password page: no redirect loop", async () => {
    answers({ employee_id: EMPLOYEE_ID, must_change_password: true });
    expect(await resolveShell(store, queryClient, "/me/change-password")).toBe("ready");
    const other = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    answers({ must_change_password: true });
    expect(await resolveShell(createStore(), other, "/account/change-password")).toBe("ready");
  });

  it("an employee-only account with the flag is sent to change the password before the landing", async () => {
    answers({ employee_id: EMPLOYEE_ID, must_change_password: true });
    expect(await resolveShell(store, queryClient, "/")).toBe("change-password");
  });
});

describe("shellRedirect for the new outcomes", () => {
  it("sends the employee landing to /me/schedule and copies no request path", () => {
    expect(shellRedirect("employee-landing", "/?next=/employee")).toEqual({ to: "/me/schedule" });
  });

  it("sends the backoffice change-password outcome to the fixed account path (FS04)", () => {
    expect(shellRedirect("account-change-password", "/employee?search=budi")).toEqual({ to: "/account/change-password" });
  });

  it("keeps the employee change-password path fixed", () => {
    expect(shellRedirect("change-password", "/employee")).toEqual({ to: "/me/change-password" });
  });
});
