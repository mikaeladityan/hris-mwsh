/** @vitest-environment jsdom */
// T39: the create page `/employee/new` (employee/ui.md; E-AC11 to E-AC14, E-AC17, E-AC43). The real page, fields, slot,
// and session command; fakes only for the service call, the lookups, the form config, and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";

const IDS = {
    company: "11111111-1111-4111-8111-111111111111",
    division: "22222222-2222-4222-8222-222222222222",
    position: "33333333-3333-4333-8333-333333333333",
    location: "44444444-4444-4444-8444-444444444444",
    type: "55555555-5555-4555-8555-555555555555",
    work: "66666666-6666-4666-8666-666666666666",
    created: "77777777-7777-4777-8777-777777777777",
};

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    create: vi.fn(),
    requiredFields: ["birth_date"] as string[],
    locationCompany: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/employee.service", () => ({ create: mocks.create }));
vi.mock("@/features/employee/use.employee", () => ({
    useEmployeeFormConfig: () => ({ data: { required_fields: mocks.requiredFields } }),
    useEmployeeList: () => ({ data: { items: [{ id: IDS.created, full_name: "Sari Atasan", employee_number: "MDL1" }] }, isLoading: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: IDS.company, name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
    useLookupLocations: (filters: { company_id?: string }) => {
        mocks.locationCompany(filters.company_id);
        return { data: { pages: [{ items: filters.company_id ? [{ id: IDS.location, name: "Jakarta", code: "JKT" }] : [] }] }, isLoading: false };
    },
    useLookupReferenceItems: (kind: string) => ({
        data: { pages: [{ items: kind === "employee_type" ? [{ id: IDS.type, name: "Tetap", code: "T" }] : [{ id: IDS.work, name: "Kantor", code: "K" }] }] },
        isLoading: false,
    }),
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [{ id: IDS.division, name: "Produksi", active: true }] }, isLoading: false }),
    usePositionLookup: () => ({ data: { items: [{ id: IDS.position, name: "Operator", active: true }] }, isLoading: false }),
}));

import { EmployeeCreate } from "@/features/employee/components/employee-create";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

function renderPage() {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions: [PERMISSIONS.employee.read, PERMISSIONS.employee.manage],
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <EmployeeCreate />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const pick = (label: RegExp, option: string) => {
    fireEvent.click(screen.getByRole("combobox", { name: label }));
    fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
};
const pickDay = (placeholder: RegExp, day: string) => {
    fireEvent.click(screen.getByRole("button", { name: placeholder }));
    fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((b) => b?.textContent === day)!);
};

function fillValid() {
    fireEvent.change(screen.getByLabelText(/Nama Lengkap/), { target: { value: "Budi Santoso" } });
    fireEvent.change(screen.getByLabelText("Email (opsional)"), { target: { value: "budi@example.test" } });
    pickDay(/^Tanggal Bergabung$/, "15");
    pickDay(/^Tanggal Lahir$/, "10");
    pick(/Perusahaan/, "PT Maju");
    pick(/Divisi/, "Produksi");
    pick(/Posisi/, "Operator");
    pick(/Lokasi/, "Jakarta");
    pick(/Tipe Karyawan/, "Tetap");
    pick(/Mode Kerja/, "Kantor");
}
const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

