/** @vitest-environment jsdom */
// T60: the menu item "Impor Hari (CSV)" in "Lainnya" (calendar/ui.md → Where the import starts; C-AC69).
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ navigate: vi.fn() }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => mocks.navigate,
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { EntryImportMenu } from "@/features/calendar/components/entry-import-menu";

const userWith = (permissions: string[]): AuthUser => ({
  id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
  profile: { first_name: "Mika", last_name: null, photo: null },
});

function renderMenu(permissions: string[]) {
  const store = createStore();
  store.set(currentUserAtom, userWith(permissions));
  return render(
    <JotaiProvider store={store}>
      <EntryImportMenu />
    </JotaiProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("EntryImportMenu", () => {
  it("shows nothing without calendar:manage", () => {
    renderMenu(["calendar:read"]);
    expect(screen.queryByRole("button", { name: /Lainnya/ })).toBeNull();
  });

  it("opens the import page from the item with calendar:manage", async () => {
    renderMenu(["calendar:read", "calendar:manage"]);
    fireEvent.pointerDown(screen.getByRole("button", { name: /Lainnya/ }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Impor Hari (CSV)" }));
    expect(mocks.navigate).toHaveBeenCalledWith({ to: "/calendar/changes/import" });
  });
});
