import { describe, expect, it } from "vitest";
import {
    APPROVAL_TABS,
    approvalTabFilters,
    formatChangeValue,
    resolveApprovalTab,
    visibleApprovalTabs,
} from "@/features/settings/approval/approval-tabs";
import { PERMISSIONS } from "@/shared/permissions";

const holder = (...keys: string[]) => (key: string) => keys.includes(key);

describe("approval tabs by permission (ui.md → Worklist)", () => {
    it("lists the four tabs in the order of ui.md", () => {
        expect(APPROVAL_TABS.map((tab) => tab.key)).toEqual(["mine", "submitted", "pending", "decided"]);
        expect(APPROVAL_TABS.map((tab) => tab.title)).toEqual(["Menunggu Saya", "Diajukan Saya", "Semua Menunggu", "Selesai"]);
    });

    it("shows only the read tabs to a viewer", () => {
        const tabs = visibleApprovalTabs(holder(PERMISSIONS.settings.read));
        expect(tabs.map((tab) => tab.key)).toEqual(["pending", "decided"]);
    });

    it("adds Diajukan Saya for a maker and Menunggu Saya for a checker", () => {
        expect(visibleApprovalTabs(holder(PERMISSIONS.settings.read, PERMISSIONS.settings.manage)).map((t) => t.key)).toEqual([
            "submitted",
            "pending",
            "decided",
        ]);
        expect(visibleApprovalTabs(holder(PERMISSIONS.settings.read, PERMISSIONS.settings.approve)).map((t) => t.key)).toEqual([
            "mine",
            "pending",
            "decided",
        ]);
    });

    it("uses the URL tab when the account may see it, else the first visible tab", () => {
        const viewer = visibleApprovalTabs(holder(PERMISSIONS.settings.read));
        expect(resolveApprovalTab("decided", viewer)).toBe("decided");
        expect(resolveApprovalTab("mine", viewer)).toBe("pending");
        expect(resolveApprovalTab(undefined, viewer)).toBe("pending");
        const checker = visibleApprovalTabs(holder(PERMISSIONS.settings.read, PERMISSIONS.settings.approve));
        expect(resolveApprovalTab(undefined, checker)).toBe("mine");
    });

    it("maps each tab to the filters of the API", () => {
        expect(approvalTabFilters("mine")).toEqual({ status: "pending", assigned_to_me: true });
        expect(approvalTabFilters("submitted")).toEqual({ made_by_me: true });
        expect(approvalTabFilters("pending")).toEqual({ status: "pending" });
        expect(approvalTabFilters("decided")).toEqual({ status: "decided" });
    });
});

describe("formatChangeValue", () => {
    it("shows a scalar with the display rules of a parameter value", () => {
        expect(formatChangeValue(true)).toBe("Ya");
        expect(formatChangeValue(null)).toBe("—");
        expect(formatChangeValue("Halo")).toBe("Halo");
    });

    it("shows an object or a list as indented plain text", () => {
        expect(formatChangeValue({ title: "Judul" })).toBe('{\n  "title": "Judul"\n}');
        expect(formatChangeValue([{ order: 1 }])).toBe('[\n  {\n    "order": 1\n  }\n]');
    });
});
