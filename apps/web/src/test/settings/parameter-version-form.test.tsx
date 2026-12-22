/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsParameterDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const hooks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isLoading: false, isError: false },
    impact: { data: undefined as unknown, isLoading: false, isError: false },
    versions: { data: undefined as unknown, isLoading: false, isError: false, hasNextPage: false, fetchNextPage: vi.fn() },
    impactQuery: vi.fn(),
    navigate: vi.fn(),
    // A leave attempt: the blocker mock answers "blocked" only when the form asks to block it.
    leaving: false,
    proceed: vi.fn(),
    reset: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => hooks.navigate,
    useBlocker: (options: { shouldBlockFn?: () => boolean }) => ({
        status: hooks.leaving && options.shouldBlockFn?.() ? "blocked" : "idle",
        proceed: hooks.proceed,
        reset: hooks.reset,
    }),
    Link: ({ children, to }: { children: React.ReactNode; to: string }) => <a href={to}>{children}</a>,
}));
// The reads are fakes; the write hook is the real one, on a faked service (FS12).
vi.mock("@/features/settings/parameter/use.parameter", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/parameter/use.parameter")>()),
    useParameterDetail: () => hooks.detail,
    useParameterImpact: (_key: string, query: unknown) => {
        hooks.impactQuery(query);
        return hooks.impact;
    },
    useParameterVersions: () => hooks.versions,
}));
vi.mock("@/features/settings/parameter/parameter.service", () => ({
    createVersion: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
}));
vi.mock("@/features/settings/scope-target/use.scope-target", () => ({
    useScopeTargets: () => ({
        data: { pages: [{ items: [{ id: COMPANY_ID, name: "Perusahaan A", company_name: null }], page: 1, take: 20, total: 1 }] },
        isLoading: false,
        hasNextPage: false,
        fetchNextPage: vi.fn(),
    }),
}));

import { ParameterVersionForm } from "@/features/settings/parameter/components/parameter-version-form";
import * as parameterService from "@/features/settings/parameter/parameter.service";

const createVersion = () => vi.mocked(parameterService.createVersion);
const updateVersion = () => vi.mocked(parameterService.updateVersion);
const KEY = expect.stringMatching(/^[0-9a-f-]{36}$/);

const COMPANY_ID = "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f";
const VERSION_ID = "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f";

const DETAIL: ResponseSettingsParameterDetailDTO = {
    key: "test.max_items",
    name: "Maksimum item",
    description: null,
    owner_module: "test",
    value_type: "integer",
    unit: "hari",
    limits: { minimum: 1, maximum: 10 },
    sensitive: false,
    scope_levels: ["global", "company", "location", "division", "position", "employee_type", "employee"],
    value_schema: { type: "integer", minimum: 1, maximum: 10 },
    earliest_effective_from: "2026-12-23",
};

const OBJECT_DETAIL: ResponseSettingsParameterDetailDTO = {
    ...DETAIL,
    key: "test.rate",
    value_type: "object",
    unit: null,
    limits: {},
    value_schema: {
        type: "object",
        required: ["rate"],
        properties: {
            rate: { type: "number", title: "Tarif" },
            label: { type: "string", title: "Label" },
            active: { type: "boolean", title: "Aktif" },
            mode: { enum: ["a", "b"], title: "Mode" },
        },
    },
};

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const GROUP_MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll];
const MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];

function renderForm(permissions: string[], versionId?: string) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    // A new element each time, so a rerender reaches the form (React skips an identical element).
    const tree = () => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <ParameterVersionForm paramKey={DETAIL.key} versionId={versionId} />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const view = render(tree());
    // A navigation attempt: the blocker mock now answers "blocked" if the form asks to block it.
    const leave = () => {
        hooks.leaving = true;
        view.rerender(tree());
    };
    return { store, leave };
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

Element.prototype.scrollIntoView ??= () => undefined;

const textbox =(label: RegExp) => screen.getByRole("textbox", { name: label }) as HTMLInputElement;
const fill = (label: RegExp, value: string) => fireEvent.change(textbox(label), { target: { value } });

beforeEach(() => {
    hooks.detail = { data: DETAIL, isLoading: false, isError: false };
    hooks.impact = { data: undefined, isLoading: false, isError: false };
    hooks.impactQuery.mockReset();
    hooks.navigate.mockReset();
    hooks.proceed.mockReset();
    hooks.reset.mockReset();
    hooks.leaving = false;
    createVersion().mockReset();
    updateVersion().mockReset();
});
afterEach(() => vi.clearAllMocks());

