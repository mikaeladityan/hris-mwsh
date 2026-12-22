// @vitest-environment jsdom
import { isNotFound, isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import { Route as ShellRoute } from "@/app/(application)/system-settings/route";
import { Route as IndexRoute } from "@/app/(application)/system-settings/index";
import { Route as ParametersRoute } from "@/app/(application)/system-settings/parameters/index";
import { Route as ParameterDetailRoute } from "@/app/(application)/system-settings/parameters/$key/index";
import { Route as VersionNewRoute } from "@/app/(application)/system-settings/parameters/$key/versions/new";
import { Route as VersionEditRoute } from "@/app/(application)/system-settings/parameters/$key/versions/$versionId/edit";
import { Route as ApprovalsRoute } from "@/app/(application)/system-settings/approvals/index";
import { Route as ApprovalDetailRoute } from "@/app/(application)/system-settings/approvals/$changeId";
import { Route as WorkflowsRoute } from "@/app/(application)/system-settings/workflows/index";
import { Route as WorkflowDetailRoute } from "@/app/(application)/system-settings/workflows/$key/index";
import { Route as WorkflowVersionNewRoute } from "@/app/(application)/system-settings/workflows/$key/versions/new";
import { Route as TemplatesRoute } from "@/app/(application)/system-settings/templates/index";
import { Route as TemplateDetailRoute } from "@/app/(application)/system-settings/templates/$key/index";
import { Route as MasterDataRoute } from "@/app/(application)/master-data/$list";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { firstApprovalTab, firstAllowedSettingsTab } from "@/features/settings/settings-access";
import { PERMISSIONS } from "@/shared/permissions";

const user = (permissions: string[], extra: Partial<AuthUser> = {}): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null }, ...extra,
});
const storeOf = (account: AuthUser) => {
    const store = createStore();
    store.set(currentUserAtom, account);
    return store;
};
const context = (account: AuthUser, params: Record<string, string> = {}) =>
    ({ context: { store: storeOf(account) }, params }) as never;

type Guarded = { options: { beforeLoad?: (args: never) => unknown } };
const run = (route: Guarded, args: never) => route.options.beforeLoad?.(args);
const redirectOf = (route: Guarded, args: never): string | undefined => {
    try {
        run(route, args);
    } catch (error) {
        if (isRedirect(error)) return error.options.to as string;
        throw error;
    }
    return undefined;
};

const READ = PERMISSIONS.settings.read;
const MANAGE = PERMISSIONS.settings.manage;
const APPROVE = PERMISSIONS.settings.approve;
const MASTER = PERMISSIONS.masterData.manage;

const readRoutes: [string, Guarded][] = [
    ["parameters", ParametersRoute],
    ["parameter detail", ParameterDetailRoute],
    ["approvals", ApprovalsRoute],
    ["approval detail", ApprovalDetailRoute],
    ["workflows", WorkflowsRoute],
    ["workflow detail", WorkflowDetailRoute],
    ["templates", TemplatesRoute],
    ["template detail", TemplateDetailRoute],
];
const manageRoutes: [string, Guarded][] = [
    ["version form (new)", VersionNewRoute],
    ["version form (edit)", VersionEditRoute],
    ["workflow version form", WorkflowVersionNewRoute],
];

describe("Pengaturan shell guard (FS01)", () => {
    it("lets settings:read in", () => {
        expect(redirectOf(ShellRoute, context(user([READ])))).toBeUndefined();
    });

    it.each([
        ["a user reader", [PERMISSIONS.user.read]],
        ["a manager without read", [MANAGE]],
        ["a master data manager without settings:read (BR38)", [MASTER]],
        ["a user without keys", []],
    ])("redirects %s away", (_, permissions) => {
        expect(redirectOf(ShellRoute, context(user(permissions)))).toBe("/");
    });

    it("does not redirect before the user is loaded (session bootstrap, FQ04)", () => {
        expect(redirectOf(ShellRoute, { context: { store: createStore() }, params: {} } as never)).toBeUndefined();
    });

    it("keeps the super admin bypass", () => {
        expect(redirectOf(ShellRoute, context(user([], { is_system: true })))).toBeUndefined();
    });
});

