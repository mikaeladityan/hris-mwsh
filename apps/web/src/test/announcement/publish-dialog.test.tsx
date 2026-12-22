/** @vitest-environment jsdom */
// T31: the publish dialog (announcement/ui.md → Publish dialog; AC3, AC5, AC15, AC18, AC23, AC34; FS12, DS-M07).
// The real dialog, form, schema, submit flow, and notices; fakes only for the write hooks (the key rules are tested in
// `use.announcement-form.test.tsx`) and the audience-count read.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({
  publish: null as unknown,
  schedule: null as unknown,
  count: null as unknown,
  countArgs: vi.fn(),
  onOpenChange: vi.fn(),
}));

vi.mock("@/components/ui/calendar", () => ({
  Calendar: ({ onSelect }: { onSelect?: (date: Date) => void }) => (
    <button type="button" onClick={() => onSelect?.(new Date(2027, 0, 5))}>
      Select date
    </button>
  ),
}));
vi.mock("@/features/announcement/use.announcement", () => ({
  useAudienceCount: (query: unknown) => {
    mocks.countArgs(query);
    return mocks.count;
  },
}));
vi.mock("@/features/announcement/use.announcement-form", () => ({
  useFormAnnouncementPublish: () => mocks.publish,
  useFormAnnouncementSchedule: () => mocks.schedule,
}));

import {
  PUBLISH_WARNING,
  PublishDialog,
  REACKNOWLEDGE_WARNING,
} from "@/features/announcement/components/publish-dialog";

// The Radix dialog and radio group need these in jsdom.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const fakeWrite = () => ({
  submit: vi.fn().mockResolvedValue({ sent: true, response: {} }),
  resend: vi.fn().mockResolvedValue({ sent: true, response: {} }),
  settle: vi.fn().mockReturnValue(true),
  periksaData: vi.fn().mockResolvedValue(undefined),
  uncertain: false,
  lockedByOther: false,
  isSaving: false,
});
type FakeWrite = ReturnType<typeof fakeWrite>;

