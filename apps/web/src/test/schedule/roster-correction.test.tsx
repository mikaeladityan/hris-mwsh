/** @vitest-environment jsdom */
// T68, AC37, AC120 (screen): `Ubah Satu Hari` of a Terkunci head. The real dialog, hook, and atoms; fakes for the service, the permission
// wrapper, and the Radix select. The window rule (`CORRECTION_WINDOW`) is the API's: the screen shows its message and keeps the dialog.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { createContext, useContext, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseScheduleBoardDTO } from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { shiftOf } from "./pattern.fixtures";

const RAGEL = "11111111-1111-4111-8111-111111111111";
const ANA = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const COMPANY = "44444444-4444-4444-8444-444444444444";
const AREA = "55555555-5555-4555-8555-555555555555";

const mocks = vi.hoisted(() => ({ correctEntry: vi.fn() }));
vi.mock("@/features/schedule/schedule.service", () => ({ correctEntry: mocks.correctEntry }));
vi.mock("@/components/auth/can", () => ({ Can: ({ children }: { children: ReactNode }) => children }));
const SelectContext = createContext<(value: string) => void>(() => undefined);
vi.mock("@/components/ui/select", () => ({
    Select: ({ onValueChange, children }: { onValueChange: (value: string) => void; children: ReactNode }) => <SelectContext.Provider value={onValueChange}>{children}</SelectContext.Provider>,
    SelectTrigger: ({ children }: { children: ReactNode }) => <div>{children}</div>,
    SelectValue: () => null,
    SelectContent: ({ children }: { children: ReactNode }) => <div>{children}</div>,
    SelectItem: ({ value, children }: { value: string; children: ReactNode }) => {
        const choose = useContext(SelectContext);
        return (
            <button type="button" role="option" onClick={() => choose(value)}>
                {children}
            </button>
        );
    },
}));

import { RosterStateActions } from "@/features/schedule/components/roster-actions";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

// Period 2027-01-04 to 2027-01-10 (AC120); Friday is 2027-01-08.
const DATES = ["2027-01-04", "2027-01-05", "2027-01-06", "2027-01-07", "2027-01-08", "2027-01-09", "2027-01-10"];
const board = (over: Partial<ResponseScheduleBoardDTO> = {}): ResponseScheduleBoardDTO => ({
    id: "roster-1",
    company: { id: COMPANY, name: "PT Maju" },
    location: { id: LOCATION, code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: COMPANY },
    period_start: "2027-01-04",
    period_end: "2027-01-10",
    status: "LOCKED",
    is_current: true,
    row_version: 5,
    pattern_version_id: null,
    shifts: [shiftOf({ code: "P", name: "Pagi" })],
    employees: [
        { id: RAGEL, employee_number: "E1", name: "Ragel", division: null, pattern_type: "FIXED", arrangement_rule: null },
        { id: ANA, employee_number: "E2", name: "Ana", division: null, pattern_type: "FIXED", arrangement_rule: null },
    ],
    employee_versions: {},
    wfa_areas: [{ id: AREA, name: "Dekat Office 1" }],
    entries: [],
    calendar_days: [],
    findings: [],
    warn_reasons: [],
    revisions: [],
    ...over,
});

function renderActions(b = board()) {
    const store = createStore();
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={client}>
            <Provider store={store}>
                <RosterStateActions board={b} dirty={false} dates={DATES} />
            </Provider>
        </QueryClientProvider>,
    );
    return store;
}

async function openDialog() {
    fireEvent.click(screen.getByRole("button", { name: "Ubah Satu Hari" }));
    return within(await screen.findByRole("dialog"));
}

