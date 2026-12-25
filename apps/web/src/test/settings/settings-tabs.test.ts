import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { SETTINGS_TABS, canSaveNameTidy, canSaveQuietHours, firstAllowedSettingsTab } from "@/features/settings/settings-access";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

describe("Settings tabs (ui.md → delta Tab Jam Tenang)", () => {
    it("lists the tab Jam Tenang for settings:read on its own route", () => {
        const tab = SETTINGS_TABS.find((entry) => entry.key === "quiet-hours");

        expect(tab).toEqual({
            key: "quiet-hours",
            title: "Jam Tenang",
            to: "/system-settings/quiet-hours",
            perm: PERMISSIONS.settings.read,
        });
    });

    it("lists the tab Perapian Nama last, for settings:read, on a path that equals its key (ui.md → Name tidy-up page)", () => {
        const tab = SETTINGS_TABS.at(-1);

        expect(tab).toEqual({
            key: "name-tidy",
            title: "Perapian Nama",
            to: "/system-settings/name-tidy",
            perm: PERMISSIONS.settings.read,
        });
        expect(SETTINGS_TABS.map((entry) => entry.title)).toEqual([
            "Parameter",
            "Persetujuan",
            "Workflow",
            "Template",
            "Jam Tenang",
            "Perapian Nama",
        ]);
    });

    it("keeps Parameter as the first tab that an account with settings:read opens", () => {
        const store = createStore();
        store.set(currentUserAtom, user([PERMISSIONS.settings.read]));

        expect(firstAllowedSettingsTab(store)).toBe("/system-settings/parameters");
    });
});

describe("canSaveNameTidy (AC169)", () => {
    const has = (held: PermissionKey[]) => (key: PermissionKey) => held.includes(key);

    it("needs settings:manage and company:access:all, because the value is global", () => {
        expect(canSaveNameTidy(has([PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll]))).toBe(true);
        expect(canSaveNameTidy(has([PERMISSIONS.settings.manage]))).toBe(false);
        expect(canSaveNameTidy(has([PERMISSIONS.company.accessAll]))).toBe(false);
        expect(canSaveNameTidy(has([PERMISSIONS.settings.read]))).toBe(false);
    });
});

describe("canSaveQuietHours (AC93)", () => {
    const has = (held: PermissionKey[]) => (key: PermissionKey) => held.includes(key);

    it("needs settings:manage and company:access:all, because the value is global", () => {
        expect(canSaveQuietHours(has([PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll]))).toBe(true);
        expect(canSaveQuietHours(has([PERMISSIONS.settings.manage]))).toBe(false);
        expect(canSaveQuietHours(has([PERMISSIONS.company.accessAll]))).toBe(false);
        expect(canSaveQuietHours(has([PERMISSIONS.settings.read]))).toBe(false);
    });
});
