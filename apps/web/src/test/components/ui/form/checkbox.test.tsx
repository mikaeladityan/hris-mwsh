// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { useForm, FormProvider } from "react-hook-form";
import { CheckboxForm } from "@/components/ui/form/checkbox";

type FormValues = {
    enabled: boolean;
};

function CheckboxHarness({ error }: { error?: { message?: string } }) {
    const form = useForm<FormValues>({ defaultValues: { enabled: false } });

    return (
        <FormProvider {...form}>
            <CheckboxForm name="enabled" control={form.control} label="Aktif" error={error} />
        </FormProvider>
    );
}

describe("CheckboxForm accessibility", () => {
    test("associates a visible error with the invalid checkbox", () => {
        render(<CheckboxHarness error={{ message: "Wajib diisi" }} />);

        const checkbox = screen.getByRole("checkbox", { name: "Aktif" });
        const error = screen.getByRole("alert");

        expect(checkbox.getAttribute("aria-invalid")).toBe("true");
        expect(checkbox.getAttribute("aria-describedby")).toBe(error.id);
        expect(error.textContent).toBe("Wajib diisi");
    });

    test("draws a square box, never a circle that looks like a radio button", () => {
        render(<CheckboxHarness />);

        const checkbox = screen.getByRole("checkbox", { name: "Aktif" });

        expect(checkbox.className).not.toMatch(/rounded-(lg|xl|2xl|3xl|full)\b/);
        expect(checkbox.className).toMatch(/\brounded-(sm|md|\[\d+px\])/);
    });

    test("does not describe the checkbox when the error has no message", () => {
        render(<CheckboxHarness error={{}} />);

        const checkbox = screen.getByRole("checkbox", { name: "Aktif" });

        expect(checkbox.getAttribute("aria-invalid")).not.toBe("true");
        expect(checkbox.hasAttribute("aria-describedby")).toBe(false);
        expect(screen.queryByRole("alert")).toBeNull();
    });
});