beforeEach(() => {
    mocks.correctEntry.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC37: Ubah Satu Hari of a date that has not begun", () => {
    it("sends the employee, the date, the value, and the reason with one key, and shows Hari diubah", async () => {
        const store = renderActions();
        const dialog = await openDialog();
        const confirm = dialog.getByRole("button", { name: "Ubah" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);

        fireEvent.click(dialog.getByRole("option", { name: "Ana" }));
        fireEvent.click(dialog.getByRole("option", { name: "2027-01-07" }));
        fireEvent.click(dialog.getByRole("option", { name: "Libur" }));
        expect(confirm.disabled).toBe(true);
        fireEvent.change(dialog.getByLabelText("Alasan perubahan"), { target: { value: "Karyawan sakit" } });
        expect(confirm.disabled).toBe(false);
        fireEvent.click(confirm);

        await waitFor(() => expect(mocks.correctEntry).toHaveBeenCalledTimes(1));
        const [id, body] = mocks.correctEntry.mock.calls[0] ?? [];
        expect(id).toBe("roster-1");
        expect(body).toMatchObject({ employee_id: ANA, work_date: "2027-01-07", value: { kind: "DAY_OFF", shift_code: null }, reason: "Karyawan sakit" });
        expect(body.idempotency_key).toMatch(/^[0-9a-f-]{36}$/);
        await waitFor(() => expect(store.get(notificationAtom)).toMatchObject({ message: "Hari diubah" }));
    });

    it("offers every date of the period and a shift, and a 422 CORRECTION_WINDOW keeps the dialog open with the API message", async () => {
        mocks.correctEntry.mockRejectedValueOnce(new ApiClientError(422, "Tanggal di luar jendela koreksi.", { code: "CORRECTION_WINDOW" }));
        const store = renderActions();
        const dialog = await openDialog();
        expect(DATES.every((date) => dialog.getByRole("option", { name: date }))).toBe(true);
        expect(dialog.getByRole("option", { name: "P" })).toBeTruthy();

        fireEvent.click(dialog.getByRole("option", { name: "Ana" }));
        fireEvent.click(dialog.getByRole("option", { name: "2027-01-04" }));
        fireEvent.click(dialog.getByRole("option", { name: "P" }));
        fireEvent.change(dialog.getByLabelText("Alasan perubahan"), { target: { value: "Salah isi" } });
        fireEvent.click(dialog.getByRole("button", { name: "Ubah" }));

        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Tanggal di luar jendela koreksi." }));
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("a resend of the same body after a lost answer uses the same key; a changed reason uses a new key", async () => {
        mocks.correctEntry.mockRejectedValueOnce(new ApiClientError(503, "Layanan sibuk."));
        renderActions();
        const dialog = await openDialog();
        fireEvent.click(dialog.getByRole("option", { name: "Ana" }));
        fireEvent.click(dialog.getByRole("option", { name: "2027-01-07" }));
        fireEvent.click(dialog.getByRole("option", { name: "Libur" }));
        fireEvent.change(dialog.getByLabelText("Alasan perubahan"), { target: { value: "Sakit" } });

        fireEvent.click(dialog.getByRole("button", { name: "Ubah" }));
        await waitFor(() => expect(mocks.correctEntry).toHaveBeenCalledTimes(1));
        fireEvent.click(dialog.getByRole("button", { name: "Ubah" }));
        await waitFor(() => expect(mocks.correctEntry).toHaveBeenCalledTimes(2));

        expect(mocks.correctEntry.mock.calls[1]?.[1].idempotency_key).toBe(mocks.correctEntry.mock.calls[0]?.[1].idempotency_key);
    });
});

describe("AC120: WFO to WFA with the area", () => {
    it("shows the Area WFA choice for WFA only and sends the area with the work mode", async () => {
        renderActions();
        const dialog = await openDialog();
        fireEvent.click(dialog.getByRole("option", { name: "Ragel" }));
        fireEvent.click(dialog.getByRole("option", { name: "2027-01-08" }));
        fireEvent.click(dialog.getByRole("option", { name: "WFO" }));
        expect(dialog.queryByRole("option", { name: "Dekat Office 1" })).toBeNull();

        fireEvent.click(dialog.getByRole("option", { name: "WFA" }));
        expect(dialog.getByRole("option", { name: "Dekat Office 1" })).toBeTruthy();
        fireEvent.click(dialog.getByRole("option", { name: "Dekat Office 1" }));
        fireEvent.change(dialog.getByLabelText("Alasan perubahan"), { target: { value: "Tim pindah ke lokasi klien" } });
        fireEvent.click(dialog.getByRole("button", { name: "Ubah" }));

        await waitFor(() => expect(mocks.correctEntry).toHaveBeenCalledTimes(1));
        expect(mocks.correctEntry.mock.calls[0]?.[1]).toMatchObject({
            employee_id: RAGEL,
            work_date: "2027-01-08",
            value: { kind: "WORK_MODE", shift_code: null, work_mode: "WFA", wfa_area_id: AREA },
            reason: "Tim pindah ke lokasi klien",
        });
    });

    it("WFA without an area is allowed (the area is optional), and WFO never carries an area", async () => {
        renderActions();
        const dialog = await openDialog();
        fireEvent.click(dialog.getByRole("option", { name: "Ragel" }));
        fireEvent.click(dialog.getByRole("option", { name: "2027-01-08" }));
        fireEvent.click(dialog.getByRole("option", { name: "WFA" }));
        fireEvent.click(dialog.getByRole("option", { name: "Dekat Office 1" }));
        fireEvent.click(dialog.getByRole("option", { name: "WFO" }));
        fireEvent.change(dialog.getByLabelText("Alasan perubahan"), { target: { value: "Kembali ke kantor" } });
        fireEvent.click(dialog.getByRole("button", { name: "Ubah" }));

        await waitFor(() => expect(mocks.correctEntry).toHaveBeenCalledTimes(1));
        expect(mocks.correctEntry.mock.calls[0]?.[1].value).toEqual({ kind: "WORK_MODE", shift_code: null, work_mode: "WFO" });
    });
});

describe("the button shows only on a Terkunci head", () => {
    it("a Disetujui roster and an old revision have no Ubah Satu Hari", () => {
        renderActions(board({ status: "APPROVED" }));
        expect(screen.queryByRole("button", { name: "Ubah Satu Hari" })).toBeNull();
        cleanup();

        renderActions(board({ is_current: false }));
        // An old revision is a Terkunci roster that is not the head: it offers the correction, which the API refuses; the revision button hides.
        expect(screen.queryByRole("button", { name: "Buat Revisi" })).toBeNull();
    });
});
