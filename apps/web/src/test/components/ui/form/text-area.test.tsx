/** @vitest-environment jsdom */
import { render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { describe, expect, it } from "vitest";
import { TextareaForm } from "@/components/ui/form/text.area";

function Harness({ error, describedBy }: { error?: { message?: string }; describedBy?: string }) {
    const form = useForm({ defaultValues: { reason: "" } });
    return <TextareaForm name="reason" control={form.control} label="Alasan" error={error} aria-describedby={describedBy} />;
}

describe("TextareaForm accessibility", () => {
    it("marks the field invalid and refers to the error message while it shows", () => {
        render(<Harness error={{ message: "Alasan terlalu pendek" }} />);

        const field = screen.getByRole("textbox", { name: "Alasan" });
        expect(field.getAttribute("aria-invalid")).toBe("true");
        expect(field.getAttribute("aria-describedby")).toBe("reason-error");
        expect(screen.getByText("Alasan terlalu pendek").id).toBe("reason-error");
    });

    it("keeps the description of the caller next to the error message id", () => {
        render(<Harness error={{ message: "Alasan terlalu pendek" }} describedBy="reason-hint" />);

        const ids = (screen.getByRole("textbox", { name: "Alasan" }).getAttribute("aria-describedby") ?? "").split(" ");
        expect(ids).toEqual(["reason-hint", "reason-error"]);
    });

    it("keeps only the description of the caller, and no invalid mark, without an error", () => {
        render(<Harness describedBy="reason-hint" />);

        const field = screen.getByRole("textbox", { name: "Alasan" });
        expect(field.getAttribute("aria-describedby")).toBe("reason-hint");
        expect(field.getAttribute("aria-invalid")).toBeNull();
    });
});