describe("Version form: value fields (D4)", () => {
    it("renders one number field with its unit for an integer schema", () => {
        renderForm(GROUP_MAKER);

        expect(screen.getByRole("heading", { name: "Versi Baru — test.max_items" })).toBeTruthy();
        expect(textbox(/Nilai/)).toBeTruthy();
        expect(screen.getByText("hari")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
    });

    it("renders one field per property of an object schema: number, text, switch, select", () => {
        hooks.detail = { data: OBJECT_DETAIL, isLoading: false, isError: false };
        renderForm(GROUP_MAKER);

        expect(textbox(/Tarif/)).toBeTruthy();
        expect(textbox(/Label/)).toBeTruthy();
        expect(screen.getByRole("switch", { name: /Aktif/ })).toBeTruthy();
        expect(screen.getByRole("combobox", { name: /Mode/ })).toBeTruthy();
    });

    it("labels the submit Ajukan for a sensitive entry", () => {
        hooks.detail = { data: { ...DETAIL, sensitive: true }, isLoading: false, isError: false };
        renderForm(GROUP_MAKER);

        expect(screen.getByRole("button", { name: "Ajukan" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
    });
});

describe("Version form: level options (AC44)", () => {
    it("hides Global, Divisi, Posisi, and Tipe Karyawan without company:access:all; Karyawan stays (E-AC29)", () => {
        renderForm(MAKER);

        fireEvent.click(screen.getByRole("combobox", { name: /Level/ }));

        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Perusahaan", "Lokasi", "Karyawan"]);
    });

    it("offers every level, Karyawan included, with company:access:all (E-AC29)", () => {
        renderForm(GROUP_MAKER);

        fireEvent.click(screen.getByRole("combobox", { name: /Level/ }));

        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual([
            "Global", "Perusahaan", "Lokasi", "Divisi", "Posisi", "Tipe Karyawan", "Karyawan",
        ]);
    });
});

describe("Version form: Dampak (AC39, AC40)", () => {
    it("asks for Level, Target, and Berlaku Mulai before the impact loads", () => {
        renderForm(MAKER);

        expect(screen.getByText("Isi Level, Target, dan Berlaku Mulai untuk melihat dampak.")).toBeTruthy();
        expect(hooks.impactQuery).toHaveBeenLastCalledWith(null);
    });

    it("shows the section skeleton while the impact loads (ui.md States)", () => {
        hooks.impact = { data: undefined, isLoading: true, isError: false };
        renderForm(GROUP_MAKER);

        const section = screen.getByRole("heading", { name: "Dampak" }).closest("section") as HTMLElement;
        expect(section.querySelector('[data-slot="skeleton"]')).not.toBeNull();
        expect(screen.queryByText("Dampak gagal dimuat. Perubahan tetap bisa disimpan.")).toBeNull();
    });

    it("shows the account count and the versions that the change ends or replaces", () => {
        hooks.impact = {
            data: {
                account_count: 4,
                affected_versions: [
                    { version_id: VERSION_ID, effective_from: "2026-01-01", effective_to: null, value: 8, change: "ended" },
                ],
            },
            isLoading: false,
            isError: false,
        };
        renderForm(GROUP_MAKER);

        expect(screen.getByText("4 akun")).toBeTruthy();
        expect(screen.getByText("Diakhiri")).toBeTruthy();
    });

    it("shows a note when the scope has neither count", () => {
        hooks.impact = { data: { account_count: null, employee_count: null, affected_versions: [] }, isLoading: false, isError: false };
        renderForm(GROUP_MAKER);

        expect(screen.getByText("Jumlah tidak tersedia untuk level ini")).toBeTruthy();
        expect(screen.queryByText("Jumlah karyawan tersedia setelah modul Data Karyawan dibuat")).toBeNull();
    });

    it("keeps Simpan enabled when the impact fails to load (DS-O04)", () => {
        hooks.impact = { data: undefined, isLoading: false, isError: true };
        renderForm(GROUP_MAKER);

        expect(screen.getByText("Dampak gagal dimuat. Perubahan tetap bisa disimpan.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(false);
    });
});

describe("Version form: submit and server errors", () => {
    it("blocks a blank reason in the browser and sends nothing (AC26)", async () => {
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it("sends the converted body with an idempotency key once the form is valid", async () => {
        createVersion().mockResolvedValue({ id: VERSION_ID } as never);
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fill(/Alasan/, "Penyesuaian kebijakan");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]).toEqual([
            "test.max_items",
            {
                scope_level: "global",
                scope_id: null,
                value: 5,
                effective_from: "2026-12-23",
                reason: "Penyesuaian kebijakan",
                idempotency_key: KEY,
            },
        ]);
        await waitFor(() => expect(hooks.navigate).toHaveBeenCalled());
    });

    it("maps a 422 detail to the value field (AC3)", async () => {
        createVersion().mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: "value", message: "Nilai maksimal 10" }] }),
        );
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "11");
        fill(/Alasan/, "Uji batas");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Nilai maksimal 10")).toBeTruthy();
        expect(hooks.navigate).not.toHaveBeenCalled();
    });

    it("maps a 422 detail to the reason field (AC26)", async () => {
        createVersion().mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: "reason", message: "Alasan wajib diisi" }] }),
        );
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fill(/Alasan/, " ");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
    });

    it("shows a 403 for a scope that is not bound to one company at the Level field (AC44)", async () => {
        createVersion().mockRejectedValue(new ApiClientError(403, "Forbidden", { code: "FORBIDDEN" }));
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fill(/Alasan/, "Uji akses");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText(/Level ini hanya untuk akun dengan akses semua perusahaan/)).toBeTruthy();
    });

    it("opens the pending change after Ajukan of a sensitive entry", async () => {
        hooks.detail = { data: { ...DETAIL, sensitive: true }, isLoading: false, isError: false };
        createVersion().mockResolvedValue({ id: "c1", target_type: "parameter" } as never);
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fill(/Alasan/, "Uji ajuan");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        await waitFor(() =>
            expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/approvals/$changeId", params: { changeId: "c1" } }),
        );
    });

    it("shows the uncertain outcome, freezes the fields, and resends the same body (DS-M07)", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: VERSION_ID } as never);
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fill(/Alasan/, "Uji jaringan");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(textbox(/Nilai/).matches(":disabled")).toBe(true);
        expect(hooks.navigate).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(hooks.navigate).toHaveBeenCalled());
        expect(createVersion()).toHaveBeenCalledTimes(2);
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });

    it("keeps the same key when the same form is sent again after a confirmed rejection (BR11)", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiClientError(422, "Validasi gagal", { details: [{ path: "value", message: "Nilai maksimal 10" }] }))
            .mockResolvedValueOnce({ id: VERSION_ID } as never);
        renderForm(GROUP_MAKER);

        fill(/Nilai/, "5");
        fill(/Alasan/, "Uji kunci");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Nilai maksimal 10");
        expect(screen.queryByText("Status penyimpanan belum pasti")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(2));
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });

    it("keeps the uncertain state when the resend is rejected with a generic 422", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockRejectedValueOnce(new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR" }));
        renderForm(GROUP_MAKER);
        fill(/Nilai/, "5");
        fill(/Alasan/, "Uji jaringan");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(2));
        expect(await screen.findByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(hooks.navigate).not.toHaveBeenCalled();
    });
});

