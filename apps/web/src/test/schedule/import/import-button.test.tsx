/** @vitest-environment jsdom */
// T51: the entry `Impor CSV` on `/schedule/assignments` (schedule/ui.md → Impor Penetapan, Entry). Shown by `<Can>` for `schedule:manage`.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
}));

import { AssignmentImportButton } from "@/features/schedule/import/components/assignment-import-button";

const user = (permissions: string[]): AuthUser => ({
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "STAFF",
  permissions,
  profile: { first_name: "Mika", last_name: null, photo: null },
});

function renderAs(permissions: string[]) {
  const store = createStore();
  store.set(currentUserAtom, user(permissions));
  return render(
    <JotaiProvider store={store}>
      <AssignmentImportButton />
    </JotaiProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("Impor CSV entry button", () => {
  it("shows for schedule:manage and opens the import page", () => {
    renderAs(["schedule:read", "schedule:manage"]);
    fireEvent.click(screen.getByRole("button", { name: "Impor CSV" }));
    expect(navigate).toHaveBeenCalledWith({ to: "/schedule/assignments/import" });
  });

  it.each([["schedule:read"], ["schedule:read", "schedule:roster:manage"]])("is hidden without schedule:manage (%s)", (...permissions) => {
    renderAs(permissions);
    expect(screen.queryByRole("button", { name: "Impor CSV" })).toBeNull();
  });
});
