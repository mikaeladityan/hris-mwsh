// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { FormProvider, useForm, useWatch } from "react-hook-form";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DatePickerField, DatePickerForm, DateRangePickerFilter } from "@/components/ui/form/date-picker";

vi.mock("@/components/ui/calendar", () => ({
    Calendar: ({ selected, mode, onSelect, disabled }: {
        selected?: Date;
        mode?: string;
        onSelect?: (value: Date | { from?: Date; to?: Date }) => void;
        disabled?: (date: Date) => boolean;
    }) => (
        <>
            <output data-testid="selected-date">
                {selected instanceof Date
                    ? `${selected.getFullYear()}-${selected.getMonth() + 1}-${selected.getDate()}`
                    : "undefined"}
            </output>
            {mode === "single" && (
                <button type="button" onClick={() => onSelect?.(new Date(2026, 8, 20))}>
                    Select date
                </button>
            )}
            {mode === "single" && (
                <button
                    type="button"
                    disabled={disabled?.(new Date(2026, 7, 10)) ?? false}
                    onClick={() => onSelect?.(new Date(2026, 7, 10))}
                >
                    Select 10 Agustus
                </button>
            )}
            {mode === "range" && (
                <button
                    type="button"
                    onClick={() => onSelect?.({ from: new Date(2026, 7, 1), to: new Date(2026, 7, 27) })}
                >
                    Select range
                </button>
            )}
        </>
    ),
}));

const originalTimezone = process.env.TZ;

afterEach(() => {
    process.env.TZ = originalTimezone;
});

type FormValues = { date?: string };

function Harness() {
    const form = useForm<FormValues>({ defaultValues: { date: "2026-08-27" } });
    const date = useWatch({ control: form.control, name: "date" });
    return (
        <FormProvider {...form}>
            <DatePickerForm name="date" control={form.control} label="Tanggal" clearable />
            <output data-testid="date-value">{date ?? "undefined"}</output>
        </FormProvider>
    );
}

function DisabledHarness() {
    const form = useForm<FormValues>({ defaultValues: { date: "2026-08-27" } });
    return (
        <FormProvider {...form}>
            <DatePickerForm
                name="date"
                control={form.control}
                label="Tanggal"
                clearable
                disabled
            />
        </FormProvider>
    );
}

function RangeHarness() {
    const [range, setRange] = useState<{ from?: string; to?: string }>({});
    return <DateRangePickerFilter {...range} autoClose={false} onChange={setRange} />;
}