describe("Version form: leaving the page (DS-O05, DS-M07, FS12)", () => {
    async function loseTheAnswer() {
        createVersion().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        const view = renderForm(GROUP_MAKER);
        fill(/Nilai/, "5");
        fill(/Alasan/, "Uji jaringan");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");
        return view;
    }

    it("asks the uncertain-outcome question, not Buang, when a leave is blocked while the outcome is uncertain", async () => {
        const { leave } = await loseTheAnswer();

        leave();

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Buang" })).toBeNull();
        expect(hooks.proceed).not.toHaveBeenCalled();
    });

    it("leaves only after the question is confirmed, and stays when the question is cancelled", async () => {
        const { leave } = await loseTheAnswer();
        leave();

        fireEvent.click(await screen.findByRole("button", { name: "Batal" }));
        await waitFor(() => expect(hooks.reset).toHaveBeenCalledTimes(1));
        expect(hooks.proceed).not.toHaveBeenCalled();

        leave();
        fireEvent.click(await screen.findByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(hooks.proceed).toHaveBeenCalledTimes(1));
    });

    it("keeps Buang for a changed form whose outcome is not uncertain", async () => {
        const { leave } = renderForm(GROUP_MAKER);
        fill(/Nilai/, "5");

        leave();

        fireEvent.click(await screen.findByRole("button", { name: "Buang" }));
        expect(hooks.proceed).toHaveBeenCalledTimes(1);
    });
});

describe("Version form: correction", () => {
    it("starts from the scheduled version and sends the update", async () => {
        hooks.versions = {
            data: {
                pages: [
                    {
                        items: [
                            {
                                id: VERSION_ID,
                                parameter_key: "test.max_items",
                                scope: { level: "company", id: COMPANY_ID, name: "Perusahaan A", company_name: null },
                                value: 8,
                                effective_from: "2027-04-01",
                                effective_to: null,
                                status: "scheduled",
                                created_by: null,
                                pending_change_id: null,
                                created_at: "2026-12-22T01:00:00.000Z",
                                updated_at: "2026-12-22T01:00:00.000Z",
                            },
                        ],
                        page: 1, take: 50, total: 1,
                    },
                ],
            },
            isLoading: false, isError: false, hasNextPage: false, fetchNextPage: vi.fn(),
        };
        updateVersion().mockResolvedValue({ id: VERSION_ID } as never);
        renderForm(GROUP_MAKER, VERSION_ID);

        expect(screen.getByRole("heading", { name: "Koreksi Versi — test.max_items" })).toBeTruthy();
        expect(textbox(/Nilai/).value).toBe("8");

        fill(/Alasan/, "Salah ketik");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(updateVersion()).toHaveBeenCalledTimes(1));
        expect(updateVersion().mock.calls[0]).toEqual([
            "test.max_items",
            VERSION_ID,
            { scope_level: "company", scope_id: COMPANY_ID, value: 8, effective_from: "2027-04-01", reason: "Salah ketik", idempotency_key: KEY },
        ]);
    });
});
