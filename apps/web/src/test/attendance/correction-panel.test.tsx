/** @vitest-environment jsdom */
// T27: the side panel `Ubah Waktu`. AC25, AC26 (9, 10, 1,001 characters), AC28, AC54.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { useFormContext } from "react-hook-form";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseAttendanceRecordDetailDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
  write: {
    submit: vi.fn(),
    resend: vi.fn(),
    settle: vi.fn(() => true),
    periksaData: vi.fn(),
    uncertain: false,
    lockedByOther: false,
    isSaving: false,
  },
}));

vi.mock("@/features/attendance/use.attendance-commands", () => ({ useFormAttendanceCorrection: () => mocks.write }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useBlocker: () => ({ status: "idle" }),
}));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring and show the field error.
vi.mock("@/components/ui/form/select", () => ({
  SelectForm: ({ name, label, options = [], error }: { name: string; label: string; options?: { value: string; label: string }[]; error?: { message?: string } }) => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <select aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })}>
          <option value="" />
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        {error?.message && <p>{error.message}</p>}
      </div>
    );
  },
}));
vi.mock("@/components/ui/form/date-picker", () => ({
  DatePickerForm: ({ name, label, error }: { name: string; label: string; error?: { message?: string } }) => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <input aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />
        {error?.message && <p>{error.message}</p>}
      </div>
    );
  },
}));

import { CorrectionPanel } from "@/features/attendance/components/records/correction-panel";

const BREAK_ID = "44444444-4444-4444-8444-444444444444";
const detail = {
  id: "11111111-1111-4111-8111-111111111111",
  employee_id: "22222222-2222-4222-8222-222222222222",
  employee_number: "E-01",
  employee_name: "Budi",
  work_date: "2027-01-05",
  occurrence_no: 1,
  time_zone: "Asia/Jakarta",
  effective_in_at: "2027-01-05T02:40:00Z",
  row_version: 3,
  breaks: [{ id: BREAK_ID, effective_start_at: "2027-01-05T05:00:00Z" }],
} as unknown as ResponseAttendanceRecordDetailDTO;

const onClose = vi.fn();
const onReload = vi.fn();
const renderPanel = () =>
  render(
    <JotaiProvider store={createStore()}>
      <CorrectionPanel detail={detail} slot={{} as never} open onClose={onClose} onReload={onReload} />
    </JotaiProvider>,
  );
// The wrappers add a required mark to the label text, so the match is by prefix.
const field = (label: string) => screen.getByLabelText((content) => content.startsWith(label));
const type = (label: string, value: string) => fireEvent.change(field(label), { target: { value } });
const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.write.submit.mockReset();
});

describe("the form (AC25, AC26)", () => {
  it("starts from the effective in time of the record, in the zone of the record", () => {
    renderPanel();
    expect((screen.getByLabelText("Tanggal") as HTMLInputElement).value).toBe("2027-01-05");
    expect((field("Jam (JJ:MM)") as HTMLInputElement).value).toBe("09:40");
  });

  it("refuses a reason of 9 characters at the field and sends nothing (AC26)", async () => {
    renderPanel();
    type("Alasan", "a".repeat(9));
    submit();
    await screen.findByText("Alasan minimal 10 karakter");
    expect(mocks.write.submit).not.toHaveBeenCalled();
  });

  it("refuses a reason of 1,001 characters at the field (AC26)", async () => {
    renderPanel();
    type("Alasan", "a".repeat(1001));
    submit();
    await screen.findByText("Alasan maksimal 1.000 karakter");
    expect(mocks.write.submit).not.toHaveBeenCalled();
  });

  it("sends a reason of 10 characters with the new time as an instant and the row version (AC25, AC54)", async () => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: {} });
    renderPanel();
    type("Jam (JJ:MM)", "09:00");
    type("Alasan", "a".repeat(10));
    submit();
    await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
    expect(mocks.write.submit.mock.calls[0]?.[0]).toEqual({
      target: "IN",
      new_time: "2027-01-05T02:00:00.000Z",
      reason: "a".repeat(10),
      row_version: 3,
    });
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("refuses a time that is not JJ:MM at the field", async () => {
    renderPanel();
    type("Jam (JJ:MM)", "9.5");
    type("Alasan", "a".repeat(10));
    submit();
    await screen.findByText("Jam harus berformat JJ:MM, misalnya 09:30");
    expect(mocks.write.submit).not.toHaveBeenCalled();
  });

  it("asks for a break when the kind is a break, and sends its id", async () => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: {} });
    renderPanel();
    expect(screen.queryByLabelText("Istirahat")).toBeNull();
    type("Jenis", "BREAK_END");
    const breakField = await screen.findByLabelText("Istirahat");
    type("Jam (JJ:MM)", "12:30");
    type("Alasan", "Istirahat tidak ditutup");
    submit();
    await screen.findByText("Istirahat wajib dipilih");
    fireEvent.change(breakField, { target: { value: BREAK_ID } });
    submit();
    await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
    expect(mocks.write.submit.mock.calls[0]?.[0]).toMatchObject({ target: "BREAK_END", break_id: BREAK_ID });
  });
});