describe("DatePickerForm", () => {
    it("round-trips a date-only value as the same local calendar day west of UTC", () => {
        process.env.TZ = "America/Los_Angeles";
        render(<Harness />);

        expect(screen.getByRole("button", { name: "Tanggal" }).textContent).toContain("27 Agustus 2026");

        fireEvent.click(screen.getByRole("button", { name: "Tanggal" }));
        expect(screen.getByTestId("selected-date").textContent).toBe("2026-8-27");
    });

    it.each(["Enter", " "])("clears the date with keyboard key %s without opening the calendar", async (key) => {
        render(<Harness />);

        const clearButton = screen.getByRole("button", { name: "Hapus tanggal" });
        const dateTrigger = screen.getByRole("button", { name: "Tanggal" });
        expect(clearButton.parentElement).toBe(dateTrigger.parentElement);
        expect(clearButton.parentElement?.parentElement).not.toBe(dateTrigger.parentElement);
        fireEvent.keyDown(clearButton, { key });

        await waitFor(() => expect(screen.getByTestId("date-value").textContent).toBe("undefined"));
        expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("closes the calendar after a date is selected", async () => {
        render(<Harness />);

        fireEvent.click(screen.getByRole("button", { name: "Tanggal" }));
        fireEvent.click(screen.getByRole("button", { name: "Select date" }));

        await waitFor(() => expect(screen.queryByRole("button", { name: "Select date" })).toBeNull());
        expect(screen.getByTestId("date-value").textContent).toBe("2026-09-20");
        expect(screen.getByRole("button", { name: "Tanggal" }).textContent).toContain("20 September 2026");
    });

    it("disables a day that isDateDisabled rejects and does not pick it", () => {
        function BlockedHarness() {
            const form = useForm<FormValues>({ defaultValues: { date: "2026-08-27" } });
            const date = useWatch({ control: form.control, name: "date" });
            return (
                <FormProvider {...form}>
                    <DatePickerForm
                        name="date"
                        control={form.control}
                        label="Tanggal"
                        isDateDisabled={(day) => day.getMonth() === 7 && day.getDate() === 10}
                    />
                    <output data-testid="date-value">{date ?? "undefined"}</output>
                </FormProvider>
            );
        }
        render(<BlockedHarness />);
        fireEvent.click(screen.getByRole("button", { name: "Tanggal" }));

        const blockedDay = screen.getByRole("button", { name: "Select 10 Agustus" });
        expect(blockedDay).toHaveProperty("disabled", true);
        fireEvent.click(blockedDay);
        expect(screen.getByTestId("date-value").textContent).toBe("2026-08-27");
    });

    it("keeps every day enabled when isDateDisabled is absent", () => {
        render(<Harness />);
        fireEvent.click(screen.getByRole("button", { name: "Tanggal" }));

        const day = screen.getByRole("button", { name: "Select 10 Agustus" });
        expect(day).toHaveProperty("disabled", false);
        fireEvent.click(day);
        expect(screen.getByTestId("date-value").textContent).toBe("2026-08-10");
    });

    it("notifies onClear when the inline clear button empties the field", () => {
        const onClear = vi.fn();
        function ClearHarness() {
            const form = useForm<FormValues>({ defaultValues: { date: "2026-08-27" } });
            return <DatePickerForm name="date" control={form.control} label="Tanggal" clearable onClear={onClear} />;
        }
        render(<ClearHarness />);

        fireEvent.click(screen.getByRole("button", { name: "Hapus tanggal" }));
        expect(onClear).toHaveBeenCalledTimes(1);
    });

    it("does not clear a disabled date with click or keyboard", () => {
        render(<DisabledHarness />);

        const clearButton = screen.getByRole("button", { name: "Hapus tanggal" });
        expect(clearButton).toHaveProperty("disabled", true);

        fireEvent.click(clearButton);
        fireEvent.keyDown(clearButton, { key: "Enter" });
        fireEvent.keyDown(clearButton, { key: " " });

        const datePicker = screen.getByRole("button", { name: "Tanggal" });
        expect(datePicker.textContent).toContain("2026");
        expect(datePicker.textContent).not.toContain("Pilih tanggal");
    });
});

describe("DateRangePickerFilter", () => {
    it("keeps the popover open until the user finishes applying the range", () => {
        render(
            <RangeHarness />,
        );

        fireEvent.click(screen.getByRole("combobox"));
        fireEvent.click(screen.getByRole("button", { name: "Select range" }));

        const trigger = screen.getByRole("combobox", { hidden: true });
        expect(trigger.getAttribute("aria-expanded")).toBe("true");
        expect(screen.getByRole("button", { name: "Terapkan" })).toBeTruthy();
    });

    it.each(["click", "Enter", " "])("does not clear a disabled range with %s", (interaction) => {
        const onChange = vi.fn();
        render(
            <DateRangePickerFilter
                from="2026-08-01"
                to="2026-08-27"
                disabled
                onChange={onChange}
            />,
        );

        const clearButton = screen.getByRole("button", { name: "Hapus rentang tanggal" });
        expect(clearButton).toHaveProperty("disabled", true);
        if (interaction === "click") fireEvent.click(clearButton);
        else fireEvent.keyDown(clearButton, { key: interaction });

        expect(onChange).not.toHaveBeenCalled();
        expect(screen.getByRole("combobox").textContent).toContain("01 Agt 2026");
    });
});

describe("DatePickerField (standalone, no react-hook-form)", () => {
    const Field = ({ initial, onClearSpy }: { initial?: string; onClearSpy?: () => void }) => {
        const [value, setValue] = useState<string | undefined>(initial);
        return (
            <>
                <DatePickerField value={value} aria-label="Jatuh tempo usulan" clearable onChange={setValue} onClear={() => { setValue(undefined); onClearSpy?.(); }} />
                <output data-testid="value">{value ?? "empty"}</output>
            </>
        );
    };

    it("shows the placeholder, then the picked day as YYYY-MM-DD, and renders no native date input", async () => {
        const { container } = render(<Field />);
        expect(screen.getByRole("button", { name: "Jatuh tempo usulan" }).textContent).toContain("Pilih tanggal");
        expect(container.querySelector('input[type="date"]')).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Jatuh tempo usulan" }));
        fireEvent.click(await screen.findByRole("button", { name: "Select date" }));
        await waitFor(() => expect(screen.getByTestId("value").textContent).toBe("2026-09-20"));
    });

    it("clears the day with the inline button and tells the caller", async () => {
        const onClear = vi.fn();
        render(<Field initial="2026-08-27" onClearSpy={onClear} />);
        fireEvent.click(screen.getByRole("button", { name: "Hapus tanggal" }));
        expect(onClear).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(screen.getByTestId("value").textContent).toBe("empty"));
    });
});

