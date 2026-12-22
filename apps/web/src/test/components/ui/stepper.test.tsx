/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Stepper } from "@/components/ui/stepper";

const STEPS = [
    { id: "personal", label: "Data Pribadi" },
    { id: "position", label: "Jabatan" },
    { id: "document", label: "Dokumen" },
    { id: "period", label: "Periode" },
];

describe("Stepper", () => {
    it("marks only the current step with aria-current and numbers the others", () => {
        render(<Stepper steps={STEPS} current={1} aria-label="Langkah pendaftaran" />);

        const items = screen.getAllByRole("listitem");
        expect(items).toHaveLength(4);
        expect(items.map((item) => item.getAttribute("aria-current"))).toEqual([null, "step", null, null]);
        expect(items[1]?.textContent).toContain("Jabatan");
        expect(items[1]?.textContent).toContain("2");
        expect(screen.getByRole("list", { name: "Langkah pendaftaran" })).toBeDefined();
    });

    it("exposes a state per step: done, current, and next", () => {
        render(<Stepper steps={STEPS} current={2} />);

        const items = screen.getAllByRole("listitem");
        expect(items.map((item) => item.getAttribute("data-state"))).toEqual(["done", "done", "current", "next"]);
        // A done step shows a check icon instead of its number; color is not the only signal.
        expect(items[0]?.textContent).not.toContain("1");
        expect(items[0]?.textContent).toContain("Selesai");
        expect(items[3]?.textContent).toContain("4");
    });

    it("renders no buttons without onStepSelect", () => {
        render(<Stepper steps={STEPS} current={2} />);

        expect(screen.queryAllByRole("button")).toHaveLength(0);
    });

    it("lets keyboard focus reach a done step and selects it, but never a next step", () => {
        const onStepSelect = vi.fn();
        render(<Stepper steps={STEPS} current={2} onStepSelect={onStepSelect} />);

        const done = screen.getByRole("button", { name: /Data Pribadi/ });
        done.focus();
        expect(document.activeElement).toBe(done);
        fireEvent.click(done);
        expect(onStepSelect).toHaveBeenCalledWith(0);

        const next = screen.getByRole("button", { name: /Periode/ });
        expect((next as HTMLButtonElement).disabled).toBe(true);
        fireEvent.click(next);
        expect(onStepSelect).toHaveBeenCalledTimes(1);
    });

    it("does not render the current step as an action and keeps aria-current on its item", () => {
        render(<Stepper steps={STEPS} current={1} onStepSelect={vi.fn()} />);

        expect(screen.queryByRole("button", { name: /Jabatan/ })).toBeNull();
        expect(screen.getAllByRole("listitem")[1]?.getAttribute("aria-current")).toBe("step");
        expect(screen.getAllByRole("button")).toHaveLength(3);
    });

    it("A4: renders a skipped step with the text dilewati and never as a button", () => {
        render(<Stepper steps={STEPS} current={2} skipped={[1]} onStepSelect={vi.fn()} />);

        const items = screen.getAllByRole("listitem");
        expect(items[1]?.getAttribute("data-state")).toBe("skipped");
        expect(items[1]?.textContent).toContain("Jabatan");
        expect(items[1]?.textContent).toContain("dilewati");
        expect(screen.queryByRole("button", { name: /Jabatan/ })).toBeNull();
    });

    it("A4 and N6: renders the stopped step with the stopped label in place of its own label", () => {
        render(<Stepper steps={STEPS} current={2} stoppedLabel="Dibatalkan" />);

        const item = screen.getAllByRole("listitem")[2];
        expect(item?.getAttribute("aria-current")).toBe("step");
        expect(item?.textContent).toContain("Dibatalkan");
        expect(item?.textContent).not.toContain("Dokumen");
    });
});