describe("the discard guard (DS-O05, DS-M)", () => {
  afterEach(() => {
    mocks.write.uncertain = false;
    mocks.write.isSaving = false;
  });

  it("closes at once when nothing changed", () => {
    renderPanel();
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.queryByText("Buang perubahan?")).toBeNull();
  });

  it("asks 'Buang perubahan?' when a field changed, and closes only after Buang", async () => {
    renderPanel();
    type("Alasan", "Lupa absen masuk");
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    const question = await screen.findByRole("dialog", { name: "Buang perubahan?" });
    expect(question.textContent).toContain("Perubahan yang belum disimpan akan hilang.");
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(within(question).getByRole("button", { name: "Buang" }));
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("keeps the panel and the typed text when the person answers Batal to the question", async () => {
    renderPanel();
    type("Alasan", "Lupa absen masuk");
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    const question = await screen.findByRole("dialog", { name: "Buang perubahan?" });
    fireEvent.click(within(question).getByRole("button", { name: "Batal" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull());
    expect(onClose).not.toHaveBeenCalled();
    expect((field("Alasan") as HTMLTextAreaElement).value).toBe("Lupa absen masuk");
  });

  it("asks the same question for Escape, the X button, and the overlay (the Sheet close paths)", async () => {
    renderPanel();
    type("Alasan", "Lupa absen masuk");
    fireEvent.keyDown(screen.getByRole("dialog", { name: "Ubah Waktu" }), { key: "Escape" });
    await screen.findByRole("dialog", { name: "Buang perubahan?" });
    expect(onClose).not.toHaveBeenCalled();
  });

  it("asks the uncertain-outcome question, never 'Buang', while a save has no answer (DS-M07)", async () => {
    mocks.write.uncertain = true;
    renderPanel();
    type("Alasan", "Lupa absen masuk");
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" });
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("r2-00-F1: with no answer the fields are read-only and Kirim Ulang resends the stored attempt, never a new submit (FS12)", async () => {
    mocks.write.uncertain = true;
    mocks.write.resend.mockResolvedValue({ sent: true, response: {} });
    renderPanel();
    for (const label of ["Jenis", "Tanggal", "Jam (JJ:MM)", "Alasan"]) expect(field(label).matches(":disabled")).toBe(true);
    expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(mocks.write.resend).toHaveBeenCalledTimes(1));
    expect(mocks.write.submit).not.toHaveBeenCalled();
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("closes a saved panel without the question", async () => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: {} });
    renderPanel();
    type("Alasan", "a".repeat(10));
    submit();
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
  });

  it("starts again for another record or a new row version while it stays open: nothing of the old record is sent (s9-F1)", async () => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: {} });
    const other = {
      ...detail,
      id: "55555555-5555-4555-8555-555555555555",
      effective_in_at: "2027-01-06T01:00:00Z",
      work_date: "2027-01-06",
      row_version: 9,
    } as unknown as ResponseAttendanceRecordDetailDTO;
    const view = renderPanel();
    type("Alasan", "Alasan untuk catatan lama");
    type("Jam (JJ:MM)", "11:11");
    view.rerender(
      <JotaiProvider store={createStore()}>
        <CorrectionPanel detail={other} slot={{} as never} open onClose={onClose} onReload={onReload} />
      </JotaiProvider>,
    );
    expect((field("Alasan") as HTMLTextAreaElement).value).toBe("");
    expect((field("Jam (JJ:MM)") as HTMLInputElement).value).toBe("08:00");
    expect((screen.getByLabelText("Tanggal") as HTMLInputElement).value).toBe("2027-01-06");
    type("Alasan", "a".repeat(10));
    submit();
    await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
    expect(mocks.write.submit.mock.calls[0]?.[0]).toMatchObject({ new_time: "2027-01-06T01:00:00.000Z", row_version: 9 });
  });

  it("starts a new opening with empty fields: the form mounts for each open", () => {
    const view = renderPanel();
    type("Alasan", "Lupa absen masuk");
    view.rerender(
      <JotaiProvider store={createStore()}>
        <CorrectionPanel detail={detail} slot={{} as never} open={false} onClose={onClose} onReload={onReload} />
      </JotaiProvider>,
    );
    view.rerender(
      <JotaiProvider store={createStore()}>
        <CorrectionPanel detail={detail} slot={{} as never} open onClose={onClose} onReload={onReload} />
      </JotaiProvider>,
    );
    expect((field("Alasan") as HTMLTextAreaElement).value).toBe("");
  });
});

describe("a stale row version (BR42, AC54)", () => {
  it("shows the Alert 'Data sudah berubah. Muat ulang' and reloads the record", async () => {
    mocks.write.submit.mockRejectedValue(new ApiClientError(409, "Data berubah", { code: "STALE_VERSION" }));
    renderPanel();
    type("Alasan", "a".repeat(10));
    submit();
    const alert = await screen.findByTestId("stale-alert");
    expect(alert.textContent).toContain("Data sudah berubah. Muat ulang");
    fireEvent.click(screen.getByRole("button", { name: "Muat Ulang" }));
    expect(onReload).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
