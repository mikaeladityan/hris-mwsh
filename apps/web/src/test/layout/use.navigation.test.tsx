// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import type { PropsWithChildren } from "react";
import { describe, expect, it } from "vitest";
import { useNavigation } from "@/components/layout/use.navigation";
import type { SidebarItemConfig } from "@/components/layout/sidebar.config";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMISSIONS } from "@/shared/permissions";

function user(permissions: string[], extra: Partial<AuthUser> = {}): AuthUser {
    return { id: "1", email: "menu@example.com", status: "ACTIVE", role: "staff", permissions,
        profile: { first_name: "Menu", last_name: null, photo: null }, ...extra };
}

function setup(account: AuthUser) {
    const store = createStore();
    store.set(currentUserAtom, account);
    const wrapper = ({ children }: PropsWithChildren) => <Provider store={store}>{children}</Provider>;
    return { ...renderHook(useNavigation, { wrapper }), store };
}

function leaves(items: SidebarItemConfig[]): SidebarItemConfig[] {
    return items.flatMap(item => item.items ? leaves(item.items) : item.url ? [item] : []);
}

const sidebarUrls = (result: ReturnType<typeof setup>["result"]) =>
    result.current.sidebarGroups.flatMap(group => leaves(group.items)).map(item => item.url);

describe("shared navigation visibility", () => {
    it("keeps own-account links and only the Dashboard for a user without keys", () => {
        const { result } = setup(user([]));
        expect(result.current.accountItems.map(item => item.url)).toEqual(["/me", "/me/address"]);
        expect(sidebarUrls(result)).toEqual(["/"]);
    });

    it("updates visible menus after permission changes", () => {
        const { result, store } = setup(user([]));
        act(() => store.set(currentUserAtom, user([PERMISSIONS.system.accountAssign, PERMISSIONS.activityLog.read])));
        expect(result.current.accountItems.map(item => item.url)).toContain("/settings");
        expect(sidebarUrls(result)).toEqual(["/", "/settings", "/activity-log"]);
        act(() => store.set(currentUserAtom, user([])));
        expect(result.current.accountItems.map(item => item.url)).not.toContain("/settings");
    });

    it.each([{ is_system: true }, { permissions: ["*"] }, { role: "developer" }])("preserves bypass permissions %o", extra => {
        const { result } = setup(user([], extra));
        expect(result.current.accountItems.map(item => item.url)).toContain("/settings");
        expect(sidebarUrls(result)).toEqual(["/", "/employee", "/organization/contracts/expiring", "/announcement",
            "/calendar", "/calendar/changes", "/calendar/source", "/privacy-notice", "/user", "/settings",
            "/master-data/companies", "/master-data/assignment-types", "/master-data/contract-types",
            "/master-data/day-types", "/master-data/privacy-change-categories", "/system-settings", "/activity-log"]);
    });
});
