/** @vitest-environment jsdom */
// T46: the group "Data Pribadi" with the masked NIK and the reveal of the sensitive data (employee/ui.md; BR44, AC90 UI, AC91 UI).
// The real group and the real reveal hook; the fake is the service call only.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO, ResponseEmployeeSensitiveDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({ sensitive: vi.fn() }));

vi.mock("@/features/employee/employee.service", () => ({ sensitive: mocks.sensitive }));

import { PersonalDataGroup } from "@/features/employee/components/employee-personal-fields";
import { SENSITIVE_VISIBLE_MS } from "@/features/employee/use.employee-sensitive";

const NIK = "3201010101010001";
const REVEALED: ResponseEmployeeSensitiveDTO = { nik: NIK, address_id_card: "Jl. KTP No. 1", address_residential: "Jl. Domisili No. 2" };

// reason: the fake holds only the fields the group reads; the rest of the DTO is irrelevant to the group.
const employee = (overrides: Partial<ResponseEmployeeDTO> = {}): ResponseEmployeeDTO =>
    ({
        id: "emp-1",
        full_name: "Budi Santoso",
        preferred_name: null,
        birth_date: null,
        gender: null,
        phone: null,
        personal_email: null,
        birth_place: "Bandung",
        religion: "ISLAM",
        marital_status: "MARRIED",
        blood_type: "AB",
        grade: "G3",
        employee_class: "A",
        job_level: "Senior",
        resign_date: null,
        nik_masked: "************0001",
        ...overrides,
    }) as unknown as ResponseEmployeeDTO;

let store = createStore();
function renderGroup(target: ResponseEmployeeDTO, permissions: string[]) {
    store = createStore();
    store.set(currentUserAtom, { id: "me", email: "me@example.test", status: "ACTIVE", role: "hr", permissions, profile: { first_name: "Me", last_name: null, photo: null } });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <PersonalDataGroup employee={target} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    mocks.sensitive.mockReset();
    mocks.sensitive.mockResolvedValue(REVEALED);
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
});

const HOLDER = [PERMISSIONS.employee.read, PERMISSIONS.employee.sensitiveRead];

describe("PersonalDataGroup: personal fields (BR49)", () => {
    it("AC90 UI: shows the Indonesian labels of the fixed lists and the masked NIK, never the full NIK", () => {
        renderGroup(employee(), [PERMISSIONS.employee.read]);
        expect(screen.getByText("Islam")).toBeTruthy();
        expect(screen.getByText("Menikah")).toBeTruthy();
        expect(screen.getByText("AB")).toBeTruthy();
        expect(screen.getByText("Bandung")).toBeTruthy();
        expect(screen.getByText("************0001")).toBeTruthy();
        expect(screen.queryByText(NIK)).toBeNull();
    });

    it("shows the resign date only when it is set", () => {
        renderGroup(employee(), [PERMISSIONS.employee.read]);
        expect(screen.queryByText("Tanggal Keluar")).toBeNull();
        cleanup();
        renderGroup(employee({ resign_date: "2026-11-30" }), [PERMISSIONS.employee.read]);
        expect(screen.getByText("Tanggal Keluar")).toBeTruthy();
    });
});

describe("PersonalDataGroup: reveal of the sensitive data (BR44)", () => {
    it("AC90 UI: the reveal calls the API once and shows the NIK and both addresses in place", async () => {
        renderGroup(employee(), HOLDER);
        fireEvent.click(screen.getByRole("button", { name: "Tampilkan Data Sensitif" }));
        await waitFor(() => expect(screen.getByText(NIK)).toBeTruthy());
        expect(mocks.sensitive.mock.calls).toEqual([["emp-1"]]);
        expect(screen.getByText("Jl. KTP No. 1")).toBeTruthy();
        expect(screen.getByText("Jl. Domisili No. 2")).toBeTruthy();
        expect(screen.queryByText("************0001")).toBeNull();
    });

    it("AC90 UI: the values hide again after 60 seconds", async () => {
        renderGroup(employee(), HOLDER);
        fireEvent.click(screen.getByRole("button", { name: "Tampilkan Data Sensitif" }));
        await waitFor(() => expect(screen.getByText(NIK)).toBeTruthy());
        act(() => {
            vi.advanceTimersByTime(SENSITIVE_VISIBLE_MS);
        });
        await waitFor(() => expect(screen.queryByText(NIK)).toBeNull());
        expect(screen.getByText("************0001")).toBeTruthy();
        expect(screen.queryByText("Jl. KTP No. 1")).toBeNull();
    });

    it("AC90 UI: the values hide when the tab becomes hidden", async () => {
        renderGroup(employee(), HOLDER);
        fireEvent.click(screen.getByRole("button", { name: "Tampilkan Data Sensitif" }));
        await waitFor(() => expect(screen.getByText(NIK)).toBeTruthy());
        const state = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
        act(() => {
            document.dispatchEvent(new Event("visibilitychange"));
        });
        await waitFor(() => expect(screen.queryByText(NIK)).toBeNull());
        state.mockRestore();
    });

    it("AC91 UI: without the key the button is hidden and the API is never called", () => {
        renderGroup(employee(), [PERMISSIONS.employee.read]);
        expect(screen.queryByRole("button", { name: "Tampilkan Data Sensitif" })).toBeNull();
        expect(mocks.sensitive).not.toHaveBeenCalled();
    });

    it("a 403 shows the API message in the error channel and keeps the values masked", async () => {
        mocks.sensitive.mockRejectedValue(new ApiClientError(403, "Tidak punya izin"));
        renderGroup(employee(), HOLDER);
        fireEvent.click(screen.getByRole("button", { name: "Tampilkan Data Sensitif" }));
        await waitFor(() => expect(store.get(errorAtom)?.message).toBe("Tidak punya izin"));
        expect(screen.getByText("************0001")).toBeTruthy();
    });
});