beforeEach(() => {
    mocks.requiredFields = ["birth_date"];
    mocks.create.mockResolvedValue({ id: IDS.created });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("create page layout (E-AC11, DS-F04, DS-O01)", () => {
    it("has one h1, the three groups, Simpan, and Batal, and no employee number field (BR3)", () => {
        renderPage();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Karyawan Baru"]);
        for (const group of ["Data Pribadi", "Penempatan", "Akun Login"]) expect(screen.getByRole("heading", { name: group })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
        expect(screen.getByRole("link", { name: "Batal" }).getAttribute("href")).toBe("/employee");
        expect(screen.queryByLabelText(/Nomor/)).toBeNull();
    });

    it("marks the always-required fields and the fields of form-config as required (E-AC14)", () => {
        renderPage();
        const labelOf = (text: string) => screen.getByText(new RegExp(`^${text}\\*?$`));
        // The email is optional since r2 (BR43, AC88): it is no longer in this list.
        for (const text of ["Nama Lengkap", "Tanggal Bergabung", "Perusahaan", "Divisi", "Posisi", "Lokasi", "Tipe Karyawan", "Mode Kerja"]) {
            expect(labelOf(text).textContent, text).toContain("*");
        }
        // Tanggal Lahir comes from form-config here; Telepon and Atasan are optional.
        expect(labelOf("Tanggal Lahir").textContent).toContain("*");
        expect(labelOf("Telepon").textContent).not.toContain("*");
        expect(labelOf("Atasan").textContent).not.toContain("*");
    });

    it("asks the location lookup for the chosen company only, and disables Lokasi before that", () => {
        renderPage();
        expect((screen.getByRole("combobox", { name: /Lokasi/ }) as HTMLButtonElement).disabled).toBe(true);
        pick(/Perusahaan/, "PT Maju");
        expect(mocks.locationCompany).toHaveBeenLastCalledWith(IDS.company);
        expect((screen.getByRole("combobox", { name: /Lokasi/ }) as HTMLButtonElement).disabled).toBe(false);
    });
});

describe("a valid create (E-AC11, E-AC12, E-AC13)", () => {
    it("sends the command with one idempotency key and opens the detail", async () => {
        renderPage();
        fillValid();
        submit();

        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith(expect.objectContaining({ to: "/employee/$id", params: { id: IDS.created } })));
        // EA-AC1: only this navigation carries the flag that shows the notice on the detail.
        const { state } = mocks.navigate.mock.calls[0]![0] as { state: (previous: object) => object };
        expect(state({})).toEqual({ accountCreated: true });
        expect(mocks.create).toHaveBeenCalledTimes(1);
        const body = mocks.create.mock.calls[0]![0] as Record<string, unknown>;
        expect(body).toMatchObject({
            company_id: IDS.company,
            full_name: "Budi Santoso",
            email: "budi@example.test",
            division_id: IDS.division,
            position_id: IDS.position,
            location_id: IDS.location,
            employee_type_id: IDS.type,
            work_arrangement_id: IDS.work,
            manager_id: null,
            phone: null,
        });
        expect(body.join_date).toMatch(/^\d{4}-\d{2}-15$/);
        expect(typeof body.idempotency_key).toBe("string");
        expect(Object.keys(body).filter((key) => key === "idempotency_key")).toHaveLength(1);
    });
});

describe("client and server field errors (E-AC14, E-AC17)", () => {
    it("does not send an empty form and shows the field errors", async () => {
        renderPage();
        submit();
        await waitFor(() => expect(screen.getAllByRole("alert").length).toBeGreaterThan(0));
        expect(mocks.create).not.toHaveBeenCalled();
    });

    it("shows a 422 detail on the named field and stays on the page (E-AC14)", async () => {
        mocks.create.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "birth_date", message: "Tanggal lahir wajib diisi" }] }),
        );
        renderPage();
        fillValid();
        submit();
        expect(await screen.findByText("Tanggal lahir wajib diisi")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("maps a 409 email conflict to the Email field (E-AC17)", async () => {
        mocks.create.mockRejectedValue(new ApiClientError(409, "Email sudah dipakai akun lain", { code: "EMAIL_TAKEN", message: "Email sudah dipakai akun lain" }));
        renderPage();
        fillValid();
        submit();
        expect(await screen.findByText("Email sudah dipakai akun lain")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});

describe("optional email (BR43, AC88 UI)", () => {
    it("AC88 UI: the field is labeled optional, has no required mark, and shows its helper text", () => {
        renderPage();
        expect(screen.getByLabelText("Email (opsional)")).toBeTruthy();
        expect(screen.getByText("Email (opsional)").textContent).not.toContain("*");
        expect(screen.getByText("Kosongkan bila karyawan belum punya email. Karyawan masuk dengan nomor karyawan.")).toBeTruthy();
    });

    it("AC88 UI: an empty email is accepted and the body carries no email key", async () => {
        renderPage();
        fillValid();
        fireEvent.change(screen.getByLabelText("Email (opsional)"), { target: { value: "" } });
        submit();
        await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
        const body = mocks.create.mock.calls[0]![0] as Record<string, unknown>;
        expect("email" in body && body.email !== undefined).toBe(false);
        expect(mocks.navigate).toHaveBeenCalled();
    });

    it("AC88 UI: a typed email with a bad shape stops in the browser", async () => {
        renderPage();
        fillValid();
        fireEvent.change(screen.getByLabelText("Email (opsional)"), { target: { value: "budi" } });
        submit();
        expect(await screen.findByText("Email tidak valid")).toBeTruthy();
        expect(mocks.create).not.toHaveBeenCalled();
    });

    it("AC88 UI: a 422 for the reserved domain shows 'Email tidak valid.' on the field", async () => {
        mocks.create.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "email", message: "Email tidak valid." }] }),
        );
        renderPage();
        fillValid();
        fireEvent.change(screen.getByLabelText("Email (opsional)"), { target: { value: "budi@no-email.invalid" } });
        submit();
        expect(await screen.findByText("Email tidak valid.")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});

describe("a lost answer (E-AC13, E-AC43, DS-M07)", () => {
    it("locks the form, then Kirim Ulang resends the same key and counts the replay as success", async () => {
        mocks.create.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline"))).mockResolvedValueOnce({ id: IDS.created });
        renderPage();
        fillValid();
        submit();

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
        fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith(expect.objectContaining({ to: "/employee/$id", params: { id: IDS.created } })));
        expect(mocks.create).toHaveBeenCalledTimes(2);
        expect(mocks.create.mock.calls[1]![0]).toEqual(mocks.create.mock.calls[0]![0]);
        // The detail page shows the account Alert only when the navigation carries the flag (EA-AC1).
        const { state } = mocks.navigate.mock.calls[0]![0] as { state: (previous: object) => object };
        expect(state({})).toEqual({ accountCreated: true });
    });
});
