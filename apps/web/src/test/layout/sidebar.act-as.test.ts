// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { createElement, type PropsWithChildren } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useNavigation } from "@/components/layout/use.navigation";
import {
  SIDEBAR_GROUPS,
  filterSidebarGroups,
  type PermPredicate,
  type SidebarGroupConfig,
  type SidebarItemConfig,
} from "@/components/layout/sidebar.config";
import { actAsCanStartAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMISSIONS } from "@/shared/permissions";

const MENU_TITLE = "Manajemen User";

function canFrom(perms: string[]): PermPredicate {
  const set = new Set(perms);
  return (perm) => (Array.isArray(perm) ? perm : [perm]).some((key) => set.has(key));
}

function leaves(items: SidebarItemConfig[]): SidebarItemConfig[] {
  return items.flatMap((item) => (item.items ? leaves(item.items) : item.url ? [item] : []));
}

function titles(groups: SidebarGroupConfig[]): string[] {
  return groups.flatMap((group) => leaves(group.items)).map((item) => item.title ?? "");
}

afterEach(() => vi.clearAllMocks());

describe("sidebar item Manajemen User (AC25, AC27 UX)", () => {
  it("is hidden without user:read and without the act-as capability", () => {
    expect(titles(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([])))).not.toContain(MENU_TITLE);
  });

  it("shows with user:read", () => {
    expect(titles(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.user.read])))).toContain(MENU_TITLE);
  });

  it("shows without user:read when the caller can start act-as", () => {
    const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([]), { canStartActAs: true });

    expect(titles(groups)).toContain(MENU_TITLE);
  });

  it("does not open other gated items for the act-as capability", () => {
    const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([]), { canStartActAs: true });

    expect(titles(groups)).toEqual(["Dashboard", MENU_TITLE]);
  });
});

describe("useNavigation with the act-as capability", () => {
  function user(permissions: string[]): AuthUser {
    return {
      id: "1",
      email: "menu@example.com",
      status: "ACTIVE",
      role: "staff",
      permissions,
      profile: { first_name: "Menu", last_name: null, photo: null },
    };
  }

  function setup(account: AuthUser) {
    const store = createStore();
    store.set(currentUserAtom, account);
    const wrapper = ({ children }: PropsWithChildren) => createElement(Provider, { store }, children);
    return { ...renderHook(useNavigation, { wrapper }), store };
  }

  it("adds the menu item when the store says can_start, and removes it again when it turns false", () => {
    const { result, store } = setup(user([]));
    expect(titles(result.current.sidebarGroups)).not.toContain(MENU_TITLE);

    act(() => store.set(actAsCanStartAtom, true));
    expect(titles(result.current.sidebarGroups)).toContain(MENU_TITLE);

    act(() => store.set(actAsCanStartAtom, false));
    expect(titles(result.current.sidebarGroups)).not.toContain(MENU_TITLE);
  });
});
