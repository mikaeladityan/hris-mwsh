/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";

describe("MutationOutcomeNotice", () => {
    test("renders the warning message as an alert and runs its action", () => {
        const onAction = vi.fn();
        render(
            <MutationOutcomeNotice
                title="Status penyimpanan belum pasti"
                description="Server belum memberi jawaban yang dapat dibaca."
                actionLabel="Periksa Data"
                onAction={onAction}
            />,
        );

        expect(screen.getByRole("alert").textContent).toContain("Status penyimpanan belum pasti");
        expect(screen.getByRole("alert").textContent).toContain("Server belum memberi jawaban yang dapat dibaca.");
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        expect(onAction).toHaveBeenCalledOnce();
    });

    test("supports a body-only notice and disables its action while it runs", () => {
        const onAction = vi.fn();
        render(
            <MutationOutcomeNotice
                description="Pengiriman tersimpan. Data terbaru gagal dimuat."
                actionLabel="Muat Ulang"
                onAction={onAction}
                disabled
            />,
        );

        expect(screen.getByRole("alert").textContent).toContain("Pengiriman tersimpan. Data terbaru gagal dimuat.");
        expect(screen.queryByText("Status penyimpanan belum pasti")).toBeNull();
        expect(screen.getByRole("button", { name: "Muat Ulang" }).hasAttribute("disabled")).toBe(true);
    });

    test("merges a caller className onto the alert", () => {
        render(<MutationOutcomeNotice className="mt-4 rounded-lg" actionLabel="Periksa Data" onAction={vi.fn()} />);
        expect(screen.getByRole("alert").className).toContain("mt-4");
        expect(screen.getByRole("alert").className).toContain("rounded-lg");
        expect(screen.getByRole("alert").className).not.toContain("rounded-md");
    });
});
