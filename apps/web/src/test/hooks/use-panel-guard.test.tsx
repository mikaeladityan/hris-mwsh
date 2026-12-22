// @vitest-environment jsdom
import { useState } from "react";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { usePanelGuard, type PanelGuard } from "@/hooks/use-panel-guard";

/** The two questions of a side panel with changed data (DS-O05): close and in-app navigation. */
function PanelGuardDialogs({ guard, discardDescription }: { guard: PanelGuard; discardDescription: string }) {
  return (
    <>
      <ConfirmDialog open={guard.discard.open} onOpenChange={guard.discard.onOpenChange} title="Buang perubahan?"
        description={discardDescription} confirmLabel="Buang" cancelLabel="Batal" variant="destructive" onConfirm={guard.discard.onConfirm} />
      <ConfirmDialog open={guard.leave.open} onOpenChange={guard.leave.onOpenChange} title="Buang perubahan?"
        description={discardDescription} confirmLabel="Buang" cancelLabel="Batal" variant="destructive" onConfirm={guard.leave.onConfirm} />
    </>
  );
}

const state = vi.hoisted(() => ({
  blockerOptions: undefined as undefined | {
    shouldBlockFn: () => boolean;
    enableBeforeUnload: () => boolean;
  },
  blocker: { status: "idle" as "idle" | "blocked", proceed: vi.fn(), reset: vi.fn() },
}));

// The guard reads the router blocker. The test controls its status and reads the options it passes.
vi.mock("@tanstack/react-router", () => ({
  useBlocker: (options: NonNullable<typeof state.blockerOptions>) => {
    state.blockerOptions = options;
    return state.blocker;
  },
}));

// jsdom has no ResizeObserver; the Radix dialog reads it.
class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}

beforeAll(() => {
  vi.stubGlobal("ResizeObserver", ResizeObserverStub);
});

beforeEach(() => {
  state.blockerOptions = undefined;
  state.blocker = { status: "idle", proceed: vi.fn(), reset: vi.fn() };
});

afterEach(cleanup);

/** A side panel that uses the guard the way the item panels do: close asks, the save path does not. */
function PanelHarness({ dirty, onClose }: { dirty: boolean; onClose: () => void }) {
  const [open, setOpen] = useState(true);
  const guard = usePanelGuard({ dirty, onClose: () => { setOpen(false); onClose(); } });
  return (
    <>
      <Sheet open={open} onOpenChange={(next) => { if (!next) guard.requestClose(); }}>
        <SheetContent>
          <SheetTitle>Produk Baru</SheetTitle>
          <button type="button" onClick={guard.requestClose}>Batal</button>
        </SheetContent>
      </Sheet>
      <PanelGuardDialogs guard={guard} discardDescription="Perubahan belum disimpan." />
    </>
  );
}

