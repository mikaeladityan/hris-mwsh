/** @vitest-environment jsdom */
import { afterEach, beforeAll, describe, expect, test } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { Form } from "@/components/ui/form/main";
import { EnhancedCreatableCombobox } from "@/components/ui/form/createable.combobox";

class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}

const options = [{ value: "30", label: "30 ml" }];
const wholeNumberAboveZero = (text: string) => /^\d+$/.test(text.trim()) && Number(text.trim()) > 0;

function Harness({
    canCreate,
    emptyText,
    optionList = options,
}: {
    canCreate?: (text: string) => boolean;
    emptyText?: string;
    optionList?: { value: string; label: string }[];
}) {
    const methods = useForm({ defaultValues: { size: "" } });
    return (
        <Form methods={methods}>
            <EnhancedCreatableCombobox
                name="size"
                label="Ukuran"
                options={optionList}
                canCreate={canCreate}
                emptyText={emptyText}
            />
        </Form>
    );
}

function typeSearch(value: string) {
    fireEvent.click(screen.getByRole("combobox", { name: "Ukuran" }));
    fireEvent.change(screen.getByPlaceholderText("Cari atau buat baru..."), { target: { value } });
}

beforeAll(() => {
    globalThis.ResizeObserver = ResizeObserverMock;
    Element.prototype.scrollIntoView ??= () => {};
    Element.prototype.hasPointerCapture = () => false;
    Element.prototype.releasePointerCapture = () => undefined;
});

afterEach(cleanup);

describe("EnhancedCreatableCombobox canCreate", () => {
    test("offers Buat baru for text that canCreate allows", () => {
        render(<Harness canCreate={wholeNumberAboveZero} />);
        typeSearch("45");

        expect(screen.getByRole("option", { name: "Buat baru: 45" })).toBeTruthy();
    });

    test("hides Buat baru for text that canCreate refuses and shows the empty text", () => {
        render(<Harness canCreate={wholeNumberAboveZero} emptyText="Ukuran tidak ditemukan" />);
        typeSearch("XL");

        expect(screen.queryByRole("option", { name: /^Buat baru/ })).toBeNull();
        expect(screen.getByText("Ukuran tidak ditemukan")).toBeTruthy();
    });

    test("shows only the options that match the typed text when canCreate is given", () => {
        render(
            <Harness
                canCreate={wholeNumberAboveZero}
                emptyText="Ukuran tidak ditemukan"
                optionList={[{ value: "30", label: "30 ml" }, { value: "50", label: "50 ml" }]}
            />,
        );
        typeSearch("XL");

        expect(screen.queryByRole("option", { name: "30 ml" })).toBeNull();
        expect(screen.queryByRole("option", { name: "50 ml" })).toBeNull();
        expect(screen.getByText("Ukuran tidak ditemukan")).toBeTruthy();
        expect(screen.queryByRole("option", { name: /^Buat baru/ })).toBeNull();
    });

    test("keeps the matching option and hides the others for a typed number", () => {
        render(
            <Harness
                canCreate={wholeNumberAboveZero}
                emptyText="Ukuran tidak ditemukan"
                optionList={[{ value: "30", label: "30 ml" }, { value: "50", label: "50 ml" }]}
            />,
        );
        typeSearch("30");

        expect(screen.getByRole("option", { name: "30 ml" })).toBeTruthy();
        expect(screen.queryByRole("option", { name: "50 ml" })).toBeNull();
        expect(screen.queryByText("Ukuran tidak ditemukan")).toBeNull();
    });

    test("keeps Buat baru for any text when no canCreate is given", () => {
        render(<Harness />);
        typeSearch("XL");

        expect(screen.getByRole("option", { name: "Buat baru: XL" })).toBeTruthy();
    });

    test("shows no empty text when no canCreate is given", () => {
        render(<Harness emptyText="Ukuran tidak ditemukan" />);
        typeSearch("XL");

        expect(screen.queryByText("Ukuran tidak ditemukan")).toBeNull();
    });

    test("offers Buat baru when the typed text only appears inside a longer option label", () => {
        render(
            <Harness
                canCreate={wholeNumberAboveZero}
                optionList={[{ value: "450", label: "450 ml" }]}
            />,
        );
        typeSearch("45");

        expect(screen.getByRole("option", { name: "Buat baru: 45" })).toBeTruthy();
    });

    test("hides Buat baru when an option value equals the typed text", () => {
        render(
            <Harness
                canCreate={wholeNumberAboveZero}
                optionList={[{ value: "45", label: "45 ml" }]}
            />,
        );
        typeSearch("45");

        expect(screen.queryByRole("option", { name: /^Buat baru/ })).toBeNull();
    });

    test("hides Buat baru when an option label equals the typed text in another case", () => {
        render(
            <Harness
                canCreate={(text) => text.trim().length > 0}
                optionList={[{ value: "xl", label: "XL" }]}
            />,
        );
        typeSearch("xl");

        expect(screen.queryByRole("option", { name: /^Buat baru/ })).toBeNull();
    });
});
