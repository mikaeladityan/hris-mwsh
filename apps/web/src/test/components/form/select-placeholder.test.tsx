/** @vitest-environment jsdom */
import { afterEach, describe, expect, test } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { Form } from "@/components/ui/form/main";
import { SelectFilter, SelectForm } from "@/components/ui/form/select";

class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;

const options = [{ value: "idr", label: "IDR" }];

function FormHarness({ placeholder }: { placeholder?: string }) {
    const methods = useForm({ defaultValues: { currency: "" } });
    return (
        <Form methods={methods}>
            <SelectForm name="currency" control={methods.control} label="Mata Uang" options={options} placeholder={placeholder} />
        </Form>
    );
}

afterEach(cleanup);

describe("select default placeholder (UI text is Indonesian)", () => {
    test("SelectForm without a placeholder shows Pilih opsi", () => {
        render(<FormHarness />);
        expect(screen.getByRole("combobox", { name: "Mata Uang" }).textContent).toContain("Pilih opsi");
    });

    test("SelectFilter without a placeholder shows Pilih opsi", () => {
        render(<SelectFilter aria-label="Mata Uang" value="" onChange={() => {}} options={options} />);
        expect(screen.getByRole("combobox", { name: "Mata Uang" }).textContent).toContain("Pilih opsi");
    });

    test("an own placeholder still wins", () => {
        render(<FormHarness placeholder="Pilih mata uang" />);
        expect(screen.getByRole("combobox", { name: "Mata Uang" }).textContent).toContain("Pilih mata uang");
    });
});
