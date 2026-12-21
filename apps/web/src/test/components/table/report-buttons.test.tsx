/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ReportButtons } from "@/components/ui/table/report-buttons";

afterEach(cleanup);

describe("ReportButtons (BR4)", () => {
  it("reads CSV and Print PDF for all filtered rows with no selection", () => {
    render(<ReportButtons selectedCount={0} isPending={false} onCsv={vi.fn()} onPrint={vi.fn()} />);

    expect(screen.getByRole("button", { name: "CSV semua hasil filter" }).textContent?.trim()).toBe("CSV semua hasil filter");
    expect(screen.getByRole("button", { name: "Print PDF semua hasil filter" }).textContent?.trim()).toBe("Print PDF semua hasil filter");
  });

  it("starts the accessible name with the visible label, with 25 selected", () => {
    render(<ReportButtons selectedCount={25} isPending={false} onCsv={vi.fn()} onPrint={vi.fn()} />);

    expect(screen.getByRole("button", { name: "CSV (25) baris terpilih" }).textContent?.trim()).toBe("CSV (25) baris terpilih");
    expect(screen.getByRole("button", { name: "Print PDF (25) baris terpilih" }).textContent?.trim()).toBe("Print PDF (25) baris terpilih");
  });

  it("sends scope SELECTED with rows selected and scope ALL without", () => {
    const onCsv = vi.fn();
    const onPrint = vi.fn();
    const view = render(<ReportButtons selectedCount={25} isPending={false} onCsv={onCsv} onPrint={onPrint} />);

    fireEvent.click(screen.getByRole("button", { name: "CSV (25) baris terpilih" }));
    fireEvent.click(screen.getByRole("button", { name: "Print PDF (25) baris terpilih" }));
    expect(onCsv).toHaveBeenCalledWith("SELECTED");
    expect(onPrint).toHaveBeenCalledWith("SELECTED");

    view.rerender(<ReportButtons selectedCount={0} isPending={false} onCsv={onCsv} onPrint={onPrint} />);
    fireEvent.click(screen.getByRole("button", { name: "CSV semua hasil filter" }));
    fireEvent.click(screen.getByRole("button", { name: "Print PDF semua hasil filter" }));
    expect(onCsv).toHaveBeenLastCalledWith("ALL");
    expect(onPrint).toHaveBeenLastCalledWith("ALL");
  });

  it("hides CSV without canCsv and keeps Print PDF", () => {
    render(<ReportButtons selectedCount={0} isPending={false} canCsv={false} onCsv={vi.fn()} onPrint={vi.fn()} />);

    expect(screen.queryByRole("button", { name: "CSV semua hasil filter" })).toBeNull();
    expect(screen.getByRole("button", { name: "Print PDF semua hasil filter" })).toBeTruthy();
  });

  it("hides Print PDF without canPrint and keeps CSV", () => {
    render(<ReportButtons selectedCount={3} isPending={false} canPrint={false} onCsv={vi.fn()} onPrint={vi.fn()} />);

    expect(screen.getByRole("button", { name: "CSV (3) baris terpilih" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Print PDF (3) baris terpilih" })).toBeNull();
  });

  it("disables both buttons while a report is pending", () => {
    render(<ReportButtons selectedCount={0} isPending onCsv={vi.fn()} onPrint={vi.fn()} />);

    expect((screen.getByRole("button", { name: "CSV semua hasil filter" }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Print PDF semua hasil filter" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("disables Print PDF alone with printDisabled and keeps CSV enabled", () => {
    render(<ReportButtons selectedCount={0} isPending={false} printDisabled onCsv={vi.fn()} onPrint={vi.fn()} />);

    expect((screen.getByRole("button", { name: "CSV semua hasil filter" }) as HTMLButtonElement).disabled).toBe(false);
    expect((screen.getByRole("button", { name: "Print PDF semua hasil filter" }) as HTMLButtonElement).disabled).toBe(true);
  });
});
