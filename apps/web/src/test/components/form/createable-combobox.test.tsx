/** @vitest-environment jsdom */
import { afterEach, describe, expect, test } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { Form } from "@/components/ui/form/main";
import { EnhancedCreatableCombobox } from "@/components/ui/form/createable.combobox";

class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;
Element.prototype.scrollIntoView ??= () => {};

const options = [
    { value: "gudang-uji", label: "Gudang Sementara Uji (tidak tersedia)" },
    { value: "100", label: "100 ml" },
];

function Harness() {
    const methods = useForm({ defaultValues: { warehouse: "" } });
    return (
        <Form methods={methods}>
            <EnhancedCreatableCombobox name="warehouse" label="Gudang" options={options} allowCreate={false} />
        </Form>
    );
}

afterEach(cleanup);

describe("EnhancedCreatableCombobox", () => {
    test("shows each option in the case of its source label", async () => {
        render(<Harness />);
        fireEvent.click(screen.getByRole("combobox", { name: "Gudang" }));

        for (const { label } of options) {
            const option = await screen.findByRole("option", { name: label });
            expect(option.className).not.toMatch(/\b(capitalize|uppercase|lowercase)\b/);
        }
    });
});
