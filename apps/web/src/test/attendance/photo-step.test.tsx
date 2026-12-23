/** @vitest-environment jsdom */
// One capture at a time (FU04): a second tap of the shutter must not start a second capture that could overwrite the first.
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/attendance/camera", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/features/attendance/camera")>()),
  openCamera: vi.fn(),
  closeCamera: vi.fn(),
  captureFrame: vi.fn(),
}));

import { captureFrame, openCamera } from "@/features/attendance/camera";
import { PhotoStep } from "@/features/attendance/components/punch-flow/punch-steps";

const file = (name: string) => new File([new Uint8Array(4)], name, { type: "image/jpeg" });

beforeEach(() => {
  vi.mocked(openCamera).mockResolvedValue({ getTracks: () => [] } as unknown as MediaStream);
  Object.defineProperty(URL, "createObjectURL", { configurable: true, value: vi.fn(() => "blob:preview") });
  Object.defineProperty(URL, "revokeObjectURL", { configurable: true, value: vi.fn() });
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

const deferred = <T,>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
};

describe("PhotoStep: the shutter", () => {
  it("starts one capture for two quick taps, turns the shutter off while it runs, and gives one photo", async () => {
    const first = deferred<File>();
    vi.mocked(captureFrame).mockReturnValueOnce(first.promise);
    const onCapture = vi.fn();
    render(<PhotoStep photo={null} onCapture={onCapture} onNext={vi.fn()} />);
    const shutter = await screen.findByRole("button", { name: "Ambil Foto" });
    fireEvent.click(shutter);
    fireEvent.click(shutter);
    expect(captureFrame).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Mengambil..." }).hasAttribute("disabled")).toBe(true);
    await act(async () => {
      first.resolve(file("first.jpg"));
      await first.promise;
    });
    expect(onCapture).toHaveBeenCalledTimes(1);
    expect(onCapture.mock.calls[0]?.[0].name).toBe("first.jpg");
  });

  it("turns the shutter on again after a failed capture, with a message", async () => {
    vi.mocked(captureFrame).mockRejectedValueOnce(new Error("no frame"));
    render(<PhotoStep photo={null} onCapture={vi.fn()} onNext={vi.fn()} />);
    fireEvent.click(await screen.findByRole("button", { name: "Ambil Foto" }));
    await screen.findByText("Kamera tidak tersedia. Coba lagi.");
    expect(screen.queryByRole("button", { name: "Mengambil..." })).toBeNull();
  });

  it("ignores a result that arrives after the step is left (no photo of an old tap)", async () => {
    const pending = deferred<File>();
    vi.mocked(captureFrame).mockReturnValueOnce(pending.promise);
    const onCapture = vi.fn();
    const view = render(<PhotoStep photo={null} onCapture={onCapture} onNext={vi.fn()} />);
    fireEvent.click(await screen.findByRole("button", { name: "Ambil Foto" }));
    view.unmount();
    await act(async () => {
      pending.resolve(file("late.jpg"));
      await pending.promise;
    });
    expect(onCapture).not.toHaveBeenCalled();
  });
});