function renderDialog(overrides: { correction?: boolean; ackRequired?: boolean } = {}) {
  return render(
    <PublishDialog
      open
      onOpenChange={mocks.onOpenChange}
      announcementId="an-1"
      version={{ number: 2, ack_required: overrides.ackRequired ?? false }}
      correction={overrides.correction ?? false}
      // reason: the slots are only passed through to the faked hooks
      publishSlot={{} as never}
      scheduleSlot={{} as never}
    />,
  );
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-23T03:00:00.000Z"));
  mocks.publish = fakeWrite();
  mocks.schedule = fakeWrite();
  mocks.count = { data: { matching_count: 340, fixed: false }, isError: false };
  mocks.countArgs.mockReset();
  mocks.onOpenChange.mockReset();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("PublishDialog", () => {
  it("publishes now through the publish write and closes (AC3)", async () => {
    renderDialog();
    fireEvent.click(screen.getByRole("button", { name: "Terbitkan" }));

    await waitFor(() => expect((mocks.publish as FakeWrite).submit).toHaveBeenCalledWith({}));
    expect((mocks.schedule as FakeWrite).submit).not.toHaveBeenCalled();
    await waitFor(() => expect(mocks.onOpenChange).toHaveBeenCalledWith(false));
  });

  it("shows the recipient count from the audience-count read of this announcement (AC15)", () => {
    renderDialog();
    expect(screen.getByText("340")).toBeTruthy();
    expect(mocks.countArgs).toHaveBeenCalledWith({ announcement_id: "an-1" });
  });

  it.each([
    ["NO_RECIPIENTS", "Tidak ada karyawan aktif yang cocok dengan audiens"],
    ["AUDIENCE_TOO_LARGE", "Audiens melebihi batas penerima"],
  ])("shows the 422 %s as the dialog text and keeps the dialog open (AC15)", async (code, message) => {
    (mocks.publish as FakeWrite).submit.mockRejectedValue(new ApiClientError(422, message, { code }));
    renderDialog();
    fireEvent.click(screen.getByRole("button", { name: "Terbitkan" }));

    expect(await screen.findByText(message)).toBeTruthy();
    expect((mocks.publish as FakeWrite).settle).toHaveBeenCalled();
    expect(mocks.onOpenChange).not.toHaveBeenCalled();
  });

  it("shows the error of the count read in the dialog", () => {
    mocks.count = { data: undefined, isError: true, error: new Error("Audiens melebihi batas penerima") };
    renderDialog();
    expect(screen.getByRole("alert").textContent).toBe("Audiens melebihi batas penerima");
  });

  it("schedules with publish_at in WIB through the schedule write (AC18)", async () => {
    renderDialog();
    fireEvent.click(screen.getByRole("radio", { name: "Jadwalkan" }));
    fireEvent.click(screen.getByRole("button", { name: "Tanggal terbit" }));
    fireEvent.click(await screen.findByRole("button", { name: "Select date" }));
    fireEvent.change(screen.getByLabelText(/Jam terbit/), { target: { value: "09:30" } });
    fireEvent.click(screen.getByRole("button", { name: "Jadwalkan" }));

    await waitFor(() => expect((mocks.schedule as FakeWrite).submit).toHaveBeenCalledWith({ publish_at: "2027-01-05T09:30:00+07:00" }));
    expect((mocks.publish as FakeWrite).submit).not.toHaveBeenCalled();
    await waitFor(() => expect(mocks.onOpenChange).toHaveBeenCalledWith(false));
  });

  it("shows the HH:MM hint and refuses a time that is not HH:MM (AC18)", async () => {
    renderDialog();
    fireEvent.click(screen.getByRole("radio", { name: "Jadwalkan" }));
    const field = screen.getByLabelText(/Jam terbit/) as HTMLInputElement;
    expect(field.type).toBe("text");
    expect(field.placeholder).toBe("HH:MM");
    fireEvent.change(field, { target: { value: "25:00" } });
    fireEvent.click(screen.getByRole("button", { name: "Jadwalkan" }));

    expect(await screen.findByText("Jam tidak valid")).toBeTruthy();
    expect((mocks.schedule as FakeWrite).submit).not.toHaveBeenCalled();
  });

  it("asks for a day and a time before it schedules (AC18)", async () => {
    renderDialog();
    fireEvent.click(screen.getByRole("radio", { name: "Jadwalkan" }));
    fireEvent.click(screen.getByRole("button", { name: "Jadwalkan" }));

    expect(await screen.findByText("Tanggal terbit wajib diisi")).toBeTruthy();
    expect(screen.getByText("Jam terbit wajib diisi")).toBeTruthy();
    expect((mocks.schedule as FakeWrite).submit).not.toHaveBeenCalled();
  });

  it("shows the warning, and the re-acknowledge line only for a correction with the flag (AC5, AC34)", () => {
    renderDialog({ correction: false, ackRequired: true });
    expect(screen.getByText(new RegExp(PUBLISH_WARNING))).toBeTruthy();
    expect(screen.queryByText(new RegExp(REACKNOWLEDGE_WARNING))).toBeNull();
    cleanup();

    renderDialog({ correction: true, ackRequired: false });
    expect(screen.queryByText(new RegExp(REACKNOWLEDGE_WARNING))).toBeNull();
    cleanup();

    renderDialog({ correction: true, ackRequired: true });
    expect(screen.getByText(new RegExp(REACKNOWLEDGE_WARNING))).toBeTruthy();
  });

  it("shows the uncertain outcome with Kirim Ulang and resends the same attempt (AC23, FQ08)", async () => {
    (mocks.publish as FakeWrite).uncertain = true;
    renderDialog();

    expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

    await waitFor(() => expect((mocks.publish as FakeWrite).resend).toHaveBeenCalledTimes(1));
    expect((mocks.publish as FakeWrite).submit).not.toHaveBeenCalled();
  });

  it("asks before it closes while the outcome is uncertain (DS-M07)", async () => {
    (mocks.publish as FakeWrite).uncertain = true;
    renderDialog();

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));

    expect(await screen.findByText("Tutup tanpa memastikan status?")).toBeTruthy();
    expect(mocks.onOpenChange).not.toHaveBeenCalled();
  });

  it("blocks the send while another form holds the slot", () => {
    (mocks.publish as FakeWrite).lockedByOther = true;
    renderDialog();
    expect(screen.getByRole("button", { name: "Terbitkan" }).hasAttribute("disabled")).toBe(true);
  });
});