describe("close of a side panel (DS-O05)", () => {
  it("closes at once when nothing changed", () => {
    const onClose = vi.fn();
    render(<PanelHarness dirty={false} onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
  });

  it("asks Buang perubahan? with changed data and keeps the panel open on Batal", () => {
    const onClose = vi.fn();
    render(<PanelHarness dirty onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    const question = screen.getByRole("dialog", { name: "Buang perubahan?" });
    expect(within(question).getByText("Perubahan belum disimpan.")).toBeTruthy();
    fireEvent.click(within(question).getByRole("button", { name: "Batal" }));

    expect(onClose).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
  });

  it("closes the changed panel when the user chooses Buang", () => {
    const onClose = vi.fn();
    render(<PanelHarness dirty onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    fireEvent.click(within(screen.getByRole("dialog", { name: "Buang perubahan?" })).getByRole("button", { name: "Buang" }));

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("asks Buang perubahan? on Escape with changed data", () => {
    const onClose = vi.fn();
    render(<PanelHarness dirty onClose={onClose} />);

    fireEvent.keyDown(screen.getByRole("dialog", { name: "Produk Baru" }), { key: "Escape" });

    expect(screen.getByRole("dialog", { name: "Buang perubahan?" })).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("closes at once on Escape when nothing changed", () => {
    const onClose = vi.fn();
    render(<PanelHarness dirty={false} onClose={onClose} />);

    fireEvent.keyDown(screen.getByRole("dialog", { name: "Produk Baru" }), { key: "Escape" });

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
  });
});

describe("in-app navigation and tab close (DS-O05, useBlocker)", () => {
  it("asks Buang perubahan? with the close texts when the router blocks with changed data (BR11, AC27)", () => {
    const { rerender } = render(<PanelHarness dirty onClose={vi.fn()} />);
    // The user leaves while the panel is open, so the router blocks after the first render.
    state.blocker = { status: "blocked", proceed: vi.fn(), reset: vi.fn() };
    rerender(<PanelHarness dirty onClose={vi.fn()} />);

    const question = screen.getByRole("dialog", { name: "Buang perubahan?" });
    expect(within(question).getByText("Perubahan belum disimpan.")).toBeTruthy();
    expect(within(question).getByRole("button", { name: "Batal" })).toBeTruthy();
    fireEvent.click(within(question).getByRole("button", { name: "Buang" }));

    expect(state.blocker.proceed).toHaveBeenCalledTimes(1);
  });

  it("stays on the page when the user chooses Batal in the navigation question (AC28)", () => {
    const { rerender } = render(<PanelHarness dirty onClose={vi.fn()} />);
    state.blocker = { status: "blocked", proceed: vi.fn(), reset: vi.fn() };
    rerender(<PanelHarness dirty onClose={vi.fn()} />);

    fireEvent.click(within(screen.getByRole("dialog", { name: "Buang perubahan?" })).getByRole("button", { name: "Batal" }));

    expect(state.blocker.reset).toHaveBeenCalledTimes(1);
    expect(state.blocker.proceed).not.toHaveBeenCalled();
  });

  it("blocks navigation only while data is changed", () => {
    render(<PanelHarness dirty={false} onClose={vi.fn()} />);
    expect(state.blockerOptions?.shouldBlockFn()).toBe(false);
    expect(state.blockerOptions?.enableBeforeUnload()).toBe(false);
  });

  it("blocks navigation and the tab close while data is changed", () => {
    render(<PanelHarness dirty onClose={vi.fn()} />);
    expect(state.blockerOptions?.shouldBlockFn()).toBe(true);
    expect(state.blockerOptions?.enableBeforeUnload()).toBe(true);
  });

  it("lets the save navigation through after allowLeave", () => {
    function SaveHarness() {
      const guard = usePanelGuard({ dirty: true, onClose: vi.fn() });
      return <button type="button" onClick={guard.allowLeave}>Simpan</button>;
    }
    render(<SaveHarness />);

    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

    expect(state.blockerOptions?.shouldBlockFn()).toBe(false);
  });

  it("shows no navigation question when nothing is blocked", () => {
    render(<PanelHarness dirty onClose={vi.fn()} />);
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
  });
});

describe("a panel that holds an uncertain outcome (DS-M07, FS12)", () => {
  /** The panel keeps its attempt: close and navigation ask the uncertain-outcome question, never "Buang". */
  function HoldHarness({ dirty, onClose }: { dirty: boolean; onClose: () => void }) {
    const guard = usePanelGuard({ dirty, hold: true, onClose });
    return (
      <>
        <Sheet open onOpenChange={(next) => { if (!next) guard.requestClose(); }}>
          <SheetContent>
            <SheetTitle>Produk Baru</SheetTitle>
            <button type="button" onClick={guard.requestClose}>Batal</button>
          </SheetContent>
        </Sheet>
        <ConfirmDialog open={guard.hold.open} onOpenChange={guard.hold.onOpenChange} title="Tutup tanpa memastikan status?"
          description="Perubahan mungkin sudah tersimpan." confirmLabel="Tutup" cancelLabel="Batal" onConfirm={guard.hold.onConfirm} />
        <ConfirmDialog open={guard.leaveHold.open} onOpenChange={guard.leaveHold.onOpenChange} title="Tutup tanpa memastikan status?"
          description="Perubahan mungkin sudah tersimpan." confirmLabel="Tutup" cancelLabel="Batal" onConfirm={guard.leaveHold.onConfirm} />
        <PanelGuardDialogs guard={guard} discardDescription="Perubahan belum disimpan." />
      </>
    );
  }

  it("asks the uncertain-outcome question on Batal and on Escape, even when nothing changed", () => {
    const onClose = vi.fn();
    render(<HoldHarness dirty={false} onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    expect(screen.getByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
    fireEvent.click(within(screen.getByRole("dialog", { name: "Tutup tanpa memastikan status?" })).getByRole("button", { name: "Batal" }));
    fireEvent.keyDown(screen.getByRole("dialog", { name: "Produk Baru" }), { key: "Escape" });

    expect(screen.getByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("closes only after the question is confirmed", () => {
    const onClose = vi.fn();
    render(<HoldHarness dirty onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    fireEvent.click(within(screen.getByRole("dialog", { name: "Tutup tanpa memastikan status?" })).getByRole("button", { name: "Tutup" }));

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("blocks navigation and asks the same question, never Buang, when the router blocks", () => {
    const { rerender } = render(<HoldHarness dirty onClose={vi.fn()} />);
    expect(state.blockerOptions?.shouldBlockFn()).toBe(true);
    state.blocker = { status: "blocked", proceed: vi.fn(), reset: vi.fn() };
    rerender(<HoldHarness dirty onClose={vi.fn()} />);

    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
    const question = screen.getByRole("dialog", { name: "Tutup tanpa memastikan status?" });
    fireEvent.click(within(question).getByRole("button", { name: "Tutup" }));

    expect(state.blocker.proceed).toHaveBeenCalledTimes(1);
  });

  it("blocks navigation while held, even when the form is not changed", () => {
    render(<HoldHarness dirty={false} onClose={vi.fn()} />);

    expect(state.blockerOptions?.shouldBlockFn()).toBe(true);
    expect(state.blockerOptions?.enableBeforeUnload()).toBe(true);
  });
});
