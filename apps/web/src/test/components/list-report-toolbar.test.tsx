/** @vitest-environment jsdom */
import type { ComponentProps } from "react";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Button } from "@/components/ui/button";
import { DropdownMenuItem, DropdownMenuSeparator } from "@/components/ui/dropdown-menu";
import { ListReportToolbar, ToolbarMenuItem } from "@/components/ui/table/list-report-toolbar";

// BR3 and BR4: the shared report toolbar. The callers pass their own report buttons and selection items.
type ToolbarProps = ComponentProps<typeof ListReportToolbar>;

function renderToolbar(overrides: Partial<ToolbarProps> = {}) {
  const props: ToolbarProps = {
    entityLabel: "Produk",
    title: "Produk",
    selectedCount: 0,
    columnSettings: <Button variant="outline" size="sm">Kolom</Button>,
    reports: (
      <>
        <Button variant="outline" size="sm">CSV</Button>
        <Button variant="outline" size="sm">Print PDF</Button>
      </>
    ),
    manageData: <Button variant="ghost" size="sm">Import Produk</Button>,
    isFetching: false,
    onClearSelection: vi.fn(),
    onRefresh: vi.fn(),
    ...overrides,
  };
  return render(<ListReportToolbar {...props} />);
}

/** The accessible names of the buttons of the table tools, in DOM order. */
function toolNames() {
  return within(screen.getByRole("group", { name: "Alat Tabel" })).getAllByRole("button")
    .map((button) => button.getAttribute("aria-label") ?? button.textContent?.trim());
}

afterEach(cleanup);

describe("BR3 shared report toolbar", () => {
  it("lists reload, column settings, CSV, Print PDF, and Lainnya in that order", () => {
    renderToolbar();

    expect(toolNames()).toEqual(["Muat Ulang Produk", "Kolom", "CSV", "Print PDF", "Lainnya"]);
  });

  it("has no Ekspor popover", () => {
    renderToolbar();

    expect(screen.queryByRole("button", { name: /Ekspor/ })).toBeNull();
  });

  it("holds the data actions in Lainnya and no report button there", () => {
    renderToolbar();

    fireEvent.click(screen.getByRole("button", { name: "Lainnya" }));
    const menu = screen.getByRole("dialog", { name: "Aksi Lainnya" });

    expect(within(menu).getByRole("button", { name: "Import Produk" })).toBeTruthy();
    expect(within(menu).queryByRole("button", { name: "CSV" })).toBeNull();
    expect(within(menu).queryByRole("button", { name: "Print PDF" })).toBeNull();
  });

  it("shows no report, Lainnya, or Aksi in Sampah (DS-B06)", () => {
    renderToolbar({ showTableTools: false, selectedCount: 2, selectionMenu: <DropdownMenuItem>Ubah Status</DropdownMenuItem> });

    expect(screen.queryByRole("button", { name: "CSV" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Print PDF" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
  });

  it("shows the Lainnya text label only from xl and keeps the name Lainnya", () => {
    renderToolbar();

    const lainnya = screen.getByRole("button", { name: "Lainnya" });
    expect(within(lainnya).getByText("Lainnya").className).toContain("xl:inline");
  });
});

describe("legacy selection slot (Known Deviation, docs/modules/item/ui-revisions/ui.md)", () => {
  it("renders legacySelectedActions only with selected rows", () => {
    renderToolbar({ legacySelectedActions: <Button variant="outline" size="sm">Ubah Status</Button> });

    expect(screen.queryByRole("button", { name: "Ubah Status" })).toBeNull();
  });

  it("renders legacySelectedActions after Batalkan Pilihan with selected rows", () => {
    renderToolbar({ selectedCount: 2, legacySelectedActions: <Button variant="outline" size="sm">Ubah Status</Button> });

    const selection = within(screen.getByRole("group", { name: "Aksi Baris Terpilih" }));
    expect(selection.getAllByRole("button").map((button) => button.getAttribute("aria-label") ?? button.textContent?.trim()))
      .toEqual(["Batalkan Pilihan", "Ubah Status"]);
  });
});

describe("BR4 selection menu", () => {
  it("shows no Aksi without selected rows", () => {
    renderToolbar({ selectionMenu: <DropdownMenuItem>CSV Terpilih</DropdownMenuItem> });

    expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
  });

  it("shows no Aksi when the caller passes no selection items", () => {
    renderToolbar({ selectedCount: 3 });

    expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
  });

  it("shows the count, Batalkan Pilihan, and Aksi, and lists the items in the caller's order", async () => {
    renderToolbar({
      selectedCount: 3,
      selectionMenu: (
        <>
          <DropdownMenuItem>Ubah Status</DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem>CSV Terpilih</DropdownMenuItem>
          <DropdownMenuItem>Print PDF Terpilih</DropdownMenuItem>
        </>
      ),
    });

    expect(screen.getByText("3 terpilih")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Batalkan Pilihan" })).toBeTruthy();
    fireEvent.pointerDown(screen.getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false });
    const items = await screen.findAllByRole("menuitem");

    expect(items.map((item) => item.textContent?.trim())).toEqual(["Ubah Status", "CSV Terpilih", "Print PDF Terpilih"]);
  });

  it("runs an item that opens a sheet after the menu closes", async () => {
    const openSheet = vi.fn();
    renderToolbar({
      selectedCount: 1,
      selectionMenu: <ToolbarMenuItem afterMenuClose={openSheet}>Ubah Status</ToolbarMenuItem>,
    });

    fireEvent.pointerDown(screen.getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Ubah Status" }));

    await vi.waitFor(() => expect(openSheet).toHaveBeenCalledTimes(1));
  });
});
