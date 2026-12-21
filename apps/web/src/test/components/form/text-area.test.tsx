/** @vitest-environment jsdom */
import { describe, expect, test, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { TextareaForm } from "@/components/ui/form/text.area";

function Harness({
    onChange,
}: {
    onChange?: (event: React.ChangeEvent<HTMLTextAreaElement>) => void;
}) {
    const form = useForm<{ notes: string }>({ defaultValues: { notes: "" } });
    return (
        <TextareaForm
            name="notes"
            control={form.control}
            label="Catatan"
            maxLength={500}
            onChange={onChange}
        />
    );
}

describe("TextareaForm", () => {
    test("keeps the typed value visible when a consumer passes onChange", () => {
        const onChange = vi.fn();
        render(<Harness onChange={onChange} />);

        const textarea = screen.getByLabelText("Catatan") as HTMLTextAreaElement;
        fireEvent.change(textarea, { target: { value: "Surat jalan 001" } });

        expect(textarea.value).toBe("Surat jalan 001");
        expect(onChange).toHaveBeenCalledTimes(1);
    });

    test("keeps the typed value visible without a consumer onChange", () => {
        render(<Harness />);

        const textarea = screen.getByLabelText("Catatan") as HTMLTextAreaElement;
        fireEvent.change(textarea, { target: { value: "Catatan bebas" } });

        expect(textarea.value).toBe("Catatan bebas");
    });
});
