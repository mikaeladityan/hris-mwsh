/** @vitest-environment jsdom */
import { afterEach, describe, expect, test } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { Form } from "@/components/ui/form/main";
import { MultiSelectForm } from "@/components/ui/form/multi.select";

class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;

const options = [{ value: "idr", label: "IDR" }, { value: "usd", label: "USD" }];

function FormHarness() {
    const methods = useForm({ defaultValues: { channels: ["idr"] } });
    return (
        <Form methods={methods}>
            <MultiSelectForm name="channels" control={methods.control} label="Channel" options={options} />
        </Form>
    );
}

afterEach(cleanup);

describe("MultiSelectForm chevron (live QA: the chevron sat outside the box)", () => {
    test("the trigger is the positioning box of the chevron", () => {
        render(<FormHarness />);
        const trigger = screen.getByRole("combobox");

        expect(trigger.classList.contains("relative")).toBe(true);
    });

    test("the chevron wrapper sits inside the trigger and holds the icon", () => {
        render(<FormHarness />);
        const trigger = screen.getByRole("combobox");

        expect(trigger.querySelector("div.absolute svg")).not.toBeNull();
    });

    test("the selected badges keep clear of the chevron", () => {
        render(<FormHarness />);

        expect(screen.getByRole("combobox").classList.contains("pr-9")).toBe(true);
    });
});