describe("child route guards (FS01)", () => {
    it.each(readRoutes)("%s needs settings:read", (_, route) => {
        expect(redirectOf(route, context(user([READ])))).toBeUndefined();
        expect(redirectOf(route, context(user([MASTER])))).toBe("/");
        expect(redirectOf(route, context(user([])))).toBe("/");
    });

    it.each(manageRoutes)("%s needs settings:manage", (_, route) => {
        expect(redirectOf(route, context(user([MANAGE])))).toBeUndefined();
        expect(redirectOf(route, context(user([READ])))).toBe("/");
    });

    it("master data needs master-data:manage and a known list (AC53, AC57)", () => {
        for (const list of ["companies", "locations", "location-types", "employee-types", "work-arrangements", "assignment-types", "status-change-reasons", "day-types", "privacy-change-categories"]) {
            expect(redirectOf(MasterDataRoute, context(user([MASTER]), { list }))).toBeUndefined();
        }
        expect(redirectOf(MasterDataRoute, context(user([READ]), { list: "companies" }))).toBe("/");
        expect(() => run(MasterDataRoute, context(user([MASTER]), { list: "positions" }))).toThrow();
        try {
            run(MasterDataRoute, context(user([MASTER]), { list: "positions" }));
        } catch (error) {
            expect(isNotFound(error)).toBe(true);
        }
    });
});

describe("index redirect", () => {
    it.each([
        ["settings:read", [READ], "/system-settings/parameters"],
        ["both keys", [READ, MASTER], "/system-settings/parameters"],
    ])("sends %s to the first allowed tab", (_, permissions, target) => {
        expect(redirectOf(IndexRoute, context(user(permissions)))).toBe(target);
        expect(firstAllowedSettingsTab(storeOf(user(permissions)))).toBe(target);
    });

    it.each([
        ["an account without a key", []],
        ["master-data:manage only", [MASTER]],
    ])("sends %s to the dashboard", (_, permissions) => {
        expect(redirectOf(IndexRoute, context(user(permissions)))).toBe("/");
        expect(firstAllowedSettingsTab(storeOf(user(permissions)))).toBeNull();
    });

    it("does not redirect before the user is loaded", () => {
        expect(firstAllowedSettingsTab(createStore())).toBeNull();
        expect(redirectOf(IndexRoute, { context: { store: createStore() }, params: {} } as never)).toBeUndefined();
    });
});

describe("approvals default tab", () => {
    it.each([
        [[APPROVE, MANAGE, READ], "mine"],
        [[MANAGE, READ], "submitted"],
        [[READ], "pending"],
    ])("%j opens %s", (permissions, tab) => {
        expect(firstApprovalTab(storeOf(user(permissions)))).toBe(tab);
    });
});

describe("search params (FD04, ui.md → List state in the URL)", () => {
    const validate = (route: unknown, search: Record<string, unknown>) =>
        (route as { options: { validateSearch: (search: Record<string, unknown>) => unknown } }).options.validateSearch(search);

    it("parameters keeps its filters and drops unknown keys", () => {
        expect(validate(ParametersRoute, { search: "rate", sensitive: "true", page: 3, junk: 1 })).toEqual({ search: "rate", sensitive: true });
    });

    it("parameter detail defaults the section and falls back on a bad value", () => {
        expect(validate(ParameterDetailRoute, {})).toEqual({ section: "versions" });
        expect(validate(ParameterDetailRoute, { section: "history", status: "scheduled" })).toEqual({ section: "history", status: "scheduled" });
        expect(validate(ParameterDetailRoute, { section: "nope", scope_level: "planet" })).toEqual({ section: "versions" });
    });

    it("approvals keeps the tab, workflows and templates keep search and kind", () => {
        expect(validate(ApprovalsRoute, { tab: "decided" })).toEqual({ tab: "decided" });
        expect(validate(ApprovalsRoute, { tab: "x" })).toEqual({});
        expect(validate(WorkflowsRoute, { search: "cuti" })).toEqual({ search: "cuti" });
        expect(validate(TemplatesRoute, { search: "a", kind: "notification" })).toEqual({ search: "a", kind: "notification" });
    });

    it("master data defaults active to true and reads company_id", () => {
        const id = "aaaaaaaa-0000-0000-0000-000000000002";
        expect(validate(MasterDataRoute, {})).toEqual({ active: true });
        expect(validate(MasterDataRoute, { active: "false", company_id: id })).toEqual({ active: false, company_id: id });
    });
});
