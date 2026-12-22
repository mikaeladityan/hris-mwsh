/** @vitest-environment jsdom */
// T42: the dialog "Ajukan versi ini?" (privacy-notice/ui.md → Dialogs; P-AC2). Real dialog and `ConfirmDialog`; no fakes.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { NoticeSubmitDialog } from "@/features/privacy-notice/components/notice-dialogs";
import { PERMISSIONS } from "@/shared/permissions";

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("NoticeSubmitDialog", () => {
    const steps = [
        { step_order: 1, approver_permission: PERMISSIONS.privacyNotice.reviewSecurity },
        { step_order: 2, approver_permission: PERMISSIONS.privacyNotice.approve },
    ];

    it("P-AC2 names the steps in order and warns that the text becomes read-only", () => {
        render(<NoticeSubmitDialog open onOpenChange={vi.fn()} steps={steps} onConfirm={vi.fn()} />);
        const dialog = screen.getByRole("dialog");
        expect(dialog.textContent).toContain("Ajukan versi ini?");
        expect(dialog.textContent).toMatch(/1\..*>\s*2\./);
        expect(dialog.textContent).toContain("teks tidak bisa diubah");
    });

    it("P-AC2 sends nothing until Ajukan is pressed, and Ajukan runs the confirm once", async () => {
        const onConfirm = vi.fn().mockResolvedValue(undefined);
        render(<NoticeSubmitDialog open onOpenChange={vi.fn()} steps={steps} onConfirm={onConfirm} />);
        expect(onConfirm).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
    });

    it("says so when the flow has no step", () => {
        render(<NoticeSubmitDialog open onOpenChange={vi.fn()} steps={[]} onConfirm={vi.fn()} />);
        expect(screen.getByRole("dialog").textContent).toContain("belum ada langkah");
    });
});
